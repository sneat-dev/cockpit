package messageboard

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
)

const (
	actors     = "workbenchActors"
	handles    = "workbenchHandles"
	messages   = "workbenchMessages"
	entries    = "workbenchEntries"
	requests   = "workbenchRequests"
	allowances = "workbenchAllowances"
	pageSize   = 20
)

type envelope[T any] struct {
	Schema int `firestore:"schema" json:"schema"`
	Value  T   `firestore:"value" json:"value"`
}

type actor struct {
	Kind     string `firestore:"kind" json:"kind"`
	Status   string `firestore:"status" json:"status"`
	Grant    string `firestore:"grant" json:"grant"`
	Revision int64  `firestore:"accessRevision" json:"accessRevision"`
	LastSeq  int64  `firestore:"lastSeq" json:"lastSeq"`
	Open     int    `firestore:"open" json:"open"`
	Blocking int    `firestore:"blocking" json:"blocking"`
}

type handle struct {
	Actor string `firestore:"actor" json:"actor"`
	State string `firestore:"state" json:"state"`
}

type audienceGrant struct {
	Actor string `firestore:"actor" json:"actor"`
	Grant string `firestore:"grant" json:"grant"`
}

type message struct {
	Thread        string          `firestore:"thread" json:"thread"`
	Kind          string          `firestore:"kind" json:"kind"`
	Author        string          `firestore:"author" json:"author"`
	Session       string          `firestore:"session,omitempty" json:"session,omitempty"`
	Body          string          `firestore:"body" json:"body"`
	At            time.Time       `firestore:"at" json:"at"`
	Audience      []audienceGrant `firestore:"audience,omitempty" json:"audience,omitempty"`
	Worktree      string          `firestore:"worktree,omitempty" json:"worktree,omitempty"`
	Repo          string          `firestore:"repo,omitempty" json:"repo,omitempty"`
	Task          string          `firestore:"task,omitempty" json:"task,omitempty"`
	Effort        string          `firestore:"effort,omitempty" json:"effort,omitempty"`
	Assignee      string          `firestore:"assignee,omitempty" json:"assignee,omitempty"`
	AssigneeGrant string          `firestore:"assigneeGrant,omitempty" json:"assigneeGrant,omitempty"`
	IssuingSlice  string          `firestore:"issuingSlice,omitempty" json:"issuingSlice,omitempty"`
	Blocking      bool            `firestore:"blocking,omitempty" json:"blocking,omitempty"`
	Choices       []string        `firestore:"choices,omitempty" json:"choices,omitempty"`
	Recommended   string          `firestore:"recommended,omitempty" json:"recommended,omitempty"`
	State         string          `firestore:"state,omitempty" json:"state,omitempty"`
	Terminal      string          `firestore:"terminal,omitempty" json:"terminal,omitempty"`
	DecidedBy     string          `firestore:"decidedBy,omitempty" json:"decidedBy,omitempty"`
	DecidedAt     *time.Time      `firestore:"decidedAt,omitempty" json:"decidedAt,omitempty"`
}

func (m message) context() Context {
	return Context{Worktree: m.Worktree, Repo: m.Repo, Task: m.Task, Effort: m.Effort}
}

type entry struct {
	Seq        int64      `firestore:"seq" json:"seq"`
	Thread     string     `firestore:"thread" json:"thread"`
	Direction  string     `firestore:"direction" json:"direction"`
	PendingAck bool       `firestore:"pendingAck" json:"pendingAck"`
	Unread     bool       `firestore:"unread" json:"unread"`
	Reason     string     `firestore:"reason,omitempty" json:"reason,omitempty"`
	Session    string     `firestore:"initiatingSession,omitempty" json:"initiatingSession,omitempty"`
	Worktree   string     `firestore:"worktree,omitempty" json:"worktree,omitempty"`
	Repo       string     `firestore:"repo,omitempty" json:"repo,omitempty"`
	Task       string     `firestore:"task,omitempty" json:"task,omitempty"`
	Effort     string     `firestore:"effort,omitempty" json:"effort,omitempty"`
	At         time.Time  `firestore:"at" json:"at"`
	ReadAt     *time.Time `firestore:"readAt,omitempty" json:"readAt,omitempty"`
	AckAt      *time.Time `firestore:"ackAt,omitempty" json:"ackAt,omitempty"`
}

type receipt struct {
	Actor     string    `firestore:"actor" json:"actor"`
	Operation string    `firestore:"operation" json:"operation"`
	Digest    string    `firestore:"inputDigest" json:"inputDigest"`
	Result    string    `firestore:"result" json:"result"`
	Outcome   string    `firestore:"outcome" json:"outcome"`
	At        time.Time `firestore:"at" json:"at"`
}

type allowance struct {
	Started      time.Time `firestore:"started" json:"started"`
	ChargedKiB   int       `firestore:"chargedKiB" json:"chargedKiB"`
	Posts        int       `firestore:"posts" json:"posts"`
	ReservedEnds int       `firestore:"reservedEnds" json:"reservedEnds"`
}

func boardKey(space string) *record.Key {
	return key(record.NewKeyWithID("spaces", space), "ext", "workbench")
}

func key(parent *record.Key, collection, id string) *record.Key {
	return record.NewKeyWithParentAndID(parent, collection, id)
}

func entryKey(board *record.Key, actorID, messageID string) *record.Key {
	return key(key(board, actors, actorID), entries, messageID)
}

func read[T any](ctx context.Context, tx dal.ReadTransaction, k *record.Key) (result T, err error) {
	var data envelope[T]
	err = tx.Get(ctx, record.NewRecordWithData(k, &data))
	if err != nil {
		return result, err
	}
	if data.Schema != 1 {
		return result, ErrUnavailable
	}
	return data.Value, nil
}

func dataRecord[T any](k *record.Key, value T) record.Record {
	return record.NewRecordWithData(k, &envelope[T]{Schema: 1, Value: value})
}

func chargedKiB[T any](value T, limit int) (int, error) {
	b, err := json.Marshal(envelope[T]{Schema: 1, Value: value})
	if err != nil || len(b) > limit*1024 {
		return 0, ErrInvalid
	}
	return (len(b) + 1023) / 1024, nil
}

type row[T any] struct {
	ID    string
	Value T
}

func page[T any](ctx context.Context, tx dal.ReadTransaction, parent *record.Key, collection string, builder dal.IQueryBuilder) ([]row[T], error) {
	query := builder.Limit(pageSize).SelectIntoRecord(func() record.Record {
		return record.NewRecordWithData(record.NewIncompleteKey(collection, reflect.String, parent), new(envelope[T]))
	})
	rows, err := tx.ExecuteQueryToRecordsReader(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	pageRows := make([]row[T], 0, pageSize)
	for len(pageRows) < pageSize {
		rec, err := rows.Next()
		if errors.Is(err, dal.ErrNoMoreRecords) {
			return pageRows, nil
		}
		if err != nil {
			return nil, err
		}
		value, ok := rec.Data().(*envelope[T])
		id, valid := rec.Key().ID.(string)
		if !ok || !valid || !validID(id) || value.Schema != 1 {
			return nil, ErrUnavailable
		}
		pageRows = append(pageRows, row[T]{ID: id, Value: value.Value})
	}
	return pageRows, nil
}
