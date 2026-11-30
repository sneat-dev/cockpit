package dal4console_test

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
	"github.com/sneat-co/console/backend/dal4console"
	"github.com/sneat-co/console/backend/dbo4console"
	"github.com/sneat-dev/wb/api/console"
)

func TestKeyPathsAndOwnerScoping(t *testing.T) {
	t.Parallel()
	const mid = "0123456789abcdef0123456789abcdef"

	k1 := dal4console.OwnerScopedMachineKey("user-1", mid)
	k2 := dal4console.OwnerScopedMachineKey("user-2", mid)
	if k1 == k2 {
		t.Fatalf("different owners must produce distinct machine keys: %s", k1)
	}
	if !strings.HasSuffix(k1, "_"+mid) {
		t.Fatalf("expected machine key suffix %q, got %q", "_"+mid, k1)
	}

	if got := dal4console.NewSpaceModuleKey("team-1").String(); got != "spaces/team-1/ext/console" {
		t.Fatalf("module key=%q", got)
	}
	if got := dal4console.NewMachineKey("p1", k1).String(); got != "spaces/p1/ext/console/machines/"+k1 {
		t.Fatalf("machine key=%q", got)
	}
	if got := dal4console.NewLatestSnapshotKey("p1", k1).String(); got != "spaces/p1/ext/console/machines/"+k1+"/snapshots/latest" {
		t.Fatalf("latest snapshot key=%q", got)
	}
	if got := dal4console.NewSnapshotHistoryKey("p1", k1, "h1").String(); got != "spaces/p1/ext/console/machines/"+k1+"/console_snapshot_history/h1" {
		t.Fatalf("history key=%q", got)
	}
	if got := dal4console.NewShareKey("team-1", k1).String(); got != "spaces/team-1/ext/console/shares/"+k1 {
		t.Fatalf("share key=%q", got)
	}
	if got := dal4console.NewAuditEventKey("team-1", "ev1").String(); got != "spaces/team-1/ext/console/audit/ev1" {
		t.Fatalf("audit key=%q", got)
	}
	if got := dal4console.NewGrantKey("gd1").String(); got != "ext/console/console_grants/gd1" {
		t.Fatalf("grant key=%q", got)
	}
	if got := dal4console.NewCredentialKey("cd1").String(); got != "ext/console/console_credentials/cd1" {
		t.Fatalf("credential key=%q", got)
	}
}

func TestDALRoundTripCRUDAndQueries(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	const mid = "0123456789abcdef0123456789abcdef"
	mk := dal4console.OwnerScopedMachineKey("u1", mid)

	// Missing records return found=false, err=nil.
	if _, found, err := dal4console.GetSpaceModule(ctx, db, "p1"); err != nil || found {
		t.Fatalf("expected missing module: found=%v err=%v", found, err)
	}
	if _, found, err := dal4console.FindGrantByUserCodeDigest(ctx, db, "missing"); err != nil || found {
		t.Fatalf("expected missing grant: found=%v err=%v", found, err)
	}

	err := db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		if err := dal4console.SetSpaceModule(txCtx, tx, "p1", dbo4console.DefaultSpaceModule("personal", now)); err != nil {
			return err
		}
		if err := dal4console.SetGrant(txCtx, tx, &dbo4console.GrantDbo{
			DeviceCodeDigest: "dg1",
			UserCodeDigest:   "ug1",
			Machine:          console.MachineRef{ID: mid, Name: "box"},
			WBVersion:        "0.211.0",
			OS:               "linux",
			Arch:             "amd64",
			Detail:           console.LevelRepositories,
			State:            dbo4console.GrantStatePending,
			StartedAt:        now,
			ExpiresAt:        now.Add(10 * time.Minute),
			IntervalSeconds:  5,
			DeleteAfter:      now.Add(24 * time.Hour),
		}); err != nil {
			return err
		}
		if err := dal4console.SetMachine(txCtx, tx, "p1", mk, &dbo4console.MachineDbo{
			OwnerUserID:      "u1",
			PersonalSpaceID:  "p1",
			MachineID:        mid,
			Name:             "box",
			WBVersion:        "0.211.0",
			OS:               "linux",
			Arch:             "amd64",
			Detail:           console.LevelRepositories,
			CredentialDigest: "cd1",
			CreatedAt:        now,
			UpdatedAt:        now,
		}); err != nil {
			return err
		}
		if err := dal4console.SetShare(txCtx, tx, &dbo4console.ShareDbo{
			OwnerUserID:  "u1",
			MachineID:    mid,
			MachineKeyID: mk,
			SpaceID:      "team-1",
			Level:        console.ShareSummary,
			State:        dbo4console.ShareStateActive,
			CreatedBy:    "u1",
			CreatedAt:    now,
			UpdatedAt:    now,
		}); err != nil {
			return err
		}
		if err := dal4console.SetCredential(txCtx, tx, &dbo4console.CredentialDbo{
			Digest:          "cd1",
			OwnerUserID:     "u1",
			PersonalSpaceID: "p1",
			MachineID:       mid,
			MachineKeyID:    mk,
			Scopes:          console.Scopes(),
			IssuedAt:        now,
		}); err != nil {
			return err
		}
		snap := &dbo4console.SnapshotDbo{
			SchemaVersion: 1,
			Detail:        console.LevelRepositories,
			ObservedAt:    now,
			AcceptedAt:    now,
			ExpireAt:      now.AddDate(0, 0, 30),
			Hash:          "sha256:0000000000000000000000000000000000000000000000000000000000000000",
			EnvelopeGzip:  []byte{0x1f, 0x8b, 0x08, 0x00},
		}
		if err := dal4console.SetLatestSnapshot(txCtx, tx, "p1", mk, snap); err != nil {
			return err
		}
		if err := dal4console.SetSnapshotHistory(txCtx, tx, "p1", mk, "h1", snap); err != nil {
			return err
		}
		return dal4console.SetAuditEvent(txCtx, tx, &dbo4console.AuditEventDbo{
			ID:          "ev1",
			SpaceID:     "p1",
			Action:      dbo4console.AuditMachineConnected,
			ActorUserID: "u1",
			OccurredAt:  now,
			OwnerUserID: "u1",
			MachineID:   mid,
		})
	})
	if err != nil {
		t.Fatalf("seed transaction failed: %v", err)
	}

	if mod, found, err := dal4console.GetSpaceModule(ctx, db, "p1"); err != nil || !found || mod.SnapshotHistoryDays != 30 {
		t.Fatalf("GetSpaceModule: mod=%+v found=%v err=%v", mod, found, err)
	}
	if g, found, err := dal4console.GetGrant(ctx, db, "dg1"); err != nil || !found || g.UserCodeDigest != "ug1" {
		t.Fatalf("GetGrant: g=%+v found=%v err=%v", g, found, err)
	}
	if g, found, err := dal4console.FindGrantByUserCodeDigest(ctx, db, "ug1"); err != nil || !found || g.DeviceCodeDigest != "dg1" {
		t.Fatalf("FindGrantByUserCodeDigest: g=%+v found=%v err=%v", g, found, err)
	}
	if keys, err := dal4console.ListGrantsDeleteBefore(ctx, db, now.Add(25*time.Hour)); err != nil || len(keys) != 1 {
		t.Fatalf("ListGrantsDeleteBefore: keys=%v err=%v", keys, err)
	}
	if m, found, err := dal4console.GetMachine(ctx, db, "p1", mk); err != nil || !found || m.Name != "box" {
		t.Fatalf("GetMachine: m=%+v found=%v err=%v", m, found, err)
	}
	if machines, err := dal4console.ListMachines(ctx, db, "p1"); err != nil || len(machines) != 1 || machines[0].Name != "box" {
		t.Fatalf("ListMachines: machines=%+v err=%v", machines, err)
	}
	if sh, found, err := dal4console.GetShare(ctx, db, "team-1", mk); err != nil || !found || sh.Level != console.ShareSummary {
		t.Fatalf("GetShare: sh=%+v found=%v err=%v", sh, found, err)
	}
	if shares, err := dal4console.ListShares(ctx, db, "team-1"); err != nil || len(shares) != 1 || shares[0].Level != console.ShareSummary {
		t.Fatalf("ListShares: shares=%+v err=%v", shares, err)
	}
	if c, found, err := dal4console.GetCredential(ctx, db, "cd1"); err != nil || !found || c.OwnerUserID != "u1" {
		t.Fatalf("GetCredential: c=%+v found=%v err=%v", c, found, err)
	}
	if creds, err := dal4console.ListCredentialsByOwner(ctx, db, "u1"); err != nil || len(creds) != 1 {
		t.Fatalf("ListCredentialsByOwner: creds=%v err=%v", creds, err)
	}
	if snap, found, err := dal4console.GetLatestSnapshot(ctx, db, "p1", mk); err != nil || !found || len(snap.EnvelopeGzip) != 4 {
		t.Fatalf("GetLatestSnapshot: snap=%+v found=%v err=%v", snap, found, err)
	}
	if keys, err := dal4console.ListSnapshotHistoryKeys(ctx, db, "p1", mk); err != nil || len(keys) != 1 {
		t.Fatalf("ListSnapshotHistoryKeys: keys=%v err=%v", keys, err)
	}
	if keys, err := dal4console.ListSnapshotHistoryKeysBefore(ctx, db, "p1", mk, now.Add(time.Minute)); err != nil || len(keys) != 1 {
		t.Fatalf("ListSnapshotHistoryKeysBefore: keys=%v err=%v", keys, err)
	}
	if events, err := dal4console.ListAuditEvents(ctx, db, "p1"); err != nil || len(events) != 1 {
		t.Fatalf("ListAuditEvents: events=%v err=%v", events, err)
	}

	// Deletes.
	err = db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		if err := dal4console.DeleteGrant(txCtx, tx, "dg1"); err != nil {
			return err
		}
		if err := dal4console.DeleteCredential(txCtx, tx, "cd1"); err != nil {
			return err
		}
		if err := dal4console.DeleteShare(txCtx, tx, "team-1", mk); err != nil {
			return err
		}
		if err := dal4console.DeleteLatestSnapshot(txCtx, tx, "p1", mk); err != nil {
			return err
		}
		return dal4console.DeleteMachine(txCtx, tx, "p1", mk)
	})
	if err != nil {
		t.Fatalf("delete transaction failed: %v", err)
	}
	if _, found, err := dal4console.GetMachine(ctx, db, "p1", mk); err != nil || found {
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

	if _, _, err := dal4console.GetGrant(ctx, failingSession{getErr: boom}, "dg"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, _, err := dal4console.FindGrantByUserCodeDigest(ctx, failingSession{queryErr: boom}, "ug"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, _, err := dal4console.FindGrantByUserCodeDigest(ctx, failingSession{nextErr: boom}, "ug"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := dal4console.ListGrantsDeleteBefore(ctx, failingSession{queryErr: boom}, time.Now()); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := dal4console.ListGrantsDeleteBefore(ctx, failingSession{nextErr: boom}, time.Now()); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := dal4console.ListCredentialsByOwner(ctx, failingSession{queryErr: boom}, "u1"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := dal4console.ListCredentialsByOwner(ctx, failingSession{nextErr: boom}, "u1"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := dal4console.ListAuditEvents(ctx, failingSession{queryErr: boom}, "p1"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := dal4console.ListAuditEvents(ctx, failingSession{nextErr: boom}, "p1"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := dal4console.ListMachines(ctx, failingSession{queryErr: boom}, "p1"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := dal4console.ListMachines(ctx, failingSession{nextErr: boom}, "p1"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := dal4console.ListShares(ctx, failingSession{queryErr: boom}, "team-1"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := dal4console.ListShares(ctx, failingSession{nextErr: boom}, "team-1"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
}
