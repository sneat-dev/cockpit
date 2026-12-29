package messageboard

import (
	"context"
	"errors"
	"time"

	"github.com/dal-go/dalgo/dal"
)

// List returns the caller's pending assignments, owned entry history, or a single thread.
func (s *Service) List(ctx context.Context, space, credential, mode, filter, token string) (Result, error) {
	p, err := s.principal(ctx, space, credential)
	if err != nil {
		return Result{}, err
	}
	if filter != "" && !validID(filter) {
		return Result{}, ErrInvalid
	}
	var result Result
	err = s.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		result = Result{}
		a, err := s.authorize(ctx, tx, space, credential, p)
		if err != nil {
			return err
		}
		c, err := s.decode(token, s.binding(a, mode, filter), a.actor.LastSeq)
		if err != nil {
			return err
		}
		switch mode {
		case "pending":
			if c.High != a.actor.LastSeq {
				return ErrStale
			}
			return s.pending(ctx, tx, a, c, &result)
		case "history", "thread", "inbox":
			return s.activity(ctx, tx, a, mode, filter, c, &result)
		default:
			return ErrInvalid
		}
	})
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

func (s *Service) pending(ctx context.Context, tx dal.ReadTransaction, a access, c cursor, result *Result) error {
	q := dal.From(dal.NewCollectionRef(messages, "", a.board)).NewQuery().
		WhereField("value.assignee", dal.Equal, a.p.Actor).
		WhereField("value.assigneeGrant", dal.Equal, a.actor.Grant).
		WhereField("value.state", dal.Equal, "pending").
		OrderBy(dal.Ascending(dal.DocumentID()))
	if c.ID != "" {
		after, err := dal.NewDocumentIDCursor(c.ID)
		if err != nil {
			return ErrStale
		}
		q = q.StartAfter(dal.Cursor(after))
	}
	rows, err := page[message](ctx, tx, a.board, messages, q)
	if err != nil {
		return err
	}
	result.Counts = &Counts{Open: a.actor.Open, Blocking: a.actor.Blocking}
	for _, row := range rows {
		root := row.Value
		if root.Thread != row.ID || root.Kind != "question" || root.Assignee != a.p.Actor || root.AssigneeGrant != a.actor.Grant {
			return ErrUnavailable
		}
		question, err := s.view(ctx, tx, a, root)
		if err != nil {
			return err
		}
		result.Questions = append(result.Questions, *question)
		c.ID = row.ID
	}
	if len(rows) == pageSize {
		result.NextPage = s.encode(c)
	}
	return nil
}

func (s *Service) activity(ctx context.Context, tx dal.ReadTransaction, a access, mode, filter string, c cursor, result *Result) error {
	rootCache := make(map[string]*Question)
	parent := key(a.board, actors, a.p.Actor)
	q := dal.From(dal.NewCollectionRef(entries, "", parent)).NewQuery().
		WhereField("value.seq", dal.LessOrEqual, c.High).
		OrderBy(dal.DescendingField("value.seq"))
	if c.Seq > 0 {
		q = q.WhereField("value.seq", dal.LessThen, c.Seq)
	}
	switch mode {
	case "thread":
		root, err := loadQuestion(ctx, tx, a, filter)
		if err != nil {
			return err
		}
		result.Question, err = s.view(ctx, tx, a, root)
		if err != nil {
			return err
		}
		rootCache[filter] = result.Question
		q = q.WhereField("value.thread", dal.Equal, filter)
	case "history":
		if filter != "" {
			q = q.WhereField("value.initiatingSession", dal.Equal, filter)
		}
	case "inbox":
		q = q.WhereField("value.pendingAck", dal.Equal, true)
	}
	rows, err := page[entry](ctx, tx, parent, entries, q)
	if err != nil {
		return err
	}
	for _, row := range rows {
		e := row.Value
		if e.Seq <= 0 || e.Seq > c.High || c.Seq > 0 && e.Seq >= c.Seq || !validID(e.Thread) {
			return ErrUnavailable
		}
		c.Seq = e.Seq
		question := rootCache[e.Thread]
		if question == nil {
			root, err := loadQuestion(ctx, tx, a, e.Thread)
			if errors.Is(err, ErrDenied) {
				continue
			}
			if err != nil {
				return err
			}
			question, err = s.view(ctx, tx, a, root)
			if err != nil {
				return err
			}
			rootCache[e.Thread] = question
			if mode == "inbox" || mode == "history" {
				result.Questions = append(result.Questions, *question)
			}
		}
		if mode == "history" {
			continue
		}
		m, err := read[message](ctx, tx, key(a.board, messages, row.ID))
		if err != nil {
			return err
		}
		if m.Thread != e.Thread {
			return ErrUnavailable
		}
		result.Entries = append(result.Entries, Entry{ID: row.ID, Thread: m.Thread, Kind: m.Kind, Author: m.Author, At: m.At, Body: m.Body, Unread: e.Unread, PendingAck: e.PendingAck})
	}
	if len(rows) == pageSize {
		result.NextPage = s.encode(c)
	}
	return nil
}

// WaitDecision waits for a decision or a revocation. A timeout does a final
// authority read, so a commit just before expiry can still win.
func (s *Service) WaitDecision(ctx context.Context, space, credential, id string, timeout time.Duration) (Result, error) {
	p, err := s.principal(ctx, space, credential)
	if err != nil {
		return Result{}, err
	}
	if !validID(id) || timeout < 0 || timeout > 25*time.Second {
		return Result{}, ErrInvalid
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	expired := false
	var binding string
	for {
		notify, stop, err := s.watcher.Watch(ctx, space, p.Actor, id)
		if err != nil {
			return Result{}, err
		}
		result, err := s.decision(ctx, space, credential, p, id, &binding)
		if err != nil || result.Status != "pending" || expired {
			stop()
			if expired && result.Status == "pending" {
				result.Status = "timeout"
			}
			return result, err
		}
		select {
		case <-ctx.Done():
			stop()
			return Result{}, ctx.Err()
		case <-deadline.C:
			expired = true
		case _, open := <-notify:
			if !open {
				stop()
				return Result{}, ErrUnavailable
			}
		}
		stop()
	}
}

func (s *Service) decision(ctx context.Context, space, credential string, p Principal, id string, binding *string) (Result, error) {
	var result Result
	err := s.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		current, err := s.principal(ctx, space, credential)
		if err != nil {
			return err
		}
		if current != p {
			return ErrDenied
		}
		a, err := s.authorize(ctx, tx, space, credential, current)
		if err != nil {
			return err
		}
		snapshot := s.binding(a, "decision-wait", id)
		if *binding != "" && *binding != snapshot {
			return ErrStale
		}
		*binding = snapshot
		q, err := loadQuestion(ctx, tx, a, id)
		if err != nil {
			return err
		}
		question, err := s.view(ctx, tx, a, q)
		if err != nil {
			return err
		}
		result = Result{Question: question, Status: q.State}
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	return result, nil
}
