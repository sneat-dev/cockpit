package messageboard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
)

type syntheticAuthority struct{ blocked bool }

func (a *syntheticAuthority) Authenticate(_ context.Context, space, credential string) (Principal, error) {
	if space != "example" {
		return Principal{}, ErrDenied
	}
	switch credential {
	case "boundAgent":
		return Principal{Actor: "agent", Session: "session"}, nil
	case "reviewBrowser":
		return Principal{Actor: "reviewer", Browser: true}, nil
	case "peerBrowser":
		return Principal{Actor: "outsider", Browser: true}, nil
	default:
		return Principal{}, ErrDenied
	}
}

func (a *syntheticAuthority) VerifyCaller(ctx context.Context, tx dal.ReadTransaction, space, credential string, p Principal, grant string) error {
	return a.VerifyGrant(ctx, tx, space, p.Actor, grant)
}

func (a *syntheticAuthority) VerifyGrant(_ context.Context, _ dal.ReadTransaction, _, actorID, _ string) error {
	if a.blocked && actorID == "agent" {
		return ErrDenied
	}
	return nil
}

func (a *syntheticAuthority) VerifyContext(_ context.Context, _ dal.ReadTransaction, _, actorID string, c Context) error {
	if c != (Context{}) && (actorID != "agent" || c.Task != "task") {
		return ErrDenied
	}
	return nil
}

type syntheticWatcher struct{}

func (syntheticWatcher) Watch(context.Context, string, string, string) (<-chan struct{}, func(), error) {
	return make(chan struct{}), func() {}, nil
}

func setup(t *testing.T) (*Service, *syntheticAuthority) {
	t.Helper()
	ctx := t.Context()
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	authority := &syntheticAuthority{}
	s, err := New(db, authority, syntheticWatcher{}, bytes.Repeat([]byte{9}, 32), "synthetic", true)
	if err != nil {
		t.Fatal(err)
	}
	board := boardKey("example")
	insert := func(ctx context.Context, rec record.Record) error {
		return db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Insert(ctx, rec)
		})
	}
	seed := func(id, kind string) {
		t.Helper()
		if err := insert(ctx, dataRecord(key(board, actors, id), actor{Kind: kind, Status: "active", Grant: id + "-grant", Revision: 1})); err != nil {
			t.Fatal(err)
		}
	}
	seed("agent", "agent")
	seed("reviewer", "human")
	seed("outsider", "human")
	for i := range 16 {
		if err := insert(ctx, dataRecord(key(board, allowances, fmt.Sprintf("%02d", i)), allowance{Started: time.Now().UTC().Add(-time.Hour), ChargedKiB: 1})); err != nil {
			t.Fatal(err)
		}
	}
	if err := insert(ctx, dataRecord(key(board, handles, "mira"), handle{Actor: "reviewer", State: "reserved"})); err != nil {
		t.Fatal(err)
	}
	return s, authority
}

func ask(t *testing.T, s *Service, id string) Result {
	t.Helper()
	result, err := s.Mutate(t.Context(), "example", "boundAgent", "ask", "", Input{Key: id, Body: "Keep the alias?", Assignee: "mira", Blocking: true, Choices: []string{"Keep", "Remove"}, Recommended: "Remove", Context: Context{Task: "task"}})
	if err != nil || result.Question == nil || result.Receipt == nil {
		t.Fatalf("ask: %+v %v", result, err)
	}
	return result
}

func TestDecisionLifecycle(t *testing.T) {
	s, authority := setup(t)
	ctx := t.Context()
	root := ask(t, s, "ask")
	q := root.Question.ID
	if replay := ask(t, s, "ask"); replay.Question.ID != q || !replay.Receipt.Replay {
		t.Fatalf("retry %+v", replay)
	}
	if _, err := s.List(ctx, "other", "reviewBrowser", "thread", q, ""); !errors.Is(err, ErrDenied) {
		t.Fatalf("cross-space: %v", err)
	}
	if _, err := s.List(ctx, "example", "peerBrowser", "thread", q, ""); !errors.Is(err, ErrDenied) {
		t.Fatalf("outsider: %v", err)
	}
	pending, err := s.List(ctx, "example", "reviewBrowser", "pending", "", "")
	if err != nil || pending.Counts == nil || pending.Counts.Open != 1 || pending.Counts.Blocking != 1 || len(pending.Questions) != 1 || pending.Questions[0].Task != "" {
		t.Fatalf("pending %+v %v", pending, err)
	}
	for i, op := range []string{"read", "ack", "read"} {
		r, err := s.Mutate(ctx, "example", "reviewBrowser", op, q, Input{Key: fmt.Sprint("dismiss", i)})
		if err != nil || r.Question.State != "pending" {
			t.Fatalf("%s: %+v %v", op, r, err)
		}
	}
	if _, err := s.Mutate(ctx, "example", "reviewBrowser", "reply", q, Input{Key: "reply", Body: "Any consumers?"}); err != nil {
		t.Fatal(err)
	}
	thread, err := s.List(ctx, "example", "reviewBrowser", "thread", q, "")
	if err != nil || len(thread.Entries) != 2 {
		t.Fatalf("thread %+v %v", thread, err)
	}
	if got, err := s.WaitDecision(ctx, "example", "boundAgent", q, 0); err != nil || got.Status != "timeout" {
		t.Fatalf("wait %+v %v", got, err)
	}
	if _, err := s.Mutate(ctx, "example", "reviewBrowser", "answer", q, Input{Key: "invalid", Body: "Maybe"}); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	authority.blocked = true
	r, err := s.Mutate(ctx, "example", "reviewBrowser", "answer", q, Input{Key: "answer", Body: "Keep"})
	if err != nil || r.Question.State != "answered" || r.Question.Answer != "Keep" {
		t.Fatalf("answer %+v %v", r, err)
	}
	if _, err := s.WaitDecision(ctx, "example", "boundAgent", q, 0); !errors.Is(err, ErrDenied) {
		t.Fatalf("revoked %v", err)
	}
	if got, err := s.Mutate(ctx, "example", "reviewBrowser", "answer", q, Input{Key: "other", Body: "Remove"}); !errors.Is(err, ErrConflict) || got.Question.Answer != "Keep" {
		t.Fatalf("conflict %+v %v", got, err)
	}
	if got, err := s.Mutate(ctx, "example", "reviewBrowser", "answer", q, Input{Key: "answer", Body: "Keep"}); err != nil || !got.Receipt.Replay || got.Receipt.ID != r.Receipt.ID {
		t.Fatalf("terminal retry %+v %v", got, err)
	}
	history, err := s.List(ctx, "example", "reviewBrowser", "history", "session", "")
	if err != nil || len(history.Questions) != 1 || history.Questions[0].Answer != "Keep" {
		t.Fatalf("history %+v %v", history, err)
	}
}

func TestCompetingDecisions(t *testing.T) {
	s, _ := setup(t)
	root := ask(t, s, "ask").Question
	var wg sync.WaitGroup
	results := make(chan error, 3)
	for _, action := range []struct{ credential, op, body, key string }{
		{"reviewBrowser", "answer", "Keep", "keep"},
		{"reviewBrowser", "answer", "Remove", "remove"},
		{"boundAgent", "cancel", "", "withdraw"},
	} {
		wg.Go(func() {
			_, err := s.Mutate(t.Context(), "example", action.credential, action.op, root.ID, Input{Key: action.key, Body: action.body})
			results <- err
		})
	}
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		} else if !errors.Is(err, ErrConflict) {
			t.Fatalf("race: %v", err)
		}
	}
	if wins != 1 {
		t.Fatalf("terminal writes=%d", wins)
	}
	thread, err := s.List(t.Context(), "example", "boundAgent", "thread", root.ID, "")
	if err != nil || len(thread.Entries) != 2 || thread.Question.State == "pending" {
		t.Fatalf("thread %+v %v", thread, err)
	}
}

func TestPaginationAndBinding(t *testing.T) {
	s, _ := setup(t)
	for i := range 23 {
		ask(t, s, fmt.Sprint("ask", i))
	}
	first, err := s.List(t.Context(), "example", "reviewBrowser", "pending", "", "")
	if err != nil || len(first.Questions) != 20 || first.NextPage == "" || first.Counts.Open != 23 {
		t.Fatalf("first %+v %v", first, err)
	}
	second, err := s.List(t.Context(), "example", "reviewBrowser", "pending", "", first.NextPage)
	if err != nil || len(second.Questions) != 3 || second.NextPage != "" {
		t.Fatalf("second %+v %v", second, err)
	}
	for _, variant := range []struct{ credential, mode, token string }{
		{"reviewBrowser", "history", first.NextPage},
		{"peerBrowser", "pending", first.NextPage},
		{"reviewBrowser", "pending", first.NextPage + "--"},
	} {
		if _, err := s.List(t.Context(), "example", variant.credential, variant.mode, "", variant.token); !errors.Is(err, ErrStale) {
			t.Fatalf("cursor accepted %+v: %v", variant, err)
		}
	}
	ask(t, s, "another")
	if _, err := s.List(t.Context(), "example", "reviewBrowser", "pending", "", first.NextPage); !errors.Is(err, ErrStale) {
		t.Fatalf("changed: %v", err)
	}
}

func TestUnavailableByDefault(t *testing.T) {
	var service *Service
	if _, err := service.List(t.Context(), "example", "reviewBrowser", "pending", "", ""); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	if _, err := New(nil, nil, nil, nil, "", false); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}
