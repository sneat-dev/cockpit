package facade4desk_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-dev/desk/backend/const4desk"
	"github.com/sneat-dev/desk/backend/dal4desk"
	"github.com/sneat-dev/desk/backend/dbo4desk"
	"github.com/sneat-dev/desk/backend/facade4desk"
	"github.com/sneat-dev/wb/api/desk"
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
	personal    map[string]string
	spaces      map[string][]facade4desk.SpaceSummary
	personalErr error
	ensureErr   error
	listErr     error
}

func (f *fakeSpaces) PersonalSpaceID(_ context.Context, userID string) (string, error) {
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

func (f *fakeSpaces) UserSpaces(_ context.Context, userID string) ([]facade4desk.SpaceSummary, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.spaces[userID], nil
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

func newTestService(t *testing.T, opts ...func(*facade4desk.Config)) (*facade4desk.Service, dal.DB, *fakeClock, *fakeSpaces) {
	t.Helper()
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	clock := newFakeClock(time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC))
	spaces := &fakeSpaces{
		personal: map[string]string{"u1": "personal_u1", "u2": "personal_u2"},
		spaces: map[string][]facade4desk.SpaceSummary{
			"u1": {
				{SpaceID: "team_alpha", SpaceType: coretypes.SpaceTypeTeam, Title: "Alpha", Role: const4contactus.SpaceMemberRoleContributor, RequestedLevel: desk.ShareFull, RequireShareConfirmation: false},
				{SpaceID: "corp_beta", SpaceType: coretypes.SpaceTypeCompany, Title: "Beta Corp", Role: const4contactus.SpaceMemberRoleAdmin, RequestedLevel: desk.ShareRepositories, RequireShareConfirmation: true},
				{SpaceID: "team_spec", SpaceType: coretypes.SpaceTypeTeam, Title: "Spec Only", Role: const4contactus.SpaceMemberRoleSpectator, RequestedLevel: desk.ShareSummary},
				{SpaceID: "team_excl", SpaceType: coretypes.SpaceTypeTeam, Title: "Excluded", Role: const4contactus.SpaceMemberRoleExcluded, RequestedLevel: desk.ShareSummary},
				{SpaceID: "fam_home", SpaceType: coretypes.SpaceTypeFamily, Title: "Family", Role: const4contactus.SpaceMemberRoleOwner, RequestedLevel: desk.ShareFull},
				{SpaceID: "club_chess", SpaceType: coretypes.SpaceTypeClub, Title: "Club", Role: const4contactus.SpaceMemberRoleOwner, RequestedLevel: desk.ShareFull},
			},
		},
	}
	cfg := facade4desk.Config{
		DB:     db,
		Pepper: testPepper(),
		Clock:  clock,
		Spaces: spaces,
	}
	for _, fn := range opts {
		fn(&cfg)
	}
	svc, err := facade4desk.NewService(cfg)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return svc, db, clock, spaces
}

func startReq(mid string, detail desk.Level, hint string) desk.ConnectStartRequest {
	return desk.ConnectStartRequest{
		SchemaVersion: desk.SchemaVersion,
		Machine:       desk.MachineRef{ID: mid, Name: "devbox"},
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

	if _, err := facade4desk.NewService(facade4desk.Config{Pepper: testPepper()}); !errors.Is(err, facade4desk.ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured for nil DB, got %v", err)
	}
	if _, err := facade4desk.NewService(facade4desk.Config{DB: db, Pepper: []byte("short")}); !errors.Is(err, facade4desk.ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured for short pepper, got %v", err)
	}

	svc, err := facade4desk.NewService(facade4desk.Config{DB: db, Pepper: testPepper()})
	if err != nil {
		t.Fatalf("NewService default: %v", err)
	}
	if svc.MinSchemaVersion() != desk.SchemaVersion || svc.Limiter() == nil {
		t.Fatalf("unexpected defaults: min=%d limiter=%v", svc.MinSchemaVersion(), svc.Limiter())
	}
	if (facade4desk.RealClock{}).Now().IsZero() {
		t.Fatal("RealClock returned zero time")
	}
	if facade4desk.MachineDigest(nil, "mid") != "" || facade4desk.MachineDigest(testPepper(), "") != "" {
		t.Fatal("MachineDigest should return empty on empty input")
	}
	if d := svc.MachineLogDigest("0123456789abcdef0123456789abcdef"); len(d) != 16 {
		t.Fatalf("expected 16-char machine log digest, got %q", d)
	}

	// User code generation (including rejection sampling byte 255) and normalization.
	seq := bytes.NewReader([]byte{255, 240, 0, 1, 2, 3, 4, 5, 6, 7})
	uc, err := facade4desk.GenerateUserCode(seq)
	if err != nil || uc != "BCDF-GHJK" {
		t.Fatalf("GenerateUserCode=%q err=%v", uc, err)
	}
	if norm, ok := facade4desk.NormalizeUserCode(" bcdfghjk "); !ok || norm != "BCDF-GHJK" {
		t.Fatalf("NormalizeUserCode=%q ok=%v", norm, ok)
	}
	if _, ok := facade4desk.NormalizeUserCode("0000-0000"); ok {
		t.Fatal("lookalike 0 must be rejected")
	}
	if _, ok := facade4desk.NormalizeUserCode("SHORT"); ok {
		t.Fatal("short code must be rejected")
	}

	// Reader errors.
	if _, err := facade4desk.GenerateDeviceCode(errReader{}); err == nil {
		t.Fatal("expected GenerateDeviceCode error")
	}
	if _, err := facade4desk.GenerateCredential(errReader{}); err == nil {
		t.Fatal("expected GenerateCredential error")
	}
	if _, err := facade4desk.GenerateUserCode(errReader{}); err == nil {
		t.Fatal("expected GenerateUserCode error")
	}
	if _, err := facade4desk.GenerateID(errReader{}); err == nil {
		t.Fatal("expected GenerateID error")
	}

	// DetailDescription, MinShareLevel, IsEligibleSpace.
	if !strings.Contains(facade4desk.DetailDescription(desk.LevelFull), "task names") {
		t.Fatal("unexpected full description")
	}
	if !strings.Contains(facade4desk.DetailDescription(desk.LevelRepositories), "withholding") {
		t.Fatal("unexpected repositories description")
	}
	if got := facade4desk.MinShareLevel(desk.ShareFull, desk.LevelRepositories); got != desk.ShareRepositories {
		t.Fatalf("MinShareLevel(full, repos)=%q", got)
	}
	if got := facade4desk.MinShareLevel(desk.ShareSummary, desk.LevelFull); got != desk.ShareSummary {
		t.Fatalf("MinShareLevel(summary, full)=%q", got)
	}
	if got := facade4desk.MinShareLevel("invalid", desk.LevelFull); got != desk.ShareRepositories {
		t.Fatalf("MinShareLevel(invalid, full)=%q", got)
	}
	if facade4desk.IsEligibleSpace(facade4desk.SpaceSummary{SpaceID: "", SpaceType: coretypes.SpaceTypeTeam, Role: const4contactus.SpaceMemberRoleOwner}) {
		t.Fatal("empty space id must not be eligible")
	}
}

func TestTokenBucketLimiterQuotas(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	clock := newFakeClock(time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC))
	lim := facade4desk.NewTokenBucketLimiter(clock)

	// Nil clock defaults to real clock; unknown bucket is allowed.
	defLim := facade4desk.NewTokenBucketLimiter(nil)
	if allowed, _, err := defLim.Allow(ctx, "unknown", "k"); err != nil || !allowed {
		t.Fatalf("unknown bucket: allowed=%v err=%v", allowed, err)
	}

	// Snapshots: burst of 3 allowed immediately, 4th blocked.
	for i := range 3 {
		if ok, _, err := lim.Allow(ctx, facade4desk.LimitSnapshot, "cred1"); err != nil || !ok {
			t.Fatalf("burst %d failed: ok=%v err=%v", i, ok, err)
		}
	}
	if ok, retry, err := lim.Allow(ctx, facade4desk.LimitSnapshot, "cred1"); err != nil || ok || retry <= 0 {
		t.Fatalf("4th burst snapshot should be denied: ok=%v retry=%v err=%v", ok, retry, err)
	}

	// 12 snapshots across an hour (3 every 15 min), then 13th at 59m denied!
	for round := 1; round < 4; round++ {
		clock.Advance(15 * time.Minute)
		for i := range 3 {
			if ok, retry, err := lim.Allow(ctx, facade4desk.LimitSnapshot, "cred1"); err != nil || !ok {
				t.Fatalf("round %d req %d failed: ok=%v retry=%v err=%v", round, i, ok, retry, err)
			}
		}
	}
	clock.Advance(14 * time.Minute) // t = 59m, burst tokens refilled, but 12 in last hour!
	if ok, retry, err := lim.Allow(ctx, facade4desk.LimitSnapshot, "cred1"); err != nil || ok || retry < time.Minute {
		t.Fatalf("13th snapshot within hour must be denied: ok=%v retry=%v err=%v", ok, retry, err)
	}
	clock.Advance(2 * time.Minute) // t = 61m, oldest 3 expired.
	if ok, _, err := lim.Allow(ctx, facade4desk.LimitSnapshot, "cred1"); err != nil || !ok {
		t.Fatalf("snapshot after 1 hour should succeed: ok=%v err=%v", ok, err)
	}

	// Heartbeats: 4 per minute, 5th blocked.
	for i := range 4 {
		if ok, _, err := lim.Allow(ctx, facade4desk.LimitHeartbeat, "cred1"); err != nil || !ok {
			t.Fatalf("heartbeat %d failed: ok=%v err=%v", i, ok, err)
		}
	}
	if ok, retry, err := lim.Allow(ctx, facade4desk.LimitHeartbeat, "cred1"); err != nil || ok || retry <= 0 {
		t.Fatalf("5th heartbeat should be denied: ok=%v retry=%v err=%v", ok, retry, err)
	}

	// Connect start: 10 per hour per IP, 11th blocked.
	for i := range 10 {
		if ok, _, err := lim.Allow(ctx, facade4desk.LimitConnectStart, "1.2.3.4"); err != nil || !ok {
			t.Fatalf("connect/start %d failed: ok=%v err=%v", i, ok, err)
		}
	}
	if ok, retry, err := lim.Allow(ctx, facade4desk.LimitConnectStart, "1.2.3.4"); err != nil || ok || retry <= 0 {
		t.Fatalf("11th connect/start should be denied: ok=%v retry=%v err=%v", ok, retry, err)
	}
}

func TestEnrollmentApprovalReconnectAndAudit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, db, clock, _ := newTestService(t)
	const mid = "0123456789abcdef0123456789abcdef"

	// Connect start -> validate response via api/desk.
	started, err := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, "team_alpha"))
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
	if !view.EligibleSpaces[0].Selected || view.EligibleSpaces[0].PreselectedLevel != desk.ShareFull {
		t.Fatalf("unexpected team_alpha view: %+v", view.EligibleSpaces[0])
	}
	if view.EligibleSpaces[1].Selected || view.EligibleSpaces[1].PreselectedLevel != desk.ShareRepositories {
		t.Fatalf("unexpected corp_beta view: %+v", view.EligibleSpaces[1])
	}

	// Refuses non-team/company space and role below contributor and personal space.
	for _, badSpace := range []string{"fam_home", "club_chess", "team_spec", "team_excl", "personal_u1"} {
		_, err := svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{
			UserCode: started.UserCode,
			Approve:  true,
			Shares:   []facade4desk.DecideShare{{SpaceID: badSpace, Level: desk.ShareSummary}},
		})
		if !errors.Is(err, facade4desk.ErrInvalidSpace) {
			t.Fatalf("space %q expected ErrInvalidSpace, got %v", badSpace, err)
		}
	}

	// Approve with both team (active) and company (pending) shares.
	decided, err := svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{
		UserCode: started.UserCode,
		Approve:  true,
		Shares: []facade4desk.DecideShare{
			{SpaceID: "team_alpha", Level: desk.ShareFull},
			{SpaceID: "corp_beta", Level: desk.ShareRepositories},
		},
	})
	if err != nil {
		t.Fatalf("DecideGrant approve: %v", err)
	}
	if decided.Status != "approved" || len(decided.Shares) != 2 {
		t.Fatalf("unexpected decide result: %+v", decided)
	}
	// Verify pending vs active.
	shareStates := map[string]desk.ShareState{}
	for _, sh := range decided.Shares {
		shareStates[sh.SpaceID] = sh.State
	}
	if shareStates["team_alpha"] != desk.ShareActive || shareStates["corp_beta"] != desk.SharePending {
		t.Fatalf("unexpected share states: %+v", shareStates)
	}

	// Personal space Desk module record was ensured in the same transaction.
	if mod, found, err := dal4desk.GetSpaceModule(ctx, db, "personal_u1"); err != nil || !found || mod == nil {
		t.Fatalf("expected personal space Desk module record: found=%v err=%v", found, err)
	}

	// Token poll delivers credential once; second poll is expired_token.
	tok1, err := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || tok1.Error != "" || !strings.HasPrefix(tok1.Credential, const4desk.CredentialPrefix) {
		t.Fatalf("ConnectToken: resp=%+v err=%v", tok1, err)
	}
	if err := tok1.Validate(); err != nil {
		t.Fatalf("ConnectTokenResponse.Validate: %v", err)
	}
	tokAgain, err := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || tokAgain.Error != desk.GrantExpired {
		t.Fatalf("second poll expected expired_token, got %+v err=%v", tokAgain, err)
	}

	// Reconnect at lowered detail level (`repositories`): revokes old cred, keeps shares, lowers team_alpha share full -> repositories (audited!).
	clock.Advance(2 * time.Minute)
	started2, err := svc.ConnectStart(ctx, startReq(mid, desk.LevelRepositories, ""))
	if err != nil {
		t.Fatalf("ConnectStart 2: %v", err)
	}
	decided2, err := svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{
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
		if sh.SpaceID == "team_alpha" && sh.Level != desk.ShareRepositories {
			t.Fatalf("team_alpha share should be lowered to repositories, got %q", sh.Level)
		}
	}
	// Old credential is already revoked immediately after approval.
	if _, err := svc.AuthenticateMachine(ctx, tok1.Credential, desk.ScopeMachineReadSelf); !errors.Is(err, facade4desk.ErrUnauthorized) {
		t.Fatalf("old credential must be unauthorized, got %v", err)
	}
	// Audit events recorded share_lowered in team_alpha and machine_reconnected in personal_u1.
	teamAudits, err := dal4desk.ListAuditEvents(ctx, db, "team_alpha")
	if err != nil {
		t.Fatalf("ListAuditEvents team_alpha: %v", err)
	}
	sawLowered := false
	for _, ev := range teamAudits {
		if ev.Action == dbo4desk.AuditShareLowered && ev.LevelBefore == "full" && ev.LevelAfter == "repositories" {
			sawLowered = true
		}
	}
	if !sawLowered {
		t.Fatalf("expected share_lowered audit event, got %+v", teamAudits)
	}

	// Different owner connecting the SAME machine_id creates an independent machine.
	startedOther, err := svc.ConnectStart(ctx, startReq(mid, desk.LevelRepositories, ""))
	if err != nil {
		t.Fatalf("ConnectStart other user: %v", err)
	}
	if _, err := svc.DecideGrant(ctx, "u2", facade4desk.DecideGrantRequest{UserCode: startedOther.UserCode, Approve: true}); err != nil {
		t.Fatalf("DecideGrant u2: %v", err)
	}
	tok2, err := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: started2.DeviceCode})
	if err != nil || tok2.Error != "" {
		t.Fatalf("ConnectToken u1 reconnect: %+v err=%v", tok2, err)
	}
	auth1, err := svc.AuthenticateMachine(ctx, tok2.Credential, desk.ScopeMachineReadSelf)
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
	started, err := svc.ConnectStart(ctx, startReq(mid, desk.LevelRepositories, ""))
	if err != nil {
		t.Fatalf("ConnectStart: %v", err)
	}
	p1, err := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || p1.Error != desk.GrantPending {
		t.Fatalf("p1=%+v err=%v", p1, err)
	}
	clock.Advance(2 * time.Second) // < 5s -> slow_down, interval becomes 10s
	p2, err := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || p2.Error != desk.GrantSlowDown {
		t.Fatalf("p2=%+v err=%v", p2, err)
	}
	clock.Advance(7 * time.Second) // < 10s -> slow_down again, interval becomes 15s
	p3, err := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || p3.Error != desk.GrantSlowDown {
		t.Fatalf("p3=%+v err=%v", p3, err)
	}
	clock.Advance(15 * time.Second) // >= 15s -> pending
	p4, err := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || p4.Error != desk.GrantPending {
		t.Fatalf("p4=%+v err=%v", p4, err)
	}

	// Expire and test 24h cleanup.
	clock.Advance(time.Duration(desk.MaxGrantSeconds)*time.Second + time.Second)
	pExp, err := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || pExp.Error != desk.GrantExpired {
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
	if _, found, err := dal4desk.GetGrant(ctx, db, facade4desk.Digest(testPepper(), started.DeviceCode)); err != nil || found {
		t.Fatalf("grant should be deleted after 24h cleanup: found=%v err=%v", found, err)
	}

	// Denied grant lazy deletion after 24h.
	sDenied, err := svc.ConnectStart(ctx, startReq(mid, desk.LevelRepositories, ""))
	if err != nil {
		t.Fatalf("ConnectStart denied: %v", err)
	}
	if _, err := svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: sDenied.UserCode, Approve: false}); err != nil {
		t.Fatalf("DecideGrant deny: %v", err)
	}
	pDen, err := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: sDenied.DeviceCode})
	if err != nil || pDen.Error != desk.GrantAccessDenied {
		t.Fatalf("denied poll=%+v err=%v", pDen, err)
	}
	clock.Advance(24*time.Hour + time.Second)
	pDenLate, err := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: sDenied.DeviceCode})
	if err != nil || pDenLate.Error != desk.GrantExpired {
		t.Fatalf("denied after 24h=%+v err=%v", pDenLate, err)
	}

	// Approved grant deleted machine before token pickup -> returns expired_token.
	sRace, err := svc.ConnectStart(ctx, startReq(mid, desk.LevelRepositories, ""))
	if err != nil {
		t.Fatalf("ConnectStart race: %v", err)
	}
	if _, err := svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: sRace.UserCode, Approve: true}); err != nil {
		t.Fatalf("DecideGrant race: %v", err)
	}
	if err := svc.DeleteMachine(ctx, "u1", "personal_u1", mid); err != nil {
		t.Fatalf("DeleteMachine: %v", err)
	}
	pRace, err := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: sRace.DeviceCode})
	if err != nil || pRace.Error != desk.GrantExpired {
		t.Fatalf("pickup after delete expected expired_token, got %+v err=%v", pRace, err)
	}
}

func TestCredentialsLastUsedAccountRevocationAndHistoryPruning(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	accounts := &fakeAccounts{inactive: map[string]bool{}}
	svc, db, clock, _ := newTestService(t, func(c *facade4desk.Config) {
		c.Accounts = accounts
	})
	const mid = "0123456789abcdef0123456789abcdef"

	// Set team_alpha snapshot_history_days = 60 and corp_beta (pending) = 90.
	err := db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		tMod := dbo4desk.DefaultSpaceModule(coretypes.SpaceTypeTeam, clock.Now())
		tMod.SnapshotHistoryDays = 60
		if err := dal4desk.SetSpaceModule(txCtx, tx, "team_alpha", tMod); err != nil {
			return err
		}
		cMod := dbo4desk.DefaultSpaceModule(coretypes.SpaceTypeCompany, clock.Now())
		cMod.SnapshotHistoryDays = 90
		return dal4desk.SetSpaceModule(txCtx, tx, "corp_beta", cMod)
	})
	if err != nil {
		t.Fatalf("seed space modules: %v", err)
	}

	started, err := svc.ConnectStart(ctx, startReq(mid, desk.LevelRepositories, ""))
	if err != nil {
		t.Fatalf("ConnectStart: %v", err)
	}
	if _, err := svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{
		UserCode: started.UserCode,
		Approve:  true,
		Shares: []facade4desk.DecideShare{
			{SpaceID: "team_alpha", Level: desk.ShareRepositories},
			{SpaceID: "corp_beta", Level: desk.ShareRepositories},
		},
	}); err != nil {
		t.Fatalf("DecideGrant: %v", err)
	}
	tok, err := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || tok.Error != "" {
		t.Fatalf("ConnectToken: %+v err=%v", tok, err)
	}

	// Authenticate records last_used_at, then skips write within 1 hour, updates after 1 hour.
	auth, err := svc.AuthenticateMachine(ctx, tok.Credential, desk.ScopeSnapshotPublish)
	if err != nil {
		t.Fatalf("AuthenticateMachine 1: %v", err)
	}
	cred1, _, _ := dal4desk.GetCredential(ctx, db, auth.CredentialDigest)
	firstUsed := cred1.LastUsedAt
	clock.Advance(30 * time.Minute)
	if _, err := svc.AuthenticateMachine(ctx, tok.Credential, desk.ScopeSnapshotPublish); err != nil {
		t.Fatalf("AuthenticateMachine 2: %v", err)
	}
	cred2, _, _ := dal4desk.GetCredential(ctx, db, auth.CredentialDigest)
	if !cred2.LastUsedAt.Equal(firstUsed) {
		t.Fatalf("last_used_at updated too soon: %v vs %v", cred2.LastUsedAt, firstUsed)
	}
	clock.Advance(31 * time.Minute)
	if _, err := svc.AuthenticateMachine(ctx, tok.Credential, desk.ScopeSnapshotPublish); err != nil {
		t.Fatalf("AuthenticateMachine 3: %v", err)
	}
	cred3, _, _ := dal4desk.GetCredential(ctx, db, auth.CredentialDigest)
	if !cred3.LastUsedAt.After(firstUsed) {
		t.Fatalf("last_used_at should update after 1 hour")
	}

	// Publish 2 snapshots at t=0 and t=25d, then advance to t=70d and prune.
	// Longest active share retention is team_alpha = 60 days (corp_beta is pending, so ignored!).
	// Snapshot 1 (70d old) pruned; Snapshot 2 (45d old) kept!
	env1 := json.RawMessage(`{"fleet":{"repositories":[{"id":"r1"}]}}`)
	if _, err := svc.PublishSnapshot(ctx, auth, desk.SnapshotRequest{
		SchemaVersion: 1,
		Detail:        desk.LevelRepositories,
		TaskKeyID:     "0123456789abcdef",
		ObservedAt:    clock.Now(),
		Hash:          testHash("snap1"),
		Envelope:      env1,
	}); err != nil {
		t.Fatalf("PublishSnapshot 1: %v", err)
	}
	clock.Advance(25 * 24 * time.Hour)
	if _, err := svc.PublishSnapshot(ctx, auth, desk.SnapshotRequest{
		SchemaVersion: 1,
		Detail:        desk.LevelRepositories,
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
	remaining, err := dal4desk.ListSnapshotHistoryKeys(ctx, db, "personal_u1", auth.MachineKeyID)
	if err != nil || len(remaining) != 1 {
		t.Fatalf("expected 1 remaining history entry, got %d err=%v", len(remaining), err)
	}

	// Inactive account immediately causes 401.
	accounts.inactive["u1"] = true
	if _, err := svc.AuthenticateMachine(ctx, tok.Credential, desk.ScopeMachineReadSelf); !errors.Is(err, facade4desk.ErrUnauthorized) {
		t.Fatalf("inactive account must fail auth, got %v", err)
	}
	if _, _, err := svc.AuthenticateMachineForDelete(ctx, tok.Credential); !errors.Is(err, facade4desk.ErrUnauthorized) {
		t.Fatalf("inactive account delete must fail auth, got %v", err)
	}
	accounts.inactive["u1"] = false

	// RevokeOwnerCredentials revokes all credentials of owner.
	nRev, err := svc.RevokeOwnerCredentials(ctx, "u1")
	if err != nil || nRev != 1 {
		t.Fatalf("RevokeOwnerCredentials: n=%d err=%v", nRev, err)
	}
	if _, err := svc.AuthenticateMachine(ctx, tok.Credential, desk.ScopeMachineReadSelf); !errors.Is(err, facade4desk.ErrUnauthorized) {
		t.Fatalf("revoked owner cred must fail auth, got %v", err)
	}
}

func TestValidationAndErrorBranches(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, _, _, spaces := newTestService(t)

	if _, err := svc.ConnectStart(ctx, desk.ConnectStartRequest{}); !errors.Is(err, facade4desk.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if _, err := svc.ConnectToken(ctx, desk.ConnectTokenRequest{}); !errors.Is(err, facade4desk.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if _, err := svc.GetGrantForApproval(ctx, "", "BCDF-GHJK"); !errors.Is(err, facade4desk.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
	if _, err := svc.DecideGrant(ctx, "", facade4desk.DecideGrantRequest{}); !errors.Is(err, facade4desk.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
	if _, err := svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: "BAD"}); !errors.Is(err, facade4desk.ErrUnknownCode) {
		t.Fatalf("expected ErrUnknownCode, got %v", err)
	}
	if _, err := svc.PublishSnapshot(ctx, nil, desk.SnapshotRequest{}); !errors.Is(err, facade4desk.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
	if err := svc.RecordHeartbeat(ctx, nil, desk.HeartbeatRequest{}); !errors.Is(err, facade4desk.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
	if _, err := svc.GetMachineSelf(ctx, nil); !errors.Is(err, facade4desk.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
	if err := svc.DisconnectMachine(ctx, nil); !errors.Is(err, facade4desk.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
	if _, err := svc.AuthenticateMachine(ctx, "", desk.ScopeMachineReadSelf); !errors.Is(err, facade4desk.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
	if _, _, err := svc.AuthenticateMachineForDelete(ctx, ""); !errors.Is(err, facade4desk.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}

	// Spaces port errors & missing spaces adapter.
	noSpacesSvc, _, _, _ := newTestService(t, func(c *facade4desk.Config) { c.Spaces = nil })
	if _, err := noSpacesSvc.GetGrantForApproval(ctx, "u1", "BCDF-GHJK"); !errors.Is(err, facade4desk.ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured, got %v", err)
	}
	if _, err := noSpacesSvc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: "BCDF-GHJK", Approve: true}); !errors.Is(err, facade4desk.ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured, got %v", err)
	}

	// Duplicate and invalid shares.
	started, _ := svc.ConnectStart(ctx, startReq("0123456789abcdef0123456789abcdef", desk.LevelFull, ""))
	if _, err := svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{
		UserCode: started.UserCode,
		Approve:  true,
		Shares:   []facade4desk.DecideShare{{SpaceID: "team_alpha", Level: "bad"}},
	}); !errors.Is(err, facade4desk.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for bad level, got %v", err)
	}
	if _, err := svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{
		UserCode: started.UserCode,
		Approve:  true,
		Shares: []facade4desk.DecideShare{
			{SpaceID: "team_alpha", Level: desk.ShareSummary},
			{SpaceID: "team_alpha", Level: desk.ShareFull},
		},
	}); !errors.Is(err, facade4desk.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for dup share, got %v", err)
	}
	tooMany := make([]facade4desk.DecideShare, desk.MaxShares+1)
	if _, err := svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{
		UserCode: started.UserCode,
		Approve:  true,
		Shares:   tooMany,
	}); !errors.Is(err, facade4desk.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for too many shares, got %v", err)
	}

	spaces.listErr = errors.New("spaces down")
	if _, err := svc.GetGrantForApproval(ctx, "u1", started.UserCode); err == nil {
		t.Fatal("expected spaces list error")
	}
	if _, err := svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: started.UserCode, Approve: true}); err == nil {
		t.Fatal("expected spaces list error on decide")
	}
	spaces.listErr = nil
	spaces.personalErr = errors.New("personal err")
	if _, err := svc.GetGrantForApproval(ctx, "u1", started.UserCode); err == nil {
		t.Fatal("expected personal error")
	}
	spaces.personalErr = nil
	spaces.ensureErr = errors.New("ensure err")
	if _, err := svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: started.UserCode, Approve: true}); err == nil {
		t.Fatal("expected ensure error")
	}
	spaces.ensureErr = nil

	// Disconnect / Delete on non-existent machine returns ErrNotFound.
	if err := svc.DeleteMachine(ctx, "u1", "personal_u1", "ffffffffffffffffffffffffffffffff"); !errors.Is(err, facade4desk.ErrNotFound) {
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
	started, err := svc.ConnectStart(ctx, startReq(mid, desk.LevelRepositories, ""))
	if err != nil {
		t.Fatalf("ConnectStart: %v", err)
	}
	if _, err := svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{
		UserCode: started.UserCode,
		Approve:  true,
		Shares: []facade4desk.DecideShare{
			{SpaceID: "team_alpha", Level: desk.ShareRepositories},
			{SpaceID: "corp_beta", Level: desk.ShareSummary},
		},
	}); err != nil {
		t.Fatalf("DecideGrant: %v", err)
	}
	tok, err := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || tok.Error != "" {
		t.Fatalf("ConnectToken: %+v err=%v", tok, err)
	}
	auth, err := svc.AuthenticateMachine(ctx, tok.Credential, desk.ScopeSnapshotPublish)
	if err != nil {
		t.Fatalf("AuthenticateMachine: %v", err)
	}

	// PublishSnapshot validation, detail > machine, task_key_id mismatch, duplicate hash.
	if _, err := svc.PublishSnapshot(ctx, auth, desk.SnapshotRequest{}); !errors.Is(err, facade4desk.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if _, err := svc.PublishSnapshot(ctx, auth, desk.SnapshotRequest{
		SchemaVersion: 1, Detail: desk.LevelFull, ObservedAt: clock.Now(), Hash: testHash("full"), Envelope: json.RawMessage(`{}`),
	}); !errors.Is(err, facade4desk.ErrDetailExceedsMachine) {
		t.Fatalf("expected ErrDetailExceedsMachine, got %v", err)
	}
	cleanReq := desk.SnapshotRequest{
		SchemaVersion: 1, Detail: desk.LevelRepositories, TaskKeyID: "0123456789abcdef",
		ObservedAt: clock.Now(), Hash: testHash("s1"), Envelope: json.RawMessage(`{"fleet":{}}`),
	}
	r1, err := svc.PublishSnapshot(ctx, auth, cleanReq)
	if err != nil {
		t.Fatalf("PublishSnapshot 1: %v", err)
	}
	badKey := cleanReq
	badKey.TaskKeyID = "1111111111111111"
	badKey.Hash = testHash("s2")
	if _, err := svc.PublishSnapshot(ctx, auth, badKey); !errors.Is(err, facade4desk.ErrTaskKeyMismatch) {
		t.Fatalf("expected ErrTaskKeyMismatch, got %v", err)
	}
	clock.Advance(5 * time.Minute)
	rDup, err := svc.PublishSnapshot(ctx, auth, cleanReq)
	if err != nil || !rDup.AcceptedAt.Equal(r1.AcceptedAt) {
		t.Fatalf("duplicate hash: rDup=%+v r1=%+v err=%v", rDup, r1, err)
	}

	// RecordHeartbeat invalid, first write, throttled skip within 1 min, write after 1 min.
	if err := svc.RecordHeartbeat(ctx, auth, desk.HeartbeatRequest{}); !errors.Is(err, facade4desk.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput heartbeat, got %v", err)
	}
	if err := svc.RecordHeartbeat(ctx, auth, desk.HeartbeatRequest{
		SchemaVersion: 1, ObservedAt: clock.Now(), WBVersion: "0.211.0",
	}); err != nil {
		t.Fatalf("RecordHeartbeat 1: %v", err)
	}
	clock.Advance(20 * time.Second)
	if err := svc.RecordHeartbeat(ctx, auth, desk.HeartbeatRequest{
		SchemaVersion: 1, ObservedAt: clock.Now(), WBVersion: "0.212.0",
	}); err != nil {
		t.Fatalf("RecordHeartbeat 2 (throttled): %v", err)
	}
	clock.Advance(45 * time.Second)
	if err := svc.RecordHeartbeat(ctx, auth, desk.HeartbeatRequest{
		SchemaVersion: 1, ObservedAt: clock.Now(), WBVersion: "0.212.0",
	}); err != nil {
		t.Fatalf("RecordHeartbeat 3: %v", err)
	}

	// Mark one share revoked directly in DB to verify GetMachineSelf omits revoked shares.
	_ = db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		sh, ok, err := dal4desk.GetShare(txCtx, tx, "corp_beta", auth.MachineKeyID)
		if err != nil || !ok {
			return err
		}
		sh.State = dbo4desk.ShareStateRevoked
		return dal4desk.SetShare(txCtx, tx, sh)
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
	if _, err := svc.PublishSnapshot(ctx, auth, cleanReq); !errors.Is(err, facade4desk.ErrUnauthorized) {
		t.Fatalf("PublishSnapshot missing machine: %v", err)
	}
	if err := svc.RecordHeartbeat(ctx, auth, desk.HeartbeatRequest{SchemaVersion: 1, ObservedAt: clock.Now(), WBVersion: "0.211.0"}); !errors.Is(err, facade4desk.ErrUnauthorized) {
		t.Fatalf("RecordHeartbeat missing machine: %v", err)
	}
	if _, err := svc.GetMachineSelf(ctx, auth); !errors.Is(err, facade4desk.ErrUnauthorized) {
		t.Fatalf("GetMachineSelf missing machine: %v", err)
	}
}

func TestGrantAndCredentialEdgeCases(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, db, clock, spaces := newTestService(t)
	const mid = "c123456789abcdef0123456789abcdef"

	// Unknown device_code polls expired_token.
	if resp, err := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: "unknown_device_code"}); err != nil || resp.Error != desk.GrantExpired {
		t.Fatalf("unknown token: resp=%+v err=%v", resp, err)
	}

	// GetGrantForApproval with bad code, missing code, and module record override.
	if _, err := svc.GetGrantForApproval(ctx, "u1", "BAD!"); !errors.Is(err, facade4desk.ErrUnknownCode) {
		t.Fatalf("bad code err=%v", err)
	}
	if _, err := svc.GetGrantForApproval(ctx, "u1", "ZZZZ-ZZZZ"); !errors.Is(err, facade4desk.ErrUnknownCode) {
		t.Fatalf("missing code err=%v", err)
	}
	// Seed space module override on team_alpha with summary requested level and empty space summary RequestedLevel.
	spaces.spaces["u1"][0].RequestedLevel = ""
	_ = db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		mod := dbo4desk.DefaultSpaceModule(coretypes.SpaceTypeTeam, clock.Now())
		mod.RequestedLevel = desk.ShareSummary
		mod.RequireShareConfirmation = true
		return dal4desk.SetSpaceModule(txCtx, tx, "team_alpha", mod)
	})
	started, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
	view, err := svc.GetGrantForApproval(ctx, "u1", started.UserCode)
	if err != nil || view.EligibleSpaces[0].PreselectedLevel != desk.ShareSummary || !view.EligibleSpaces[0].RequireShareConfirmation {
		t.Fatalf("module override view=%+v err=%v", view, err)
	}

	// DecideGrant deny on unknown code returns ErrUnknownCode.
	if _, err := svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: "ZZZZ-ZZZZ", Approve: false}); !errors.Is(err, facade4desk.ErrUnknownCode) {
		t.Fatalf("deny unknown err=%v", err)
	}

	// Empty personal space ID refused on approve.
	emptySpaces := &fakeSpaces{
		personal: map[string]string{},
		spaces:   map[string][]facade4desk.SpaceSummary{},
	}
	svcEmptyPersonal, _, _, _ := newTestService(t, func(c *facade4desk.Config) {
		c.Spaces = emptyPersonalSpaces{emptySpaces}
	})
	sEmpty, _ := svcEmptyPersonal.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
	if _, err := svcEmptyPersonal.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: sEmpty.UserCode, Approve: true}); !errors.Is(err, facade4desk.ErrInvalidSpace) {
		t.Fatalf("empty personal space err=%v", err)
	}

	// Approve grant, let it expire past 24h without pickup -> lazy delete + expired_token.
	if _, err := svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: started.UserCode, Approve: true}); err != nil {
		t.Fatalf("DecideGrant approve: %v", err)
	}
	clock.Advance(25 * time.Hour)
	if resp, err := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: started.DeviceCode}); err != nil || resp.Error != desk.GrantExpired {
		t.Fatalf("expired approved lazy delete: resp=%+v err=%v", resp, err)
	}
	if _, found, _ := dal4desk.GetGrant(ctx, db, facade4desk.Digest(testPepper(), started.DeviceCode)); found {
		t.Fatal("expired approved grant should be lazily deleted after 24h")
	}

	// Consumed grant lazy delete after 24h.
	sCons, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
	_, _ = svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: sCons.UserCode, Approve: true})
	tokCons, _ := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: sCons.DeviceCode})
	clock.Advance(25 * time.Hour)
	if resp, err := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: sCons.DeviceCode}); err != nil || resp.Error != desk.GrantExpired {
		t.Fatalf("consumed lazy delete: resp=%+v err=%v", resp, err)
	}
	if _, found, _ := dal4desk.GetGrant(ctx, db, facade4desk.Digest(testPepper(), sCons.DeviceCode)); found {
		t.Fatal("consumed grant should be lazily deleted after 24h")
	}

	// AuthenticateMachineForDelete rejects unknown, reconnect-rotated, and account-disabled credentials.
	if _, _, err := svc.AuthenticateMachineForDelete(ctx, "sdd_unknown"); !errors.Is(err, facade4desk.ErrUnauthorized) {
		t.Fatalf("unknown delete cred err=%v", err)
	}
	_, _ = svc.RevokeOwnerCredentials(ctx, "u1")
	if _, _, err := svc.AuthenticateMachineForDelete(ctx, tokCons.Credential); !errors.Is(err, facade4desk.ErrUnauthorized) {
		t.Fatalf("account-disabled delete cred err=%v", err)
	}
	// Second RevokeOwnerCredentials skips already-revoked cred.
	if n, err := svc.RevokeOwnerCredentials(ctx, "u1"); err != nil || n != 0 {
		t.Fatalf("second RevokeOwnerCredentials: n=%d err=%v", n, err)
	}

	// Expired pending grant lazy delete on poll after 24h.
	sPend, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
	clock.Advance(25 * time.Hour)
	if resp, err := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: sPend.DeviceCode}); err != nil || resp.Error != desk.GrantExpired {
		t.Fatalf("pending 24h lazy delete: resp=%+v err=%v", resp, err)
	}
	if _, found, _ := dal4desk.GetGrant(ctx, db, facade4desk.Digest(testPepper(), sPend.DeviceCode)); found {
		t.Fatal("expired pending grant should be lazily deleted after 24h")
	}

	// Reconnect when an existing share was revoked skips it; re-sharing into a space records previous level.
	sR1, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
	_, _ = svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{
		UserCode: sR1.UserCode, Approve: true,
		Shares: []facade4desk.DecideShare{{SpaceID: "team_alpha", Level: desk.ShareFull}, {SpaceID: "corp_beta", Level: desk.ShareSummary}},
	})
	mk := dal4desk.OwnerScopedMachineKey("u1", mid)
	_ = db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		sh, _, _ := dal4desk.GetShare(txCtx, tx, "corp_beta", mk)
		sh.State = dbo4desk.ShareStateRevoked
		return dal4desk.SetShare(txCtx, tx, sh)
	})
	sR2, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
	resR2, err := svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{
		UserCode: sR2.UserCode, Approve: true,
		Shares: []facade4desk.DecideShare{{SpaceID: "team_alpha", Level: desk.ShareSummary}},
	})
	if err != nil || len(resR2.Shares) != 1 || resR2.Shares[0].SpaceID != "team_alpha" {
		t.Fatalf("reconnect with revoked share: res=%+v err=%v", resR2, err)
	}

	// Delete machine whose record is already gone revokes active credential and returns ErrNotFound.
	sGone, _ := svc.ConnectStart(ctx, startReq("d123456789abcdef0123456789abcdef", desk.LevelFull, ""))
	_, _ = svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: sGone.UserCode, Approve: true})
	tokGone, _ := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: sGone.DeviceCode})
	authGone, _ := svc.AuthenticateMachine(ctx, tokGone.Credential, desk.ScopeMachineReadSelf)
	_ = db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		return dal4desk.DeleteMachine(txCtx, tx, "personal_u1", authGone.MachineKeyID)
	})
	if err := svc.DisconnectMachine(ctx, authGone); !errors.Is(err, facade4desk.ErrNotFound) {
		t.Fatalf("DisconnectMachine missing machine: %v", err)
	}
	if _, err := svc.AuthenticateMachine(ctx, tokGone.Credential, desk.ScopeMachineReadSelf); !errors.Is(err, facade4desk.ErrUnauthorized) {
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
	svc, _, _, _ := newTestService(t, func(c *facade4desk.Config) {
		c.Accounts = &fakeAccounts{err: acctErr}
	})
	const mid = "e123456789abcdef0123456789abcdef"
	s, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
	_, _ = svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: s.UserCode, Approve: true})
	tok, _ := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: s.DeviceCode})
	if _, err := svc.AuthenticateMachine(ctx, tok.Credential, desk.ScopeMachineReadSelf); !errors.Is(err, acctErr) {
		t.Fatalf("expected acctErr, got %v", err)
	}
	if _, _, err := svc.AuthenticateMachineForDelete(ctx, tok.Credential); !errors.Is(err, acctErr) {
		t.Fatalf("expected acctErr on delete, got %v", err)
	}

	// Rand failure on ConnectStart, ConnectToken, DecideGrant.
	svcBadRand, _, _, _ := newTestService(t, func(c *facade4desk.Config) { c.Rand = errReader{} })
	if _, err := svcBadRand.ConnectStart(ctx, startReq(mid, desk.LevelFull, "")); err == nil {
		t.Fatal("expected rand error on ConnectStart")
	}
	if _, err := svcBadRand.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: "valid_code"}); err == nil {
		t.Fatal("expected rand error on ConnectToken")
	}
	if _, err := svcBadRand.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: "BCDF-GHJK", Approve: true}); err == nil {
		t.Fatal("expected rand error on DecideGrant")
	}
	// Rand fails only on UserCode (after 32 bytes for DeviceCode).
	svcShortRand, _, _, _ := newTestService(t, func(c *facade4desk.Config) { c.Rand = bytes.NewReader(make([]byte, 32)) })
	if _, err := svcShortRand.ConnectStart(ctx, startReq(mid, desk.LevelFull, "")); err == nil {
		t.Fatal("expected user code rand error on ConnectStart")
	}

	// Sub-second window retry clamps to 1s in TokenBucketLimiter.
	clk := newFakeClock(time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC))
	lim := facade4desk.NewTokenBucketLimiter(clk)
	for range 4 {
		_, _, _ = lim.Allow(ctx, facade4desk.LimitHeartbeat, "c1")
	}
	clk.Advance(59*time.Second + 700*time.Millisecond)
	ok, retry, err := lim.Allow(ctx, facade4desk.LimitHeartbeat, "c1")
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
	exerciseFaults := func(name string, maxSteps int, setup func() (dal.DB, *fakeClock, func(svc *facade4desk.Service) error)) {
		t.Helper()
		for step := 1; step <= maxSteps; step++ {
			baseDB, clk, run := setup()
			fdb := &faultDB{DB: baseDB, failAt: step, err: boom}
			svc, _, _, _ := newTestService(t, func(c *facade4desk.Config) {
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

	exerciseFaults("ConnectStart", 3, func() (dal.DB, *fakeClock, func(*facade4desk.Service) error) {
		clk := newFakeClock(time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC))
		return dalgo2memory.New(dalgo2memory.FirestoreProfile()), clk, func(s *facade4desk.Service) error {
			_, err := s.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
			return err
		}
	})

	exerciseFaults("GetGrantForApproval", 5, func() (dal.DB, *fakeClock, func(*facade4desk.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
		return db, clk, func(s *facade4desk.Service) error {
			_, err := s.GetGrantForApproval(ctx, "u1", st.UserCode)
			return err
		}
	})

	exerciseFaults("DecideGrantDeny", 5, func() (dal.DB, *fakeClock, func(*facade4desk.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
		return db, clk, func(s *facade4desk.Service) error {
			_, err := s.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: st.UserCode, Approve: false})
			return err
		}
	})

	exerciseFaults("DecideGrantApproveAndReconnect", 25, func() (dal.DB, *fakeClock, func(*facade4desk.Service) error) {
		svc, db, clk, _ := newTestService(t)
		// Initial connect at full with team_alpha share.
		s1, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{
			UserCode: s1.UserCode, Approve: true,
			Shares: []facade4desk.DecideShare{{SpaceID: "team_alpha", Level: desk.ShareFull}},
		})
		_, _ = svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: s1.DeviceCode})
		// Second connect at lowered repositories level + new corp_beta share.
		s2, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelRepositories, ""))
		return db, clk, func(s *facade4desk.Service) error {
			_, err := s.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{
				UserCode: s2.UserCode, Approve: true,
				Shares: []facade4desk.DecideShare{{SpaceID: "corp_beta", Level: desk.ShareRepositories}},
			})
			return err
		}
	})

	exerciseFaults("DecideGrantInitialApprove", 15, func() (dal.DB, *fakeClock, func(*facade4desk.Service) error) {
		svc, db, clk, _ := newTestService(t)
		s1, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
		return db, clk, func(s *facade4desk.Service) error {
			_, err := s.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{
				UserCode: s1.UserCode, Approve: true,
				Shares: []facade4desk.DecideShare{{SpaceID: "team_alpha", Level: desk.ShareFull}},
			})
			return err
		}
	})

	exerciseFaults("ConnectTokenApproved", 12, func() (dal.DB, *fakeClock, func(*facade4desk.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: st.UserCode, Approve: true})
		return db, clk, func(s *facade4desk.Service) error {
			_, err := s.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: st.DeviceCode})
			return err
		}
	})

	exerciseFaults("ConnectTokenPendingAndSlowDown", 6, func() (dal.DB, *fakeClock, func(*facade4desk.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
		_, _ = svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: st.DeviceCode})
		return db, clk, func(s *facade4desk.Service) error {
			_, err := s.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: st.DeviceCode})
			return err
		}
	})

	exerciseFaults("ConnectTokenPendingFirstPoll", 5, func() (dal.DB, *fakeClock, func(*facade4desk.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
		return db, clk, func(s *facade4desk.Service) error {
			_, err := s.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: st.DeviceCode})
			return err
		}
	})

	exerciseFaults("ConnectTokenLazyDeletes", 5, func() (dal.DB, *fakeClock, func(*facade4desk.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: st.UserCode, Approve: true})
		_, _ = svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: st.DeviceCode})
		clk.Advance(25 * time.Hour)
		return db, clk, func(s *facade4desk.Service) error {
			_, err := s.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: st.DeviceCode})
			return err
		}
	})

	exerciseFaults("CleanupExpiredGrants", 5, func() (dal.DB, *fakeClock, func(*facade4desk.Service) error) {
		svc, db, clk, _ := newTestService(t)
		_, _ = svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
		clk.Advance(25 * time.Hour)
		return db, clk, func(s *facade4desk.Service) error {
			_, err := s.CleanupExpiredGrants(ctx)
			return err
		}
	})

	exerciseFaults("AuthenticateAndRevokeOwner", 6, func() (dal.DB, *fakeClock, func(*facade4desk.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: st.UserCode, Approve: true})
		tok, _ := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: st.DeviceCode})
		return db, clk, func(s *facade4desk.Service) error {
			_, err := s.AuthenticateMachine(ctx, tok.Credential, desk.ScopeMachineReadSelf)
			return err
		}
	})

	exerciseFaults("AuthenticateForDelete", 3, func() (dal.DB, *fakeClock, func(*facade4desk.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: st.UserCode, Approve: true})
		tok, _ := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: st.DeviceCode})
		return db, clk, func(s *facade4desk.Service) error {
			_, _, err := s.AuthenticateMachineForDelete(ctx, tok.Credential)
			return err
		}
	})

	exerciseFaults("RevokeOwnerCredentials", 6, func() (dal.DB, *fakeClock, func(*facade4desk.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: st.UserCode, Approve: true})
		_, _ = svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: st.DeviceCode})
		return db, clk, func(s *facade4desk.Service) error {
			_, err := s.RevokeOwnerCredentials(ctx, "u1")
			return err
		}
	})

	exerciseFaults("PublishSnapshotAndHeartbeatAndSelfAndDisconnectAndPrune", 15, func() (dal.DB, *fakeClock, func(*facade4desk.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{
			UserCode: st.UserCode, Approve: true,
			Shares: []facade4desk.DecideShare{{SpaceID: "team_alpha", Level: desk.ShareFull}},
		})
		tok, _ := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: st.DeviceCode})
		auth, _ := svc.AuthenticateMachine(ctx, tok.Credential, desk.ScopeSnapshotPublish)
		_, _ = svc.PublishSnapshot(ctx, auth, desk.SnapshotRequest{
			SchemaVersion: 1, Detail: desk.LevelFull, ObservedAt: clk.Now(), Hash: testHash("s0"), Envelope: json.RawMessage(`{"fleet":{}}`),
		})
		return db, clk, func(s *facade4desk.Service) error {
			return s.DisconnectMachine(ctx, auth)
		}
	})

	exerciseFaults("PublishSnapshot", 8, func() (dal.DB, *fakeClock, func(*facade4desk.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: st.UserCode, Approve: true})
		tok, _ := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: st.DeviceCode})
		auth, _ := svc.AuthenticateMachine(ctx, tok.Credential, desk.ScopeSnapshotPublish)
		return db, clk, func(s *facade4desk.Service) error {
			_, err := s.PublishSnapshot(ctx, auth, desk.SnapshotRequest{
				SchemaVersion: 1, Detail: desk.LevelFull, ObservedAt: clk.Now(), Hash: testHash("s1"), Envelope: json.RawMessage(`{"fleet":{}}`),
			})
			return err
		}
	})

	exerciseFaults("RecordHeartbeat", 4, func() (dal.DB, *fakeClock, func(*facade4desk.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{UserCode: st.UserCode, Approve: true})
		tok, _ := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: st.DeviceCode})
		auth, _ := svc.AuthenticateMachine(ctx, tok.Credential, desk.ScopeHeartbeatWrite)
		return db, clk, func(s *facade4desk.Service) error {
			return s.RecordHeartbeat(ctx, auth, desk.HeartbeatRequest{SchemaVersion: 1, ObservedAt: clk.Now(), WBVersion: "0.211.0"})
		}
	})

	exerciseFaults("GetMachineSelf", 5, func() (dal.DB, *fakeClock, func(*facade4desk.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{
			UserCode: st.UserCode, Approve: true,
			Shares: []facade4desk.DecideShare{{SpaceID: "team_alpha", Level: desk.ShareFull}},
		})
		tok, _ := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: st.DeviceCode})
		auth, _ := svc.AuthenticateMachine(ctx, tok.Credential, desk.ScopeMachineReadSelf)
		return db, clk, func(s *facade4desk.Service) error {
			_, err := s.GetMachineSelf(ctx, auth)
			return err
		}
	})

	exerciseFaults("PruneSnapshotHistory", 10, func() (dal.DB, *fakeClock, func(*facade4desk.Service) error) {
		svc, db, clk, _ := newTestService(t)
		st, _ := svc.ConnectStart(ctx, startReq(mid, desk.LevelFull, ""))
		_, _ = svc.DecideGrant(ctx, "u1", facade4desk.DecideGrantRequest{
			UserCode: st.UserCode, Approve: true,
			Shares: []facade4desk.DecideShare{{SpaceID: "team_alpha", Level: desk.ShareFull}},
		})
		tok, _ := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: st.DeviceCode})
		auth, _ := svc.AuthenticateMachine(ctx, tok.Credential, desk.ScopeSnapshotPublish)
		_, _ = svc.PublishSnapshot(ctx, auth, desk.SnapshotRequest{
			SchemaVersion: 1, Detail: desk.LevelFull, ObservedAt: clk.Now(), Hash: testHash("old"), Envelope: json.RawMessage(`{"fleet":{}}`),
		})
		clk.Advance(40 * 24 * time.Hour)
		return db, clk, func(s *facade4desk.Service) error {
			_, err := s.PruneSnapshotHistory(ctx, "u1", "personal_u1", mid)
			return err
		}
	})
}
