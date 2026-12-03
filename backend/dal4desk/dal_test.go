package dal4desk_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/dalgo/recordset"
	"github.com/dal-go/record"
	"github.com/sneat-co/desk/backend/dal4desk"
	"github.com/sneat-co/desk/backend/dbo4desk"
	"github.com/sneat-dev/wb/api/desk"
)

func TestKeyPathsAndOwnerScoping(t *testing.T) {
	t.Parallel()
	const mid = "0123456789abcdef0123456789abcdef"

	k1 := dal4desk.OwnerScopedMachineKey("user-1", mid)
	k2 := dal4desk.OwnerScopedMachineKey("user-2", mid)
	if k1 == k2 {
		t.Fatalf("different owners must produce distinct machine keys: %s", k1)
	}
	if !strings.HasSuffix(k1, "_"+mid) {
		t.Fatalf("expected machine key suffix %q, got %q", "_"+mid, k1)
	}

	if got := dal4desk.NewSpaceModuleKey("team-1").String(); got != "spaces/team-1/ext/desk" {
		t.Fatalf("module key=%q", got)
	}
	if got := dal4desk.NewMachineKey("p1", k1).String(); got != "spaces/p1/ext/desk/machines/"+k1 {
		t.Fatalf("machine key=%q", got)
	}
	if got := dal4desk.NewLatestSnapshotKey("p1", k1).String(); got != "spaces/p1/ext/desk/machines/"+k1+"/snapshots/latest" {
		t.Fatalf("latest snapshot key=%q", got)
	}
	if got := dal4desk.NewSnapshotHistoryKey("p1", k1, "h1").String(); got != "spaces/p1/ext/desk/machines/"+k1+"/desk_snapshot_history/h1" {
		t.Fatalf("history key=%q", got)
	}
	if got := dal4desk.NewShareKey("team-1", k1).String(); got != "spaces/team-1/ext/desk/shares/"+k1 {
		t.Fatalf("share key=%q", got)
	}
	if got := dal4desk.NewAuditEventKey("team-1", "ev1").String(); got != "spaces/team-1/ext/desk/audit/ev1" {
		t.Fatalf("audit key=%q", got)
	}
	if got := dal4desk.NewGrantKey("gd1").String(); got != "ext/desk/desk_grants/gd1" {
		t.Fatalf("grant key=%q", got)
	}
	if got := dal4desk.NewCredentialKey("cd1").String(); got != "ext/desk/desk_credentials/cd1" {
		t.Fatalf("credential key=%q", got)
	}
}

func TestDALRoundTripCRUDAndQueries(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	const mid = "0123456789abcdef0123456789abcdef"
	mk := dal4desk.OwnerScopedMachineKey("u1", mid)

	// Missing records return found=false, err=nil.
	if _, found, err := dal4desk.GetSpaceModule(ctx, db, "p1"); err != nil || found {
		t.Fatalf("expected missing module: found=%v err=%v", found, err)
	}
	if _, found, err := dal4desk.FindGrantByUserCodeDigest(ctx, db, "missing"); err != nil || found {
		t.Fatalf("expected missing grant: found=%v err=%v", found, err)
	}

	err := db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		if err := dal4desk.SetSpaceModule(txCtx, tx, "p1", dbo4desk.DefaultSpaceModule("personal", now)); err != nil {
			return err
		}
		if err := dal4desk.SetGrant(txCtx, tx, &dbo4desk.GrantDbo{
			DeviceCodeDigest: "dg1",
			UserCodeDigest:   "ug1",
			Machine:          desk.MachineRef{ID: mid, Name: "box"},
			WBVersion:        "0.211.0",
			OS:               "linux",
			Arch:             "amd64",
			Detail:           desk.LevelRepositories,
			State:            dbo4desk.GrantStatePending,
			StartedAt:        now,
			ExpiresAt:        now.Add(10 * time.Minute),
			IntervalSeconds:  5,
			DeleteAfter:      now.Add(24 * time.Hour),
		}); err != nil {
			return err
		}
		if err := dal4desk.SetMachine(txCtx, tx, "p1", mk, &dbo4desk.MachineDbo{
			OwnerUserID:      "u1",
			PersonalSpaceID:  "p1",
			MachineID:        mid,
			Name:             "box",
			WBVersion:        "0.211.0",
			OS:               "linux",
			Arch:             "amd64",
			Detail:           desk.LevelRepositories,
			CredentialDigest: "cd1",
			CreatedAt:        now,
			UpdatedAt:        now,
		}); err != nil {
			return err
		}
		if err := dal4desk.SetShare(txCtx, tx, &dbo4desk.ShareDbo{
			OwnerUserID:  "u1",
			MachineID:    mid,
			MachineKeyID: mk,
			SpaceID:      "team-1",
			Level:        desk.ShareSummary,
			State:        dbo4desk.ShareStateActive,
			CreatedBy:    "u1",
			CreatedAt:    now,
			UpdatedAt:    now,
		}); err != nil {
			return err
		}
		if err := dal4desk.SetCredential(txCtx, tx, &dbo4desk.CredentialDbo{
			Digest:          "cd1",
			OwnerUserID:     "u1",
			PersonalSpaceID: "p1",
			MachineID:       mid,
			MachineKeyID:    mk,
			Scopes:          desk.Scopes(),
			IssuedAt:        now,
		}); err != nil {
			return err
		}
		snap := &dbo4desk.SnapshotDbo{
			SchemaVersion: 1,
			Detail:        desk.LevelRepositories,
			ObservedAt:    now,
			AcceptedAt:    now,
			ExpireAt:      now.AddDate(0, 0, 30),
			Hash:          "sha256:0000000000000000000000000000000000000000000000000000000000000000",
			EnvelopeGzip:  []byte{0x1f, 0x8b, 0x08, 0x00},
		}
		if err := dal4desk.SetLatestSnapshot(txCtx, tx, "p1", mk, snap); err != nil {
			return err
		}
		if err := dal4desk.SetSnapshotHistory(txCtx, tx, "p1", mk, "h1", snap); err != nil {
			return err
		}
		return dal4desk.SetAuditEvent(txCtx, tx, &dbo4desk.AuditEventDbo{
			ID:          "ev1",
			SpaceID:     "p1",
			Action:      dbo4desk.AuditMachineConnected,
			ActorUserID: "u1",
			OccurredAt:  now,
			OwnerUserID: "u1",
			MachineID:   mid,
		})
	})
	if err != nil {
		t.Fatalf("seed transaction failed: %v", err)
	}

	if mod, found, err := dal4desk.GetSpaceModule(ctx, db, "p1"); err != nil || !found || mod.SnapshotHistoryDays != 30 {
		t.Fatalf("GetSpaceModule: mod=%+v found=%v err=%v", mod, found, err)
	}
	if g, found, err := dal4desk.GetGrant(ctx, db, "dg1"); err != nil || !found || g.UserCodeDigest != "ug1" {
		t.Fatalf("GetGrant: g=%+v found=%v err=%v", g, found, err)
	}
	if g, found, err := dal4desk.FindGrantByUserCodeDigest(ctx, db, "ug1"); err != nil || !found || g.DeviceCodeDigest != "dg1" {
		t.Fatalf("FindGrantByUserCodeDigest: g=%+v found=%v err=%v", g, found, err)
	}
	if keys, err := dal4desk.ListGrantsDeleteBefore(ctx, db, now.Add(25*time.Hour)); err != nil || len(keys) != 1 {
		t.Fatalf("ListGrantsDeleteBefore: keys=%v err=%v", keys, err)
	}
	if m, found, err := dal4desk.GetMachine(ctx, db, "p1", mk); err != nil || !found || m.Name != "box" {
		t.Fatalf("GetMachine: m=%+v found=%v err=%v", m, found, err)
	}
	if machines, err := dal4desk.ListMachines(ctx, db, "p1"); err != nil || len(machines) != 1 || machines[0].Name != "box" {
		t.Fatalf("ListMachines: machines=%+v err=%v", machines, err)
	}
	if sh, found, err := dal4desk.GetShare(ctx, db, "team-1", mk); err != nil || !found || sh.Level != desk.ShareSummary {
		t.Fatalf("GetShare: sh=%+v found=%v err=%v", sh, found, err)
	}
	if shares, err := dal4desk.ListShares(ctx, db, "team-1"); err != nil || len(shares) != 1 || shares[0].Level != desk.ShareSummary {
		t.Fatalf("ListShares: shares=%+v err=%v", shares, err)
	}
	if c, found, err := dal4desk.GetCredential(ctx, db, "cd1"); err != nil || !found || c.OwnerUserID != "u1" {
		t.Fatalf("GetCredential: c=%+v found=%v err=%v", c, found, err)
	}
	if creds, err := dal4desk.ListCredentialsByOwner(ctx, db, "u1"); err != nil || len(creds) != 1 {
		t.Fatalf("ListCredentialsByOwner: creds=%v err=%v", creds, err)
	}
	if snap, found, err := dal4desk.GetLatestSnapshot(ctx, db, "p1", mk); err != nil || !found || len(snap.EnvelopeGzip) != 4 {
		t.Fatalf("GetLatestSnapshot: snap=%+v found=%v err=%v", snap, found, err)
	}
	if keys, err := dal4desk.ListSnapshotHistoryKeys(ctx, db, "p1", mk); err != nil || len(keys) != 1 {
		t.Fatalf("ListSnapshotHistoryKeys: keys=%v err=%v", keys, err)
	}
	if keys, err := dal4desk.ListSnapshotHistoryKeysBefore(ctx, db, "p1", mk, now.Add(time.Minute)); err != nil || len(keys) != 1 {
		t.Fatalf("ListSnapshotHistoryKeysBefore: keys=%v err=%v", keys, err)
	}
	if events, err := dal4desk.ListAuditEvents(ctx, db, "p1"); err != nil || len(events) != 1 {
		t.Fatalf("ListAuditEvents: events=%v err=%v", events, err)
	}

	// Deletes.
	err = db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		if err := dal4desk.DeleteGrant(txCtx, tx, "dg1"); err != nil {
			return err
		}
		if err := dal4desk.DeleteCredential(txCtx, tx, "cd1"); err != nil {
			return err
		}
		if err := dal4desk.DeleteShare(txCtx, tx, "team-1", mk); err != nil {
			return err
		}
		if err := dal4desk.DeleteLatestSnapshot(txCtx, tx, "p1", mk); err != nil {
			return err
		}
		return dal4desk.DeleteMachine(txCtx, tx, "p1", mk)
	})
	if err != nil {
		t.Fatalf("delete transaction failed: %v", err)
	}
	if _, found, err := dal4desk.GetMachine(ctx, db, "p1", mk); err != nil || found {
		t.Fatalf("expected deleted machine: found=%v err=%v", found, err)
	}
}

type failingSession struct {
	getErr   error
	queryErr error
	nextErr  error
}

func (f failingSession) Get(context.Context, record.Record) error { return f.getErr }
func (f failingSession) Exists(context.Context, *record.Key) (bool, error) {
	return false, f.getErr
}
func (f failingSession) ExecuteQueryToRecordsReader(context.Context, dal.Query) (dal.RecordsReader, error) {
	if f.queryErr != nil {
		return nil, f.queryErr
	}
	return failingReader{err: f.nextErr}, nil
}
func (f failingSession) ExecuteQueryToRecordsetReader(context.Context, dal.Query, ...recordset.Option) (dal.RecordsetReader, error) {
	return nil, f.queryErr
}

type failingReader struct{ err error }

func (r failingReader) Next() (record.Record, error) { return nil, r.err }
func (r failingReader) Cursor() (string, error)      { return "", nil }
func (r failingReader) Close() error                 { return nil }

func TestDALPropagatesErrors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	boom := errors.New("boom")

	if _, _, err := dal4desk.GetGrant(ctx, failingSession{getErr: boom}, "dg"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, _, err := dal4desk.FindGrantByUserCodeDigest(ctx, failingSession{queryErr: boom}, "ug"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, _, err := dal4desk.FindGrantByUserCodeDigest(ctx, failingSession{nextErr: boom}, "ug"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := dal4desk.ListGrantsDeleteBefore(ctx, failingSession{queryErr: boom}, time.Now()); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := dal4desk.ListGrantsDeleteBefore(ctx, failingSession{nextErr: boom}, time.Now()); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := dal4desk.ListCredentialsByOwner(ctx, failingSession{queryErr: boom}, "u1"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := dal4desk.ListCredentialsByOwner(ctx, failingSession{nextErr: boom}, "u1"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := dal4desk.ListAuditEvents(ctx, failingSession{queryErr: boom}, "p1"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := dal4desk.ListAuditEvents(ctx, failingSession{nextErr: boom}, "p1"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := dal4desk.ListMachines(ctx, failingSession{queryErr: boom}, "p1"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := dal4desk.ListMachines(ctx, failingSession{nextErr: boom}, "p1"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := dal4desk.ListShares(ctx, failingSession{queryErr: boom}, "team-1"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := dal4desk.ListShares(ctx, failingSession{nextErr: boom}, "team-1"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
}

func TestStoredEmptySavedRepositories(t *testing.T) {
	ctx := t.Context()
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	// Firestore decodes a stored empty array into a nil slice.
	err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return dal4desk.SetSavedRepositories(ctx, tx, "user", dbo4desk.SavedRepositories{Version: 2})
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := dal4desk.GetSavedRepositories(ctx, db, "user")
	if err != nil || got.Version != 2 || got.Repositories == nil || len(got.Repositories) != 0 {
		t.Fatalf("expected version 2 with an empty list, got %#v, err=%v", got, err)
	}
}
