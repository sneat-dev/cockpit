package messageboard

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
)

var errFixtureStorage = errors.New("fixture interruption")

type interruptedDB struct {
	dal.DB
	match func(operation string, k *record.Key) bool
}

type interruptedRead struct {
	dal.ReadTransaction
	match func(operation string, k *record.Key) bool
}

func (tx interruptedRead) Get(ctx context.Context, r record.Record) error {
	if tx.match("get", r.Key()) {
		return errFixtureStorage
	}
	return tx.ReadTransaction.Get(ctx, r)
}

func (tx interruptedRead) ExecuteQueryToRecordsReader(ctx context.Context, q dal.Query) (dal.RecordsReader, error) {
	if tx.match("query", nil) {
		return nil, errFixtureStorage
	}
	return tx.ReadTransaction.ExecuteQueryToRecordsReader(ctx, q)
}

type interruptedWrite struct {
	dal.ReadwriteTransaction
	match func(operation string, k *record.Key) bool
}

func (tx interruptedWrite) Get(ctx context.Context, r record.Record) error {
	return interruptedRead{tx.ReadwriteTransaction, tx.match}.Get(ctx, r)
}

func (tx interruptedWrite) Set(ctx context.Context, r record.Record) error {
	if tx.match("set", r.Key()) {
		return errFixtureStorage
	}
	return tx.ReadwriteTransaction.Set(ctx, r)
}

func (tx interruptedWrite) Update(ctx context.Context, k *record.Key, updates []update.Update, preconditions ...dal.Precondition) error {
	if tx.match("update", k) {
		return errFixtureStorage
	}
	return tx.ReadwriteTransaction.Update(ctx, k, updates, preconditions...)
}

func (tx interruptedWrite) Insert(ctx context.Context, r record.Record, opts ...dal.InsertOption) error {
	if tx.match("insert", r.Key()) {
		return errFixtureStorage
	}
	return tx.ReadwriteTransaction.Insert(ctx, r, opts...)
}

func (d interruptedDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, opts ...dal.TransactionOption) error {
	return d.DB.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return f(ctx, interruptedRead{tx, d.match})
	}, opts...)
}

func (d interruptedDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, opts ...dal.TransactionOption) error {
	return d.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, interruptedWrite{tx, d.match})
	}, opts...)
}

func TestInterruptedTransactions(t *testing.T) {
	for _, test := range []struct {
		name, operation, collection, actor string
		matchNumber                        int
	}{
		{"ask", "get", actors, "agent", 1},
		{"ask", "get", requests, "", 1},
		{"ask", "get", handles, "", 1},
		{"ask", "get", actors, "reviewer", 1},
		{"ask", "get", allowances, "", 1},
		{"ask", "set", allowances, "", 1},
		{"ask", "insert", messages, "", 1},
		{"ask", "update", actors, "agent", 1},
		{"ask", "insert", entries, "", 1},
		{"ask", "update", actors, "reviewer", 1},
		{"ask", "insert", entries, "", 2},
		{"ask", "insert", requests, "", 1},
		{"answer", "get", messages, "", 1},
		{"answer", "get", actors, "agent", 1},
		{"answer", "get", actors, "agent", 2},
		{"answer", "get", allowances, "", 1},
		{"answer", "set", messages, "", 1},
		{"read", "get", entries, "", 1},
		{"read", "set", entries, "", 1},
		{"noop read", "get", allowances, "", 1},
		{"noop read", "set", allowances, "", 1},
		{"pending", "query", "", "", 1},
		{"pending", "get", actors, "agent", 1},
		{"thread", "query", "", "", 1},
		{"thread", "get", messages, "", 2},
		{"wait", "get", actors, "agent", 1},
		{"wait", "get", messages, "", 1},
		{"wait", "get", actors, "reviewer", 1},
		{"history", "query", "", "", 1},
		{"history", "get", messages, "", 1},
		{"history", "get", actors, "reviewer", 1},
		{"replay", "get", messages, "", 1},
		{"replay", "get", actors, "reviewer", 1},
	} {
		t.Run(test.name+"/"+test.operation+"/"+test.collection+"/"+test.actor+strings.Repeat("+", test.matchNumber), func(t *testing.T) {
			s, _ := setup(t)
			ctx := t.Context()
			input := Input{Key: "do", Body: "Choose", Assignee: "mira"}
			var id string
			if test.name != "ask" {
				id = ask(t, s, "ask").Question.ID
			}
			if test.name == "noop read" {
				if _, err := s.Mutate(ctx, "example", "reviewBrowser", "read", id, Input{Key: "first"}); err != nil {
					t.Fatal(err)
				}
			}
			raw := s.db
			matches := 0
			s.db = interruptedDB{DB: raw, match: func(op string, k *record.Key) bool {
				if op != test.operation || k != nil && (k.Collection() != test.collection || test.actor != "" && k.ID != test.actor) {
					return false
				}
				matches++
				return matches == test.matchNumber
			}}
			var result Result
			var err error
			switch test.name {
			case "ask":
				result, err = s.Mutate(ctx, "example", "boundAgent", "ask", "", input)
			case "answer":
				result, err = s.Mutate(ctx, "example", "reviewBrowser", "answer", id, Input{Key: "answer", Body: "Keep"})
			case "read", "noop read":
				result, err = s.Mutate(ctx, "example", "reviewBrowser", "read", id, Input{Key: "read"})
			case "pending":
				result, err = s.List(ctx, "example", "reviewBrowser", "pending", "", "")
			case "history":
				result, err = s.List(ctx, "example", "boundAgent", "history", "session", "")
			case "thread":
				result, err = s.List(ctx, "example", "reviewBrowser", "thread", id, "")
			case "wait":
				result, err = s.WaitDecision(ctx, "example", "boundAgent", id, 0)
			case "replay":
				result, err = s.Mutate(ctx, "example", "boundAgent", "ask", "", Input{Key: "ask", Body: "Keep the alias?", Assignee: "mira", Blocking: true, Choices: []string{"Keep", "Remove"}, Recommended: "Remove", Context: Context{Task: "task"}})
			default:
				t.Fatal("unknown fixture")
			}
			if !errors.Is(err, errFixtureStorage) || result.Receipt != nil || result.Question != nil || len(result.Questions) != 0 {
				t.Fatalf("interrupted operation leaked or committed: %+v %v", result, err)
			}
			s.db = raw
			verified, err := s.List(ctx, "example", "reviewBrowser", "pending", "", "")
			want := 1
			if test.name == "ask" {
				want = 0
			}
			if err != nil || verified.Counts == nil || verified.Counts.Open != want {
				t.Fatalf("post-failure board %+v %v", verified, err)
			}
		})
	}
}

func TestExplicitRefusals(t *testing.T) {
	s, authority := setup(t)
	ctx := t.Context()
	q := ask(t, s, "ask").Question.ID
	for _, c := range []struct {
		name, credential, op, id string
		in                       Input
		want                     error
	}{
		{"wrong credential", "firebase-only", "ask", "", Input{}, ErrDenied},
		{"wrong key", "boundAgent", "ask", "", Input{Key: "with space"}, ErrInvalid},
		{"empty message", "boundAgent", "ask", "", Input{Key: "empty"}, ErrInvalid},
		{"unknown handle", "boundAgent", "ask", "", Input{Key: "unknown", Assignee: "unlisted", Body: "Decide?"}, ErrDenied},
		{"changed retry", "boundAgent", "ask", "", Input{Key: "ask", Assignee: "mira", Body: "Changed"}, ErrConflict},
		{"unverified context", "boundAgent", "ask", "", Input{Key: "context", Assignee: "mira", Body: "New?", Context: Context{Task: "private"}}, ErrDenied},
		{"oversize encoding", "boundAgent", "ask", "", Input{Key: "large", Assignee: "mira", Body: strings.Repeat("<", 64*1024)}, ErrInvalid},
		{"duplicate choices", "boundAgent", "ask", "", Input{Key: "duplicate", Assignee: "mira", Body: "New?", Choices: []string{"yes", "yes"}}, ErrInvalid},
		{"bad recommendation", "boundAgent", "ask", "", Input{Key: "recommend", Assignee: "mira", Body: "New?", Choices: []string{"yes", "no"}, Recommended: "maybe"}, ErrInvalid},
		{"one choice", "boundAgent", "ask", "", Input{Key: "choice", Assignee: "mira", Body: "New?", Choices: []string{"yes"}}, ErrInvalid},
		{"outsider reply", "peerBrowser", "reply", q, Input{Key: "outside", Body: "hello"}, ErrDenied},
		{"requester answers", "boundAgent", "answer", q, Input{Key: "own", Body: "Keep"}, ErrDenied},
		{"unexpected context", "reviewBrowser", "reply", q, Input{Key: "context", Body: "hello", Context: Context{Task: "task"}}, ErrInvalid},
		{"unexpected entry", "reviewBrowser", "reply", q, Input{Key: "entry", Body: "hello", Entry: q}, ErrInvalid},
		{"unexpected read body", "reviewBrowser", "read", q, Input{Key: "read", Body: "hello"}, ErrInvalid},
		{"wrong entry", "reviewBrowser", "read", q, Input{Key: "wrong", Entry: "unknown"}, ErrDenied},
		{"unsupported mutation", "reviewBrowser", "send", q, Input{Key: "send", Body: "hello"}, ErrInvalid},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := s.Mutate(ctx, "example", c.credential, c.op, c.id, c.in)
			if !errors.Is(err, c.want) || got.Question != nil || got.Receipt != nil {
				t.Fatalf("%+v %v", got, err)
			}
		})
	}
	authority.blocked = true
	if _, err := s.Mutate(ctx, "example", "reviewBrowser", "reply", q, Input{Key: "cannot", Body: "Hello"}); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
	if _, err := s.List(ctx, "example", "boundAgent", "pending", "", ""); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
	if _, err := s.List(ctx, "example", "reviewBrowser", "unsupported", "", ""); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := s.List(ctx, "example", "reviewBrowser", "history", "../", ""); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := s.WaitDecision(ctx, "example", "reviewBrowser", q, 26*time.Second); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}

func TestCompletionOnly(t *testing.T) {
	s, _ := setup(t)
	ctx := t.Context()
	q := ask(t, s, "ask").Question.ID
	for _, id := range []string{"agent", "reviewer"} {
		if err := s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			k := key(boardKey("example"), allowances, sliceID(id))
			a, err := read[allowance](ctx, tx, k)
			if err != nil {
				return err
			}
			a.Started = time.Now().Add(-40 * 24 * time.Hour)
			return tx.Set(ctx, dataRecord(k, a))
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Mutate(ctx, "example", "boundAgent", "ask", "", Input{Key: "new", Assignee: "mira", Body: "New?"}); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
	if _, err := s.Mutate(ctx, "example", "reviewBrowser", "reply", q, Input{Key: "new", Body: "Clarify?"}); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
	if _, err := s.Mutate(ctx, "example", "reviewBrowser", "ack", q, Input{Key: "ack"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Mutate(ctx, "example", "reviewBrowser", "ack", q, Input{Key: "new-ack"}); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
	result, err := s.Mutate(ctx, "example", "boundAgent", "cancel", q, Input{Key: "cancel"})
	if err != nil || result.Question.State != "cancelled" {
		t.Fatalf("%+v %v", result, err)
	}
}

type signalWatch struct {
	ready  chan struct{}
	signal chan struct{}
	err    error
}

func (w signalWatch) Watch(context.Context, string, string, string) (<-chan struct{}, func(), error) {
	select {
	case w.ready <- struct{}{}:
	default:
	}
	return w.signal, func() {}, w.err
}

func TestWaitFailures(t *testing.T) {
	s, _ := setup(t)
	id := ask(t, s, "ask").Question.ID
	s.watcher = signalWatch{err: ErrUnavailable}
	if _, err := s.WaitDecision(t.Context(), "example", "reviewBrowser", id, time.Second); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	w := signalWatch{ready: make(chan struct{}, 1), signal: make(chan struct{})}
	s.watcher = w
	ctx, cancel := context.WithCancel(t.Context())
	outcome := make(chan error, 1)
	go func() { _, err := s.WaitDecision(ctx, "example", "reviewBrowser", id, time.Second); outcome <- err }()
	<-w.ready
	cancel()
	if err := <-outcome; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	close(w.signal)
	if _, err := s.WaitDecision(t.Context(), "example", "reviewBrowser", id, time.Second); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}

func TestInboxPageDoesNotCrossGrantRotation(t *testing.T) {
	s, _ := setup(t)
	for i := range 23 {
		ask(t, s, strings.Repeat("x", i+1))
	}
	ctx := t.Context()
	first, err := s.List(ctx, "example", "reviewBrowser", "inbox", "", "")
	if err != nil || len(first.Entries) != 20 || first.NextPage == "" {
		t.Fatalf("%+v %v", first, err)
	}
	next, err := s.List(ctx, "example", "reviewBrowser", "inbox", "", first.NextPage)
	if err != nil || len(next.Entries) != 3 || next.NextPage != "" {
		t.Fatalf("%+v %v", next, err)
	}
	for _, a := range first.Entries {
		for _, b := range next.Entries {
			if a.ID == b.ID {
				t.Fatalf("duplicate entry %s", a.ID)
			}
		}
	}
	err = s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		k := key(boardKey("example"), actors, "reviewer")
		current, err := read[actor](ctx, tx, k)
		if err != nil {
			return err
		}
		current.Grant = "rotated-grant"
		current.Revision++
		current.Open, current.Blocking = 0, 0
		return tx.Set(ctx, dataRecord(k, current))
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.List(ctx, "example", "reviewBrowser", "inbox", "", first.NextPage); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
	refreshed, err := s.List(ctx, "example", "reviewBrowser", "inbox", "", "")
	if err != nil || len(refreshed.Entries) != 0 || refreshed.NextPage == "" {
		t.Fatalf("old entries accessible: %+v %v", refreshed, err)
	}
}

func TestInconsistentStorageFailsClosed(t *testing.T) {
	s, _ := setup(t)
	ctx := t.Context()
	id := ask(t, s, "ask").Question.ID
	space := boardKey("example")
	err := s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		k := key(space, messages, id)
		root, err := read[message](ctx, tx, k)
		if err != nil {
			return err
		}
		root.Thread = "corrupt"
		return tx.Set(ctx, dataRecord(k, root))
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.List(ctx, "example", "reviewBrowser", "pending", "", ""); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	if _, err := s.List(ctx, "example", "reviewBrowser", "thread", id, ""); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}

	err = s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		k := key(space, actors, "reviewer")
		current, err := read[actor](ctx, tx, k)
		if err != nil {
			return err
		}
		unrecognized := envelope[actor]{Schema: 99, Value: current}
		return tx.Set(ctx, record.NewRecordWithData(k, &unrecognized))
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.List(ctx, "example", "reviewBrowser", "pending", "", ""); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}

type credentialAuthority struct {
	*syntheticAuthority
	deny bool
}

func (a *credentialAuthority) Authenticate(ctx context.Context, space, credential string) (Principal, error) {
	if a.deny && credential == "reviewBrowser" {
		return Principal{}, ErrDenied
	}
	return a.syntheticAuthority.Authenticate(ctx, space, credential)
}

func TestWaitRechecksExactCredentialAndRevision(t *testing.T) {
	s, authority := setup(t)
	a := &credentialAuthority{syntheticAuthority: authority}
	s.authority = a
	ctx := t.Context()
	id := ask(t, s, "ask").Question.ID
	p, err := s.principal(ctx, "example", "reviewBrowser")
	if err != nil {
		t.Fatal(err)
	}
	var binding string
	if _, err := s.decision(ctx, "example", "reviewBrowser", p, id, &binding); err != nil || binding == "" {
		t.Fatal(binding, err)
	}
	a.deny = true
	if r, err := s.decision(ctx, "example", "reviewBrowser", p, id, &binding); !errors.Is(err, ErrDenied) || r.Question != nil {
		t.Fatal(r, err)
	}
	a.deny = false
	err = s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		k := key(boardKey("example"), actors, "reviewer")
		current, err := read[actor](ctx, tx, k)
		if err != nil {
			return err
		}
		current.Revision++
		return tx.Set(ctx, dataRecord(k, current))
	})
	if err != nil {
		t.Fatal(err)
	}
	if r, err := s.decision(ctx, "example", "reviewBrowser", p, id, &binding); !errors.Is(err, ErrStale) || r.Question != nil {
		t.Fatal(r, err)
	}
}

func TestChangedReceiptAfterGrantRotationDoesNotDiscloseConflict(t *testing.T) {
	s, _ := setup(t)
	ctx := t.Context()
	old := ask(t, s, "ask")
	err := s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		k := key(boardKey("example"), actors, "agent")
		current, err := read[actor](ctx, tx, k)
		if err != nil {
			return err
		}
		current.Grant = "rotated-grant"
		current.Revision++
		return tx.Set(ctx, dataRecord(k, current))
	})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Mutate(ctx, "example", "boundAgent", "ask", "", Input{Key: "ask", Body: "Changed", Assignee: "mira"})
	if !errors.Is(err, ErrDenied) || r.Receipt != nil || r.Question != nil {
		t.Fatal(r, err)
	}
	fresh := ask(t, s, "fresh")
	if fresh.Question.ID == old.Question.ID || fresh.Receipt.Replay {
		t.Fatalf("new key did not create an independent question: %+v", fresh)
	}

}

func TestUnknownPriorPostStorageFailureStaysUnavailable(t *testing.T) {
	s, _ := setup(t)
	ctx := t.Context()
	id := ask(t, s, "ask").Question.ID
	in := Input{Key: "reply", Body: "Any consumers?"}
	written, err := s.Mutate(ctx, "example", "reviewBrowser", "reply", id, in)
	if err != nil {
		t.Fatal(err)
	}
	s.db = interruptedDB{DB: s.db, match: func(op string, k *record.Key) bool {
		return op == "get" && k.Collection() == messages && k.ID == written.Receipt.ID
	}}
	got, err := s.Mutate(ctx, "example", "reviewBrowser", "reply", id, in)
	if !errors.Is(err, errFixtureStorage) || got.Question != nil || got.Receipt != nil {
		t.Fatal(got, err)
	}
}
