package api4cockpit_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-dev/cockpit/backend/api4cockpit"
	"github.com/sneat-dev/cockpit/backend/const4cockpit"
	"github.com/sneat-dev/cockpit/backend/dal4cockpit"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/firestorepolicy"
	"github.com/sneat-dev/wb/api/cockpit"
)

type fleetTestEnv struct {
	server *httptest.Server
	db     dal.DB
	clock  *testClock
	svc    *facade4cockpit.Service
	spaces *testSpaces
	logBuf *bytes.Buffer
}

func newFleetTestEnv(t *testing.T) *fleetTestEnv {
	t.Helper()
	protectedDB, err := firestorepolicy.ProtectRootCollections(dalgo2memory.New(dalgo2memory.FirestoreProfile()))
	if err != nil {
		t.Fatalf("ProtectRootCollections: %v", err)
	}
	clock := &testClock{now: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}
	spaces := &testSpaces{
		personal: map[string]string{
			"alice":  "personal_alice",
			"bob":    "personal_bob",
			"former": "personal_former",
		},
		personalTitles: map[string]string{
			"alice": "Alice Home",
		},
		displayNames: map[string]string{
			"alice":  "Alice",
			"bob":    "Bob",
			"spec":   "Spectator Sam",
			"former": "Former Fran",
		},
		spaces: map[string][]facade4cockpit.SpaceSummary{
			"alice": {
				{SpaceID: "team_zeta", SpaceType: coretypes.SpaceTypeTeam, Title: "Zeta", Role: const4contactus.SpaceMemberRoleOwner, RequestedLevel: cockpit.ShareFull},
				{SpaceID: "corp_alpha", SpaceType: coretypes.SpaceTypeCompany, Title: "Alpha Corp", Role: const4contactus.SpaceMemberRoleAdmin, RequireShareConfirmation: true, RequestedLevel: cockpit.ShareRepositories},
				{SpaceID: "team_spec", SpaceType: coretypes.SpaceTypeTeam, Title: "Beta View", Role: const4contactus.SpaceMemberRoleSpectator},
				{SpaceID: "team_excl", SpaceType: coretypes.SpaceTypeTeam, Title: "Excluded", Role: const4contactus.SpaceMemberRoleExcluded},
				{SpaceID: "family_1", SpaceType: coretypes.SpaceTypeFamily, Title: "Family", Role: const4contactus.SpaceMemberRoleOwner},
			},
			"bob": {
				{SpaceID: "team_zeta", SpaceType: coretypes.SpaceTypeTeam, Title: "Zeta", Role: const4contactus.SpaceMemberRoleContributor, RequestedLevel: cockpit.ShareFull},
			},
			"spec": {
				{SpaceID: "team_zeta", SpaceType: coretypes.SpaceTypeTeam, Title: "Zeta", Role: const4contactus.SpaceMemberRoleSpectator},
			},
			"former": {
				{SpaceID: "team_zeta", SpaceType: coretypes.SpaceTypeTeam, Title: "Zeta", Role: const4contactus.SpaceMemberRoleContributor},
			},
			"nopersonal": {
				{SpaceID: "team_zeta", SpaceType: coretypes.SpaceTypeTeam, Title: "Zeta", Role: const4contactus.SpaceMemberRoleSpectator},
			},
		},
	}
	svc, err := facade4cockpit.NewService(facade4cockpit.Config{
		DB:               protectedDB,
		Pepper:           bytes.Repeat([]byte{0x7c}, 32),
		Clock:            clock,
		Spaces:           spaces,
		Accounts:         &testAccounts{inactive: map[string]bool{}},
		MinSchemaVersion: cockpit.SchemaVersion,
	})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	logBuf := &bytes.Buffer{}
	h := api4cockpit.NewHandler(api4cockpit.HandlerOptions{
		Service: svc,
		Viewer:  headerViewer{},
		Logger:  slog.New(slog.NewJSONHandler(logBuf, nil)),
		Clock:   clock,
	})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &fleetTestEnv{
		server: srv,
		db:     protectedDB,
		clock:  clock,
		svc:    svc,
		spaces: spaces,
		logBuf: logBuf,
	}
}

func (e *fleetTestEnv) doViewerReq(t *testing.T, method, path, user string, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, e.server.URL+path, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if user != "" {
		req.Header.Set("X-Test-User", user)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := e.server.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	return resp, body
}

func (e *fleetTestEnv) enroll(t *testing.T, user, machineID, name string, detail cockpit.Level, shares []facade4cockpit.DecideShare) string {
	t.Helper()
	ctx := context.Background()
	start, err := e.svc.ConnectStart(ctx, cockpit.ConnectStartRequest{
		SchemaVersion: cockpit.SchemaVersion,
		Machine:       cockpit.MachineRef{ID: machineID, Name: name},
		WBVersion:     "0.212.0",
		OS:            "linux",
		Arch:          "amd64",
		Detail:        detail,
	})
	if err != nil {
		t.Fatalf("ConnectStart: %v", err)
	}
	if _, err := e.svc.DecideGrant(ctx, user, facade4cockpit.DecideGrantRequest{
		UserCode: start.UserCode,
		Approve:  true,
		Shares:   shares,
	}); err != nil {
		t.Fatalf("DecideGrant: %v", err)
	}
	tok, err := e.svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: start.DeviceCode})
	if err != nil || tok.Credential == "" {
		t.Fatalf("ConnectToken: resp=%+v err=%v", tok, err)
	}
	return tok.Credential
}

func (e *fleetTestEnv) putSnapshot(t *testing.T, cred string, payload cockpit.SnapshotRequest) (int, []byte) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal snapshot: %v", err)
	}
	var gzBuf bytes.Buffer
	gz := gzip.NewWriter(&gzBuf)
	_, _ = gz.Write(raw)
	_ = gz.Close()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPut, e.server.URL+cockpit.PathSnapshot, bytes.NewReader(gzBuf.Bytes()))
	if err != nil {
		t.Fatalf("new snapshot req: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+cred)
	req.Header.Set("Content-Encoding", "gzip")
	resp, err := e.server.Client().Do(req)
	if err != nil {
		t.Fatalf("PUT snapshot: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	return resp.StatusCode, body
}

func (e *fleetTestEnv) postHeartbeat(t *testing.T, cred string, payload cockpit.HeartbeatRequest) int {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal heartbeat: %v", err)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, e.server.URL+cockpit.PathHeartbeat, bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("new heartbeat req: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+cred)
	resp, err := e.server.Client().Do(req)
	if err != nil {
		t.Fatalf("POST heartbeat: %v", err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

func fleetHash(label string) string {
	sum := sha256.Sum256([]byte(label))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func TestSpacesEndpointOrderingAuthAndNoCreate(t *testing.T) {
	t.Parallel()
	env := newFleetTestEnv(t)

	// 401 without viewer.
	resp, _ := env.doViewerReq(t, http.MethodGet, const4cockpit.PathSpaces, "", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /spaces unauth = %d, want 401", resp.StatusCode)
	}
	// 405 on POST.
	resp, _ = env.doViewerReq(t, http.MethodPost, const4cockpit.PathSpaces, "alice", nil)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST /spaces = %d, want 405", resp.StatusCode)
	}

	// Alice gets personal first, then team/company (spectator+) sorted by title; excluded/family absent.
	resp, body := env.doViewerReq(t, http.MethodGet, const4cockpit.PathSpaces, "alice", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /spaces alice = %d body=%s", resp.StatusCode, string(body))
	}
	if resp.Header.Get("Cache-Control") != "private, no-cache" || resp.Header.Get("Vary") != "Authorization" {
		t.Fatalf("unexpected cache headers: CC=%q Vary=%q", resp.Header.Get("Cache-Control"), resp.Header.Get("Vary"))
	}
	var out facade4cockpit.ViewerSpacesResponse
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("unmarshal spaces: %v", err)
	}
	if len(out.Spaces) != 4 {
		t.Fatalf("expected 4 spaces, got %d: %+v", len(out.Spaces), out.Spaces)
	}
	if out.Spaces[0].ID != "personal_alice" || !out.Spaces[0].Personal || out.Spaces[0].Title != "Alice Home" {
		t.Fatalf("first space must be personal: %+v", out.Spaces[0])
	}
	wantIDs := []string{"personal_alice", "corp_alpha", "team_spec", "team_zeta"}
	for i, want := range wantIDs {
		if out.Spaces[i].ID != want {
			t.Fatalf("spaces[%d].ID = %q, want %q (%+v)", i, out.Spaces[i].ID, want, out.Spaces)
		}
	}

	// User without a personal space does not get one created.
	resp, body = env.doViewerReq(t, http.MethodGet, const4cockpit.PathSpaces, "nopersonal", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /spaces nopersonal = %d body=%s", resp.StatusCode, string(body))
	}
	var noPers facade4cockpit.ViewerSpacesResponse
	_ = json.Unmarshal(body, &noPers)
	if len(noPers.Spaces) != 1 || noPers.Spaces[0].ID != "team_zeta" || noPers.Spaces[0].Personal {
		t.Fatalf("unexpected nopersonal spaces: %+v", noPers.Spaces)
	}
	if id, _ := env.spaces.PersonalSpaceID(context.Background(), "nopersonal"); id != "" {
		t.Fatalf("GET /spaces created personal space %q", id)
	}

	// /v0/cockpit/spaces draws on the per-user fleet_read bucket shared with the fleet read:
	// burst of 20, then 429 with Retry-After on both endpoints.
	for i := range const4cockpit.FleetReadRateLimitBurst {
		r, _ := env.doViewerReq(t, http.MethodGet, const4cockpit.PathSpaces, "burst", nil)
		if r.StatusCode != http.StatusOK {
			t.Fatalf("GET /spaces burst %d = %d, want 200", i+1, r.StatusCode)
		}
	}
	r429, _ := env.doViewerReq(t, http.MethodGet, const4cockpit.PathSpaces, "burst", nil)
	if r429.StatusCode != http.StatusTooManyRequests || r429.Header.Get("Retry-After") == "" {
		t.Fatalf("GET /spaces past burst = %d Retry-After=%q, want 429", r429.StatusCode, r429.Header.Get("Retry-After"))
	}
	if r, _ := env.doViewerReq(t, http.MethodGet, "/v0/cockpit/spaces/team_zeta/fleet", "burst", nil); r.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("fleet read after /spaces burst = %d, want 429 (shared bucket)", r.StatusCode)
	}
	// Another user's bucket is untouched.
	if r, _ := env.doViewerReq(t, http.MethodGet, const4cockpit.PathSpaces, "nopersonal", nil); r.StatusCode != http.StatusOK {
		t.Fatalf("GET /spaces other user = %d, want 200", r.StatusCode)
	}

	// Service error propagation on /v0/cockpit/spaces -> 500.
	svcNoSpaces, _ := facade4cockpit.NewService(facade4cockpit.Config{
		DB:     env.db,
		Pepper: bytes.Repeat([]byte{0x7c}, 32),
		Clock:  env.clock,
	})
	hErr := api4cockpit.NewHandler(api4cockpit.HandlerOptions{Service: svcNoSpaces, Viewer: headerViewer{}, Clock: env.clock})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, const4cockpit.PathSpaces, nil)
	req.Header.Set("X-Test-User", "alice")
	hErr.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 when Spaces not configured, got %d", rec.Code)
	}
}

func TestFleetEndpointFullCoverage(t *testing.T) {
	t.Parallel()
	env := newFleetTestEnv(t)

	// 1. Auth, method, path validation, and indistinguishable 404.
	if resp, _ := env.doViewerReq(t, http.MethodGet, "/v0/cockpit/spaces/team_zeta/fleet", "", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth fleet = %d, want 401", resp.StatusCode)
	}
	if resp, _ := env.doViewerReq(t, http.MethodPost, "/v0/cockpit/spaces/team_zeta/fleet", "alice", nil); resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST fleet = %d, want 405", resp.StatusCode)
	}
	for _, badPath := range []string{"/v0/cockpit/spaces//fleet", "/v0/cockpit/spaces/a/b/fleet", "/v0/cockpit/spaces/team_zeta/other"} {
		if resp, _ := env.doViewerReq(t, http.MethodGet, badPath, "alice", nil); resp.StatusCode != http.StatusNotFound {
			t.Fatalf("GET %s = %d, want 404", badPath, resp.StatusCode)
		}
	}
	respMissing, bodyMissing := env.doViewerReq(t, http.MethodGet, "/v0/cockpit/spaces/does_not_exist/fleet", "alice", nil)
	respForbidden, bodyForbidden := env.doViewerReq(t, http.MethodGet, "/v0/cockpit/spaces/personal_bob/fleet", "alice", nil)
	respExcluded, bodyExcluded := env.doViewerReq(t, http.MethodGet, "/v0/cockpit/spaces/team_excl/fleet", "alice", nil)
	if respMissing.StatusCode != http.StatusNotFound || respForbidden.StatusCode != http.StatusNotFound || respExcluded.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404s, got %d %d %d", respMissing.StatusCode, respForbidden.StatusCode, respExcluded.StatusCode)
	}
	if string(bodyMissing) != string(bodyForbidden) || string(bodyMissing) != string(bodyExcluded) {
		t.Fatalf("404 bodies must not reveal space existence: %s vs %s vs %s", bodyMissing, bodyForbidden, bodyExcluded)
	}
	// A malformed space ID answers the same 404 body as a missing space. The
	// fake Spaces never builds a key, so the no-panic guarantee itself is
	// pinned in facade4cockpit and spaces4cockpit.
	for _, bad := range []string{"a-b", "a.b", strings.Repeat("x", 31)} {
		resp, body := env.doViewerReq(t, http.MethodGet, "/v0/cockpit/spaces/"+bad+"/fleet", "alice", nil)
		if resp.StatusCode != http.StatusNotFound || string(body) != string(bodyMissing) {
			t.Fatalf("GET fleet of malformed %q = %d %s, want the same 404 as a missing space", bad, resp.StatusCode, body)
		}
	}

	// 2. Enroll machines & publish snapshots via HTTP.
	fullEnv := json.RawMessage(`{"schema_version":1,"fleet":{"schema_version":2,"repositories":[{"id":"repo-00000000000000000001","host":"github.com","name":"acme/secret-repo","default_branch":"main"}],"worktrees":[{"id":"wt-00000000000000000001","repository":"repo-00000000000000000001","name":"secret-task-1","task":"secret-task-1","branch":"feat/secret-branch-1"}],"pull_requests":[{"id":"pr-00000000000000000001","repository":"repo-00000000000000000001","number":7,"state":"open","checks_failed":2}],"agents":[{"id":"ag-00000000000000000001","kind":"session","state":"live","task":"secret-task-1"}]}}`)
	reposEnv := json.RawMessage(`{"schema_version":1,"fleet":{"schema_version":2,"repositories":[{"id":"repo-00000000000000000001","host":"github.com","name":"acme/secret-repo","default_branch":"main"}],"worktrees":[{"id":"wt-00000000000000000001","repository":"repo-00000000000000000001","task_key":"tk-1234567890ab"}],"pull_requests":[{"id":"pr-00000000000000000001","repository":"repo-00000000000000000001","number":7,"state":"open","checks_failed":2}],"agents":[{"id":"ag-00000000000000000001","kind":"session","state":"live"}]}}`)
	const tkID = "0123456789abcdef"

	// Alice full machine shared at repositories into team_zeta (and pending in corp_alpha).
	const mAliceFull = "11111111111111111111111111111111"
	tokAlice := env.enroll(t, "alice", mAliceFull, "alice-mac", cockpit.LevelFull, []facade4cockpit.DecideShare{
		{SpaceID: "team_zeta", Level: cockpit.ShareRepositories},
		{SpaceID: "corp_alpha", Level: cockpit.ShareRepositories},
	})
	if code, body := env.putSnapshot(t, tokAlice, cockpit.SnapshotRequest{
		SchemaVersion:        cockpit.SchemaVersion,
		Detail:               cockpit.LevelFull,
		TaskKeyID:            tkID,
		ObservedAt:           env.clock.Now(),
		Hash:                 fleetHash("alice-v1"),
		Envelope:             fullEnv,
		RepositoriesEnvelope: reposEnv,
	}); code != http.StatusOK {
		t.Fatalf("PUT snapshot alice = %d body=%s", code, string(body))
	}
	if code := env.postHeartbeat(t, tokAlice, cockpit.HeartbeatRequest{
		SchemaVersion:   cockpit.SchemaVersion,
		ObservedAt:      env.clock.Now(),
		WBVersion:       "0.212.0",
		IntervalSeconds: 60,
	}); code != http.StatusNoContent {
		t.Fatalf("POST heartbeat alice = %d, want 204", code)
	}

	// Envelope alone over the 900 KiB stored cap (but under the 1 MiB body cap) via HTTP PUT -> 413.
	rawRand := make([]byte, 720<<10) // ~960 KiB compressed: over the stored cap, under the body cap
	_, _ = rand.Read(rawRand)
	big := json.RawMessage(`{"fleet":{"pad":"` + base64.StdEncoding.EncodeToString(rawRand) + `"}}`)
	if code, body := env.putSnapshot(t, tokAlice, cockpit.SnapshotRequest{
		SchemaVersion: cockpit.SchemaVersion,
		Detail:        cockpit.LevelFull,
		ObservedAt:    env.clock.Now(),
		Hash:          fleetHash("alice-huge"),
		Envelope:      big,
	}); code != http.StatusRequestEntityTooLarge || !strings.Contains(string(body), "too_large") {
		t.Fatalf("stored cap PUT = %d body=%s, want 413", code, string(body))
	}

	// Alice legacy full machine (no repositories copy) shared at repositories.
	const mAliceLegacy = "22222222222222222222222222222222"
	tokLegacy := env.enroll(t, "alice", mAliceLegacy, "alice-legacy", cockpit.LevelFull, []facade4cockpit.DecideShare{
		{SpaceID: "team_zeta", Level: cockpit.ShareRepositories},
	})
	if code, body := env.putSnapshot(t, tokLegacy, cockpit.SnapshotRequest{
		SchemaVersion: cockpit.SchemaVersion,
		Detail:        cockpit.LevelFull,
		ObservedAt:    env.clock.Now(),
		Hash:          fleetHash("legacy-v1"),
		Envelope:      fullEnv,
	}); code != http.StatusOK {
		t.Fatalf("PUT snapshot legacy = %d body=%s", code, string(body))
	}

	// Bob full machine shared at summary.
	const mBobSum = "33333333333333333333333333333333"
	tokBob := env.enroll(t, "bob", mBobSum, "bob-dev", cockpit.LevelFull, []facade4cockpit.DecideShare{
		{SpaceID: "team_zeta", Level: cockpit.ShareSummary},
	})
	if code, body := env.putSnapshot(t, tokBob, cockpit.SnapshotRequest{
		SchemaVersion:        cockpit.SchemaVersion,
		Detail:               cockpit.LevelFull,
		TaskKeyID:            tkID,
		ObservedAt:           env.clock.Now(),
		Hash:                 fleetHash("bob-v1"),
		Envelope:             fullEnv,
		RepositoriesEnvelope: reposEnv,
	}); code != http.StatusOK {
		t.Fatalf("PUT snapshot bob = %d body=%s", code, string(body))
	}

	// Former member enrolled then removed -> must be absent.
	const mFormer = "44444444444444444444444444444444"
	_ = env.enroll(t, "former", mFormer, "former-dev", cockpit.LevelRepositories, []facade4cockpit.DecideShare{
		{SpaceID: "team_zeta", Level: cockpit.ShareRepositories},
	})
	env.spaces.mu.Lock()
	delete(env.spaces.spaces, "former")
	env.spaces.mu.Unlock()

	// Seed a revoked share in team_zeta -> must be absent.
	_ = env.db.RunReadwriteTransaction(context.Background(), func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		return dal4cockpit.SetShare(txCtx, tx, &dbo4cockpit.ShareDbo{
			OwnerUserID:  "alice",
			MachineID:    "55555555555555555555555555555555",
			MachineKeyID: dal4cockpit.OwnerScopedMachineKey("alice", "55555555555555555555555555555555"),
			SpaceID:      "team_zeta",
			Level:        cockpit.ShareRepositories,
			State:        dbo4cockpit.ShareStateRevoked,
			CreatedBy:    "alice",
			CreatedAt:    env.clock.Now(),
			UpdatedAt:    env.clock.Now(),
		})
	})

	// 3. Personal space fleet at full.
	resp, body := env.doViewerReq(t, http.MethodGet, "/v0/cockpit/spaces/personal_alice/fleet", "alice", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("personal fleet = %d body=%s", resp.StatusCode, string(body))
	}
	if !strings.Contains(string(body), "secret-task-1") || !strings.Contains(string(body), "feat/secret-branch-1") {
		t.Fatalf("personal fleet must show full details: %s", string(body))
	}

	// 4. Team space fleet read by spectator: verify levels, redaction, ETag, 304, headers.
	resp1, body1 := env.doViewerReq(t, http.MethodGet, "/v0/cockpit/spaces/team_zeta/fleet", "spec", nil)
	if resp1.StatusCode != http.StatusOK {
		t.Fatalf("team fleet = %d body=%s", resp1.StatusCode, string(body1))
	}
	etag1 := resp1.Header.Get("ETag")
	wantSum := sha256.Sum256(body1)
	wantETag := `"` + hex.EncodeToString(wantSum[:]) + `"`
	if etag1 != wantETag {
		t.Fatalf("ETag = %q, want %q", etag1, wantETag)
	}
	if resp1.Header.Get("Cache-Control") != "private, no-cache" || resp1.Header.Get("Vary") != "Authorization" {
		t.Fatalf("unexpected cache headers: CC=%q Vary=%q", resp1.Header.Get("Cache-Control"), resp1.Header.Get("Vary"))
	}
	if strings.Contains(string(body1), "secret-task-1") || strings.Contains(string(body1), "feat/secret-branch-1") {
		t.Fatalf("team fleet leaked full task/branch name: %s", string(body1))
	}
	var teamDoc facade4cockpit.SpaceFleetDocument
	if err := json.Unmarshal(body1, &teamDoc); err != nil {
		t.Fatalf("unmarshal team fleet: %v", err)
	}
	if len(teamDoc.Machines) != 3 {
		t.Fatalf("expected 3 active machines in team_zeta, got %d: %+v", len(teamDoc.Machines), teamDoc.Machines)
	}
	// Verify pending share in corp_alpha is absent.
	respCorp, bodyCorp := env.doViewerReq(t, http.MethodGet, "/v0/cockpit/spaces/corp_alpha/fleet", "alice", nil)
	if respCorp.StatusCode != http.StatusOK {
		t.Fatalf("corp fleet = %d", respCorp.StatusCode)
	}
	var corpDoc facade4cockpit.SpaceFleetDocument
	_ = json.Unmarshal(bodyCorp, &corpDoc)
	if len(corpDoc.Machines) != 0 {
		t.Fatalf("pending share must be absent in corp_alpha, got %+v", corpDoc.Machines)
	}

	// Verify Bob's summary entry has no repo identity.
	bobJSON, _ := json.Marshal(teamDoc.Machines[2])
	if strings.Contains(string(bobJSON), "acme/secret-repo") || strings.Contains(string(bobJSON), `"fleet"`) {
		t.Fatalf("summary machine entry leaked repo identity or fleet: %s", string(bobJSON))
	}
	// Verify legacy machine degraded to summary with level_note.
	if teamDoc.Machines[0].MachineID != mAliceLegacy || teamDoc.Machines[0].EffectiveLevel != cockpit.ShareSummary ||
		teamDoc.Machines[0].LevelNote != facade4cockpit.LevelNoteRepositoriesCopyMissing {
		t.Fatalf("unexpected legacy machine entry: %+v", teamDoc.Machines[0])
	}

	// 5. ETag stability and 304 variants (exact, list, weak, wildcard) + non-matching If-None-Match.
	resp2, body2 := env.doViewerReq(t, http.MethodGet, "/v0/cockpit/spaces/team_zeta/fleet", "spec", nil)
	if resp2.StatusCode != http.StatusOK || resp2.Header.Get("ETag") != etag1 || !bytes.Equal(body1, body2) {
		t.Fatalf("ETag or body unstable across identical reads: %q vs %q", etag1, resp2.Header.Get("ETag"))
	}
	for _, inm := range []string{
		etag1,
		`"other", ` + etag1 + `, "another"`,
		`W/` + etag1,
		`*`,
		`"other", *`,
	} {
		r304, b304 := env.doViewerReq(t, http.MethodGet, "/v0/cockpit/spaces/team_zeta/fleet", "spec", map[string]string{"If-None-Match": inm})
		if r304.StatusCode != http.StatusNotModified || len(b304) != 0 || r304.Header.Get("ETag") != etag1 {
			t.Fatalf("If-None-Match=%q -> status=%d bodyLen=%d etag=%q", inm, r304.StatusCode, len(b304), r304.Header.Get("ETag"))
		}
	}
	for _, nonMatch := range []string{`"different"`, `"unclosed`, `unquoted, "other"`, `   `} {
		r200, _ := env.doViewerReq(t, http.MethodGet, "/v0/cockpit/spaces/team_zeta/fleet", "spec", map[string]string{"If-None-Match": nonMatch})
		if r200.StatusCode != http.StatusOK {
			t.Fatalf("non-matching If-None-Match=%q -> status=%d, want 200", nonMatch, r200.StatusCode)
		}
	}

	// 6. Publishing a new snapshot changes the ETag.
	reposEnv2 := json.RawMessage(`{"schema_version":1,"fleet":{"schema_version":2,"repositories":[{"id":"repo-00000000000000000001","host":"github.com","name":"acme/secret-repo","default_branch":"main"},{"id":"repo-00000000000000000002","host":"gitlab.com","name":"acme/second-repo","default_branch":"main"}],"worktrees":[],"pull_requests":[],"agents":[]}}`)
	if code, body := env.putSnapshot(t, tokAlice, cockpit.SnapshotRequest{
		SchemaVersion:        cockpit.SchemaVersion,
		Detail:               cockpit.LevelFull,
		TaskKeyID:            tkID,
		ObservedAt:           env.clock.Now(),
		Hash:                 fleetHash("alice-v2"),
		Envelope:             fullEnv,
		RepositoriesEnvelope: reposEnv2,
	}); code != http.StatusOK {
		t.Fatalf("PUT v2 snapshot = %d body=%s", code, string(body))
	}
	respChanged, _ := env.doViewerReq(t, http.MethodGet, "/v0/cockpit/spaces/team_zeta/fleet", "spec", map[string]string{"If-None-Match": etag1})
	if respChanged.StatusCode != http.StatusOK || respChanged.Header.Get("ETag") == etag1 {
		t.Fatalf("expected 200 and new ETag after snapshot update: status=%d old=%q new=%q", respChanged.StatusCode, etag1, respChanged.Header.Get("ETag"))
	}

	// 7. Cockpit states via fake clock & error heartbeat.
	env.clock.Advance(121 * time.Second)
	_, staleBody := env.doViewerReq(t, http.MethodGet, "/v0/cockpit/spaces/personal_alice/fleet", "alice", nil)
	if !strings.Contains(string(staleBody), `"cockpit_state":"stale"`) {
		t.Fatalf("expected stale state: %s", string(staleBody))
	}
	env.clock.Advance(24 * time.Hour)
	_, offBody := env.doViewerReq(t, http.MethodGet, "/v0/cockpit/spaces/personal_alice/fleet", "alice", nil)
	if !strings.Contains(string(offBody), `"cockpit_state":"offline"`) {
		t.Fatalf("expected offline state: %s", string(offBody))
	}
	// Error heartbeat sets cockpit_state=error immediately.
	if code := env.postHeartbeat(t, tokAlice, cockpit.HeartbeatRequest{
		SchemaVersion: cockpit.SchemaVersion,
		ObservedAt:    env.clock.Now(),
		WBVersion:     "0.212.0",
		LastError:     cockpit.ErrorUnreachable,
	}); code != http.StatusNoContent {
		t.Fatalf("error heartbeat = %d", code)
	}
	_, errBody := env.doViewerReq(t, http.MethodGet, "/v0/cockpit/spaces/personal_alice/fleet", "alice", nil)
	if !strings.Contains(string(errBody), `"cockpit_state":"error"`) || !strings.Contains(string(errBody), `"cockpit_error":"unreachable"`) {
		t.Fatalf("expected error state with unreachable: %s", string(errBody))
	}

	// 8. Fleet read rate limit (burst 20 -> 21st gets 429 with Retry-After).
	for i := range const4cockpit.FleetReadRateLimitBurst {
		r, _ := env.doViewerReq(t, http.MethodGet, "/v0/cockpit/spaces/team_zeta/fleet", "nopersonal", nil)
		if r.StatusCode != http.StatusOK {
			t.Fatalf("burst %d = %d, want 200", i+1, r.StatusCode)
		}
	}
	r429, _ := env.doViewerReq(t, http.MethodGet, "/v0/cockpit/spaces/team_zeta/fleet", "nopersonal", nil)
	if r429.StatusCode != http.StatusTooManyRequests || r429.Header.Get("Retry-After") == "" {
		t.Fatalf("21st burst request = %d Retry-After=%q, want 429", r429.StatusCode, r429.Header.Get("Retry-After"))
	}
	// /spaces shares the fleet_read bucket, so it is throttled too.
	if r, _ := env.doViewerReq(t, http.MethodGet, "/v0/cockpit/spaces", "nopersonal", nil); r.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("/spaces after the fleet_read burst = %d, want 429", r.StatusCode)
	}

	// 9. Verify request logs never contain secrets/bodies or raw space IDs.
	logs := env.logBuf.String()
	if !strings.Contains(logs, "/v0/cockpit/spaces/{space}/fleet") {
		t.Fatalf("expected templated route in logs: %s", logs)
	}
	for _, secret := range []string{"secret-task-1", "feat/secret-branch-1", "acme/secret-repo", "team_zeta"} {
		if strings.Contains(logs, secret) {
			t.Fatalf("request log leaked %q:\n%s", secret, logs)
		}
	}
}

func TestFleetReadLimiterErrorReturns500(t *testing.T) {
	t.Parallel()
	db, _ := firestorepolicy.ProtectRootCollections(dalgo2memory.New(dalgo2memory.FirestoreProfile()))
	clock := &testClock{now: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}
	svc, _ := facade4cockpit.NewService(facade4cockpit.Config{
		DB:      db,
		Pepper:  bytes.Repeat([]byte{0x7c}, 32),
		Clock:   clock,
		Spaces:  &testSpaces{},
		Limiter: failingLimiter{},
	})
	h := api4cockpit.NewHandler(api4cockpit.HandlerOptions{Service: svc, Viewer: headerViewer{}, Clock: clock})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v0/cockpit/spaces/team_a/fleet", nil)
	req.Header.Set("X-Test-User", "alice")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on limiter error, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/v0/cockpit/spaces", nil)
	req.Header.Set("X-Test-User", "alice")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on limiter error for /spaces, got %d", rec.Code)
	}
}
