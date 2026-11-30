// Package const4console defines extension identifiers, collection names,
// environment variables, headers, and protocol constants for Sneat Dev Console.
package const4console

import (
	"time"

	"github.com/sneat-co/sneat-go-core/coretypes"
)

// ExtensionID is the Sneat extension identifier for Console.
const ExtensionID coretypes.ExtID = "console"

// Host, route, and URL constants.
const (
	KnownHost         = "console.sneat.dev"
	VerificationURI   = "https://console.sneat.dev/connect"
	RoutePrefix       = "/v0/console"
	PathConnectGrant  = "/v0/console/connect/grant"
	PathConnectDecide = "/v0/console/connect/decide"
	PathSpaces        = "/v0/console/spaces"
)

// Environment variable and HTTP header names.
const (
	EnvOriginSecret            = "CONSOLE_ORIGIN_SECRET"
	EnvMachineCredentialPepper = "CONSOLE_MACHINE_CREDENTIAL_PEPPER"
	EnvMinSchemaVersion        = "CONSOLE_MIN_SCHEMA_VERSION"
	EnvAllowLocalHosts         = "CONSOLE_ALLOW_LOCAL_HOSTS"
	HeaderOriginSecret         = "X-Console-Origin-Secret"
	HeaderCFConnectingIP       = "CF-Connecting-IP"
)

// Firestore database and collection names.
const (
	FirestoreDatabaseID       = "sneat"
	SpacesCollection          = "spaces"
	ExtCollection             = "ext"
	GrantsCollection          = "console_grants"
	CredentialsCollection     = "console_credentials"
	MachinesCollection        = "machines"
	SharesCollection          = "shares"
	SnapshotsCollection       = "snapshots"
	SnapshotHistoryCollection = "console_snapshot_history"
	AuditCollection           = "audit"
	LatestSnapshotID          = "latest"
)

// Credential, grant, and retention constants.
const (
	CredentialPrefix                = "sdd_"
	CredentialRandomBytes           = 32
	DeviceCodeRandomBytes           = 32
	UserCodeAlphabet                = "BCDFGHJKLMNPQRSTVWXZ"
	UserCodeLength                  = 8
	DefaultPollIntervalSeconds      = 5
	SlowDownIncrementSeconds        = 5
	GrantRetentionDuration          = 24 * time.Hour
	CredentialLastUsedMinInterval   = time.Hour
	HeartbeatMinWriteInterval       = time.Minute
	DefaultHeartbeatIntervalSeconds = 300
	StaleHeartbeatWindow            = 24 * time.Hour
	DefaultSnapshotHistoryDays      = 30
	MaxSnapshotHistoryDays          = 90
	// MaxStoredEnvelopeBytes caps the gzip-compressed envelope stored inside a
	// Firestore snapshot document so the whole document stays safely under
	// Firestore's 1 MiB document limit.
	MaxStoredEnvelopeBytes = 900 << 10
	AccountStatusCacheTTL  = 10 * time.Minute
	InitRetryInterval      = 5 * time.Second
	// MaxCleanupBatchSize bounds the number of deletes per Firestore transaction
	// (safely under Firestore's 500-operation transaction limit).
	MaxCleanupBatchSize = 400
)

// Rate limit constants (console-ingest#req:rate-limits).
const (
	SnapshotRateLimitPerHour     = 12
	SnapshotRateLimitBurst       = 3
	HeartbeatRateLimitPerMinute  = 4
	ConnectStartRateLimitPerHour = 10
	ApprovalUserRateLimitPerHour = 30
	ApprovalIPRateLimitPerHour   = 60
	FleetReadRateLimitPerMinute  = 120
	FleetReadRateLimitBurst      = 20
	MaxLimiterEntries            = 100_000
)
