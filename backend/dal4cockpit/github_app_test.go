package dal4cockpit_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-dev/cockpit/backend/dal4cockpit"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
)

func TestGitHubAndPreferenceRecords(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	for got, want := range map[string]string{
		dal4cockpit.NewGitHubInstallationKey(5).String():            "ext/cockpit/cockpit_github_installations/5",
		dal4cockpit.NewUserGitHubInstallationsKey("u1").String():    "ext/cockpit/cockpit_user_github_installations/u1",
		dal4cockpit.NewGitHubRepoStateKey(" Org", "Repo ").String(): "ext/cockpit/cockpit_github_repo_states/org__repo",
	} {
		if got != want {
			t.Errorf("key %q, want %q", got, want)
		}
	}

	noInstallations := dbo4cockpit.UserGitHubInstallations{UserID: "u1", InstallationIDs: []int64{}}
	if got, err := dal4cockpit.GetUserGitHubInstallations(ctx, db, "u1"); err != nil || !reflect.DeepEqual(got, noInstallations) {
		t.Errorf("no stored installations: %+v, %v", got, err)
	}
	if got, err := dal4cockpit.GetThemePreference(ctx, db, "u1"); err != nil || got.Theme != "" {
		t.Errorf("no stored theme: %+v, %v", got, err)
	}
	if got, err := dal4cockpit.GetSavedRepositories(ctx, db, "u1"); err != nil || got.Repositories == nil {
		t.Errorf("no stored repositories: %#v, %v", got, err)
	}

	installation := dbo4cockpit.GitHubInstallation{InstallationID: 5, AccountLogin: "org"}
	state := dbo4cockpit.GitHubRepoEventState{Owner: "Org", Repo: "Repo", OpenPRCount: 3}
	if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return errors.Join(
			dal4cockpit.SetGitHubInstallation(ctx, tx, &installation),
			dal4cockpit.SetUserGitHubInstallations(ctx, tx, dbo4cockpit.UserGitHubInstallations{UserID: "u1"}),
			dal4cockpit.SetGitHubRepoState(ctx, tx, &state),
			dal4cockpit.SetThemePreference(ctx, tx, "u1", dbo4cockpit.ThemePreference{Theme: "dark"}),
		)
	}); err != nil {
		t.Fatal(err)
	}
	if got, found, err := dal4cockpit.GetGitHubInstallation(ctx, db, 5); err != nil || !found || got.AccountLogin != "org" {
		t.Errorf("installation: %+v, %v, %v", got, found, err)
	}
	// Firestore decodes a stored empty array into a nil slice.
	if got, err := dal4cockpit.GetUserGitHubInstallations(ctx, db, "u1"); err != nil || !reflect.DeepEqual(got, noInstallations) {
		t.Errorf("user installations: %#v, %v", got, err)
	}
	if got, found, err := dal4cockpit.GetGitHubRepoState(ctx, db, "org", "repo"); err != nil || !found || got.OpenPRCount != 3 {
		t.Errorf("repository state: %+v, %v, %v", got, found, err)
	}
	if got, err := dal4cockpit.GetThemePreference(ctx, db, "u1"); err != nil || got.Theme != "dark" {
		t.Errorf("theme: %+v, %v", got, err)
	}
	if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return dal4cockpit.DeleteGitHubInstallation(ctx, tx, 5)
	}); err != nil {
		t.Fatal(err)
	}
	if _, found, err := dal4cockpit.GetGitHubInstallation(ctx, db, 5); err != nil || found {
		t.Errorf("deleted installation: found=%v, %v", found, err)
	}

	boom := failingSession{getErr: errors.New("boom")}
	_, installations := dal4cockpit.GetUserGitHubInstallations(ctx, boom, "u1")
	_, theme := dal4cockpit.GetThemePreference(ctx, boom, "u1")
	_, repositories := dal4cockpit.GetSavedRepositories(ctx, boom, "u1")
	for name, err := range map[string]error{"installations": installations, "theme": theme, "repositories": repositories} {
		if !errors.Is(err, boom.getErr) {
			t.Errorf("%s: got %v, want boom", name, err)
		}
	}
}
