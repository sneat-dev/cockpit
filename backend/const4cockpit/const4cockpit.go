// Package const4cockpit defines extension identifiers, collection names,
// environment variables, headers, and protocol constants for Sneat Cockpit.
package const4cockpit

import (
	"time"

	"github.com/sneat-co/sneat-go-core/coretypes"
)

// ExtensionID is the Sneat extension identifier for Cockpit.
const ExtensionID coretypes.ExtID = "cockpit"

// Host, route, and URL constants.
const (
	KnownHost             = "cockpit.sneat.dev"
	APIHost               = "api.sneat.cloud"
	VerificationURI       = "https://" + KnownHost + "/connect"
	RoutePrefix           = "/v0/cockpit"
	PathConnectGrant      = "/v0/cockpit/connect/grant"
	PathConnectDecide     = "/v0/cockpit/connect/decide"
	PathSavedRepositories = "/v0/cockpit/preferences/repositories"
	PathThemePreference   = "/v0/cockpit/preferences/theme"
	PathSpaces            = "/v0/cockpit/spaces"
)

// Environment variable and HTTP header names.
const (
	EnvOriginSecret            = "COCKPIT_ORIGIN_SECRET"
	EnvMachineCredentialPepper = "COCKPIT_MACHINE_CREDENTIAL_PEPPER"
	EnvMinSchemaVersion        = "COCKPIT_MIN_SCHEMA_VERSION"
	EnvAllowLocalHosts         = "COCKPIT_ALLOW_LOCAL_HOSTS"
	HeaderOriginSecret         = "X-Cockpit-Origin-Secret"
	HeaderCFConnectingIP       = "CF-Connecting-IP"
)

// Firestore database and collection names.
const (
	FirestoreDatabaseID       = "sneat"
	SpacesCollection          = "spaces"
	ExtCollection             = "ext"
	GrantsCollection          = "cockpit_grants"
	CredentialsCollection     = "cockpit_credentials"
	MachinesCollection        = "machines"
	SharesCollection          = "shares"
	SnapshotsCollection       = "snapshots"
	SnapshotHistoryCollection = "cockpit_snapshot_history"
	AuditCollection           = "audit"
	LatestSnapshotID          = "latest"
)

// Credential, grant, and retention constants.
const (
	CredentialPrefix                = "scc_"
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

// Rate limit constants (cockpit-ingest#req:rate-limits).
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
