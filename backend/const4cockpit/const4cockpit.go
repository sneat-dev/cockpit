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
	KnownHost                   = "cockpit.sneat.dev"
	APIHost                     = "api.sneat.cloud"
	VerificationURI             = "https://" + KnownHost + "/connect"
	RoutePrefix                 = "/v0/cockpit"
	PathConnectGrant            = "/v0/cockpit/connect/grant"
	PathConnectDecide           = "/v0/cockpit/connect/decide"
	PathPortfolio               = "/v0/cockpit/portfolio"
	PathSavedRepositories       = "/v0/cockpit/preferences/repositories"
	PathThemePreference         = "/v0/cockpit/preferences/theme"
	PathSpaces                  = "/v0/cockpit/spaces"
	PathGitHubWebhook           = "/v0/cockpit/github/webhook"
	PathGitHubInstallations     = "/v0/cockpit/github/installations"
	PathGitHubInstallationsLink = "/v0/cockpit/github/installations/link"
	PathGitHubRepositories      = "/v0/cockpit/github/repositories"
	PathGitHubReposPrefix       = "/v0/cockpit/github/repos/"
)

// Environment variable and HTTP header names.
const (
	EnvOriginSecret            = "COCKPIT_ORIGIN_SECRET"
	EnvMachineCredentialPepper = "COCKPIT_MACHINE_CREDENTIAL_PEPPER"
	EnvMinSchemaVersion        = "COCKPIT_MIN_SCHEMA_VERSION"
	EnvAllowLocalHosts         = "COCKPIT_ALLOW_LOCAL_HOSTS"
	EnvGitHubAppID             = "SNEAT_DEV_GITHUB_APP_ID"
	EnvGitHubAppPrivateKey     = "SNEAT_DEV_GITHUB_APP_PRIVATE_KEY"
	EnvGitHubWebhookSecret     = "SNEAT_DEV_GITHUB_WEBHOOK_SECRET"
	EnvGitHubOAuthClientID     = "SNEAT_DEV_GITHUB_OAUTH_CLIENT_ID"
	EnvGitHubOAuthClientSecret = "SNEAT_DEV_GITHUB_OAUTH_CLIENT_SECRET"
	DefaultGitHubAppID         = "6107681"
	HeaderOriginSecret         = "X-Cockpit-Origin-Secret"
	HeaderCFConnectingIP       = "CF-Connecting-IP"
	HeaderGitHubEvent          = "X-GitHub-Event"
	HeaderGitHubDelivery       = "X-GitHub-Delivery"
	HeaderGitHubSignature256   = "X-Hub-Signature-256"
)

// Firestore database and collection names.
const (
	FirestoreDatabaseID               = "sneat"
	SpacesCollection                  = "spaces"
	ExtCollection                     = "ext"
	GrantsCollection                  = "cockpit_grants"
	CredentialsCollection             = "cockpit_credentials"
	MachinesCollection                = "machines"
	SharesCollection                  = "shares"
	SnapshotsCollection               = "snapshots"
	SnapshotHistoryCollection         = "cockpit_snapshot_history"
	AuditCollection                   = "audit"
	LatestSnapshotID                  = "latest"
	CollectionGitHubInstallations     = "cockpit_github_installations"
	CollectionUserGitHubInstallations = "cockpit_user_github_installations"
	CollectionGitHubRepoStates        = "cockpit_github_repo_states"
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
	// MaxGitHubWebhookBytes caps incoming GitHub webhook payloads at 1 MiB.
	MaxGitHubWebhookBytes = 1 << 20
)

// Rate limit constants (cockpit-ingest#req:rate-limits).
const (
	SnapshotRateLimitPerHour       = 12
	SnapshotRateLimitBurst         = 3
	HeartbeatRateLimitPerMinute    = 4
	ConnectStartRateLimitPerHour   = 10
	ApprovalUserRateLimitPerHour   = 30
	ApprovalIPRateLimitPerHour     = 60
	PortfolioSetupPerMinute        = 4
	PortfolioSetupBurst            = 2
	PortfolioRequestsPerMinute     = 12
	PortfolioRequestBurst          = 6
	PortfolioInstallationPerMinute = 36
	PortfolioInstallationBurst     = 18
	FleetReadRateLimitPerMinute    = 120
	FleetReadRateLimitBurst        = 20
	MaxLimiterEntries              = 100_000
)
