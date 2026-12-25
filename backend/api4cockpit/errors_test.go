package api4cockpit_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-dev/cockpit/backend/const4cockpit"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
	"github.com/sneat-dev/wb/api/cockpit"
)

// offlineDB refuses every read and transaction.
type offlineDB struct{ dal.DB }

var errOffline = errors.New("db offline")

func (offlineDB) Get(context.Context, record.Record) error { return errOffline }
func (offlineDB) RunReadwriteTransaction(context.Context, dal.RWTxWorker, ...dal.TransactionOption) error {
	return errOffline
}

func TestAccountEndpointFailures(t *testing.T) {
	t.Parallel()
	alice := map[string]string{"X-Test-User": "alice"}
	const (
		branches = const4cockpit.PathGitHubReposPrefix + "org/repo/branches"
		webhook  = const4cockpit.PathGitHubWebhook
		link     = const4cockpit.PathGitHubInstallationsLink
		theme    = const4cockpit.PathThemePreference
		repos    = const4cockpit.PathSavedRepositories
	)
	working := newTestEnv(t)
	offline := newTestEnv(t, func(c *facade4cockpit.Config) { c.DB = offlineDB{dalgo2memory.New(dalgo2memory.FirestoreProfile())} })
	for _, tc := range []struct {
		env                *testEnv
		method, path, body string
		headers            map[string]string
		status             int
		code               string
	}{
		{working, "GET", webhook, "", nil, 405, "method_not_allowed"},
		{working, "PUT", const4cockpit.PathGitHubInstallations, "", nil, 405, "method_not_allowed"},
		{working, "GET", link, "", nil, 405, "method_not_allowed"},
		{working, "POST", const4cockpit.PathGitHubRepositories, "", nil, 405, "method_not_allowed"},
		{working, "POST", branches, "", nil, 405, "method_not_allowed"},
		{working, "GET", "/v0/cockpit/portfolio", "", nil, 405, "method_not_allowed"},

		{working, "POST", link, "{}", nil, 401, "unauthorized"},
		{working, "GET", const4cockpit.PathGitHubRepositories, "", nil, 401, "unauthorized"},
		{working, "GET", branches, "", nil, 401, "unauthorized"},

		{working, "POST", webhook, strings.Repeat("x", const4cockpit.MaxGitHubWebhookBytes+1), nil, 413, ""},
		{working, "POST", link, strings.Repeat("x", 513), alice, 413, ""},
		{working, "POST", link, `{"installation_id":1,"uid":"bob"}`, alice, 422, ""},
		{working, "POST", link, `{"installation_id":1}{}`, alice, 400, "invalid_json"},
		{working, "GET", branches, "", alice, 503, "github_app_not_configured"},
		{working, "GET", const4cockpit.PathGitHubReposPrefix + "org//branches", "", alice, 404, ""},
		{working, "GET", const4cockpit.PathGitHubReposPrefix + "org/repo/tags", "", alice, 404, ""},

		{offline, "GET", const4cockpit.PathGitHubInstallations, "", alice, 500, "internal_error"},
		{offline, "GET", theme, "", alice, 500, "internal_error"},
		{offline, "PUT", theme, `{"theme":"dark"}`, alice, 500, "internal_error"},
		{offline, "GET", repos, "", alice, 500, "internal_error"},
	} {
		response, body := tc.env.doRaw(t, tc.method, tc.path, strings.NewReader(tc.body), tc.headers)
		if response.StatusCode != tc.status || !strings.Contains(string(body), tc.code) {
			t.Errorf("%s %s: got %d %s, want %d %s", tc.method, tc.path, response.StatusCode, body, tc.status, tc.code)
		}
	}
}

func TestPortfolioOpenWithoutSource(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	response, body := e.doRaw(t, "POST", "/v0/cockpit/portfolio", strings.NewReader(`{"action":"open","spaceId":"team_eng"}`), map[string]string{"X-Test-User": "alice"})
	if response.StatusCode != 200 || strings.TrimSpace(string(body)) != `{"spaceId":"team_eng"}` {
		t.Fatalf("got %d %s", response.StatusCode, body)
	}
}

func TestUnclosedJSONObjectIsMalformed(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	for body, status := range map[string]int{
		`{"schema_version":1`:  http.StatusBadRequest,
		`{"schema_version":1]`: http.StatusBadRequest,
		`{"schema_version":1}`: http.StatusUnprocessableEntity,
	} {
		if response, data := e.doRaw(t, "POST", cockpit.PathConnectStart, strings.NewReader(body), nil); response.StatusCode != status {
			t.Errorf("%s: got %d %s, want %d", body, response.StatusCode, data, status)
		}
	}
}

func TestFleetIfNoneMatchList(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	path := const4cockpit.PathSpaces + "/team_eng/fleet"
	headers := map[string]string{"X-Test-User": "alice"}
	response, body := e.doRaw(t, "GET", path, nil, headers)
	etag := response.Header.Get("ETag")
	if response.StatusCode != 200 || etag == "" {
		t.Fatalf("got %d %s", response.StatusCode, body)
	}
	for header, status := range map[string]int{
		`"other", ` + etag + `, `: http.StatusNotModified,
		`"other", , `:             http.StatusOK,
	} {
		headers["If-None-Match"] = header
		if response, _ := e.doRaw(t, "GET", path, nil, headers); response.StatusCode != status {
			t.Errorf("If-None-Match %s: got %d, want %d", header, response.StatusCode, status)
		}
	}
}
