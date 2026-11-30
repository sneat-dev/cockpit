package dbo4console

import (
	"time"

	"github.com/sneat-dev/wb/api/console"
)

// MachineDbo is stored at spaces/{personal}/ext/console/machines/{owner_scoped_machine_key}.
type MachineDbo struct {
	OwnerUserID              string        `json:"owner_user_id" firestore:"owner_user_id"`
	PersonalSpaceID          string        `json:"personal_space_id" firestore:"personal_space_id"`
	MachineID                string        `json:"machine_id" firestore:"machine_id"`
	Name                     string        `json:"name" firestore:"name"`
	WBVersion                string        `json:"wb_version" firestore:"wb_version"`
	OS                       string        `json:"os" firestore:"os"`
	Arch                     string        `json:"arch" firestore:"arch"`
	Detail                   console.Level `json:"detail" firestore:"detail"`
	TaskKeyID                string        `json:"task_key_id,omitempty" firestore:"task_key_id,omitempty"`
	CredentialDigest         string        `json:"credential_digest,omitempty" firestore:"credential_digest,omitempty"`
	PendingGrant             string        `json:"pending_grant,omitempty" firestore:"pending_grant,omitempty"`
	SharedSpaceIDs           []string      `json:"shared_space_ids,omitempty" firestore:"shared_space_ids,omitempty"`
	LastHeartbeatAt          time.Time     `json:"last_heartbeat_at,omitempty" firestore:"last_heartbeat_at,omitempty"`
	HeartbeatIntervalSeconds int           `json:"heartbeat_interval_seconds,omitempty" firestore:"heartbeat_interval_seconds,omitempty"`
	LastError                string        `json:"last_error,omitempty" firestore:"last_error,omitempty"`
	LastSnapshotHash         string        `json:"last_snapshot_hash,omitempty" firestore:"last_snapshot_hash,omitempty"`
	LastSnapshotAt           time.Time     `json:"last_snapshot_at,omitempty" firestore:"last_snapshot_at,omitempty"`
	CreatedAt                time.Time     `json:"created_at" firestore:"created_at"`
	UpdatedAt                time.Time     `json:"updated_at" firestore:"updated_at"`
}

// Validate checks the machine record.
func (m *MachineDbo) Validate() error {
	if m == nil {
		return invalid("machine is nil")
	}
	if m.OwnerUserID == "" || m.PersonalSpaceID == "" {
		return invalid("owner or personal_space_id")
	}
	if err := (console.MachineRef{ID: m.MachineID, Name: m.Name}).Validate(); err != nil {
		return invalid("machine ref: %v", err)
	}
	if m.WBVersion == "" || m.OS == "" || m.Arch == "" {
		return invalid("machine facts")
	}
	if !m.Detail.Valid() {
		return invalid("detail")
	}
	if m.CreatedAt.IsZero() || m.UpdatedAt.IsZero() {
		return invalid("timestamps")
	}
	return nil
}
