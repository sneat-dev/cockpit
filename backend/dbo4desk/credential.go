package dbo4desk

import (
	"time"

	"github.com/sneat-dev/wb/api/desk"
)

// RevokedReason records why a credential was revoked.
type RevokedReason string

const (
	RevokedReasonNone            RevokedReason = ""
	RevokedReasonDisconnected    RevokedReason = "disconnected"
	RevokedReasonReconnected     RevokedReason = "reconnected"
	RevokedReasonDeleted         RevokedReason = "deleted"
	RevokedReasonAccountDisabled RevokedReason = "account_disabled"
	RevokedReasonExpired         RevokedReason = "expired"
)

// CredentialDbo is stored at desk_credentials/{credential_digest}.
// The plaintext credential is never stored.
type CredentialDbo struct {
	Digest          string        `json:"digest" firestore:"digest"`
	OwnerUserID     string        `json:"owner_user_id" firestore:"owner_user_id"`
	PersonalSpaceID string        `json:"personal_space_id" firestore:"personal_space_id"`
	MachineID       string        `json:"machine_id" firestore:"machine_id"`
	MachineKeyID    string        `json:"machine_key_id" firestore:"machine_key_id"`
	Scopes          []desk.Scope  `json:"scopes" firestore:"scopes"`
	IssuedAt        time.Time     `json:"issued_at" firestore:"issued_at"`
	LastUsedAt      time.Time     `json:"last_used_at,omitempty" firestore:"last_used_at,omitempty"`
	Revoked         bool          `json:"revoked" firestore:"revoked"`
	RevokedReason   RevokedReason `json:"revoked_reason,omitempty" firestore:"revoked_reason,omitempty"`
	RevokedAt       time.Time     `json:"revoked_at,omitempty" firestore:"revoked_at,omitempty"`
}

// HasScope reports whether the credential carries scope.
func (c *CredentialDbo) HasScope(scope desk.Scope) bool {
	if c == nil {
		return false
	}
	for _, s := range c.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}

// Validate checks the credential record.
func (c *CredentialDbo) Validate() error {
	if c == nil {
		return invalid("credential is nil")
	}
	if c.Digest == "" || c.OwnerUserID == "" || c.PersonalSpaceID == "" || c.MachineID == "" || c.MachineKeyID == "" {
		return invalid("credential identity")
	}
	if len(c.Scopes) == 0 {
		return invalid("credential scopes")
	}
	if c.IssuedAt.IsZero() {
		return invalid("credential issued_at")
	}
	return nil
}
