package dbo4console

import (
	"time"

	"github.com/sneat-co/console/backend/const4console"
	"github.com/sneat-dev/wb/api/console"
)

// SnapshotDbo stores a validated snapshot envelope gzip-compressed as raw bytes
// so the document stays below Firestore's 1 MiB limit. History documents also
// carry ExpireAt for Firestore TTL cleanup.
type SnapshotDbo struct {
	SchemaVersion            int           `json:"schema_version" firestore:"schema_version"`
	Detail                   console.Level `json:"detail" firestore:"detail"`
	TaskKeyID                string        `json:"task_key_id,omitempty" firestore:"task_key_id,omitempty"`
	ObservedAt               time.Time     `json:"observed_at" firestore:"observed_at"`
	AcceptedAt               time.Time     `json:"accepted_at" firestore:"accepted_at"`
	ExpireAt                 time.Time     `json:"expire_at,omitempty" firestore:"expire_at,omitempty"`
	Hash                     string        `json:"hash" firestore:"hash"`
	EnvelopeGzip             []byte        `json:"envelope_gzip" firestore:"envelope_gzip"`
	RepositoriesEnvelopeGzip []byte        `json:"repositories_envelope_gzip,omitempty" firestore:"repositories_envelope_gzip,omitempty"`
}

func isValidGzipHeader(data []byte) bool {
	return len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b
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
	if !isValidGzipHeader(s.EnvelopeGzip) {
		return invalid("envelope_gzip")
	}
	if len(s.RepositoriesEnvelopeGzip) > 0 && !isValidGzipHeader(s.RepositoriesEnvelopeGzip) {
		return invalid("repositories_envelope_gzip")
	}
	if len(s.EnvelopeGzip)+len(s.RepositoriesEnvelopeGzip) > const4console.MaxStoredEnvelopeBytes {
		return invalid("envelope_gzip")
	}
	return nil
}
