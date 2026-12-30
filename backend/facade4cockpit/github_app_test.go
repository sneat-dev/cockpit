package facade4cockpit_test

import (
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/sneat-dev/cockpit/backend/dal4cockpit"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
)

func generateTestRSAKeys(t *testing.T) (*rsa.PrivateKey, string, string) {
	t.Helper()
	return newTestRSAKeys()
}

// newTestRSAKeys returns one key pair for the whole test binary: generating it is slow.
func newTestRSAKeys() (*rsa.PrivateKey, string, string) {
	keys := testRSAKeys()
	return keys.key, keys.pkcs1, keys.pkcs8
}

type rsaKeys struct {
	key          *rsa.PrivateKey
	pkcs1, pkcs8 string
}

var testRSAKeys = sync.OnceValue(func() rsaKeys {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		panic(err)
	}
	return rsaKeys{
		key:   key,
		pkcs1: string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})),
		pkcs8: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8})),
	}
})

func signWebhook(secret, payload []byte) string {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write(payload)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

type recordingPushIndexer struct {
	events []facade4cockpit.PushEvent
}

func (r *recordingPushIndexer) OnPush(_ context.Context, event facade4cockpit.PushEvent) {
	r.events = append(r.events, event)
}

type stepClock struct {
	now time.Time
}

func (c *stepClock) Now() time.Time { return c.now }

func TestParseRSAPrivateKeyPEMAndSignJWT(t *testing.T) {
	t.Parallel()
	key, pkcs1PEM, pkcs8PEM := generateTestRSAKeys(t)

	for _, tc := range []struct {
		name string
		pem  string
	}{
		{name: "pkcs1", pem: pkcs1PEM},
		{name: "pkcs8", pem: pkcs8PEM},
		{name: "escaped newlines", pem: strings.ReplaceAll(strings.TrimSpace(pkcs1PEM), "\n", `\n`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := facade4cockpit.ParseRSAPrivateKeyPEM(tc.pem)
			if err != nil {
				t.Fatalf("ParseRSAPrivateKeyPEM(%s): %v", tc.name, err)
			}
			now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
			token, err := facade4cockpit.SignGitHubAppJWT("6107681", parsed, now)
			if err != nil {
				t.Fatalf("SignGitHubAppJWT: %v", err)
			}
			parts := strings.Split(token, ".")
			if len(parts) != 3 {
				t.Fatalf("expected 3 JWT parts, got %d", len(parts))
			}
			sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
			if err != nil {
				t.Fatalf("decode signature: %v", err)
			}
			digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
			if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, digest[:], sigBytes); err != nil {
				t.Fatalf("VerifyPKCS1v15 failed: %v", err)
			}
			payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
			if err != nil {
				t.Fatalf("decode payload: %v", err)
			}
			var claims map[string]any
			if err := json.Unmarshal(payloadBytes, &claims); err != nil {
				t.Fatalf("unmarshal claims: %v", err)
			}
			if claims["iss"] != "6107681" {
				t.Fatalf("iss=%v want 6107681", claims["iss"])
			}
		})
	}
}

func TestVerifyGitHubWebhookSignature(t *testing.T) {
	t.Parallel()
	secret := []byte("super-secret-webhook-key")
	payload := []byte(`{"zen":"Keep it logically awesome."}`)
	valid := signWebhook(secret, payload)

	if !facade4cockpit.VerifyGitHubWebhookSignature(secret, payload, valid) {
		t.Fatal("expected valid signature to pass")
	}
	if facade4cockpit.VerifyGitHubWebhookSignature(secret, payload, "sha256="+strings.Repeat("0", 64)) {
		t.Fatal("expected wrong signature to fail")
	}
	if facade4cockpit.VerifyGitHubWebhookSignature(secret, payload, "sha1=deadbeef") {
		t.Fatal("expected non-sha256 prefix to fail")
	}
	if facade4cockpit.VerifyGitHubWebhookSignature(nil, payload, valid) {
		t.Fatal("expected empty secret to fail")
	}
}

func TestGitHubWebhookLifecycleAndPushIndexer(t *testing.T) {
	t.Parallel()
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	clk := &stepClock{now: time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)}
	indexer := &recordingPushIndexer{}
	secret := []byte("whsec_test_123")

	svc, err := facade4cockpit.NewService(facade4cockpit.Config{
		DB:     db,
		Pepper: make([]byte, 32),
		Clock:  clk,
		GitHubApp: facade4cockpit.GitHubAppConfig{
			WebhookSecret: string(secret),
			PushIndexer:   indexer,
		},
	})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	ctx := t.Context()

	// Invalid signature is rejected.
	if _, err := svc.HandleGitHubWebhook(ctx, "ping", "d-0", "sha256=bad", []byte(`{}`)); !errors.Is(err, facade4cockpit.ErrInvalidWebhookSignature) {
		t.Fatalf("expected ErrInvalidWebhookSignature, got %v", err)
	}

	// installation created -> stored.
	createdPayload := []byte(`{"action":"created","installation":{"id":9001,"account":{"id":42,"login":"sneat-dev","type":"Organization"},"repository_selection":"all"}}`)
	if res, err := svc.HandleGitHubWebhook(ctx, "installation", "d-1", signWebhook(secret, createdPayload), createdPayload); err != nil || !res.Handled {
		t.Fatalf("installation created: res=%+v err=%v", res, err)
	}
	inst, found, err := dal4cockpit.GetGitHubInstallation(ctx, db, 9001)
	if err != nil || !found || inst.AccountLogin != "sneat-dev" || inst.Suspended {
		t.Fatalf("stored installation: inst=%+v found=%v err=%v", inst, found, err)
	}

	// installation suspend -> marked suspended.
	suspendPayload := []byte(`{"action":"suspend","installation":{"id":9001,"account":{"id":42,"login":"sneat-dev","type":"Organization"},"repository_selection":"all"}}`)
	if res, err := svc.HandleGitHubWebhook(ctx, "installation", "d-2", signWebhook(secret, suspendPayload), suspendPayload); err != nil || !res.Handled {
		t.Fatalf("installation suspend: res=%+v err=%v", res, err)
	}
	inst, _, _ = dal4cockpit.GetGitHubInstallation(ctx, db, 9001)
	if !inst.Suspended {
		t.Fatal("expected installation to be suspended")
	}

	// push -> updates repo event state and invokes PushIndexer.
	pushPayload := []byte(`{"ref":"refs/heads/main","before":"aaa","after":"bbb123","installation":{"id":9001},"repository":{"name":"cockpit","full_name":"sneat-dev/cockpit","default_branch":"main","owner":{"login":"sneat-dev"}}}`)
	if res, err := svc.HandleGitHubWebhook(ctx, "push", "d-3", signWebhook(secret, pushPayload), pushPayload); err != nil || !res.Handled {
		t.Fatalf("push webhook: res=%+v err=%v", res, err)
	}
	state, found, err := dal4cockpit.GetGitHubRepoState(ctx, db, "sneat-dev", "cockpit")
	if err != nil || !found || state.LastPushSHA != "bbb123" || state.LastWebhookEvent != "push" {
		t.Fatalf("repo state after push: state=%+v found=%v err=%v", state, found, err)
	}
	if len(indexer.events) != 1 || indexer.events[0].AfterSHA != "bbb123" || indexer.events[0].Owner != "sneat-dev" {
		t.Fatalf("push indexer events=%+v", indexer.events)
	}

	// pull_request opened & check_suite failure.
	prPayload := []byte(`{"action":"opened","repository":{"name":"cockpit","owner":{"login":"sneat-dev"}}}`)
	if res, err := svc.HandleGitHubWebhook(ctx, "pull_request", "d-4", signWebhook(secret, prPayload), prPayload); err != nil || !res.Handled {
		t.Fatalf("pull_request webhook: res=%+v err=%v", res, err)
	}
	csPayload := []byte(`{"action":"completed","check_suite":{"conclusion":"failure"},"repository":{"name":"cockpit","owner":{"login":"sneat-dev"}}}`)
	if res, err := svc.HandleGitHubWebhook(ctx, "check_suite", "d-5", signWebhook(secret, csPayload), csPayload); err != nil || !res.Handled {
		t.Fatalf("check_suite webhook: res=%+v err=%v", res, err)
	}
	state, _, _ = dal4cockpit.GetGitHubRepoState(ctx, db, "sneat-dev", "cockpit")
	if state.OpenPRCount != 1 || state.FailingCheckCount != 1 {
		t.Fatalf("expected OpenPRCount=1 FailingCheckCount=1, got %+v", state)
	}

	// Unhandled event -> acknowledged (err=nil) and marked Handled=false with action extracted.
	starPayload := []byte(`{"action":"created","starred_at":"2026-12-07T15:00:00Z"}`)
	starRes, err := svc.HandleGitHubWebhook(ctx, "star", "d-star", signWebhook(secret, starPayload), starPayload)
	if err != nil {
		t.Fatalf("unhandled star webhook: %v", err)
	}
	if starRes.Handled || starRes.EventType != "star" || starRes.Action != "created" {
		t.Fatalf("unhandled star result=%+v want Handled=false EventType=star Action=created", starRes)
	}

	// installation deleted -> removed.
	delPayload := []byte(`{"action":"deleted","installation":{"id":9001,"account":{"id":42,"login":"sneat-dev","type":"Organization"}}}`)
	if res, err := svc.HandleGitHubWebhook(ctx, "installation", "d-6", signWebhook(secret, delPayload), delPayload); err != nil || !res.Handled {
		t.Fatalf("installation deleted: res=%+v err=%v", res, err)
	}
	if _, found, _ := dal4cockpit.GetGitHubInstallation(ctx, db, 9001); found {
		t.Fatal("expected deleted installation to be removed")
	}
}

func TestLinkListRepositoriesAndBranchesWithTokenCache(t *testing.T) {
	t.Parallel()
	_, _, pkcs8PEM := generateTestRSAKeys(t)
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	clk := &stepClock{now: time.Date(2026, 12, 7, 16, 0, 0, 0, time.UTC)}
	var tokenMints atomic.Int32

	ghServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/user/installations":
			_ = json.NewEncoder(w).Encode(map[string]any{"installations": []any{map[string]any{
				"id":                   777,
				"repository_selection": "all",
				"account": map[string]any{
					"id":         101,
					"login":      "sneat-dev",
					"type":       "Organization",
					"avatar_url": "https://avatars.githubusercontent.com/u/101",
				},
			}}})
		case r.Method == http.MethodPost && r.URL.Path == "/login/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ghu"})
		case r.URL.Path == "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 42})
		case r.URL.Path == "/user/installations/777/repositories":
			_ = json.NewEncoder(w).Encode(map[string]any{"repositories": []map[string]any{{"id": 5001}}})
		case r.URL.Path == "/repos/sneat-dev/cockpit":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 5001, "private": true})
		case r.Method == http.MethodPost && r.URL.Path == "/app/installations/777/access_tokens":
			count := tokenMints.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"token":      "ghs_token_" + string(rune('0'+count)),
				"expires_at": clk.Now().Add(time.Hour).Format(time.RFC3339),
			})
		case r.Method == http.MethodGet && r.URL.Path == "/installation/repositories":
			if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ghs_token_") {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"total_count": 1,
				"repositories": []map[string]any{
					{
						"id":             5001,
						"name":           "cockpit",
						"full_name":      "sneat-dev/cockpit",
						"private":        true,
						"description":    "Sneat Cockpit",
						"html_url":       "https://github.com/sneat-dev/cockpit",
						"default_branch": "main",
						"language":       "TypeScript",
						"owner": map[string]any{
							"id":    101,
							"login": "sneat-dev",
							"type":  "Organization",
						},
					},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/sneat-dev/cockpit/branches":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"name": "main", "commit": map[string]string{"sha": "abc123"}, "protected": true},
				{"name": "feat/github-app", "commit": map[string]string{"sha": "def456"}, "protected": false},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghServer.Close()

	svc, err := facade4cockpit.NewService(facade4cockpit.Config{
		DB:     db,
		Pepper: make([]byte, 32),
		Clock:  clk,
		GitHubApp: facade4cockpit.GitHubAppConfig{
			AppID:                   "6107681",
			PrivateKeyPEM:           pkcs8PEM,
			APIBaseURL:              ghServer.URL,
			EnableInstallationLinks: true,
			OAuthClientID:           "Iv1.test", OAuthClientSecret: "secret", OAuthBaseURL: ghServer.URL,
			HTTPClient: ghServer.Client(),
		},
	})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	ctx := t.Context()
	linked, err := svc.LinkGitHubInstallation(ctx, "user-alice", 777, "code")
	if err != nil {
		t.Fatalf("LinkGitHubInstallation: %v", err)
	}
	if linked.AccountLogin != "sneat-dev" || linked.InstallationID != 777 {
		t.Fatalf("unexpected linked installation: %+v", linked)
	}

	// List installations.
	insts, err := svc.ListGitHubInstallations(ctx, "user-alice")
	if err != nil || !insts.Configured || len(insts.Installations) != 1 {
		t.Fatalf("ListGitHubInstallations: %+v err=%v", insts, err)
	}

	// List repositories (mints 1st installation token).
	repos, err := svc.ListGitHubRepositories(ctx, "user-alice")
	if err != nil || len(repos.Repositories) != 1 || !repos.Repositories[0].Private {
		t.Fatalf("ListGitHubRepositories: %+v err=%v", repos, err)
	}

	// List branches reuses cached token (still 1 mint).
	branches, err := svc.ListGitHubRepoBranches(ctx, "user-alice", "sneat-dev", "cockpit", 1)
	if err != nil || len(branches.Branches) != 2 || branches.Branches[0].Name != "main" {
		t.Fatalf("ListGitHubRepoBranches: %+v err=%v", branches, err)
	}
	if tokenMints.Load() != 1 {
		t.Fatalf("expected 1 token mint (cached), got %d", tokenMints.Load())
	}

	// Advance clock to <5m remaining -> refreshes token.
	clk.now = clk.now.Add(56 * time.Minute)
	if _, err := svc.ListGitHubRepoBranches(ctx, "user-alice", "sneat-dev", "cockpit", 1); err != nil {
		t.Fatalf("ListGitHubRepoBranches after expiry: %v", err)
	}
	if tokenMints.Load() != 2 {
		t.Fatalf("expected 2 token mints after refresh margin, got %d", tokenMints.Load())
	}

	// Unauthorized org -> ErrForbidden.
	if _, err := svc.ListGitHubRepoBranches(ctx, "user-alice", "other-org", "secret", 1); !errors.Is(err, facade4cockpit.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for unlinked org, got %v", err)
	}
}
