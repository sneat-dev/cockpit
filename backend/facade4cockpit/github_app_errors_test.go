package facade4cockpit_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-dev/cockpit/backend/dal4cockpit"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
)

func TestGitHubAppKeyErrors(t *testing.T) {
	t.Parallel()
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ecDER, err := x509.MarshalPKCS8PrivateKey(ecKey)
	if err != nil {
		t.Fatal(err)
	}
	encode := func(der []byte) string {
		return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	}
	for input, want := range map[string]string{
		" \n":                  "empty private key PEM",
		"not PEM":              "invalid PEM block",
		encode([]byte("junk")): "parse private key: ",
		encode(ecDER):          "private key is not RSA",
	} {
		if key, err := facade4cockpit.ParseRSAPrivateKeyPEM(input); key != nil || err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%q: got key=%v err=%v, want %q", input, key, err, want)
		}
	}

	for _, appID := range []string{"", "1"} {
		if _, err := facade4cockpit.SignGitHubAppJWT(appID, nil, time.Now()); !errors.Is(err, facade4cockpit.ErrGitHubAppNotConfigured) {
			t.Errorf("app %q without a key: %v", appID, err)
		}
	}
	// A key too small to hold a SHA-256 signature.
	tiny := &rsa.PrivateKey{PublicKey: rsa.PublicKey{N: big.NewInt(3233), E: 17}, D: big.NewInt(413), Primes: []*big.Int{big.NewInt(61), big.NewInt(53)}}
	if token, err := facade4cockpit.SignGitHubAppJWT("1", tiny, time.Now()); err == nil || token != "" {
		t.Errorf("tiny key signed %q, %v", token, err)
	}
	if facade4cockpit.VerifyGitHubWebhookSignature([]byte("s"), nil, "sha256="+strings.Repeat("z", 64)) {
		t.Error("accepted a signature that is not hexadecimal")
	}
}

func postWebhook(svc *facade4cockpit.Service, event, payload string) error {
	_, err := svc.HandleGitHubWebhook(context.Background(), event, "delivery-"+event, signWebhook([]byte("whsec"), []byte(payload)), []byte(payload))
	return err
}

func TestGitHubWebhookRejectsBadPayloads(t *testing.T) {
	t.Parallel()
	svc, _, _, _ := newTestService(t, withGitHub(nil))
	for _, event := range []string{"installation", "installation_repositories", "push", "create", "delete", "pull_request", "pull_request_review", "check_suite", "repository"} {
		for _, payload := range []string{"{", "{}", `{"repository":{"full_name":"no-slash"}}`} {
			if err := postWebhook(svc, event, payload); !errors.Is(err, facade4cockpit.ErrInvalidInput) {
				t.Errorf("%s %s: got %v, want ErrInvalidInput", event, payload, err)
			}
		}
	}
	unconfigured, _, _, _ := newTestService(t)
	if err := postWebhook(unconfigured, "ping", "{}"); !errors.Is(err, facade4cockpit.ErrGitHubAppNotConfigured) {
		t.Errorf("unconfigured webhook: %v", err)
	}
	if err := postWebhook(svc, "ping", "{}"); err != nil {
		t.Errorf("ping: %v", err)
	}
}

func TestGitHubRepoEventCounters(t *testing.T) {
	t.Parallel()
	svc, db, _, _ := newTestService(t, withGitHub(nil))
	pr := func(action string) string {
		return `{"action":"` + action + `","repository":{"full_name":" org / repo ","default_branch":"trunk"}}`
	}
	suite := func(conclusion string) string {
		return `{"action":"completed","check_suite":{"conclusion":"` + conclusion + `"},"repository":{"full_name":"org/repo"}}`
	}
	for i, step := range []struct {
		event, payload string
		prs, failing   int
	}{
		{"pull_request", pr("closed"), 0, 0},
		{"pull_request", pr("opened"), 1, 0},
		{"pull_request", pr("reopened"), 2, 0},
		{"pull_request", pr("labeled"), 2, 0},
		{"pull_request", pr("closed"), 1, 0},
		{"pull_request_review", pr("opened"), 1, 0},
		{"check_suite", suite("success"), 1, 0},
		{"check_suite", suite("timed_out"), 1, 1},
		{"check_suite", suite("action_required"), 1, 2},
		{"check_suite", suite("neutral"), 1, 2},
		{"check_suite", strings.Replace(suite("failure"), "completed", "requested", 1), 1, 2},
		{"check_suite", suite("success"), 1, 1},
		{"repository", pr("renamed"), 1, 1},
	} {
		if err := postWebhook(svc, step.event, step.payload); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		state, found, err := dal4cockpit.GetGitHubRepoState(t.Context(), db, "org", "repo")
		if err != nil || !found {
			t.Fatalf("step %d: found=%v err=%v", i, found, err)
		}
		if state.OpenPRCount != step.prs || state.FailingCheckCount != step.failing || state.DefaultBranch != "trunk" ||
			state.LastWebhookEvent != step.event || state.LastDeliveryID != "delivery-"+step.event {
			t.Errorf("step %d %s: unexpected state %+v", i, step.event, state)
		}
	}
}

func TestGitHubPushNamesTheRepositoryForTheIndexer(t *testing.T) {
	t.Parallel()
	indexer := &recordingPushIndexer{}
	svc, _, _, _ := newTestService(t, withGitHub(nil), func(c *facade4cockpit.Config) { c.GitHubApp.PushIndexer = indexer })
	if err := postWebhook(svc, "push", `{"repository":{"name":"repo","owner":{"login":"org"}}}`); err != nil {
		t.Fatal(err)
	}
	if len(indexer.events) != 1 || indexer.events[0].FullName != "org/repo" {
		t.Fatalf("unexpected events: %+v", indexer.events)
	}
}

func TestGitHubInstallationWebhooks(t *testing.T) {
	t.Parallel()
	svc, db, _, _ := newTestService(t, withGitHub(nil))
	for i, step := range []struct {
		event, payload, selection string
		suspended                 bool
	}{
		// GitHub can deliver the repositories event before the installation event.
		{"installation_repositories", `{"installation":{"id":5,"repository_selection":"all","account":{"id":7,"login":"org"}}}`, "all", false},
		{"installation_repositories", `{"repository_selection":"selected","installation":{"id":5,"repository_selection":"all"}}`, "selected", false},
		{"installation_repositories", `{"installation":{"id":5}}`, "selected", false},
		{"installation", `{"action":"created","installation":{"id":5,"suspended_at":"2026-12-01T00:00:00Z","account":{"id":7,"login":"org"}}}`, "", true},
		{"installation", `{"action":"unsuspend","installation":{"id":5,"suspended_at":"2026-12-01T00:00:00Z","account":{"id":7,"login":"org"}}}`, "", false},
	} {
		if err := postWebhook(svc, step.event, step.payload); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		got, found, err := dal4cockpit.GetGitHubInstallation(t.Context(), db, 5)
		if err != nil || !found || got.AccountLogin != "org" || got.AccountID != 7 || got.RepositorySelection != step.selection || got.Suspended != step.suspended {
			t.Errorf("step %d: found=%v err=%v installation=%+v", i, found, err, got)
		}
	}
}

func TestGitHubStorageFaults(t *testing.T) {
	t.Parallel()
	const installation = `{"action":"created","installation":{"id":5,"account":{"id":7,"login":"org"}}}`
	const pullRequest = `{"action":"opened","repository":{"full_name":"org/repo"}}`
	ctx := t.Context()
	seed := func(svc *facade4cockpit.Service, _ *fakeClock) error {
		_, err := svc.LinkGitHubInstallation(ctx, "u1", 5, "code")
		return err
	}
	for name, run := range map[string]func(*facade4cockpit.Service, *fakeClock) error{
		"installation": func(svc *facade4cockpit.Service, _ *fakeClock) error {
			return postWebhook(svc, "installation", installation)
		},
		"installation deleted": func(svc *facade4cockpit.Service, _ *fakeClock) error {
			return postWebhook(svc, "installation", strings.Replace(installation, "created", "deleted", 1))
		},
		"installation_repositories": func(svc *facade4cockpit.Service, _ *fakeClock) error {
			return postWebhook(svc, "installation_repositories", installation)
		},
		"push": func(svc *facade4cockpit.Service, _ *fakeClock) error { return postWebhook(svc, "push", pullRequest) },
		"pull_request": func(svc *facade4cockpit.Service, _ *fakeClock) error {
			return postWebhook(svc, "pull_request", pullRequest)
		},
		"link": seed,
		"list": func(svc *facade4cockpit.Service, _ *fakeClock) error {
			_, err := svc.ListGitHubInstallations(ctx, "u1")
			return err
		},
		"branches": func(svc *facade4cockpit.Service, _ *fakeClock) error {
			_, err := svc.ListGitHubRepoBranches(ctx, "u1", "org", "repo", 1)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sweepStorageFaults(t, seed, run, withGitHub(workingGitHub()))
		})
	}
}

// workingGitHub serves installation 5 of org, which has the private repositories
// 1 and 2. Everyone who signs in may read both.
func workingGitHub() githubStub {
	return githubStub{
		"POST /login/oauth/access_token":          map[string]any{"access_token": "ghu"},
		"GET /user":                               map[string]any{"id": 42, "login": "someone"},
		"GET /user/installations":                 map[string]any{"installations": []any{githubInstallation(5)}},
		"GET /user/installations/5/repositories":  map[string]any{"repositories": []any{githubRepository(1), githubRepository(2)}},
		"GET /repos/org/repo":                     githubRepository(1),
		"POST /app/installations/5/access_tokens": map[string]any{"token": "ghs", "expires_at": "2030-01-01T00:00:00Z"},
		"GET /installation/repositories":          map[string]any{"repositories": []any{githubRepository(1), githubRepository(2)}},
		"GET /repos/org/repo/branches":            []any{},
	}
}

func githubInstallation(id int) map[string]any {
	return map[string]any{"id": id, "account": map[string]any{"id": 7, "login": "org", "type": "Organization"}}
}

func githubRepository(id int) map[string]any {
	return map[string]any{"id": id, "private": true, "name": fmt.Sprintf("repo%d", id), "owner": map[string]any{"login": "org"}}
}

func TestLinkGitHubInstallationKeepsOtherUsers(t *testing.T) {
	t.Parallel()
	svc, db, _, _ := newTestService(t, withGitHub(workingGitHub()))
	for _, uid := range []string{"u1", "u2", "u1"} {
		if _, err := svc.LinkGitHubInstallation(t.Context(), uid, 5, "code"); err != nil {
			t.Fatal(err)
		}
	}
	stored, _, err := dal4cockpit.GetGitHubInstallation(t.Context(), db, 5)
	if err != nil || !reflect.DeepEqual(stored.LinkedUserIDs, []string{"u1", "u2"}) {
		t.Fatalf("linked users: %+v, %v", stored, err)
	}
	user, err := dal4cockpit.GetUserGitHubInstallations(t.Context(), db, "u1")
	if err != nil || !reflect.DeepEqual(user.InstallationIDs, []int64{5}) {
		t.Fatalf("user installations: %+v, %v", user, err)
	}
}

func TestGitHubCallsRejectBadRequests(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	configured, _, _, _ := newTestService(t, withGitHub(workingGitHub()))
	unconfigured, _, _, _ := newTestService(t)
	calls := map[string]func(svc *facade4cockpit.Service, uid string) error{
		"link": func(svc *facade4cockpit.Service, uid string) error {
			_, err := svc.LinkGitHubInstallation(ctx, uid, 5, "code")
			return err
		},
		"repositories": func(svc *facade4cockpit.Service, uid string) error {
			_, err := svc.ListGitHubRepositories(ctx, uid)
			return err
		},
		"branches": func(svc *facade4cockpit.Service, uid string) error {
			_, err := svc.ListGitHubRepoBranches(ctx, uid, "org", "repo", 1)
			return err
		},
	}
	for name, call := range calls {
		if err := call(configured, "a/b"); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
			t.Errorf("%s with a bad user: %v", name, err)
		}
		if err := call(unconfigured, "u1"); !errors.Is(err, facade4cockpit.ErrGitHubAppNotConfigured) {
			t.Errorf("%s without an app: %v", name, err)
		}
	}
	if _, err := configured.ListGitHubInstallations(ctx, ""); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Errorf("installations with a bad user: %v", err)
	}
	if _, err := configured.LinkGitHubInstallation(ctx, "u1", 0, "code"); !errors.Is(err, facade4cockpit.ErrInvalidInput) {
		t.Errorf("installation 0: %v", err)
	}
	if _, err := configured.ListGitHubRepoBranches(ctx, "u1", "org", "..", 1); !errors.Is(err, facade4cockpit.ErrInvalidInput) {
		t.Errorf("repository ..: %v", err)
	}
}

func TestListGitHubRepositories(t *testing.T) {
	t.Parallel()
	stub := workingGitHub()
	stub["GET /user/installations"] = map[string]any{"installations": []any{githubInstallation(5), githubInstallation(6)}}
	// The user owns the account, so GitHub is not asked for each repository.
	stub["GET /user"] = map[string]any{"id": 7}
	stub["POST /app/installations/6/access_tokens"] = map[string]any{"token": "ghs6"}
	// 100 repositories make a full page; the second page repeats the last one.
	var pages []string
	stub["GET /installation/repositories"] = func(req *http.Request) any {
		page := req.URL.Query().Get("page")
		pages = append(pages, page)
		if page == "2" {
			return map[string]any{"repositories": []any{githubRepository(100), githubRepository(101)}}
		}
		full := make([]any, 100)
		for i := range full {
			full[i] = githubRepository(i + 1)
		}
		return map[string]any{"repositories": full}
	}
	svc, db, _, _ := newTestService(t, withGitHub(stub))
	for _, id := range []int64{5, 6} {
		if _, err := svc.LinkGitHubInstallation(t.Context(), "u1", id, "code"); err != nil {
			t.Fatal(err)
		}
	}
	if err := postWebhook(svc, "installation", `{"action":"suspend","installation":{"id":6,"account":{"login":"org"}}}`); err != nil {
		t.Fatal(err)
	}
	if err := postWebhook(svc, "push", `{"after":"abc","repository":{"full_name":"org/repo2"}}`); err != nil {
		t.Fatal(err)
	}
	// A link can outlive its installation.
	if err := db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		user, err := dal4cockpit.GetUserGitHubInstallations(ctx, tx, "u1")
		user.InstallationIDs = []int64{404, 5, 6}
		return errors.Join(err, dal4cockpit.SetUserGitHubInstallations(ctx, tx, user))
	}); err != nil {
		t.Fatal(err)
	}
	got, err := svc.ListGitHubRepositories(t.Context(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Installations) != 2 || len(got.Repositories) != 101 || !reflect.DeepEqual(pages, []string{"1", "2"}) {
		t.Fatalf("installations=%d repositories=%d pages=%v", len(got.Installations), len(got.Repositories), pages)
	}
	if state := got.Repositories[1].EventState; state == nil || state.LastPushSHA != "abc" || got.Repositories[0].EventState != nil {
		t.Fatalf("event state was not attached to repo2: %+v", state)
	}
	branches, err := svc.ListGitHubRepoBranches(t.Context(), "u1", "org", "repo", -1)
	if err != nil || branches.Page != 1 || branches.HasMore {
		t.Fatalf("page below 1: %+v, %v", branches, err)
	}
}

func TestGitHubUpstreamErrors(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	const (
		exchange     = "POST /login/oauth/access_token"
		user         = "GET /user"
		installation = "GET /user/installations"
		readable     = "GET /user/installations/5/repositories"
		repository   = "GET /repos/org/repo"
		token        = "POST /app/installations/5/access_tokens"
		repositories = "GET /installation/repositories"
		branches     = "GET /repos/org/repo/branches"
	)
	link := func(svc *facade4cockpit.Service) error {
		_, err := svc.LinkGitHubInstallation(ctx, "u1", 5, "code")
		return err
	}
	listRepos := func(svc *facade4cockpit.Service) error { _, err := svc.ListGitHubRepositories(ctx, "u1"); return err }
	listBranches := func(svc *facade4cockpit.Service) error {
		_, err := svc.ListGitHubRepoBranches(ctx, "u1", "org", "repo", 1)
		return err
	}
	for name, tc := range map[string]struct {
		endpoint string
		reply    any
		call     func(*facade4cockpit.Service) error
		want     error
		text     string
	}{
		"link refused":         {installation, http.StatusNotFound, link, facade4cockpit.ErrNotFound, "not found"},
		"link connection":      {installation, errInjected, link, facade4cockpit.ErrGitHubUpstream, "injected failure"},
		"link body":            {installation, failingReader{}, link, facade4cockpit.ErrGitHubUpstream, "read body"},
		"link malformed":       {installation, "{", link, facade4cockpit.ErrGitHubUpstream, "decode response"},
		"code refused":         {exchange, map[string]any{"error": "bad_verification_code"}, link, facade4cockpit.ErrGitHubCodeRejected, "code rejected"},
		"code secret":          {exchange, map[string]any{"error": "incorrect_client_credentials"}, link, facade4cockpit.ErrGitHubUpstream, "incorrect_client_credentials"},
		"code no token":        {exchange, "{}", link, facade4cockpit.ErrGitHubUpstream, "refused"},
		"code status":          {exchange, http.StatusBadGateway, link, facade4cockpit.ErrGitHubUpstream, "status 502"},
		"code malformed":       {exchange, "{", link, facade4cockpit.ErrGitHubUpstream, "decode OAuth response"},
		"code connection":      {exchange, errInjected, link, facade4cockpit.ErrGitHubUpstream, "injected failure"},
		"user listing":         {user, http.StatusBadGateway, link, facade4cockpit.ErrGitHubUpstream, "status 502"},
		"user unknown":         {user, "{}", link, facade4cockpit.ErrGitHubUpstream, "upstream"},
		"readable listing":     {readable, http.StatusBadGateway, link, facade4cockpit.ErrGitHubUpstream, "status 502"},
		"branches repository":  {repository, http.StatusNotFound, listBranches, facade4cockpit.ErrNotFound, "not found"},
		"branches incomplete":  {repository, "{}", listBranches, facade4cockpit.ErrNotFound, "not found"},
		"repositories token":   {token, http.StatusBadGateway, listRepos, facade4cockpit.ErrGitHubUpstream, "status 502"},
		"repositories empty":   {token, "{}", listRepos, facade4cockpit.ErrGitHubUpstream, "upstream"},
		"repositories listing": {repositories, http.StatusBadGateway, listRepos, facade4cockpit.ErrGitHubUpstream, "status 502"},
		"branches token":       {token, http.StatusBadGateway, listBranches, facade4cockpit.ErrGitHubUpstream, "status 502"},
		"branches listing":     {branches, http.StatusBadGateway, listBranches, facade4cockpit.ErrGitHubUpstream, "status 502"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stub := workingGitHub()
			svc, _, _, _ := newTestService(t, withGitHub(stub))
			if err := link(svc); err != nil {
				t.Fatal(err)
			}
			stub[tc.endpoint] = tc.reply
			if err := tc.call(svc); !errors.Is(err, tc.want) || !strings.Contains(err.Error(), tc.text) {
				t.Fatalf("got %v, want %v with %q", err, tc.want, tc.text)
			}
		})
	}
	malformed, _, _, _ := newTestService(t, withGitHub(nil), func(c *facade4cockpit.Config) { c.GitHubApp.OAuthBaseURL = "://" })
	if err := link(malformed); err == nil || errors.Is(err, facade4cockpit.ErrGitHubUpstream) {
		t.Fatalf("malformed OAuth URL: %v", err)
	}
}

func TestListGitHubRepositoriesNeedsTheInstallations(t *testing.T) {
	t.Parallel()
	svc, _, _, _ := newTestService(t, withGitHub(workingGitHub()), func(c *facade4cockpit.Config) {
		c.DB = &faultDB{DB: c.DB, failAt: 1, err: errInjected}
	})
	if _, err := svc.ListGitHubRepositories(t.Context(), "u1"); !errors.Is(err, errInjected) {
		t.Fatalf("got %v, want the storage failure", err)
	}
}

func TestInstallationTokenWithoutExpiryIsCachedForAnHour(t *testing.T) {
	t.Parallel()
	stub := workingGitHub()
	mints := 0
	stub["POST /app/installations/5/access_tokens"] = func(*http.Request) any {
		mints++
		return map[string]any{"token": "ghs"}
	}
	svc, _, clock, _ := newTestService(t, withGitHub(stub))
	if _, err := svc.LinkGitHubInstallation(t.Context(), "u1", 5, "code"); err != nil {
		t.Fatal(err)
	}
	for i, want := range []int{1, 1, 2} {
		if _, err := svc.ListGitHubRepositories(t.Context(), "u1"); err != nil {
			t.Fatal(err)
		}
		if mints != want {
			t.Fatalf("call %d: %d tokens minted, want %d", i, mints, want)
		}
		clock.Advance(30 * time.Minute)
	}
}
