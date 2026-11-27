package dbo4desk

import (
	"encoding/json"
	"time"

	"github.com/sneat-dev/wb/api/desk"
)

// SnapshotDbo stores a validated snapshot envelope verbatim as sent by the machine.
type SnapshotDbo struct {
	SchemaVersion int        `json:"schema_version" firestore:"schema_version"`
	Detail        desk.Level `json:"detail" firestore:"detail"`
	TaskKeyID     string     `json:"task_key_id,omitempty" firestore:"task_key_id,omitempty"`
	ObservedAt    time.Time  `json:"observed_at" firestore:"observed_at"`
	AcceptedAt    time.Time  `json:"accepted_at" firestore:"accepted_at"`
	Hash          string     `json:"hash" firestore:"hash"`
	Envelope      string     `json:"envelope" firestore:"envelope"`
}

// Validate checks the snapshot record.
func (s *SnapshotDbo) Validate() error {
	if s == nil {
		return invalid("snapshot is nil")
	}
	if s.SchemaVersion < 1 {
		return invalid("schema_version")
	}
	if !s.Detail.Valid() {
		return invalid("detail")
	}
	if s.ObservedAt.IsZero() || s.AcceptedAt.IsZero() {
		return invalid("snapshot timestamps")
	}
	if s.Hash == "" {
		return invalid("hash")
	}
	if s.Envelope == "" || !json.Valid([]byte(s.Envelope)) {
		return invalid("envelope")
	}
	return nil
}
