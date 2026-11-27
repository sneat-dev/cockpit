package dbo4desk

import (
	"time"

	"github.com/sneat-dev/wb/api/desk"
)

// GrantState tracks the lifecycle of a device-authorization grant.
type GrantState string

const (
	GrantStatePending  GrantState = "pending"
	GrantStateApproved GrantState = "approved"
	GrantStateDenied   GrantState = "denied"
	GrantStateConsumed GrantState = "consumed"
)

// Valid reports whether state is a known GrantState.
func (s GrantState) Valid() bool {
	switch s {
	case GrantStatePending, GrantStateApproved, GrantStateDenied, GrantStateConsumed:
		return true
	}
	return false
}

// GrantDbo is stored at desk_grants/{device_code_digest}.
// Neither device_code, user_code, nor any machine credential is ever stored here.
type GrantDbo struct {
	DeviceCodeDigest        string          `json:"device_code_digest" firestore:"device_code_digest"`
	UserCodeDigest          string          `json:"user_code_digest" firestore:"user_code_digest"`
	Machine                 desk.MachineRef `json:"machine" firestore:"machine"`
	WBVersion               string          `json:"wb_version" firestore:"wb_version"`
	OS                      string          `json:"os" firestore:"os"`
	Arch                    string          `json:"arch" firestore:"arch"`
	Detail                  desk.Level      `json:"detail" firestore:"detail"`
	SpaceHint               string          `json:"space_hint,omitempty" firestore:"space_hint,omitempty"`
	State                   GrantState      `json:"state" firestore:"state"`
	StartedAt               time.Time       `json:"started_at" firestore:"started_at"`
	ExpiresAt               time.Time       `json:"expires_at" firestore:"expires_at"`
	IntervalSeconds         int             `json:"interval_seconds" firestore:"interval_seconds"`
	LastPollAt              time.Time       `json:"last_poll_at,omitempty" firestore:"last_poll_at,omitempty"`
	DecidedAt               time.Time       `json:"decided_at,omitempty" firestore:"decided_at,omitempty"`
	PickupExpiresAt         time.Time       `json:"pickup_expires_at,omitempty" firestore:"pickup_expires_at,omitempty"`
	ConsumedAt              time.Time       `json:"consumed_at,omitempty" firestore:"consumed_at,omitempty"`
	DeleteAfter             time.Time       `json:"delete_after" firestore:"delete_after"`
	OwnerUserID             string          `json:"owner_user_id,omitempty" firestore:"owner_user_id,omitempty"`
	PersonalSpaceID         string          `json:"personal_space_id,omitempty" firestore:"personal_space_id,omitempty"`
	MachineKeyID            string          `json:"machine_key_id,omitempty" firestore:"machine_key_id,omitempty"`
	PendingCredentialDigest string          `json:"pending_credential_digest,omitempty" firestore:"pending_credential_digest,omitempty"`
	ApprovedShares          []desk.Share    `json:"approved_shares,omitempty" firestore:"approved_shares,omitempty"`
}

// Validate checks the grant record.
func (g *GrantDbo) Validate() error {
	if g == nil {
		return invalid("grant is nil")
	}
	if g.DeviceCodeDigest == "" || g.UserCodeDigest == "" {
		return invalid("grant digests")
	}
	if err := g.Machine.Validate(); err != nil {
		return invalid("machine: %v", err)
	}
	if g.WBVersion == "" || g.OS == "" || g.Arch == "" {
		return invalid("machine facts")
	}
	if !g.Detail.Valid() {
		return invalid("detail")
	}
	if !g.State.Valid() {
		return invalid("state")
	}
	if g.StartedAt.IsZero() || g.ExpiresAt.IsZero() || !g.ExpiresAt.After(g.StartedAt) {
		return invalid("grant times")
	}
	if g.IntervalSeconds < 1 {
		return invalid("interval_seconds")
	}
	if g.DeleteAfter.IsZero() {
		return invalid("delete_after")
	}
	return nil
}
