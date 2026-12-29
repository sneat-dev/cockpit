// Package messageboard implements the private decisions pilot behind the Cockpit API.
package messageboard

import (
	"context"
	"errors"
	"time"

	"github.com/dal-go/dalgo/dal"
)

var (
	ErrDenied      = errors.New("denied")
	ErrUnavailable = errors.New("unavailable")
	ErrInvalid     = errors.New("invalid_request")
	ErrConflict    = errors.New("conflict")
	ErrStale       = errors.New("stale")
	ErrCapacity    = errors.New("capacity")
)

// Principal is produced by a qualified issuer, never decoded from request JSON.
// Human CLI proofs are outside this pilot. Human requests require a browser
// session credential verified as such by the issuer.
type Principal struct {
	Actor   string
	Session string
	Browser bool
}

// Authority must verify the live grants in the same DALgo transaction as the
// board operation. VerifyCaller must verify the exact credential, including its
// independent revocation, against the transaction snapshot. VerifyGrant includes
// owner continuity and current delegation.
type Authority interface {
	Authenticate(ctx context.Context, space, credential string) (Principal, error)
	VerifyCaller(ctx context.Context, tx dal.ReadTransaction, space, credential string, p Principal, grant string) error
	VerifyGrant(ctx context.Context, tx dal.ReadTransaction, space, actor, grant string) error
	VerifyContext(ctx context.Context, tx dal.ReadTransaction, space, actor string, context Context) error
}

// Watcher must signal commits and revocations from every writer. The service
// subscribes before its authoritative read, and reauthorizes before returning.
type Watcher interface {
	Watch(context.Context, string, string, string) (<-chan struct{}, func(), error)
}

type Context struct {
	Worktree string `json:"worktree,omitempty" firestore:"worktree,omitempty"`
	Repo     string `json:"repo,omitempty" firestore:"repo,omitempty"`
	Task     string `json:"task,omitempty" firestore:"task,omitempty"`
	Effort   string `json:"effort,omitempty" firestore:"effort,omitempty"`
}

type Input struct {
	Key         string   `json:"key"`
	Body        string   `json:"body,omitempty"`
	Assignee    string   `json:"assignee,omitempty"`
	Blocking    bool     `json:"blocking,omitempty"`
	Choices     []string `json:"choices,omitempty"`
	Recommended string   `json:"recommended,omitempty"`
	Entry       string   `json:"entry,omitempty"`
	Context
}

type Question struct {
	ID          string     `json:"id"`
	Author      string     `json:"author"`
	Assignee    string     `json:"assignee"`
	Session     string     `json:"session,omitempty"`
	Body        string     `json:"body"`
	At          time.Time  `json:"at"`
	Blocking    bool       `json:"blocking"`
	Choices     []string   `json:"choices,omitempty"`
	Recommended string     `json:"recommended,omitempty"`
	State       string     `json:"state"`
	Terminal    string     `json:"terminal,omitempty"`
	DecidedBy   string     `json:"decidedBy,omitempty"`
	DecidedAt   *time.Time `json:"decidedAt,omitempty"`
	Answer      string     `json:"answer,omitempty"`
	Context
	CanAnswer bool `json:"canAnswer"`
	CanCancel bool `json:"canCancel"`
	CanReply  bool `json:"canReply"`
}

type Entry struct {
	ID         string    `json:"id"`
	Thread     string    `json:"thread"`
	Kind       string    `json:"kind"`
	Author     string    `json:"author"`
	At         time.Time `json:"at"`
	Body       string    `json:"body"`
	Unread     bool      `json:"unread"`
	PendingAck bool      `json:"pendingAck"`
}

type Counts struct {
	Open     int `json:"open" firestore:"open"`
	Blocking int `json:"blocking" firestore:"blocking"`
}

type Receipt struct {
	ID     string `json:"id"`
	Replay bool   `json:"replay"`
}

type Result struct {
	Question  *Question  `json:"question,omitempty"`
	Questions []Question `json:"questions,omitempty"`
	Entries   []Entry    `json:"entries,omitempty"`
	NextPage  string     `json:"nextPage,omitempty"`
	Counts    *Counts    `json:"counts,omitempty"`
	Receipt   *Receipt   `json:"receipt,omitempty"`
	Status    string     `json:"status,omitempty"`
	Error     string     `json:"error,omitempty"`
}
