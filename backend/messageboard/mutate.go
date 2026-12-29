package messageboard

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
)

// Mutate commits the root, activity, actor counters and retry receipt atomically.
func (s *Service) Mutate(ctx context.Context, space, credential, op, id string, in Input) (Result, error) {
	p, err := s.principal(ctx, space, credential)
	if err != nil {
		return Result{}, err
	}
	if err := validate(op, id, in); err != nil {
		return Result{}, err
	}
	payload, err := json.Marshal(in)
	if err != nil {
		return Result{}, ErrInvalid
	}
	inputDigest := digest(op, id, string(payload))
	// The approved request namespace survives a grant rotation. An occupied key
	// can neither start a second request nor disclose the old grant's receipt.
	requestID := digest(s.deployment, space, p.Actor, in.Key)
	rawID := make([]byte, 16)
	rand.Read(rawID)
	newID := hex.EncodeToString(rawID)
	now := time.Now().UTC()
	var result Result
	err = s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		result = Result{}
		a, err := s.authorize(ctx, tx, space, credential, p)
		if err != nil {
			return err
		}
		requestKey := key(a.board, requests, requestID)
		prior, err := read[receipt](ctx, tx, requestKey)
		switch {
		case err == nil:
			if prior.Actor != p.Actor {
				return ErrDenied
			}
			rootID := prior.Result
			if prior.Operation != "ask" {
				original, err := read[message](ctx, tx, key(a.board, messages, prior.Result))
				if err != nil {
					return err
				}
				rootID = original.Thread
			}
			root, err := loadQuestion(ctx, tx, a, rootID)
			if err != nil {
				return err
			}
			if prior.Operation != op || prior.Digest != inputDigest {
				return ErrConflict
			}
			result.Question, err = s.view(ctx, tx, a, root)
			if err != nil {
				return err
			}
			result.Receipt = &Receipt{ID: prior.Result, Replay: true}
			return nil
		case !record.IsNotFound(err):
			return err
		}
		change := mutation{op: op, id: newID, now: now, in: in, receipt: receipt{
			Actor: p.Actor, Operation: op, Digest: inputDigest, Result: newID, Outcome: "committed", At: now,
		}, requestKey: requestKey}
		if op == "ask" {
			return s.ask(ctx, tx, a, change, &result)
		}
		root, err := loadQuestion(ctx, tx, a, id)
		if err != nil {
			return err
		}
		result.Question, err = s.view(ctx, tx, a, root)
		if err != nil {
			return err
		}
		if op == "ack" || op == "read" {
			return s.consume(ctx, tx, a, root, change, &result)
		}
		return s.append(ctx, tx, a, root, change, &result)
	})
	if err != nil && !errors.Is(err, ErrConflict) {
		result = Result{}
	}
	return result, err
}

type mutation struct {
	op         string
	id         string
	now        time.Time
	in         Input
	receipt    receipt
	requestKey *record.Key
}

func (s *Service) ask(ctx context.Context, tx dal.ReadwriteTransaction, a access, change mutation, result *Result) error {
	in := change.in
	if err := s.authority.VerifyContext(ctx, tx, a.space, a.p.Actor, in.Context); err != nil {
		return err
	}
	h, err := read[handle](ctx, tx, key(a.board, handles, in.Assignee))
	if record.IsNotFound(err) || (err == nil && (h.State != "reserved" || !validID(h.Actor) || h.Actor == a.p.Actor)) {
		return ErrDenied
	}
	if err != nil {
		return err
	}
	peer, err := activeActor(ctx, tx, a.board, h.Actor)
	if err != nil {
		return err
	}
	if peer.Kind != "human" && peer.Kind != "agent" {
		return ErrDenied
	}
	if err = s.authority.VerifyGrant(ctx, tx, a.space, h.Actor, peer.Grant); err != nil {
		return err
	}
	if peer.Open >= 128 {
		return ErrCapacity
	}
	slice := sliceID(a.p.Actor)
	budget, err := read[allowance](ctx, tx, key(a.board, allowances, slice))
	if err != nil {
		return err
	}
	root := message{
		Thread: change.id, Kind: "question", Author: a.p.Actor, Session: a.p.Session, Body: in.Body, At: change.now,
		Audience: []audienceGrant{{a.p.Actor, a.actor.Grant}, {h.Actor, peer.Grant}}, Assignee: h.Actor,
		AssigneeGrant: peer.Grant, IssuingSlice: slice, Blocking: in.Blocking, Choices: in.Choices, Recommended: in.Recommended,
		State: "pending", Worktree: in.Worktree, Repo: in.Repo, Task: in.Task, Effort: in.Effort,
	}
	if _, err = chargedKiB(root, 96); err != nil {
		return err
	}
	receiptKiB, err := chargedKiB(change.receipt, 16)
	if err != nil {
		return err
	}
	// Reserve the mutable root, two entries, incoming read and ack, and terminal action.
	if err = budget.debit(change.now, 2, 96+4+2+160+receiptKiB); err != nil {
		return err
	}
	budget.ReservedEnds++
	peer.Open++
	if in.Blocking {
		peer.Blocking++
	}
	result.Question = &Question{ID: root.Thread, Author: root.Author, Assignee: root.Assignee, Session: root.Session,
		Body: root.Body, At: root.At, Blocking: root.Blocking, Choices: root.Choices, Recommended: root.Recommended,
		State: root.State, Context: root.context(), CanCancel: true, CanReply: true}
	return writePost(ctx, tx, a, h.Actor, peer, root, root, change, slice, budget, false, result)
}

func (s *Service) append(ctx context.Context, tx dal.ReadwriteTransaction, a access, root message, change mutation, result *Result) error {
	if change.op == "answer" && root.Assignee != a.p.Actor || change.op == "cancel" && root.Author != a.p.Actor {
		return ErrDenied
	}
	if root.State != "pending" {
		return ErrConflict
	}
	if change.op == "answer" && len(root.Choices) != 0 && !slices.Contains(root.Choices, change.in.Body) {
		return ErrInvalid
	}
	peerID, peer, err := s.peer(ctx, tx, a, root)
	if err != nil && !errors.Is(err, ErrDenied) {
		return err
	}
	terminal := change.op != "reply"
	if errors.Is(err, ErrDenied) {
		if !terminal {
			return ErrDenied
		}
		peerID = ""
	}
	slice := sliceID(a.p.Actor)
	if terminal {
		slice = root.IssuingSlice
		if !validID(slice) {
			return ErrUnavailable
		}
	}
	budget, err := read[allowance](ctx, tx, key(a.board, allowances, slice))
	if err != nil {
		return err
	}
	post := message{Thread: root.Thread, Kind: change.op, Author: a.p.Actor, At: change.now, Body: change.in.Body}
	postKiB, err := chargedKiB(post, 96)
	if err != nil {
		return err
	}
	receiptKiB, err := chargedKiB(change.receipt, 16)
	if err != nil {
		return err
	}

	if terminal {
		if budget.ReservedEnds <= 0 {
			return ErrUnavailable
		}
		budget.ReservedEnds--
		root.State = "answered"
		if change.op == "cancel" {
			root.State = "cancelled"
		}
		root.Terminal, root.DecidedBy, root.DecidedAt = change.id, a.p.Actor, &change.now
		switch root.Assignee {
		case a.p.Actor:
			if err = decrement(&a.actor, root.Blocking); err != nil {
				return err
			}
		case peerID:
			if err = decrement(&peer, root.Blocking); err != nil {
				return err
			}
		}
		result.Question.State = root.State
		result.Question.Terminal, result.Question.DecidedBy, result.Question.DecidedAt = root.Terminal, root.DecidedBy, root.DecidedAt
		result.Question.Answer = post.Body
		result.Question.CanAnswer, result.Question.CanCancel, result.Question.CanReply = false, false, false
	} else if err = budget.debit(change.now, 1, postKiB+4+2+receiptKiB); err != nil {
		return err
	}
	return writePost(ctx, tx, a, peerID, peer, root, post, change, slice, budget, terminal, result)
}

func decrement(value *actor, blocking bool) error {
	if value.Open <= 0 || (blocking && value.Blocking <= 0) {
		return ErrUnavailable
	}
	value.Open--
	if blocking {
		value.Blocking--
	}
	return nil
}

func sliceID(actorID string) string {
	char := digest(actorID)[0]
	var n int
	if char <= '9' {
		n = int(char - '0')
	} else {
		n = int(char-'a') + 10
	}
	return fmt.Sprintf("%02d", n)
}

func (a *allowance) debit(now time.Time, posts, amount int) error {
	if a.Started.IsZero() || now.Before(a.Started) || !now.Before(a.Started.Add(30*24*time.Hour)) ||
		a.Posts < 0 || a.ChargedKiB < 0 || a.Posts > 6250-posts || a.ChargedKiB > 128*1024-amount {
		return ErrCapacity
	}
	a.Posts += posts
	a.ChargedKiB += amount
	return nil
}

func writePost(ctx context.Context, tx dal.ReadwriteTransaction, a access, peerID string, peer actor, root, post message,
	change mutation, slice string, budget allowance, terminal bool, result *Result) error {
	if err := tx.Set(ctx, dataRecord(key(a.board, allowances, slice), budget)); err != nil {
		return err
	}
	if terminal {
		if err := tx.Set(ctx, dataRecord(key(a.board, messages, root.Thread), root)); err != nil {
			return err
		}
	}
	if err := tx.Insert(ctx, dataRecord(key(a.board, messages, change.id), post)); err != nil {
		return err
	}
	if err := writeEntry(ctx, tx, a.board, a.p.Actor, change.id, a.actor, root, post, false); err != nil {
		return err
	}
	if peerID != "" {
		if err := writeEntry(ctx, tx, a.board, peerID, change.id, peer, root, post, true); err != nil {
			return err
		}
	}
	return finish(ctx, tx, change, result)
}

func writeEntry(ctx context.Context, tx dal.ReadwriteTransaction, board *record.Key, actorID, id string, value actor, root, post message, incoming bool) error {
	if value.LastSeq < 0 || value.LastSeq == int64(1<<63-1) {
		return ErrUnavailable
	}
	value.LastSeq++
	// Modify only the sequence and counters, preserving authority-owned fields.
	if err := tx.Update(ctx, key(board, actors, actorID), []update.Update{
		update.ByFieldPath(update.FieldPath{"value", "lastSeq"}, value.LastSeq),
		update.ByFieldPath(update.FieldPath{"value", "open"}, value.Open),
		update.ByFieldPath(update.FieldPath{"value", "blocking"}, value.Blocking),
	}); err != nil {
		return err
	}
	e := entry{Seq: value.LastSeq, Thread: root.Thread, Direction: "out", PendingAck: incoming, Unread: incoming, Session: root.Session,
		Worktree: root.Worktree, Repo: root.Repo, Task: root.Task, Effort: root.Effort, At: post.At}
	if incoming {
		e.Direction = "in"
		switch post.Kind {
		case "question":
			e.Reason = "assigned"
		case "answer", "cancel":
			e.Reason = "outcome"
		default:
			e.Reason = "reply"
		}
	}
	return tx.Insert(ctx, dataRecord(entryKey(board, actorID, id), e))
}

func (s *Service) consume(ctx context.Context, tx dal.ReadwriteTransaction, a access, root message, change mutation, result *Result) error {
	id := change.in.Entry
	if id == "" {
		id = root.Thread
	}
	k := entryKey(a.board, a.p.Actor, id)
	e, err := read[entry](ctx, tx, k)
	if record.IsNotFound(err) || (err == nil && (e.Thread != root.Thread || e.Direction != "in")) {
		return ErrDenied
	}
	if err != nil {
		return err
	}
	firstRead := e.ReadAt == nil
	firstAck := e.AckAt == nil
	first := false
	switch change.op {
	case "read":
		first = firstRead
		if firstRead {
			e.ReadAt = &change.now
		}
	case "ack":
		first = firstAck
		if firstAck {
			e.AckAt = &change.now
		}
		if firstRead {
			e.ReadAt = &change.now
		}
		e.PendingAck = false
	}
	e.Unread = false
	change.receipt.Result = id
	amount, err := chargedKiB(change.receipt, 1)
	if err != nil {
		return err
	}
	if !first {
		slice := sliceID(a.p.Actor)
		allowanceKey := key(a.board, allowances, slice)
		budget, err := read[allowance](ctx, tx, allowanceKey)
		if err != nil {
			return err
		}
		if err = budget.debit(change.now, 0, amount); err != nil {
			return err
		}
		if err = tx.Set(ctx, dataRecord(allowanceKey, budget)); err != nil {
			return err
		}
	} else if err = tx.Set(ctx, dataRecord(k, e)); err != nil {
		return err
	}
	return finish(ctx, tx, change, result)
}

func finish(ctx context.Context, tx dal.ReadwriteTransaction, change mutation, result *Result) error {
	if err := tx.Insert(ctx, dataRecord(change.requestKey, change.receipt)); err != nil {
		return err
	}
	result.Receipt = &Receipt{ID: change.receipt.Result}
	return nil
}
