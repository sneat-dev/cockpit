package cockpitext

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/auth"
	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-dev/cockpit/backend/api4cockpit"
	"github.com/sneat-dev/cockpit/backend/const4cockpit"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
	"github.com/sneat-co/sneat-go-core/extension"
	"github.com/sneat-co/sneat-go-host/firebasehost"
	"github.com/sneat-dev/wb/api/cockpit"
	"google.golang.org/api/option"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func TestExtensionRegistrationAndKnownHosts(t *testing.T) {
	t.Parallel()
	ext := Extension()
	if ext.ID() != const4cockpit.ExtensionID {
		t.Fatalf("ID()=%q want %q", ext.ID(), const4cockpit.ExtensionID)
	}
	if !slices.Equal(ext.KnownHosts(), []string{const4cockpit.KnownHost}) {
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
		"GET /v0/cockpit/*path",
		"POST /v0/cockpit/*path",
		"PUT /v0/cockpit/*path",
		"DELETE /v0/cockpit/*path",
	}
	if !slices.Equal(registered, want) {
		t.Fatalf("registered=%v want %v", registered, want)
	}
}

func TestAllowedRequestHostOriginSecretAndLocalHostsFlag(t *testing.T) {
	t.Parallel()
	secret := []byte("top-secret-origin-token")

	cases := []struct {
		name          string
		host          string
		forwardedHost string
		originHeader  string
		secret        []byte
		allowLocal    bool
		want          bool
		wantViaOrigin bool
	}{
		{name: "localhost rejected when COCKPIT_ALLOW_LOCAL_HOSTS unset", host: "localhost:8080", secret: secret, allowLocal: false, want: false},
		{name: "127.0.0.1 rejected when COCKPIT_ALLOW_LOCAL_HOSTS unset", host: "127.0.0.1:9000", secret: secret, allowLocal: false, want: false},
		{name: "localhost allowed when COCKPIT_ALLOW_LOCAL_HOSTS=true", host: "localhost:8080", secret: secret, allowLocal: true, want: true, wantViaOrigin: false},
		{name: "127.0.0.1 allowed when COCKPIT_ALLOW_LOCAL_HOSTS=true", host: "127.0.0.1:9000", secret: secret, allowLocal: true, want: true, wantViaOrigin: false},
		{name: "ipv6 loopback allowed when COCKPIT_ALLOW_LOCAL_HOSTS=true", host: "[::1]:8080", secret: secret, allowLocal: true, want: true, wantViaOrigin: false},
		{name: "local-api.sneat.ws allowed when COCKPIT_ALLOW_LOCAL_HOSTS=true", host: "local-api.sneat.ws", secret: secret, allowLocal: true, want: true, wantViaOrigin: false},
		{name: "api host with valid secret", host: "api.sneat.cloud", originHeader: "top-secret-origin-token", secret: secret, want: true, wantViaOrigin: true},
		{name: "api host with port and valid secret", host: "API.SNEAT.CLOUD:443", originHeader: "top-secret-origin-token", secret: secret, want: true, wantViaOrigin: true},
		{name: "forwarded api host with valid secret", host: "sneat-api-abc.a.run.app", forwardedHost: "api.sneat.cloud", originHeader: "top-secret-origin-token", secret: secret, want: true, wantViaOrigin: true},
		{name: "api host without secret", host: "api.sneat.cloud", secret: secret, want: false},
		{name: "api host with wrong secret", host: "api.sneat.cloud", originHeader: "wrong", secret: secret, want: false},
		{name: "api host with empty expected secret", host: "api.sneat.cloud", originHeader: "", secret: nil, want: false},
		{name: "web host cockpit.sneat.dev rejected", host: "cockpit.sneat.dev", originHeader: "top-secret-origin-token", secret: secret, want: false},
		{name: "cloud run forwarded web host cockpit.sneat.dev rejected", host: "sneat-api-abc.a.run.app", forwardedHost: "cockpit.sneat.dev", originHeader: "top-secret-origin-token", secret: secret, want: false},
		{name: "legacy desk host rejected", host: "desk.sneat.dev", originHeader: "top-secret-origin-token", secret: secret, want: false},
		{name: "cloud run forwarded comma-separated host rejected", host: "sneat-api-abc.a.run.app", forwardedHost: "api.sneat.cloud,evil.example", originHeader: "top-secret-origin-token", secret: secret, want: false},
		{name: "cloud run forwarded wrong host rejected", host: "sneat-api-abc.a.run.app", forwardedHost: "sneat.work", originHeader: "top-secret-origin-token", secret: secret, want: false},
		{name: "cloud run missing secret rejected", host: "sneat-api-abc.a.run.app", forwardedHost: "api.sneat.cloud", secret: secret, want: false},
		{name: "unknown host rejected", host: "example.com", originHeader: "top-secret-origin-token", secret: secret, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest(http.MethodGet, "https://api.sneat.cloud/v0/cockpit/machines/self", nil)
			req.Host = tc.host
			if tc.forwardedHost != "" {
				req.Header.Set("X-Forwarded-Host", tc.forwardedHost)
			}
			if tc.originHeader != "" {
				req.Header.Set(const4cockpit.HeaderOriginSecret, tc.originHeader)
			}
			if got := AllowedRequestHost(req, tc.secret, tc.allowLocal); got != tc.want {
				t.Fatalf("AllowedRequestHost=%v want %v", got, tc.want)
			}
			var gotVerified bool
			inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotVerified = api4cockpit.OriginSecretVerified(r.Context())
				w.WriteHeader(http.StatusOK)
			})
			rec := httptest.NewRecorder()
			WrapWithHostCheck(inner, tc.secret, tc.allowLocal).ServeHTTP(rec, req)
			wantCode := http.StatusNotFound
			if tc.want {
				wantCode = http.StatusOK
			}
			if rec.Code != wantCode {
				t.Fatalf("status=%d want %d", rec.Code, wantCode)
			}
			if tc.want && gotVerified != tc.wantViaOrigin {
				t.Fatalf("OriginSecretVerified=%v want %v", gotVerified, tc.wantViaOrigin)
			}
		})
	}

	if AllowLocalHostsFromEnv(func(string) string { return "" }) {
		t.Fatal("empty COCKPIT_ALLOW_LOCAL_HOSTS must be false")
	}
	if AllowLocalHostsFromEnv(func(string) string { return "false" }) {
		t.Fatal("false COCKPIT_ALLOW_LOCAL_HOSTS must be false")
	}
	if !AllowLocalHostsFromEnv(func(string) string { return " TRUE " }) {
		t.Fatal("true COCKPIT_ALLOW_LOCAL_HOSTS must be true")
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

	if got := MinSchemaVersionFromEnv(func(string) string { return "" }); got != cockpit.SchemaVersion {
		t.Fatalf("empty env=%d want %d", got, cockpit.SchemaVersion)
	}
	if got := MinSchemaVersionFromEnv(func(string) string { return "abc" }); got != cockpit.SchemaVersion {
		t.Fatalf("invalid env=%d want %d", got, cockpit.SchemaVersion)
	}
	if got := MinSchemaVersionFromEnv(func(string) string { return "0" }); got != cockpit.SchemaVersion {
		t.Fatalf("zero env=%d want %d", got, cockpit.SchemaVersion)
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
			return &auth.Token{UID: "user-42", Firebase: auth.FirebaseInfo{Identities: map[string]any{"github.com": []any{"42"}}}}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/v0/cockpit/connect/grant", nil)
	info, err := okResolver.Viewer(req)
	if err != nil || info.Authenticated {
		t.Fatalf("no header: info=%+v err=%v", info, err)
	}

	req = httptest.NewRequest(http.MethodGet, "/v0/cockpit/connect/grant", nil)
	req.Header.Set("Authorization", "Bearer good-id-token")
	info, err = okResolver.Viewer(req)
	if err != nil || !info.Authenticated || info.UserID != "user-42" || info.GitHubID != "42" {
		t.Fatalf("valid bearer: info=%+v err=%v", info, err)
	}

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
			r := httptest.NewRequest(http.MethodGet, "/v0/cockpit/connect/grant", nil)
			for _, h := range tc.headers {
				r.Header.Add("Authorization", h)
			}
			_, err := okResolver.Viewer(r)
			if !errors.Is(err, ErrViewerAuthentication) {
				t.Fatalf("expected ErrViewerAuthentication, got %v", err)
			}
		})
	}

	ambiguous := FirebaseViewerResolver{verify: func(context.Context, firebasehost.TokenStrProvider, bool) (*auth.Token, error) {
		return &auth.Token{UID: "user-42", Firebase: auth.FirebaseInfo{Identities: map[string]any{"github.com": []any{"42", "73"}}}}, nil
	}}
	if v, err := ambiguous.Viewer(req); err != nil || v.GitHubID != "" {
		t.Fatalf("ambiguous GitHub identity: %v %v", v, err)
	}

	emptyUIDResolver := FirebaseViewerResolver{
		verify: func(context.Context, firebasehost.TokenStrProvider, bool) (*auth.Token, error) {
			return &auth.Token{UID: "  "}, nil
		},
	}
	req = httptest.NewRequest(http.MethodGet, "/v0/cockpit/connect/grant", nil)
	req.Header.Set("Authorization", "Bearer tok")
	if _, err := emptyUIDResolver.Viewer(req); !errors.Is(err, ErrViewerAuthentication) {
		t.Fatalf("expected ErrViewerAuthentication for empty UID, got %v", err)
	}

	if NewFirebaseViewerResolver().verify == nil {
		t.Fatal("NewFirebaseViewerResolver should wire verify func")
	}
}

var errTestUserNotFound = errors.New("user not found")

type fakeUserGetter struct {
	users map[string]*auth.UserRecord
	errs  map[string]error
}

func (f fakeUserGetter) GetUser(_ context.Context, uid string) (*auth.UserRecord, error) {
	if err, ok := f.errs[uid]; ok {
		return nil, err
	}
	rec, ok := f.users[uid]
	if !ok {
		return nil, errTestUserNotFound
	}
	return rec, nil
}

func TestFirebaseAccountStatusHandlesActiveDisabledAndNotFound(t *testing.T) {
	origNotFound := isFirebaseUserNotFound
	origNewAuth := newFirebaseAuthClient
	t.Cleanup(func() {
		isFirebaseUserNotFound = origNotFound
		newFirebaseAuthClient = origNewAuth
	})
	isFirebaseUserNotFound = func(err error) bool {
		return errors.Is(err, errTestUserNotFound) || auth.IsUserNotFound(err)
	}

	ctx := context.Background()

	// Init failure is not cached; next call retries and succeeds.
	attempts := 0
	getter := fakeUserGetter{
		users: map[string]*auth.UserRecord{
			"active-u":   {Disabled: false},
			"disabled-u": {Disabled: true},
			"nil-u":      nil,
		},
		errs: map[string]error{
			"err-u": errors.New("network timeout"),
		},
	}
	adapter := &FirebaseAccountStatus{
		initFn: func(context.Context) (FirebaseUserGetter, error) {
			attempts++
			if attempts == 1 {
				return nil, errors.New("transient auth init failure")
			}
			return getter, nil
		},
	}
	if _, err := adapter.IsAccountActive(ctx, "active-u"); err == nil {
		t.Fatal("expected init error on first attempt")
	}
	active, err := adapter.IsAccountActive(ctx, "active-u")
	if err != nil || !active {
		t.Fatalf("active-u: active=%v err=%v", active, err)
	}
	active, err = adapter.IsAccountActive(ctx, "disabled-u")
	if err != nil || active {
		t.Fatalf("disabled-u should be inactive: active=%v err=%v", active, err)
	}
	active, err = adapter.IsAccountActive(ctx, "missing-u")
	if err != nil || active {
		t.Fatalf("missing-u (not found) should be inactive with nil err: active=%v err=%v", active, err)
	}
	active, err = adapter.IsAccountActive(ctx, "nil-u")
	if err != nil || active {
		t.Fatalf("nil-u should be inactive: active=%v err=%v", active, err)
	}
	if _, err := adapter.IsAccountActive(ctx, "err-u"); err == nil {
		t.Fatal("transient GetUser error must propagate")
	}
	if attempts != 2 {
		t.Fatalf("expected 2 init attempts (1 fail + 1 cached success), got %d", attempts)
	}

	// Zero-value FirebaseAccountStatus falls back to newFirebaseAuthClient.
	newFirebaseAuthClient = func(context.Context) (FirebaseUserGetter, error) { return getter, nil }
	var zeroAdapter FirebaseAccountStatus
	if active, err := zeroAdapter.IsAccountActive(ctx, "active-u"); err != nil || !active {
		t.Fatalf("zeroAdapter active-u: active=%v err=%v", active, err)
	}
	if NewFirebaseAccountStatus().initFn == nil {
		t.Fatal("NewFirebaseAccountStatus should set initFn")
	}

	// defaultNewFirebaseAuthClient error propagation.
	origApp := newFirebaseApp
	t.Cleanup(func() { newFirebaseApp = origApp })
	newFirebaseApp = func(context.Context, *firebase.Config, ...option.ClientOption) (*firebase.App, error) {
		return nil, errors.New("app init failed")
	}
	if _, err := defaultNewFirebaseAuthClient(ctx); err == nil {
		t.Fatal("expected error from defaultNewFirebaseAuthClient")
	}
}

func TestTransientFirestoreInitFailureRetriesAfterFiveSeconds(t *testing.T) {
	origEnv := defaultEnvLookup
	origDB := newFirestoreDB
	origClock := defaultClock
	origClient := newFirestoreClient
	origVerify := defaultFirebaseVerify
	origSvc := newCockpitService
	t.Cleanup(func() {
		defaultHandlerMu.Lock()
		defaultHandler = nil
		lastInitFailure = time.Time{}
		defaultHandlerMu.Unlock()
		defaultEnvLookup = origEnv
		newFirestoreDB = origDB
		defaultClock = origClock
		newFirestoreClient = origClient
		defaultFirebaseVerify = origVerify
		newCockpitService = origSvc
	})

	clk := &fakeClock{now: time.Date(2026, 11, 27, 16, 0, 0, 0, time.UTC)}
	defaultClock = clk
	pepper := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x42}, 32))
	defaultEnvLookup = func(k string) string {
		switch k {
		case const4cockpit.EnvOriginSecret:
			return "my-secret"
		case const4cockpit.EnvMachineCredentialPepper:
			return pepper
		case const4cockpit.EnvAllowLocalHosts:
			return "true"
		default:
			return ""
		}
	}

	dbCalls := 0
	newFirestoreDB = func(context.Context) (dal.DB, io.Closer, error) {
		dbCalls++
		if dbCalls == 1 {
			return nil, nil, errors.New("transient firestore outage")
		}
		return dalgo2memory.New(dalgo2memory.FirestoreProfile()), nil, nil
	}
	defaultHandlerMu.Lock()
	defaultHandler = nil
	lastInitFailure = time.Time{}
	defaultHandlerMu.Unlock()

	body := `{"schema_version":1,"machine":{"id":"0123456789abcdef0123456789abcdef","name":"box"},"wb_version":"0.211.0","os":"linux","arch":"amd64","detail":"repositories"}`
	doReq := func() int {
		r := httptest.NewRequest(http.MethodPost, "https://api.sneat.cloud/v0/cockpit/connect/start", bytes.NewBufferString(body))
		r.Host = "api.sneat.cloud"
		r.Header.Set(const4cockpit.HeaderOriginSecret, "my-secret")
		rec := httptest.NewRecorder()
		serve(rec, r)
		return rec.Code
	}

	// 1. First request hits transient Firestore failure -> 503, 1 init attempt.
	if code := doReq(); code != http.StatusServiceUnavailable {
		t.Fatalf("first attempt status=%d want 503", code)
	}
	if dbCalls != 1 {
		t.Fatalf("dbCalls=%d want 1", dbCalls)
	}

	// 2. Request 2s later (<5s retry window) returns 503 WITHOUT calling newFirestoreDB again.
	clk.Advance(2 * time.Second)
	if code := doReq(); code != http.StatusServiceUnavailable {
		t.Fatalf("throttled retry status=%d want 503", code)
	}
	if dbCalls != 1 {
		t.Fatalf("dbCalls=%d want 1 during 5s backoff", dbCalls)
	}

	// 3. Request after 5s retries, succeeds, and caches the healthy handler.
	clk.Advance(3 * time.Second)
	if code := doReq(); code != http.StatusOK {
		t.Fatalf("recovered attempt status=%d want 200", code)
	}
	if dbCalls != 2 {
		t.Fatalf("dbCalls=%d want 2 after retry", dbCalls)
	}

	// 4. Subsequent request uses cached handler (dbCalls stays 2).
	clk.Advance(10 * time.Second)
	if code := doReq(); code != http.StatusOK {
		t.Fatalf("cached healthy attempt status=%d want 200", code)
	}
	if dbCalls != 2 {
		t.Fatalf("dbCalls=%d want 2 on cached handler", dbCalls)
	}

	// 5. Missing pepper also fails init cleanly without caching.
	defaultHandlerMu.Lock()
	defaultHandler = nil
	lastInitFailure = time.Time{}
	defaultHandlerMu.Unlock()
	defaultEnvLookup = func(k string) string {
		if k == const4cockpit.EnvAllowLocalHosts {
			return "true"
		}
		return ""
	}
	reqLocal := httptest.NewRequest(http.MethodPost, "http://localhost/v0/cockpit/connect/start", nil)
	recLocal := httptest.NewRecorder()
	serve(recLocal, reqLocal)
	if recLocal.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing pepper status=%d want 503", recLocal.Code)
	}

	// 6. defaultNewFirestoreDB seam (client err, protectSneatDB err closes client, success) & FirebaseViewerResolver fallback.
	origProtect := protectSneatDB
	origClose := closeFirestoreClient
	t.Cleanup(func() {
		protectSneatDB = origProtect
		closeFirestoreClient = origClose
	})
	newFirestoreClient = func(context.Context) (*firestore.Client, error) {
		return nil, errors.New("client failed")
	}
	if _, _, err := defaultNewFirestoreDB(context.Background()); err == nil {
		t.Fatal("expected error from defaultNewFirestoreDB")
	}
	newFirestoreClient = func(context.Context) (*firestore.Client, error) {
		return &firestore.Client{}, nil
	}
	closedOnProtectErr := 0
	closeFirestoreClient = func(*firestore.Client) error {
		closedOnProtectErr++
		return nil
	}
	protectSneatDB = func(dal.DB) (dal.DB, error) {
		return nil, errors.New("policy rejected")
	}
	if _, _, err := defaultNewFirestoreDB(context.Background()); err == nil || closedOnProtectErr != 1 {
		t.Fatalf("expected protectSneatDB error and client closed once: err=%v closed=%d", err, closedOnProtectErr)
	}
	protectSneatDB = origProtect
	if db, closer, err := defaultNewFirestoreDB(context.Background()); err != nil || db == nil || closer == nil {
		t.Fatalf("defaultNewFirestoreDB: db=%v closer=%v err=%v", db, closer, err)
	}

	defaultFirebaseVerify = func(context.Context, firebasehost.TokenStrProvider, bool) (*auth.Token, error) {
		return &auth.Token{UID: "fallback-user"}, nil
	}
	fbReq := httptest.NewRequest(http.MethodGet, "/v0/cockpit/connect/grant", nil)
	fbReq.Header.Set("Authorization", "Bearer tok")
	if info, err := (FirebaseViewerResolver{}).Viewer(fbReq); err != nil || info.UserID != "fallback-user" {
		t.Fatalf("fallback viewer: info=%+v err=%v", info, err)
	}
}

type trackingCloser struct {
	closed int
}

func (c *trackingCloser) Close() error {
	c.closed++
	return nil
}

// Item A: Invalid config never creates a Firestore client; service construction
// failure closes the newly opened Firestore client instead of leaking it.
func TestFirestoreClientNotCreatedOnInvalidConfigAndClosedOnServiceError(t *testing.T) {
	origEnv := defaultEnvLookup
	origDB := newFirestoreDB
	origClock := defaultClock
	origSvc := newCockpitService
	t.Cleanup(func() {
		defaultHandlerMu.Lock()
		defaultHandler = nil
		lastInitFailure = time.Time{}
		defaultHandlerMu.Unlock()
		defaultEnvLookup = origEnv
		newFirestoreDB = origDB
		defaultClock = origClock
		newCockpitService = origSvc
	})

	clk := &fakeClock{now: time.Date(2026, 11, 27, 17, 0, 0, 0, time.UTC)}
	defaultClock = clk

	// 1. Missing pepper must fail before creating any Firestore client.
	defaultHandlerMu.Lock()
	defaultHandler = nil
	lastInitFailure = time.Time{}
	defaultHandlerMu.Unlock()
	defaultEnvLookup = func(k string) string {
		if k == const4cockpit.EnvAllowLocalHosts {
			return "true"
		}
		return ""
	}
	dbCreated := 0
	newFirestoreDB = func(context.Context) (dal.DB, io.Closer, error) {
		dbCreated++
		return dalgo2memory.New(dalgo2memory.FirestoreProfile()), &trackingCloser{}, nil
	}
	req := httptest.NewRequest(http.MethodPost, "http://localhost/v0/cockpit/connect/start", nil)
	rec := httptest.NewRecorder()
	serve(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing pepper status=%d want 503", rec.Code)
	}
	if dbCreated != 0 {
		t.Fatalf("Firestore client must not be created when pepper is invalid, created=%d", dbCreated)
	}

	// 2. When DB returns a closer with nil DB or error, closer is closed.
	clk.Advance(10 * time.Second)
	pepper := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x42}, 32))
	defaultEnvLookup = func(k string) string {
		switch k {
		case const4cockpit.EnvAllowLocalHosts:
			return "true"
		case const4cockpit.EnvMachineCredentialPepper:
			return pepper
		default:
			return ""
		}
	}
	closer1 := &trackingCloser{}
	newFirestoreDB = func(context.Context) (dal.DB, io.Closer, error) {
		return nil, closer1, errors.New("partial init")
	}
	rec = httptest.NewRecorder()
	serve(rec, req)
	if rec.Code != http.StatusServiceUnavailable || closer1.closed != 1 {
		t.Fatalf("expected 503 and closer closed once: code=%d closed=%d", rec.Code, closer1.closed)
	}

	// 3. When service build fails after DB client is created, closer is closed!
	clk.Advance(10 * time.Second)
	closer2 := &trackingCloser{}
	newFirestoreDB = func(context.Context) (dal.DB, io.Closer, error) {
		return dalgo2memory.New(dalgo2memory.FirestoreProfile()), closer2, nil
	}
	newCockpitService = func(facade4cockpit.Config) (*facade4cockpit.Service, error) {
		return nil, errors.New("service init failed")
	}
	rec = httptest.NewRecorder()
	serve(rec, req)
	if rec.Code != http.StatusServiceUnavailable || closer2.closed != 1 {
		t.Fatalf("expected 503 and client closed on service error: code=%d closed=%d", rec.Code, closer2.closed)
	}
}
