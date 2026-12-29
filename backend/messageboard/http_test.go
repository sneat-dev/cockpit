package messageboard_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-go-core/extension"
	"github.com/sneat-dev/cockpit/backend/api4cockpit"
	"github.com/sneat-dev/cockpit/backend/cockpitext"
	"github.com/sneat-dev/cockpit/backend/const4cockpit"
	"github.com/sneat-dev/cockpit/backend/messageboard"
)

type fixtureIssuer struct{}

func (fixtureIssuer) Authenticate(_ context.Context, space, credential string) (messageboard.Principal, error) {
	if space != "example" {
		return messageboard.Principal{}, messageboard.ErrDenied
	}
	switch credential {
	case "fixture-browser-token":
		return messageboard.Principal{Actor: "reviewer", Browser: true}, nil
	case "fixture-authority-offline":
		return messageboard.Principal{}, messageboard.ErrUnavailable
	case "fixture-bound-agent":
		return messageboard.Principal{Actor: "builder", Session: "build-session"}, nil
	default:
		return messageboard.Principal{}, messageboard.ErrDenied
	}
}

func (fixtureIssuer) VerifyCaller(_ context.Context, _ dal.ReadTransaction, _, _ string, p messageboard.Principal, grant string) error {
	if p.Actor+"-grant" != grant {
		return messageboard.ErrDenied
	}
	return nil
}

func (fixtureIssuer) VerifyGrant(_ context.Context, _ dal.ReadTransaction, _, actor, grant string) error {
	if actor+"-grant" != grant {
		return messageboard.ErrDenied
	}
	return nil
}

func (fixtureIssuer) VerifyContext(context.Context, dal.ReadTransaction, string, string, messageboard.Context) error {
	return nil
}

type fixtureWatch struct{}

func (fixtureWatch) Watch(context.Context, string, string, string) (<-chan struct{}, func(), error) {
	return make(chan struct{}), func() {}, nil
}

func seedFixture(t *testing.T) *messageboard.Service {
	t.Helper()
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	space := record.NewKeyWithID("spaces", "example")
	board := record.NewKeyWithParentAndID(space, "ext", "workbench")
	err := db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		add := func(collection, id string, value map[string]any) error {
			return tx.Insert(ctx, record.NewRecordWithData(record.NewKeyWithParentAndID(board, collection, id),
				&map[string]any{"schema": 1, "value": value}))
		}
		for id, kind := range map[string]string{"reviewer": "human", "builder": "agent"} {
			if err := add("workbenchActors", id, map[string]any{"kind": kind, "status": "active", "grant": id + "-grant", "accessRevision": 1}); err != nil {
				return err
			}
		}
		if err := add("workbenchHandles", "mira", map[string]any{"actor": "reviewer", "state": "reserved"}); err != nil {
			return err
		}
		for i := range 16 {
			if err := add("workbenchAllowances", fmt.Sprintf("%02d", i), map[string]any{"started": time.Now().UTC().Add(-time.Hour), "chargedKiB": 1}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s, err := messageboard.New(db, fixtureIssuer{}, fixtureWatch{}, bytes.Repeat([]byte{7}, 32), "isolated-fixture", true)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestMessageBoardHTTPJourney(t *testing.T) {
	t.Setenv("COCKPIT_ALLOW_LOCAL_HOSTS", "true")
	t.Setenv("COCKPIT_MACHINE_CREDENTIAL_PEPPER", "")
	ext := cockpitext.ExtensionWithMessageBoard(seedFixture(t))
	var h http.HandlerFunc
	ext.Register(extension.NewModuleRegistrationArgs(func(method, path string, handler http.HandlerFunc) {
		if method == http.MethodGet && path == "/v0/cockpit/*path" {
			h = handler
		}
	}, nil))
	if h == nil {
		t.Fatal("Cockpit extension did not mount the pilot")
	}
	outside := httptest.NewRecorder()
	h.ServeHTTP(outside, httptest.NewRequest(http.MethodGet, "https://outside.invalid/v0/cockpit/messageboard/example/pending", nil))
	if outside.Code != http.StatusNotFound {
		t.Fatal(outside.Code)
	}
	getResponse := func(r *http.Request) *http.Response {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Result()
	}
	// The same journey can run over an OS-selected ephemeral port when socket
	// binding is available. The default tests also work in socket-free sandboxes.
	if os.Getenv("COCKPIT_MESSAGEBOARD_LOOPBACK") == "1" {
		server := httptest.NewServer(h)
		t.Cleanup(server.Close)
		getResponse = func(r *http.Request) *http.Response {
			networkRequest, err := http.NewRequestWithContext(r.Context(), r.Method, server.URL+r.URL.RequestURI(), r.Body)
			if err != nil {
				t.Fatal(err)
			}
			networkRequest.Header = r.Header
			response, err := server.Client().Do(networkRequest)
			if err != nil {
				t.Fatal(err)
			}
			return response
		}
	}
	call := func(method, path, credential, body string, status int) messageboard.Result {
		t.Helper()
		r := httptest.NewRequestWithContext(t.Context(), method, "http://localhost"+api4cockpit.MessageBoardPrefix+path, strings.NewReader(body))
		if credential != "" {
			r.Header.Set("Authorization", "Bearer "+credential)
			if credential == "fixture-bound-agent" {
				r.Header.Set("X-WB-Session-ID", "build-session")
			}
		}
		w := getResponse(r)
		defer func() { _ = w.Body.Close() }()
		data, err := io.ReadAll(w.Body)
		if err != nil {
			t.Fatal(err)
		}
		if w.StatusCode != status || w.Header.Get("Cache-Control") != "private, no-store" {
			t.Fatalf("%s %s: %d %s", method, path, w.StatusCode, data)
		}
		var result messageboard.Result
		if err := json.Unmarshal(data, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	const browser = "fixture-browser-token"
	const agent = "fixture-bound-agent"
	const board = "example/"
	call(http.MethodGet, board+"pending", "", "", 401)
	call(http.MethodGet, board+"pending", "fixture-machine-only", "", 403)
	call(http.MethodGet, board+"pending", "fixture-authority-offline", "", 503)
	call(http.MethodGet, board+"invalid", browser, "", 404)
	call(http.MethodGet, board+"too/many/path/segments", browser, "", 404)
	call(http.MethodGet, board+"pending?page=broken", browser, "", 409)
	call(http.MethodPost, board+"ask", agent, `{"unexpected":"field"}`, 400)
	call(http.MethodPost, board+"ask", agent, strings.Repeat("x", 400*1024+1), 413)
	call(http.MethodGet, board+"threads/absent/wait?timeout=99999999", browser, "", 400)
	ask := call(http.MethodPost, board+"ask", agent, `{"key":"from-cli","assignee":"mira","body":"Keep the alias?","blocking":true,"choices":["Keep","Remove"]}`, 200)
	if ask.Question == nil || ask.Receipt == nil {
		t.Fatal(ask)
	}
	path := board + "threads/" + ask.Question.ID
	thread := call(http.MethodGet, path, browser, "", 200)
	if thread.Question == nil || len(thread.Entries) != 1 {
		t.Fatal(thread)
	}
	inbox := call(http.MethodGet, board+"inbox", browser, "", 200)
	if len(inbox.Entries) != 1 || !inbox.Entries[0].Unread {
		t.Fatal(inbox)
	}
	pending := call(http.MethodGet, board+"pending", browser, "", 200)
	if pending.Counts == nil || pending.Counts.Blocking != 1 || len(pending.Questions) != 1 {
		t.Fatal(pending)
	}
	call(http.MethodPost, path+"/read", browser, `{"key":"opened"}`, 200)
	call(http.MethodPost, path+"/reply", browser, `{"key":"clarify","body":"Who uses it?"}`, 200)
	decision := call(http.MethodPost, path+"/answer", browser, `{"key":"answer","body":"Keep"}`, 200)
	if decision.Question == nil || decision.Question.Answer != "Keep" || decision.Question.State != "answered" {
		t.Fatal(decision)
	}
	conflict := call(http.MethodPost, path+"/answer", browser, `{"key":"conflict","body":"Remove"}`, 409)
	if conflict.Question == nil || conflict.Question.Answer != "Keep" {
		t.Fatal(conflict)
	}
	wait := call(http.MethodGet, path+"/wait?timeout=0", agent, "", 200)
	if wait.Question == nil || wait.Question.Answer != "Keep" || wait.Status != "answered" {
		t.Fatal(wait)
	}
	if terminal := call(http.MethodGet, board+"pending", browser, "", 200); terminal.Counts == nil || terminal.Counts.Open != 0 {
		t.Fatal(terminal)
	}
}

func TestDisabledMessageBoardRoute(t *testing.T) {
	h := api4cockpit.NewHandler(api4cockpit.HandlerOptions{})
	r := httptest.NewRequest(http.MethodGet, api4cockpit.MessageBoardPrefix+"example/pending", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	_ = cockpitext.ExtensionWithMessageBoard(nil)
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal(w.Code, w.Header())
	}
}

func TestMessageBoardRateLimit(t *testing.T) {
	h := api4cockpit.NewHandler(api4cockpit.HandlerOptions{MessageBoard: seedFixture(t)})
	for i := 0; i <= const4cockpit.FleetReadRateLimitBurst; i++ {
		r := httptest.NewRequest(http.MethodGet, api4cockpit.MessageBoardPrefix+"example/pending", nil)
		r.Header.Set("Authorization", "Bearer fixture-browser-token")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if i == const4cockpit.FleetReadRateLimitBurst {
			if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
				t.Fatalf("overflow returned %d %v", w.Code, w.Header())
			}
		} else if w.Code != http.StatusOK {
			t.Fatalf("allowance attempt %d returned %d", i, w.Code)
		}
	}
}

func TestInvalidBoardQuery(t *testing.T) {
	h := api4cockpit.NewHandler(api4cockpit.HandlerOptions{MessageBoard: seedFixture(t)})
	for _, path := range []string{"pending?session=ignored", "history?session=a&session=b", "pending?page=%2F", "pending?page=a&page=b", "threads/fake/wait?timeout=0&timeout=1", "threads/fake/wait?timeout=-0"} {
		r := httptest.NewRequest(http.MethodGet, api4cockpit.MessageBoardPrefix+"example/"+path, nil)
		r.Header.Set("Authorization", "Bearer fixture-browser-token")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s returned %d", path, w.Code)
		}
	}
}

func TestHTTPAgentSessionAssertion(t *testing.T) {
	h := api4cockpit.NewHandler(api4cockpit.HandlerOptions{MessageBoard: seedFixture(t)})
	for _, tc := range []struct {
		name, credential string
		values           []string
		status           int
	}{
		{"missing", "fixture-bound-agent", nil, 403},
		{"wrong", "fixture-bound-agent", []string{"other-session"}, 403},
		{"duplicate", "fixture-bound-agent", []string{"build-session", "build-session"}, 403},
		{"matching", "fixture-bound-agent", []string{"build-session"}, 200},
		{"browser cannot assert", "fixture-browser-token", []string{"build-session"}, 403},
		{"assertion alone", "unknown-bearer", []string{"build-session"}, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, api4cockpit.MessageBoardPrefix+"example/pending", nil)
			r.Header.Set("Authorization", "Bearer "+tc.credential)
			for _, value := range tc.values {
				r.Header.Add("X-WB-Session-ID", value)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("%d: %s", w.Code, w.Body)
			}
		})
	}
	ask := func(session string) int {
		r := httptest.NewRequest(http.MethodPost, api4cockpit.MessageBoardPrefix+"example/ask", strings.NewReader(`{"key":"same-key","assignee":"mira","body":"Keep it?"}`))
		r.Header.Set("Authorization", "Bearer fixture-bound-agent")
		r.Header.Set("X-WB-Session-ID", session)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if session == "build-session" && strings.Contains(w.Body.String(), `"replay":true`) {
			t.Fatal("mismatched session caused an effect")
		}
		return w.Code
	}
	if ask("different") != 403 || ask("build-session") != 200 {
		t.Fatal("session assertion did not fence writes")
	}
}
