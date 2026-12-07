package facade4cockpit_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-dev/cockpit/backend/const4cockpit"
	"github.com/sneat-dev/cockpit/backend/dal4cockpit"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-dev/wb/api/cockpit"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock(t time.Time) *fakeClock { return &fakeClock{now: t.UTC()} }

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

type fakeSpaces struct {
	personal       map[string]string
	spaces         map[string][]facade4cockpit.SpaceSummary
	displayNames   map[string]string
	personalTitles map[string]string
	personalErr    error
	personalErrFor map[string]error // per-user PersonalSpaceID error
	// personalTypes overrides, per user, the space type SpaceMember reports
	// for the personal space the user's record names.
	personalTypes map[string]coretypes.SpaceType
	// spaceOwners stands for the authoritative space record's sole user: when
	// a space ID is listed, only that user is its PersonalOwner. Unlisted
	// spaces are owned by the user whose record names them.
	spaceOwners    map[string]string
	ensureErr      error
	listErr        error
	spaceMemberErr error
	memberRoleTxFn func(ctx context.Context, tx dal.ReadwriteTransaction, userID, spaceID string) (const4contactus.SpaceMemberRole, coretypes.SpaceType, error)
	spaceMemberFn  func(ctx context.Context, userID, spaceID string) (facade4cockpit.SpaceMemberInfo, error)
}

func (f *fakeSpaces) PersonalSpaceID(_ context.Context, userID string) (string, error) {
	if err := f.personalErrFor[userID]; err != nil {
		return "", err
	}
	if f.personalErr != nil {
		return "", f.personalErr
	}
	return f.personal[userID], nil
}

func (f *fakeSpaces) EnsurePersonalSpace(_ context.Context, userID string) (string, error) {
	if f.ensureErr != nil {
		return "", f.ensureErr
	}
	if f.personal == nil {
		f.personal = map[string]string{}
	}
	if id := f.personal[userID]; id != "" {
		return id, nil
	}
	id := "personal_" + userID
	f.personal[userID] = id
	return id, nil
}

func (f *fakeSpaces) UserSpaces(_ context.Context, userID string) ([]facade4cockpit.SpaceSummary, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.spaces[userID], nil
}

func (f *fakeSpaces) MemberRoleTx(ctx context.Context, tx dal.ReadwriteTransaction, userID, spaceID string) (const4contactus.SpaceMemberRole, coretypes.SpaceType, error) {
	if f.memberRoleTxFn != nil {
		return f.memberRoleTxFn(ctx, tx, userID, spaceID)
	}
	for _, sp := range f.spaces[userID] {
		if sp.SpaceID == spaceID {
			return sp.Role, sp.SpaceType, nil
		}
	}
	return const4contactus.SpaceMemberRoleExcluded, "", nil
}

func (f *fakeSpaces) SpaceMember(ctx context.Context, userID, spaceID string) (facade4cockpit.SpaceMemberInfo, error) {
	if f.spaceMemberFn != nil {
		return f.spaceMemberFn(ctx, userID, spaceID)
	}
	if f.spaceMemberErr != nil {
		return facade4cockpit.SpaceMemberInfo{}, f.spaceMemberErr
	}
	name := f.displayNames[userID]
	if f.personal[userID] == spaceID && spaceID != "" {
		spaceType := coretypes.SpaceTypePersonal
		if override, ok := f.personalTypes[userID]; ok {
			spaceType = override
		}
		owner, listed := f.spaceOwners[spaceID]
		return facade4cockpit.SpaceMemberInfo{
			SpaceType:     spaceType,
			SpaceTitle:    f.personalTitles[userID],
			Role:          const4contactus.SpaceMemberRoleOwner,
			DisplayName:   name,
			PersonalOwner: spaceType == coretypes.SpaceTypePersonal && (!listed || owner == userID),
		}, nil
	}
	for _, sp := range f.spaces[userID] {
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

type fakeAccounts struct {
	inactive map[string]bool
	err      error
}

func (a *fakeAccounts) IsAccountActive(_ context.Context, userID string) (bool, error) {
	if a.err != nil {
		return false, a.err
	}
	return !a.inactive[userID], nil
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("rand failure") }

func testPepper() []byte { return bytes.Repeat([]byte{0x5a}, 32) }

func testHash(payload string) string {
	sum := sha256.Sum256([]byte(payload))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func newTestService(t *testing.T, opts ...func(*facade4cockpit.Config)) (*facade4cockpit.Service, dal.DB, *fakeClock, *fakeSpaces) {
	t.Helper()
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	clock := newFakeClock(time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC))
	spaces := &fakeSpaces{
		personal: map[string]string{"u1": "personal_u1", "u2": "personal_u2"},
		spaces: map[string][]facade4cockpit.SpaceSummary{
			"u1": {
				{SpaceID: "team_alpha", SpaceType: coretypes.SpaceTypeTeam, Title: "Alpha", Role: const4contactus.SpaceMemberRoleContributor, RequestedLevel: cockpit.ShareFull, RequireShareConfirmation: false},
				{SpaceID: "corp_beta", SpaceType: coretypes.SpaceTypeCompany, Title: "Beta Corp", Role: const4contactus.SpaceMemberRoleAdmin, RequestedLevel: cockpit.ShareRepositories, RequireShareConfirmation: true},
				{SpaceID: "team_spec", SpaceType: coretypes.SpaceTypeTeam, Title: "Spec Only", Role: const4contactus.SpaceMemberRoleSpectator, RequestedLevel: cockpit.ShareSummary},
				{SpaceID: "team_excl", SpaceType: coretypes.SpaceTypeTeam, Title: "Excluded", Role: const4contactus.SpaceMemberRoleExcluded, RequestedLevel: cockpit.ShareSummary},
				{SpaceID: "fam_home", SpaceType: coretypes.SpaceTypeFamily, Title: "Family", Role: const4contactus.SpaceMemberRoleOwner, RequestedLevel: cockpit.ShareFull},
				{SpaceID: "club_chess", SpaceType: coretypes.SpaceTypeClub, Title: "Club", Role: const4contactus.SpaceMemberRoleOwner, RequestedLevel: cockpit.ShareFull},
			},
		},
	}
	cfg := facade4cockpit.Config{
		DB:     db,
		Pepper: testPepper(),
		Clock:  clock,
		Spaces: spaces,
	}
	for _, fn := range opts {
		fn(&cfg)
	}
	svc, err := facade4cockpit.NewService(cfg)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return svc, db, clock, spaces
}

func startReq(mid string, detail cockpit.Level, hint string) cockpit.ConnectStartRequest {
	return cockpit.ConnectStartRequest{
		SchemaVersion: cockpit.SchemaVersion,
		Machine:       cockpit.MachineRef{ID: mid, Name: "devbox"},
		WBVersion:     "0.211.0",
		OS:            "linux",
		Arch:          "amd64",
		Detail:        detail,
		SpaceHint:     hint,
	}
}

func TestServiceConfigurationAndCryptoHelpers(t *testing.T) {
	t.Parallel()
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())

	if _, err := facade4cockpit.NewService(facade4cockpit.Config{Pepper: testPepper()}); !errors.Is(err, facade4cockpit.ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured for nil DB, got %v", err)
	}
	if _, err := facade4cockpit.NewService(facade4cockpit.Config{DB: db, Pepper: []byte("short")}); !errors.Is(err, facade4cockpit.ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured for short pepper, got %v", err)
	}

	svc, err := facade4cockpit.NewService(facade4cockpit.Config{DB: db, Pepper: testPepper()})
	if err != nil {
		t.Fatalf("NewService default: %v", err)
	}
	if svc.MinSchemaVersion() != cockpit.SchemaVersion || svc.Limiter() == nil {
		t.Fatalf("unexpected defaults: min=%d limiter=%v", svc.MinSchemaVersion(), svc.Limiter())
	}
	if (facade4cockpit.RealClock{}).Now().IsZero() {
		t.Fatal("RealClock returned zero time")
	}
	if facade4cockpit.MachineDigest(nil, "mid") != "" || facade4cockpit.MachineDigest(testPepper(), "") != "" {
		t.Fatal("MachineDigest should return empty on empty input")
	}
	if d := svc.MachineLogDigest("0123456789abcdef0123456789abcdef"); len(d) != 16 {
		t.Fatalf("expected 16-char machine log digest, got %q", d)
	}

	// User code generation (including rejection sampling byte 255) and normalization.
	seq := bytes.NewReader([]byte{255, 240, 0, 1, 2, 3, 4, 5, 6, 7})
	uc, err := facade4cockpit.GenerateUserCode(seq)
	if err != nil || uc != "BCDF-GHJK" {
		t.Fatalf("GenerateUserCode=%q err=%v", uc, err)
	}
	if norm, ok := facade4cockpit.NormalizeUserCode(" bcdfghjk "); !ok || norm != "BCDF-GHJK" {
		t.Fatalf("NormalizeUserCode=%q ok=%v", norm, ok)
	}
	if _, ok := facade4cockpit.NormalizeUserCode("0000-0000"); ok {
		t.Fatal("lookalike 0 must be rejected")
	}
	if _, ok := facade4cockpit.NormalizeUserCode("SHORT"); ok {
		t.Fatal("short code must be rejected")
	}

	// Reader errors.
	if _, err := facade4cockpit.GenerateDeviceCode(errReader{}); err == nil {
		t.Fatal("expected GenerateDeviceCode error")
	}
	if _, err := facade4cockpit.GenerateCredential(errReader{}); err == nil {
		t.Fatal("expected GenerateCredential error")
	}
	if _, err := facade4cockpit.GenerateUserCode(errReader{}); err == nil {
		t.Fatal("expected GenerateUserCode error")
	}
	if _, err := facade4cockpit.GenerateID(errReader{}); err == nil {
		t.Fatal("expected GenerateID error")
	}

	// DetailDescription, MinShareLevel, IsEligibleSpace.
	if !strings.Contains(facade4cockpit.DetailDescription(cockpit.LevelFull), "task names") {
		t.Fatal("unexpected full description")
	}
	if !strings.Contains(facade4cockpit.DetailDescription(cockpit.LevelRepositories), "withholding") {
		t.Fatal("unexpected repositories description")
	}
	if got := facade4cockpit.MinShareLevel(cockpit.ShareFull, cockpit.LevelRepositories); got != cockpit.ShareRepositories {
		t.Fatalf("MinShareLevel(full, repos)=%q", got)
	}
	if got := facade4cockpit.MinShareLevel(cockpit.ShareSummary, cockpit.LevelFull); got != cockpit.ShareSummary {
		t.Fatalf("MinShareLevel(summary, full)=%q", got)
	}
	if got := facade4cockpit.MinShareLevel("invalid", cockpit.LevelFull); got != cockpit.ShareRepositories {
		t.Fatalf("MinShareLevel(invalid, full)=%q", got)
	}
	if facade4cockpit.IsEligibleSpace(facade4cockpit.SpaceSummary{SpaceID: "", SpaceType: coretypes.SpaceTypeTeam, Role: const4contactus.SpaceMemberRoleOwner}) {
		t.Fatal("empty space id must not be eligible")
	}
}

func TestTokenBucketLimiterQuotas(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	clock := newFakeClock(time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC))
	lim := facade4cockpit.NewTokenBucketLimiter(clock)

	// Nil clock defaults to real clock; unknown bucket is allowed.
	defLim := facade4cockpit.NewTokenBucketLimiter(nil)
	if allowed, _, err := defLim.Allow(ctx, "unknown", "k"); err != nil || !allowed {
		t.Fatalf("unknown bucket: allowed=%v err=%v", allowed, err)
	}

	// Snapshots: burst of 3 allowed immediately, 4th blocked.
	for i := range 3 {
		if ok, _, err := lim.Allow(ctx, facade4cockpit.LimitSnapshot, "cred1"); err != nil || !ok {
			t.Fatalf("burst %d failed: ok=%v err=%v", i, ok, err)
		}
	}
	if ok, retry, err := lim.Allow(ctx, facade4cockpit.LimitSnapshot, "cred1"); err != nil || ok || retry <= 0 {
		t.Fatalf("4th burst snapshot should be denied: ok=%v retry=%v err=%v", ok, retry, err)
	}

	// 12 snapshots across an hour (3 every 15 min), then 13th at 59m denied!
	for round := 1; round < 4; round++ {
		clock.Advance(15 * time.Minute)
		for i := range 3 {
			if ok, retry, err := lim.Allow(ctx, facade4cockpit.LimitSnapshot, "cred1"); err != nil || !ok {
				t.Fatalf("round %d req %d failed: ok=%v retry=%v err=%v", round, i, ok, retry, err)
			}
		}
	}
	clock.Advance(14 * time.Minute) // t = 59m, burst tokens refilled, but 12 in last hour!
	if ok, retry, err := lim.Allow(ctx, facade4cockpit.LimitSnapshot, "cred1"); err != nil || ok || retry < time.Minute {
		t.Fatalf("13th snapshot within hour must be denied: ok=%v retry=%v err=%v", ok, retry, err)
	}
	clock.Advance(2 * time.Minute) // t = 61m, oldest 3 expired.
	if ok, _, err := lim.Allow(ctx, facade4cockpit.LimitSnapshot, "cred1"); err != nil || !ok {
		t.Fatalf("snapshot after 1 hour should succeed: ok=%v err=%v", ok, err)
	}

	// Heartbeats: 4 per minute, 5th blocked.
	for i := range 4 {
		if ok, _, err := lim.Allow(ctx, facade4cockpit.LimitHeartbeat, "cred1"); err != nil || !ok {
			t.Fatalf("heartbeat %d failed: ok=%v err=%v", i, ok, err)
		}
	}
	if ok, retry, err := lim.Allow(ctx, facade4cockpit.LimitHeartbeat, "cred1"); err != nil || ok || retry <= 0 {
		t.Fatalf("5th heartbeat should be denied: ok=%v retry=%v err=%v", ok, retry, err)
	}

	// Connect start: 10 per hour per IP, 11th blocked.
	for i := range 10 {
		if ok, _, err := lim.Allow(ctx, facade4cockpit.LimitConnectStart, "1.2.3.4"); err != nil || !ok {
			t.Fatalf("connect/start %d failed: ok=%v err=%v", i, ok, err)
		}
	}
	if ok, retry, err := lim.Allow(ctx, facade4cockpit.LimitConnectStart, "1.2.3.4"); err != nil || ok || retry <= 0 {
		t.Fatalf("11th connect/start should be denied: ok=%v retry=%v err=%v", ok, retry, err)
	}
}

func TestEnrollmentApprovalReconnectAndAudit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, db, clock, _ := newTestService(t)
	const mid = "0123456789abcdef0123456789abcdef"

	// Connect start -> validate response via api/cockpit.
	started, err := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, "team_alpha"))
	if err != nil {
		t.Fatalf("ConnectStart: %v", err)
	}
	if err := started.Validate(); err != nil {
		t.Fatalf("ConnectStartResponse.Validate: %v", err)
	}

	// Grant approval view filters eligible spaces and preselects min(requested, machine) and space_hint.
	view, err := svc.GetGrantForApproval(ctx, "u1", started.UserCode)
	if err != nil {
		t.Fatalf("GetGrantForApproval: %v", err)
	}
	if len(view.EligibleSpaces) != 2 {
		t.Fatalf("expected 2 eligible spaces (team_alpha, corp_beta), got %+v", view.EligibleSpaces)
	}
	if !view.EligibleSpaces[0].Selected || view.EligibleSpaces[0].PreselectedLevel != cockpit.ShareFull {
		t.Fatalf("unexpected team_alpha view: %+v", view.EligibleSpaces[0])
	}
	if view.EligibleSpaces[1].Selected || view.EligibleSpaces[1].PreselectedLevel != cockpit.ShareRepositories {
		t.Fatalf("unexpected corp_beta view: %+v", view.EligibleSpaces[1])
	}

	// Refuses non-team/company space and role below contributor and personal space.
	for _, badSpace := range []string{"fam_home", "club_chess", "team_spec", "team_excl", "personal_u1"} {
		_, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
			UserCode: started.UserCode,
			Approve:  true,
			Shares:   []facade4cockpit.DecideShare{{SpaceID: badSpace, Level: cockpit.ShareSummary}},
		})
		if !errors.Is(err, facade4cockpit.ErrInvalidSpace) {
			t.Fatalf("space %q expected ErrInvalidSpace, got %v", badSpace, err)
		}
	}

	// Approve with both team (active) and company (pending) shares.
	decided, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
		UserCode: started.UserCode,
		Approve:  true,
		Shares: []facade4cockpit.DecideShare{
			{SpaceID: "team_alpha", Level: cockpit.ShareFull},
			{SpaceID: "corp_beta", Level: cockpit.ShareRepositories},
		},
	})
	if err != nil {
		t.Fatalf("DecideGrant approve: %v", err)
	}
	if decided.Status != "approved" || len(decided.Shares) != 2 {
		t.Fatalf("unexpected decide result: %+v", decided)
	}
	// Verify pending vs active.
	shareStates := map[string]cockpit.ShareState{}
	for _, sh := range decided.Shares {
		shareStates[sh.SpaceID] = sh.State
	}
	if shareStates["team_alpha"] != cockpit.ShareActive || shareStates["corp_beta"] != cockpit.SharePending {
		t.Fatalf("unexpected share states: %+v", shareStates)
	}

	// Personal space Cockpit module record was ensured in the same transaction.
	if mod, found, err := dal4cockpit.GetSpaceModule(ctx, db, "personal_u1"); err != nil || !found || mod == nil {
		t.Fatalf("expected personal space Cockpit module record: found=%v err=%v", found, err)
	}

	// Token poll delivers credential once; second poll is expired_token.
	tok1, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || tok1.Error != "" || !strings.HasPrefix(tok1.Credential, const4cockpit.CredentialPrefix) {
		t.Fatalf("ConnectToken: resp=%+v err=%v", tok1, err)
	}
	if err := tok1.Validate(); err != nil {
		t.Fatalf("ConnectTokenResponse.Validate: %v", err)
	}
	tokAgain, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || tokAgain.Error != cockpit.GrantExpired {
		t.Fatalf("second poll expected expired_token, got %+v err=%v", tokAgain, err)
	}

	// Reconnect at lowered detail level (`repositories`): revokes old cred, keeps shares, lowers team_alpha share full -> repositories (audited!).
	clock.Advance(2 * time.Minute)
	started2, err := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelRepositories, ""))
	if err != nil {
		t.Fatalf("ConnectStart 2: %v", err)
	}
	decided2, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
		UserCode: started2.UserCode,
		Approve:  true,
	})
	if err != nil {
		t.Fatalf("DecideGrant reconnect: %v", err)
	}
	if len(decided2.Shares) != 2 {
		t.Fatalf("reconnect must keep existing shares, got %+v", decided2.Shares)
	}
	for _, sh := range decided2.Shares {
		if sh.SpaceID == "team_alpha" && sh.Level != cockpit.ShareRepositories {
			t.Fatalf("team_alpha share should be lowered to repositories, got %q", sh.Level)
		}
	}
	// Old credential remains valid until the reconnect grant is picked up!
	if _, err := svc.AuthenticateMachine(ctx, tok1.Credential, cockpit.ScopeMachineReadSelf); err != nil {
		t.Fatalf("old credential must remain valid before token pickup, got %v", err)
	}
	// Audit events recorded share_lowered in team_alpha and machine_reconnected in personal_u1.
	teamAudits, err := dal4cockpit.ListAuditEvents(ctx, db, "team_alpha")
	if err != nil {
		t.Fatalf("ListAuditEvents team_alpha: %v", err)
	}
	sawLowered := false
	for _, ev := range teamAudits {
		if ev.Action == dbo4cockpit.AuditShareLowered && ev.LevelBefore == "full" && ev.LevelAfter == "repositories" {
			sawLowered = true
		}
	}
	if !sawLowered {
		t.Fatalf("expected share_lowered audit event, got %+v", teamAudits)
	}

	// Different owner connecting the SAME machine_id creates an independent machine.
	startedOther, err := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelRepositories, ""))
	if err != nil {
		t.Fatalf("ConnectStart other user: %v", err)
	}
	if _, err := svc.DecideGrant(ctx, "u2", facade4cockpit.DecideGrantRequest{UserCode: startedOther.UserCode, Approve: true}); err != nil {
		t.Fatalf("DecideGrant u2: %v", err)
	}
	tok2, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: started2.DeviceCode})
	if err != nil || tok2.Error != "" {
		t.Fatalf("ConnectToken u1 reconnect: %+v err=%v", tok2, err)
	}
	// After token pickup, old credential is revoked in the same transaction.
	if _, err := svc.AuthenticateMachine(ctx, tok1.Credential, cockpit.ScopeMachineReadSelf); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("old credential must be unauthorized after token pickup, got %v", err)
	}
	auth1, err := svc.AuthenticateMachine(ctx, tok2.Credential, cockpit.ScopeMachineReadSelf)
	if err != nil || auth1.OwnerUserID != "u1" {
		t.Fatalf("u1 machine must remain unaffected by u2: auth=%+v err=%v", auth1, err)
	}
}

func TestTokenPollingSlowDownExpiryCleanupAndEdgeCases(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, db, clock, _ := newTestService(t)
	const mid = "0123456789abcdef0123456789abcdef"

	// Slow-down adds 5s each time.
	started, err := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelRepositories, ""))
	if err != nil {
		t.Fatalf("ConnectStart: %v", err)
	}
	p1, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || p1.Error != cockpit.GrantPending {
		t.Fatalf("p1=%+v err=%v", p1, err)
	}
	clock.Advance(2 * time.Second) // < 5s -> slow_down, interval becomes 10s
	p2, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || p2.Error != cockpit.GrantSlowDown {
		t.Fatalf("p2=%+v err=%v", p2, err)
	}
	clock.Advance(7 * time.Second) // < 10s -> slow_down again, interval becomes 15s
	p3, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || p3.Error != cockpit.GrantSlowDown {
		t.Fatalf("p3=%+v err=%v", p3, err)
	}
	clock.Advance(15 * time.Second) // >= 15s -> pending
	p4, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || p4.Error != cockpit.GrantPending {
		t.Fatalf("p4=%+v err=%v", p4, err)
	}

	// Expire and test 24h cleanup.
	clock.Advance(time.Duration(cockpit.MaxGrantSeconds)*time.Second + time.Second)
	pExp, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || pExp.Error != cockpit.GrantExpired {
		t.Fatalf("expired poll=%+v err=%v", pExp, err)
	}
	// Still retained before 24h.
	if n, err := svc.CleanupExpiredGrants(ctx); err != nil || n != 0 {
		t.Fatalf("cleanup before 24h: n=%d err=%v", n, err)
	}
	// Deleted after 24h.
	clock.Advance(24*time.Hour + time.Second)
	if n, err := svc.CleanupExpiredGrants(ctx); err != nil || n != 1 {
		t.Fatalf("cleanup after 24h: n=%d err=%v", n, err)
	}
	if _, found, err := dal4cockpit.GetGrant(ctx, db, facade4cockpit.Digest(testPepper(), started.DeviceCode)); err != nil || found {
		t.Fatalf("grant should be deleted after 24h cleanup: found=%v err=%v", found, err)
	}

	// Denied grant lazy deletion after 24h.
	sDenied, err := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelRepositories, ""))
	if err != nil {
		t.Fatalf("ConnectStart denied: %v", err)
	}
	if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: sDenied.UserCode, Approve: false}); err != nil {
		t.Fatalf("DecideGrant deny: %v", err)
	}
	pDen, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: sDenied.DeviceCode})
	if err != nil || pDen.Error != cockpit.GrantAccessDenied {
		t.Fatalf("denied poll=%+v err=%v", pDen, err)
	}
	clock.Advance(24*time.Hour + time.Second)
	pDenLate, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: sDenied.DeviceCode})
	if err != nil || pDenLate.Error != cockpit.GrantExpired {
		t.Fatalf("denied after 24h=%+v err=%v", pDenLate, err)
	}

	// Approved grant deleted machine before token pickup -> returns expired_token.
	sRace, err := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelRepositories, ""))
	if err != nil {
		t.Fatalf("ConnectStart race: %v", err)
	}
	if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: sRace.UserCode, Approve: true}); err != nil {
		t.Fatalf("DecideGrant race: %v", err)
	}
	if err := svc.DeleteMachine(ctx, "u1", "personal_u1", mid); err != nil {
		t.Fatalf("DeleteMachine: %v", err)
	}
	pRace, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: sRace.DeviceCode})
	if err != nil || pRace.Error != cockpit.GrantExpired {
		t.Fatalf("pickup after delete expected expired_token, got %+v err=%v", pRace, err)
	}
}

func TestCredentialsLastUsedAccountRevocationAndHistoryPruning(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	accounts := &fakeAccounts{inactive: map[string]bool{}}
	svc, db, clock, _ := newTestService(t, func(c *facade4cockpit.Config) {
		c.Accounts = accounts
	})
	const mid = "0123456789abcdef0123456789abcdef"

	// Set team_alpha snapshot_history_days = 60 and corp_beta (pending) = 90.
	err := db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		tMod := dbo4cockpit.DefaultSpaceModule(coretypes.SpaceTypeTeam, clock.Now())
		tMod.SnapshotHistoryDays = 60
		if err := dal4cockpit.SetSpaceModule(txCtx, tx, "team_alpha", tMod); err != nil {
			return err
		}
		cMod := dbo4cockpit.DefaultSpaceModule(coretypes.SpaceTypeCompany, clock.Now())
		cMod.SnapshotHistoryDays = 90
		return dal4cockpit.SetSpaceModule(txCtx, tx, "corp_beta", cMod)
	})
	if err != nil {
		t.Fatalf("seed space modules: %v", err)
	}

	started, err := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelRepositories, ""))
	if err != nil {
		t.Fatalf("ConnectStart: %v", err)
	}
	if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
		UserCode: started.UserCode,
		Approve:  true,
		Shares: []facade4cockpit.DecideShare{
			{SpaceID: "team_alpha", Level: cockpit.ShareRepositories},
			{SpaceID: "corp_beta", Level: cockpit.ShareRepositories},
		},
	}); err != nil {
		t.Fatalf("DecideGrant: %v", err)
	}
	tok, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || tok.Error != "" {
		t.Fatalf("ConnectToken: %+v err=%v", tok, err)
	}

	// Authenticate records last_used_at, then skips write within 1 hour, updates after 1 hour.
	auth, err := svc.AuthenticateMachine(ctx, tok.Credential, cockpit.ScopeSnapshotPublish)
	if err != nil {
		t.Fatalf("AuthenticateMachine 1: %v", err)
	}
	cred1, _, _ := dal4cockpit.GetCredential(ctx, db, auth.CredentialDigest)
	firstUsed := cred1.LastUsedAt
	clock.Advance(30 * time.Minute)
	if _, err := svc.AuthenticateMachine(ctx, tok.Credential, cockpit.ScopeSnapshotPublish); err != nil {
		t.Fatalf("AuthenticateMachine 2: %v", err)
	}
	cred2, _, _ := dal4cockpit.GetCredential(ctx, db, auth.CredentialDigest)
	if !cred2.LastUsedAt.Equal(firstUsed) {
		t.Fatalf("last_used_at updated too soon: %v vs %v", cred2.LastUsedAt, firstUsed)
	}
	clock.Advance(31 * time.Minute)
	if _, err := svc.AuthenticateMachine(ctx, tok.Credential, cockpit.ScopeSnapshotPublish); err != nil {
		t.Fatalf("AuthenticateMachine 3: %v", err)
	}
	cred3, _, _ := dal4cockpit.GetCredential(ctx, db, auth.CredentialDigest)
	if !cred3.LastUsedAt.After(firstUsed) {
		t.Fatalf("last_used_at should update after 1 hour")
	}

	// Publish 2 snapshots at t=0 and t=25d, then advance to t=70d and prune.
	// Longest active share retention is team_alpha = 60 days (corp_beta is pending, so ignored!).
	// Snapshot 1 (70d old) pruned; Snapshot 2 (45d old) kept!
	env1 := json.RawMessage(`{"fleet":{"repositories":[{"id":"r1"}]}}`)
	if _, err := svc.PublishSnapshot(ctx, auth, cockpit.SnapshotRequest{
		SchemaVersion: 1,
		Detail:        cockpit.LevelRepositories,
		TaskKeyID:     "0123456789abcdef",
		ObservedAt:    clock.Now(),
		Hash:          testHash("snap1"),
		Envelope:      env1,
	}); err != nil {
		t.Fatalf("PublishSnapshot 1: %v", err)
	}
	clock.Advance(25 * 24 * time.Hour)
	if _, err := svc.PublishSnapshot(ctx, auth, cockpit.SnapshotRequest{
		SchemaVersion: 1,
		Detail:        cockpit.LevelRepositories,
		TaskKeyID:     "0123456789abcdef",
		ObservedAt:    clock.Now(),
		Hash:          testHash("snap2"),
		Envelope:      env1,
	}); err != nil {
		t.Fatalf("PublishSnapshot 2: %v", err)
	}
	clock.Advance(45 * 24 * time.Hour)
	pruned, err := svc.PruneSnapshotHistory(ctx, "u1", "personal_u1", mid)
	if err != nil || pruned != 1 {
		t.Fatalf("PruneSnapshotHistory: pruned=%d err=%v", pruned, err)
	}
	remaining, err := dal4cockpit.ListSnapshotHistoryKeys(ctx, db, "personal_u1", auth.MachineKeyID)
	if err != nil || len(remaining) != 1 {
		t.Fatalf("expected 1 remaining history entry, got %d err=%v", len(remaining), err)
	}

	// Inactive account immediately causes 401.
	accounts.inactive["u1"] = true
	if _, err := svc.AuthenticateMachine(ctx, tok.Credential, cockpit.ScopeMachineReadSelf); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("inactive account must fail auth, got %v", err)
	}
	if _, _, err := svc.AuthenticateMachineForDelete(ctx, tok.Credential); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("inactive account delete must fail auth, got %v", err)
	}
	accounts.inactive["u1"] = false

	// RevokeOwnerCredentials revokes all credentials of owner.
	nRev, err := svc.RevokeOwnerCredentials(ctx, "u1")
	if err != nil || nRev != 1 {
		t.Fatalf("RevokeOwnerCredentials: n=%d err=%v", nRev, err)
	}
	if _, err := svc.AuthenticateMachine(ctx, tok.Credential, cockpit.ScopeMachineReadSelf); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("revoked owner cred must fail auth, got %v", err)
	}
}

func TestValidationAndErrorBranches(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, _, _, spaces := newTestService(t)

	if _, err := svc.ConnectStart(ctx, cockpit.ConnectStartRequest{}); !errors.Is(err, facade4cockpit.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if _, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{}); !errors.Is(err, facade4cockpit.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if _, err := svc.GetGrantForApproval(ctx, "", "BCDF-GHJK"); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
	if _, err := svc.DecideGrant(ctx, "", facade4cockpit.DecideGrantRequest{}); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
	if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: "BAD"}); !errors.Is(err, facade4cockpit.ErrUnknownCode) {
		t.Fatalf("expected ErrUnknownCode, got %v", err)
	}
	if _, err := svc.PublishSnapshot(ctx, nil, cockpit.SnapshotRequest{}); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
	if err := svc.RecordHeartbeat(ctx, nil, cockpit.HeartbeatRequest{}); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
	if _, err := svc.GetMachineSelf(ctx, nil); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
	if err := svc.DisconnectMachine(ctx, nil); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
	if _, err := svc.AuthenticateMachine(ctx, "", cockpit.ScopeMachineReadSelf); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
	if _, _, err := svc.AuthenticateMachineForDelete(ctx, ""); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}

	// Spaces port errors & missing spaces adapter.
	noSpacesSvc, _, _, _ := newTestService(t, func(c *facade4cockpit.Config) { c.Spaces = nil })
	if _, err := noSpacesSvc.GetGrantForApproval(ctx, "u1", "BCDF-GHJK"); !errors.Is(err, facade4cockpit.ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured, got %v", err)
	}
	if _, err := noSpacesSvc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: "BCDF-GHJK", Approve: true}); !errors.Is(err, facade4cockpit.ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured, got %v", err)
	}

	// Duplicate and invalid shares.
	started, _ := svc.ConnectStart(ctx, startReq("0123456789abcdef0123456789abcdef", cockpit.LevelFull, ""))
	if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
		UserCode: started.UserCode,
		Approve:  true,
		Shares:   []facade4cockpit.DecideShare{{SpaceID: "team_alpha", Level: "bad"}},
	}); !errors.Is(err, facade4cockpit.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for bad level, got %v", err)
	}
	if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
		UserCode: started.UserCode,
		Approve:  true,
		Shares: []facade4cockpit.DecideShare{
			{SpaceID: "team_alpha", Level: cockpit.ShareSummary},
			{SpaceID: "team_alpha", Level: cockpit.ShareFull},
		},
	}); !errors.Is(err, facade4cockpit.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for dup share, got %v", err)
	}
	tooMany := make([]facade4cockpit.DecideShare, cockpit.MaxShares+1)
	if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
		UserCode: started.UserCode,
		Approve:  true,
		Shares:   tooMany,
	}); !errors.Is(err, facade4cockpit.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for too many shares, got %v", err)
	}

	spaces.listErr = errors.New("spaces down")
	if _, err := svc.GetGrantForApproval(ctx, "u1", started.UserCode); err == nil {
		t.Fatal("expected spaces list error")
	}
	if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: started.UserCode, Approve: true}); err == nil {
		t.Fatal("expected spaces list error on decide")
	}
	spaces.listErr = nil
	spaces.personalErr = errors.New("personal err")
	if _, err := svc.GetGrantForApproval(ctx, "u1", started.UserCode); err == nil {
		t.Fatal("expected personal error")
	}
	spaces.personalErr = nil
	spaces.ensureErr = errors.New("ensure err")
	if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: started.UserCode, Approve: true}); err == nil {
		t.Fatal("expected ensure error")
	}
	spaces.ensureErr = nil

	// Disconnect / Delete on non-existent machine returns ErrNotFound.
	if err := svc.DeleteMachine(ctx, "u1", "personal_u1", "ffffffffffffffffffffffffffffffff"); !errors.Is(err, facade4cockpit.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	// Prune on missing machine is a clean no-op.
	if n, err := svc.PruneSnapshotHistory(ctx, "u1", "personal_u1", "ffffffffffffffffffffffffffffffff"); err != nil || n != 0 {
		t.Fatalf("expected 0, nil for missing machine prune, got %d %v", n, err)
	}
	// Unknown reader on ConnectStart.
	_ = io.EOF
}

func TestIngestHeartbeatSelfAndDisconnectDirectly(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, db, clock, _ := newTestService(t)
	const mid = "b123456789abcdef0123456789abcdef"

	// Connect with team_alpha and corp_beta shares.
	started, err := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelRepositories, ""))
	if err != nil {
		t.Fatalf("ConnectStart: %v", err)
	}
	if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
		UserCode: started.UserCode,
		Approve:  true,
		Shares: []facade4cockpit.DecideShare{
			{SpaceID: "team_alpha", Level: cockpit.ShareRepositories},
			{SpaceID: "corp_beta", Level: cockpit.ShareSummary},
		},
	}); err != nil {
		t.Fatalf("DecideGrant: %v", err)
	}
	tok, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || tok.Error != "" {
		t.Fatalf("ConnectToken: %+v err=%v", tok, err)
	}
	auth, err := svc.AuthenticateMachine(ctx, tok.Credential, cockpit.ScopeSnapshotPublish)
	if err != nil {
		t.Fatalf("AuthenticateMachine: %v", err)
	}

	// PublishSnapshot validation, detail > machine, task_key_id mismatch, duplicate hash.
	if _, err := svc.PublishSnapshot(ctx, auth, cockpit.SnapshotRequest{}); !errors.Is(err, facade4cockpit.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if _, err := svc.PublishSnapshot(ctx, auth, cockpit.SnapshotRequest{
		SchemaVersion: 1, Detail: cockpit.LevelFull, ObservedAt: clock.Now(), Hash: testHash("full"), Envelope: json.RawMessage(`{}`),
	}); !errors.Is(err, facade4cockpit.ErrDetailExceedsMachine) {
		t.Fatalf("expected ErrDetailExceedsMachine, got %v", err)
	}
	cleanReq := cockpit.SnapshotRequest{
		SchemaVersion: 1, Detail: cockpit.LevelRepositories, TaskKeyID: "0123456789abcdef",
		ObservedAt: clock.Now(), Hash: testHash("s1"), Envelope: json.RawMessage(`{"fleet":{}}`),
	}
	r1, err := svc.PublishSnapshot(ctx, auth, cleanReq)
	if err != nil {
		t.Fatalf("PublishSnapshot 1: %v", err)
	}
	badKey := cleanReq
	badKey.TaskKeyID = "1111111111111111"
	badKey.Hash = testHash("s2")
	if _, err := svc.PublishSnapshot(ctx, auth, badKey); !errors.Is(err, facade4cockpit.ErrTaskKeyMismatch) {
		t.Fatalf("expected ErrTaskKeyMismatch, got %v", err)
	}
	clock.Advance(5 * time.Minute)
	rDup, err := svc.PublishSnapshot(ctx, auth, cleanReq)
	if err != nil || !rDup.AcceptedAt.Equal(r1.AcceptedAt) {
		t.Fatalf("duplicate hash: rDup=%+v r1=%+v err=%v", rDup, r1, err)
	}

	// RecordHeartbeat invalid, first write, throttled skip within 1 min, write after 1 min.
	if err := svc.RecordHeartbeat(ctx, auth, cockpit.HeartbeatRequest{}); !errors.Is(err, facade4cockpit.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput heartbeat, got %v", err)
	}
	if err := svc.RecordHeartbeat(ctx, auth, cockpit.HeartbeatRequest{
		SchemaVersion: 1, ObservedAt: clock.Now(), WBVersion: "0.211.0",
	}); err != nil {
		t.Fatalf("RecordHeartbeat 1: %v", err)
	}
	clock.Advance(20 * time.Second)
	if err := svc.RecordHeartbeat(ctx, auth, cockpit.HeartbeatRequest{
		SchemaVersion: 1, ObservedAt: clock.Now(), WBVersion: "0.212.0",
	}); err != nil {
		t.Fatalf("RecordHeartbeat 2 (throttled): %v", err)
	}
	clock.Advance(45 * time.Second)
	if err := svc.RecordHeartbeat(ctx, auth, cockpit.HeartbeatRequest{
		SchemaVersion: 1, ObservedAt: clock.Now(), WBVersion: "0.212.0",
	}); err != nil {
		t.Fatalf("RecordHeartbeat 3: %v", err)
	}

	// Mark one share revoked directly in DB to verify GetMachineSelf omits revoked shares.
	_ = db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		sh, ok, err := dal4cockpit.GetShare(txCtx, tx, "corp_beta", auth.MachineKeyID)
		if err != nil || !ok {
			return err
		}
		sh.State = dbo4cockpit.ShareStateRevoked
		return dal4cockpit.SetShare(txCtx, tx, sh)
	})
	self, err := svc.GetMachineSelf(ctx, auth)
	if err != nil || len(self.Shares) != 1 || self.Shares[0].SpaceID != "team_alpha" {
		t.Fatalf("GetMachineSelf: self=%+v err=%v", self, err)
	}

	// AuthenticateMachineForDelete on active credential, then disconnect, then check alreadyDisconnected=true.
	delAuth, alreadyDisc, err := svc.AuthenticateMachineForDelete(ctx, tok.Credential)
	if err != nil || alreadyDisc || delAuth == nil {
		t.Fatalf("AuthenticateMachineForDelete active: auth=%v already=%v err=%v", delAuth, alreadyDisc, err)
	}
	if err := svc.DisconnectMachine(ctx, delAuth); err != nil {
		t.Fatalf("DisconnectMachine: %v", err)
	}
	_, alreadyDisc2, err := svc.AuthenticateMachineForDelete(ctx, tok.Credential)
	if err != nil || !alreadyDisc2 {
		t.Fatalf("AuthenticateMachineForDelete after disconnect: already=%v err=%v", alreadyDisc2, err)
	}
	// Missing machine on PublishSnapshot, RecordHeartbeat, GetMachineSelf -> ErrUnauthorized.
	if _, err := svc.PublishSnapshot(ctx, auth, cleanReq); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("PublishSnapshot missing machine: %v", err)
	}
	if err := svc.RecordHeartbeat(ctx, auth, cockpit.HeartbeatRequest{SchemaVersion: 1, ObservedAt: clock.Now(), WBVersion: "0.211.0"}); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("RecordHeartbeat missing machine: %v", err)
	}
	if _, err := svc.GetMachineSelf(ctx, auth); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("GetMachineSelf missing machine: %v", err)
	}
}

func TestGrantAndCredentialEdgeCases(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, db, clock, spaces := newTestService(t)
	const mid = "c123456789abcdef0123456789abcdef"

	// Unknown device_code polls expired_token.
	if resp, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: "unknown_device_code"}); err != nil || resp.Error != cockpit.GrantExpired {
		t.Fatalf("unknown token: resp=%+v err=%v", resp, err)
	}

	// GetGrantForApproval with bad code, missing code, and module record override.
	if _, err := svc.GetGrantForApproval(ctx, "u1", "BAD!"); !errors.Is(err, facade4cockpit.ErrUnknownCode) {
		t.Fatalf("bad code err=%v", err)
	}
	if _, err := svc.GetGrantForApproval(ctx, "u1", "ZZZZ-ZZZZ"); !errors.Is(err, facade4cockpit.ErrUnknownCode) {
		t.Fatalf("missing code err=%v", err)
	}
	// Seed space module override on team_alpha with summary requested level and empty space summary RequestedLevel.
	spaces.spaces["u1"][0].RequestedLevel = ""
	_ = db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		mod := dbo4cockpit.DefaultSpaceModule(coretypes.SpaceTypeTeam, clock.Now())
		mod.RequestedLevel = cockpit.ShareSummary
		mod.RequireShareConfirmation = true
		return dal4cockpit.SetSpaceModule(txCtx, tx, "team_alpha", mod)
	})
	started, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
	view, err := svc.GetGrantForApproval(ctx, "u1", started.UserCode)
	if err != nil || view.EligibleSpaces[0].PreselectedLevel != cockpit.ShareSummary || !view.EligibleSpaces[0].RequireShareConfirmation {
		t.Fatalf("module override view=%+v err=%v", view, err)
	}

	// DecideGrant deny on unknown code returns ErrUnknownCode.
	if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: "ZZZZ-ZZZZ", Approve: false}); !errors.Is(err, facade4cockpit.ErrUnknownCode) {
		t.Fatalf("deny unknown err=%v", err)
	}

	// Empty personal space ID refused on approve.
	emptySpaces := &fakeSpaces{
		personal: map[string]string{},
		spaces:   map[string][]facade4cockpit.SpaceSummary{},
	}
	svcEmptyPersonal, _, _, _ := newTestService(t, func(c *facade4cockpit.Config) {
		c.Spaces = emptyPersonalSpaces{emptySpaces}
	})
	sEmpty, _ := svcEmptyPersonal.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
	if _, err := svcEmptyPersonal.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: sEmpty.UserCode, Approve: true}); !errors.Is(err, facade4cockpit.ErrInvalidSpace) {
		t.Fatalf("empty personal space err=%v", err)
	}

	// Approve grant, let it expire past pickup deadline + 24h without pickup -> lazy delete + expired_token.
	if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: started.UserCode, Approve: true}); err != nil {
		t.Fatalf("DecideGrant approve: %v", err)
	}
	clock.Advance(25*time.Hour + time.Duration(cockpit.MaxGrantSeconds)*time.Second)
	if resp, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: started.DeviceCode}); err != nil || resp.Error != cockpit.GrantExpired {
		t.Fatalf("expired approved lazy delete: resp=%+v err=%v", resp, err)
	}
	if _, found, _ := dal4cockpit.GetGrant(ctx, db, facade4cockpit.Digest(testPepper(), started.DeviceCode)); found {
		t.Fatal("expired approved grant should be lazily deleted after 24h")
	}

	// Consumed grant lazy delete after 24h.
	sCons, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
	_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: sCons.UserCode, Approve: true})
	tokCons, _ := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: sCons.DeviceCode})
	clock.Advance(25 * time.Hour)
	if resp, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: sCons.DeviceCode}); err != nil || resp.Error != cockpit.GrantExpired {
		t.Fatalf("consumed lazy delete: resp=%+v err=%v", resp, err)
	}
	if _, found, _ := dal4cockpit.GetGrant(ctx, db, facade4cockpit.Digest(testPepper(), sCons.DeviceCode)); found {
		t.Fatal("consumed grant should be lazily deleted after 24h")
	}

	// AuthenticateMachineForDelete rejects unknown, reconnect-rotated, and account-disabled credentials.
	if _, _, err := svc.AuthenticateMachineForDelete(ctx, "scc_unknown"); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("unknown delete cred err=%v", err)
	}
	_, _ = svc.RevokeOwnerCredentials(ctx, "u1")
	if _, _, err := svc.AuthenticateMachineForDelete(ctx, tokCons.Credential); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("account-disabled delete cred err=%v", err)
	}
	// Second RevokeOwnerCredentials skips already-revoked cred.
	if n, err := svc.RevokeOwnerCredentials(ctx, "u1"); err != nil || n != 0 {
		t.Fatalf("second RevokeOwnerCredentials: n=%d err=%v", n, err)
	}

	// Expired pending grant lazy delete on poll after 24h.
	sPend, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
	clock.Advance(25 * time.Hour)
	if resp, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: sPend.DeviceCode}); err != nil || resp.Error != cockpit.GrantExpired {
		t.Fatalf("pending 24h lazy delete: resp=%+v err=%v", resp, err)
	}
	if _, found, _ := dal4cockpit.GetGrant(ctx, db, facade4cockpit.Digest(testPepper(), sPend.DeviceCode)); found {
		t.Fatal("expired pending grant should be lazily deleted after 24h")
	}

	// Reconnect when an existing share was revoked skips it; re-sharing into a space records previous level.
	sR1, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
	_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
		UserCode: sR1.UserCode, Approve: true,
		Shares: []facade4cockpit.DecideShare{{SpaceID: "team_alpha", Level: cockpit.ShareFull}, {SpaceID: "corp_beta", Level: cockpit.ShareSummary}},
	})
	mk := dal4cockpit.OwnerScopedMachineKey("u1", mid)
	_ = db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		sh, _, _ := dal4cockpit.GetShare(txCtx, tx, "corp_beta", mk)
		sh.State = dbo4cockpit.ShareStateRevoked
		return dal4cockpit.SetShare(txCtx, tx, sh)
	})
	sR2, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
	resR2, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
		UserCode: sR2.UserCode, Approve: true,
		Shares: []facade4cockpit.DecideShare{{SpaceID: "team_alpha", Level: cockpit.ShareSummary}},
	})
	if err != nil || len(resR2.Shares) != 1 || resR2.Shares[0].SpaceID != "team_alpha" {
		t.Fatalf("reconnect with revoked share: res=%+v err=%v", resR2, err)
	}

	// Delete machine whose record is already gone revokes active credential and returns ErrNotFound.
	sGone, _ := svc.ConnectStart(ctx, startReq("d123456789abcdef0123456789abcdef", cockpit.LevelFull, ""))
	_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: sGone.UserCode, Approve: true})
	tokGone, _ := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: sGone.DeviceCode})
	authGone, _ := svc.AuthenticateMachine(ctx, tokGone.Credential, cockpit.ScopeMachineReadSelf)
	_ = db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		return dal4cockpit.DeleteMachine(txCtx, tx, "personal_u1", authGone.MachineKeyID)
	})
	if err := svc.DisconnectMachine(ctx, authGone); !errors.Is(err, facade4cockpit.ErrNotFound) {
		t.Fatalf("DisconnectMachine missing machine: %v", err)
	}
	if _, err := svc.AuthenticateMachine(ctx, tokGone.Credential, cockpit.ScopeMachineReadSelf); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("credential should be revoked after missing-machine disconnect: %v", err)
	}
}

type emptyPersonalSpaces struct{ *fakeSpaces }

func (emptyPersonalSpaces) EnsurePersonalSpace(context.Context, string) (string, error) {
	return "", nil
}

func TestAccountStatusErrorAndRandFailure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	acctErr := errors.New("accounts unavailable")
	acct := &fakeAccounts{inactive: map[string]bool{}}
	svc, _, clock, _ := newTestService(t, func(c *facade4cockpit.Config) {
		c.Accounts = acct
	})
	const mid = "e123456789abcdef0123456789abcdef"
	s, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
	_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: s.UserCode, Approve: true})
	// Transient account error at pickup aborts cleanly without consuming the grant.
	acct.err = acctErr
	if _, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: s.DeviceCode}); !errors.Is(err, acctErr) {
		t.Fatalf("expected acctErr at pickup, got %v", err)
	}
	acct.err = nil
	tok, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: s.DeviceCode})
	if err != nil || tok.Error != "" {
		t.Fatalf("pickup after transient account error should succeed: resp=%+v err=%v", tok, err)
	}
	// Advance past the 10-minute account-status cache TTL before injecting acctErr.
	clock.Advance(11 * time.Minute)
	acct.err = acctErr
	if _, err := svc.AuthenticateMachine(ctx, tok.Credential, cockpit.ScopeMachineReadSelf); !errors.Is(err, acctErr) {
		t.Fatalf("expected acctErr, got %v", err)
	}
	if _, _, err := svc.AuthenticateMachineForDelete(ctx, tok.Credential); !errors.Is(err, acctErr) {
		t.Fatalf("expected acctErr on delete, got %v", err)
	}

	// Rand failure on ConnectStart, ConnectToken, DecideGrant (audit event ID generation).
	svcBadRand, badRandDB, _, _ := newTestService(t, func(c *facade4cockpit.Config) { c.Rand = errReader{} })
	if _, err := svcBadRand.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, "")); err == nil {
		t.Fatal("expected rand error on ConnectStart")
	}
	if _, err := svcBadRand.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: "valid_code"}); err == nil {
		t.Fatal("expected rand error on ConnectToken")
	}
	// Seed a pending grant on badRandDB so DecideGrant reaches audit ID generation and fails on rand.
	svcSeedForBadRand, _, _, _ := newTestService(t, func(c *facade4cockpit.Config) { c.DB = badRandDB })
	seededGrant, _ := svcSeedForBadRand.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
	if _, err := svcBadRand.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: seededGrant.UserCode, Approve: true}); err == nil {
		t.Fatal("expected rand error on DecideGrant")
	}
	// Rand fails only on UserCode (after 32 bytes for DeviceCode).
	svcShortRand, _, _, _ := newTestService(t, func(c *facade4cockpit.Config) { c.Rand = bytes.NewReader(make([]byte, 32)) })
	if _, err := svcShortRand.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, "")); err == nil {
		t.Fatal("expected user code rand error on ConnectStart")
	}

	// Sub-second window retry clamps to 1s in TokenBucketLimiter.
	clk := newFakeClock(time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC))
	lim := facade4cockpit.NewTokenBucketLimiter(clk)
	for range 4 {
		_, _, _ = lim.Allow(ctx, facade4cockpit.LimitHeartbeat, "c1")
	}
	clk.Advance(59*time.Second + 700*time.Millisecond)
	ok, retry, err := lim.Allow(ctx, facade4cockpit.LimitHeartbeat, "c1")
	if err != nil || ok || retry != time.Second {
		t.Fatalf("sub-second clamp: ok=%v retry=%v err=%v", ok, retry, err)
	}
}

// faultDB wraps dal.DB and injects a storage error on the Nth database operation
// (1-indexed) to verify every operation aborts cleanly without partial commits.
type faultDB struct {
	dal.DB
	mu     sync.Mutex
	failAt int
	count  int
	err    error
}

func (f *faultDB) nextErr() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.count++
	if f.failAt > 0 && f.count == f.failAt {
		return f.err
	}
	return nil
}

func (f *faultDB) Get(ctx context.Context, rec record.Record) error {
	if err := f.nextErr(); err != nil {
		return err
	}
	return f.DB.Get(ctx, rec)
}

func (f *faultDB) ExecuteQueryToRecordsReader(ctx context.Context, query dal.Query) (dal.RecordsReader, error) {
	if err := f.nextErr(); err != nil {
		return nil, err
	}
	return f.DB.ExecuteQueryToRecordsReader(ctx, query)
}

func (f *faultDB) RunReadonlyTransaction(ctx context.Context, fn dal.ROTxWorker, opts ...dal.TransactionOption) error {
	return f.DB.RunReadonlyTransaction(ctx, func(txCtx context.Context, tx dal.ReadTransaction) error {
		return fn(txCtx, &faultROTx{ReadTransaction: tx, parent: f})
	}, opts...)
}

func (f *faultDB) RunReadwriteTransaction(ctx context.Context, fn dal.RWTxWorker, opts ...dal.TransactionOption) error {
	return f.DB.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		return fn(txCtx, &faultRWTx{ReadwriteTransaction: tx, parent: f})
	}, opts...)
}

type faultROTx struct {
	dal.ReadTransaction
	parent *faultDB
}

func (tx *faultROTx) Get(ctx context.Context, rec record.Record) error {
	if err := tx.parent.nextErr(); err != nil {
		return err
	}
	return tx.ReadTransaction.Get(ctx, rec)
}

func (tx *faultROTx) ExecuteQueryToRecordsReader(ctx context.Context, query dal.Query) (dal.RecordsReader, error) {
	if err := tx.parent.nextErr(); err != nil {
		return nil, err
	}
	return tx.ReadTransaction.ExecuteQueryToRecordsReader(ctx, query)
}

type faultRWTx struct {
	dal.ReadwriteTransaction
	parent *faultDB
}

func (tx *faultRWTx) Get(ctx context.Context, rec record.Record) error {
	if err := tx.parent.nextErr(); err != nil {
		return err
	}
	return tx.ReadwriteTransaction.Get(ctx, rec)
}

func (tx *faultRWTx) Set(ctx context.Context, rec record.Record) error {
	if err := tx.parent.nextErr(); err != nil {
		return err
	}
	return tx.ReadwriteTransaction.Set(ctx, rec)
}

func (tx *faultRWTx) Delete(ctx context.Context, key *record.Key) error {
	if err := tx.parent.nextErr(); err != nil {
		return err
	}
	return tx.ReadwriteTransaction.Delete(ctx, key)
}

func (tx *faultRWTx) DeleteMulti(ctx context.Context, keys []*record.Key) error {
	if err := tx.parent.nextErr(); err != nil {
		return err
	}
	return tx.ReadwriteTransaction.DeleteMulti(ctx, keys)
}

func (tx *faultRWTx) ExecuteQueryToRecordsReader(ctx context.Context, query dal.Query) (dal.RecordsReader, error) {
	if err := tx.parent.nextErr(); err != nil {
		return nil, err
	}
	return tx.ReadwriteTransaction.ExecuteQueryToRecordsReader(ctx, query)
}

func TestStorageErrorPropagationAcrossTransactions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	boom := errors.New("storage unavailable")
	const mid = "f123456789abcdef0123456789abcdef"

	// Helper to run an operation with fault injected at step 1..maxSteps until it succeeds,
	// asserting every earlier step propagates boom cleanly.
	exerciseFaults := func(name string, maxSteps int, setup func() (dal.DB, *fakeClock, func(svc *facade4cockpit.Service) error)) {
		t.Helper()
		for step := 1; step <= maxSteps; step++ {
			baseDB, clk, run := setup()
			fdb := &faultDB{DB: baseDB, failAt: step, err: boom}
			svc, _, _, _ := newTestService(t, func(c *facade4cockpit.Config) {
				c.DB = fdb
				c.Clock = clk
			})
			err := run(svc)
			if err == nil {
				break
			}
			if !errors.Is(err, boom) {
				t.Fatalf("%s step %d: expected boom, got %v", name, step, err)
			}
		}
	}

	exerciseFaults("ConnectStart", 3, func() (dal.DB, *fakeClock, func(*facade4cockpit.Service) error) {
		clk := newFakeClock(time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC))
		return dalgo2memory.New(dalgo2memory.FirestoreProfile()), clk, func(s *facade4cockpit.Service) error {
			_, err := s.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
			return err
		}
	})

	exerciseFaults("GetGrantForApproval", 5, func() (dal.DB, *fakeClock, func(*facade4cockpit.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		return db, clk, func(s *facade4cockpit.Service) error {
			_, err := s.GetGrantForApproval(ctx, "u1", st.UserCode)
			return err
		}
	})

	exerciseFaults("DecideGrantDeny", 5, func() (dal.DB, *fakeClock, func(*facade4cockpit.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		return db, clk, func(s *facade4cockpit.Service) error {
			_, err := s.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: st.UserCode, Approve: false})
			return err
		}
	})

	exerciseFaults("DecideGrantApproveAndReconnect", 25, func() (dal.DB, *fakeClock, func(*facade4cockpit.Service) error) {
		svc, db, clk, _ := newTestService(t)
		// Initial connect at full with team_alpha share.
		s1, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
			UserCode: s1.UserCode, Approve: true,
			Shares: []facade4cockpit.DecideShare{{SpaceID: "team_alpha", Level: cockpit.ShareFull}},
		})
		_, _ = svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: s1.DeviceCode})
		// Second connect at lowered repositories level + new corp_beta share.
		s2, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelRepositories, ""))
		return db, clk, func(s *facade4cockpit.Service) error {
			_, err := s.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
				UserCode: s2.UserCode, Approve: true,
				Shares: []facade4cockpit.DecideShare{{SpaceID: "corp_beta", Level: cockpit.ShareRepositories}},
			})
			return err
		}
	})

	exerciseFaults("DecideGrantInitialApprove", 15, func() (dal.DB, *fakeClock, func(*facade4cockpit.Service) error) {
		svc, db, clk, _ := newTestService(t)
		s1, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		return db, clk, func(s *facade4cockpit.Service) error {
			_, err := s.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
				UserCode: s1.UserCode, Approve: true,
				Shares: []facade4cockpit.DecideShare{{SpaceID: "team_alpha", Level: cockpit.ShareFull}},
			})
			return err
		}
	})

	exerciseFaults("ConnectTokenApproved", 12, func() (dal.DB, *fakeClock, func(*facade4cockpit.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: st.UserCode, Approve: true})
		return db, clk, func(s *facade4cockpit.Service) error {
			_, err := s.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: st.DeviceCode})
			return err
		}
	})

	exerciseFaults("ConnectTokenPendingAndSlowDown", 6, func() (dal.DB, *fakeClock, func(*facade4cockpit.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		_, _ = svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: st.DeviceCode})
		return db, clk, func(s *facade4cockpit.Service) error {
			_, err := s.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: st.DeviceCode})
			return err
		}
	})

	exerciseFaults("ConnectTokenPendingFirstPoll", 5, func() (dal.DB, *fakeClock, func(*facade4cockpit.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		return db, clk, func(s *facade4cockpit.Service) error {
			_, err := s.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: st.DeviceCode})
			return err
		}
	})

	exerciseFaults("ConnectTokenLazyDeletes", 5, func() (dal.DB, *fakeClock, func(*facade4cockpit.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: st.UserCode, Approve: true})
		_, _ = svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: st.DeviceCode})
		clk.Advance(25 * time.Hour)
		return db, clk, func(s *facade4cockpit.Service) error {
			_, err := s.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: st.DeviceCode})
			return err
		}
	})

	exerciseFaults("CleanupExpiredGrants", 5, func() (dal.DB, *fakeClock, func(*facade4cockpit.Service) error) {
		svc, db, clk, _ := newTestService(t)
		_, _ = svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		clk.Advance(25 * time.Hour)
		return db, clk, func(s *facade4cockpit.Service) error {
			_, err := s.CleanupExpiredGrants(ctx)
			return err
		}
	})

	exerciseFaults("ConnectTokenLapsedApproved", 5, func() (dal.DB, *fakeClock, func(*facade4cockpit.Service) error) {
		svc, db, clk, _ := newTestService(t)
		sApp, _ := svc.ConnectStart(ctx, startReq("b23456789abcdef0123456789abcdef0", cockpit.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: sApp.UserCode, Approve: true})
		clk.Advance(25*time.Hour + time.Duration(cockpit.MaxGrantSeconds)*time.Second)
		return db, clk, func(s *facade4cockpit.Service) error {
			_, err := s.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: sApp.DeviceCode})
			return err
		}
	})

	exerciseFaults("AuthenticateAndRevokeOwner", 6, func() (dal.DB, *fakeClock, func(*facade4cockpit.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: st.UserCode, Approve: true})
		tok, _ := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: st.DeviceCode})
		return db, clk, func(s *facade4cockpit.Service) error {
			_, err := s.AuthenticateMachine(ctx, tok.Credential, cockpit.ScopeMachineReadSelf)
			return err
		}
	})

	exerciseFaults("AuthenticateForDelete", 3, func() (dal.DB, *fakeClock, func(*facade4cockpit.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: st.UserCode, Approve: true})
		tok, _ := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: st.DeviceCode})
		return db, clk, func(s *facade4cockpit.Service) error {
			_, _, err := s.AuthenticateMachineForDelete(ctx, tok.Credential)
			return err
		}
	})

	exerciseFaults("RevokeOwnerCredentials", 6, func() (dal.DB, *fakeClock, func(*facade4cockpit.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: st.UserCode, Approve: true})
		_, _ = svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: st.DeviceCode})
		return db, clk, func(s *facade4cockpit.Service) error {
			_, err := s.RevokeOwnerCredentials(ctx, "u1")
			return err
		}
	})

	exerciseFaults("PublishSnapshotAndHeartbeatAndSelfAndDisconnectAndPrune", 15, func() (dal.DB, *fakeClock, func(*facade4cockpit.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
			UserCode: st.UserCode, Approve: true,
			Shares: []facade4cockpit.DecideShare{{SpaceID: "team_alpha", Level: cockpit.ShareFull}},
		})
		tok, _ := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: st.DeviceCode})
		auth, _ := svc.AuthenticateMachine(ctx, tok.Credential, cockpit.ScopeSnapshotPublish)
		_, _ = svc.PublishSnapshot(ctx, auth, cockpit.SnapshotRequest{
			SchemaVersion: 1, Detail: cockpit.LevelFull, ObservedAt: clk.Now(), Hash: testHash("s0"), Envelope: json.RawMessage(`{"fleet":{}}`),
		})
		return db, clk, func(s *facade4cockpit.Service) error {
			return s.DisconnectMachine(ctx, auth)
		}
	})

	exerciseFaults("PublishSnapshot", 8, func() (dal.DB, *fakeClock, func(*facade4cockpit.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: st.UserCode, Approve: true})
		tok, _ := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: st.DeviceCode})
		auth, _ := svc.AuthenticateMachine(ctx, tok.Credential, cockpit.ScopeSnapshotPublish)
		return db, clk, func(s *facade4cockpit.Service) error {
			_, err := s.PublishSnapshot(ctx, auth, cockpit.SnapshotRequest{
				SchemaVersion: 1, Detail: cockpit.LevelFull, ObservedAt: clk.Now(), Hash: testHash("s1"), Envelope: json.RawMessage(`{"fleet":{}}`),
			})
			return err
		}
	})

	exerciseFaults("RecordHeartbeat", 4, func() (dal.DB, *fakeClock, func(*facade4cockpit.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: st.UserCode, Approve: true})
		tok, _ := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: st.DeviceCode})
		auth, _ := svc.AuthenticateMachine(ctx, tok.Credential, cockpit.ScopeHeartbeatWrite)
		return db, clk, func(s *facade4cockpit.Service) error {
			return s.RecordHeartbeat(ctx, auth, cockpit.HeartbeatRequest{SchemaVersion: 1, ObservedAt: clk.Now(), WBVersion: "0.211.0"})
		}
	})

	exerciseFaults("GetMachineSelf", 5, func() (dal.DB, *fakeClock, func(*facade4cockpit.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
			UserCode: st.UserCode, Approve: true,
			Shares: []facade4cockpit.DecideShare{{SpaceID: "team_alpha", Level: cockpit.ShareFull}},
		})
		tok, _ := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: st.DeviceCode})
		auth, _ := svc.AuthenticateMachine(ctx, tok.Credential, cockpit.ScopeMachineReadSelf)
		return db, clk, func(s *facade4cockpit.Service) error {
			_, err := s.GetMachineSelf(ctx, auth)
			return err
		}
	})

	exerciseFaults("PruneSnapshotHistory", 10, func() (dal.DB, *fakeClock, func(*facade4cockpit.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
			UserCode: st.UserCode, Approve: true,
			Shares: []facade4cockpit.DecideShare{{SpaceID: "team_alpha", Level: cockpit.ShareFull}},
		})
		tok, _ := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: st.DeviceCode})
		auth, _ := svc.AuthenticateMachine(ctx, tok.Credential, cockpit.ScopeSnapshotPublish)
		_, _ = svc.PublishSnapshot(ctx, auth, cockpit.SnapshotRequest{
			SchemaVersion: 1, Detail: cockpit.LevelFull, ObservedAt: clk.Now(), Hash: testHash("old"), Envelope: json.RawMessage(`{"fleet":{}}`),
		})
		clk.Advance(40 * 24 * time.Hour)
		return db, clk, func(s *facade4cockpit.Service) error {
			_, err := s.PruneSnapshotHistory(ctx, "u1", "personal_u1", mid)
			return err
		}
	})
}

// Item B: Approval writes no credential and does not revoke the old credential on reconnect;
// the first /connect/token pickup mints and rotates in one transaction, and an unpicked-up
// approved grant leaves no orphan credential and keeps the old credential valid.
func TestApprovalWritesNoCredentialAndRotationHappensAtPickup(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, db, clock, _ := newTestService(t)
	const mid = "123456789abcdef0123456789abcdef0"
	mk := dal4cockpit.OwnerScopedMachineKey("u1", mid)

	// 1. First approval writes machine & grant, writes ZERO credentials, and stays consumable
	// past initial ExpiresAt until DecidedAt + MaxGrantSeconds.
	s1, err := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
	if err != nil {
		t.Fatalf("ConnectStart 1: %v", err)
	}
	clock.Advance(time.Duration(cockpit.MaxGrantSeconds-5) * time.Second)
	if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: s1.UserCode, Approve: true}); err != nil {
		t.Fatalf("DecideGrant 1: %v", err)
	}
	if creds, err := dal4cockpit.ListCredentialsByOwner(ctx, db, "u1"); err != nil || len(creds) != 0 {
		t.Fatalf("approval must write NO credential record: got %d err=%v", len(creds), err)
	}
	mBefore, found, err := dal4cockpit.GetMachine(ctx, db, "personal_u1", mk)
	if err != nil || !found || mBefore.CredentialDigest != "" {
		t.Fatalf("machine before first pickup should have empty CredentialDigest: m=%+v found=%v err=%v", mBefore, found, err)
	}

	// Pickup 15s later (10s past original ExpiresAt, within DecidedAt + MaxGrantSeconds).
	clock.Advance(15 * time.Second)
	tok1, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: s1.DeviceCode})
	if err != nil || tok1.Error != "" || tok1.Credential == "" {
		t.Fatalf("approved grant should stay consumable until DecidedAt+MaxGrantSeconds: resp=%+v err=%v", tok1, err)
	}
	if tokAgain, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: s1.DeviceCode}); err != nil || tokAgain.Error != cockpit.GrantExpired {
		t.Fatalf("second poll must return expired_token: resp=%+v err=%v", tokAgain, err)
	}

	// 2. Reconnect approved but NEVER picked up: old credential stays valid and no orphan credential exists!
	s2, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelRepositories, ""))
	if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: s2.UserCode, Approve: true}); err != nil {
		t.Fatalf("DecideGrant reconnect (unconsumed): %v", err)
	}
	if creds, err := dal4cockpit.ListCredentialsByOwner(ctx, db, "u1"); err != nil || len(creds) != 1 {
		t.Fatalf("reconnect approval must not create a second credential before pickup: got %d err=%v", len(creds), err)
	}
	if _, err := svc.AuthenticateMachine(ctx, tok1.Credential, cockpit.ScopeMachineReadSelf); err != nil {
		t.Fatalf("old credential must keep working before pickup: %v", err)
	}
	clock.Advance(time.Duration(cockpit.MaxGrantSeconds)*time.Second + time.Second)
	if resp2, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: s2.DeviceCode}); err != nil || resp2.Error != cockpit.GrantExpired {
		t.Fatalf("lapsed reconnect poll expected expired_token, got %+v err=%v", resp2, err)
	}
	if _, err := svc.AuthenticateMachine(ctx, tok1.Credential, cockpit.ScopeMachineReadSelf); err != nil {
		t.Fatalf("old credential must STILL work after unconsumed reconnect lapses: %v", err)
	}

	// 3. Reconnect approved AND picked up: atomically mints new credential and revokes old one!
	s3, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelRepositories, ""))
	if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: s3.UserCode, Approve: true}); err != nil {
		t.Fatalf("DecideGrant reconnect 3: %v", err)
	}
	tok3, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: s3.DeviceCode})
	if err != nil || tok3.Error != "" || tok3.Credential == "" {
		t.Fatalf("ConnectToken reconnect 3: resp=%+v err=%v", tok3, err)
	}
	if _, err := svc.AuthenticateMachine(ctx, tok1.Credential, cockpit.ScopeMachineReadSelf); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("old credential must be revoked after pickup, got %v", err)
	}
	if _, err := svc.AuthenticateMachine(ctx, tok3.Credential, cockpit.ScopeMachineReadSelf); err != nil {
		t.Fatalf("new credential must be valid after pickup: %v", err)
	}
}

// Fix #3: TokenBucketLimiter evicts idle full buckets and caps total entries.
func TestTokenBucketLimiterEvictsIdleEntriesAndEnforcesCap(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	clock := newFakeClock(time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC))

	// Idle eviction test.
	lim := facade4cockpit.NewTokenBucketLimiterWithCap(clock, 10)
	for i := range 5 {
		if ok, _, err := lim.Allow(ctx, facade4cockpit.LimitHeartbeat, "hb-"+string(rune('a'+i))); err != nil || !ok {
			t.Fatalf("Allow %d failed: ok=%v err=%v", i, ok, err)
		}
	}
	if lim.Len() != 5 {
		t.Fatalf("Len=%d want 5", lim.Len())
	}
	// Advance beyond heartbeat window/refill period (1 minute) so all 5 buckets are full & idle.
	clock.Advance(2 * time.Minute)
	if ok, _, err := lim.Allow(ctx, facade4cockpit.LimitHeartbeat, "fresh"); err != nil || !ok {
		t.Fatalf("fresh Allow failed: ok=%v err=%v", ok, err)
	}
	if lim.Len() != 1 {
		t.Fatalf("idle buckets should have been evicted: Len=%d want 1", lim.Len())
	}

	// Cap enforcement test (even when buckets are active and non-idle).
	capped := facade4cockpit.NewTokenBucketLimiterWithCap(clock, 5)
	for i := range 20 {
		clock.Advance(time.Second) // stay within 1h window so none are idle
		if ok, _, err := capped.Allow(ctx, facade4cockpit.LimitConnectStart, "ip-"+string(rune('a'+i))); err != nil || !ok {
			t.Fatalf("capped Allow %d failed: ok=%v err=%v", i, ok, err)
		}
		if capped.Len() > 5 {
			t.Fatalf("limiter exceeded cap: Len=%d > 5", capped.Len())
		}
	}
	if capped.Len() != 5 {
		t.Fatalf("expected Len==5 at cap, got %d", capped.Len())
	}

	// Non-positive cap falls back to default (100k).
	if def := facade4cockpit.NewTokenBucketLimiterWithCap(clock, 0); def == nil {
		t.Fatal("expected non-nil limiter for cap=0")
	}

	// Approval user (30/hr) and IP (60/hr) buckets enforce their quotas directly.
	appLim := facade4cockpit.NewTokenBucketLimiter(clock)
	for range 30 {
		if ok, _, err := appLim.Allow(ctx, facade4cockpit.LimitApprovalUser, "u1"); err != nil || !ok {
			t.Fatalf("approval user allow failed: ok=%v err=%v", ok, err)
		}
	}
	if ok, retry, err := appLim.Allow(ctx, facade4cockpit.LimitApprovalUser, "u1"); err != nil || ok || retry <= 0 {
		t.Fatalf("31st approval user call should deny: ok=%v retry=%v err=%v", ok, retry, err)
	}
	for range 60 {
		if ok, _, err := appLim.Allow(ctx, facade4cockpit.LimitApprovalIP, "192.0.2.1"); err != nil || !ok {
			t.Fatalf("approval ip allow failed: ok=%v err=%v", ok, err)
		}
	}
	if ok, retry, err := appLim.Allow(ctx, facade4cockpit.LimitApprovalIP, "192.0.2.1"); err != nil || ok || retry <= 0 {
		t.Fatalf("61st approval ip call should deny: ok=%v retry=%v err=%v", ok, retry, err)
	}

	// Incompressible envelope > 900 KiB compressed returns ErrPayloadTooLarge before DB write.
	// The blob is the Base64 of 1 MiB from a fixed-seed ChaCha8 stream: about
	// 1.4 MB gzipped, far over the cap on every run. (Random 710 KiB landed
	// within a few KiB of the cap, and one draw compressed to 920733 bytes,
	// under it.)
	svc, _, _, _ := newTestService(t)
	s, _ := svc.ConnectStart(ctx, startReq("723456789abcdef0123456789abcdef0", cockpit.LevelFull, ""))
	_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: s.UserCode, Approve: true})
	tok, _ := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: s.DeviceCode})
	auth, _ := svc.AuthenticateMachine(ctx, tok.Credential, cockpit.ScopeSnapshotPublish)
	rawRand := make([]byte, 1<<20)
	_, _ = rand.NewChaCha8([32]byte{}).Read(rawRand)
	bigEnv := json.RawMessage(`{"blob":"` + base64.RawStdEncoding.EncodeToString(rawRand) + `"}`)
	if _, err := svc.PublishSnapshot(ctx, auth, cockpit.SnapshotRequest{
		SchemaVersion: 1, Detail: cockpit.LevelFull, ObservedAt: clock.Now(), Hash: testHash("big"), Envelope: bigEnv,
	}); !errors.Is(err, facade4cockpit.ErrPayloadTooLarge) {
		t.Fatalf("expected ErrPayloadTooLarge, got %v", err)
	}
}

type countingAccounts struct {
	mu       sync.Mutex
	calls    int
	inactive map[string]bool
}

func (c *countingAccounts) IsAccountActive(_ context.Context, userID string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	return !c.inactive[userID], nil
}

// Fix #4: AccountStatus checks on machine auth are cached for 10 minutes per owner,
// and snapshot history documents carry expire_at = accepted_at + maxDays.
func TestAccountStatusCachedTenMinutesAndSnapshotHistoryExpireAt(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	counter := &countingAccounts{inactive: map[string]bool{}}
	svc, db, clock, _ := newTestService(t, func(c *facade4cockpit.Config) {
		c.Accounts = counter
	})
	const mid = "523456789abcdef0123456789abcdef0"

	// Set team_alpha snapshot_history_days = 45.
	_ = db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		mod := dbo4cockpit.DefaultSpaceModule(coretypes.SpaceTypeTeam, clock.Now())
		mod.SnapshotHistoryDays = 45
		return dal4cockpit.SetSpaceModule(txCtx, tx, "team_alpha", mod)
	})

	s, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
	_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
		UserCode: s.UserCode, Approve: true,
		Shares: []facade4cockpit.DecideShare{{SpaceID: "team_alpha", Level: cockpit.ShareFull}},
	})
	tok, _ := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: s.DeviceCode})

	// First auth hits Accounts (calls=1).
	auth, err := svc.AuthenticateMachine(ctx, tok.Credential, cockpit.ScopeSnapshotPublish)
	if err != nil {
		t.Fatalf("auth 1: %v", err)
	}
	// Second auth 5 minutes later uses the 10-minute cache (calls still 1!).
	clock.Advance(5 * time.Minute)
	if _, err := svc.AuthenticateMachine(ctx, tok.Credential, cockpit.ScopeSnapshotPublish); err != nil {
		t.Fatalf("auth 2: %v", err)
	}
	if counter.calls != 1 {
		t.Fatalf("expected 1 Accounts lookup within 10m cache TTL, got %d", counter.calls)
	}
	// Disable account and advance past 10 minutes -> re-queries and returns ErrUnauthorized!
	counter.inactive["u1"] = true
	clock.Advance(6 * time.Minute)
	if _, err := svc.AuthenticateMachine(ctx, tok.Credential, cockpit.ScopeSnapshotPublish); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized after 10m cache expiry, got %v", err)
	}
	if counter.calls != 2 {
		t.Fatalf("expected 2 Accounts lookups after 10m cache expiry, got %d", counter.calls)
	}

	// Direct CachedAccountStatus constructor defaults, cap eviction & reuse in NewService.
	cached := facade4cockpit.NewCachedAccountStatus(counter, nil, 0)
	if _, err := facade4cockpit.NewService(facade4cockpit.Config{DB: db, Pepper: testPepper(), Accounts: cached}); err != nil {
		t.Fatalf("NewService with pre-wrapped CachedAccountStatus: %v", err)
	}
	capCache := facade4cockpit.NewCachedAccountStatusWithCap(counter, clock, time.Minute, 1)
	_, _ = capCache.IsAccountActive(ctx, "evict-u1")
	clock.Advance(2 * time.Minute)
	_, _ = capCache.IsAccountActive(ctx, "evict-u2")
	_ = facade4cockpit.NewCachedAccountStatusWithCap(counter, clock, time.Minute, 0)

	// Publish snapshot and verify snapshots/latest has zero ExpireAt while history/{id} has ExpireAt = now + 45d.
	counter.inactive["u1"] = false
	clock.Advance(11 * time.Minute)
	now := clock.Now()
	if _, err := svc.PublishSnapshot(ctx, auth, cockpit.SnapshotRequest{
		SchemaVersion: 1, Detail: cockpit.LevelFull, ObservedAt: now, Hash: testHash("ttl-snap"), Envelope: json.RawMessage(`{"fleet":{}}`),
	}); err != nil {
		t.Fatalf("PublishSnapshot: %v", err)
	}
	latest, found, err := dal4cockpit.GetLatestSnapshot(ctx, db, "personal_u1", auth.MachineKeyID)
	if err != nil || !found || !latest.ExpireAt.IsZero() {
		t.Fatalf("latest snapshot should have zero ExpireAt: snap=%+v found=%v err=%v", latest, found, err)
	}
	histKeys, err := dal4cockpit.ListSnapshotHistoryKeys(ctx, db, "personal_u1", auth.MachineKeyID)
	if err != nil || len(histKeys) != 1 {
		t.Fatalf("expected 1 history doc, got %d err=%v", len(histKeys), err)
	}
	var histDoc dbo4cockpit.SnapshotDbo
	if err := db.Get(ctx, record.NewRecordWithData(histKeys[0], &histDoc)); err != nil {
		t.Fatalf("read history doc: %v", err)
	}
	wantExpire := now.AddDate(0, 0, 45)
	if !histDoc.ExpireAt.Equal(wantExpire) {
		t.Fatalf("history expire_at=%v want %v", histDoc.ExpireAt, wantExpire)
	}
}

// Fix #6: Reconnect commits between authentication and machine-route transaction (delete/snapshot/heartbeat/self).
func TestDisconnectRefusedWhenReconnectCommitsAfterAuth(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, db, clock, _ := newTestService(t)
	const mid = "623456789abcdef0123456789abcdef0"

	// 1. Initial connect with share -> get cred1 and pre-authenticate auth1.
	s1, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
	_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
		UserCode: s1.UserCode, Approve: true,
		Shares: []facade4cockpit.DecideShare{{SpaceID: "team_alpha", Level: cockpit.ShareFull}},
	})
	tok1, _ := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: s1.DeviceCode})
	auth1, already, err := svc.AuthenticateMachineForDelete(ctx, tok1.Credential)
	if err != nil || already || auth1 == nil {
		t.Fatalf("pre-auth cred1: auth=%v already=%v err=%v", auth1, already, err)
	}

	// 2. Reconnect commits BEFORE auth1 enters the transaction!
	clock.Advance(time.Minute)
	s2, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
	_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: s2.UserCode, Approve: true})
	tok2, _ := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: s2.DeviceCode})

	// 3. Every machine operation using stale auth1 MUST fail with ErrUnauthorized and leave machine + cred2 intact!
	if err := svc.DisconnectMachine(ctx, auth1); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("DisconnectMachine with stale auth1 expected ErrUnauthorized, got %v", err)
	}
	if _, err := svc.PublishSnapshot(ctx, auth1, cockpit.SnapshotRequest{
		SchemaVersion: 1, Detail: cockpit.LevelFull, ObservedAt: clock.Now(), Hash: testHash("stale"), Envelope: json.RawMessage(`{"fleet":{}}`),
	}); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("PublishSnapshot with stale auth1 expected ErrUnauthorized, got %v", err)
	}
	if err := svc.RecordHeartbeat(ctx, auth1, cockpit.HeartbeatRequest{
		SchemaVersion: 1, ObservedAt: clock.Now(), WBVersion: "0.211.0",
	}); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("RecordHeartbeat with stale auth1 expected ErrUnauthorized, got %v", err)
	}
	if _, err := svc.GetMachineSelf(ctx, auth1); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("GetMachineSelf with stale auth1 expected ErrUnauthorized, got %v", err)
	}

	// 4. Verify machine, share, and new credential cred2 are completely untouched!
	auth2, err := svc.AuthenticateMachine(ctx, tok2.Credential, cockpit.ScopeMachineReadSelf)
	if err != nil {
		t.Fatalf("cred2 must still be valid: %v", err)
	}
	self, err := svc.GetMachineSelf(ctx, auth2)
	if err != nil || len(self.Shares) != 1 || self.Shares[0].SpaceID != "team_alpha" {
		t.Fatalf("machine and shares must remain intact: self=%+v err=%v", self, err)
	}
	if _, found, _ := dal4cockpit.GetMachine(ctx, db, "personal_u1", auth2.MachineKeyID); !found {
		t.Fatal("machine record must still exist")
	}

	// Nil auth check on PublishValidatedSnapshot.
	if _, err := svc.PublishValidatedSnapshot(ctx, nil, cockpit.SnapshotRequest{}); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("nil auth PublishValidatedSnapshot expected ErrUnauthorized, got %v", err)
	}
}

// Item D: O(1) LRU limiter evicts the least-recently-used key when at cap,
// preserving recently-used keys and their consumed quota.
func TestTokenBucketLimiterLRUEvictionPreservesRecentlyUsedKeys(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	clock := newFakeClock(time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC))
	lim := facade4cockpit.NewTokenBucketLimiterWithCap(clock, 3)

	// Exhaust k1's 4/min heartbeat quota, then insert k2 and k3.
	for range 4 {
		if ok, _, _ := lim.Allow(ctx, facade4cockpit.LimitHeartbeat, "k1"); !ok {
			t.Fatal("k1 initial allow should succeed")
		}
	}
	_, _, _ = lim.Allow(ctx, facade4cockpit.LimitHeartbeat, "k2")
	_, _, _ = lim.Allow(ctx, facade4cockpit.LimitHeartbeat, "k3")

	// Touch k1 (rate-limited, still moves k1 to MRU front): LRU order is now [k1, k3, k2].
	if ok, _, _ := lim.Allow(ctx, facade4cockpit.LimitHeartbeat, "k1"); ok {
		t.Fatal("k1 5th call should be denied")
	}
	// Inserting k4 must evict k2 (tail), NOT k1 (front).
	if ok, _, _ := lim.Allow(ctx, facade4cockpit.LimitHeartbeat, "k4"); !ok {
		t.Fatal("k4 allow should succeed")
	}
	if lim.Len() != 3 {
		t.Fatalf("Len=%d want 3", lim.Len())
	}
	// k1 must still remember it is rate-limited!
	if ok, _, _ := lim.Allow(ctx, facade4cockpit.LimitHeartbeat, "k1"); ok {
		t.Fatal("k1 should have been preserved at MRU front and still be rate-limited")
	}
}

type blockingAccounts struct {
	mu      sync.Mutex
	active  bool
	entered chan struct{}
	release chan struct{}
	calls   int
}

func (b *blockingAccounts) IsAccountActive(_ context.Context, _ string) (bool, error) {
	b.mu.Lock()
	b.calls++
	callNum := b.calls
	res := b.active
	b.mu.Unlock()
	if callNum == 1 {
		close(b.entered)
		<-b.release
	}
	return res, nil
}

// Item E: Generation counter prevents an in-flight lookup started before Invalidate
// from writing back a stale result; cap evicts the oldest entry even when every entry is fresh.
func TestAccountCacheRejectsStaleInFlightWriteAndEnforcesFreshCap(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	clock := newFakeClock(time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC))

	// 1. Stale in-flight write-back prevention.
	backend := &blockingAccounts{
		active:  true,
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	cache := facade4cockpit.NewCachedAccountStatusWithCap(backend, clock, 10*time.Minute, 10)

	done := make(chan bool, 1)
	go func() {
		active, err := cache.IsAccountActive(ctx, "u1")
		if err != nil {
			t.Errorf("in-flight IsAccountActive err=%v", err)
		}
		done <- active
	}()

	<-backend.entered
	// Account is disabled and invalidated while lookup 1 is still in flight!
	backend.mu.Lock()
	backend.active = false
	backend.mu.Unlock()
	cache.Invalidate("u1")
	close(backend.release)

	if first := <-done; !first {
		t.Fatalf("first in-flight call returned %v want true", first)
	}
	if cache.Len() != 0 {
		t.Fatalf("stale lookup must not write back to cache: Len=%d want 0", cache.Len())
	}
	// Next call must NOT see stale true; it queries backend and returns false!
	active, err := cache.IsAccountActive(ctx, "u1")
	if err != nil || active {
		t.Fatalf("post-invalidate lookup expected active=false, got active=%v err=%v", active, err)
	}

	// 2. Cap is strictly enforced even when every entry is still fresh (oldest evicted).
	counter := &countingAccounts{inactive: map[string]bool{}}
	freshCap := facade4cockpit.NewCachedAccountStatusWithCap(counter, clock, 10*time.Minute, 3)
	for _, uid := range []string{"a", "b", "c", "d", "e"} {
		if _, err := freshCap.IsAccountActive(ctx, uid); err != nil {
			t.Fatalf("IsAccountActive(%s): %v", uid, err)
		}
		if freshCap.Len() > 3 {
			t.Fatalf("cache exceeded fresh cap: Len=%d > 3", freshCap.Len())
		}
	}
	if freshCap.Len() != 3 {
		t.Fatalf("Len=%d want 3", freshCap.Len())
	}
	// Newest 3 ("c", "d", "e") must hit cache (0 additional calls); oldest "a" was evicted (1 call).
	callsBefore := counter.calls
	for _, uid := range []string{"c", "d", "e"} {
		_, _ = freshCap.IsAccountActive(ctx, uid)
	}
	if counter.calls != callsBefore {
		t.Fatalf("expected c, d, e to be cached, extra calls=%d", counter.calls-callsBefore)
	}
	_, _ = freshCap.IsAccountActive(ctx, "a")
	if counter.calls != callsBefore+1 {
		t.Fatalf("expected evicted oldest key 'a' to miss cache")
	}
	// Concurrent lookups for the same key without invalidation update the existing cache entry cleanly.
	b2 := &blockingAccounts{
		active:  true,
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	concCache := facade4cockpit.NewCachedAccountStatusWithCap(b2, clock, 10*time.Minute, 10)
	concDone := make(chan bool, 1)
	go func() {
		a, _ := concCache.IsAccountActive(ctx, "same-u")
		concDone <- a
	}()
	<-b2.entered
	// Second concurrent lookup finishes and writes "same-u" while first is still blocked.
	if a, err := concCache.IsAccountActive(ctx, "same-u"); err != nil || !a {
		t.Fatalf("second concurrent lookup: a=%v err=%v", a, err)
	}
	close(b2.release)
	if a := <-concDone; !a {
		t.Fatalf("first concurrent lookup returned %v", a)
	}
	freshCap.Invalidate("a")
}

type batchRecordingDB struct {
	dal.DB
	mu           sync.Mutex
	deleteCounts []int
}

func (b *batchRecordingDB) RunReadwriteTransaction(ctx context.Context, fn dal.RWTxWorker, opts ...dal.TransactionOption) error {
	return b.DB.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		return fn(txCtx, &batchRecordingTx{ReadwriteTransaction: tx, parent: b})
	}, opts...)
}

type batchRecordingTx struct {
	dal.ReadwriteTransaction
	parent *batchRecordingDB
}

func (tx *batchRecordingTx) DeleteMulti(ctx context.Context, keys []*record.Key) error {
	tx.parent.mu.Lock()
	tx.parent.deleteCounts = append(tx.parent.deleteCounts, len(keys))
	tx.parent.mu.Unlock()
	return tx.ReadwriteTransaction.DeleteMulti(ctx, keys)
}

// Item F: CleanupExpiredGrants and PruneSnapshotHistory batch deletes at most 400 per transaction.
func TestCleanupAndPruneBatchAtMost400WritesPerTransaction(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	rawDB := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	recDB := &batchRecordingDB{DB: rawDB}
	svc, _, clock, _ := newTestService(t, func(c *facade4cockpit.Config) {
		c.DB = recDB
	})
	const mid = "823456789abcdef0123456789abcdef0"
	const totalItems = 850
	now := clock.Now()

	// Seed 850 expired grants directly.
	for i := range totalItems {
		digest := facade4cockpit.Digest(testPepper(), "grant-"+string(rune(i/256))+string(rune(i%256))+testHash(string(rune(i))))
		err := rawDB.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
			return dal4cockpit.SetGrant(txCtx, tx, &dbo4cockpit.GrantDbo{
				DeviceCodeDigest: digest,
				UserCodeDigest:   digest,
				Machine:          cockpit.MachineRef{ID: mid, Name: "box"},
				WBVersion:        "0.211.0",
				OS:               "linux",
				Arch:             "amd64",
				Detail:           cockpit.LevelFull,
				State:            dbo4cockpit.GrantStateConsumed,
				StartedAt:        now.Add(-48 * time.Hour),
				ExpiresAt:        now.Add(-47 * time.Hour),
				IntervalSeconds:  5,
				DeleteAfter:      now.Add(-time.Hour),
			})
		})
		if err != nil {
			t.Fatalf("seed grant %d: %v", i, err)
		}
	}

	deleted, err := svc.CleanupExpiredGrants(ctx)
	if err != nil || deleted != totalItems {
		t.Fatalf("CleanupExpiredGrants: deleted=%d want %d err=%v", deleted, totalItems, err)
	}
	if len(recDB.deleteCounts) != 3 {
		t.Fatalf("expected 3 batched transactions (400+400+50), got %v", recDB.deleteCounts)
	}
	for _, n := range recDB.deleteCounts {
		if n > const4cockpit.MaxCleanupBatchSize {
			t.Fatalf("cleanup batch exceeded 400: %d", n)
		}
	}

	// Seed machine + 850 old snapshot history entries, then prune.
	recDB.deleteCounts = nil
	s, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
	_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: s.UserCode, Approve: true})
	_, _ = svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: s.DeviceCode})
	mk := dal4cockpit.OwnerScopedMachineKey("u1", mid)

	oldSnap := &dbo4cockpit.SnapshotDbo{
		SchemaVersion: 1,
		Detail:        cockpit.LevelFull,
		ObservedAt:    now.AddDate(0, 0, -40),
		AcceptedAt:    now.AddDate(0, 0, -40),
		ExpireAt:      now.AddDate(0, 0, -10),
		Hash:          testHash("old"),
		EnvelopeGzip:  []byte{0x1f, 0x8b, 0x08, 0x00},
	}
	for i := range totalItems {
		histID := "h_" + string(rune('a'+i/676)) + string(rune('a'+(i/26)%26)) + string(rune('a'+i%26))
		err := rawDB.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
			return dal4cockpit.SetSnapshotHistory(txCtx, tx, "personal_u1", mk, histID, oldSnap)
		})
		if err != nil {
			t.Fatalf("seed history %d: %v", i, err)
		}
	}

	pruned, err := svc.PruneSnapshotHistory(ctx, "u1", "personal_u1", mid)
	if err != nil || pruned != totalItems {
		t.Fatalf("PruneSnapshotHistory: pruned=%d want %d err=%v", pruned, totalItems, err)
	}
	if len(recDB.deleteCounts) != 3 {
		t.Fatalf("expected 3 batched prune transactions (400+400+50), got %v", recDB.deleteCounts)
	}
	for _, n := range recDB.deleteCounts {
		if n > const4cockpit.MaxCleanupBatchSize {
			t.Fatalf("prune batch exceeded 400: %d", n)
		}
	}
}

// Review round 3, item 1: Only the latest approval of a machine can be picked up;
// picking up a superseded grant consumes it and returns expired_token without
// minting a credential or revoking a newer credential.
func TestSupersededGrantPickupReturnsExpiredWithoutRevokingNewerCredential(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("approve A, approve B, pick up B then A leaves B valid", func(t *testing.T) {
		t.Parallel()
		svc, db, _, _ := newTestService(t)
		const mid = "a33456789abcdef0123456789abcdef0"
		mk := dal4cockpit.OwnerScopedMachineKey("u1", mid)

		sA, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: sA.UserCode, Approve: true}); err != nil {
			t.Fatalf("approve A: %v", err)
		}
		sB, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: sB.UserCode, Approve: true}); err != nil {
			t.Fatalf("approve B: %v", err)
		}

		tokB, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: sB.DeviceCode})
		if err != nil || tokB.Error != "" || tokB.Credential == "" {
			t.Fatalf("pickup B: resp=%+v err=%v", tokB, err)
		}
		// Successful pickup cleared pending_grant.
		m, _, _ := dal4cockpit.GetMachine(ctx, db, "personal_u1", mk)
		if m.PendingGrant != "" {
			t.Fatalf("pending_grant should be cleared after pickup, got %q", m.PendingGrant)
		}

		// Stale grant A gets expired_token, consumes A, mints nothing, and leaves B working.
		respA, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: sA.DeviceCode})
		if err != nil || respA.Error != cockpit.GrantExpired || respA.Credential != "" {
			t.Fatalf("stale pickup A expected expired_token, got %+v err=%v", respA, err)
		}
		gA, _, _ := dal4cockpit.GetGrant(ctx, db, facade4cockpit.Digest(testPepper(), sA.DeviceCode))
		if gA.State != dbo4cockpit.GrantStateConsumed {
			t.Fatalf("stale grant A should be consumed, got %q", gA.State)
		}
		if creds, _ := dal4cockpit.ListCredentialsByOwner(ctx, db, "u1"); len(creds) != 1 {
			t.Fatalf("stale pickup must not mint any credential, got %d", len(creds))
		}
		if _, err := svc.AuthenticateMachine(ctx, tokB.Credential, cockpit.ScopeMachineReadSelf); err != nil {
			t.Fatalf("B's credential must still work after stale pickup A: %v", err)
		}
	})

	t.Run("approve A, approve B, pick up A then B works", func(t *testing.T) {
		t.Parallel()
		svc, db, _, _ := newTestService(t)
		const mid = "b33456789abcdef0123456789abcdef0"

		sA, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: sA.UserCode, Approve: true})
		sB, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: sB.UserCode, Approve: true})

		respA, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: sA.DeviceCode})
		if err != nil || respA.Error != cockpit.GrantExpired || respA.Credential != "" {
			t.Fatalf("stale pickup A expected expired_token, got %+v err=%v", respA, err)
		}
		if creds, _ := dal4cockpit.ListCredentialsByOwner(ctx, db, "u1"); len(creds) != 0 {
			t.Fatalf("stale pickup A must mint nothing, got %d creds", len(creds))
		}

		// B can still be picked up and works.
		tokB, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: sB.DeviceCode})
		if err != nil || tokB.Error != "" || tokB.Credential == "" {
			t.Fatalf("pickup B after rejected A failed: resp=%+v err=%v", tokB, err)
		}
		if _, err := svc.AuthenticateMachine(ctx, tokB.Credential, cockpit.ScopeMachineReadSelf); err != nil {
			t.Fatalf("B's credential should work: %v", err)
		}
	})

	t.Run("approve A, disconnect, approve B, pick up A returns expired_token", func(t *testing.T) {
		t.Parallel()
		svc, db, _, _ := newTestService(t)
		const mid = "c33456789abcdef0123456789abcdef0"

		// Initial connect so we have a credential to disconnect with.
		s0, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: s0.UserCode, Approve: true})
		tok0, _ := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: s0.DeviceCode})
		auth0, _ := svc.AuthenticateMachine(ctx, tok0.Credential, cockpit.ScopeMachineReadSelf)

		// Approve A (reconnect), then disconnect machine, then approve B, then try picking up A.
		sA, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: sA.UserCode, Approve: true})
		if err := svc.DisconnectMachine(ctx, auth0); err != nil {
			t.Fatalf("DisconnectMachine: %v", err)
		}
		sB, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: sB.UserCode, Approve: true})

		respA, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: sA.DeviceCode})
		if err != nil || respA.Error != cockpit.GrantExpired || respA.Credential != "" {
			t.Fatalf("stale pickup A after disconnect+approve B expected expired_token, got %+v err=%v", respA, err)
		}
		// B can still be picked up and works.
		tokB, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: sB.DeviceCode})
		if err != nil || tokB.Error != "" || tokB.Credential == "" {
			t.Fatalf("pickup B failed: resp=%+v err=%v", tokB, err)
		}
		if _, err := svc.AuthenticateMachine(ctx, tokB.Credential, cockpit.ScopeMachineReadSelf); err != nil {
			t.Fatalf("B's credential should work: %v", err)
		}
		gA, _, _ := dal4cockpit.GetGrant(ctx, db, facade4cockpit.Digest(testPepper(), sA.DeviceCode))
		if gA.State != dbo4cockpit.GrantStateConsumed {
			t.Fatalf("grant A should be consumed, got %q", gA.State)
		}
	})
}

// Review round 3, item 2: Token pickup checks the owner's account status; if inactive,
// it consumes the grant and answers expired_token without minting a credential.
func TestTokenPickupRefusesInactiveOwnerAccountAndMintsNoCredential(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	acct := &fakeAccounts{inactive: map[string]bool{}}
	svc, db, _, _ := newTestService(t, func(c *facade4cockpit.Config) {
		c.Accounts = acct
	})
	const mid = "d33456789abcdef0123456789abcdef0"

	started, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
	if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{UserCode: started.UserCode, Approve: true}); err != nil {
		t.Fatalf("DecideGrant: %v", err)
	}

	// Owner's account is disabled/deleted before pickup.
	acct.inactive["u1"] = true
	resp, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || resp.Error != cockpit.GrantExpired || resp.Credential != "" {
		t.Fatalf("inactive owner pickup expected expired_token, got %+v err=%v", resp, err)
	}
	if creds, err := dal4cockpit.ListCredentialsByOwner(ctx, db, "u1"); err != nil || len(creds) != 0 {
		t.Fatalf("inactive owner pickup must mint NO credential, got %d err=%v", len(creds), err)
	}
	g, _, _ := dal4cockpit.GetGrant(ctx, db, facade4cockpit.Digest(testPepper(), started.DeviceCode))
	if g.State != dbo4cockpit.GrantStateConsumed {
		t.Fatalf("grant should be consumed on inactive account pickup, got %q", g.State)
	}
}

func TestDecideGrantReChecksMembershipInsideApprovalTransaction(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("demotion between pre-check and transaction refuses approval with zero writes", func(t *testing.T) {
		t.Parallel()
		svc, db, _, spaces := newTestService(t)
		spaces.spaces["u1"] = []facade4cockpit.SpaceSummary{{
			SpaceID:   "team_a",
			SpaceType: coretypes.SpaceTypeTeam,
			Title:     "Team A",
			Role:      const4contactus.SpaceMemberRoleContributor,
		}}
		const mid = "d43456789abcdef0123456789abcdef0"
		started, err := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelRepositories, "team_a"))
		if err != nil {
			t.Fatalf("ConnectStart: %v", err)
		}
		// Pre-check sees contributor; transactional re-check sees demoted spectator.
		spaces.memberRoleTxFn = func(_ context.Context, _ dal.ReadwriteTransaction, _, _ string) (const4contactus.SpaceMemberRole, coretypes.SpaceType, error) {
			return const4contactus.SpaceMemberRoleSpectator, coretypes.SpaceTypeTeam, nil
		}
		_, err = svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
			UserCode: started.UserCode,
			Approve:  true,
			Shares:   []facade4cockpit.DecideShare{{SpaceID: "team_a", Level: cockpit.ShareRepositories}},
		})
		if !errors.Is(err, facade4cockpit.ErrInvalidSpace) {
			t.Fatalf("expected ErrInvalidSpace, got %v", err)
		}
		// Grant remains pending and no share or machine was written.
		g, found, err := dal4cockpit.GetGrant(ctx, db, facade4cockpit.Digest(testPepper(), started.DeviceCode))
		if err != nil || !found || g.State != dbo4cockpit.GrantStatePending {
			t.Fatalf("expected grant to remain pending, got found=%v state=%q err=%v", found, g.State, err)
		}
		if _, shFound, err := dal4cockpit.GetShare(ctx, db, "team_a", dal4cockpit.OwnerScopedMachineKey("u1", mid)); err != nil || shFound {
			t.Fatalf("expected no share written on refused approval: found=%v err=%v", shFound, err)
		}
		if _, mFound, err := dal4cockpit.GetMachine(ctx, db, "personal_u1", dal4cockpit.OwnerScopedMachineKey("u1", mid)); err != nil || mFound {
			t.Fatalf("expected no machine written on refused approval: found=%v err=%v", mFound, err)
		}
	})

	t.Run("transactional membership error aborts approval", func(t *testing.T) {
		t.Parallel()
		svc, _, _, spaces := newTestService(t)
		spaces.spaces["u1"] = []facade4cockpit.SpaceSummary{{
			SpaceID:   "team_a",
			SpaceType: coretypes.SpaceTypeTeam,
			Title:     "Team A",
			Role:      const4contactus.SpaceMemberRoleContributor,
		}}
		const mid = "d53456789abcdef0123456789abcdef0"
		started, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelRepositories, "team_a"))
		boom := errors.New("tx read failure")
		spaces.memberRoleTxFn = func(_ context.Context, _ dal.ReadwriteTransaction, _, _ string) (const4contactus.SpaceMemberRole, coretypes.SpaceType, error) {
			return "", "", boom
		}
		if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
			UserCode: started.UserCode,
			Approve:  true,
			Shares:   []facade4cockpit.DecideShare{{SpaceID: "team_a", Level: cockpit.ShareRepositories}},
		}); !errors.Is(err, boom) {
			t.Fatalf("expected boom, got %v", err)
		}
	})
}

func TestReconnectReChecksExistingSharesMembership(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	seedInitial := func(t *testing.T, mid string) (*facade4cockpit.Service, dal.DB, *fakeSpaces) {
		t.Helper()
		svc, db, _, spaces := newTestService(t)
		spaces.spaces["u1"] = []facade4cockpit.SpaceSummary{
			{SpaceID: "team_a", SpaceType: coretypes.SpaceTypeTeam, Title: "Team A", Role: const4contactus.SpaceMemberRoleContributor},
			{SpaceID: "team_b", SpaceType: coretypes.SpaceTypeTeam, Title: "Team B", Role: const4contactus.SpaceMemberRoleAdmin},
		}
		s1, err := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		if err != nil {
			t.Fatalf("ConnectStart initial: %v", err)
		}
		if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
			UserCode: s1.UserCode,
			Approve:  true,
			Shares: []facade4cockpit.DecideShare{
				{SpaceID: "team_a", Level: cockpit.ShareFull},
				{SpaceID: "team_b", Level: cockpit.ShareRepositories},
			},
		}); err != nil {
			t.Fatalf("DecideGrant initial: %v", err)
		}
		return svc, db, spaces
	}

	t.Run("reconnect after demotion revokes existing share and audits membership_lost while keeping intact shares", func(t *testing.T) {
		t.Parallel()
		const mid = "e13456789abcdef0123456789abcdef0"
		svc, db, spaces := seedInitial(t, mid)

		// Demote user in team_a to spectator; team_b remains admin.
		spaces.spaces["u1"] = []facade4cockpit.SpaceSummary{
			{SpaceID: "team_a", SpaceType: coretypes.SpaceTypeTeam, Title: "Team A", Role: const4contactus.SpaceMemberRoleSpectator},
			{SpaceID: "team_b", SpaceType: coretypes.SpaceTypeTeam, Title: "Team B", Role: const4contactus.SpaceMemberRoleAdmin},
		}

		s2, err := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		if err != nil {
			t.Fatalf("ConnectStart reconnect: %v", err)
		}
		res, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
			UserCode: s2.UserCode,
			Approve:  true,
		})
		if err != nil {
			t.Fatalf("DecideGrant reconnect should succeed and revoke lost share: %v", err)
		}
		if len(res.Shares) != 1 || res.Shares[0].SpaceID != "team_b" || res.Shares[0].State != cockpit.ShareActive {
			t.Fatalf("expected only team_b share kept, got %+v", res.Shares)
		}
		mk := dal4cockpit.OwnerScopedMachineKey("u1", mid)
		shA, foundA, err := dal4cockpit.GetShare(ctx, db, "team_a", mk)
		if err != nil || !foundA || shA.State != dbo4cockpit.ShareStateRevoked {
			t.Fatalf("expected team_a share revoked, got found=%v share=%+v err=%v", foundA, shA, err)
		}
		shB, foundB, err := dal4cockpit.GetShare(ctx, db, "team_b", mk)
		if err != nil || !foundB || shB.State != dbo4cockpit.ShareStateActive {
			t.Fatalf("expected team_b share still active, got found=%v share=%+v err=%v", foundB, shB, err)
		}
		m, foundM, err := dal4cockpit.GetMachine(ctx, db, "personal_u1", mk)
		if err != nil || !foundM || len(m.SharedSpaceIDs) != 1 || m.SharedSpaceIDs[0] != "team_b" {
			t.Fatalf("expected machine SharedSpaceIDs=[team_b], got %+v err=%v", m, err)
		}
		audits, err := dal4cockpit.ListAuditEvents(ctx, db, "team_a")
		if err != nil {
			t.Fatalf("ListAuditEvents(team_a): %v", err)
		}
		var foundRevoke bool
		for _, ev := range audits {
			if ev.Action == dbo4cockpit.AuditShareRevoked && ev.Reason == dbo4cockpit.AuditReasonMembershipLost &&
				ev.LevelBefore == string(cockpit.ShareFull) && ev.ShareState == string(dbo4cockpit.ShareStateRevoked) {
				foundRevoke = true
			}
		}
		if !foundRevoke {
			t.Fatalf("expected AuditShareRevoked with reason=%q in team_a audits, got %+v", dbo4cockpit.AuditReasonMembershipLost, audits)
		}
	})

	t.Run("reconnect after archival or removal revokes existing share and audits membership_lost", func(t *testing.T) {
		t.Parallel()
		const mid = "e23456789abcdef0123456789abcdef0"
		svc, db, spaces := seedInitial(t, mid)

		// User removed/archived from both spaces.
		spaces.spaces["u1"] = nil

		s2, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		res, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
			UserCode: s2.UserCode,
			Approve:  true,
		})
		if err != nil {
			t.Fatalf("DecideGrant reconnect: %v", err)
		}
		if len(res.Shares) != 0 {
			t.Fatalf("expected 0 shares kept after removal, got %+v", res.Shares)
		}
		mk := dal4cockpit.OwnerScopedMachineKey("u1", mid)
		for _, sid := range []string{"team_a", "team_b"} {
			sh, ok, err := dal4cockpit.GetShare(ctx, db, sid, mk)
			if err != nil || !ok || sh.State != dbo4cockpit.ShareStateRevoked {
				t.Fatalf("expected %s share revoked, got ok=%v sh=%+v err=%v", sid, ok, sh, err)
			}
			audits, err := dal4cockpit.ListAuditEvents(ctx, db, sid)
			if err != nil {
				t.Fatalf("ListAuditEvents(%s): %v", sid, err)
			}
			var foundRevoke bool
			for _, ev := range audits {
				if ev.Action == dbo4cockpit.AuditShareRevoked && ev.Reason == dbo4cockpit.AuditReasonMembershipLost {
					foundRevoke = true
				}
			}
			if !foundRevoke {
				t.Fatalf("expected membership_lost audit in %s, got %+v", sid, audits)
			}
		}
	})

	t.Run("reconnect with membership intact keeps existing shares without revocation audit", func(t *testing.T) {
		t.Parallel()
		const mid = "e33456789abcdef0123456789abcdef0"
		svc, db, _ := seedInitial(t, mid)

		s2, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		res, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
			UserCode: s2.UserCode,
			Approve:  true,
		})
		if err != nil {
			t.Fatalf("DecideGrant reconnect: %v", err)
		}
		if len(res.Shares) != 2 {
			t.Fatalf("expected 2 shares kept, got %+v", res.Shares)
		}
		for _, sid := range []string{"team_a", "team_b"} {
			audits, err := dal4cockpit.ListAuditEvents(ctx, db, sid)
			if err != nil {
				t.Fatalf("ListAuditEvents(%s): %v", sid, err)
			}
			for _, ev := range audits {
				if ev.Action == dbo4cockpit.AuditShareRevoked {
					t.Fatalf("unexpected revoke audit in %s when membership intact: %+v", sid, ev)
				}
			}
		}
	})

	t.Run("reconnect requesting an ineligible space still refuses the whole approval", func(t *testing.T) {
		t.Parallel()
		const mid = "e43456789abcdef0123456789abcdef0"
		svc, _, spaces := seedInitial(t, mid)
		spaces.memberRoleTxFn = func(_ context.Context, _ dal.ReadwriteTransaction, _, sid string) (const4contactus.SpaceMemberRole, coretypes.SpaceType, error) {
			if sid == "team_a" {
				return const4contactus.SpaceMemberRoleSpectator, coretypes.SpaceTypeTeam, nil
			}
			return const4contactus.SpaceMemberRoleAdmin, coretypes.SpaceTypeTeam, nil
		}
		s2, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
			UserCode: s2.UserCode,
			Approve:  true,
			Shares:   []facade4cockpit.DecideShare{{SpaceID: "team_a", Level: cockpit.ShareRepositories}},
		}); !errors.Is(err, facade4cockpit.ErrInvalidSpace) {
			t.Fatalf("expected ErrInvalidSpace when requested space fails re-check, got %v", err)
		}
	})

	t.Run("reconnect aborts cleanly on membership read, share write, or audit id error during revocation", func(t *testing.T) {
		t.Parallel()
		const mid = "e53456789abcdef0123456789abcdef0"
		boom := errors.New("tx fault")

		// 1. MemberRoleTx error on an existing (unrequested) share.
		svc, _, spaces := seedInitial(t, mid)
		spaces.memberRoleTxFn = func(_ context.Context, _ dal.ReadwriteTransaction, _, _ string) (const4contactus.SpaceMemberRole, coretypes.SpaceType, error) {
			return "", "", boom
		}
		s2, _ := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
			UserCode: s2.UserCode,
			Approve:  true,
		}); !errors.Is(err, boom) {
			t.Fatalf("expected boom from existing share MemberRoleTx, got %v", err)
		}

		// 2. Share write failure and audit ID failure during reconnect revocation roll back cleanly.
		for _, useErrRand := range []bool{false, true} {
			rawDB := dalgo2memory.New(dalgo2memory.FirestoreProfile())
			fdb := &faultDB{DB: rawDB, err: boom}
			sp := &fakeSpaces{
				personal: map[string]string{"u1": "personal_u1"},
				spaces: map[string][]facade4cockpit.SpaceSummary{
					"u1": {{SpaceID: "team_a", SpaceType: coretypes.SpaceTypeTeam, Title: "Team A", Role: const4contactus.SpaceMemberRoleContributor}},
				},
			}
			initSvc, err := facade4cockpit.NewService(facade4cockpit.Config{
				DB:     rawDB,
				Pepper: testPepper(),
				Spaces: sp,
			})
			if err != nil {
				t.Fatalf("NewService: %v", err)
			}
			sInit, _ := initSvc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
			if _, err := initSvc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
				UserCode: sInit.UserCode,
				Approve:  true,
				Shares:   []facade4cockpit.DecideShare{{SpaceID: "team_a", Level: cockpit.ShareFull}},
			}); err != nil {
				t.Fatalf("initial DecideGrant: %v", err)
			}
			// Demote user so reconnect tries to revoke team_a.
			sp.spaces["u1"] = nil
			sReconn, _ := initSvc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))

			if useErrRand {
				randSvc, _ := facade4cockpit.NewService(facade4cockpit.Config{
					DB:     rawDB,
					Pepper: testPepper(),
					Spaces: sp,
					Rand:   errReader{},
				})
				if _, err := randSvc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
					UserCode: sReconn.UserCode,
					Approve:  true,
				}); err == nil {
					t.Fatal("expected rand failure during revoke audit")
				}
				continue
			}

			faultSvc, _ := facade4cockpit.NewService(facade4cockpit.Config{
				DB:     fdb,
				Pepper: testPepper(),
				Spaces: sp,
			})
			// Step failAt through the transaction until SetShare fails.
			var sawBoom bool
			for step := 1; step <= 12; step++ {
				fdb.mu.Lock()
				fdb.count = 0
				fdb.failAt = step
				fdb.mu.Unlock()
				if _, err := faultSvc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
					UserCode: sReconn.UserCode,
					Approve:  true,
				}); errors.Is(err, boom) {
					sawBoom = true
				} else if err == nil {
					break
				}
			}
			if !sawBoom {
				t.Fatal("expected faultDB to inject boom during reconnect revocation")
			}
		}
	})
}

func TestDecideGrantEnforcesShareLevelCap(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("repositories machine refuses full and unknown levels before any write, allows summary and repositories", func(t *testing.T) {
		t.Parallel()
		svc, db, _, _ := newTestService(t)
		const mid = "f13456789abcdef0123456789abcdef0"
		mk := dal4cockpit.OwnerScopedMachineKey("u1", mid)

		started, err := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelRepositories, "team_alpha"))
		if err != nil {
			t.Fatalf("ConnectStart: %v", err)
		}

		// Refuses share level exceeding machine detail level (single and mixed valid+invalid).
		badRequests := []struct {
			name   string
			shares []facade4cockpit.DecideShare
		}{
			{
				name:   "full exceeds repositories",
				shares: []facade4cockpit.DecideShare{{SpaceID: "team_alpha", Level: cockpit.ShareFull}},
			},
			{
				name: "mixed summary and full refuses whole approval",
				shares: []facade4cockpit.DecideShare{
					{SpaceID: "corp_beta", Level: cockpit.ShareSummary},
					{SpaceID: "team_alpha", Level: cockpit.ShareFull},
				},
			},
			{
				name:   "unknown share level",
				shares: []facade4cockpit.DecideShare{{SpaceID: "team_alpha", Level: cockpit.ShareLevel("everything")}},
			},
			{
				name:   "empty share level",
				shares: []facade4cockpit.DecideShare{{SpaceID: "team_alpha", Level: cockpit.ShareLevel("")}},
			},
		}
		for _, tc := range badRequests {
			if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
				UserCode: started.UserCode,
				Approve:  true,
				Shares:   tc.shares,
			}); !errors.Is(err, facade4cockpit.ErrInvalidInput) {
				t.Fatalf("%s: expected ErrInvalidInput, got %v", tc.name, err)
			}

			// Verify zero writes: grant stays pending, no machine, shares, module, or audits written.
			g, found, err := dal4cockpit.GetGrant(ctx, db, facade4cockpit.Digest(testPepper(), started.DeviceCode))
			if err != nil || !found || g.State != dbo4cockpit.GrantStatePending {
				t.Fatalf("%s: expected grant pending, got found=%v state=%q err=%v", tc.name, found, g.State, err)
			}
			if _, mFound, err := dal4cockpit.GetMachine(ctx, db, "personal_u1", mk); err != nil || mFound {
				t.Fatalf("%s: expected no machine written, found=%v err=%v", tc.name, mFound, err)
			}
			for _, sid := range []string{"team_alpha", "corp_beta"} {
				if _, shFound, err := dal4cockpit.GetShare(ctx, db, sid, mk); err != nil || shFound {
					t.Fatalf("%s: expected no share written for %s, found=%v err=%v", tc.name, sid, shFound, err)
				}
			}
			if _, modFound, err := dal4cockpit.GetSpaceModule(ctx, db, "personal_u1"); err != nil || modFound {
				t.Fatalf("%s: expected no personal space module written, found=%v err=%v", tc.name, modFound, err)
			}
			for _, sid := range []string{"personal_u1", "team_alpha", "corp_beta"} {
				if audits, err := dal4cockpit.ListAuditEvents(ctx, db, sid); err != nil || len(audits) != 0 {
					t.Fatalf("%s: expected no audits in %s, got %+v err=%v", tc.name, sid, audits, err)
				}
			}
		}

		// The same pending grant can now be approved with summary and repositories shares.
		res, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
			UserCode: started.UserCode,
			Approve:  true,
			Shares: []facade4cockpit.DecideShare{
				{SpaceID: "team_alpha", Level: cockpit.ShareRepositories},
				{SpaceID: "corp_beta", Level: cockpit.ShareSummary},
			},
		})
		if err != nil {
			t.Fatalf("DecideGrant valid levels: %v", err)
		}
		if res.Status != "approved" || len(res.Shares) != 2 {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("full machine allows summary, repositories, and full, refuses unknown level", func(t *testing.T) {
		t.Parallel()
		svc, _, _, _ := newTestService(t)
		const mid = "f23456789abcdef0123456789abcdef0"

		started, err := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		if err != nil {
			t.Fatalf("ConnectStart: %v", err)
		}
		if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
			UserCode: started.UserCode,
			Approve:  true,
			Shares:   []facade4cockpit.DecideShare{{SpaceID: "team_alpha", Level: cockpit.ShareLevel("FULL")}},
		}); !errors.Is(err, facade4cockpit.ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput for unknown level, got %v", err)
		}

		res, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
			UserCode: started.UserCode,
			Approve:  true,
			Shares: []facade4cockpit.DecideShare{
				{SpaceID: "team_alpha", Level: cockpit.ShareFull},
				{SpaceID: "corp_beta", Level: cockpit.ShareSummary},
			},
		})
		if err != nil {
			t.Fatalf("DecideGrant full machine: %v", err)
		}
		if res.Status != "approved" || len(res.Shares) != 2 {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("reconnect lowering machine level refuses full share request and lowers existing full shares", func(t *testing.T) {
		t.Parallel()
		svc, db, _, _ := newTestService(t)
		const mid = "f33456789abcdef0123456789abcdef0"
		mk := dal4cockpit.OwnerScopedMachineKey("u1", mid)

		// Initial connect at full with team_alpha=full and corp_beta=summary.
		s1, err := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelFull, ""))
		if err != nil {
			t.Fatalf("ConnectStart 1: %v", err)
		}
		if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
			UserCode: s1.UserCode,
			Approve:  true,
			Shares: []facade4cockpit.DecideShare{
				{SpaceID: "team_alpha", Level: cockpit.ShareFull},
				{SpaceID: "corp_beta", Level: cockpit.ShareSummary},
			},
		}); err != nil {
			t.Fatalf("DecideGrant 1: %v", err)
		}

		// Reconnect at repositories: requesting full share must be refused before any write.
		s2, err := svc.ConnectStart(ctx, startReq(mid, cockpit.LevelRepositories, ""))
		if err != nil {
			t.Fatalf("ConnectStart 2: %v", err)
		}
		if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
			UserCode: s2.UserCode,
			Approve:  true,
			Shares:   []facade4cockpit.DecideShare{{SpaceID: "team_alpha", Level: cockpit.ShareFull}},
		}); !errors.Is(err, facade4cockpit.ErrInvalidInput) {
			t.Fatalf("reconnect requesting full on repositories expected ErrInvalidInput, got %v", err)
		}
		// Existing machine and share remain untouched and grant remains pending.
		mBefore, _, _ := dal4cockpit.GetMachine(ctx, db, "personal_u1", mk)
		if mBefore.Detail != cockpit.LevelFull {
			t.Fatalf("machine detail mutated on refused reconnect: %q", mBefore.Detail)
		}
		shBefore, _, _ := dal4cockpit.GetShare(ctx, db, "team_alpha", mk)
		if shBefore.Level != cockpit.ShareFull {
			t.Fatalf("team_alpha share mutated on refused reconnect: %q", shBefore.Level)
		}

		// Approving reconnect without overriding shares lowers team_alpha (full -> repositories)
		// and keeps corp_beta at summary.
		res, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
			UserCode: s2.UserCode,
			Approve:  true,
		})
		if err != nil {
			t.Fatalf("DecideGrant reconnect: %v", err)
		}
		levels := map[string]cockpit.ShareLevel{}
		for _, sh := range res.Shares {
			levels[sh.SpaceID] = sh.Level
		}
		if levels["team_alpha"] != cockpit.ShareRepositories || levels["corp_beta"] != cockpit.ShareSummary {
			t.Fatalf("unexpected share levels after reconnect: %+v", levels)
		}
		shAlpha, _, _ := dal4cockpit.GetShare(ctx, db, "team_alpha", mk)
		if shAlpha.Level != cockpit.ShareRepositories {
			t.Fatalf("stored team_alpha share level=%q want repositories", shAlpha.Level)
		}
		shBeta, _, _ := dal4cockpit.GetShare(ctx, db, "corp_beta", mk)
		if shBeta.Level != cockpit.ShareSummary {
			t.Fatalf("stored corp_beta share level=%q want summary", shBeta.Level)
		}
		auditsAlpha, _ := dal4cockpit.ListAuditEvents(ctx, db, "team_alpha")
		sawLowered := false
		for _, ev := range auditsAlpha {
			if ev.Action == dbo4cockpit.AuditShareLowered && ev.LevelBefore == "full" && ev.LevelAfter == "repositories" {
				sawLowered = true
			}
		}
		if !sawLowered {
			t.Fatalf("expected share_lowered audit in team_alpha, got %+v", auditsAlpha)
		}
		auditsBeta, _ := dal4cockpit.ListAuditEvents(ctx, db, "corp_beta")
		for _, ev := range auditsBeta {
			if ev.Action == dbo4cockpit.AuditShareLowered {
				t.Fatalf("unexpected share_lowered audit for summary share in corp_beta: %+v", ev)
			}
		}
	})

	t.Run("unknown stored machine detail level on grant is refused before any write", func(t *testing.T) {
		t.Parallel()
		svc, db, clock, _ := newTestService(t)
		const mid = "f43456789abcdef0123456789abcdef0"
		now := clock.Now()
		userCode := "BCDF-GHJK"
		deviceCode := "corrupt-detail-device-code"
		type unvalidatedGrant struct {
			DeviceCodeDigest string              `json:"device_code_digest" firestore:"device_code_digest"`
			UserCodeDigest   string              `json:"user_code_digest" firestore:"user_code_digest"`
			Machine          cockpit.MachineRef     `json:"machine" firestore:"machine"`
			WBVersion        string              `json:"wb_version" firestore:"wb_version"`
			OS               string              `json:"os" firestore:"os"`
			Arch             string              `json:"arch" firestore:"arch"`
			Detail           cockpit.Level          `json:"detail" firestore:"detail"`
			State            dbo4cockpit.GrantState `json:"state" firestore:"state"`
			StartedAt        time.Time           `json:"started_at" firestore:"started_at"`
			ExpiresAt        time.Time           `json:"expires_at" firestore:"expires_at"`
			IntervalSeconds  int                 `json:"interval_seconds" firestore:"interval_seconds"`
			DeleteAfter      time.Time           `json:"delete_after" firestore:"delete_after"`
		}
		corruptGrant := &unvalidatedGrant{
			DeviceCodeDigest: facade4cockpit.Digest(testPepper(), deviceCode),
			UserCodeDigest:   facade4cockpit.Digest(testPepper(), userCode),
			Machine:          cockpit.MachineRef{ID: mid, Name: "corrupt"},
			WBVersion:        "0.211.0",
			OS:               "linux",
			Arch:             "amd64",
			Detail:           cockpit.Level("unknown"),
			State:            dbo4cockpit.GrantStatePending,
			StartedAt:        now,
			ExpiresAt:        now.Add(10 * time.Minute),
			IntervalSeconds:  5,
			DeleteAfter:      now.Add(24 * time.Hour),
		}
		err := db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Set(txCtx, record.NewRecordWithData(dal4cockpit.NewGrantKey(corruptGrant.DeviceCodeDigest), corruptGrant))
		})
		if err != nil {
			t.Fatalf("seed corrupt grant: %v", err)
		}
		if _, err := svc.DecideGrant(ctx, "u1", facade4cockpit.DecideGrantRequest{
			UserCode: userCode,
			Approve:  true,
		}); !errors.Is(err, facade4cockpit.ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput for unknown grant detail, got %v", err)
		}
	})
}
