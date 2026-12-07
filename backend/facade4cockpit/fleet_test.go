package facade4cockpit_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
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
	"github.com/sneat-co/sneat-go-core/firestorepolicy"
	"github.com/sneat-dev/wb/api/cockpit"
)

func newProtectedMemoryDB(t *testing.T) dal.DB {
	t.Helper()
	db, err := firestorepolicy.ProtectRootCollections(dalgo2memory.New(dalgo2memory.FirestoreProfile()))
	if err != nil {
		t.Fatalf("ProtectRootCollections: %v", err)
	}
	return db
}

func enrollMachine(t *testing.T, svc *facade4cockpit.Service, userID, machineID, name string, detail cockpit.Level, shares []facade4cockpit.DecideShare) string {
	t.Helper()
	ctx := context.Background()
	startResp, err := svc.ConnectStart(ctx, cockpit.ConnectStartRequest{
		SchemaVersion: cockpit.SchemaVersion,
		Machine:       cockpit.MachineRef{ID: machineID, Name: name},
		WBVersion:     "0.212.0",
		OS:            "linux",
		Arch:          "amd64",
		Detail:        detail,
	})
	if err != nil {
		t.Fatalf("ConnectStart(%s): %v", name, err)
	}
	if _, err := svc.DecideGrant(ctx, userID, facade4cockpit.DecideGrantRequest{
		UserCode: startResp.UserCode,
		Approve:  true,
		Shares:   shares,
	}); err != nil {
		t.Fatalf("DecideGrant(%s): %v", name, err)
	}
	tokResp, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: startResp.DeviceCode})
	if err != nil || tokResp.Error != "" || tokResp.Credential == "" {
		t.Fatalf("ConnectToken(%s): resp=%+v err=%v", name, tokResp, err)
	}
	return tokResp.Credential
}

func makeTestEnvelopes() (fullEnv, reposEnv json.RawMessage) {
	fullEnv = json.RawMessage(`{
		"schema_version": 1,
		"machine": "workstation",
		"fleet": {
			"schema_version": 2,
			"repositories": [
				{"id": "repo-00000000000000000001", "host": "github.com", "name": "acme/secret-repo-one", "default_branch": "main"},
				{"id": "repo-00000000000000000002", "host": "github.com", "name": "acme/secret-repo-two", "default_branch": "main"},
				{"id": "repo-00000000000000000003", "host": "bitbucket.org", "name": "corp/billing-api", "default_branch": "main"},
				{"id": "repo-00000000000000000004", "name": "local/unhosted"}
			],
			"worktrees": [
				{"id": "wt-00000000000000000001", "repository": "repo-00000000000000000001", "name": "secret-task-alpha", "task": "secret-task-alpha", "branch": "feat/secret-branch-zeta"}
			],
			"pull_requests": [
				{"id": "pr-00000000000000000001", "repository": "repo-00000000000000000001", "number": 10, "state": "open", "checks_failed": 2},
				{"id": "pr-00000000000000000002", "repository": "repo-00000000000000000002", "number": 11, "state": "draft", "checks_failed": 1},
				{"id": "pr-00000000000000000003", "repository": "repo-00000000000000000002", "number": 12, "state": ""},
				{"id": "pr-00000000000000000004", "repository": "repo-00000000000000000001", "number": 13, "state": "merged", "checks_failed": 5},
				{"id": "pr-00000000000000000005", "repository": "repo-00000000000000000001", "number": 14, "state": "closed", "checks_failed": 3}
			],
			"agents": [
				{"id": "ag-00000000000000000001", "kind": "session", "state": "live", "task": "secret-task-alpha"},
				{"id": "ag-00000000000000000002", "kind": "run", "state": "running"},
				{"id": "ag-00000000000000000003", "kind": "run", "state": "running"},
				{"id": "ag-00000000000000000004", "kind": "run", "state": ""}
			]
		}
	}`)
	reposEnv = json.RawMessage(`{
		"schema_version": 1,
		"machine": "workstation",
		"fleet": {
			"schema_version": 2,
			"repositories": [
				{"id": "repo-00000000000000000001", "host": "github.com", "name": "acme/secret-repo-one", "default_branch": "main"},
				{"id": "repo-00000000000000000002", "host": "github.com", "name": "acme/secret-repo-two", "default_branch": "main"},
				{"id": "repo-00000000000000000003", "host": "bitbucket.org", "name": "corp/billing-api", "default_branch": "main"},
				{"id": "repo-00000000000000000004", "name": "local/unhosted"}
			],
			"worktrees": [
				{"id": "wt-00000000000000000001", "repository": "repo-00000000000000000001", "task_key": "tk-abcdef123456"}
			],
			"pull_requests": [
				{"id": "pr-00000000000000000001", "repository": "repo-00000000000000000001", "number": 10, "state": "open", "checks_failed": 2},
				{"id": "pr-00000000000000000002", "repository": "repo-00000000000000000002", "number": 11, "state": "draft", "checks_failed": 1},
				{"id": "pr-00000000000000000003", "repository": "repo-00000000000000000002", "number": 12, "state": ""},
				{"id": "pr-00000000000000000004", "repository": "repo-00000000000000000001", "number": 13, "state": "merged", "checks_failed": 5},
				{"id": "pr-00000000000000000005", "repository": "repo-00000000000000000001", "number": 14, "state": "closed", "checks_failed": 3}
			],
			"agents": [
				{"id": "ag-00000000000000000001", "kind": "session", "state": "live"},
				{"id": "ag-00000000000000000002", "kind": "run", "state": "running"},
				{"id": "ag-00000000000000000003", "kind": "run", "state": "running"}
			]
		}
	}`)
	return fullEnv, reposEnv
}

func TestIngestRepositoriesCopyAndSummedCapAndHeartbeatFacts(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := newProtectedMemoryDB(t)
	clock := newFakeClock(time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC))
	spaces := &fakeSpaces{
		personal:     map[string]string{"alice": "personal_alice"},
		displayNames: map[string]string{"alice": "Alice"},
		spaces: map[string][]facade4cockpit.SpaceSummary{
			"alice": {
				{SpaceID: "team_a", SpaceType: coretypes.SpaceTypeTeam, Title: "Team A", Role: const4contactus.SpaceMemberRoleOwner, RequestedLevel: cockpit.ShareRepositories},
			},
		},
	}
	svc, err := facade4cockpit.NewService(facade4cockpit.Config{
		DB:     db,
		Pepper: testPepper(),
		Clock:  clock,
		Spaces: spaces,
	})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	const mid = "11111111111111111111111111111111"
	const tkID = "0123456789abcdef"
	token := enrollMachine(t, svc, "alice", mid, "box-full", cockpit.LevelFull, []facade4cockpit.DecideShare{
		{SpaceID: "team_a", Level: cockpit.ShareRepositories},
	})
	auth, err := svc.AuthenticateMachine(ctx, token, cockpit.ScopeSnapshotPublish)
	if err != nil {
		t.Fatalf("AuthenticateMachine: %v", err)
	}

	fullEnv, reposEnv := makeTestEnvelopes()
	_, err = svc.PublishSnapshot(ctx, auth, cockpit.SnapshotRequest{
		SchemaVersion:        cockpit.SchemaVersion,
		Detail:               cockpit.LevelFull,
		TaskKeyID:            tkID,
		ObservedAt:           clock.Now(),
		Hash:                 testHash("full-with-repos"),
		Envelope:             fullEnv,
		RepositoriesEnvelope: reposEnv,
	})
	if err != nil {
		t.Fatalf("PublishSnapshot(full+repos): %v", err)
	}

	mk := dal4cockpit.OwnerScopedMachineKey("alice", mid)
	latest, found, err := dal4cockpit.GetLatestSnapshot(ctx, db, "personal_alice", mk)
	if err != nil || !found {
		t.Fatalf("GetLatestSnapshot: found=%v err=%v", found, err)
	}
	if len(latest.RepositoriesEnvelopeGzip) == 0 || latest.TaskKeyID != tkID {
		t.Fatalf("expected repositories copy and task_key_id in latest snapshot, got len=%d tk=%q", len(latest.RepositoriesEnvelopeGzip), latest.TaskKeyID)
	}
	// History must NOT store RepositoriesEnvelopeGzip.
	histKeys, err := dal4cockpit.ListSnapshotHistoryKeys(ctx, db, "personal_alice", mk)
	if err != nil || len(histKeys) != 1 {
		t.Fatalf("ListSnapshotHistoryKeys: len=%d err=%v", len(histKeys), err)
	}
	var histSnap dbo4cockpit.SnapshotDbo
	if err := db.RunReadonlyTransaction(ctx, func(txCtx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(txCtx, record.NewRecordWithData(histKeys[0], &histSnap))
	}); err != nil {
		t.Fatalf("read history snap: %v", err)
	}
	if len(histSnap.RepositoriesEnvelopeGzip) != 0 {
		t.Fatalf("history snapshot must not store RepositoriesEnvelopeGzip, got %d bytes", len(histSnap.RepositoriesEnvelopeGzip))
	}

	// Summed 900 KiB compressed cap: each half alone is ~460 KiB (<900 KiB), sum > 900 KiB.
	// The envelope alone fits, so the snapshot is accepted and stored without the copy.
	rawRand1 := make([]byte, 360<<10)
	rawRand2 := make([]byte, 360<<10)
	_, _ = rand.Read(rawRand1)
	_, _ = rand.Read(rawRand2)
	big1 := json.RawMessage(`{"fleet":{"pad":"` + base64.StdEncoding.EncodeToString(rawRand1) + `"}}`)
	big2 := json.RawMessage(`{"fleet":{"pad":"` + base64.StdEncoding.EncodeToString(rawRand2) + `"}}`)
	if _, err = svc.PublishValidatedSnapshot(ctx, auth, cockpit.SnapshotRequest{
		SchemaVersion:        cockpit.SchemaVersion,
		Detail:               cockpit.LevelFull,
		TaskKeyID:            tkID,
		ObservedAt:           clock.Now(),
		Hash:                 testHash("summed-too-large"),
		Envelope:             big1,
		RepositoriesEnvelope: big2,
	}); err != nil {
		t.Fatalf("summed envelopes >900KiB with envelope alone under cap must be accepted, got %v", err)
	}
	latest, found, err = dal4cockpit.GetLatestSnapshot(ctx, db, "personal_alice", mk)
	if err != nil || !found {
		t.Fatalf("GetLatestSnapshot after summed: found=%v err=%v", found, err)
	}
	if latest.Hash != testHash("summed-too-large") || len(latest.EnvelopeGzip) == 0 || len(latest.RepositoriesEnvelopeGzip) != 0 {
		t.Fatalf("expected envelope stored without repositories copy, got hash=%s env=%d repos=%d", latest.Hash, len(latest.EnvelopeGzip), len(latest.RepositoriesEnvelopeGzip))
	}
	teamDoc, err := svc.GetSpaceFleet(ctx, "alice", "team_a")
	if err != nil || len(teamDoc.Machines) != 1 {
		t.Fatalf("GetSpaceFleet(team_a) = %+v, err=%v", teamDoc, err)
	}
	if tm := teamDoc.Machines[0]; tm.EffectiveLevel != cockpit.ShareSummary || tm.LevelNote != facade4cockpit.LevelNoteRepositoriesCopyMissing || len(tm.Fleet) != 0 {
		t.Fatalf("team view of copy-less snapshot must degrade to summary: %+v", tm)
	}

	// Envelope alone over the cap -> ErrPayloadTooLarge, nothing stored.
	rawHuge := make([]byte, 720<<10)
	_, _ = rand.Read(rawHuge)
	huge := json.RawMessage(`{"fleet":{"pad":"` + base64.StdEncoding.EncodeToString(rawHuge) + `"}}`)
	_, err = svc.PublishValidatedSnapshot(ctx, auth, cockpit.SnapshotRequest{
		SchemaVersion: cockpit.SchemaVersion,
		Detail:        cockpit.LevelFull,
		TaskKeyID:     tkID,
		ObservedAt:    clock.Now(),
		Hash:          testHash("envelope-too-large"),
		Envelope:      huge,
	})
	if !errors.Is(err, facade4cockpit.ErrPayloadTooLarge) {
		t.Fatalf("expected ErrPayloadTooLarge for envelope alone >900KiB, got %v", err)
	}
	if latest, _, _ = dal4cockpit.GetLatestSnapshot(ctx, db, "personal_alice", mk); latest.Hash != testHash("summed-too-large") {
		t.Fatalf("refused snapshot must not be stored, latest hash=%s", latest.Hash)
	}

	// Heartbeat stores IntervalSeconds and LastError; changed LastError bypasses 1-minute write throttle.
	hbAuth, err := svc.AuthenticateMachine(ctx, token, cockpit.ScopeHeartbeatWrite)
	if err != nil {
		t.Fatalf("AuthenticateMachine heartbeat: %v", err)
	}
	t0 := clock.Now()
	if err := svc.RecordHeartbeat(ctx, hbAuth, cockpit.HeartbeatRequest{
		SchemaVersion:   cockpit.SchemaVersion,
		ObservedAt:      t0,
		WBVersion:       "0.212.0",
		IntervalSeconds: 60,
	}); err != nil {
		t.Fatalf("first heartbeat: %v", err)
	}
	m, _, _ := dal4cockpit.GetMachine(ctx, db, "personal_alice", mk)
	if m.HeartbeatIntervalSeconds != 60 || m.LastError != "" || !m.LastHeartbeatAt.Equal(t0) {
		t.Fatalf("unexpected machine after 1st heartbeat: %+v", m)
	}

	// 15s later, same empty LastError -> throttled (no write).
	clock.Advance(15 * time.Second)
	if err := svc.RecordHeartbeat(ctx, hbAuth, cockpit.HeartbeatRequest{
		SchemaVersion:   cockpit.SchemaVersion,
		ObservedAt:      clock.Now(),
		WBVersion:       "0.212.1",
		IntervalSeconds: 120,
	}); err != nil {
		t.Fatalf("second heartbeat: %v", err)
	}
	m, _, _ = dal4cockpit.GetMachine(ctx, db, "personal_alice", mk)
	if !m.LastHeartbeatAt.Equal(t0) || m.HeartbeatIntervalSeconds != 60 {
		t.Fatalf("expected throttled heartbeat not to write, got %+v", m)
	}

	// 15s later (30s total, still inside 1m throttle window), changed LastError -> written immediately!
	clock.Advance(15 * time.Second)
	tErr := clock.Now()
	if err := svc.RecordHeartbeat(ctx, hbAuth, cockpit.HeartbeatRequest{
		SchemaVersion:   cockpit.SchemaVersion,
		ObservedAt:      tErr,
		WBVersion:       "0.212.1",
		IntervalSeconds: 90,
		LastError:       cockpit.ErrorTimeout,
	}); err != nil {
		t.Fatalf("error heartbeat: %v", err)
	}
	m, _, _ = dal4cockpit.GetMachine(ctx, db, "personal_alice", mk)
	if !m.LastHeartbeatAt.Equal(tErr) || m.LastError != string(cockpit.ErrorTimeout) || m.HeartbeatIntervalSeconds != 90 {
		t.Fatalf("expected changed LastError to bypass throttle, got %+v", m)
	}

	// 10s later, same LastError -> throttled again.
	clock.Advance(10 * time.Second)
	if err := svc.RecordHeartbeat(ctx, hbAuth, cockpit.HeartbeatRequest{
		SchemaVersion: cockpit.SchemaVersion,
		ObservedAt:    clock.Now(),
		WBVersion:     "0.212.2",
		LastError:     cockpit.ErrorTimeout,
	}); err != nil {
		t.Fatalf("repeat error heartbeat: %v", err)
	}
	m, _, _ = dal4cockpit.GetMachine(ctx, db, "personal_alice", mk)
	if !m.LastHeartbeatAt.Equal(tErr) {
		t.Fatalf("expected repeat same LastError to be throttled, got %+v", m)
	}

	// 10s later, clearing LastError -> written immediately; IntervalSeconds=0 preserves stored 90.
	clock.Advance(10 * time.Second)
	tClear := clock.Now()
	if err := svc.RecordHeartbeat(ctx, hbAuth, cockpit.HeartbeatRequest{
		SchemaVersion: cockpit.SchemaVersion,
		ObservedAt:    tClear,
		WBVersion:     "0.212.2",
	}); err != nil {
		t.Fatalf("clear error heartbeat: %v", err)
	}
	m, _, _ = dal4cockpit.GetMachine(ctx, db, "personal_alice", mk)
	if !m.LastHeartbeatAt.Equal(tClear) || m.LastError != "" || m.HeartbeatIntervalSeconds != 90 {
		t.Fatalf("expected cleared LastError to write and preserve interval 90, got %+v", m)
	}
}

func TestListViewerSpacesOrderingExclusionsAndNoCreate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := newProtectedMemoryDB(t)
	clock := newFakeClock(time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC))

	// Nil spaces -> ErrNotConfigured; empty user -> ErrUnauthorized.
	noSpacesSvc, _ := facade4cockpit.NewService(facade4cockpit.Config{DB: db, Pepper: testPepper(), Clock: clock})
	if _, err := noSpacesSvc.ListViewerSpaces(ctx, ""); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
	if _, err := noSpacesSvc.ListViewerSpaces(ctx, "u1"); !errors.Is(err, facade4cockpit.ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured, got %v", err)
	}

	ensureCalled := false
	spaces := &fakeSpaces{
		personal:       map[string]string{"alice": "personal_alice"},
		personalTitles: map[string]string{"alice": ""},
		spaces: map[string][]facade4cockpit.SpaceSummary{
			"alice": {
				{SpaceID: "personal_alice", SpaceType: coretypes.SpaceTypePersonal, Title: "Personal", Role: const4contactus.SpaceMemberRoleOwner},
				{SpaceID: "", SpaceType: coretypes.SpaceTypeTeam, Title: "Empty ID", Role: const4contactus.SpaceMemberRoleOwner},
				{SpaceID: "team_z", SpaceType: coretypes.SpaceTypeTeam, Title: "Zeta", Role: const4contactus.SpaceMemberRoleSpectator},
				{SpaceID: "corp_a2", SpaceType: coretypes.SpaceTypeCompany, Title: "Alpha", Role: const4contactus.SpaceMemberRoleAdmin},
				{SpaceID: "corp_a1", SpaceType: coretypes.SpaceTypeCompany, Title: "Alpha", Role: const4contactus.SpaceMemberRoleOwner},
				{SpaceID: "team_excl", SpaceType: coretypes.SpaceTypeTeam, Title: "Excluded", Role: const4contactus.SpaceMemberRoleExcluded},
				{SpaceID: "family_1", SpaceType: coretypes.SpaceTypeFamily, Title: "Home", Role: const4contactus.SpaceMemberRoleOwner},
			},
			"bob": {
				{SpaceID: "team_b", SpaceType: coretypes.SpaceTypeTeam, Title: "Beta", Role: const4contactus.SpaceMemberRoleContributor},
			},
		},
	}
	svc, _ := facade4cockpit.NewService(facade4cockpit.Config{DB: db, Pepper: testPepper(), Clock: clock, Spaces: spaces})

	got, err := svc.ListViewerSpaces(ctx, "alice")
	if err != nil {
		t.Fatalf("ListViewerSpaces(alice): %v", err)
	}
	if len(got.Spaces) != 4 {
		t.Fatalf("expected 4 spaces, got %d: %+v", len(got.Spaces), got.Spaces)
	}
	if got.Spaces[0].ID != "personal_alice" || !got.Spaces[0].Personal || got.Spaces[0].Title != "Personal" || got.Spaces[0].Role != const4contactus.SpaceMemberRoleOwner {
		t.Fatalf("first space must be personal: %+v", got.Spaces[0])
	}
	if got.Spaces[1].ID != "corp_a1" || got.Spaces[2].ID != "corp_a2" || got.Spaces[3].ID != "team_z" {
		t.Fatalf("unexpected sort order: %+v", got.Spaces)
	}
	if got.Spaces[3].Role != const4contactus.SpaceMemberRoleSpectator || got.Spaces[3].Personal {
		t.Fatalf("unexpected spectator entry: %+v", got.Spaces[3])
	}

	// Bob has no personal space -> left out and never created.
	gotBob, err := svc.ListViewerSpaces(ctx, "bob")
	if err != nil {
		t.Fatalf("ListViewerSpaces(bob): %v", err)
	}
	if len(gotBob.Spaces) != 1 || gotBob.Spaces[0].ID != "team_b" || gotBob.Spaces[0].Personal {
		t.Fatalf("unexpected bob spaces: %+v", gotBob.Spaces)
	}
	if spaces.personal["bob"] != "" || ensureCalled {
		t.Fatalf("ListViewerSpaces must never create a personal space")
	}

	// Error propagation.
	boom := errors.New("spaces boom")
	for name, mutate := range map[string]func(*fakeSpaces){
		"personal":     func(s *fakeSpaces) { s.personalErr = boom },
		"space_member": func(s *fakeSpaces) { s.spaceMemberErr = boom },
		"user_spaces":  func(s *fakeSpaces) { s.listErr = boom },
	} {
		t.Run("err_"+name, func(t *testing.T) {
			fs := &fakeSpaces{personal: map[string]string{"alice": "personal_alice"}}
			mutate(fs)
			s, _ := facade4cockpit.NewService(facade4cockpit.Config{DB: db, Pepper: testPepper(), Clock: clock, Spaces: fs})
			if _, err := s.ListViewerSpaces(ctx, "alice"); !errors.Is(err, boom) {
				t.Fatalf("expected boom, got %v", err)
			}
		})
	}
}

func TestGetSpaceFleetPersonalTeamLevelsAuthorisationAndStates(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := newProtectedMemoryDB(t)
	baseTime := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	clock := newFakeClock(baseTime)

	spaces := &fakeSpaces{
		personal: map[string]string{
			"alice":  "personal_alice",
			"bob":    "personal_bob",
			"carol":  "personal_carol",
			"former": "personal_former",
		},
		personalTitles: map[string]string{
			"alice": "Alice Personal",
		},
		displayNames: map[string]string{
			"alice":  "Alice",
			"bob":    "Bob",
			"carol":  "Carol",
			"viewer": "Spectator Sam",
			"former": "Former Member",
		},
		spaces: map[string][]facade4cockpit.SpaceSummary{
			"alice": {
				{SpaceID: "team_eng", SpaceType: coretypes.SpaceTypeTeam, Title: "Engineering", Role: const4contactus.SpaceMemberRoleOwner, RequestedLevel: cockpit.ShareFull},
				{SpaceID: "corp_sec", SpaceType: coretypes.SpaceTypeCompany, Title: "Acme Corp", Role: const4contactus.SpaceMemberRoleAdmin, RequireShareConfirmation: true, RequestedLevel: cockpit.ShareRepositories},
				{SpaceID: "family_1", SpaceType: coretypes.SpaceTypeFamily, Title: "Family", Role: const4contactus.SpaceMemberRoleOwner},
			},
			"bob": {
				{SpaceID: "team_eng", SpaceType: coretypes.SpaceTypeTeam, Title: "Engineering", Role: const4contactus.SpaceMemberRoleContributor, RequestedLevel: cockpit.ShareFull},
			},
			"carol": {
				{SpaceID: "team_eng", SpaceType: coretypes.SpaceTypeTeam, Title: "Engineering", Role: const4contactus.SpaceMemberRoleContributor, RequestedLevel: cockpit.ShareFull},
			},
			"viewer": {
				{SpaceID: "team_eng", SpaceType: coretypes.SpaceTypeTeam, Title: "Engineering", Role: const4contactus.SpaceMemberRoleSpectator},
			},
			"excluded_user": {
				{SpaceID: "team_eng", SpaceType: coretypes.SpaceTypeTeam, Title: "Engineering", Role: const4contactus.SpaceMemberRoleExcluded},
			},
			"former": {
				{SpaceID: "team_eng", SpaceType: coretypes.SpaceTypeTeam, Title: "Engineering", Role: const4contactus.SpaceMemberRoleContributor},
			},
		},
	}

	svc, err := facade4cockpit.NewService(facade4cockpit.Config{
		DB:     db,
		Pepper: testPepper(),
		Clock:  clock,
		Spaces: spaces,
	})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	// Pre-checks: unauthorized, not configured, empty spaceID, unknown/forbidden spaces.
	if _, err := svc.GetSpaceFleet(ctx, "", "team_eng"); !errors.Is(err, facade4cockpit.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
	noSpacesSvc, _ := facade4cockpit.NewService(facade4cockpit.Config{DB: db, Pepper: testPepper(), Clock: clock})
	if _, err := noSpacesSvc.GetSpaceFleet(ctx, "alice", "team_eng"); !errors.Is(err, facade4cockpit.ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured, got %v", err)
	}
	for _, tc := range []struct {
		user, space string
	}{
		{"alice", ""},
		{"alice", "no_such_space"},
		{"alice", "family_1"},
		{"alice", "personal_bob"},
		{"excluded_user", "team_eng"},
		{"stranger", "team_eng"},
	} {
		if _, err := svc.GetSpaceFleet(ctx, tc.user, tc.space); !errors.Is(err, facade4cockpit.ErrNotFound) {
			t.Fatalf("GetSpaceFleet(%q, %q) = %v, want ErrNotFound", tc.user, tc.space, err)
		}
	}

	fullEnv, reposEnv := makeTestEnvelopes()
	const tkID = "0123456789abcdef"

	// Machine 1 (Alice): full machine shared at repositories into team_eng, pending in corp_sec.
	const mAliceFull = "aaaa0000000000000000000000000001"
	tokAliceFull := enrollMachine(t, svc, "alice", mAliceFull, "macbook", cockpit.LevelFull, []facade4cockpit.DecideShare{
		{SpaceID: "team_eng", Level: cockpit.ShareRepositories},
		{SpaceID: "corp_sec", Level: cockpit.ShareRepositories},
	})
	authAliceFull, _ := svc.AuthenticateMachine(ctx, tokAliceFull, cockpit.ScopeSnapshotPublish)
	if _, err := svc.PublishSnapshot(ctx, authAliceFull, cockpit.SnapshotRequest{
		SchemaVersion:        cockpit.SchemaVersion,
		Detail:               cockpit.LevelFull,
		TaskKeyID:            tkID,
		ObservedAt:           clock.Now(),
		Hash:                 testHash("alice-full"),
		Envelope:             fullEnv,
		RepositoriesEnvelope: reposEnv,
	}); err != nil {
		t.Fatalf("publish alice full: %v", err)
	}
	hbAliceFull, _ := svc.AuthenticateMachine(ctx, tokAliceFull, cockpit.ScopeHeartbeatWrite)
	if err := svc.RecordHeartbeat(ctx, hbAliceFull, cockpit.HeartbeatRequest{
		SchemaVersion:   cockpit.SchemaVersion,
		ObservedAt:      clock.Now(),
		WBVersion:       "0.212.0",
		IntervalSeconds: 60,
	}); err != nil {
		t.Fatalf("hb alice full: %v", err)
	}

	// Machine 2 (Alice): old full snapshot WITHOUT repositories copy, shared at repositories.
	const mAliceOldFull = "aaaa0000000000000000000000000002"
	tokAliceOld := enrollMachine(t, svc, "alice", mAliceOldFull, "legacy-box", cockpit.LevelFull, []facade4cockpit.DecideShare{
		{SpaceID: "team_eng", Level: cockpit.ShareRepositories},
	})
	authAliceOld, _ := svc.AuthenticateMachine(ctx, tokAliceOld, cockpit.ScopeSnapshotPublish)
	if _, err := svc.PublishSnapshot(ctx, authAliceOld, cockpit.SnapshotRequest{
		SchemaVersion: cockpit.SchemaVersion,
		Detail:        cockpit.LevelFull,
		ObservedAt:    clock.Now(),
		Hash:          testHash("alice-old-full"),
		Envelope:      fullEnv,
	}); err != nil {
		t.Fatalf("publish alice old full: %v", err)
	}

	// Machine 3 (Alice): repositories machine with no snapshot yet (to test personal no-snap & sorting).
	const mAliceNoSnap = "aaaa0000000000000000000000000003"
	_ = enrollMachine(t, svc, "alice", mAliceNoSnap, "macbook", cockpit.LevelRepositories, nil)

	// Machine 4 (Bob): full machine shared at summary into team_eng.
	const mBobSum = "bbbb0000000000000000000000000001"
	tokBobSum := enrollMachine(t, svc, "bob", mBobSum, "bob-laptop", cockpit.LevelFull, []facade4cockpit.DecideShare{
		{SpaceID: "team_eng", Level: cockpit.ShareSummary},
	})
	authBobSum, _ := svc.AuthenticateMachine(ctx, tokBobSum, cockpit.ScopeSnapshotPublish)
	if _, err := svc.PublishSnapshot(ctx, authBobSum, cockpit.SnapshotRequest{
		SchemaVersion:        cockpit.SchemaVersion,
		Detail:               cockpit.LevelFull,
		TaskKeyID:            tkID,
		ObservedAt:           clock.Now(),
		Hash:                 testHash("bob-sum"),
		Envelope:             fullEnv,
		RepositoriesEnvelope: reposEnv,
	}); err != nil {
		t.Fatalf("publish bob sum: %v", err)
	}

	// Machine 5 (Bob): repositories machine shared at repositories into team_eng (snapshot detail == repositories).
	const mBobRepos = "bbbb0000000000000000000000000002"
	tokBobRepos := enrollMachine(t, svc, "bob", mBobRepos, "bob-vm", cockpit.LevelRepositories, []facade4cockpit.DecideShare{
		{SpaceID: "team_eng", Level: cockpit.ShareRepositories},
	})
	authBobRepos, _ := svc.AuthenticateMachine(ctx, tokBobRepos, cockpit.ScopeSnapshotPublish)
	if _, err := svc.PublishSnapshot(ctx, authBobRepos, cockpit.SnapshotRequest{
		SchemaVersion: cockpit.SchemaVersion,
		Detail:        cockpit.LevelRepositories,
		TaskKeyID:     tkID,
		ObservedAt:    clock.Now(),
		Hash:          testHash("bob-repos"),
		Envelope:      reposEnv,
	}); err != nil {
		t.Fatalf("publish bob repos: %v", err)
	}

	// Machine 6 (Carol): full machine shared at full into team_eng, plus a revoked share.
	const mCarolFull = "cccc0000000000000000000000000001"
	tokCarolFull := enrollMachine(t, svc, "carol", mCarolFull, "carol-dev", cockpit.LevelFull, []facade4cockpit.DecideShare{
		{SpaceID: "team_eng", Level: cockpit.ShareFull},
	})
	authCarolFull, _ := svc.AuthenticateMachine(ctx, tokCarolFull, cockpit.ScopeSnapshotPublish)
	if _, err := svc.PublishSnapshot(ctx, authCarolFull, cockpit.SnapshotRequest{
		SchemaVersion: cockpit.SchemaVersion,
		Detail:        cockpit.LevelFull,
		ObservedAt:    clock.Now(),
		Hash:          testHash("carol-full"),
		Envelope:      fullEnv,
	}); err != nil {
		t.Fatalf("publish carol full: %v", err)
	}

	// Machine 7 (Carol): shared at summary without repositories copy (computes summary from full envelope).
	const mCarolSumOld = "cccc0000000000000000000000000002"
	tokCarolSumOld := enrollMachine(t, svc, "carol", mCarolSumOld, "carol-old", cockpit.LevelFull, []facade4cockpit.DecideShare{
		{SpaceID: "team_eng", Level: cockpit.ShareSummary},
	})
	authCarolSumOld, _ := svc.AuthenticateMachine(ctx, tokCarolSumOld, cockpit.ScopeSnapshotPublish)
	if _, err := svc.PublishSnapshot(ctx, authCarolSumOld, cockpit.SnapshotRequest{
		SchemaVersion: cockpit.SchemaVersion,
		Detail:        cockpit.LevelFull,
		ObservedAt:    clock.Now(),
		Hash:          testHash("carol-sum-old"),
		Envelope:      fullEnv,
	}); err != nil {
		t.Fatalf("publish carol sum old: %v", err)
	}

	// Machine 8 (Former): enrolled while member, then removed from team_eng -> must be absent!
	const mFormer = "dddd0000000000000000000000000001"
	_ = enrollMachine(t, svc, "former", mFormer, "former-box", cockpit.LevelRepositories, []facade4cockpit.DecideShare{
		{SpaceID: "team_eng", Level: cockpit.ShareRepositories},
	})
	delete(spaces.spaces, "former")

	// Seed a revoked share, an orphan share (missing machine), and an owner-without-personal-space share in team_eng.
	if err := db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		for _, sh := range []*dbo4cockpit.ShareDbo{
			{
				OwnerUserID: "alice", MachineID: "eeee0000000000000000000000000001",
				MachineKeyID: dal4cockpit.OwnerScopedMachineKey("alice", "eeee0000000000000000000000000001"),
				SpaceID:      "team_eng", Level: cockpit.ShareRepositories, State: dbo4cockpit.ShareStateRevoked,
				CreatedBy: "alice", CreatedAt: baseTime, UpdatedAt: baseTime,
			},
			{
				OwnerUserID: "alice", MachineID: "eeee0000000000000000000000000002",
				MachineKeyID: dal4cockpit.OwnerScopedMachineKey("alice", "eeee0000000000000000000000000002"),
				SpaceID:      "team_eng", Level: cockpit.ShareRepositories, State: dbo4cockpit.ShareStateActive,
				CreatedBy: "alice", CreatedAt: baseTime, UpdatedAt: baseTime,
			},
			{
				OwnerUserID: "viewer", MachineID: "eeee0000000000000000000000000003",
				MachineKeyID: dal4cockpit.OwnerScopedMachineKey("viewer", "eeee0000000000000000000000000003"),
				SpaceID:      "team_eng", Level: cockpit.ShareRepositories, State: dbo4cockpit.ShareStateActive,
				CreatedBy: "viewer", CreatedAt: baseTime, UpdatedAt: baseTime,
			},
		} {
			if err := dal4cockpit.SetShare(txCtx, tx, sh); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("seed extra shares: %v", err)
	}

	// 1. Personal space fleet for Alice: all 3 of Alice's machines, sorted by owner name -> machine name -> id.
	personalDoc, err := svc.GetSpaceFleet(ctx, "alice", "personal_alice")
	if err != nil {
		t.Fatalf("GetSpaceFleet(personal_alice): %v", err)
	}
	if personalDoc.SchemaVersion != cockpit.SchemaVersion || personalDoc.Space.Type != coretypes.SpaceTypePersonal || personalDoc.Space.Title != "Alice Personal" {
		t.Fatalf("unexpected personal space metadata: %+v", personalDoc.Space)
	}
	if len(personalDoc.Machines) != 3 {
		t.Fatalf("expected 3 personal machines, got %d", len(personalDoc.Machines))
	}
	// Order: legacy-box, macbook (mAliceFull), macbook (mAliceNoSnap).
	if personalDoc.Machines[0].MachineID != mAliceOldFull || personalDoc.Machines[1].MachineID != mAliceFull || personalDoc.Machines[2].MachineID != mAliceNoSnap {
		t.Fatalf("unexpected personal machine sort order: %+v", []string{personalDoc.Machines[0].MachineID, personalDoc.Machines[1].MachineID, personalDoc.Machines[2].MachineID})
	}
	// mAliceFull at full includes secret task/branch verbatim.
	if personalDoc.Machines[1].EffectiveLevel != cockpit.ShareFull || !strings.Contains(string(personalDoc.Machines[1].Fleet), "secret-task-alpha") {
		t.Fatalf("personal full machine must serve full envelope: level=%s fleet=%s", personalDoc.Machines[1].EffectiveLevel, string(personalDoc.Machines[1].Fleet))
	}
	// Verify summary counts!
	wantSum := personalDoc.Machines[1].Summary
	if wantSum.Repositories != 4 || wantSum.RepositoriesByHost["github.com"] != 2 || wantSum.RepositoriesByHost["bitbucket.org"] != 1 ||
		len(wantSum.RepositoriesByHost) != 2 || wantSum.OpenPullRequests != 3 || wantSum.FailingChecks != 3 ||
		wantSum.AgentsByState["live"] != 1 || wantSum.AgentsByState["running"] != 2 || len(wantSum.AgentsByState) != 2 {
		t.Fatalf("unexpected summary counts: %+v", wantSum)
	}
	// Machine with no snapshot has zero summary and nil fleet.
	if len(personalDoc.Machines[2].Fleet) != 0 || !personalDoc.Machines[2].SnapshotAt.IsZero() {
		t.Fatalf("machine without snapshot should have no fleet or snapshot_at: %+v", personalDoc.Machines[2])
	}

	// 2. Pending share in corp_sec must not appear.
	corpDoc, err := svc.GetSpaceFleet(ctx, "alice", "corp_sec")
	if err != nil {
		t.Fatalf("GetSpaceFleet(corp_sec): %v", err)
	}
	if len(corpDoc.Machines) != 0 {
		t.Fatalf("pending share must not appear in corp_sec, got %+v", corpDoc.Machines)
	}

	// 3. Team space read by spectator viewer: 6 active machines from active members, sorted by owner name, machine name, id.
	teamDoc, err := svc.GetSpaceFleet(ctx, "viewer", "team_eng")
	if err != nil {
		t.Fatalf("GetSpaceFleet(viewer, team_eng): %v", err)
	}
	if teamDoc.Space.ID != "team_eng" || teamDoc.Space.Type != coretypes.SpaceTypeTeam || teamDoc.Space.Title != "Engineering" {
		t.Fatalf("unexpected team space header: %+v", teamDoc.Space)
	}
	if len(teamDoc.Machines) != 6 {
		t.Fatalf("expected 6 machines in team_eng, got %d", len(teamDoc.Machines))
	}
	byID := map[string]facade4cockpit.FleetMachine{}
	for _, m := range teamDoc.Machines {
		byID[m.MachineID] = m
	}
	// Check sort order: Alice (legacy-box, macbook), Bob (bob-laptop, bob-vm), Carol (carol-dev, carol-old).
	wantOrder := []string{mAliceOldFull, mAliceFull, mBobSum, mBobRepos, mCarolFull, mCarolSumOld}
	for i, wantID := range wantOrder {
		if teamDoc.Machines[i].MachineID != wantID {
			t.Fatalf("team machine[%d] = %s, want %s", i, teamDoc.Machines[i].MachineID, wantID)
		}
	}

	// Alice macbook (full shared at repositories): served from repositories copy, no secret task/branch.
	aliceRepoEntry := byID[mAliceFull]
	if aliceRepoEntry.EffectiveLevel != cockpit.ShareRepositories || aliceRepoEntry.LevelNote != "" || len(aliceRepoEntry.Fleet) == 0 {
		t.Fatalf("unexpected alice repositories entry: %+v", aliceRepoEntry)
	}
	if strings.Contains(string(aliceRepoEntry.Fleet), "secret-task-alpha") || strings.Contains(string(aliceRepoEntry.Fleet), "secret-branch-zeta") {
		t.Fatalf("repositories share leaked full envelope fields: %s", string(aliceRepoEntry.Fleet))
	}
	if !strings.Contains(string(aliceRepoEntry.Fleet), "tk-abcdef123456") {
		t.Fatalf("repositories share missing task_key from repositories copy: %s", string(aliceRepoEntry.Fleet))
	}

	// Alice legacy-box (old full snapshot without repositories copy): degraded to summary with level_note, no fleet.
	aliceOldEntry := byID[mAliceOldFull]
	if aliceOldEntry.EffectiveLevel != cockpit.ShareSummary || aliceOldEntry.LevelNote != facade4cockpit.LevelNoteRepositoriesCopyMissing || len(aliceOldEntry.Fleet) != 0 {
		t.Fatalf("unexpected old full snapshot entry: %+v", aliceOldEntry)
	}
	if aliceOldEntry.Summary.Repositories != 4 || aliceOldEntry.Summary.OpenPullRequests != 3 || aliceOldEntry.Summary.FailingChecks != 3 {
		t.Fatalf("old full snapshot summary wrong: %+v", aliceOldEntry.Summary)
	}

	// Bob bob-laptop (shared at summary): counts only, no fleet, no repo identity anywhere in entry JSON.
	bobSumEntry := byID[mBobSum]
	if bobSumEntry.EffectiveLevel != cockpit.ShareSummary || len(bobSumEntry.Fleet) != 0 || bobSumEntry.LevelNote != "" {
		t.Fatalf("unexpected bob summary entry: %+v", bobSumEntry)
	}
	bobRaw, _ := json.Marshal(bobSumEntry)
	for _, forbidden := range []string{"secret-repo-one", "secret-repo-two", "billing-api", "unhosted", "secret-task-alpha", "secret-branch-zeta", "tk-abcdef123456", `"fleet"`, "at_risk_by_code"} {
		if strings.Contains(string(bobRaw), forbidden) {
			t.Fatalf("summary entry leaked %q: %s", forbidden, string(bobRaw))
		}
	}

	// Bob bob-vm (repositories machine shared at repositories): served directly from EnvelopeGzip.
	bobReposEntry := byID[mBobRepos]
	if bobReposEntry.EffectiveLevel != cockpit.ShareRepositories || len(bobReposEntry.Fleet) == 0 {
		t.Fatalf("unexpected bob repos entry: %+v", bobReposEntry)
	}

	// Carol carol-dev (full shared at full): served with full fleet.
	carolFullEntry := byID[mCarolFull]
	if carolFullEntry.EffectiveLevel != cockpit.ShareFull || !strings.Contains(string(carolFullEntry.Fleet), "secret-task-alpha") {
		t.Fatalf("unexpected carol full entry: %+v", carolFullEntry)
	}

	// Carol carol-old (full without repos copy, shared at summary): summary only, no level_note.
	carolSumOld := byID[mCarolSumOld]
	if carolSumOld.EffectiveLevel != cockpit.ShareSummary || carolSumOld.LevelNote != "" || len(carolSumOld.Fleet) != 0 || carolSumOld.Summary.Repositories != 4 {
		t.Fatalf("unexpected carol summary old entry: %+v", carolSumOld)
	}

	// 4. Test every cockpit_state transition using fake clock on Alice's macbook (interval=60s).
	// At t=0: online (0s <= 120s).
	if aliceRepoEntry.CockpitState != facade4cockpit.CockpitStateOnline {
		t.Fatalf("at t=0 want online, got %q", aliceRepoEntry.CockpitState)
	}
	// Advance 120s (exact 2x boundary): still online.
	clock.Advance(120 * time.Second)
	docAt120, _ := svc.GetSpaceFleet(ctx, "alice", "personal_alice")
	if findMachine(t, docAt120, mAliceFull).CockpitState != facade4cockpit.CockpitStateOnline {
		t.Fatalf("at 2x interval boundary want online")
	}
	// Advance 1s (121s > 120s): stale.
	clock.Advance(time.Second)
	docAt121, _ := svc.GetSpaceFleet(ctx, "alice", "personal_alice")
	if findMachine(t, docAt121, mAliceFull).CockpitState != facade4cockpit.CockpitStateStale {
		t.Fatalf("past 2x interval want stale, got %q", findMachine(t, docAt121, mAliceFull).CockpitState)
	}
	// Advance past 24h: offline.
	clock.Advance(24 * time.Hour)
	docAt24h, _ := svc.GetSpaceFleet(ctx, "alice", "personal_alice")
	if findMachine(t, docAt24h, mAliceFull).CockpitState != facade4cockpit.CockpitStateOffline {
		t.Fatalf("past 24h want offline, got %q", findMachine(t, docAt24h, mAliceFull).CockpitState)
	}
	// Machine with never-sent heartbeat is offline.
	if findMachine(t, docAt24h, mAliceOldFull).CockpitState != facade4cockpit.CockpitStateOffline {
		t.Fatalf("zero heartbeat want offline")
	}
	// Heartbeat with default interval (IntervalSeconds=0 -> default 300s -> 2x = 600s).
	hbBob, _ := svc.AuthenticateMachine(ctx, tokBobRepos, cockpit.ScopeHeartbeatWrite)
	_ = svc.RecordHeartbeat(ctx, hbBob, cockpit.HeartbeatRequest{
		SchemaVersion: cockpit.SchemaVersion,
		ObservedAt:    clock.Now(),
		WBVersion:     "0.212.0",
	})
	clock.Advance(599 * time.Second)
	teamDefaultOnline, _ := svc.GetSpaceFleet(ctx, "viewer", "team_eng")
	if findMachine(t, teamDefaultOnline, mBobRepos).CockpitState != facade4cockpit.CockpitStateOnline {
		t.Fatalf("within default 600s want online")
	}
	clock.Advance(2 * time.Second)
	teamDefaultStale, _ := svc.GetSpaceFleet(ctx, "viewer", "team_eng")
	if findMachine(t, teamDefaultStale, mBobRepos).CockpitState != facade4cockpit.CockpitStateStale {
		t.Fatalf("past default 600s want stale")
	}
	// Heartbeat with LastError -> cockpit_state=error, cockpit_error set.
	_ = svc.RecordHeartbeat(ctx, hbAliceFull, cockpit.HeartbeatRequest{
		SchemaVersion: cockpit.SchemaVersion,
		ObservedAt:    clock.Now(),
		WBVersion:     "0.212.0",
		LastError:     cockpit.ErrorRateLimited,
	})
	docErrState, _ := svc.GetSpaceFleet(ctx, "alice", "personal_alice")
	errMachine := findMachine(t, docErrState, mAliceFull)
	if errMachine.CockpitState != facade4cockpit.CockpitStateError || errMachine.CockpitError != string(cockpit.ErrorRateLimited) {
		t.Fatalf("want error state with rate_limited, got state=%q err=%q", errMachine.CockpitState, errMachine.CockpitError)
	}

	// 5. Machine upgraded to full on reconnect while latest snapshot is still repositories detail:
	// effective_level drops honestly to repositories.
	tokBobUpgrade := enrollMachine(t, svc, "bob", mBobRepos, "bob-vm", cockpit.LevelFull, nil)
	_ = tokBobUpgrade
	bobPersonal, err := svc.GetSpaceFleet(ctx, "bob", "personal_bob")
	if err != nil {
		t.Fatalf("GetSpaceFleet(bob, personal_bob): %v", err)
	}
	if bobPersonal.Space.Title != "Personal" {
		t.Fatalf("expected fallback Personal title, got %q", bobPersonal.Space.Title)
	}
	if upgraded := findMachine(t, bobPersonal, mBobRepos); upgraded.EffectiveLevel != cockpit.ShareRepositories {
		t.Fatalf("full machine with repositories-only snapshot must report repositories level, got %q", upgraded.EffectiveLevel)
	}
}

func findMachine(t *testing.T, doc facade4cockpit.SpaceFleetDocument, machineID string) facade4cockpit.FleetMachine {
	t.Helper()
	for _, m := range doc.Machines {
		if m.MachineID == machineID {
			return m
		}
	}
	t.Fatalf("machine %s not found in fleet document", machineID)
	return facade4cockpit.FleetMachine{}
}

func TestFleetReadRateLimitBucket(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	clock := newFakeClock(time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC))
	limiter := facade4cockpit.NewTokenBucketLimiter(clock)

	// Burst of 20 allowed immediately.
	for i := range const4cockpit.FleetReadRateLimitBurst {
		allowed, _, err := limiter.Allow(ctx, facade4cockpit.LimitFleetRead, "user-1")
		if err != nil || !allowed {
			t.Fatalf("burst request %d should be allowed: allowed=%v err=%v", i+1, allowed, err)
		}
	}
	// 21st request denied with Retry-After >= 1s.
	allowed, retry, err := limiter.Allow(ctx, facade4cockpit.LimitFleetRead, "user-1")
	if err != nil || allowed || retry < time.Second {
		t.Fatalf("21st burst request should be denied: allowed=%v retry=%v err=%v", allowed, retry, err)
	}
	// Refills at 120/min = 2/sec; advancing 10s allows another 20, up to 120 in a minute.
	totalAllowed := const4cockpit.FleetReadRateLimitBurst
	for step := 0; step < 5; step++ {
		clock.Advance(10 * time.Second)
		for range 20 {
			ok, _, err := limiter.Allow(ctx, facade4cockpit.LimitFleetRead, "user-1")
			if err != nil || !ok {
				t.Fatalf("step %d should be allowed: ok=%v err=%v", step, ok, err)
			}
			totalAllowed++
		}
	}
	if totalAllowed != const4cockpit.FleetReadRateLimitPerMinute {
		t.Fatalf("totalAllowed = %d, want %d", totalAllowed, const4cockpit.FleetReadRateLimitPerMinute)
	}
	// 121st within the minute is denied even after token refill.
	clock.Advance(5 * time.Second)
	allowed, _, _ = limiter.Allow(ctx, facade4cockpit.LimitFleetRead, "user-1")
	if allowed {
		t.Fatal("121st request within rolling minute must be denied")
	}
}

func TestGetSpaceFleetErrorAndCorruptSnapshotBranches(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	clock := newFakeClock(now)

	gzipData := func(raw []byte) []byte {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		_, _ = gz.Write(raw)
		_ = gz.Close()
		return buf.Bytes()
	}

	seedBroken := func(t *testing.T, envelopeGzip []byte) *facade4cockpit.Service {
		t.Helper()
		db := newProtectedMemoryDB(t)
		const mid = "99999999999999999999999999999999"
		mk := dal4cockpit.OwnerScopedMachineKey("alice", mid)
		if err := db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
			if err := dal4cockpit.SetMachine(txCtx, tx, "personal_alice", mk, &dbo4cockpit.MachineDbo{
				OwnerUserID: "alice", PersonalSpaceID: "personal_alice", MachineID: mid, Name: "broken",
				WBVersion: "0.212.0", OS: "linux", Arch: "amd64", Detail: cockpit.LevelFull,
				CreatedAt: now, UpdatedAt: now,
			}); err != nil {
				return err
			}
			if err := dal4cockpit.SetShare(txCtx, tx, &dbo4cockpit.ShareDbo{
				OwnerUserID: "alice", MachineID: mid, MachineKeyID: mk, SpaceID: "team_a",
				Level: cockpit.ShareFull, State: dbo4cockpit.ShareStateActive,
				CreatedBy: "alice", CreatedAt: now, UpdatedAt: now,
			}); err != nil {
				return err
			}
			return dal4cockpit.SetLatestSnapshot(txCtx, tx, "personal_alice", mk, &dbo4cockpit.SnapshotDbo{
				SchemaVersion: 1, Detail: cockpit.LevelFull, ObservedAt: now, AcceptedAt: now,
				Hash: testHash("broken"), EnvelopeGzip: envelopeGzip,
			})
		}); err != nil {
			t.Fatalf("seed broken: %v", err)
		}
		spaces := &fakeSpaces{
			personal: map[string]string{"alice": "personal_alice"},
			spaces: map[string][]facade4cockpit.SpaceSummary{
				"alice": {{SpaceID: "team_a", SpaceType: coretypes.SpaceTypeTeam, Title: "Team A", Role: const4contactus.SpaceMemberRoleOwner}},
			},
		}
		svc, _ := facade4cockpit.NewService(facade4cockpit.Config{DB: db, Pepper: testPepper(), Clock: clock, Spaces: spaces})
		return svc
	}

	// Null fleet is valid and produces empty summary + no fleet.
	nullFleetSvc := seedBroken(t, gzipData([]byte(`{"fleet":null}`)))
	doc, err := nullFleetSvc.GetSpaceFleet(ctx, "alice", "personal_alice")
	if err != nil || len(doc.Machines) != 1 || len(doc.Machines[0].Fleet) != 0 || doc.Machines[0].Summary.Repositories != 0 {
		t.Fatalf("null fleet = %+v, err=%v", doc, err)
	}

	// Corrupt gzip header, truncated gzip stream, invalid JSON, non-object fleet, invalid summary field type, oversized decoded payload.
	truncated := gzipData([]byte(`{"fleet":{}}`))
	truncated = truncated[:len(truncated)-4]
	oversizedRaw := append([]byte(`{"fleet":{"pad":"`), bytes.Repeat([]byte{'a'}, cockpit.MaxDecodedSnapshotBytes)...)
	oversizedRaw = append(oversizedRaw, []byte(`"}}`)...)

	for name, gzBytes := range map[string][]byte{
		"bad_gzip_header":    {0x1f, 0x8b, 0xff, 0xff},
		"truncated_gzip":     truncated,
		"invalid_json":       gzipData([]byte(`{bad`)),
		"non_object_fleet":   gzipData([]byte(`{"fleet":[]}`)),
		"bad_summary_schema": gzipData([]byte(`{"fleet":{"repositories":"nope"}}`)),
		"oversized_decoded":  gzipData(oversizedRaw),
	} {
		t.Run(name, func(t *testing.T) {
			s := seedBroken(t, gzBytes)
			for _, space := range []string{"personal_alice", "team_a"} {
				doc, err := s.GetSpaceFleet(ctx, "alice", space)
				if err != nil {
					t.Fatalf("%s %s: an unreadable snapshot failed the whole space: %v", space, name, err)
				}
				if len(doc.Machines) != 1 {
					t.Fatalf("%s %s: machines = %+v", space, name, doc.Machines)
				}
				m := doc.Machines[0]
				if m.LevelNote != facade4cockpit.LevelNoteSnapshotUnreadable || m.EffectiveLevel != cockpit.ShareSummary ||
					len(m.Fleet) != 0 || m.Summary.Repositories != 0 || m.Name == "" {
					t.Fatalf("%s %s: entry = %+v", space, name, m)
				}
			}
		})
	}

	// Spaces port errors in GetSpaceFleet.
	boom := errors.New("boom")
	t.Run("spaces_errors", func(t *testing.T) {
		db := newProtectedMemoryDB(t)
		const mid = "99999999999999999999999999999998"
		mk := dal4cockpit.OwnerScopedMachineKey("bob", mid)
		_ = db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
			return dal4cockpit.SetShare(txCtx, tx, &dbo4cockpit.ShareDbo{
				OwnerUserID: "bob", MachineID: mid, MachineKeyID: mk, SpaceID: "team_a",
				Level: cockpit.ShareFull, State: dbo4cockpit.ShareStateActive,
				CreatedBy: "bob", CreatedAt: now, UpdatedAt: now,
			})
		})

		// 1. PersonalSpaceID fails for viewer.
		s1, _ := facade4cockpit.NewService(facade4cockpit.Config{DB: db, Pepper: testPepper(), Clock: clock, Spaces: &fakeSpaces{personalErr: boom}})
		if _, err := s1.GetSpaceFleet(ctx, "alice", "team_a"); !errors.Is(err, boom) {
			t.Fatalf("expected boom, got %v", err)
		}
		// 2. SpaceMember fails for personal space.
		s2, _ := facade4cockpit.NewService(facade4cockpit.Config{DB: db, Pepper: testPepper(), Clock: clock, Spaces: &fakeSpaces{
			personal: map[string]string{"alice": "personal_alice"}, spaceMemberErr: boom,
		}})
		if _, err := s2.GetSpaceFleet(ctx, "alice", "personal_alice"); !errors.Is(err, boom) {
			t.Fatalf("expected boom, got %v", err)
		}
		// 3. SpaceMember fails for shared space viewer.
		if _, err := s2.GetSpaceFleet(ctx, "alice", "team_a"); !errors.Is(err, boom) {
			t.Fatalf("expected boom, got %v", err)
		}
		// 4. SpaceMember fails for share owner.
		s4, _ := facade4cockpit.NewService(facade4cockpit.Config{DB: db, Pepper: testPepper(), Clock: clock, Spaces: &fakeSpaces{
			spaceMemberFn: func(_ context.Context, userID, spaceID string) (facade4cockpit.SpaceMemberInfo, error) {
				if userID == "alice" {
					return facade4cockpit.SpaceMemberInfo{SpaceType: coretypes.SpaceTypeTeam, SpaceTitle: "Team A", Role: const4contactus.SpaceMemberRoleOwner}, nil
				}
				return facade4cockpit.SpaceMemberInfo{}, boom
			},
		}})
		if _, err := s4.GetSpaceFleet(ctx, "alice", "team_a"); !errors.Is(err, boom) {
			t.Fatalf("expected boom, got %v", err)
		}
		// 5. PersonalSpaceID fails for share owner.
		s5, _ := facade4cockpit.NewService(facade4cockpit.Config{DB: db, Pepper: testPepper(), Clock: clock, Spaces: &fakeSpaces{
			spaceMemberFn: func(_ context.Context, userID, spaceID string) (facade4cockpit.SpaceMemberInfo, error) {
				return facade4cockpit.SpaceMemberInfo{SpaceType: coretypes.SpaceTypeTeam, SpaceTitle: "Team A", Role: const4contactus.SpaceMemberRoleOwner}, nil
			},
			personal: map[string]string{"alice": "personal_alice"},
		}})
		// Trigger personalErr only on second call (owner lookup) via wrapper.
		s5Wrap, _ := facade4cockpit.NewService(facade4cockpit.Config{DB: db, Pepper: testPepper(), Clock: clock, Spaces: &ownerPersonalErrSpaces{
			fakeSpaces: s5FakeSpaces(), failForUser: "bob", err: boom,
		}})
		_ = s5
		if _, err := s5Wrap.GetSpaceFleet(ctx, "alice", "team_a"); !errors.Is(err, boom) {
			t.Fatalf("expected boom, got %v", err)
		}
	})

	// DB errors in GetSpaceFleet.
	t.Run("db_errors", func(t *testing.T) {
		baseDB := newProtectedMemoryDB(t)
		const mid = "99999999999999999999999999999997"
		mk := dal4cockpit.OwnerScopedMachineKey("alice", mid)
		_ = baseDB.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
			if err := dal4cockpit.SetMachine(txCtx, tx, "personal_alice", mk, &dbo4cockpit.MachineDbo{
				OwnerUserID: "alice", PersonalSpaceID: "personal_alice", MachineID: mid, Name: "box",
				WBVersion: "0.212.0", OS: "linux", Arch: "amd64", Detail: cockpit.LevelFull,
				CreatedAt: now, UpdatedAt: now,
			}); err != nil {
				return err
			}
			return dal4cockpit.SetShare(txCtx, tx, &dbo4cockpit.ShareDbo{
				OwnerUserID: "alice", MachineID: mid, MachineKeyID: mk, SpaceID: "team_a",
				Level: cockpit.ShareFull, State: dbo4cockpit.ShareStateActive,
				CreatedBy: "alice", CreatedAt: now, UpdatedAt: now,
			})
		})
		fs := &fakeSpaces{
			personal: map[string]string{"alice": "personal_alice"},
			spaces: map[string][]facade4cockpit.SpaceSummary{
				"alice": {{SpaceID: "team_a", SpaceType: coretypes.SpaceTypeTeam, Title: "Team A", Role: const4contactus.SpaceMemberRoleOwner}},
			},
		}
		// Query failure on ListMachines / ListShares.
		svcQ, _ := facade4cockpit.NewService(facade4cockpit.Config{DB: errQueryDB{DB: baseDB, queryErr: boom}, Pepper: testPepper(), Clock: clock, Spaces: fs})
		if _, err := svcQ.GetSpaceFleet(ctx, "alice", "personal_alice"); !errors.Is(err, boom) {
			t.Fatalf("ListMachines err = %v, want boom", err)
		}
		if _, err := svcQ.GetSpaceFleet(ctx, "alice", "team_a"); !errors.Is(err, boom) {
			t.Fatalf("ListShares err = %v, want boom", err)
		}
		// Get failure on snapshot (personal) and machine/snapshot (team).
		snapKey := dal4cockpit.NewLatestSnapshotKey("personal_alice", mk).String()
		machKey := dal4cockpit.NewMachineKey("personal_alice", mk).String()
		svcSnap, _ := facade4cockpit.NewService(facade4cockpit.Config{DB: errKeyGetDB{DB: baseDB, failKey: snapKey, err: boom}, Pepper: testPepper(), Clock: clock, Spaces: fs})
		if _, err := svcSnap.GetSpaceFleet(ctx, "alice", "personal_alice"); !errors.Is(err, boom) {
			t.Fatalf("personal GetLatestSnapshot err = %v, want boom", err)
		}
		if _, err := svcSnap.GetSpaceFleet(ctx, "alice", "team_a"); !errors.Is(err, boom) {
			t.Fatalf("team GetLatestSnapshot err = %v, want boom", err)
		}
		svcMach, _ := facade4cockpit.NewService(facade4cockpit.Config{DB: errKeyGetDB{DB: baseDB, failKey: machKey, err: boom}, Pepper: testPepper(), Clock: clock, Spaces: fs})
		if _, err := svcMach.GetSpaceFleet(ctx, "alice", "team_a"); !errors.Is(err, boom) {
			t.Fatalf("team GetMachine err = %v, want boom", err)
		}
	})
}

func s5FakeSpaces() *fakeSpaces {
	return &fakeSpaces{
		personal: map[string]string{"alice": "personal_alice"},
		spaces: map[string][]facade4cockpit.SpaceSummary{
			"alice": {{SpaceID: "team_a", SpaceType: coretypes.SpaceTypeTeam, Title: "Team A", Role: const4contactus.SpaceMemberRoleOwner}},
			"bob":   {{SpaceID: "team_a", SpaceType: coretypes.SpaceTypeTeam, Title: "Team A", Role: const4contactus.SpaceMemberRoleContributor}},
		},
	}
}

type ownerPersonalErrSpaces struct {
	*fakeSpaces
	failForUser string
	err         error
}

func (s *ownerPersonalErrSpaces) PersonalSpaceID(ctx context.Context, userID string) (string, error) {
	if userID == s.failForUser {
		return "", s.err
	}
	return s.fakeSpaces.PersonalSpaceID(ctx, userID)
}

type errQueryDB struct {
	dal.DB
	queryErr error
}

func (d errQueryDB) ExecuteQueryToRecordsReader(context.Context, dal.Query) (dal.RecordsReader, error) {
	return nil, d.queryErr
}

type errKeyGetDB struct {
	dal.DB
	failKey string
	err     error
}

func (d errKeyGetDB) Get(ctx context.Context, rec record.Record) error {
	if rec.Key().String() == d.failKey {
		return d.err
	}
	return d.DB.Get(ctx, rec)
}

// rawShare is dbo4cockpit.ShareDbo without its Validate method, so a test can
// seed a share record with a corrupt or legacy level.
type rawShare dbo4cockpit.ShareDbo

func TestPersonalSpaceReadChecksOwnershipAndSpaceType(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := newProtectedMemoryDB(t)
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	clock := newFakeClock(now)
	spaces := &fakeSpaces{
		personal: map[string]string{
			"alice": "personal_alice",
			// bob's user record carries a personal-typed brief for alice's personal space.
			"bob": "personal_alice",
			// carol's user record names a space that is authoritatively a team space.
			"carol": "team_c",
		},
		personalTypes: map[string]coretypes.SpaceType{"carol": coretypes.SpaceTypeTeam},
		// The authoritative space record lists alice alone, whatever bob's record says.
		spaceOwners:  map[string]string{"personal_alice": "alice"},
		displayNames: map[string]string{"alice": "Alice", "bob": "Bob", "carol": "Carol"},
		spaces: map[string][]facade4cockpit.SpaceSummary{
			"carol": {{SpaceID: "team_c", SpaceType: coretypes.SpaceTypeTeam, Title: "Team C", Role: const4contactus.SpaceMemberRoleSpectator}},
		},
	}
	svc, err := facade4cockpit.NewService(facade4cockpit.Config{DB: db, Pepper: testPepper(), Clock: clock, Spaces: spaces})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	const mAlice = "a1a10000000000000000000000000001"
	_ = enrollMachine(t, svc, "alice", mAlice, "alice-box", cockpit.LevelFull, nil)
	// A machine record owned by another user inside alice's personal machines collection.
	const mMallory = "a1a10000000000000000000000000002"
	if err := db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		return dal4cockpit.SetMachine(txCtx, tx, "personal_alice", dal4cockpit.OwnerScopedMachineKey("mallory", mMallory), &dbo4cockpit.MachineDbo{
			OwnerUserID: "mallory", PersonalSpaceID: "personal_alice", MachineID: mMallory, Name: "mallory-box",
			WBVersion: "0.212.0", OS: "linux", Arch: "amd64", Detail: cockpit.LevelFull,
			CreatedAt: now, UpdatedAt: now,
		})
	}); err != nil {
		t.Fatalf("seed foreign machine: %v", err)
	}

	// The owner sees only their own machine.
	aliceDoc, err := svc.GetSpaceFleet(ctx, "alice", "personal_alice")
	if err != nil {
		t.Fatalf("GetSpaceFleet(alice): %v", err)
	}
	if len(aliceDoc.Machines) != 1 || aliceDoc.Machines[0].MachineID != mAlice || aliceDoc.Machines[0].Owner.UserID != "alice" {
		t.Fatalf("alice personal fleet must hold only her own machine: %+v", aliceDoc.Machines)
	}

	// bob's user record names alice's personal space, but the space record
	// does not list him: the space neither answers nor is listed for him.
	if _, err := svc.GetSpaceFleet(ctx, "bob", "personal_alice"); !errors.Is(err, facade4cockpit.ErrNotFound) {
		t.Fatalf("GetSpaceFleet(bob, personal_alice) = %v, want ErrNotFound", err)
	}
	bobSpaces, err := svc.ListViewerSpaces(ctx, "bob")
	if err != nil {
		t.Fatalf("ListViewerSpaces(bob): %v", err)
	}
	if len(bobSpaces.Spaces) != 0 {
		t.Fatalf("alice's personal space must not be listed for bob: %+v", bobSpaces.Spaces)
	}

	// carol's record names a team space as personal: it is read as the team
	// space it is, so the space she can list she can also read.
	carolDoc, err := svc.GetSpaceFleet(ctx, "carol", "team_c")
	if err != nil {
		t.Fatalf("GetSpaceFleet(carol, team_c): %v", err)
	}
	if carolDoc.Space.ID != "team_c" || carolDoc.Space.Type != coretypes.SpaceTypeTeam {
		t.Fatalf("carol's team space must be read as a team space: %+v", carolDoc.Space)
	}

	// A malformed space ID answers not found before anything is read: both
	// Spaces port reads fail here, so any read would surface its error instead.
	readFails := errors.New("no read may happen for a malformed space ID")
	noReads := &fakeSpaces{
		personalErrFor: map[string]error{"alice": readFails},
		spaceMemberErr: readFails,
	}
	noReadSvc, err := facade4cockpit.NewService(facade4cockpit.Config{DB: db, Pepper: testPepper(), Clock: clock, Spaces: noReads})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	for _, bad := range []string{"a-b", "a.b", "has space", strings.Repeat("x", 31)} {
		if _, err := noReadSvc.GetSpaceFleet(ctx, "alice", bad); !errors.Is(err, facade4cockpit.ErrNotFound) {
			t.Fatalf("GetSpaceFleet(alice, %q) = %v, want ErrNotFound with no read", bad, err)
		}
	}
	carolSpaces, err := svc.ListViewerSpaces(ctx, "carol")
	if err != nil {
		t.Fatalf("ListViewerSpaces(carol): %v", err)
	}
	if len(carolSpaces.Spaces) != 1 || carolSpaces.Spaces[0].ID != "team_c" || carolSpaces.Spaces[0].Personal ||
		carolSpaces.Spaces[0].Type != coretypes.SpaceTypeTeam || carolSpaces.Spaces[0].Role != const4contactus.SpaceMemberRoleSpectator {
		t.Fatalf("carol's team space must be listed as a team space only: %+v", carolSpaces.Spaces)
	}
}

// Fleet reads treat ErrPersonalSpaceUnavailable as "no personal space"
// (fleet_personal_unavailable_test.go); enrolment must still fail closed.
func TestEnrolmentFailsClosedOnUnavailablePersonalSpace(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := newProtectedMemoryDB(t)
	clock := newFakeClock(time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC))
	unavailable := fmt.Errorf("%w: archived", facade4cockpit.ErrPersonalSpaceUnavailable)
	spaces := &fakeSpaces{
		personal:       map[string]string{"alice": "personal_alice"},
		personalErrFor: map[string]error{"alice": unavailable},
	}
	svc, err := facade4cockpit.NewService(facade4cockpit.Config{DB: db, Pepper: testPepper(), Clock: clock, Spaces: spaces})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	start, err := svc.ConnectStart(ctx, startReq("a2a20000000000000000000000000002", cockpit.LevelFull, ""))
	if err != nil {
		t.Fatalf("ConnectStart: %v", err)
	}
	if _, err := svc.GetGrantForApproval(ctx, "alice", start.UserCode); !errors.Is(err, facade4cockpit.ErrPersonalSpaceUnavailable) {
		t.Fatalf("GetGrantForApproval = %v, want ErrPersonalSpaceUnavailable", err)
	}
}

func TestFleetReadInvalidStoredShareLevelFailsClosed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := newProtectedMemoryDB(t)
	clock := newFakeClock(time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC))
	spaces := &fakeSpaces{
		personal:     map[string]string{"alice": "personal_alice"},
		displayNames: map[string]string{"alice": "Alice"},
		spaces: map[string][]facade4cockpit.SpaceSummary{
			"alice": {{SpaceID: "team_a", SpaceType: coretypes.SpaceTypeTeam, Title: "Team A", Role: const4contactus.SpaceMemberRoleOwner, RequestedLevel: cockpit.ShareFull}},
		},
	}
	svc, err := facade4cockpit.NewService(facade4cockpit.Config{DB: db, Pepper: testPepper(), Clock: clock, Spaces: spaces})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	const mid = "a3a30000000000000000000000000001"
	tok := enrollMachine(t, svc, "alice", mid, "alice-box", cockpit.LevelFull, []facade4cockpit.DecideShare{{SpaceID: "team_a", Level: cockpit.ShareFull}})
	auth, _ := svc.AuthenticateMachine(ctx, tok, cockpit.ScopeSnapshotPublish)
	fullEnv, reposEnv := makeTestEnvelopes()
	if _, err := svc.PublishSnapshot(ctx, auth, cockpit.SnapshotRequest{
		SchemaVersion: cockpit.SchemaVersion, Detail: cockpit.LevelFull, TaskKeyID: "0123456789abcdef",
		ObservedAt: clock.Now(), Hash: testHash("invalid-level"), Envelope: fullEnv, RepositoriesEnvelope: reposEnv,
	}); err != nil {
		t.Fatalf("PublishSnapshot: %v", err)
	}
	mk := dal4cockpit.OwnerScopedMachineKey("alice", mid)

	for _, level := range []cockpit.ShareLevel{"", "bogus"} {
		t.Run("level_"+string(level), func(t *testing.T) {
			if err := db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
				sh, _, err := dal4cockpit.GetShare(txCtx, tx, "team_a", mk)
				if err != nil {
					return err
				}
				sh.Level = level
				return tx.Set(txCtx, record.NewRecordWithData(dal4cockpit.NewShareKey("team_a", mk), (*rawShare)(sh)))
			}); err != nil {
				t.Fatalf("seed share level %q: %v", level, err)
			}
			doc, err := svc.GetSpaceFleet(ctx, "alice", "team_a")
			if err != nil || len(doc.Machines) != 1 {
				t.Fatalf("GetSpaceFleet = %+v, %v", doc, err)
			}
			m := doc.Machines[0]
			if m.EffectiveLevel != cockpit.ShareSummary || len(m.Fleet) != 0 || m.Summary.Repositories != 4 {
				t.Fatalf("invalid stored level %q must be served at summary: %+v", level, m)
			}
		})
	}

	// The approval preselect keeps its repositories default for an invalid request.
	if got := facade4cockpit.MinShareLevel("", cockpit.LevelFull); got != cockpit.ShareRepositories {
		t.Fatalf("MinShareLevel(\"\", full) = %q, want repositories", got)
	}
	if got := facade4cockpit.ReadShareLevel(cockpit.ShareFull, cockpit.LevelRepositories); got != cockpit.ShareRepositories {
		t.Fatalf("ReadShareLevel(full, repositories) = %q, want repositories", got)
	}
}

func TestCockpitStateFreshnessErrorAndRevoked(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := newProtectedMemoryDB(t)
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	clock := newFakeClock(now)
	spaces := &fakeSpaces{
		personal:     map[string]string{"alice": "personal_alice"},
		displayNames: map[string]string{"alice": "Alice"},
		spaces: map[string][]facade4cockpit.SpaceSummary{
			"alice": {{SpaceID: "team_a", SpaceType: coretypes.SpaceTypeTeam, Title: "Team A", Role: const4contactus.SpaceMemberRoleOwner, RequestedLevel: cockpit.ShareSummary}},
		},
	}
	svc, err := facade4cockpit.NewService(facade4cockpit.Config{DB: db, Pepper: testPepper(), Clock: clock, Spaces: spaces})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	share := []facade4cockpit.DecideShare{{SpaceID: "team_a", Level: cockpit.ShareSummary}}
	const mErr = "a4a40000000000000000000000000001"
	const mOK = "a4a40000000000000000000000000002"
	tokErr := enrollMachine(t, svc, "alice", mErr, "err-box", cockpit.LevelFull, share)
	tokOK := enrollMachine(t, svc, "alice", mOK, "ok-box", cockpit.LevelFull, share)
	heartbeat := func(tok string, lastError cockpit.ErrorCode) {
		t.Helper()
		auth, err := svc.AuthenticateMachine(ctx, tok, cockpit.ScopeHeartbeatWrite)
		if err != nil {
			t.Fatalf("AuthenticateMachine: %v", err)
		}
		if err := svc.RecordHeartbeat(ctx, auth, cockpit.HeartbeatRequest{
			SchemaVersion: cockpit.SchemaVersion, ObservedAt: clock.Now(), WBVersion: "0.212.0",
			IntervalSeconds: 60, LastError: lastError,
		}); err != nil {
			t.Fatalf("RecordHeartbeat: %v", err)
		}
	}
	states := func(space string) map[string]facade4cockpit.FleetMachine {
		t.Helper()
		doc, err := svc.GetSpaceFleet(ctx, "alice", space)
		if err != nil {
			t.Fatalf("GetSpaceFleet(%s): %v", space, err)
		}
		out := map[string]facade4cockpit.FleetMachine{}
		for _, m := range doc.Machines {
			out[m.MachineID] = m
		}
		return out
	}
	expect := func(step string, want map[string]facade4cockpit.CockpitState) {
		t.Helper()
		for _, space := range []string{"personal_alice", "team_a"} {
			got := states(space)
			for id, w := range want {
				if got[id].CockpitState != w {
					t.Fatalf("%s: %s in %s cockpit_state = %q, want %q", step, id, space, got[id].CockpitState, w)
				}
			}
		}
	}

	// Never sent a heartbeat: offline.
	expect("no heartbeat", map[string]facade4cockpit.CockpitState{mErr: facade4cockpit.CockpitStateOffline, mOK: facade4cockpit.CockpitStateOffline})

	heartbeat(tokErr, cockpit.ErrorUnreachable)
	heartbeat(tokOK, "")
	expect("fresh", map[string]facade4cockpit.CockpitState{mErr: facade4cockpit.CockpitStateError, mOK: facade4cockpit.CockpitStateOnline})

	clock.Advance(121 * time.Second)
	expect("past 2x interval", map[string]facade4cockpit.CockpitState{mErr: facade4cockpit.CockpitStateError, mOK: facade4cockpit.CockpitStateStale})

	// Exactly at the 24h stale window boundary the error still applies.
	clock.Advance(const4cockpit.StaleHeartbeatWindow - 121*time.Second)
	expect("at 24h", map[string]facade4cockpit.CockpitState{mErr: facade4cockpit.CockpitStateError, mOK: facade4cockpit.CockpitStateStale})

	// Past the stale window: offline, even with a last error recorded.
	clock.Advance(time.Second)
	expect("past 24h", map[string]facade4cockpit.CockpitState{mErr: facade4cockpit.CockpitStateOffline, mOK: facade4cockpit.CockpitStateOffline})
	if got := states("personal_alice")[mErr]; got.CockpitError != string(cockpit.ErrorUnreachable) {
		t.Fatalf("offline machine keeps its last cockpit_error, got %q", got.CockpitError)
	}

	// Revoked wins over error and online.
	heartbeat(tokErr, cockpit.ErrorUnreachable)
	heartbeat(tokOK, "")
	expect("fresh again", map[string]facade4cockpit.CockpitState{mErr: facade4cockpit.CockpitStateError, mOK: facade4cockpit.CockpitStateOnline})
	if _, err := svc.RevokeOwnerCredentials(ctx, "alice"); err != nil {
		t.Fatalf("RevokeOwnerCredentials: %v", err)
	}
	expect("revoked", map[string]facade4cockpit.CockpitState{mErr: facade4cockpit.CockpitStateRevoked, mOK: facade4cockpit.CockpitStateRevoked})
	// Revoked also wins over offline.
	clock.Advance(48 * time.Hour)
	expect("revoked and old", map[string]facade4cockpit.CockpitState{mErr: facade4cockpit.CockpitStateRevoked, mOK: facade4cockpit.CockpitStateRevoked})

	// A machine linked to a credential that no longer exists reads as revoked;
	// a machine with no credential yet does not.
	const mGone = "a4a40000000000000000000000000003"
	const mNoCred = "a4a40000000000000000000000000004"
	t1 := clock.Now()
	if err := db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		for id, digest := range map[string]string{mGone: "no-such-credential", mNoCred: ""} {
			if err := dal4cockpit.SetMachine(txCtx, tx, "personal_alice", dal4cockpit.OwnerScopedMachineKey("alice", id), &dbo4cockpit.MachineDbo{
				OwnerUserID: "alice", PersonalSpaceID: "personal_alice", MachineID: id, Name: "seeded",
				WBVersion: "0.212.0", OS: "linux", Arch: "amd64", Detail: cockpit.LevelFull,
				CredentialDigest: digest, LastHeartbeatAt: t1, HeartbeatIntervalSeconds: 60,
				CreatedAt: t1, UpdatedAt: t1,
			}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("seed machines: %v", err)
	}
	got := states("personal_alice")
	if got[mGone].CockpitState != facade4cockpit.CockpitStateRevoked || got[mNoCred].CockpitState != facade4cockpit.CockpitStateOnline {
		t.Fatalf("missing credential = %q (want revoked), no credential = %q (want online)", got[mGone].CockpitState, got[mNoCred].CockpitState)
	}

	// A failed credential read fails the request on both read paths.
	boom := errors.New("boom")
	credKey := dal4cockpit.NewCredentialKey("no-such-credential").String()
	failing, _ := facade4cockpit.NewService(facade4cockpit.Config{DB: errKeyGetDB{DB: db, failKey: credKey, err: boom}, Pepper: testPepper(), Clock: clock, Spaces: spaces})
	if _, err := failing.GetSpaceFleet(ctx, "alice", "personal_alice"); !errors.Is(err, boom) {
		t.Fatalf("personal credential read err = %v, want boom", err)
	}
	if err := db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		return dal4cockpit.SetShare(txCtx, tx, &dbo4cockpit.ShareDbo{
			OwnerUserID: "alice", MachineID: mGone, MachineKeyID: dal4cockpit.OwnerScopedMachineKey("alice", mGone), SpaceID: "team_a",
			Level: cockpit.ShareSummary, State: dbo4cockpit.ShareStateActive, CreatedBy: "alice", CreatedAt: t1, UpdatedAt: t1,
		})
	}); err != nil {
		t.Fatalf("seed share: %v", err)
	}
	if _, err := failing.GetSpaceFleet(ctx, "alice", "team_a"); !errors.Is(err, boom) {
		t.Fatalf("team credential read err = %v, want boom", err)
	}
}

// A failed membership read of the requested shared space fails the request,
// after the viewer's own personal space was resolved without error.
func TestSharedSpaceReadFailsWhenMembershipReadFails(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := newProtectedMemoryDB(t)
	boom := errors.New("membership read failed")
	base := &fakeSpaces{personal: map[string]string{"alice": "personal_alice"}}
	spaces := &fakeSpaces{
		personal: base.personal,
		spaceMemberFn: func(ctx context.Context, userID, spaceID string) (facade4cockpit.SpaceMemberInfo, error) {
			if spaceID == "team_x" {
				return facade4cockpit.SpaceMemberInfo{}, boom
			}
			return base.SpaceMember(ctx, userID, spaceID)
		},
	}
	svc, err := facade4cockpit.NewService(facade4cockpit.Config{DB: db, Pepper: testPepper(), Clock: newFakeClock(time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)), Spaces: spaces})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	if _, err := svc.GetSpaceFleet(ctx, "alice", "team_x"); !errors.Is(err, boom) {
		t.Fatalf("GetSpaceFleet(alice, team_x) = %v, want the membership read error", err)
	}
}
