package dbo4cockpit

import "time"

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
	UserID          string    `firestore:"user_id" json:"user_id"`
	InstallationIDs []int64   `firestore:"installation_ids" json:"installation_ids"`
	UpdatedAt       time.Time `firestore:"updated_at" json:"updated_at"`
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
