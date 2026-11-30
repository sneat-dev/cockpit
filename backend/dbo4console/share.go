package dbo4console

import (
	"time"

	"github.com/sneat-dev/wb/api/console"
)

// ShareState is the stored lifecycle state of a share (console-spaces#req:share-record).
type ShareState string

const (
	ShareStatePending ShareState = ShareState(console.SharePending)
	ShareStateActive  ShareState = ShareState(console.ShareActive)
	ShareStateRevoked ShareState = "revoked"
)

// Valid reports whether state is a valid stored share state.
func (s ShareState) Valid() bool {
	switch s {
	case ShareStatePending, ShareStateActive, ShareStateRevoked:
		return true
	}
	return false
}

// ShareDbo is stored at spaces/{space}/ext/console/shares/{owner_scoped_machine_key}.
type ShareDbo struct {
	OwnerUserID  string             `json:"owner_user_id" firestore:"owner_user_id"`
	MachineID    string             `json:"machine_id" firestore:"machine_id"`
	MachineKeyID string             `json:"machine_key_id" firestore:"machine_key_id"`
	SpaceID      string             `json:"space_id" firestore:"space_id"`
	Level        console.ShareLevel `json:"level" firestore:"level"`
	State        ShareState         `json:"state" firestore:"state"`
	CreatedBy    string             `json:"created_by" firestore:"created_by"`
	CreatedAt    time.Time          `json:"created_at" firestore:"created_at"`
	ConfirmedBy  string             `json:"confirmed_by,omitempty" firestore:"confirmed_by,omitempty"`
	ConfirmedAt  time.Time          `json:"confirmed_at,omitempty" firestore:"confirmed_at,omitempty"`
	UpdatedAt    time.Time          `json:"updated_at" firestore:"updated_at"`
}

// Validate checks the share record.
func (s *ShareDbo) Validate() error {
	if s == nil {
		return invalid("share is nil")
	}
	if s.OwnerUserID == "" || s.MachineID == "" || s.MachineKeyID == "" || s.SpaceID == "" {
		return invalid("share identity")
	}
	if !s.Level.Valid() {
		return invalid("share level")
	}
	if !s.State.Valid() {
		return invalid("share state")
	}
	if s.CreatedBy == "" || s.CreatedAt.IsZero() || s.UpdatedAt.IsZero() {
		return invalid("share timestamps")
	}
	return nil
}
