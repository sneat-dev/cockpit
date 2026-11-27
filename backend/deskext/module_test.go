package deskext

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"cloud.google.com/go/firestore"
	"firebase.google.com/go/v4/auth"
	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/sneat-go-core/extension"
	"github.com/sneat-co/sneat-go-host/firebasehost"
	"github.com/sneat-dev/desk/backend/const4desk"
	"github.com/sneat-dev/wb/api/desk"
)

func TestExtensionRegistrationAndKnownHosts(t *testing.T) {
	t.Parallel()
	ext := Extension()
	if ext.ID() != const4desk.ExtensionID {
		t.Fatalf("ID()=%q want %q", ext.ID(), const4desk.ExtensionID)
	}
	if !slices.Equal(ext.KnownHosts(), []string{const4desk.KnownHost}) {
		t.Fatalf("KnownHosts()=%v", ext.KnownHosts())
	}

	var registered []string
	args := extension.NewModuleRegistrationArgs(func(method, path string, handler http.HandlerFunc) {
		if handler == nil {
			t.Fatalf("nil handler for %s %s", method, path)
		}
		registered = append(registered, method+" "+path)
	}, nil)
	ext.Register(args)

	want := []string{
		"GET /v0/desk/*path",
		"POST /v0/desk/*path",
		"PUT /v0/desk/*path",
		"DELETE /v0/desk/*path",
		"OPTIONS /v0/desk/*path",
	}
	if !slices.Equal(registered, want) {
		t.Fatalf("registered=%v want %v", registered, want)
	}
}

func TestAllowedRequestHostAndOriginSecret(t *testing.T) {
	t.Parallel()
	secret := []byte("top-secret-origin-token")

	cases := []struct {
		name          string
		host          string
		forwardedHost string
		originHeader  string
		secret        []byte
		want          bool
	}{
		{name: "localhost allowed without secret", host: "localhost:8080", secret: secret, want: true},
		{name: "127.0.0.1 allowed without secret", host: "127.0.0.1:9000", secret: secret, want: true},
		{name: "ipv6 loopback allowed", host: "[::1]:8080", secret: secret, want: true},
		{name: "local-api.sneat.ws allowed", host: "local-api.sneat.ws", secret: secret, want: true},
		{name: "desk host with valid secret", host: "desk.sneat.dev", originHeader: "top-secret-origin-token", secret: secret, want: true},
		{name: "desk host with port and valid secret", host: "DESK.SNEAT.DEV:443", originHeader: "top-secret-origin-token", secret: secret, want: true},
		{name: "desk host with wrong secret", host: "desk.sneat.dev", originHeader: "wrong", secret: secret, want: false},
		{name: "desk host with empty expected secret", host: "desk.sneat.dev", originHeader: "", secret: nil, want: false},
		{name: "cloud run forwarded desk host with valid secret", host: "sneat-api-abc.a.run.app", forwardedHost: "desk.sneat.dev", originHeader: "top-secret-origin-token", secret: secret, want: true},
		{name: "cloud run forwarded comma-separated host rejected", host: "sneat-api-abc.a.run.app", forwardedHost: "desk.sneat.dev,evil.example", originHeader: "top-secret-origin-token", secret: secret, want: false},
		{name: "cloud run forwarded wrong host rejected", host: "sneat-api-abc.a.run.app", forwardedHost: "sneat.work", originHeader: "top-secret-origin-token", secret: secret, want: false},
		{name: "cloud run missing secret rejected", host: "sneat-api-abc.a.run.app", forwardedHost: "desk.sneat.dev", secret: secret, want: false},
		{name: "unknown host rejected", host: "example.com", originHeader: "top-secret-origin-token", secret: secret, want: false},
	}

	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest(http.MethodGet, "https://desk.sneat.dev/v0/desk/machines/self", nil)
			req.Host = tc.host
			if tc.forwardedHost != "" {
				req.Header.Set("X-Forwarded-Host", tc.forwardedHost)
			}
			if tc.originHeader != "" {
				req.Header.Set(const4desk.HeaderOriginSecret, tc.originHeader)
			}
			if got := AllowedRequestHost(req, tc.secret); got != tc.want {
				t.Fatalf("AllowedRequestHost=%v want %v", got, tc.want)
			}
			rec := httptest.NewRecorder()
			WrapWithHostCheck(inner, tc.secret).ServeHTTP(rec, req)
			wantCode := http.StatusNotFound
			if tc.want {
				wantCode = http.StatusOK
			}
			if rec.Code != wantCode {
				t.Fatalf("status=%d want %d", rec.Code, wantCode)
			}
		})
	}
}

func TestMachineCredentialPepperAndMinSchemaFromEnv(t *testing.T) {
	t.Parallel()
	valid32 := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0xab}, 32))
	short16 := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0xab}, 16))

	if got := MachineCredentialPepperFromEnv(func(string) string { return "" }); got != nil {
		t.Fatalf("expected nil for empty pepper, got %v", got)
	}
	if got := MachineCredentialPepperFromEnv(func(string) string { return "not-base64!!!" }); got != nil {
		t.Fatalf("expected nil for invalid base64, got %v", got)
	}
	if got := MachineCredentialPepperFromEnv(func(string) string { return short16 }); got != nil {
		t.Fatalf("expected nil for short pepper, got %v", got)
	}
	if got := MachineCredentialPepperFromEnv(func(string) string { return "  " + valid32 + "\n" }); len(got) != 32 {
		t.Fatalf("expected 32-byte pepper, got len %d", len(got))
	}

	if got := MinSchemaVersionFromEnv(func(string) string { return "" }); got != desk.SchemaVersion {
		t.Fatalf("empty env=%d want %d", got, desk.SchemaVersion)
	}
	if got := MinSchemaVersionFromEnv(func(string) string { return "abc" }); got != desk.SchemaVersion {
		t.Fatalf("invalid env=%d want %d", got, desk.SchemaVersion)
	}
	if got := MinSchemaVersionFromEnv(func(string) string { return "0" }); got != desk.SchemaVersion {
		t.Fatalf("zero env=%d want %d", got, desk.SchemaVersion)
	}
	if got := MinSchemaVersionFromEnv(func(string) string { return " 2 " }); got != 2 {
		t.Fatalf("valid env=%d want 2", got)
	}
}

func TestFirebaseViewerResolver(t *testing.T) {
	t.Parallel()

	okResolver := FirebaseViewerResolver{
		verify: func(_ context.Context, getToken firebasehost.TokenStrProvider, checkRevoked bool) (*auth.Token, error) {
			tok, err := getToken()
			if err != nil || !checkRevoked || tok != "good-id-token" {
				return nil, errors.New("bad token")
			}
			return &auth.Token{UID: "user-42"}, nil
		},
	}

	// No header -> unauthenticated, no error.
	req := httptest.NewRequest(http.MethodGet, "/v0/desk/connect/grant", nil)
	info, err := okResolver.Viewer(req)
	if err != nil || info.Authenticated {
		t.Fatalf("no header: info=%+v err=%v", info, err)
	}

	// Valid bearer.
	req = httptest.NewRequest(http.MethodGet, "/v0/desk/connect/grant", nil)
	req.Header.Set("Authorization", "Bearer good-id-token")
	info, err = okResolver.Viewer(req)
	if err != nil || !info.Authenticated || info.UserID != "user-42" {
		t.Fatalf("valid bearer: info=%+v err=%v", info, err)
	}

	// Bad bearer errors.
	badCases := []struct {
		name    string
		headers []string
	}{
		{name: "multiple auth headers", headers: []string{"Bearer a", "Bearer b"}},
		{name: "wrong scheme", headers: []string{"Basic abc"}},
		{name: "empty token", headers: []string{"Bearer "}},
		{name: "space in token", headers: []string{"Bearer a b"}},
		{name: "rejected token", headers: []string{"Bearer wrong-token"}},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := httptest.NewRequest(http.MethodGet, "/v0/desk/connect/grant", nil)
			for _, h := range tc.headers {
				r.Header.Add("Authorization", h)
			}
			_, err := okResolver.Viewer(r)
			if !errors.Is(err, ErrViewerAuthentication) {
				t.Fatalf("expected ErrViewerAuthentication, got %v", err)
			}
		})
	}

	// Empty UID rejected.
	emptyUIDResolver := FirebaseViewerResolver{
		verify: func(context.Context, firebasehost.TokenStrProvider, bool) (*auth.Token, error) {
			return &auth.Token{UID: "  "}, nil
		},
	}
	req = httptest.NewRequest(http.MethodGet, "/v0/desk/connect/grant", nil)
	req.Header.Set("Authorization", "Bearer tok")
	if _, err := emptyUIDResolver.Viewer(req); !errors.Is(err, ErrViewerAuthentication) {
		t.Fatalf("expected ErrViewerAuthentication for empty UID, got %v", err)
	}

	// Constructor sets non-nil verifier.
	if NewFirebaseViewerResolver().verify == nil {
		t.Fatal("NewFirebaseViewerResolver should wire verify func")
	}
}

func TestUnwiredSpacesStub(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	var s UnwiredSpaces
	if _, err := s.PersonalSpaceID(ctx, "u1"); !errors.Is(err, ErrSpacesNotWired) {
		t.Fatalf("PersonalSpaceID err=%v", err)
	}
	if _, err := s.EnsurePersonalSpace(ctx, "u1"); !errors.Is(err, ErrSpacesNotWired) {
		t.Fatalf("EnsurePersonalSpace err=%v", err)
	}
	if _, err := s.UserSpaces(ctx, "u1"); !errors.Is(err, ErrSpacesNotWired) {
		t.Fatalf("UserSpaces err=%v", err)
	}
}

func TestServeLazyHandlerLifecycle(t *testing.T) {
	origEnv := defaultEnvLookup
	origDB := newFirestoreDB
	t.Cleanup(func() {
		defaultHandlerMu.Lock()
		defaultHandler = nil
		defaultHandlerMu.Unlock()
		defaultEnvLookup = origEnv
		newFirestoreDB = origDB
	})

	// 1. Unconfigured DB/pepper -> serves 503 on localhost, 404 on foreign host.
	defaultHandlerMu.Lock()
	defaultHandler = nil
	defaultHandlerMu.Unlock()
	defaultEnvLookup = func(string) string { return "" }
	newFirestoreDB = func(context.Context) (dal.DB, error) { return nil, errors.New("no firestore") }

	req := httptest.NewRequest(http.MethodPost, "http://localhost/v0/desk/connect/start", nil)
	rec := httptest.NewRecorder()
	serve(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured status=%d want 503", rec.Code)
	}
	// Second call hits cached defaultHandler.
	rec2 := httptest.NewRecorder()
	serve(rec2, req)
	if rec2.Code != http.StatusServiceUnavailable {
		t.Fatalf("cached unconfigured status=%d want 503", rec2.Code)
	}

	// 2. Configured DB + pepper + origin secret -> serves connect/start on desk.sneat.dev.
	defaultHandlerMu.Lock()
	defaultHandler = nil
	defaultHandlerMu.Unlock()
	pepper := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x42}, 32))
	defaultEnvLookup = func(k string) string {
		switch k {
		case const4desk.EnvOriginSecret:
			return "my-secret"
		case const4desk.EnvMachineCredentialPepper:
			return pepper
		default:
			return ""
		}
	}
	newFirestoreDB = func(context.Context) (dal.DB, error) {
		return dalgo2memory.New(dalgo2memory.FirestoreProfile()), nil
	}

	body := `{"schema_version":1,"machine":{"id":"0123456789abcdef0123456789abcdef","name":"box"},"wb_version":"0.211.0","os":"linux","arch":"amd64","detail":"repositories"}`
	req3 := httptest.NewRequest(http.MethodPost, "https://desk.sneat.dev/v0/desk/connect/start", bytes.NewBufferString(body))
	req3.Host = "desk.sneat.dev"
	req3.Header.Set(const4desk.HeaderOriginSecret, "my-secret")
	rec3 := httptest.NewRecorder()
	serve(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("configured desk.sneat.dev status=%d body=%s", rec3.Code, rec3.Body.String())
	}

	// 3. defaultNewFirestoreDB delegates to newFirestoreClient and wraps with dalgo2firestore.
	origClient := newFirestoreClient
	t.Cleanup(func() { newFirestoreClient = origClient })
	newFirestoreClient = func(context.Context) (*firestore.Client, error) {
		return nil, errors.New("client failed")
	}
	if _, err := defaultNewFirestoreDB(context.Background()); err == nil {
		t.Fatal("expected error from defaultNewFirestoreDB")
	}
	newFirestoreClient = func(context.Context) (*firestore.Client, error) {
		return &firestore.Client{}, nil
	}
	if db, err := defaultNewFirestoreDB(context.Background()); err != nil || db == nil {
		t.Fatalf("defaultNewFirestoreDB: db=%v err=%v", db, err)
	}

	// 4. Zero-value FirebaseViewerResolver falls back to defaultFirebaseVerify.
	origVerify := defaultFirebaseVerify
	t.Cleanup(func() { defaultFirebaseVerify = origVerify })
	defaultFirebaseVerify = func(context.Context, firebasehost.TokenStrProvider, bool) (*auth.Token, error) {
		return &auth.Token{UID: "fallback-user"}, nil
	}
	fbReq := httptest.NewRequest(http.MethodGet, "/v0/desk/connect/grant", nil)
	fbReq.Header.Set("Authorization", "Bearer tok")
	if info, err := (FirebaseViewerResolver{}).Viewer(fbReq); err != nil || info.UserID != "fallback-user" {
		t.Fatalf("fallback viewer: info=%+v err=%v", info, err)
	}
}
