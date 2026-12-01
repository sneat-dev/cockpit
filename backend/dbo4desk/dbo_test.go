package dbo4desk_test

import (
	"errors"
	"testing"
	"time"

	"github.com/sneat-co/desk/backend/const4desk"
	"github.com/sneat-co/desk/backend/dbo4desk"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-dev/wb/api/desk"
)

func TestSpaceModuleValidation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

	teamMod := dbo4desk.DefaultSpaceModule(coretypes.SpaceTypeTeam, now)
	if teamMod.RequireShareConfirmation || teamMod.RequestedLevel != desk.ShareRepositories || teamMod.SnapshotHistoryDays != const4desk.DefaultSnapshotHistoryDays {
		t.Fatalf("unexpected team default module: %+v", teamMod)
	}
	companyMod := dbo4desk.DefaultSpaceModule(coretypes.SpaceTypeCompany, now)
	if !companyMod.RequireShareConfirmation {
		t.Fatalf("company space should require share confirmation by default")
	}

	cases := []struct {
		name    string
		mod     *dbo4desk.SpaceModuleDbo
		wantErr bool
	}{
		{name: "valid team default", mod: teamMod},
		{name: "valid company default", mod: companyMod},
		{name: "nil module", mod: nil, wantErr: true},
		{name: "invalid requested level", mod: &dbo4desk.SpaceModuleDbo{RequestedLevel: "bad", SnapshotHistoryDays: 30, UpdatedAt: now}, wantErr: true},
		{name: "history days zero", mod: &dbo4desk.SpaceModuleDbo{RequestedLevel: desk.ShareSummary, SnapshotHistoryDays: 0, UpdatedAt: now}, wantErr: true},
		{name: "history days over max", mod: &dbo4desk.SpaceModuleDbo{RequestedLevel: desk.ShareSummary, SnapshotHistoryDays: const4desk.MaxSnapshotHistoryDays + 1, UpdatedAt: now}, wantErr: true},
		{name: "missing updated_at", mod: &dbo4desk.SpaceModuleDbo{RequestedLevel: desk.ShareFull, SnapshotHistoryDays: 30}, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := tc.mod.Validate()
			if tc.wantErr {
				if !errors.Is(err, dbo4desk.ErrInvalidRecord) {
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
	validGrant := func() *dbo4desk.GrantDbo {
		return &dbo4desk.GrantDbo{
			DeviceCodeDigest: "devdigest",
			UserCodeDigest:   "userdigest",
			Machine:          desk.MachineRef{ID: "0123456789abcdef0123456789abcdef", Name: "devbox"},
			WBVersion:        "0.211.0",
			OS:               "linux",
			Arch:             "amd64",
			Detail:           desk.LevelRepositories,
			State:            dbo4desk.GrantStatePending,
			StartedAt:        now,
			ExpiresAt:        now.Add(10 * time.Minute),
			IntervalSeconds:  5,
			DeleteAfter:      now.Add(24 * time.Hour),
		}
	}

	cases := []struct {
		name    string
		mutate  func(*dbo4desk.GrantDbo)
		nilRec  bool
		wantErr bool
	}{
		{name: "valid pending", mutate: func(*dbo4desk.GrantDbo) {}},
		{name: "valid approved", mutate: func(g *dbo4desk.GrantDbo) { g.State = dbo4desk.GrantStateApproved }},
		{name: "valid denied", mutate: func(g *dbo4desk.GrantDbo) { g.State = dbo4desk.GrantStateDenied }},
		{name: "valid consumed", mutate: func(g *dbo4desk.GrantDbo) { g.State = dbo4desk.GrantStateConsumed }},
		{name: "nil grant", nilRec: true, wantErr: true},
		{name: "missing digests", mutate: func(g *dbo4desk.GrantDbo) { g.DeviceCodeDigest = "" }, wantErr: true},
		{name: "invalid machine", mutate: func(g *dbo4desk.GrantDbo) { g.Machine.ID = "bad" }, wantErr: true},
		{name: "missing facts", mutate: func(g *dbo4desk.GrantDbo) { g.OS = "" }, wantErr: true},
		{name: "invalid detail", mutate: func(g *dbo4desk.GrantDbo) { g.Detail = "nope" }, wantErr: true},
		{name: "invalid state", mutate: func(g *dbo4desk.GrantDbo) { g.State = "weird" }, wantErr: true},
		{name: "expiry before start", mutate: func(g *dbo4desk.GrantDbo) { g.ExpiresAt = g.StartedAt }, wantErr: true},
		{name: "zero interval", mutate: func(g *dbo4desk.GrantDbo) { g.IntervalSeconds = 0 }, wantErr: true},
		{name: "missing delete_after", mutate: func(g *dbo4desk.GrantDbo) { g.DeleteAfter = time.Time{} }, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var rec *dbo4desk.GrantDbo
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
	validMachine := func() *dbo4desk.MachineDbo {
		return &dbo4desk.MachineDbo{
			OwnerUserID:      "u1",
			PersonalSpaceID:  "sp_u1",
			MachineID:        "0123456789abcdef0123456789abcdef",
			Name:             "workstation",
			WBVersion:        "0.211.0",
			OS:               "linux",
			Arch:             "amd64",
			Detail:           desk.LevelFull,
			CredentialDigest: "digest",
			CreatedAt:        now,
			UpdatedAt:        now,
		}
	}

	cases := []struct {
		name    string
		mutate  func(*dbo4desk.MachineDbo)
		nilRec  bool
		wantErr bool
	}{
		{name: "valid", mutate: func(*dbo4desk.MachineDbo) {}},
		{name: "valid before first token pickup (empty credential digest)", mutate: func(m *dbo4desk.MachineDbo) { m.CredentialDigest = "" }},
		{name: "nil", nilRec: true, wantErr: true},
		{name: "missing owner", mutate: func(m *dbo4desk.MachineDbo) { m.OwnerUserID = "" }, wantErr: true},
		{name: "invalid machine ref", mutate: func(m *dbo4desk.MachineDbo) { m.MachineID = "bad" }, wantErr: true},
		{name: "missing arch", mutate: func(m *dbo4desk.MachineDbo) { m.Arch = "" }, wantErr: true},
		{name: "invalid detail", mutate: func(m *dbo4desk.MachineDbo) { m.Detail = "summary" }, wantErr: true},
		{name: "missing timestamps", mutate: func(m *dbo4desk.MachineDbo) { m.UpdatedAt = time.Time{} }, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var rec *dbo4desk.MachineDbo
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
		valid := func() *dbo4desk.ShareDbo {
			return &dbo4desk.ShareDbo{
				OwnerUserID:  "u1",
				MachineID:    "0123456789abcdef0123456789abcdef",
				MachineKeyID: "mk1",
				SpaceID:      "team_a",
				Level:        desk.ShareRepositories,
				State:        dbo4desk.ShareStateActive,
				CreatedBy:    "u1",
				CreatedAt:    now,
				UpdatedAt:    now,
			}
		}
		for _, tc := range []struct {
			name    string
			mutate  func(*dbo4desk.ShareDbo)
			nilRec  bool
			wantErr bool
		}{
			{name: "active", mutate: func(*dbo4desk.ShareDbo) {}},
			{name: "pending", mutate: func(s *dbo4desk.ShareDbo) { s.State = dbo4desk.ShareStatePending }},
			{name: "revoked", mutate: func(s *dbo4desk.ShareDbo) { s.State = dbo4desk.ShareStateRevoked }},
			{name: "nil", nilRec: true, wantErr: true},
			{name: "missing identity", mutate: func(s *dbo4desk.ShareDbo) { s.SpaceID = "" }, wantErr: true},
			{name: "bad level", mutate: func(s *dbo4desk.ShareDbo) { s.Level = "bad" }, wantErr: true},
			{name: "bad state", mutate: func(s *dbo4desk.ShareDbo) { s.State = "bad" }, wantErr: true},
			{name: "missing timestamps", mutate: func(s *dbo4desk.ShareDbo) { s.CreatedAt = time.Time{} }, wantErr: true},
		} {
			var rec *dbo4desk.ShareDbo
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
		var nilCred *dbo4desk.CredentialDbo
		if nilCred.HasScope(desk.ScopeSnapshotPublish) {
			t.Fatal("nil credential must not have scope")
		}
		if nilCred.Validate() == nil {
			t.Fatal("nil credential must fail validation")
		}
		valid := func() *dbo4desk.CredentialDbo {
			return &dbo4desk.CredentialDbo{
				Digest:          "dig",
				OwnerUserID:     "u1",
				PersonalSpaceID: "sp1",
				MachineID:       "0123456789abcdef0123456789abcdef",
				MachineKeyID:    "mk1",
				Scopes:          desk.Scopes(),
				IssuedAt:        now,
			}
		}
		c := valid()
		if !c.HasScope(desk.ScopeHeartbeatWrite) || c.HasScope("unknown") {
			t.Fatal("unexpected HasScope result")
		}
		for _, tc := range []struct {
			name    string
			mutate  func(*dbo4desk.CredentialDbo)
			wantErr bool
		}{
			{name: "valid", mutate: func(*dbo4desk.CredentialDbo) {}},
			{name: "missing digest", mutate: func(c *dbo4desk.CredentialDbo) { c.Digest = "" }, wantErr: true},
			{name: "empty scopes", mutate: func(c *dbo4desk.CredentialDbo) { c.Scopes = nil }, wantErr: true},
			{name: "zero issued_at", mutate: func(c *dbo4desk.CredentialDbo) { c.IssuedAt = time.Time{} }, wantErr: true},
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
		oversizedGzip := make([]byte, const4desk.MaxStoredEnvelopeBytes+1)
		oversizedGzip[0], oversizedGzip[1] = 0x1f, 0x8b
		halfPlusOne := make([]byte, const4desk.MaxStoredEnvelopeBytes/2+1)
		halfPlusOne[0], halfPlusOne[1] = 0x1f, 0x8b
		valid := func() *dbo4desk.SnapshotDbo {
			return &dbo4desk.SnapshotDbo{
				SchemaVersion: 1,
				Detail:        desk.LevelRepositories,
				ObservedAt:    now,
				AcceptedAt:    now,
				Hash:          "sha256:0000",
				EnvelopeGzip:  validGzip,
			}
		}
		for _, tc := range []struct {
			name    string
			mutate  func(*dbo4desk.SnapshotDbo)
			nilRec  bool
			wantErr bool
		}{
			{name: "valid", mutate: func(*dbo4desk.SnapshotDbo) {}},
			{name: "valid with repositories copy", mutate: func(s *dbo4desk.SnapshotDbo) {
				s.Detail = desk.LevelFull
				s.RepositoriesEnvelopeGzip = validGzip
			}},
			{name: "nil", nilRec: true, wantErr: true},
			{name: "zero version", mutate: func(s *dbo4desk.SnapshotDbo) { s.SchemaVersion = 0 }, wantErr: true},
			{name: "bad detail", mutate: func(s *dbo4desk.SnapshotDbo) { s.Detail = "bad" }, wantErr: true},
			{name: "zero observed", mutate: func(s *dbo4desk.SnapshotDbo) { s.ObservedAt = time.Time{} }, wantErr: true},
			{name: "empty hash", mutate: func(s *dbo4desk.SnapshotDbo) { s.Hash = "" }, wantErr: true},
			{name: "non-gzip envelope", mutate: func(s *dbo4desk.SnapshotDbo) { s.EnvelopeGzip = []byte(`{"fleet":{}}`) }, wantErr: true},
			{name: "non-gzip repositories copy", mutate: func(s *dbo4desk.SnapshotDbo) { s.RepositoriesEnvelopeGzip = []byte(`{"fleet":{}}`) }, wantErr: true},
			{name: "oversized envelope_gzip", mutate: func(s *dbo4desk.SnapshotDbo) { s.EnvelopeGzip = oversizedGzip }, wantErr: true},
			{name: "summed envelopes exceed cap", mutate: func(s *dbo4desk.SnapshotDbo) {
				s.EnvelopeGzip = halfPlusOne
				s.RepositoriesEnvelopeGzip = halfPlusOne
			}, wantErr: true},
		} {
			var rec *dbo4desk.SnapshotDbo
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
		valid := func() *dbo4desk.AuditEventDbo {
			return &dbo4desk.AuditEventDbo{
				ID:          "ev1",
				SpaceID:     "sp1",
				Action:      dbo4desk.AuditMachineConnected,
				ActorUserID: "u1",
				OccurredAt:  now,
				OwnerUserID: "u1",
				MachineID:   "0123456789abcdef0123456789abcdef",
			}
		}
		for _, tc := range []struct {
			name    string
			mutate  func(*dbo4desk.AuditEventDbo)
			nilRec  bool
			wantErr bool
		}{
			{name: "valid", mutate: func(*dbo4desk.AuditEventDbo) {}},
			{name: "nil", nilRec: true, wantErr: true},
			{name: "missing actor", mutate: func(e *dbo4desk.AuditEventDbo) { e.ActorUserID = "" }, wantErr: true},
			{name: "invalid action", mutate: func(e *dbo4desk.AuditEventDbo) { e.Action = "unknown" }, wantErr: true},
			{name: "zero occurred_at", mutate: func(e *dbo4desk.AuditEventDbo) { e.OccurredAt = time.Time{} }, wantErr: true},
		} {
			var rec *dbo4desk.AuditEventDbo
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
