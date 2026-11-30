package dbo4console_test

import (
	"errors"
	"testing"
	"time"

	"github.com/sneat-co/console/backend/const4console"
	"github.com/sneat-co/console/backend/dbo4console"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-dev/wb/api/console"
)

func TestSpaceModuleValidation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

	teamMod := dbo4console.DefaultSpaceModule(coretypes.SpaceTypeTeam, now)
	if teamMod.RequireShareConfirmation || teamMod.RequestedLevel != console.ShareRepositories || teamMod.SnapshotHistoryDays != const4console.DefaultSnapshotHistoryDays {
		t.Fatalf("unexpected team default module: %+v", teamMod)
	}
	companyMod := dbo4console.DefaultSpaceModule(coretypes.SpaceTypeCompany, now)
	if !companyMod.RequireShareConfirmation {
		t.Fatalf("company space should require share confirmation by default")
	}

	cases := []struct {
		name    string
		mod     *dbo4console.SpaceModuleDbo
		wantErr bool
	}{
		{name: "valid team default", mod: teamMod},
		{name: "valid company default", mod: companyMod},
		{name: "nil module", mod: nil, wantErr: true},
		{name: "invalid requested level", mod: &dbo4console.SpaceModuleDbo{RequestedLevel: "bad", SnapshotHistoryDays: 30, UpdatedAt: now}, wantErr: true},
		{name: "history days zero", mod: &dbo4console.SpaceModuleDbo{RequestedLevel: console.ShareSummary, SnapshotHistoryDays: 0, UpdatedAt: now}, wantErr: true},
		{name: "history days over max", mod: &dbo4console.SpaceModuleDbo{RequestedLevel: console.ShareSummary, SnapshotHistoryDays: const4console.MaxSnapshotHistoryDays + 1, UpdatedAt: now}, wantErr: true},
		{name: "missing updated_at", mod: &dbo4console.SpaceModuleDbo{RequestedLevel: console.ShareFull, SnapshotHistoryDays: 30}, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := tc.mod.Validate()
			if tc.wantErr {
				if !errors.Is(err, dbo4console.ErrInvalidRecord) {
					t.Fatalf("expected ErrInvalidRecord, got %v", err)
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestGrantValidation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	validGrant := func() *dbo4console.GrantDbo {
		return &dbo4console.GrantDbo{
			DeviceCodeDigest: "devdigest",
			UserCodeDigest:   "userdigest",
			Machine:          console.MachineRef{ID: "0123456789abcdef0123456789abcdef", Name: "devbox"},
			WBVersion:        "0.211.0",
			OS:               "linux",
			Arch:             "amd64",
			Detail:           console.LevelRepositories,
			State:            dbo4console.GrantStatePending,
			StartedAt:        now,
			ExpiresAt:        now.Add(10 * time.Minute),
			IntervalSeconds:  5,
			DeleteAfter:      now.Add(24 * time.Hour),
		}
	}

	cases := []struct {
		name    string
		mutate  func(*dbo4console.GrantDbo)
		nilRec  bool
		wantErr bool
	}{
		{name: "valid pending", mutate: func(*dbo4console.GrantDbo) {}},
		{name: "valid approved", mutate: func(g *dbo4console.GrantDbo) { g.State = dbo4console.GrantStateApproved }},
		{name: "valid denied", mutate: func(g *dbo4console.GrantDbo) { g.State = dbo4console.GrantStateDenied }},
		{name: "valid consumed", mutate: func(g *dbo4console.GrantDbo) { g.State = dbo4console.GrantStateConsumed }},
		{name: "nil grant", nilRec: true, wantErr: true},
		{name: "missing digests", mutate: func(g *dbo4console.GrantDbo) { g.DeviceCodeDigest = "" }, wantErr: true},
		{name: "invalid machine", mutate: func(g *dbo4console.GrantDbo) { g.Machine.ID = "bad" }, wantErr: true},
		{name: "missing facts", mutate: func(g *dbo4console.GrantDbo) { g.OS = "" }, wantErr: true},
		{name: "invalid detail", mutate: func(g *dbo4console.GrantDbo) { g.Detail = "nope" }, wantErr: true},
		{name: "invalid state", mutate: func(g *dbo4console.GrantDbo) { g.State = "weird" }, wantErr: true},
		{name: "expiry before start", mutate: func(g *dbo4console.GrantDbo) { g.ExpiresAt = g.StartedAt }, wantErr: true},
		{name: "zero interval", mutate: func(g *dbo4console.GrantDbo) { g.IntervalSeconds = 0 }, wantErr: true},
		{name: "missing delete_after", mutate: func(g *dbo4console.GrantDbo) { g.DeleteAfter = time.Time{} }, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var rec *dbo4console.GrantDbo
			if !tc.nilRec {
				rec = validGrant()
				tc.mutate(rec)
			}
			err := rec.Validate()
			if tc.wantErr != (err != nil) {
				t.Fatalf("Validate() err=%v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestMachineValidation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	validMachine := func() *dbo4console.MachineDbo {
		return &dbo4console.MachineDbo{
			OwnerUserID:      "u1",
			PersonalSpaceID:  "sp_u1",
			MachineID:        "0123456789abcdef0123456789abcdef",
			Name:             "workstation",
			WBVersion:        "0.211.0",
			OS:               "linux",
			Arch:             "amd64",
			Detail:           console.LevelFull,
			CredentialDigest: "digest",
			CreatedAt:        now,
			UpdatedAt:        now,
		}
	}

	cases := []struct {
		name    string
		mutate  func(*dbo4console.MachineDbo)
		nilRec  bool
		wantErr bool
	}{
		{name: "valid", mutate: func(*dbo4console.MachineDbo) {}},
		{name: "valid before first token pickup (empty credential digest)", mutate: func(m *dbo4console.MachineDbo) { m.CredentialDigest = "" }},
		{name: "nil", nilRec: true, wantErr: true},
		{name: "missing owner", mutate: func(m *dbo4console.MachineDbo) { m.OwnerUserID = "" }, wantErr: true},
		{name: "invalid machine ref", mutate: func(m *dbo4console.MachineDbo) { m.MachineID = "bad" }, wantErr: true},
		{name: "missing arch", mutate: func(m *dbo4console.MachineDbo) { m.Arch = "" }, wantErr: true},
		{name: "invalid detail", mutate: func(m *dbo4console.MachineDbo) { m.Detail = "summary" }, wantErr: true},
		{name: "missing timestamps", mutate: func(m *dbo4console.MachineDbo) { m.UpdatedAt = time.Time{} }, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var rec *dbo4console.MachineDbo
			if !tc.nilRec {
				rec = validMachine()
				tc.mutate(rec)
			}
			err := rec.Validate()
			if tc.wantErr != (err != nil) {
				t.Fatalf("Validate() err=%v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestShareCredentialSnapshotAndAuditValidation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

	t.Run("share validation", func(t *testing.T) {
		t.Parallel()
		valid := func() *dbo4console.ShareDbo {
			return &dbo4console.ShareDbo{
				OwnerUserID:  "u1",
				MachineID:    "0123456789abcdef0123456789abcdef",
				MachineKeyID: "mk1",
				SpaceID:      "team_a",
				Level:        console.ShareRepositories,
				State:        dbo4console.ShareStateActive,
				CreatedBy:    "u1",
				CreatedAt:    now,
				UpdatedAt:    now,
			}
		}
		for _, tc := range []struct {
			name    string
			mutate  func(*dbo4console.ShareDbo)
			nilRec  bool
			wantErr bool
		}{
			{name: "active", mutate: func(*dbo4console.ShareDbo) {}},
			{name: "pending", mutate: func(s *dbo4console.ShareDbo) { s.State = dbo4console.ShareStatePending }},
			{name: "revoked", mutate: func(s *dbo4console.ShareDbo) { s.State = dbo4console.ShareStateRevoked }},
			{name: "nil", nilRec: true, wantErr: true},
			{name: "missing identity", mutate: func(s *dbo4console.ShareDbo) { s.SpaceID = "" }, wantErr: true},
			{name: "bad level", mutate: func(s *dbo4console.ShareDbo) { s.Level = "bad" }, wantErr: true},
			{name: "bad state", mutate: func(s *dbo4console.ShareDbo) { s.State = "bad" }, wantErr: true},
			{name: "missing timestamps", mutate: func(s *dbo4console.ShareDbo) { s.CreatedAt = time.Time{} }, wantErr: true},
		} {
			var rec *dbo4console.ShareDbo
			if !tc.nilRec {
				rec = valid()
				tc.mutate(rec)
			}
			if (rec.Validate() != nil) != tc.wantErr {
				t.Fatalf("%s: Validate()=%v wantErr=%v", tc.name, rec.Validate(), tc.wantErr)
			}
		}
	})

	t.Run("credential validation and scopes", func(t *testing.T) {
		t.Parallel()
		var nilCred *dbo4console.CredentialDbo
		if nilCred.HasScope(console.ScopeSnapshotPublish) {
			t.Fatal("nil credential must not have scope")
		}
		if nilCred.Validate() == nil {
			t.Fatal("nil credential must fail validation")
		}
		valid := func() *dbo4console.CredentialDbo {
			return &dbo4console.CredentialDbo{
				Digest:          "dig",
				OwnerUserID:     "u1",
				PersonalSpaceID: "sp1",
				MachineID:       "0123456789abcdef0123456789abcdef",
				MachineKeyID:    "mk1",
				Scopes:          console.Scopes(),
				IssuedAt:        now,
			}
		}
		c := valid()
		if !c.HasScope(console.ScopeHeartbeatWrite) || c.HasScope("unknown") {
			t.Fatal("unexpected HasScope result")
		}
		for _, tc := range []struct {
			name    string
			mutate  func(*dbo4console.CredentialDbo)
			wantErr bool
		}{
			{name: "valid", mutate: func(*dbo4console.CredentialDbo) {}},
			{name: "missing digest", mutate: func(c *dbo4console.CredentialDbo) { c.Digest = "" }, wantErr: true},
			{name: "empty scopes", mutate: func(c *dbo4console.CredentialDbo) { c.Scopes = nil }, wantErr: true},
			{name: "zero issued_at", mutate: func(c *dbo4console.CredentialDbo) { c.IssuedAt = time.Time{} }, wantErr: true},
		} {
			rec := valid()
			tc.mutate(rec)
			if (rec.Validate() != nil) != tc.wantErr {
				t.Fatalf("%s: Validate()=%v wantErr=%v", tc.name, rec.Validate(), tc.wantErr)
			}
		}
	})

	t.Run("snapshot validation", func(t *testing.T) {
		t.Parallel()
		validGzip := []byte{0x1f, 0x8b, 0x08, 0x00}
		oversizedGzip := make([]byte, const4console.MaxStoredEnvelopeBytes+1)
		oversizedGzip[0], oversizedGzip[1] = 0x1f, 0x8b
		halfPlusOne := make([]byte, const4console.MaxStoredEnvelopeBytes/2+1)
		halfPlusOne[0], halfPlusOne[1] = 0x1f, 0x8b
		valid := func() *dbo4console.SnapshotDbo {
			return &dbo4console.SnapshotDbo{
				SchemaVersion: 1,
				Detail:        console.LevelRepositories,
				ObservedAt:    now,
				AcceptedAt:    now,
				Hash:          "sha256:0000",
				EnvelopeGzip:  validGzip,
			}
		}
		for _, tc := range []struct {
			name    string
			mutate  func(*dbo4console.SnapshotDbo)
			nilRec  bool
			wantErr bool
		}{
			{name: "valid", mutate: func(*dbo4console.SnapshotDbo) {}},
			{name: "valid with repositories copy", mutate: func(s *dbo4console.SnapshotDbo) {
				s.Detail = console.LevelFull
				s.RepositoriesEnvelopeGzip = validGzip
			}},
			{name: "nil", nilRec: true, wantErr: true},
			{name: "zero version", mutate: func(s *dbo4console.SnapshotDbo) { s.SchemaVersion = 0 }, wantErr: true},
			{name: "bad detail", mutate: func(s *dbo4console.SnapshotDbo) { s.Detail = "bad" }, wantErr: true},
			{name: "zero observed", mutate: func(s *dbo4console.SnapshotDbo) { s.ObservedAt = time.Time{} }, wantErr: true},
			{name: "empty hash", mutate: func(s *dbo4console.SnapshotDbo) { s.Hash = "" }, wantErr: true},
			{name: "non-gzip envelope", mutate: func(s *dbo4console.SnapshotDbo) { s.EnvelopeGzip = []byte(`{"fleet":{}}`) }, wantErr: true},
			{name: "non-gzip repositories copy", mutate: func(s *dbo4console.SnapshotDbo) { s.RepositoriesEnvelopeGzip = []byte(`{"fleet":{}}`) }, wantErr: true},
			{name: "oversized envelope_gzip", mutate: func(s *dbo4console.SnapshotDbo) { s.EnvelopeGzip = oversizedGzip }, wantErr: true},
			{name: "summed envelopes exceed cap", mutate: func(s *dbo4console.SnapshotDbo) {
				s.EnvelopeGzip = halfPlusOne
				s.RepositoriesEnvelopeGzip = halfPlusOne
			}, wantErr: true},
		} {
			var rec *dbo4console.SnapshotDbo
			if !tc.nilRec {
				rec = valid()
				tc.mutate(rec)
			}
			if (rec.Validate() != nil) != tc.wantErr {
				t.Fatalf("%s: Validate()=%v wantErr=%v", tc.name, rec.Validate(), tc.wantErr)
			}
		}
	})

	t.Run("audit event validation", func(t *testing.T) {
		t.Parallel()
		valid := func() *dbo4console.AuditEventDbo {
			return &dbo4console.AuditEventDbo{
				ID:          "ev1",
				SpaceID:     "sp1",
				Action:      dbo4console.AuditMachineConnected,
				ActorUserID: "u1",
				OccurredAt:  now,
				OwnerUserID: "u1",
				MachineID:   "0123456789abcdef0123456789abcdef",
			}
		}
		for _, tc := range []struct {
			name    string
			mutate  func(*dbo4console.AuditEventDbo)
			nilRec  bool
			wantErr bool
		}{
			{name: "valid", mutate: func(*dbo4console.AuditEventDbo) {}},
			{name: "nil", nilRec: true, wantErr: true},
			{name: "missing actor", mutate: func(e *dbo4console.AuditEventDbo) { e.ActorUserID = "" }, wantErr: true},
			{name: "invalid action", mutate: func(e *dbo4console.AuditEventDbo) { e.Action = "unknown" }, wantErr: true},
			{name: "zero occurred_at", mutate: func(e *dbo4console.AuditEventDbo) { e.OccurredAt = time.Time{} }, wantErr: true},
		} {
			var rec *dbo4console.AuditEventDbo
			if !tc.nilRec {
				rec = valid()
				tc.mutate(rec)
			}
			if (rec.Validate() != nil) != tc.wantErr {
				t.Fatalf("%s: Validate()=%v wantErr=%v", tc.name, rec.Validate(), tc.wantErr)
			}
		}
	})
}
