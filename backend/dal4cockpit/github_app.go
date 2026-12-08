package dal4cockpit

import (
	"context"
	"strconv"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-dev/cockpit/backend/const4cockpit"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
)

// NewGitHubInstallationKey returns ext/cockpit/cockpit_github_installations/{installationID}.
func NewGitHubInstallationKey(installationID int64) *record.Key {
	return record.NewKeyWithParentAndID(
		NewGlobalExtensionKey(),
		const4cockpit.CollectionGitHubInstallations,
		strconv.FormatInt(installationID, 10),
	)
}

// NewUserGitHubInstallationsKey returns ext/cockpit/cockpit_user_github_installations/{uid}.
func NewUserGitHubInstallationsKey(uid string) *record.Key {
	return record.NewKeyWithParentAndID(
		NewGlobalExtensionKey(),
		const4cockpit.CollectionUserGitHubInstallations,
		uid,
	)
}

// NewGitHubRepoStateKey returns ext/cockpit/cockpit_github_repo_states/{owner}__{repo}.
func NewGitHubRepoStateKey(owner, repo string) *record.Key {
	docID := strings.ToLower(strings.TrimSpace(owner)) + "__" + strings.ToLower(strings.TrimSpace(repo))
	return record.NewKeyWithParentAndID(
		NewGlobalExtensionKey(),
		const4cockpit.CollectionGitHubRepoStates,
		docID,
	)
}

// GetGitHubInstallation reads a GitHubInstallation record by installation ID.
func GetGitHubInstallation(ctx context.Context, getter dal.Getter, installationID int64) (*dbo4cockpit.GitHubInstallation, bool, error) {
	return getOptional[dbo4cockpit.GitHubInstallation](ctx, getter, NewGitHubInstallationKey(installationID))
}

// SetGitHubInstallation writes a GitHubInstallation record.
func SetGitHubInstallation(ctx context.Context, setter dal.Setter, data *dbo4cockpit.GitHubInstallation) error {
	return setter.Set(ctx, record.NewRecordWithData(NewGitHubInstallationKey(data.InstallationID), data))
}

// DeleteGitHubInstallation removes a GitHubInstallation record.
func DeleteGitHubInstallation(ctx context.Context, deleter dal.Deleter, installationID int64) error {
	return deleter.Delete(ctx, NewGitHubInstallationKey(installationID))
}

// GetUserGitHubInstallations reads the linked GitHub installation IDs for a user.
func GetUserGitHubInstallations(ctx context.Context, getter dal.Getter, uid string) (dbo4cockpit.UserGitHubInstallations, error) {
	data, found, err := getOptional[dbo4cockpit.UserGitHubInstallations](ctx, getter, NewUserGitHubInstallationsKey(uid))
	if err != nil {
		return dbo4cockpit.UserGitHubInstallations{}, err
	}
	if !found || data == nil {
		return dbo4cockpit.UserGitHubInstallations{
			UserID:          uid,
			InstallationIDs: []int64{},
		}, nil
	}
	if data.InstallationIDs == nil {
		data.InstallationIDs = []int64{}
	}
	return *data, nil
}

// SetUserGitHubInstallations writes the linked GitHub installation IDs for a user.
func SetUserGitHubInstallations(ctx context.Context, setter dal.Setter, data dbo4cockpit.UserGitHubInstallations) error {
	return setter.Set(ctx, record.NewRecordWithData(NewUserGitHubInstallationsKey(data.UserID), &data))
}

// GetGitHubRepoState reads the webhook-derived state for a repository.
func GetGitHubRepoState(ctx context.Context, getter dal.Getter, owner, repo string) (*dbo4cockpit.GitHubRepoEventState, bool, error) {
	return getOptional[dbo4cockpit.GitHubRepoEventState](ctx, getter, NewGitHubRepoStateKey(owner, repo))
}

// SetGitHubRepoState writes the webhook-derived state for a repository.
func SetGitHubRepoState(ctx context.Context, setter dal.Setter, data *dbo4cockpit.GitHubRepoEventState) error {
	return setter.Set(ctx, record.NewRecordWithData(NewGitHubRepoStateKey(data.Owner, data.Repo), data))
}
