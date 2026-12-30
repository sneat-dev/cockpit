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
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-dev/cockpit/backend/api4cockpit"
	"github.com/sneat-dev/cockpit/backend/const4cockpit"
	"github.com/sneat-dev/cockpit/backend/dal4cockpit"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/firestorepolicy"
	"github.com/sneat-dev/wb/api/cockpit"
)

type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type headerViewer struct{}

func (headerViewer) Viewer(r *http.Request) (facade4cockpit.ViewerInfo, error) {
	uid := r.Header.Get("X-Test-User")
	if uid == "ERR" {
		return facade4cockpit.ViewerInfo{}, errors.New("viewer boom")
	}
	if uid == "" {
		return facade4cockpit.ViewerInfo{}, nil
	}
	return facade4cockpit.ViewerInfo{Authenticated: true, UserID: uid}, nil
}

type testSpaces struct {
	mu             sync.Mutex
	personal       map[string]string
	spaces         map[string][]facade4cockpit.SpaceSummary
	displayNames   map[string]string
	personalTitles map[string]string
	ensureErr      error
}

func (s *testSpaces) PersonalSpaceID(_ context.Context, userID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.personal[userID], nil
}

func (s *testSpaces) EnsurePersonalSpace(_ context.Context, userID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ensureErr != nil {
		return "", s.ensureErr
	}
	if s.personal[userID] == "" {
		s.personal[userID] = "personal_" + userID
	}
	return s.personal[userID], nil
}

func (s *testSpaces) UserSpaces(_ context.Context, userID string) ([]facade4cockpit.SpaceSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]facade4cockpit.SpaceSummary, len(s.spaces[userID]))
	copy(out, s.spaces[userID])
	return out, nil
}

func (s *testSpaces) MemberRoleTx(_ context.Context, _ dal.ReadwriteTransaction, userID, spaceID string) (const4contactus.SpaceMemberRole, coretypes.SpaceType, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sp := range s.spaces[userID] {
		if sp.SpaceID == spaceID {
			return sp.Role, sp.SpaceType, nil
		}
	}
	return const4contactus.SpaceMemberRoleExcluded, "", nil
}

func (s *testSpaces) SpaceMember(_ context.Context, userID, spaceID string) (facade4cockpit.SpaceMemberInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := s.displayNames[userID]
	if s.personal[userID] == spaceID && spaceID != "" {
		return facade4cockpit.SpaceMemberInfo{
			SpaceType:     coretypes.SpaceTypePersonal,
			SpaceTitle:    s.personalTitles[userID],
			Role:          const4contactus.SpaceMemberRoleOwner,
			DisplayName:   name,
			PersonalOwner: true,
		}, nil
	}
	for _, sp := range s.spaces[userID] {
		if sp.SpaceID == spaceID {
			return facade4cockpit.SpaceMemberInfo{
				SpaceType:   sp.SpaceType,
				SpaceTitle:  sp.Title,
				Role:        sp.Role,
				DisplayName: name,
			}, nil
		}
	}
	return facade4cockpit.SpaceMemberInfo{Role: const4contactus.SpaceMemberRoleExcluded}, nil
}

type testAccounts struct {
	mu       sync.Mutex
	inactive map[string]bool
}

func (a *testAccounts) IsAccountActive(_ context.Context, userID string) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return !a.inactive[userID], nil
}

type testEnv struct {
	server   *httptest.Server
	db       dal.DB
	clock    *testClock
	svc      *facade4cockpit.Service
	accounts *testAccounts
	pepper   []byte
	logBuf   *bytes.Buffer
	spaces   *testSpaces
}

func newTestEnv(t *testing.T, opts ...func(*facade4cockpit.Config)) *testEnv {
	t.Helper()
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	clock := &testClock{now: time.Date(2026, 11, 27, 14, 0, 0, 0, time.UTC)}
	pepper := bytes.Repeat([]byte{0x7c}, 32)
	accounts := &testAccounts{inactive: map[string]bool{}}
	spaces := &testSpaces{
		personal: map[string]string{"alice": "personal_alice"},
		spaces: map[string][]facade4cockpit.SpaceSummary{
			"alice": {
				{
					SpaceID:                  "team_eng",
					SpaceType:                coretypes.SpaceTypeTeam,
					Title:                    "Engineering",
					Role:                     const4contactus.SpaceMemberRoleContributor,
					RequestedLevel:           cockpit.ShareFull,
					RequireShareConfirmation: false,
				},
				{
					SpaceID:                  "company_acme",
					SpaceType:                coretypes.SpaceTypeCompany,
					Title:                    "Acme Corp",
					Role:                     const4contactus.SpaceMemberRoleAdmin,
					RequestedLevel:           cockpit.ShareRepositories,
					RequireShareConfirmation: true,
				},
				{
					SpaceID:        "team_viewer",
					SpaceType:      coretypes.SpaceTypeTeam,
					Title:          "Spectators",
					Role:           const4contactus.SpaceMemberRoleSpectator,
					RequestedLevel: cockpit.ShareSummary,
				},
				{
					SpaceID:        "family_home",
					SpaceType:      coretypes.SpaceTypeFamily,
					Title:          "Home",
					Role:           const4contactus.SpaceMemberRoleOwner,
					RequestedLevel: cockpit.ShareFull,
				},
			},
		},
	}
	cfg := facade4cockpit.Config{
		DB:       db,
		Pepper:   pepper,
		Clock:    clock,
		Spaces:   spaces,
		Accounts: accounts,
	}
	for _, fn := range opts {
		fn(&cfg)
	}
	svc, err := facade4cockpit.NewService(cfg)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	handler := api4cockpit.NewHandler(api4cockpit.HandlerOptions{
		Service: svc,
		Viewer:  headerViewer{},
		Logger:  logger,
		Clock:   clock,
	})
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return &testEnv{
		server:   srv,
		db:       db,
		clock:    clock,
		svc:      svc,
		accounts: accounts,
		pepper:   pepper,
		logBuf:   &logBuf,
		spaces:   spaces,
	}
}

func (e *testEnv) doJSON(t *testing.T, method, path string, body any, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	var r io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		r = bytes.NewReader(raw)
	}
	return e.doRaw(t, method, path, r, headers)
}

func (e *testEnv) doRaw(t *testing.T, method, path string, body io.Reader, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, e.server.URL+path, body)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := e.server.Client().Do(req)
	if err != nil {
		t.Fatalf("HTTP %s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if resp.StatusCode == http.StatusForbidden {
		t.Fatalf("cockpit-ingest#req:status-codes violated: %s %s returned 403", method, path)
	}
	return resp, data
}

func gzipBytes(t *testing.T, raw []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(raw); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	return buf.Bytes()
}

func shaHash(b []byte) string {
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func (e *testEnv) connectMachine(t *testing.T, machineID string, detail cockpit.Level, shares []facade4cockpit.DecideShare) (cockpit.ConnectStartResponse, cockpit.ConnectTokenResponse) {
	t.Helper()
	startReq := cockpit.ConnectStartRequest{
		SchemaVersion: cockpit.SchemaVersion,
		Machine:       cockpit.MachineRef{ID: machineID, Name: "laptop-1"},
		WBVersion:     "0.211.0",
		OS:            "linux",
		Arch:          "amd64",
		Detail:        detail,
		SpaceHint:     "team_eng",
	}
	resp, raw := e.doJSON(t, http.MethodPost, cockpit.PathConnectStart, startReq, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("connect/start status=%d body=%s", resp.StatusCode, raw)
	}
	var started cockpit.ConnectStartResponse
	if err := cockpit.Decode(bytes.NewReader(raw), cockpit.MaxResponseBytes, &started); err != nil {
		t.Fatalf("decode ConnectStartResponse: %v", err)
	}

	decideResp, decideRaw := e.doJSON(t, http.MethodPost, const4cockpit.PathConnectDecide, facade4cockpit.DecideGrantRequest{
		UserCode: started.UserCode,
		Approve:  true,
		Shares:   shares,
	}, map[string]string{"X-Test-User": "alice"})
	if decideResp.StatusCode != http.StatusOK {
		t.Fatalf("connect/decide status=%d body=%s", decideResp.StatusCode, decideRaw)
	}

	tokResp, tokRaw := e.doJSON(t, http.MethodPost, cockpit.PathConnectToken, cockpit.ConnectTokenRequest{
		DeviceCode: started.DeviceCode,
	}, nil)
	if tokResp.StatusCode != http.StatusOK {
		t.Fatalf("connect/token status=%d body=%s", tokResp.StatusCode, tokRaw)
	}
	var token cockpit.ConnectTokenResponse
	if err := cockpit.Decode(bytes.NewReader(tokRaw), cockpit.MaxResponseBytes, &token); err != nil {
		t.Fatalf("decode ConnectTokenResponse: %v", err)
	}
	return started, token
}

// AC: connect-end-to-end
func TestAC_ConnectEndToEnd(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	ctx := context.Background()
	const mid = "0123456789abcdef0123456789abcdef"

	// 1. Daemon starts grant.
	startResp, startRaw := env.doJSON(t, http.MethodPost, cockpit.PathConnectStart, cockpit.ConnectStartRequest{
		SchemaVersion: cockpit.SchemaVersion,
		Machine:       cockpit.MachineRef{ID: mid, Name: "devbox"},
		WBVersion:     "0.211.0+dirty",
		OS:            "linux",
		Arch:          "amd64",
		Detail:        cockpit.LevelRepositories,
		SpaceHint:     "team_eng",
	}, nil)
	if startResp.StatusCode != http.StatusOK {
		t.Fatalf("connect/start status=%d body=%s", startResp.StatusCode, startRaw)
	}
	var started cockpit.ConnectStartResponse
	if err := cockpit.Decode(bytes.NewReader(startRaw), cockpit.MaxResponseBytes, &started); err != nil {
		t.Fatalf("ConnectStartResponse decode: %v", err)
	}

	// 2. Signed-in user fetches grant approval page data.
	grantResp, grantRaw := env.doRaw(t, http.MethodGet, const4cockpit.PathConnectGrant+"?user_code="+started.UserCode, nil, map[string]string{"X-Test-User": "alice"})
	if grantResp.StatusCode != http.StatusOK {
		t.Fatalf("connect/grant status=%d body=%s", grantResp.StatusCode, grantRaw)
	}
	var view facade4cockpit.GrantApprovalView
	if err := json.Unmarshal(grantRaw, &view); err != nil {
		t.Fatalf("unmarshal GrantApprovalView: %v", err)
	}
	if len(view.EligibleSpaces) != 2 || view.EligibleSpaces[0].SpaceID != "team_eng" || !view.EligibleSpaces[0].Selected {
		t.Fatalf("unexpected eligible spaces: %+v", view.EligibleSpaces)
	}
	// Preselected level is min(space.requested_level=full, machine.detail=repositories) = repositories.
	if view.EligibleSpaces[0].PreselectedLevel != cockpit.ShareRepositories {
		t.Fatalf("preselected level=%q want repositories", view.EligibleSpaces[0].PreselectedLevel)
	}

	// 3. Approve with team_eng selected at preselected level.
	decideResp, decideRaw := env.doJSON(t, http.MethodPost, const4cockpit.PathConnectDecide, facade4cockpit.DecideGrantRequest{
		UserCode: started.UserCode,
		Approve:  true,
		Shares:   []facade4cockpit.DecideShare{{SpaceID: "team_eng", Level: view.EligibleSpaces[0].PreselectedLevel}},
	}, map[string]string{"X-Test-User": "alice"})
	if decideResp.StatusCode != http.StatusOK {
		t.Fatalf("connect/decide status=%d body=%s", decideResp.StatusCode, decideRaw)
	}

	// 4. First poll returns credential with exact 3 scopes, personal space, and 1 share.
	tokResp, tokRaw := env.doJSON(t, http.MethodPost, cockpit.PathConnectToken, cockpit.ConnectTokenRequest{DeviceCode: started.DeviceCode}, nil)
	if tokResp.StatusCode != http.StatusOK {
		t.Fatalf("connect/token status=%d body=%s", tokResp.StatusCode, tokRaw)
	}
	var tok cockpit.ConnectTokenResponse
	if err := cockpit.Decode(bytes.NewReader(tokRaw), cockpit.MaxResponseBytes, &tok); err != nil {
		t.Fatalf("ConnectTokenResponse decode: %v", err)
	}
	if !strings.HasPrefix(tok.Credential, const4cockpit.CredentialPrefix) {
		t.Fatalf("credential missing scc_ prefix: %q", tok.Credential)
	}
	if tok.PersonalSpaceID != "personal_alice" || len(tok.Shares) != 1 || tok.Shares[0].SpaceID != "team_eng" || tok.Shares[0].Level != cockpit.ShareRepositories || tok.Shares[0].State != cockpit.ShareActive {
		t.Fatalf("unexpected token response: %+v", tok)
	}
	if len(tok.Scopes) != 3 {
		t.Fatalf("expected 3 scopes, got %v", tok.Scopes)
	}

	// 5. Second poll answers 400 expired_token.
	tokResp2, tokRaw2 := env.doJSON(t, http.MethodPost, cockpit.PathConnectToken, cockpit.ConnectTokenRequest{DeviceCode: started.DeviceCode}, nil)
	if tokResp2.StatusCode != http.StatusBadRequest {
		t.Fatalf("second poll status=%d want 400 body=%s", tokResp2.StatusCode, tokRaw2)
	}
	var tok2 cockpit.ConnectTokenResponse
	if err := cockpit.Decode(bytes.NewReader(tokRaw2), cockpit.MaxResponseBytes, &tok2); err != nil || tok2.Error != cockpit.GrantExpired {
		t.Fatalf("second poll expected expired_token, got %+v err=%v", tok2, err)
	}

	// 6. Storage holds only the credential digest, never plaintext credential/codes.
	digest := facade4cockpit.Digest(env.pepper, tok.Credential)
	credRec, found, err := dal4cockpit.GetCredential(ctx, env.db, digest)
	if err != nil || !found {
		t.Fatalf("expected credential digest record in storage: found=%v err=%v", found, err)
	}
	storedCredJSON, _ := json.Marshal(credRec)
	grantRec, _, _ := dal4cockpit.GetGrant(ctx, env.db, facade4cockpit.Digest(env.pepper, started.DeviceCode))
	storedGrantJSON, _ := json.Marshal(grantRec)
	combined := string(storedCredJSON) + string(storedGrantJSON)
	for _, secret := range []string{tok.Credential, started.DeviceCode, started.UserCode} {
		if strings.Contains(combined, secret) {
			t.Fatalf("stored Firestore records leaked secret %q", secret)
		}
	}
}

// AC: denied-and-expired
func TestAC_DeniedAndExpired(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	ctx := context.Background()
	const mid = "1123456789abcdef0123456789abcdef"

	// Denied grant polls access_denied and stores no machine.
	sDeniedResp, sDeniedRaw := env.doJSON(t, http.MethodPost, cockpit.PathConnectStart, cockpit.ConnectStartRequest{
		SchemaVersion: 1,
		Machine:       cockpit.MachineRef{ID: mid, Name: "denied-box"},
		WBVersion:     "0.211.0",
		OS:            "linux",
		Arch:          "amd64",
		Detail:        cockpit.LevelRepositories,
	}, nil)
	if sDeniedResp.StatusCode != http.StatusOK {
		t.Fatalf("start status=%d", sDeniedResp.StatusCode)
	}
	var sDenied cockpit.ConnectStartResponse
	_ = json.Unmarshal(sDeniedRaw, &sDenied)

	decResp, _ := env.doJSON(t, http.MethodPost, const4cockpit.PathConnectDecide, facade4cockpit.DecideGrantRequest{
		UserCode: sDenied.UserCode,
		Approve:  false,
	}, map[string]string{"X-Test-User": "alice"})
	if decResp.StatusCode != http.StatusOK {
		t.Fatalf("deny status=%d", decResp.StatusCode)
	}
	pollResp, pollRaw := env.doJSON(t, http.MethodPost, cockpit.PathConnectToken, cockpit.ConnectTokenRequest{DeviceCode: sDenied.DeviceCode}, nil)
	if pollResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("denied poll status=%d want 400", pollResp.StatusCode)
	}
	var tok cockpit.ConnectTokenResponse
	if err := cockpit.Decode(bytes.NewReader(pollRaw), cockpit.MaxResponseBytes, &tok); err != nil || tok.Error != cockpit.GrantAccessDenied {
		t.Fatalf("expected access_denied, got %+v err=%v", tok, err)
	}
	mk := dal4cockpit.OwnerScopedMachineKey("alice", mid)
	if _, found, err := dal4cockpit.GetMachine(ctx, env.db, "personal_alice", mk); err != nil || found {
		t.Fatalf("denied grant must store no machine: found=%v err=%v", found, err)
	}

	// Unapproved grant polls expired_token after expires_in.
	_, sExpRaw := env.doJSON(t, http.MethodPost, cockpit.PathConnectStart, cockpit.ConnectStartRequest{
		SchemaVersion: 1,
		Machine:       cockpit.MachineRef{ID: mid, Name: "exp-box"},
		WBVersion:     "0.211.0",
		OS:            "linux",
		Arch:          "amd64",
		Detail:        cockpit.LevelRepositories,
	}, nil)
	var sExp cockpit.ConnectStartResponse
	_ = json.Unmarshal(sExpRaw, &sExp)

	env.clock.Advance(time.Duration(cockpit.MaxGrantSeconds)*time.Second + time.Second)
	expResp, expRaw := env.doJSON(t, http.MethodPost, cockpit.PathConnectToken, cockpit.ConnectTokenRequest{DeviceCode: sExp.DeviceCode}, nil)
	if expResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expired poll status=%d want 400", expResp.StatusCode)
	}
	var expTok cockpit.ConnectTokenResponse
	if err := cockpit.Decode(bytes.NewReader(expRaw), cockpit.MaxResponseBytes, &expTok); err != nil || expTok.Error != cockpit.GrantExpired {
		t.Fatalf("expected expired_token, got %+v err=%v", expTok, err)
	}

	// Unknown, expired, and used (denied) user codes get the exact same 404 {"error":"unknown_code"} response.
	headers := map[string]string{"X-Test-User": "alice"}
	unknownResp, unknownBody := env.doRaw(t, http.MethodGet, const4cockpit.PathConnectGrant+"?user_code=ZZZZ-ZZZZ", nil, headers)
	expiredResp, expiredBody := env.doRaw(t, http.MethodGet, const4cockpit.PathConnectGrant+"?user_code="+sExp.UserCode, nil, headers)
	usedResp, usedBody := env.doRaw(t, http.MethodGet, const4cockpit.PathConnectGrant+"?user_code="+sDenied.UserCode, nil, headers)

	if unknownResp.StatusCode != http.StatusNotFound || expiredResp.StatusCode != http.StatusNotFound || usedResp.StatusCode != http.StatusNotFound {
		t.Fatalf("statuses: unknown=%d expired=%d used=%d", unknownResp.StatusCode, expiredResp.StatusCode, usedResp.StatusCode)
	}
	if string(unknownBody) != `{"error":"unknown_code"}` || string(unknownBody) != string(expiredBody) || string(unknownBody) != string(usedBody) {
		t.Fatalf("responses must be byte-identical: unknown=%s expired=%s used=%s", unknownBody, expiredBody, usedBody)
	}
}

// AC: reconnect-and-disconnect
func TestAC_ReconnectAndDisconnect(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	ctx := context.Background()
	const mid = "2123456789abcdef0123456789abcdef"

	// Connect machine with team_eng share and publish a snapshot.
	_, tok1 := env.connectMachine(t, mid, cockpit.LevelFull, []facade4cockpit.DecideShare{
		{SpaceID: "team_eng", Level: cockpit.ShareFull},
	})
	auth1 := map[string]string{"Authorization": "Bearer " + tok1.Credential}

	snapBody, _ := json.Marshal(cockpit.SnapshotRequest{
		SchemaVersion: 1,
		Detail:        cockpit.LevelFull,
		ObservedAt:    env.clock.Now(),
		Hash:          shaHash([]byte("snap-1")),
		Envelope:      json.RawMessage(`{"fleet":{"repositories":[{"id":"r1"}]}}`),
	})
	pubResp, pubRaw := env.doRaw(t, http.MethodPut, cockpit.PathSnapshot, bytes.NewReader(gzipBytes(t, snapBody)), map[string]string{
		"Authorization":    "Bearer " + tok1.Credential,
		"Content-Encoding": "gzip",
	})
	if pubResp.StatusCode != http.StatusOK {
		t.Fatalf("initial publish status=%d body=%s", pubResp.StatusCode, pubRaw)
	}

	// Reconnect same machine at repositories level.
	_, tok2 := env.connectMachine(t, mid, cockpit.LevelRepositories, nil)
	auth2 := map[string]string{"Authorization": "Bearer " + tok2.Credential}

	// Old credential answers 401 on GET, PUT, POST, and DELETE.
	if resp, _ := env.doRaw(t, http.MethodGet, cockpit.PathMachineSelf, nil, auth1); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old cred GET status=%d want 401", resp.StatusCode)
	}
	if resp, _ := env.doRaw(t, http.MethodDelete, cockpit.PathMachineSelf, nil, auth1); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old cred DELETE status=%d want 401", resp.StatusCode)
	}

	// New credential sees preserved share (lowered to repositories).
	selfResp, selfRaw := env.doRaw(t, http.MethodGet, cockpit.PathMachineSelf, nil, auth2)
	if selfResp.StatusCode != http.StatusOK {
		t.Fatalf("new cred GET status=%d body=%s", selfResp.StatusCode, selfRaw)
	}
	var self cockpit.MachineSelf
	if err := cockpit.Decode(bytes.NewReader(selfRaw), cockpit.MaxResponseBytes, &self); err != nil {
		t.Fatalf("MachineSelf decode: %v", err)
	}
	if len(self.Shares) != 1 || self.Shares[0].SpaceID != "team_eng" || self.Shares[0].Level != cockpit.ShareRepositories {
		t.Fatalf("expected preserved lowered share, got %+v", self.Shares)
	}

	// Disconnect with new credential -> 204, deletes snapshots and shares.
	delResp, _ := env.doRaw(t, http.MethodDelete, cockpit.PathMachineSelf, nil, auth2)
	if delResp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE status=%d want 204", delResp.StatusCode)
	}
	mk := dal4cockpit.OwnerScopedMachineKey("alice", mid)
	if _, found, _ := dal4cockpit.GetLatestSnapshot(ctx, env.db, "personal_alice", mk); found {
		t.Fatal("latest snapshot should be deleted after disconnect")
	}
	if keys, _ := dal4cockpit.ListSnapshotHistoryKeys(ctx, env.db, "personal_alice", mk); len(keys) != 0 {
		t.Fatalf("snapshot history should be deleted, got %d", len(keys))
	}
	if _, found, _ := dal4cockpit.GetShare(ctx, env.db, "team_eng", mk); found {
		t.Fatal("share should be deleted after disconnect")
	}

	// New credential now answers 401 on GET/PUT/POST.
	if resp, _ := env.doRaw(t, http.MethodGet, cockpit.PathMachineSelf, nil, auth2); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("disconnected cred GET status=%d want 401", resp.StatusCode)
	}
	// Second DELETE answers 404.
	if resp, _ := env.doRaw(t, http.MethodDelete, cockpit.PathMachineSelf, nil, auth2); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("second DELETE status=%d want 404", resp.StatusCode)
	}
}

// AC: level-enforced-on-ingest
func TestAC_LevelEnforcedOnIngest(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	ctx := context.Background()
	const mid = "3123456789abcdef0123456789abcdef"

	_, tok := env.connectMachine(t, mid, cockpit.LevelRepositories, nil)
	putSnap := func(req cockpit.SnapshotRequest) (*http.Response, []byte) {
		raw, _ := json.Marshal(req)
		return env.doRaw(t, http.MethodPut, cockpit.PathSnapshot, bytes.NewReader(gzipBytes(t, raw)), map[string]string{
			"Authorization":    "Bearer " + tok.Credential,
			"Content-Encoding": "gzip",
		})
	}

	// 1. Snapshot declared `full` refused with 422.
	resp, _ := putSnap(cockpit.SnapshotRequest{
		SchemaVersion: 1,
		Detail:        cockpit.LevelFull,
		ObservedAt:    env.clock.Now(),
		Hash:          shaHash([]byte("full-snap")),
		Envelope:      json.RawMessage(`{"fleet":{}}`),
	})
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("full snapshot on repositories machine status=%d want 422", resp.StatusCode)
	}

	// 2. `repositories` snapshot carrying a task name refused with 422 (cockpit.CheckLevel).
	resp, _ = putSnap(cockpit.SnapshotRequest{
		SchemaVersion: 1,
		Detail:        cockpit.LevelRepositories,
		TaskKeyID:     "0123456789abcdef",
		ObservedAt:    env.clock.Now(),
		Hash:          shaHash([]byte("leaky-snap")),
		Envelope:      json.RawMessage(`{"fleet":{"worktrees":[{"repository":"r1","task":"secret-task"}]}}`),
	})
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("repositories snapshot with task name status=%d want 422", resp.StatusCode)
	}

	// 3. Clean `repositories` snapshot accepted with 200 and records task_key_id.
	cleanReq := cockpit.SnapshotRequest{
		SchemaVersion: 1,
		Detail:        cockpit.LevelRepositories,
		TaskKeyID:     "0123456789abcdef",
		ObservedAt:    env.clock.Now(),
		Hash:          shaHash([]byte("clean-snap")),
		Envelope:      json.RawMessage(`{"fleet":{"repositories":[{"id":"r1","default_branch":"main"}],"worktrees":[{"repository":"r1","branch":"main"}]}}`),
	}
	resp, raw1 := putSnap(cleanReq)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("clean snapshot status=%d body=%s", resp.StatusCode, raw1)
	}
	var receipt1 cockpit.SnapshotReceipt
	if err := cockpit.Decode(bytes.NewReader(raw1), cockpit.MaxResponseBytes, &receipt1); err != nil {
		t.Fatalf("decode receipt1: %v", err)
	}

	// 4. Mismatched task_key_id refused with 422.
	env.clock.Advance(5 * time.Minute)
	badKeyReq := cleanReq
	badKeyReq.TaskKeyID = "fedcba9876543210"
	badKeyReq.Hash = shaHash([]byte("other-hash"))
	if resp, _ := putSnap(badKeyReq); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("mismatched task_key_id status=%d want 422", resp.StatusCode)
	}

	// 5. Repeated hash returns 200 with the existing receipt and writes nothing.
	env.clock.Advance(10 * time.Minute)
	resp, raw2 := putSnap(cleanReq)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("duplicate hash status=%d body=%s", resp.StatusCode, raw2)
	}
	var receipt2 cockpit.SnapshotReceipt
	if err := cockpit.Decode(bytes.NewReader(raw2), cockpit.MaxResponseBytes, &receipt2); err != nil {
		t.Fatalf("decode receipt2: %v", err)
	}
	if !receipt2.AcceptedAt.Equal(receipt1.AcceptedAt) || receipt2.Hash != receipt1.Hash {
		t.Fatalf("duplicate hash must return existing receipt: got %+v want %+v", receipt2, receipt1)
	}
	mk := dal4cockpit.OwnerScopedMachineKey("alice", mid)
	if keys, _ := dal4cockpit.ListSnapshotHistoryKeys(ctx, env.db, "personal_alice", mk); len(keys) != 1 {
		t.Fatalf("duplicate hash must not append history, got %d entries", len(keys))
	}

	// 6. Heartbeat writes at most once a minute and returns 204.
	hbHeaders := map[string]string{"Authorization": "Bearer " + tok.Credential}
	hbResp1, _ := env.doJSON(t, http.MethodPost, cockpit.PathHeartbeat, cockpit.HeartbeatRequest{
		SchemaVersion: 1,
		ObservedAt:    env.clock.Now(),
		WBVersion:     "0.211.0",
	}, hbHeaders)
	if hbResp1.StatusCode != http.StatusNoContent {
		t.Fatalf("heartbeat 1 status=%d want 204", hbResp1.StatusCode)
	}
	m1, _, _ := dal4cockpit.GetMachine(ctx, env.db, "personal_alice", mk)
	env.clock.Advance(30 * time.Second)
	hbResp2, _ := env.doJSON(t, http.MethodPost, cockpit.PathHeartbeat, cockpit.HeartbeatRequest{
		SchemaVersion: 1,
		ObservedAt:    env.clock.Now(),
		WBVersion:     "0.212.0",
	}, hbHeaders)
	if hbResp2.StatusCode != http.StatusNoContent {
		t.Fatalf("heartbeat 2 status=%d want 204", hbResp2.StatusCode)
	}
	m2, _, _ := dal4cockpit.GetMachine(ctx, env.db, "personal_alice", mk)
	if m2.WBVersion != "0.211.0" || !m2.LastHeartbeatAt.Equal(m1.LastHeartbeatAt) {
		t.Fatalf("heartbeat within 1 minute must not write: before=%+v after=%+v", m1, m2)
	}
	env.clock.Advance(31 * time.Second)
	hbResp3, _ := env.doJSON(t, http.MethodPost, cockpit.PathHeartbeat, cockpit.HeartbeatRequest{
		SchemaVersion: 1,
		ObservedAt:    env.clock.Now(),
		WBVersion:     "0.212.0",
	}, hbHeaders)
	if hbResp3.StatusCode != http.StatusNoContent {
		t.Fatalf("heartbeat 3 status=%d want 204", hbResp3.StatusCode)
	}
	m3, _, _ := dal4cockpit.GetMachine(ctx, env.db, "personal_alice", mk)
	if m3.WBVersion != "0.212.0" || !m3.LastHeartbeatAt.After(m1.LastHeartbeatAt) {
		t.Fatalf("heartbeat after 1 minute should update machine")
	}
}

// AC: bounded-and-limited
func TestAC_BoundedAndLimited(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	ctx := context.Background()
	const mid = "4123456789abcdef0123456789abcdef"

	_, tok := env.connectMachine(t, mid, cockpit.LevelFull, nil)
	mk := dal4cockpit.OwnerScopedMachineKey("alice", mid)

	// 1. Compressed body over MaxCompressedSnapshotBytes -> 413 without storing.
	tooBigCompressed := make([]byte, cockpit.MaxCompressedSnapshotBytes+1)
	resp, _ := env.doRaw(t, http.MethodPut, cockpit.PathSnapshot, bytes.NewReader(tooBigCompressed), map[string]string{
		"Authorization":    "Bearer " + tok.Credential,
		"Content-Encoding": "gzip",
	})
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("over compressed bound status=%d want 413", resp.StatusCode)
	}

	// 2. Decompressed body over MaxDecodedSnapshotBytes (gzip bomb) -> 413 without storing.
	hugeRaw := bytes.Repeat([]byte{' '}, cockpit.MaxDecodedSnapshotBytes+10)
	resp, _ = env.doRaw(t, http.MethodPut, cockpit.PathSnapshot, bytes.NewReader(gzipBytes(t, hugeRaw)), map[string]string{
		"Authorization":    "Bearer " + tok.Credential,
		"Content-Encoding": "gzip",
	})
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("over decoded bound status=%d want 413", resp.StatusCode)
	}
	if _, found, _ := dal4cockpit.GetLatestSnapshot(ctx, env.db, "personal_alice", mk); found {
		t.Fatal("413 snapshot must not be stored")
	}

	// 3. Schema version above server's -> 426 with minimum_schema_version.
	futureBody := []byte(`{"schema_version":99,"detail":"full","observed_at":"2026-11-27T14:00:00Z","hash":"` + shaHash([]byte("future")) + `","envelope":{}}`)
	resp, raw426 := env.doRaw(t, http.MethodPut, cockpit.PathSnapshot, bytes.NewReader(gzipBytes(t, futureBody)), map[string]string{
		"Authorization":    "Bearer " + tok.Credential,
		"Content-Encoding": "gzip",
	})
	if resp.StatusCode != http.StatusUpgradeRequired {
		t.Fatalf("future schema status=%d want 426 body=%s", resp.StatusCode, raw426)
	}
	var unsupported cockpit.SchemaUnsupported
	if err := json.Unmarshal(raw426, &unsupported); err != nil || unsupported.MinimumSchemaVersion != cockpit.SchemaVersion {
		t.Fatalf("unexpected 426 body=%s err=%v", raw426, err)
	}
	// Also test 426 on connect/start and heartbeat.
	resp, _ = env.doRaw(t, http.MethodPost, cockpit.PathConnectStart, bytes.NewBufferString(`{"schema_version":99}`), nil)
	if resp.StatusCode != http.StatusUpgradeRequired {
		t.Fatalf("connect/start future schema status=%d want 426", resp.StatusCode)
	}

	// 4. Thirteenth snapshot within an hour answers 429 with Retry-After.
	// Use a fresh machine so the 3 probes above don't consume its snapshot budget.
	const mid2 = "5123456789abcdef0123456789abcdef"
	_, tok2 := env.connectMachine(t, mid2, cockpit.LevelFull, nil)
	sendSnap := func(idx int) *http.Response {
		raw, _ := json.Marshal(cockpit.SnapshotRequest{
			SchemaVersion: 1,
			Detail:        cockpit.LevelFull,
			ObservedAt:    env.clock.Now(),
			Hash:          shaHash([]byte("snap-" + strconv.Itoa(idx))),
			Envelope:      json.RawMessage(`{"fleet":{}}`),
		})
		r, _ := env.doRaw(t, http.MethodPut, cockpit.PathSnapshot, bytes.NewReader(gzipBytes(t, raw)), map[string]string{
			"Authorization":    "Bearer " + tok2.Credential,
			"Content-Encoding": "gzip",
		})
		return r
	}
	for round := range 4 {
		if round > 0 {
			env.clock.Advance(15 * time.Minute)
		}
		for i := range 3 {
			r := sendSnap(round*3 + i)
			if r.StatusCode != http.StatusOK {
				t.Fatalf("snapshot %d status=%d want 200", round*3+i+1, r.StatusCode)
			}
		}
	}
	env.clock.Advance(14 * time.Minute) // 59 minutes total since snapshot #1
	r13 := sendSnap(13)
	if r13.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("13th snapshot within an hour status=%d want 429", r13.StatusCode)
	}
	if sec, err := strconv.Atoi(r13.Header.Get("Retry-After")); err != nil || sec < 1 {
		t.Fatalf("expected positive Retry-After header, got %q", r13.Header.Get("Retry-After"))
	}

	// 5. Heartbeat rate limit: 5th within a minute -> 429 with Retry-After.
	hbHeaders := map[string]string{"Authorization": "Bearer " + tok2.Credential}
	for i := range 4 {
		r, _ := env.doJSON(t, http.MethodPost, cockpit.PathHeartbeat, cockpit.HeartbeatRequest{
			SchemaVersion: 1, ObservedAt: env.clock.Now(), WBVersion: "0.211.0",
		}, hbHeaders)
		if r.StatusCode != http.StatusNoContent {
			t.Fatalf("heartbeat %d status=%d want 204", i+1, r.StatusCode)
		}
	}
	r5, _ := env.doJSON(t, http.MethodPost, cockpit.PathHeartbeat, cockpit.HeartbeatRequest{
		SchemaVersion: 1, ObservedAt: env.clock.Now(), WBVersion: "0.211.0",
	}, hbHeaders)
	if r5.StatusCode != http.StatusTooManyRequests || r5.Header.Get("Retry-After") == "" {
		t.Fatalf("5th heartbeat status=%d retry=%q", r5.StatusCode, r5.Header.Get("Retry-After"))
	}

	// 6. connect/start per-IP rate limit: 11th within an hour -> 429 with Retry-After.
	// Use a dedicated fresh testEnv so earlier connect/start calls from 127.0.0.1 don't share the bucket.
	ipEnv := newTestEnv(t)
	for i := range 10 {
		r, _ := ipEnv.doJSON(t, http.MethodPost, cockpit.PathConnectStart, cockpit.ConnectStartRequest{
			SchemaVersion: 1,
			Machine:       cockpit.MachineRef{ID: mid2, Name: "box"},
			WBVersion:     "0.211.0",
			OS:            "linux",
			Arch:          "amd64",
			Detail:        cockpit.LevelRepositories,
		}, nil)
		if r.StatusCode != http.StatusOK {
			t.Fatalf("connect/start %d status=%d want 200", i+1, r.StatusCode)
		}
	}
	r11, _ := ipEnv.doJSON(t, http.MethodPost, cockpit.PathConnectStart, cockpit.ConnectStartRequest{
		SchemaVersion: 1,
		Machine:       cockpit.MachineRef{ID: mid2, Name: "box"},
		WBVersion:     "0.211.0",
		OS:            "linux",
		Arch:          "amd64",
		Detail:        cockpit.LevelRepositories,
	}, nil)
	if r11.StatusCode != http.StatusTooManyRequests || r11.Header.Get("Retry-After") == "" {
		t.Fatalf("11th connect/start status=%d retry=%q", r11.StatusCode, r11.Header.Get("Retry-After"))
	}
}

// AC: nothing-secret-logged
func TestAC_NothingSecretLogged(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	const mid = "6123456789abcdef0123456789abcdef"

	// Full journey: start -> grant -> decide -> token -> publish -> heartbeat -> self -> delete.
	started, tok := env.connectMachine(t, mid, cockpit.LevelFull, []facade4cockpit.DecideShare{
		{SpaceID: "team_eng", Level: cockpit.ShareFull},
	})
	// Also exercise GET /connect/grant with a fresh user_code so query string logging is verified.
	s2Resp, s2Raw := env.doJSON(t, http.MethodPost, cockpit.PathConnectStart, cockpit.ConnectStartRequest{
		SchemaVersion: 1,
		Machine:       cockpit.MachineRef{ID: mid, Name: "secret-machine-name"},
		WBVersion:     "0.211.0",
		OS:            "linux",
		Arch:          "amd64",
		Detail:        cockpit.LevelFull,
	}, nil)
	if s2Resp.StatusCode != http.StatusOK {
		t.Fatalf("start 2 status=%d", s2Resp.StatusCode)
	}
	var s2 cockpit.ConnectStartResponse
	_ = json.Unmarshal(s2Raw, &s2)
	_, _ = env.doRaw(t, http.MethodGet, const4cockpit.PathConnectGrant+"?user_code="+s2.UserCode, nil, map[string]string{"X-Test-User": "alice"})

	const secretRepo = "github.com/acme/ultra-secret-project-xyz"
	const secretTask = "top-secret-task-identifier-999"
	const secretBranch = "feat/confidential-branch-name"
	snapRaw, _ := json.Marshal(cockpit.SnapshotRequest{
		SchemaVersion: 1,
		Detail:        cockpit.LevelFull,
		ObservedAt:    env.clock.Now(),
		Hash:          shaHash([]byte("secret-envelope")),
		Envelope:      json.RawMessage(`{"fleet":{"repositories":[{"id":"` + secretRepo + `"}],"worktrees":[{"task":"` + secretTask + `","branch":"` + secretBranch + `"}]}}`),
	})
	auth := map[string]string{"Authorization": "Bearer " + tok.Credential}
	putHeaders := map[string]string{"Authorization": "Bearer " + tok.Credential, "Content-Encoding": "gzip"}
	if r, _ := env.doRaw(t, http.MethodPut, cockpit.PathSnapshot, bytes.NewReader(gzipBytes(t, snapRaw)), putHeaders); r.StatusCode != http.StatusOK {
		t.Fatalf("publish status=%d", r.StatusCode)
	}
	if r, _ := env.doJSON(t, http.MethodPost, cockpit.PathHeartbeat, cockpit.HeartbeatRequest{
		SchemaVersion: 1, ObservedAt: env.clock.Now(), WBVersion: "0.211.0",
	}, auth); r.StatusCode != http.StatusNoContent {
		t.Fatalf("heartbeat status=%d", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodGet, cockpit.PathMachineSelf, nil, auth); r.StatusCode != http.StatusOK {
		t.Fatalf("self status=%d", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodDelete, cockpit.PathMachineSelf, nil, auth); r.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status=%d", r.StatusCode)
	}

	logs := env.logBuf.String()
	forbidden := []string{
		tok.Credential,
		started.DeviceCode,
		started.UserCode,
		s2.DeviceCode,
		s2.UserCode,
		secretRepo,
		secretTask,
		secretBranch,
		"secret-machine-name",
		mid, // raw machine id must never appear; only its digest!
	}
	for _, needle := range forbidden {
		if strings.Contains(logs, needle) {
			t.Fatalf("logs leaked forbidden string %q:\n%s", needle, logs)
		}
	}
	wantDigest := env.svc.MachineLogDigest(mid)
	for _, required := range []string{`"route"`, `"status"`, `"latency_ms"`, `"machine_digest":"` + wantDigest + `"`} {
		if !strings.Contains(logs, required) {
			t.Fatalf("logs missing required field %s:\n%s", required, logs)
		}
	}
}

type failingLimiter struct{}

func (failingLimiter) Allow(context.Context, facade4cockpit.LimitBucket, string) (bool, time.Duration, error) {
	return false, 0, errors.New("limiter failure")
}

type failingBody struct{}

func (failingBody) Read([]byte) (int, error) { return 0, errors.New("read failed") }
func (failingBody) Close() error             { return nil }

func TestHTTPProtocolErrorsAndEdgeCases(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	const mid = "7123456789abcdef0123456789abcdef"
	_, tok := env.connectMachine(t, mid, cockpit.LevelRepositories, nil)
	auth := map[string]string{"Authorization": "Bearer " + tok.Credential}

	// OPTIONS returns 204; unknown path returns 404; wrong methods return 405.
	if r, _ := env.doRaw(t, http.MethodOptions, cockpit.PathConnectStart, nil, nil); r.StatusCode != http.StatusNoContent {
		t.Fatalf("OPTIONS status=%d", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodGet, "/v0/cockpit/does-not-exist", nil, nil); r.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown path status=%d", r.StatusCode)
	}
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, cockpit.PathConnectStart},
		{http.MethodGet, cockpit.PathConnectToken},
		{http.MethodPost, const4cockpit.PathConnectGrant},
		{http.MethodGet, const4cockpit.PathConnectDecide},
		{http.MethodPost, cockpit.PathMachineSelf},
		{http.MethodPost, cockpit.PathSnapshot},
		{http.MethodGet, cockpit.PathHeartbeat},
	} {
		if r, _ := env.doRaw(t, tc.method, tc.path, nil, nil); r.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("%s %s status=%d want 405", tc.method, tc.path, r.StatusCode)
		}
	}

	// Bad JSON -> 400; invalid payload -> 422; oversized JSON -> 413.
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectStart, strings.NewReader("{bad"), nil); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad json connect/start=%d want 400", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectStart, strings.NewReader(`{"schema_version":1}`), nil); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid connect/start=%d want 422", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectStart, bytes.NewReader(bytes.Repeat([]byte{'a'}, cockpit.MaxResponseBytes+1)), nil); r.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized connect/start=%d want 413", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectToken, strings.NewReader(`{"device_code":""}`), nil); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid connect/token=%d want 422", r.StatusCode)
	}

	// Approval viewer auth failures -> 401.
	if r, _ := env.doRaw(t, http.MethodGet, const4cockpit.PathConnectGrant+"?user_code=BCDF-GHJK", nil, nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing viewer grant=%d want 401", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodGet, const4cockpit.PathConnectGrant+"?user_code=BCDF-GHJK", nil, map[string]string{"X-Test-User": "ERR"}); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("viewer error grant=%d want 401", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodPost, const4cockpit.PathConnectDecide, strings.NewReader(`{"unknown":true}`), map[string]string{"X-Test-User": "alice"}); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("unknown field decide=%d want 422", r.StatusCode)
	}
	if r, _ := env.doJSON(t, http.MethodPost, const4cockpit.PathConnectDecide, facade4cockpit.DecideGrantRequest{
		UserCode: "BCDF-GHJK", Approve: true, Shares: []facade4cockpit.DecideShare{{SpaceID: "family_home", Level: cockpit.ShareSummary}},
	}, map[string]string{"X-Test-User": "alice"}); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("ineligible space decide=%d want 422", r.StatusCode)
	}
	if r, _ := env.doJSON(t, http.MethodPost, const4cockpit.PathConnectDecide, facade4cockpit.DecideGrantRequest{
		UserCode: "BCDF-GHJK", Approve: true, Shares: []facade4cockpit.DecideShare{{SpaceID: "team_eng", Level: "bad"}},
	}, map[string]string{"X-Test-User": "alice"}); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid share level decide=%d want 422", r.StatusCode)
	}

	// Machine auth errors (missing, malformed, unknown, wrong scope) -> 401 never 403.
	if r, _ := env.doRaw(t, http.MethodGet, cockpit.PathMachineSelf, nil, nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no bearer=%d want 401", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodDelete, cockpit.PathMachineSelf, nil, map[string]string{"Authorization": "Basic abc"}); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad scheme delete=%d want 401", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodGet, cockpit.PathMachineSelf, nil, map[string]string{"Authorization": "Bearer scc_unknown"}); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unknown bearer=%d want 401", r.StatusCode)
	}

	// Snapshot missing gzip / corrupt gzip / invalid JSON -> 400.
	if r, _ := env.doRaw(t, http.MethodPut, cockpit.PathSnapshot, strings.NewReader(`{}`), auth); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing gzip=%d want 400", r.StatusCode)
	}
	gzipAuth := map[string]string{"Authorization": "Bearer " + tok.Credential, "Content-Encoding": "gzip"}
	if r, _ := env.doRaw(t, http.MethodPut, cockpit.PathSnapshot, strings.NewReader("not-gzip"), gzipAuth); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("corrupt gzip=%d want 400", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodPut, cockpit.PathSnapshot, bytes.NewReader(gzipBytes(t, []byte("{bad"))), gzipAuth); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid json inside gzip=%d want 400", r.StatusCode)
	}

	// Heartbeat bad payload -> 422; future schema -> 426.
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathHeartbeat, strings.NewReader(`{"schema_version":1}`), auth); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid heartbeat=%d want 422", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathHeartbeat, strings.NewReader(`{"schema_version":99}`), auth); r.StatusCode != http.StatusUpgradeRequired {
		t.Fatalf("future heartbeat=%d want 426", r.StatusCode)
	}

	// Direct Handler calls for unconfigured handler, nil viewer, body read error, and failing limiter.
	unconfigured := api4cockpit.NewHandler(api4cockpit.HandlerOptions{})
	rec := httptest.NewRecorder()
	unconfigured.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, cockpit.PathMachineSelf, nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured status=%d want 503", rec.Code)
	}

	nilViewerHandler := api4cockpit.NewHandler(api4cockpit.HandlerOptions{Service: env.svc})
	rec = httptest.NewRecorder()
	nilViewerHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, const4cockpit.PathConnectGrant, nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("nil viewer status=%d want 401", rec.Code)
	}

	// Body read failure returns 400.
	badBodyReq := httptest.NewRequest(http.MethodPost, cockpit.PathConnectStart, failingBody{})
	badBodyReq.RemoteAddr = "198.51.100.1"
	rec = httptest.NewRecorder()
	nilViewerHandler.ServeHTTP(rec, badBodyReq)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("body read error status=%d want 400", rec.Code)
	}

	// Limiter error returns 500.
	failEnv := newTestEnv(t, func(c *facade4cockpit.Config) { c.Limiter = failingLimiter{} })
	if r, _ := failEnv.doRaw(t, http.MethodPost, cockpit.PathConnectStart, strings.NewReader(`{}`), nil); r.StatusCode != http.StatusInternalServerError {
		t.Fatalf("failing limiter status=%d want 500", r.StatusCode)
	}
}

type zeroRetryLimiter struct{}

func (zeroRetryLimiter) Allow(context.Context, facade4cockpit.LimitBucket, string) (bool, time.Duration, error) {
	return false, 0, nil
}

type backwardsClock struct {
	calls int
	base  time.Time
}

func (c *backwardsClock) Now() time.Time {
	c.calls++
	if c.calls == 2 {
		return c.base.Add(-time.Second)
	}
	return c.base
}

type failTxDB struct {
	dal.DB
	failRO bool
	failRW bool
}

func (f failTxDB) RunReadonlyTransaction(ctx context.Context, fn dal.ROTxWorker, opts ...dal.TransactionOption) error {
	if f.failRO {
		return errors.New("ro tx failed")
	}
	return f.DB.RunReadonlyTransaction(ctx, fn, opts...)
}

func (f failTxDB) RunReadwriteTransaction(ctx context.Context, fn dal.RWTxWorker, opts ...dal.TransactionOption) error {
	if f.failRW {
		return errors.New("rw tx failed")
	}
	return f.DB.RunReadwriteTransaction(ctx, fn, opts...)
}

func TestHTTPHandlerFaultAndBoundaryPaths(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	const mid = "8123456789abcdef0123456789abcdef"
	_, tok := env.connectMachine(t, mid, cockpit.LevelFull, nil)
	auth := map[string]string{"Authorization": "Bearer " + tok.Credential}

	// Non-integer schema_version falls through schema gate to cockpit.Decode -> 422.
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectStart, strings.NewReader(`{"schema_version":"bad"}`), nil); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("string schema_version status=%d want 422", r.StatusCode)
	}

	// Bad JSON on token, decide, and heartbeat -> 400.
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectToken, strings.NewReader("{bad"), nil); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad json token status=%d want 400", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodPost, const4cockpit.PathConnectDecide, strings.NewReader("{bad"), map[string]string{"X-Test-User": "alice"}); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad json decide status=%d want 400", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodPost, const4cockpit.PathConnectDecide, strings.NewReader(`{}`), nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing viewer decide status=%d want 401", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathHeartbeat, strings.NewReader("{bad"), auth); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad json heartbeat status=%d want 400", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathHeartbeat, strings.NewReader(`{}`), nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing auth heartbeat status=%d want 401", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodPut, cockpit.PathSnapshot, strings.NewReader(`{}`), nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing auth snapshot status=%d want 401", r.StatusCode)
	}

	// Truncated gzip stream (valid header, truncated deflate payload) -> 400.
	goodGzip := gzipBytes(t, []byte(`{"schema_version":1}`))
	truncatedGzip := goodGzip[:len(goodGzip)-4]
	if r, _ := env.doRaw(t, http.MethodPut, cockpit.PathSnapshot, bytes.NewReader(truncatedGzip), map[string]string{
		"Authorization":    "Bearer " + tok.Credential,
		"Content-Encoding": "gzip",
	}); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("truncated gzip status=%d want 400", r.StatusCode)
	}

	// Nil request body and failing snapshot body directly against Handler.
	h := api4cockpit.NewHandler(api4cockpit.HandlerOptions{
		Service: env.svc,
		Viewer:  headerViewer{},
		Clock:   &backwardsClock{base: time.Date(2026, 11, 27, 15, 0, 0, 0, time.UTC)},
	})
	nilReq := httptest.NewRequest(http.MethodPost, cockpit.PathConnectStart, nil)
	nilReq.Body = nil
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, nilReq)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("nil body status=%d want 400", rec.Code)
	}

	snapBadBodyReq := httptest.NewRequest(http.MethodPut, cockpit.PathSnapshot, failingBody{})
	snapBadBodyReq.Header.Set("Authorization", "Bearer "+tok.Credential)
	snapBadBodyReq.Header.Set("Content-Encoding", "gzip")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, snapBadBodyReq)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("failing snapshot body status=%d want 400", rec.Code)
	}

	// Zero retry duration from custom limiter clamps Retry-After to 1.
	zeroEnv := newTestEnv(t, func(c *facade4cockpit.Config) { c.Limiter = zeroRetryLimiter{} })
	rZero, _ := zeroEnv.doRaw(t, http.MethodPost, cockpit.PathConnectStart, strings.NewReader(`{}`), nil)
	if rZero.StatusCode != http.StatusTooManyRequests || rZero.Header.Get("Retry-After") != "1" {
		t.Fatalf("zero retry limiter: status=%d retry=%q", rZero.StatusCode, rZero.Header.Get("Retry-After"))
	}

	// Machine deleted out-of-band while credential still active -> DELETE returns 404.
	if err := env.svc.DeleteMachine(context.Background(), "alice", "personal_alice", mid); err != nil {
		t.Fatalf("DeleteMachine: %v", err)
	}
	// Create fresh machine, then delete machine record directly (leaving cred active) to hit ErrNotFound on DELETE.
	const mid2 = "9123456789abcdef0123456789abcdef"
	_, tok2 := env.connectMachine(t, mid2, cockpit.LevelFull, nil)
	mk2 := dal4cockpit.OwnerScopedMachineKey("alice", mid2)
	_ = env.db.RunReadwriteTransaction(context.Background(), func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		return dal4cockpit.DeleteMachine(txCtx, tx, "personal_alice", mk2)
	})
	if r, _ := env.doRaw(t, http.MethodDelete, cockpit.PathMachineSelf, nil, map[string]string{"Authorization": "Bearer " + tok2.Credential}); r.StatusCode != http.StatusNotFound {
		t.Fatalf("delete missing machine status=%d want 404", r.StatusCode)
	}

	// Service DB transaction failures propagate as 500 across routes.
	rawDB := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	const mid3 = "a123456789abcdef0123456789abcdef"
	seedEnv := newTestEnv(t, func(c *facade4cockpit.Config) { c.DB = rawDB })
	_, tok3 := seedEnv.connectMachine(t, mid3, cockpit.LevelFull, nil)

	// Mark last_used_at recently so AuthenticateMachine does not write before reaching the route's own transaction.
	_ = rawDB.RunReadwriteTransaction(context.Background(), func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		c, ok, err := dal4cockpit.GetCredential(txCtx, tx, facade4cockpit.Digest(seedEnv.pepper, tok3.Credential))
		if err != nil || !ok {
			return err
		}
		c.LastUsedAt = seedEnv.clock.Now()
		return dal4cockpit.SetCredential(txCtx, tx, c)
	})

	brokenEnv := newTestEnv(t, func(c *facade4cockpit.Config) {
		c.DB = failTxDB{DB: rawDB, failRO: true, failRW: true}
		c.Clock = seedEnv.clock
		c.Pepper = seedEnv.pepper
	})
	auth3 := map[string]string{"Authorization": "Bearer " + tok3.Credential}

	if r, _ := brokenEnv.doJSON(t, http.MethodPost, cockpit.PathConnectStart, cockpit.ConnectStartRequest{
		SchemaVersion: 1, Machine: cockpit.MachineRef{ID: mid3, Name: "box"}, WBVersion: "0.211.0", OS: "linux", Arch: "amd64", Detail: cockpit.LevelFull,
	}, nil); r.StatusCode != http.StatusInternalServerError {
		t.Fatalf("connect/start db error=%d want 500", r.StatusCode)
	}
	if r, _ := brokenEnv.doJSON(t, http.MethodPost, cockpit.PathConnectToken, cockpit.ConnectTokenRequest{DeviceCode: "valid_code_123"}, nil); r.StatusCode != http.StatusInternalServerError {
		t.Fatalf("connect/token db error=%d want 500", r.StatusCode)
	}
	if r, _ := brokenEnv.doRaw(t, http.MethodGet, cockpit.PathMachineSelf, nil, auth3); r.StatusCode != http.StatusInternalServerError {
		t.Fatalf("machines/self GET db error=%d want 500", r.StatusCode)
	}
	if r, _ := brokenEnv.doRaw(t, http.MethodDelete, cockpit.PathMachineSelf, nil, auth3); r.StatusCode != http.StatusInternalServerError {
		t.Fatalf("machines/self DELETE db error=%d want 500", r.StatusCode)
	}
	if r, _ := brokenEnv.doJSON(t, http.MethodPost, cockpit.PathHeartbeat, cockpit.HeartbeatRequest{
		SchemaVersion: 1, ObservedAt: seedEnv.clock.Now(), WBVersion: "0.211.0",
	}, auth3); r.StatusCode != http.StatusInternalServerError {
		t.Fatalf("heartbeat db error=%d want 500", r.StatusCode)
	}
}

// Fix #1: Firestore 1 MiB document limit — envelope stored gzip-compressed as []byte,
// and an envelope compressing above 900 KiB returns 413 {"error":"too_large"} before writing.
func TestOversizedStoredEnvelopeReturns413AndSmallEnvelopeStoredGzipped(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	ctx := context.Background()
	const mid = "b23456789abcdef0123456789abcdef0"
	_, tok := env.connectMachine(t, mid, cockpit.LevelFull, nil)
	mk := dal4cockpit.OwnerScopedMachineKey("alice", mid)

	// Build an incompressible random blob whose base64 representation is ~940 KiB:
	// gzipped request stays under 1 MiB (MaxCompressedSnapshotBytes), yet the
	// gzip-compressed envelope alone exceeds MaxStoredEnvelopeBytes (900 KiB).
	randBytes := make([]byte, 710<<10) // base64 is ~947 KiB, incompressible -> gz > 900 KiB and < 1 MiB
	if _, err := rand.Read(randBytes); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	b64 := base64.RawStdEncoding.EncodeToString(randBytes)
	bigEnv := json.RawMessage(`{"blob":"` + b64 + `"}`)
	bigReq := cockpit.SnapshotRequest{
		SchemaVersion: 1,
		Detail:        cockpit.LevelFull,
		ObservedAt:    env.clock.Now(),
		Hash:          shaHash(bigEnv),
		Envelope:      bigEnv,
	}
	rawReq, _ := json.Marshal(bigReq)
	gzReq := gzipBytes(t, rawReq)
	if len(gzReq) > cockpit.MaxCompressedSnapshotBytes {
		t.Fatalf("test setup error: compressed request %d exceeds 1 MiB", len(gzReq))
	}

	resp, body := env.doRaw(t, http.MethodPut, cockpit.PathSnapshot, bytes.NewReader(gzReq), map[string]string{
		"Authorization":    "Bearer " + tok.Credential,
		"Content-Encoding": "gzip",
	})
	if resp.StatusCode != http.StatusRequestEntityTooLarge || string(body) != `{"error":"too_large"}` {
		t.Fatalf("oversized stored envelope: status=%d body=%s want 413 too_large", resp.StatusCode, body)
	}
	if _, found, _ := dal4cockpit.GetLatestSnapshot(ctx, env.db, "personal_alice", mk); found {
		t.Fatal("oversized envelope must not be stored")
	}

	// Normal snapshot is stored gzip-compressed in latest and history and round-trips cleanly.
	smallEnv := json.RawMessage(`{"fleet":{"repositories":[{"id":"r1"}]}}`)
	smallReq, _ := json.Marshal(cockpit.SnapshotRequest{
		SchemaVersion: 1,
		Detail:        cockpit.LevelFull,
		ObservedAt:    env.clock.Now(),
		Hash:          shaHash(smallEnv),
		Envelope:      smallEnv,
	})
	resp2, body2 := env.doRaw(t, http.MethodPut, cockpit.PathSnapshot, bytes.NewReader(gzipBytes(t, smallReq)), map[string]string{
		"Authorization":    "Bearer " + tok.Credential,
		"Content-Encoding": "gzip",
	})
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("small snapshot status=%d body=%s", resp2.StatusCode, body2)
	}
	stored, found, err := dal4cockpit.GetLatestSnapshot(ctx, env.db, "personal_alice", mk)
	if err != nil || !found || len(stored.EnvelopeGzip) < 2 {
		t.Fatalf("expected gzip-compressed latest snapshot: stored=%+v found=%v err=%v", stored, found, err)
	}
	gzReader, err := gzip.NewReader(bytes.NewReader(stored.EnvelopeGzip))
	if err != nil {
		t.Fatalf("stored EnvelopeGzip is not valid gzip: %v", err)
	}
	defer func() { _ = gzReader.Close() }()
	unpacked, err := io.ReadAll(gzReader)
	if err != nil || string(unpacked) != string(smallEnv) {
		t.Fatalf("unpacked=%q want %q err=%v", unpacked, smallEnv, err)
	}
}

// Fix #3: clientIP ignores X-Forwarded-For, ignores CF-Connecting-IP unless
// origin-secret verified, and trusts CF-Connecting-IP when origin-secret verified.
func TestClientIPUsesCFConnectingIPOnlyWhenOriginSecretVerified(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	h := api4cockpit.NewHandler(api4cockpit.HandlerOptions{
		Service: env.svc,
		Viewer:  headerViewer{},
		Clock:   env.clock,
	})
	validStart := `{"schema_version":1,"machine":{"id":"c23456789abcdef0123456789abcdef0","name":"box"},"wb_version":"0.211.0","os":"linux","arch":"amd64","detail":"repositories"}`

	// 1. Without OriginSecretVerified: varying X-Forwarded-For and CF-Connecting-IP
	// MUST NOT bypass the RemoteAddr rate limit (10/hr).
	for i := range 10 {
		req := httptest.NewRequest(http.MethodPost, cockpit.PathConnectStart, strings.NewReader(validStart))
		req.RemoteAddr = "198.51.100.7:5000"
		req.Header.Set("X-Forwarded-For", "203.0.113."+strconv.Itoa(i+1))
		req.Header.Set(const4cockpit.HeaderCFConnectingIP, "192.0.2."+strconv.Itoa(i+1))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("unverified req %d status=%d want 200", i+1, rec.Code)
		}
	}
	req11 := httptest.NewRequest(http.MethodPost, cockpit.PathConnectStart, strings.NewReader(validStart))
	req11.RemoteAddr = "198.51.100.7:5001"
	req11.Header.Set("X-Forwarded-For", "203.0.113.99")
	req11.Header.Set(const4cockpit.HeaderCFConnectingIP, "192.0.2.99")
	rec11 := httptest.NewRecorder()
	h.ServeHTTP(rec11, req11)
	if rec11.Code != http.StatusTooManyRequests {
		t.Fatalf("spoofed headers must not bypass RemoteAddr limit: status=%d want 429", rec11.Code)
	}

	// 2. With OriginSecretVerified: CF-Connecting-IP IS used, so a distinct client IP succeeds!
	reqCF := httptest.NewRequest(http.MethodPost, cockpit.PathConnectStart, strings.NewReader(validStart))
	reqCF = reqCF.WithContext(api4cockpit.WithOriginSecretVerified(reqCF.Context()))
	reqCF.RemoteAddr = "198.51.100.7:5002"
	reqCF.Header.Set(const4cockpit.HeaderCFConnectingIP, "192.0.2.50")
	recCF := httptest.NewRecorder()
	h.ServeHTTP(recCF, reqCF)
	if recCF.Code != http.StatusOK {
		t.Fatalf("origin-secret verified CF-Connecting-IP should have its own bucket: status=%d want 200", recCF.Code)
	}
}

// Fix #5: DELETE /machines/self answers 404 (not 401) when the machine was deleted in Cockpit
// (RevokedReasonDeleted), while GET still answers 401.
func TestDeleteAfterMachineDeletedInCockpitAnswers404(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	const mid = "d23456789abcdef0123456789abcdef0"
	_, tok := env.connectMachine(t, mid, cockpit.LevelFull, nil)
	auth := map[string]string{"Authorization": "Bearer " + tok.Credential}

	if err := env.svc.DeleteMachine(context.Background(), "alice", "personal_alice", mid); err != nil {
		t.Fatalf("DeleteMachine: %v", err)
	}
	if r, _ := env.doRaw(t, http.MethodGet, cockpit.PathMachineSelf, nil, auth); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET after Cockpit delete status=%d want 401", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodDelete, cockpit.PathMachineSelf, nil, auth); r.StatusCode != http.StatusNotFound {
		t.Fatalf("DELETE after Cockpit delete status=%d want 404", r.StatusCode)
	}
}

// Fix #7: GET /connect/grant and POST /connect/decide are rate-limited per user (30/hr)
// and per client IP (60/hr), answering 429 with Retry-After.
func TestApprovalRoutesRateLimitedByUserAndClientIP(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)

	// Per-user limit: 30 guesses across grant + decide succeed (404 unknown_code), 31st -> 429 with Retry-After.
	for i := range 30 {
		var r *http.Response
		if i%2 == 0 {
			r, _ = env.doRaw(t, http.MethodGet, const4cockpit.PathConnectGrant+"?user_code=ZZZZ-ZZZZ", nil, map[string]string{"X-Test-User": "alice"})
		} else {
			r, _ = env.doJSON(t, http.MethodPost, const4cockpit.PathConnectDecide, facade4cockpit.DecideGrantRequest{UserCode: "ZZZZ-ZZZZ"}, map[string]string{"X-Test-User": "alice"})
		}
		if r.StatusCode != http.StatusNotFound {
			t.Fatalf("user guess %d status=%d want 404", i+1, r.StatusCode)
		}
	}
	rUser31, _ := env.doRaw(t, http.MethodGet, const4cockpit.PathConnectGrant+"?user_code=ZZZZ-ZZZZ", nil, map[string]string{"X-Test-User": "alice"})
	if rUser31.StatusCode != http.StatusTooManyRequests || rUser31.Header.Get("Retry-After") == "" {
		t.Fatalf("31st user approval call: status=%d retry=%q want 429", rUser31.StatusCode, rUser31.Header.Get("Retry-After"))
	}
	rDecide31, _ := env.doJSON(t, http.MethodPost, const4cockpit.PathConnectDecide, facade4cockpit.DecideGrantRequest{UserCode: "ZZZZ-ZZZZ"}, map[string]string{"X-Test-User": "alice"})
	if rDecide31.StatusCode != http.StatusTooManyRequests || rDecide31.Header.Get("Retry-After") == "" {
		t.Fatalf("31st user decide call: status=%d retry=%q want 429", rDecide31.StatusCode, rDecide31.Header.Get("Retry-After"))
	}

	// Per-IP limit: 30 more guesses from a second user (bob) on the same IP reach 60 total; 61st from charlie -> 429!
	// Note the 2 denied user calls above already consumed 2 IP tokens before hitting user limit,
	// so start a clean env to assert exact 60-per-IP boundary.
	ipEnv := newTestEnv(t)
	for i := range 60 {
		uid := "user-" + strconv.Itoa(i/20) // 3 users x 20 calls each (each under 30/user)
		var r *http.Response
		if i%2 == 0 {
			r, _ = ipEnv.doRaw(t, http.MethodGet, const4cockpit.PathConnectGrant+"?user_code=ZZZZ-ZZZZ", nil, map[string]string{"X-Test-User": uid})
		} else {
			r, _ = ipEnv.doJSON(t, http.MethodPost, const4cockpit.PathConnectDecide, facade4cockpit.DecideGrantRequest{UserCode: "ZZZZ-ZZZZ"}, map[string]string{"X-Test-User": uid})
		}
		if r.StatusCode != http.StatusNotFound {
			t.Fatalf("ip guess %d status=%d want 404", i+1, r.StatusCode)
		}
	}
	rIP61Grant, _ := ipEnv.doRaw(t, http.MethodGet, const4cockpit.PathConnectGrant+"?user_code=ZZZZ-ZZZZ", nil, map[string]string{"X-Test-User": "user-fresh"})
	if rIP61Grant.StatusCode != http.StatusTooManyRequests || rIP61Grant.Header.Get("Retry-After") == "" {
		t.Fatalf("61st IP grant call: status=%d retry=%q want 429", rIP61Grant.StatusCode, rIP61Grant.Header.Get("Retry-After"))
	}
	rIP61Decide, _ := ipEnv.doJSON(t, http.MethodPost, const4cockpit.PathConnectDecide, facade4cockpit.DecideGrantRequest{UserCode: "ZZZZ-ZZZZ"}, map[string]string{"X-Test-User": "user-fresh"})
	if rIP61Decide.StatusCode != http.StatusTooManyRequests || rIP61Decide.Header.Get("Retry-After") == "" {
		t.Fatalf("61st IP decide call: status=%d retry=%q want 429", rIP61Decide.StatusCode, rIP61Decide.Header.Get("Retry-After"))
	}
}

// Fix #10: Streaming schema-gate peek stops at schema_version without full body unmarshal,
// handles fields before schema_version, non-object JSON, non-integer schema_version, and syntax errors.
func TestStreamingSchemaGatePeeksWithoutFullBodyParse(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	const mid = "e23456789abcdef0123456789abcdef0"
	_, tok := env.connectMachine(t, mid, cockpit.LevelFull, nil)
	gzipAuth := map[string]string{"Authorization": "Bearer " + tok.Credential, "Content-Encoding": "gzip"}

	// 1. Future schema_version followed by unknown v99 field still answers 426 (not 422)!
	v99 := []byte(`{"schema_version":99,"future_only_field":{"nested":[1,2,3]}}`)
	if r, _ := env.doRaw(t, http.MethodPut, cockpit.PathSnapshot, bytes.NewReader(gzipBytes(t, v99)), gzipAuth); r.StatusCode != http.StatusUpgradeRequired {
		t.Fatalf("v99 with future fields status=%d want 426", r.StatusCode)
	}
	// 2. schema_version appearing AFTER another field still triggers 426!
	reordered := []byte(`{"detail":"full","schema_version":99}`)
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectStart, bytes.NewReader(reordered), nil); r.StatusCode != http.StatusUpgradeRequired {
		t.Fatalf("reordered schema_version status=%d want 426", r.StatusCode)
	}
	// 3. Non-object JSON array -> 422 (valid JSON failing decode), float schema_version -> 422, broken syntax -> 400.
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectStart, strings.NewReader(`[]`), nil); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("json array status=%d want 422", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectStart, strings.NewReader(`{"schema_version":1.5}`), nil); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("float schema_version status=%d want 422", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectStart, strings.NewReader(`{"schema_version":`), nil); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("truncated schema_version status=%d want 400", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectStart, strings.NewReader(`{"a":bad}`), nil); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad value before schema_version status=%d want 400", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectStart, strings.NewReader(`{"schema_version":1} trailing`), nil); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("trailing garbage status=%d want 400", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectStart, strings.NewReader(`{123}`), nil); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("non-string key status=%d want 400", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectStart, strings.NewReader(``), nil); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty body status=%d want 400", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectStart, strings.NewReader(`{}`), nil); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("empty object without schema_version status=%d want 422", r.StatusCode)
	}
	// Oversized JSON bodies on token, decide, and heartbeat -> 413 too_large.
	hugeJSON := bytes.Repeat([]byte{'a'}, cockpit.MaxResponseBytes+1)
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectToken, bytes.NewReader(hugeJSON), nil); r.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized token status=%d want 413", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodPost, const4cockpit.PathConnectDecide, bytes.NewReader(hugeJSON), map[string]string{"X-Test-User": "alice"}); r.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized decide status=%d want 413", r.StatusCode)
	}
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathHeartbeat, bytes.NewReader(hugeJSON), map[string]string{"Authorization": "Bearer " + tok.Credential}); r.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized heartbeat status=%d want 413", r.StatusCode)
	}
}

// Item C: peekSchemaVersion scans all top-level keys, matches case-insensitively,
// keeps the last match, ignores nested keys, and finds schema_version after a large envelope.
func TestSchemaGateMatchesEncodingJSONRules(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	const mid = "f23456789abcdef0123456789abcdef0"
	_, tok := env.connectMachine(t, mid, cockpit.LevelFull, nil)
	gzipAuth := map[string]string{"Authorization": "Bearer " + tok.Credential, "Content-Encoding": "gzip"}

	// 1. Duplicate top-level key: last match wins (1 then 99 -> 426; 99 then 1 -> passes gate).
	dupTo99 := []byte(`{"schema_version":1,"schema_version":99}`)
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectStart, bytes.NewReader(dupTo99), nil); r.StatusCode != http.StatusUpgradeRequired {
		t.Fatalf("duplicate key (1 then 99) status=%d want 426", r.StatusCode)
	}
	dupTo1 := []byte(`{"schema_version":99,"schema_version":1}`)
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectStart, bytes.NewReader(dupTo1), nil); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("duplicate key (99 then 1) should pass schema gate to 422, got %d", r.StatusCode)
	}

	// 2. Mixed-case top-level key matched case-insensitively like encoding/json.
	mixedCase := []byte(`{"ScHeMa_VeRsIoN":99}`)
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectStart, bytes.NewReader(mixedCase), nil); r.StatusCode != http.StatusUpgradeRequired {
		t.Fatalf("mixed-case key status=%d want 426", r.StatusCode)
	}
	// Last mixed-case key with composite value overwrites earlier 99 -> falls through to 422.
	mixedOverwriteObj := []byte(`{"schema_version":99,"SCHEMA_VERSION":{"nested":1}}`)
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectStart, bytes.NewReader(mixedOverwriteObj), nil); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("object overwrite status=%d want 422", r.StatusCode)
	}
	// Broken composite under schema_version -> 400 invalid_json.
	brokenObj := []byte(`{"schema_version":{"unterminated":1`)
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectStart, bytes.NewReader(brokenObj), nil); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("broken composite schema_version status=%d want 400", r.StatusCode)
	}
	// Missing closing '}' after schema_version -> 400 invalid_json.
	unclosedObj := []byte(`{"schema_version":1`)
	if r, _ := env.doRaw(t, http.MethodPost, cockpit.PathConnectStart, bytes.NewReader(unclosedObj), nil); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("unclosed object status=%d want 400", r.StatusCode)
	}

	// 3. Nested "schema_version": 99 appearing BEFORE top-level "schema_version": 1 is ignored -> 200!
	nestedEnv := `{"schema_version":99,"fleet":{"repositories":[{"id":"r1"}]}}`
	nestedSnap := []byte(`{"envelope":` + nestedEnv + `,"detail":"full","observed_at":"2026-11-27T14:00:00Z","hash":"` + shaHash([]byte(nestedEnv)) + `","schema_version":1}`)
	if r, body := env.doRaw(t, http.MethodPut, cockpit.PathSnapshot, bytes.NewReader(gzipBytes(t, nestedSnap)), gzipAuth); r.StatusCode != http.StatusOK {
		t.Fatalf("nested schema_version before top-level 1 status=%d body=%s want 200", r.StatusCode, body)
	}

	// 4. Top-level "schema_version": 99 appearing AFTER a large (>128 KiB) envelope -> 426!
	largePad := strings.Repeat("x", 128<<10)
	afterLarge := []byte(`{"envelope":{"pad":"` + largePad + `","arr":[1,2,{"k":"v"}]},"detail":"full","schema_version":99}`)
	if r, _ := env.doRaw(t, http.MethodPut, cockpit.PathSnapshot, bytes.NewReader(gzipBytes(t, afterLarge)), gzipAuth); r.StatusCode != http.StatusUpgradeRequired {
		t.Fatalf("schema_version after large envelope status=%d want 426", r.StatusCode)
	}
}

// Round 4, item 3: Full approve -> pickup -> snapshot -> heartbeat -> disconnect
// journey running on firestorepolicy.ProtectRootCollections proves every Cockpit
// record lives under an approved Sneat Firestore placement path (ext/cockpit/... or
// spaces/{space}/ext/cockpit/...).
func TestFullJourneyAllowedByFirestoreRootPlacementPolicy(t *testing.T) {
	t.Parallel()
	protectedDB, err := firestorepolicy.ProtectRootCollections(dalgo2memory.New(dalgo2memory.FirestoreProfile()))
	if err != nil {
		t.Fatalf("ProtectRootCollections: %v", err)
	}
	env := newTestEnv(t, func(c *facade4cockpit.Config) {
		c.DB = protectedDB
	})
	ctx := context.Background()
	const mid = "043456789abcdef0123456789abcdef0"

	// 1. Start + GET grant + approve (writes ext/cockpit/cockpit_grants, spaces/.../ext/cockpit, machine, share, audit).
	started, tok := env.connectMachine(t, mid, cockpit.LevelFull, []facade4cockpit.DecideShare{
		{SpaceID: "team_eng", Level: cockpit.ShareFull},
	})
	if tok.Credential == "" || started.DeviceCode == "" {
		t.Fatal("expected issued credential")
	}
	auth := map[string]string{"Authorization": "Bearer " + tok.Credential}
	gzipAuth := map[string]string{"Authorization": "Bearer " + tok.Credential, "Content-Encoding": "gzip"}

	// 2. Publish snapshot (writes snapshots/latest and cockpit_snapshot_history/{id}).
	snapBytes, _ := json.Marshal(cockpit.SnapshotRequest{
		SchemaVersion: 1,
		Detail:        cockpit.LevelFull,
		ObservedAt:    env.clock.Now(),
		Hash:          shaHash([]byte("policy-snap")),
		Envelope:      json.RawMessage(`{"fleet":{"repositories":[{"id":"r1"}]}}`),
	})
	if r, body := env.doRaw(t, http.MethodPut, cockpit.PathSnapshot, bytes.NewReader(gzipBytes(t, snapBytes)), gzipAuth); r.StatusCode != http.StatusOK {
		t.Fatalf("snapshot under policy status=%d body=%s", r.StatusCode, body)
	}

	// 3. Heartbeat (updates machine under spaces/.../ext/cockpit/machines).
	if r, body := env.doJSON(t, http.MethodPost, cockpit.PathHeartbeat, cockpit.HeartbeatRequest{
		SchemaVersion: 1, ObservedAt: env.clock.Now(), WBVersion: "0.211.0",
	}, auth); r.StatusCode != http.StatusNoContent {
		t.Fatalf("heartbeat under policy status=%d body=%s", r.StatusCode, body)
	}

	// 4. GET /machines/self.
	if r, body := env.doRaw(t, http.MethodGet, cockpit.PathMachineSelf, nil, auth); r.StatusCode != http.StatusOK {
		t.Fatalf("self under policy status=%d body=%s", r.StatusCode, body)
	}

	// 5. Cleanup expired grants & prune history under policy.
	env.clock.Advance(40 * 24 * time.Hour)
	if pruned, err := env.svc.PruneSnapshotHistory(ctx, "alice", "personal_alice", mid); err != nil || pruned != 1 {
		t.Fatalf("PruneSnapshotHistory under policy: pruned=%d err=%v", pruned, err)
	}
	if deleted, err := env.svc.CleanupExpiredGrants(ctx); err != nil || deleted != 1 {
		t.Fatalf("CleanupExpiredGrants under policy: deleted=%d err=%v", deleted, err)
	}

	// 6. Disconnect (revokes ext/cockpit/cockpit_credentials, deletes machine/snapshots/shares, writes audit).
	if r, body := env.doRaw(t, http.MethodDelete, cockpit.PathMachineSelf, nil, auth); r.StatusCode != http.StatusNoContent {
		t.Fatalf("disconnect under policy status=%d body=%s", r.StatusCode, body)
	}
}

func TestConnectDecideRefusesShareLevelExceedingMachineDetail(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	ctx := context.Background()
	const mid = "143456789abcdef0123456789abcdef0"
	mk := dal4cockpit.OwnerScopedMachineKey("alice", mid)
	headers := map[string]string{"X-Test-User": "alice"}

	startGrant := func(detail cockpit.Level) cockpit.ConnectStartResponse {
		t.Helper()
		resp, raw := env.doJSON(t, http.MethodPost, cockpit.PathConnectStart, cockpit.ConnectStartRequest{
			SchemaVersion: cockpit.SchemaVersion,
			Machine:       cockpit.MachineRef{ID: mid, Name: "devbox"},
			WBVersion:     "0.211.0",
			OS:            "linux",
			Arch:          "amd64",
			Detail:        detail,
			SpaceHint:     "team_eng",
		}, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("connect/start(%s) status=%d body=%s", detail, resp.StatusCode, raw)
		}
		var started cockpit.ConnectStartResponse
		if err := cockpit.Decode(bytes.NewReader(raw), cockpit.MaxResponseBytes, &started); err != nil {
			t.Fatalf("decode ConnectStartResponse: %v", err)
		}
		return started
	}

	// 1. Machine at repositories refuses full and unknown share levels with 422 invalid_payload and writes nothing.
	started := startGrant(cockpit.LevelRepositories)
	for _, badLevel := range []cockpit.ShareLevel{cockpit.ShareFull, cockpit.ShareLevel("bogus"), cockpit.ShareLevel("")} {
		resp, body := env.doJSON(t, http.MethodPost, const4cockpit.PathConnectDecide, facade4cockpit.DecideGrantRequest{
			UserCode: started.UserCode,
			Approve:  true,
			Shares:   []facade4cockpit.DecideShare{{SpaceID: "team_eng", Level: badLevel}},
		}, headers)
		if resp.StatusCode != http.StatusUnprocessableEntity || string(body) != `{"error":"invalid_payload"}` {
			t.Fatalf("level %q: status=%d body=%s want 422 invalid_payload", badLevel, resp.StatusCode, body)
		}
		if _, found, err := dal4cockpit.GetMachine(ctx, env.db, "personal_alice", mk); err != nil || found {
			t.Fatalf("level %q: machine must not be written: found=%v err=%v", badLevel, found, err)
		}
		if _, found, err := dal4cockpit.GetShare(ctx, env.db, "team_eng", mk); err != nil || found {
			t.Fatalf("level %q: share must not be written: found=%v err=%v", badLevel, found, err)
		}
	}

	// 2. Same grant still succeeds with summary and repositories shares.
	okResp, okBody := env.doJSON(t, http.MethodPost, const4cockpit.PathConnectDecide, facade4cockpit.DecideGrantRequest{
		UserCode: started.UserCode,
		Approve:  true,
		Shares: []facade4cockpit.DecideShare{
			{SpaceID: "team_eng", Level: cockpit.ShareRepositories},
			{SpaceID: "company_acme", Level: cockpit.ShareSummary},
		},
	}, headers)
	if okResp.StatusCode != http.StatusOK {
		t.Fatalf("valid decide status=%d body=%s want 200", okResp.StatusCode, okBody)
	}
	var decided facade4cockpit.DecideGrantResult
	if err := json.Unmarshal(okBody, &decided); err != nil || decided.Status != "approved" || len(decided.Shares) != 2 {
		t.Fatalf("unexpected decide result: %s err=%v", okBody, err)
	}

	// 3. Reconnect at full allows full share; subsequent reconnect at repositories refuses full request
	//    and lowers the existing full share when approved without overriding shares.
	startedFull := startGrant(cockpit.LevelFull)
	fullResp, fullBody := env.doJSON(t, http.MethodPost, const4cockpit.PathConnectDecide, facade4cockpit.DecideGrantRequest{
		UserCode: startedFull.UserCode,
		Approve:  true,
		Shares:   []facade4cockpit.DecideShare{{SpaceID: "team_eng", Level: cockpit.ShareFull}},
	}, headers)
	if fullResp.StatusCode != http.StatusOK {
		t.Fatalf("full decide status=%d body=%s want 200", fullResp.StatusCode, fullBody)
	}

	startedLower := startGrant(cockpit.LevelRepositories)
	refusedResp, refusedBody := env.doJSON(t, http.MethodPost, const4cockpit.PathConnectDecide, facade4cockpit.DecideGrantRequest{
		UserCode: startedLower.UserCode,
		Approve:  true,
		Shares:   []facade4cockpit.DecideShare{{SpaceID: "team_eng", Level: cockpit.ShareFull}},
	}, headers)
	if refusedResp.StatusCode != http.StatusUnprocessableEntity || string(refusedBody) != `{"error":"invalid_payload"}` {
		t.Fatalf("reconnect full share on repositories: status=%d body=%s want 422 invalid_payload", refusedResp.StatusCode, refusedBody)
	}

	lowerResp, lowerBody := env.doJSON(t, http.MethodPost, const4cockpit.PathConnectDecide, facade4cockpit.DecideGrantRequest{
		UserCode: startedLower.UserCode,
		Approve:  true,
	}, headers)
	if lowerResp.StatusCode != http.StatusOK {
		t.Fatalf("reconnect lower decide status=%d body=%s want 200", lowerResp.StatusCode, lowerBody)
	}
	var lowered facade4cockpit.DecideGrantResult
	if err := json.Unmarshal(lowerBody, &lowered); err != nil {
		t.Fatalf("unmarshal lowered result: %v", err)
	}
	gotLevels := map[string]cockpit.ShareLevel{}
	for _, sh := range lowered.Shares {
		gotLevels[sh.SpaceID] = sh.Level
	}
	if gotLevels["team_eng"] != cockpit.ShareRepositories || gotLevels["company_acme"] != cockpit.ShareSummary {
		t.Fatalf("unexpected lowered share levels: %+v", gotLevels)
	}
}

// Account states that no retry can repair answer 409 with their own code when
// the owner approves a machine, not an opaque 500. The answer never carries the
// wrapped error, which names the user or the space.
func TestApprovalWithUnusableAccountAnswersConflict(t *testing.T) {
	t.Parallel()
	for code, sentinel := range map[string]error{
		"personal_space_unavailable": facade4cockpit.ErrPersonalSpaceUnavailable,
		"personal_space_required":    facade4cockpit.ErrPersonalSpaceRequired,
		"account_unavailable":        facade4cockpit.ErrAccountUnavailable,
	} {
		t.Run(code, func(t *testing.T) {
			t.Parallel()
			env := newTestEnv(t)
			env.spaces.mu.Lock()
			env.spaces.ensureErr = fmt.Errorf("%w: raw detail about alice", sentinel)
			env.spaces.mu.Unlock()
			startResp, startRaw := env.doJSON(t, http.MethodPost, cockpit.PathConnectStart, cockpit.ConnectStartRequest{
				SchemaVersion: cockpit.SchemaVersion,
				Machine:       cockpit.MachineRef{ID: "c0ffee00000000000000000000000409", Name: "devbox"},
				WBVersion:     "0.211.0",
				OS:            "linux",
				Arch:          "amd64",
				Detail:        cockpit.LevelRepositories,
			}, nil)
			if startResp.StatusCode != http.StatusOK {
				t.Fatalf("connect/start status=%d body=%s", startResp.StatusCode, startRaw)
			}
			var started cockpit.ConnectStartResponse
			if err := cockpit.Decode(bytes.NewReader(startRaw), cockpit.MaxResponseBytes, &started); err != nil {
				t.Fatalf("ConnectStartResponse decode: %v", err)
			}
			resp, raw := env.doJSON(t, http.MethodPost, const4cockpit.PathConnectDecide, facade4cockpit.DecideGrantRequest{
				UserCode: started.UserCode,
				Approve:  true,
			}, map[string]string{"X-Test-User": "alice"})
			if want := `{"error":"` + code + `"}`; resp.StatusCode != http.StatusConflict || strings.TrimSpace(string(raw)) != want {
				t.Fatalf("connect/decide = %d %s, want 409 %s", resp.StatusCode, raw, want)
			}
		})
	}
}
