package api4cockpit_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/sneat-dev/cockpit/backend/api4cockpit"
	"github.com/sneat-dev/cockpit/backend/const4cockpit"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
)

func TestGitHubAppRoutesUnconfiguredReturns503(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)

	// Webhook without webhook secret -> 503 github_app_not_configured.
	resp, body := e.doRaw(t, http.MethodPost, const4cockpit.PathGitHubWebhook, strings.NewReader(`{}`), map[string]string{
		const4cockpit.HeaderGitHubEvent: "ping",
	})
	if resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(string(body), "github_app_not_configured") {
		t.Fatalf("webhook unconfigured: status=%d body=%s", resp.StatusCode, body)
	}

	// Installations GET returns 200 with configured=false and empty installations.
	resp, body = e.doRaw(t, http.MethodGet, const4cockpit.PathGitHubInstallations, nil, map[string]string{"X-Test-User": "alice"})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"configured":false`) {
		t.Fatalf("installations unconfigured: status=%d body=%s", resp.StatusCode, body)
	}

	// Link POST -> 503 github_app_not_configured.
	resp, body = e.doRaw(t, http.MethodPost, const4cockpit.PathGitHubInstallationsLink, strings.NewReader(`{"installation_id":123,"code":"c"}`), map[string]string{"X-Test-User": "alice"})
	if resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(string(body), "github_app_not_configured") {
		t.Fatalf("link unconfigured: status=%d body=%s", resp.StatusCode, body)
	}

	// Repositories GET -> 503 github_app_not_configured.
	resp, body = e.doRaw(t, http.MethodGet, const4cockpit.PathGitHubRepositories, nil, map[string]string{"X-Test-User": "alice"})
	if resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(string(body), "github_app_not_configured") {
		t.Fatalf("repositories unconfigured: status=%d body=%s", resp.StatusCode, body)
	}
}

func TestGitHubAppRoutesEndToEnd(t *testing.T) {
	t.Parallel()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	})
	webhookSecret := "whsec_api_test"

	ghServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/user/installations":
			_ = json.NewEncoder(w).Encode(map[string]any{"installations": []any{map[string]any{
				"id":                   555,
				"repository_selection": "selected",
				"account":              map[string]any{"id": 9, "login": "sneat-co", "type": "Organization"},
			}}})
		case r.Method == http.MethodPost && r.URL.Path == "/login/oauth/access_token":
			if r.FormValue("code") == "used" {
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "bad_verification_code"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ghu"})
		case r.URL.Path == "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 42})
		case r.URL.Path == "/user/installations/555/repositories":
			_ = json.NewEncoder(w).Encode(map[string]any{"repositories": []map[string]any{{"id": 1}}})
		case r.URL.Path == "/repos/sneat-co/sneat-go":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 1, "private": true})
		case r.Method == http.MethodPost && r.URL.Path == "/app/installations/555/access_tokens":
			_ = json.NewEncoder(w).Encode(map[string]any{"token": "ghs_test"})
		case r.Method == http.MethodGet && r.URL.Path == "/installation/repositories":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"total_count": 1,
				"repositories": []map[string]any{
					{
						"id":             1,
						"name":           "sneat-go",
						"full_name":      "sneat-co/sneat-go",
						"private":        true,
						"html_url":       "https://github.com/sneat-co/sneat-go",
						"default_branch": "main",
						"owner":          map[string]any{"id": 9, "login": "sneat-co", "type": "Organization"},
					},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/sneat-co/sneat-go/branches":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"name": "main", "commit": map[string]string{"sha": "111"}, "protected": true},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghServer.Close()

	svc, err := facade4cockpit.NewService(facade4cockpit.Config{
		DB:     dalgo2memory.New(dalgo2memory.FirestoreProfile()),
		Pepper: make([]byte, 32),
		GitHubApp: facade4cockpit.GitHubAppConfig{
			AppID:                   "6107681",
			PrivateKeyPEM:           string(pemBytes),
			WebhookSecret:           webhookSecret,
			APIBaseURL:              ghServer.URL,
			EnableInstallationLinks: true,
			OAuthClientID:           "Iv1.test", OAuthClientSecret: "secret", OAuthBaseURL: ghServer.URL,
			HTTPClient: ghServer.Client(),
		},
	})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	var logBuf bytes.Buffer
	handler := api4cockpit.NewHandler(api4cockpit.HandlerOptions{
		Service: svc,
		Viewer:  headerViewer{},
		Logger:  slog.New(slog.NewJSONHandler(&logBuf, nil)),
	})

	do := func(method, path, user, body string, headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if user != "" {
			req.Header.Set("X-Test-User", user)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Signed webhook succeeds; unsigned fails with 401.
	payload := `{"zen":"ok"}`
	mac := hmac.New(sha256.New, []byte(webhookSecret))
	_, _ = mac.Write([]byte(payload))
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	if rec := do(http.MethodPost, const4cockpit.PathGitHubWebhook, "", payload, map[string]string{
		const4cockpit.HeaderGitHubEvent: "ping",
	}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unsigned webhook status=%d want 401", rec.Code)
	}
	if rec := do(http.MethodPost, const4cockpit.PathGitHubWebhook, "", payload, map[string]string{
		const4cockpit.HeaderGitHubEvent:        "ping",
		const4cockpit.HeaderGitHubDelivery:     "deliv-1",
		const4cockpit.HeaderGitHubSignature256: sig,
	}); rec.Code != http.StatusOK {
		t.Fatalf("signed webhook status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(logBuf.String(), "cockpit github webhook discarded") {
		t.Fatalf("handled ping event should not emit discarded log: %s", logBuf.String())
	}

	// Signed unhandled webhook returns 200 OK and emits dedicated searchable log line.
	starPayload := `{"action":"created"}`
	starMac := hmac.New(sha256.New, []byte(webhookSecret))
	_, _ = starMac.Write([]byte(starPayload))
	starSig := "sha256=" + hex.EncodeToString(starMac.Sum(nil))
	if rec := do(http.MethodPost, const4cockpit.PathGitHubWebhook, "", starPayload, map[string]string{
		const4cockpit.HeaderGitHubEvent:        "star",
		const4cockpit.HeaderGitHubDelivery:     "deliv-star-1",
		const4cockpit.HeaderGitHubSignature256: starSig,
	}); rec.Code != http.StatusOK {
		t.Fatalf("signed unhandled webhook status=%d body=%s", rec.Code, rec.Body.String())
	}
	logs := logBuf.String()
	for _, want := range []string{
		`"msg":"cockpit github webhook discarded"`,
		`"event_type":"star"`,
		`"action":"created"`,
		`"delivery_id":"deliv-star-1"`,
	} {
		if !strings.Contains(logs, want) {
			t.Fatalf("expected discarded webhook log to contain %s, got: %s", want, logs)
		}
	}

	// Unauthenticated viewer routes -> 401.
	if rec := do(http.MethodGet, const4cockpit.PathGitHubInstallations, "", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth installations status=%d want 401", rec.Code)
	}

	// A used sign-in code tells the browser to start again.
	rec := do(http.MethodPost, const4cockpit.PathGitHubInstallationsLink, "alice", `{"installation_id":555,"code":"used"}`, nil)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "github_code_rejected") {
		t.Fatalf("used code status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Link installation.
	rec = do(http.MethodPost, const4cockpit.PathGitHubInstallationsLink, "alice", `{"installation_id":555,"code":"c"}`, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"account_login":"sneat-co"`) {
		t.Fatalf("link status=%d body=%s", rec.Code, rec.Body.String())
	}

	// List repositories.
	rec = do(http.MethodGet, const4cockpit.PathGitHubRepositories, "alice", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"full_name":"sneat-co/sneat-go"`) {
		t.Fatalf("repositories status=%d body=%s", rec.Code, rec.Body.String())
	}

	// List branches.
	rec = do(http.MethodGet, const4cockpit.PathGitHubReposPrefix+"sneat-co/sneat-go/branches?page=1", "alice", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"main"`) {
		t.Fatalf("branches status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Invalid page -> 400.
	if rec := do(http.MethodGet, const4cockpit.PathGitHubReposPrefix+"sneat-co/sneat-go/branches?page=0", "alice", "", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid page status=%d want 400", rec.Code)
	}
}
