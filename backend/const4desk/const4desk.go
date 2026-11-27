// Package const4desk defines extension identifiers, collection names,
// environment variables, headers, and protocol constants for Sneat Dev Desk.
package const4desk

import (
	"time"

	"github.com/sneat-co/sneat-go-core/coretypes"
)

// ExtensionID is the Sneat extension identifier for Desk.
const ExtensionID coretypes.ExtID = "desk"

// Host, route, and URL constants.
const (
	KnownHost         = "desk.sneat.dev"
	VerificationURI   = "https://desk.sneat.dev/connect"
	RoutePrefix       = "/v0/desk"
	PathConnectGrant  = "/v0/desk/connect/grant"
	PathConnectDecide = "/v0/desk/connect/decide"
)

// Environment variable and HTTP header names.
const (
	EnvOriginSecret            = "DESK_ORIGIN_SECRET"
	EnvMachineCredentialPepper = "DESK_MACHINE_CREDENTIAL_PEPPER"
	EnvMinSchemaVersion        = "DESK_MIN_SCHEMA_VERSION"
	HeaderOriginSecret         = "X-Desk-Origin-Secret"
)

// Firestore database and collection names.
const (
	FirestoreDatabaseID       = "sneat"
	SpacesCollection          = "spaces"
	ExtCollection             = "ext"
	GrantsCollection          = "desk_grants"
	CredentialsCollection     = "desk_credentials"
	MachinesCollection        = "machines"
	SharesCollection          = "shares"
	SnapshotsCollection       = "snapshots"
	SnapshotHistoryCollection = "history"
	AuditCollection           = "audit"
	LatestSnapshotID          = "latest"
)

// Credential, grant, and retention constants.
const (
	CredentialPrefix              = "sdd_"
	CredentialRandomBytes         = 32
	DeviceCodeRandomBytes         = 32
	UserCodeAlphabet              = "BCDFGHJKLMNPQRSTVWXZ"
	UserCodeLength                = 8
	DefaultPollIntervalSeconds    = 5
	SlowDownIncrementSeconds      = 5
	GrantRetentionDuration        = 24 * time.Hour
	CredentialLastUsedMinInterval = time.Hour
	HeartbeatMinWriteInterval     = time.Minute
	DefaultSnapshotHistoryDays    = 30
	MaxSnapshotHistoryDays        = 90
)

// Rate limit constants (desk-ingest#req:rate-limits).
const (
	SnapshotRateLimitPerHour     = 12
	SnapshotRateLimitBurst       = 3
	HeartbeatRateLimitPerMinute  = 4
	ConnectStartRateLimitPerHour = 10
)
