package dbo4cockpit

import (
	"slices"
	"strconv"
	"time"
)

// GitHubInstallation stores metadata about a Sneat.dev GitHub App installation.
type GitHubInstallation struct {
	InstallationID      int64     `firestore:"installation_id" json:"installation_id"`
	AccountLogin        string    `firestore:"account_login" json:"account_login"`
	AccountID           int64     `firestore:"account_id" json:"account_id"`
	AccountType         string    `firestore:"account_type" json:"account_type"`
	AccountAvatarURL    string    `firestore:"account_avatar_url,omitempty" json:"account_avatar_url,omitempty"`
	RepositorySelection string    `firestore:"repository_selection" json:"repository_selection"`
	Suspended           bool      `firestore:"suspended" json:"suspended"`
	LinkedUserIDs       []string  `firestore:"linked_user_ids,omitempty" json:"linked_user_ids,omitempty"`
	UpdatedAt           time.Time `firestore:"updated_at" json:"updated_at"`
}

// UserGitHubInstallations tracks the GitHub App installation IDs linked to a Sneat user.
type UserGitHubInstallations struct {
	UserID          string  `firestore:"user_id" json:"user_id"`
	InstallationIDs []int64 `firestore:"installation_ids" json:"installation_ids"`
	// Access is keyed by installation ID. An installation without an entry was
	// linked before users had to prove their access, and must not be trusted.
	Access    map[string]GitHubInstallationAccess `firestore:"access,omitempty" json:"access,omitempty"`
	UpdatedAt time.Time                           `firestore:"updated_at" json:"updated_at"`
}

// GitHubInstallationAccess is what GitHub said about a user's access to an
// installation when they linked it.
type GitHubInstallationAccess struct {
	GitHubUserID int64 `firestore:"github_user_id" json:"github_user_id"`
	// OwnsAccount means that the App is installed on the user's own account, so
	// they may read all its repositories, including later ones.
	OwnsAccount bool `firestore:"owns_account" json:"owns_account"`
	// RepositoryIDs are the repositories of someone else's account that the user
	// may read. Linking again refreshes them.
	RepositoryIDs []int64   `firestore:"repository_ids,omitempty" json:"repository_ids,omitempty"`
	VerifiedAt    time.Time `firestore:"verified_at" json:"verified_at"`
}

// CanRead reports whether the user may read a repository of the installation.
func (a GitHubInstallationAccess) CanRead(repositoryID int64, private bool) bool {
	return !private || a.OwnsAccount || slices.Contains(a.RepositoryIDs, repositoryID)
}

// GetAccess returns the proven access to an installation, if any.
func (v UserGitHubInstallations) GetAccess(installationID int64) (GitHubInstallationAccess, bool) {
	access, ok := v.Access[strconv.FormatInt(installationID, 10)]
	return access, ok
}

// SetAccess records the proven access to an installation.
func (v *UserGitHubInstallations) SetAccess(installationID int64, access GitHubInstallationAccess) {
	if v.Access == nil {
		v.Access = make(map[string]GitHubInstallationAccess, 1)
	}
	v.Access[strconv.FormatInt(installationID, 10)] = access
}

// GitHubRepoEventState stores the latest webhook-derived state for a repository.
type GitHubRepoEventState struct {
	Owner             string    `firestore:"owner" json:"owner"`
	Repo              string    `firestore:"repo" json:"repo"`
	DefaultBranch     string    `firestore:"default_branch,omitempty" json:"default_branch,omitempty"`
	LastPushSHA       string    `firestore:"last_push_sha,omitempty" json:"last_push_sha,omitempty"`
	LastPushedAt      time.Time `firestore:"last_pushed_at,omitempty" json:"last_pushed_at,omitempty"`
	LastWebhookEvent  string    `firestore:"last_webhook_event,omitempty" json:"last_webhook_event,omitempty"`
	LastDeliveryID    string    `firestore:"last_delivery_id,omitempty" json:"last_delivery_id,omitempty"`
	OpenPRCount       int       `firestore:"open_pr_count" json:"open_pr_count"`
	FailingCheckCount int       `firestore:"failing_check_count" json:"failing_check_count"`
	UpdatedAt         time.Time `firestore:"updated_at" json:"updated_at"`
}
