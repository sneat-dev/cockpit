package dbo4console

import "time"

// AuditAction names an immutable Console audit event action (console-spaces#req:audit-log).
type AuditAction string

const (
	AuditMachineConnected    AuditAction = "machine_connected"
	AuditMachineReconnected  AuditAction = "machine_reconnected"
	AuditMachineDisconnected AuditAction = "machine_disconnected"
	AuditMachineDeleted      AuditAction = "machine_deleted"
	AuditShareCreated        AuditAction = "share_created"
	AuditShareLowered        AuditAction = "share_lowered"
	AuditShareRevoked        AuditAction = "share_revoked"
)

// AuditReasonMembershipLost records that an existing share was revoked during
// reconnect because the user no longer holds contributor+ membership in the space.
const AuditReasonMembershipLost = "membership_lost"

// Valid reports whether action is a known AuditAction.
func (a AuditAction) Valid() bool {
	switch a {
	case AuditMachineConnected,
		AuditMachineReconnected,
		AuditMachineDisconnected,
		AuditMachineDeleted,
		AuditShareCreated,
		AuditShareLowered,
		AuditShareRevoked:
		return true
	}
	return false
}

// AuditEventDbo is an append-only audit event stored at spaces/{space}/ext/console/audit/{id}.
// It never stores snapshot content, credentials, or codes.
type AuditEventDbo struct {
	ID          string      `json:"id" firestore:"id"`
	SpaceID     string      `json:"space_id" firestore:"space_id"`
	Action      AuditAction `json:"action" firestore:"action"`
	ActorUserID string      `json:"actor_user_id" firestore:"actor_user_id"`
	OccurredAt  time.Time   `json:"occurred_at" firestore:"occurred_at"`
	OwnerUserID string      `json:"owner_user_id" firestore:"owner_user_id"`
	MachineID   string      `json:"machine_id" firestore:"machine_id"`
	LevelBefore string      `json:"level_before,omitempty" firestore:"level_before,omitempty"`
	LevelAfter  string      `json:"level_after,omitempty" firestore:"level_after,omitempty"`
	ShareState  string      `json:"share_state,omitempty" firestore:"share_state,omitempty"`
	Reason      string      `json:"reason,omitempty" firestore:"reason,omitempty"`
}

// Validate checks the audit event record.
func (e *AuditEventDbo) Validate() error {
	if e == nil {
		return invalid("audit event is nil")
	}
	if e.ID == "" || e.SpaceID == "" || e.ActorUserID == "" || e.OwnerUserID == "" || e.MachineID == "" {
		return invalid("audit identity")
	}
	if !e.Action.Valid() {
		return invalid("audit action")
	}
	if e.OccurredAt.IsZero() {
		return invalid("occurred_at")
	}
	return nil
}
