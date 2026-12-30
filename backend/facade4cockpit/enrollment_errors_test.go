package facade4cockpit_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-dev/cockpit/backend/const4cockpit"
	"github.com/sneat-dev/cockpit/backend/dal4cockpit"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
	"github.com/sneat-dev/wb/api/cockpit"
)

const testMachineID = "d123456789abcdef0123456789abcdef"

var teamAlphaFull = facade4cockpit.DecideShare{SpaceID: "team_alpha", Level: cockpit.ShareFull}

func approveGrant(t *testing.T, svc *facade4cockpit.Service, detail cockpit.Level, shares ...facade4cockpit.DecideShare) cockpit.ConnectStartResponse {
	t.Helper()
	started, err := svc.ConnectStart(t.Context(), startReq(testMachineID, detail, ""))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.DecideGrant(t.Context(), "u1", facade4cockpit.DecideGrantRequest{UserCode: started.UserCode, Approve: true, Shares: shares}); err != nil {
		t.Fatal(err)
	}
	return started
}

func connectAuthenticated(t *testing.T, svc *facade4cockpit.Service, shares ...facade4cockpit.DecideShare) (*facade4cockpit.AuthMachine, string) {
	t.Helper()
	started := approveGrant(t, svc, cockpit.LevelFull, shares...)
	token, err := svc.ConnectToken(t.Context(), cockpit.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || token.Error != "" {
		t.Fatalf("pickup: %+v, %v", token, err)
	}
	auth, err := svc.AuthenticateMachine(t.Context(), token.Credential, cockpit.ScopeMachineReadSelf)
	if err != nil {
		t.Fatal(err)
	}
	return auth, token.Credential
}

func inTx(t *testing.T, db dal.DB, fn dal.RWTxWorker) {
	t.Helper()
	if err := db.RunReadwriteTransaction(t.Context(), fn); err != nil {
		t.Fatal(err)
	}
}

// rawGrant and rawModule have no Validate method, so a test can store what another
// writer or an older version might have left behind.
type (
	rawGrant  dbo4cockpit.GrantDbo
	rawModule dbo4cockpit.SpaceModuleDbo
)

func updateGrant(t *testing.T, db dal.DB, deviceCode string, change func(*dbo4cockpit.GrantDbo)) {
	t.Helper()
	inTx(t, db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		grant, found, err := dal4cockpit.GetGrant(ctx, tx, facade4cockpit.Digest(testPepper(), deviceCode))
		if err != nil || !found {
			t.Fatalf("grant: found=%v err=%v", found, err)
		}
		change(grant)
		return tx.Set(ctx, record.NewRecordWithData(dal4cockpit.NewGrantKey(grant.DeviceCodeDigest), (*rawGrant)(grant)))
	})
}

func updateMachine(t *testing.T, db dal.DB, change func(*dbo4cockpit.MachineDbo)) {
	t.Helper()
	key := dal4cockpit.OwnerScopedMachineKey("u1", testMachineID)
	inTx(t, db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		machine, found, err := dal4cockpit.GetMachine(ctx, tx, "personal_u1", key)
		if err != nil || !found {
			t.Fatalf("machine: found=%v err=%v", found, err)
		}
		change(machine)
		return dal4cockpit.SetMachine(ctx, tx, "personal_u1", key, machine)
	})
}

// sweepRandomFaults exhausts the random source after 0, 1, 2, ... bytes and expects
// each failure to surface and to leave the database as it was.
func sweepRandomFaults(t *testing.T, seed func(t *testing.T, svc *facade4cockpit.Service) func(*facade4cockpit.Service) error) {
	t.Helper()
	for budget := 0; ; budget += 16 {
		svc, db, clock, _ := newTestService(t)
		run := seed(t, svc)
		auditBefore := machineSnapshot(t, db)
		limited, _, _, _ := newTestService(t, func(c *facade4cockpit.Config) {
			c.DB, c.Clock, c.Rand = db, clock, &limitedReader{left: budget}
		})
		err := run(limited)
		if err == nil {
			if budget == 0 {
				t.Fatal("run used no random data")
			}
			return
		}
		if !errors.Is(err, errInjected) {
			t.Fatalf("budget %d: got %v", budget, err)
		}
		if after := machineSnapshot(t, db); !reflect.DeepEqual(auditBefore, after) {
			t.Fatalf("budget %d: a failed transaction changed the machine: %+v -> %+v", budget, auditBefore, after)
		}
	}
}

func machineSnapshot(t *testing.T, db dal.DB) *dbo4cockpit.MachineDbo {
	t.Helper()
	machine, _, err := dal4cockpit.GetMachine(t.Context(), db, "personal_u1", dal4cockpit.OwnerScopedMachineKey("u1", testMachineID))
	if err != nil {
		t.Fatal(err)
	}
	return machine
}

func TestRandomFailuresAbortTransactions(t *testing.T) {
	t.Parallel()
	for name, seed := range map[string]func(*testing.T, *facade4cockpit.Service) func(*facade4cockpit.Service) error{
		"reconnect with lowered and new shares": func(t *testing.T, svc *facade4cockpit.Service) func(*facade4cockpit.Service) error {
			connectAuthenticated(t, svc, teamAlphaFull)
			started, err := svc.ConnectStart(t.Context(), startReq(testMachineID, cockpit.LevelRepositories, ""))
			if err != nil {
				t.Fatal(err)
			}
			return func(svc *facade4cockpit.Service) error {
				_, err := svc.DecideGrant(t.Context(), "u1", facade4cockpit.DecideGrantRequest{UserCode: started.UserCode, Approve: true,
					Shares: []facade4cockpit.DecideShare{{SpaceID: "corp_beta", Level: cockpit.ShareRepositories}}})
				return err
			}
		},
		"publish snapshot": func(t *testing.T, svc *facade4cockpit.Service) func(*facade4cockpit.Service) error {
			auth, _ := connectAuthenticated(t, svc)
			return func(svc *facade4cockpit.Service) error {
				_, err := svc.PublishSnapshot(t.Context(), auth, cockpit.SnapshotRequest{SchemaVersion: 1, Detail: cockpit.LevelFull,
					ObservedAt: time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC), Hash: testHash("s"), Envelope: json.RawMessage(`{"fleet":{}}`)})
				return err
			}
		},
		"disconnect a shared machine": func(t *testing.T, svc *facade4cockpit.Service) func(*facade4cockpit.Service) error {
			auth, _ := connectAuthenticated(t, svc, teamAlphaFull)
			return func(svc *facade4cockpit.Service) error { return svc.DisconnectMachine(t.Context(), auth) }
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sweepRandomFaults(t, seed)
		})
	}
}

func TestConnectTokenStorageFaults(t *testing.T) {
	t.Parallel()
	inactive := func(c *facade4cockpit.Config) {
		c.Accounts = &fakeAccounts{inactive: map[string]bool{"u1": true}}
	}
	for name, tc := range map[string]struct {
		seed func(t *testing.T, svc *facade4cockpit.Service, clock *fakeClock) (deviceCode string)
		opts []configOption
		want cockpit.GrantError
	}{
		"denied and stale": {seed: func(t *testing.T, svc *facade4cockpit.Service, clock *fakeClock) string {
			started, _ := svc.ConnectStart(t.Context(), startReq(testMachineID, cockpit.LevelFull, ""))
			if _, err := svc.DecideGrant(t.Context(), "u1", facade4cockpit.DecideGrantRequest{UserCode: started.UserCode}); err != nil {
				t.Fatal(err)
			}
			clock.Advance(48 * time.Hour)
			return started.DeviceCode
		}, want: cockpit.GrantExpired},
		"pending and stale": {seed: func(t *testing.T, svc *facade4cockpit.Service, clock *fakeClock) string {
			started, _ := svc.ConnectStart(t.Context(), startReq(testMachineID, cockpit.LevelFull, ""))
			clock.Advance(48 * time.Hour)
			return started.DeviceCode
		}, want: cockpit.GrantExpired},
		"inactive owner": {seed: func(t *testing.T, svc *facade4cockpit.Service, _ *fakeClock) string {
			return approveGrant(t, svc, cockpit.LevelFull).DeviceCode
		}, opts: []configOption{inactive}, want: cockpit.GrantExpired},
		"superseded": {seed: func(t *testing.T, svc *facade4cockpit.Service, _ *fakeClock) string {
			first := approveGrant(t, svc, cockpit.LevelFull)
			approveGrant(t, svc, cockpit.LevelFull)
			return first.DeviceCode
		}, want: cockpit.GrantExpired},
		"reconnect": {seed: func(t *testing.T, svc *facade4cockpit.Service, _ *fakeClock) string {
			connectAuthenticated(t, svc)
			return approveGrant(t, svc, cockpit.LevelFull).DeviceCode
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var deviceCode string
			sweepStorageFaults(t, func(svc *facade4cockpit.Service, clock *fakeClock) error {
				deviceCode = tc.seed(t, svc, clock)
				return nil
			}, func(svc *facade4cockpit.Service, _ *fakeClock) error {
				response, err := svc.ConnectToken(t.Context(), cockpit.ConnectTokenRequest{DeviceCode: deviceCode})
				if err == nil && response.Error != tc.want {
					t.Errorf("response error %q, want %q", response.Error, tc.want)
				}
				return err
			}, tc.opts...)
		})
	}
}

func TestConnectTokenForStoredGrantStates(t *testing.T) {
	t.Parallel()
	pickupWindow := time.Duration(cockpit.MaxGrantSeconds) * time.Second
	for name, tc := range map[string]struct {
		change  func(*dbo4cockpit.GrantDbo)
		advance time.Duration
		want    cockpit.GrantError
	}{
		"legacy grant inside the window":  {func(g *dbo4cockpit.GrantDbo) { g.PickupExpiresAt = time.Time{} }, pickupWindow - time.Second, ""},
		"legacy grant outside the window": {func(g *dbo4cockpit.GrantDbo) { g.PickupExpiresAt = time.Time{} }, pickupWindow, cockpit.GrantExpired},
		"unknown state":                   {func(g *dbo4cockpit.GrantDbo) { g.State = "paused" }, 0, cockpit.GrantExpired},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc, db, clock, _ := newTestService(t)
			started := approveGrant(t, svc, cockpit.LevelFull)
			updateGrant(t, db, started.DeviceCode, tc.change)
			clock.Advance(tc.advance)
			response, err := svc.ConnectToken(t.Context(), cockpit.ConnectTokenRequest{DeviceCode: started.DeviceCode})
			if err != nil || response.Error != tc.want || (response.Credential != "") != (tc.want == "") {
				t.Fatalf("got %+v, %v; want error %q", response, err, tc.want)
			}
		})
	}
}

func TestDecideGrantRefusals(t *testing.T) {
	t.Parallel()
	svc, db, clock, spaces := newTestService(t)
	started, err := svc.ConnectStart(t.Context(), startReq(testMachineID, cockpit.LevelFull, ""))
	if err != nil {
		t.Fatal(err)
	}
	decide := func(shares ...facade4cockpit.DecideShare) error {
		_, err := svc.DecideGrant(t.Context(), "u1", facade4cockpit.DecideGrantRequest{UserCode: started.UserCode, Approve: true, Shares: shares})
		return err
	}
	spaces.personal["u1"] = "team_alpha"
	if err := decide(teamAlphaFull); !errors.Is(err, facade4cockpit.ErrInvalidSpace) {
		t.Errorf("sharing into the personal space: %v", err)
	}
	spaces.personal["u1"] = "personal_u1"
	updateGrant(t, db, started.DeviceCode, func(g *dbo4cockpit.GrantDbo) { g.Detail = "everything" })
	if err := decide(); !errors.Is(err, facade4cockpit.ErrInvalidInput) {
		t.Errorf("unknown detail level: %v", err)
	}
	updateGrant(t, db, started.DeviceCode, func(g *dbo4cockpit.GrantDbo) { g.Detail = cockpit.LevelFull })
	clock.Advance(time.Duration(cockpit.MaxGrantSeconds) * time.Second)
	if err := decide(); !errors.Is(err, facade4cockpit.ErrUnknownCode) {
		t.Errorf("expired grant: %v", err)
	}
	if machine := machineSnapshot(t, db); machine != nil {
		t.Errorf("a refused approval stored a machine: %+v", machine)
	}
}

func TestGetMachineSelfSortsShares(t *testing.T) {
	t.Parallel()
	svc, db, _, _ := newTestService(t)
	auth, _ := connectAuthenticated(t, svc, teamAlphaFull, facade4cockpit.DecideShare{SpaceID: "corp_beta", Level: cockpit.ShareSummary})
	updateMachine(t, db, func(m *dbo4cockpit.MachineDbo) { m.SharedSpaceIDs = []string{"team_alpha", "corp_beta"} })
	self, err := svc.GetMachineSelf(t.Context(), auth)
	if err != nil || len(self.Shares) != 2 || self.Shares[0].SpaceID != "corp_beta" || self.Shares[1].SpaceID != "team_alpha" {
		t.Fatalf("shares %+v, %v", self.Shares, err)
	}
}

func TestSnapshotHistoryRetentionIsCapped(t *testing.T) {
	t.Parallel()
	svc, db, clock, _ := newTestService(t)
	auth, _ := connectAuthenticated(t, svc)
	inTx(t, db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		mod := dbo4cockpit.DefaultSpaceModule(coretypes.SpaceTypePersonal, clock.Now())
		mod.SnapshotHistoryDays = const4cockpit.MaxSnapshotHistoryDays * 10
		return tx.Set(ctx, record.NewRecordWithData(dal4cockpit.NewSpaceModuleKey("personal_u1"), (*rawModule)(mod)))
	})
	if _, err := svc.PublishSnapshot(t.Context(), auth, cockpit.SnapshotRequest{SchemaVersion: 1, Detail: cockpit.LevelFull,
		ObservedAt: clock.Now(), Hash: testHash("s"), Envelope: json.RawMessage(`{"fleet":{}}`)}); err != nil {
		t.Fatal(err)
	}
	for want, days := range []int{0, const4cockpit.MaxSnapshotHistoryDays + 1} {
		clock.Advance(time.Duration(days) * 24 * time.Hour)
		if pruned, err := svc.PruneSnapshotHistory(t.Context(), "u1", "personal_u1", testMachineID); err != nil || pruned != want {
			t.Fatalf("after %d days: pruned %d, %v; want %d", days, pruned, err, want)
		}
	}
	if keys, err := dal4cockpit.ListSnapshotHistoryKeys(t.Context(), db, "personal_u1", auth.MachineKeyID); err != nil || len(keys) != 0 {
		t.Fatalf("history outlived the cap: %v, %v", keys, err)
	}
}

// preemptedDB runs before ahead of every read-write transaction, as a concurrent request would.
type preemptedDB struct {
	dal.DB
	before func()
}

func (d preemptedDB) RunReadwriteTransaction(ctx context.Context, fn dal.RWTxWorker, opts ...dal.TransactionOption) error {
	d.before()
	return d.DB.RunReadwriteTransaction(ctx, fn, opts...)
}

func TestAuthenticateMachineKeepsAConcurrentLastUsed(t *testing.T) {
	t.Parallel()
	svc, db, clock, _ := newTestService(t)
	_, credential := connectAuthenticated(t, svc)
	clock.Advance(24 * time.Hour)
	digest := facade4cockpit.Digest(testPepper(), credential)
	concurrent := clock.Now().Add(-time.Second)
	racing, _, _, _ := newTestService(t, func(c *facade4cockpit.Config) {
		c.Clock = clock
		c.DB = preemptedDB{DB: db, before: func() {
			inTx(t, db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				stored, _, err := dal4cockpit.GetCredential(ctx, tx, digest)
				if err != nil {
					return err
				}
				stored.LastUsedAt = concurrent
				return dal4cockpit.SetCredential(ctx, tx, stored)
			})
		}}
	})
	if _, err := racing.AuthenticateMachine(t.Context(), credential, cockpit.ScopeMachineReadSelf); err != nil {
		t.Fatal(err)
	}
	stored, _, err := dal4cockpit.GetCredential(t.Context(), db, digest)
	if err != nil || !stored.LastUsedAt.Equal(concurrent) {
		t.Fatalf("last used %v, %v; want the concurrent %v", stored.LastUsedAt, err, concurrent)
	}
}

func TestPreferences(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	svc, _, _, _ := newTestService(t)
	dark := dbo4cockpit.ThemePreference{Theme: "dark"}
	repo := dbo4cockpit.SavedRepository{Host: "github.com", Org: "Org", Repo: "One"}
	for _, uid := range []string{"", ".", "..", "a/b"} {
		_, getTheme := svc.GetThemePreference(ctx, uid)
		_, getRepos := svc.GetSavedRepositories(ctx, uid)
		_, change := svc.ChangeSavedRepository(ctx, uid, repo, true)
		for call, err := range map[string]error{"get theme": getTheme, "set theme": svc.SetThemePreference(ctx, uid, dark), "get repos": getRepos, "change repos": change} {
			if !errors.Is(err, facade4cockpit.ErrUnauthorized) {
				t.Errorf("%s for user %q: %v", call, uid, err)
			}
		}
	}
	if err := svc.SetThemePreference(ctx, "u1", dbo4cockpit.ThemePreference{Theme: "blue"}); !errors.Is(err, facade4cockpit.ErrInvalidInput) {
		t.Errorf("unknown theme: %v", err)
	}
	if err := svc.SetThemePreference(ctx, "u1", dark); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.GetThemePreference(ctx, "u1"); err != nil || got != dark {
		t.Errorf("stored theme: %+v, %v", got, err)
	}
	if _, err := svc.ChangeSavedRepository(ctx, "u1", dbo4cockpit.SavedRepository{Host: "example.com"}, true); !errors.Is(err, facade4cockpit.ErrInvalidInput) {
		t.Errorf("unsupported host: %v", err)
	}
	for i, step := range []struct {
		save           bool
		version, count int
	}{{true, 1, 1}, {true, 1, 1}, {false, 2, 0}, {false, 2, 0}} {
		list, err := svc.ChangeSavedRepository(ctx, "u1", repo, step.save)
		if err != nil || list.Version != int64(step.version) || len(list.Repositories) != step.count {
			t.Fatalf("step %d: %+v, %v", i, list, err)
		}
	}
}

func TestSavedRepositoriesLimit(t *testing.T) {
	t.Parallel()
	svc, db, _, _ := newTestService(t)
	full := dbo4cockpit.SavedRepositories{Version: 7, Repositories: make([]dbo4cockpit.SavedRepository, dbo4cockpit.MaxSavedRepositories)}
	inTx(t, db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return dal4cockpit.SetSavedRepositories(ctx, tx, "u1", full)
	})
	if _, err := svc.ChangeSavedRepository(t.Context(), "u1", dbo4cockpit.SavedRepository{Host: "github.com", Org: "org", Repo: "extra"}, true); !errors.Is(err, facade4cockpit.ErrSavedRepositoriesLimit) {
		t.Fatalf("got %v, want the limit", err)
	}
	if got, err := svc.GetSavedRepositories(t.Context(), "u1"); err != nil || got.Version != 7 || len(got.Repositories) != dbo4cockpit.MaxSavedRepositories {
		t.Fatalf("a refused change was stored: %+v, %v", got, err)
	}
}

func TestSavedRepositoriesStorageFaults(t *testing.T) {
	t.Parallel()
	sweepStorageFaults(t, nil, func(svc *facade4cockpit.Service, _ *fakeClock) error {
		_, err := svc.ChangeSavedRepository(t.Context(), "u1", dbo4cockpit.SavedRepository{Host: "github.com", Org: "org", Repo: "one"}, true)
		return err
	})
}
