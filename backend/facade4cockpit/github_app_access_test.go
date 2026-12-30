package facade4cockpit_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-dev/cockpit/backend/dal4cockpit"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
)

func repositoryIDs(t *testing.T, svc *facade4cockpit.Service, uid string) (ids []int64) {
	t.Helper()
	got, err := svc.ListGitHubRepositories(t.Context(), uid)
	if err != nil {
		t.Fatal(err)
	}
	for _, repo := range got.Repositories {
		ids = append(ids, repo.ID)
	}
	return ids
}

// Installation IDs are small numbers that anyone can guess.
func TestLinkingAnInstallationOfSomeoneElseIsRefused(t *testing.T) {
	t.Parallel()
	stub := workingGitHub()
	svc, db, _, _ := newTestService(t, withGitHub(stub))
	if _, err := svc.LinkGitHubInstallation(t.Context(), "owner", 5, "code"); err != nil {
		t.Fatal(err)
	}

	stub["GET /user/installations"] = map[string]any{"installations": []any{githubInstallation(6)}}
	if _, err := svc.LinkGitHubInstallation(t.Context(), "stranger", 5, "code"); !errors.Is(err, facade4cockpit.ErrForbidden) {
		t.Fatalf("stranger's link: %v", err)
	}
	if _, err := svc.LinkGitHubInstallation(t.Context(), "stranger", 5, " "); !errors.Is(err, facade4cockpit.ErrInvalidInput) {
		t.Fatalf("link without a code: %v", err)
	}
	if ids := repositoryIDs(t, svc, "stranger"); ids != nil {
		t.Fatalf("stranger reads %v", ids)
	}
	if _, err := svc.ListGitHubRepoBranches(t.Context(), "stranger", "org", "repo", 1); !errors.Is(err, facade4cockpit.ErrForbidden) {
		t.Fatalf("stranger's branches: %v", err)
	}
	stored, _, err := dal4cockpit.GetGitHubInstallation(t.Context(), db, 5)
	if err != nil || !reflect.DeepEqual(stored.LinkedUserIDs, []string{"owner"}) {
		t.Fatalf("installation = %+v, %v", stored, err)
	}
}

func TestLinksMadeWithoutProofGiveNoAccess(t *testing.T) {
	t.Parallel()
	svc, db, _, _ := newTestService(t, withGitHub(workingGitHub()))
	if err := db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return errors.Join(
			dal4cockpit.SetGitHubInstallation(ctx, tx, &dbo4cockpit.GitHubInstallation{InstallationID: 5, AccountLogin: "org"}),
			dal4cockpit.SetUserGitHubInstallations(ctx, tx, dbo4cockpit.UserGitHubInstallations{UserID: "u1", InstallationIDs: []int64{5}}),
		)
	}); err != nil {
		t.Fatal(err)
	}
	got, err := svc.ListGitHubInstallations(t.Context(), "u1")
	if err != nil || len(got.Installations) != 0 || !reflect.DeepEqual(got.UnverifiedInstallationIDs, []int64{5}) || got.OAuthClientID != "Iv1.test" {
		t.Fatalf("before linking again: %+v, %v", got, err)
	}
	if ids := repositoryIDs(t, svc, "u1"); ids != nil {
		t.Fatalf("unproven link reads %v", ids)
	}
	if _, err = svc.ListGitHubRepoBranches(t.Context(), "u1", "org", "repo", 1); !errors.Is(err, facade4cockpit.ErrForbidden) {
		t.Fatalf("unproven link's branches: %v", err)
	}

	if _, err = svc.LinkGitHubInstallation(t.Context(), "u1", 5, "code"); err != nil {
		t.Fatal(err)
	}
	got, err = svc.ListGitHubInstallations(t.Context(), "u1")
	if err != nil || len(got.Installations) != 1 || len(got.UnverifiedInstallationIDs) != 0 {
		t.Fatalf("after linking again: %+v, %v", got, err)
	}
	if ids := repositoryIDs(t, svc, "u1"); !reflect.DeepEqual(ids, []int64{1, 2}) {
		t.Fatalf("proven link reads %v", ids)
	}
}

// The App may cover private repositories that a member of the organization
// cannot read on GitHub.
func TestMembersSeeOnlyTheRepositoriesTheyMayRead(t *testing.T) {
	t.Parallel()
	stub := workingGitHub()
	public := githubRepository(3)
	public["private"] = false
	stub["GET /user/installations/5/repositories"] = map[string]any{"repositories": []any{githubRepository(2)}}
	stub["GET /installation/repositories"] = map[string]any{"repositories": []any{githubRepository(1), githubRepository(2), public}}
	stub["GET /repos/org/repo2"] = githubRepository(2)
	stub["GET /repos/org/repo2/branches"] = []any{}
	svc, _, _, _ := newTestService(t, withGitHub(stub))
	if _, err := svc.LinkGitHubInstallation(t.Context(), "member", 5, "code"); err != nil {
		t.Fatal(err)
	}
	if ids := repositoryIDs(t, svc, "member"); !reflect.DeepEqual(ids, []int64{2, 3}) {
		t.Fatalf("member reads %v", ids)
	}
	if _, err := svc.ListGitHubRepoBranches(t.Context(), "member", "org", "repo", 1); !errors.Is(err, facade4cockpit.ErrNotFound) {
		t.Fatalf("branches of an unreadable repository: %v", err)
	}
	if _, err := svc.ListGitHubRepoBranches(t.Context(), "member", "org", "repo2", 1); err != nil {
		t.Fatalf("branches of a readable repository: %v", err)
	}
}

func TestLinkingAsksGitHubAsTheUser(t *testing.T) {
	t.Parallel()
	stub := workingGitHub()
	var form url.Values
	var authorization []string
	stub["POST /login/oauth/access_token"] = func(req *http.Request) any {
		body, _ := io.ReadAll(req.Body)
		form, _ = url.ParseQuery(string(body))
		authorization = append(authorization, req.Header.Get("Authorization"))
		return map[string]any{"access_token": "ghu"}
	}
	// The installation is on the second page.
	stub["GET /user/installations"] = func(req *http.Request) any {
		authorization = append(authorization, req.Header.Get("Authorization"))
		if req.URL.Query().Get("page") == "2" {
			suspended := githubInstallation(5)
			suspended["suspended_at"] = "2026-12-01T00:00:00Z"
			return map[string]any{"installations": []any{suspended}}
		}
		full := make([]any, 100)
		for i := range full {
			full[i] = githubInstallation(100 + i)
		}
		return map[string]any{"installations": full}
	}
	stub["GET /user/installations/5/repositories"] = http.StatusForbidden // As GitHub does while it is suspended.
	svc, _, _, _ := newTestService(t, withGitHub(stub))
	linked, err := svc.LinkGitHubInstallation(t.Context(), "u1", 5, " the-code ")
	if err != nil || !linked.Suspended || linked.AccountLogin != "org" {
		t.Fatalf("linked = %+v, %v", linked, err)
	}
	if want := (url.Values{"client_id": {"Iv1.test"}, "client_secret": {"oauth-secret"}, "code": {"the-code"}}); !reflect.DeepEqual(form, want) {
		t.Errorf("exchange form = %v", form)
	}
	if want := []string{"", "Bearer ghu", "Bearer ghu"}; !reflect.DeepEqual(authorization, want) {
		t.Errorf("authorization = %q", authorization)
	}
}

func TestLinkingNeedsBothOAuthCredentials(t *testing.T) {
	t.Parallel()
	for name, clear := range map[string]func(*facade4cockpit.GitHubAppConfig){
		"client ID":     func(c *facade4cockpit.GitHubAppConfig) { c.OAuthClientID = " " },
		"client secret": func(c *facade4cockpit.GitHubAppConfig) { c.OAuthClientSecret = "" },
	} {
		svc, _, _, _ := newTestService(t, withGitHub(workingGitHub()), func(c *facade4cockpit.Config) { clear(&c.GitHubApp) })
		if _, err := svc.LinkGitHubInstallation(t.Context(), "u1", 5, "code"); !errors.Is(err, facade4cockpit.ErrGitHubAppNotConfigured) {
			t.Errorf("without the %s: %v", name, err)
		}
		if got, err := svc.ListGitHubInstallations(t.Context(), "u1"); err != nil || !got.Configured || got.OAuthClientID != "" {
			t.Errorf("without the %s: %+v, %v", name, got, err)
		}
	}
}

// The host keeps links off. Neither the OAuth settings nor a grant saved
// earlier may turn them on.
func TestWithLinksOffASavedGrantGivesNoAccess(t *testing.T) {
	t.Parallel()
	stub := workingGitHub()
	on, db, _, _ := newTestService(t, withGitHub(stub))
	if _, err := on.LinkGitHubInstallation(t.Context(), "owner", 5, "code"); err != nil {
		t.Fatal(err)
	}
	if ids := repositoryIDs(t, on, "owner"); len(ids) == 0 {
		t.Fatal("the saved grant reads nothing even with links on")
	}

	clear(stub) // Any request to GitHub now fails the calls below.
	off, _, _, _ := newTestService(t, withGitHub(stub), func(c *facade4cockpit.Config) {
		c.DB = db
		c.GitHubApp.EnableInstallationLinks = false
	})
	got, err := off.ListGitHubInstallations(t.Context(), "owner")
	if err != nil || len(got.Installations) != 0 || got.OAuthClientID != "" || !reflect.DeepEqual(got.UnverifiedInstallationIDs, []int64{5}) {
		t.Fatalf("installations: %+v, %v", got, err)
	}
	if ids := repositoryIDs(t, off, "owner"); ids != nil {
		t.Fatalf("reads %v", ids)
	}
	if _, err := off.ListGitHubRepoBranches(t.Context(), "owner", "org", "repo", 1); !errors.Is(err, facade4cockpit.ErrForbidden) {
		t.Fatalf("branches: %v", err)
	}
	if _, err := off.LinkGitHubInstallation(t.Context(), "owner", 5, "code"); !errors.Is(err, facade4cockpit.ErrGitHubAppNotConfigured) {
		t.Fatalf("link: %v", err)
	}
}
