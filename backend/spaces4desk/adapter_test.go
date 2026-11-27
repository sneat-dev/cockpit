package spaces4desk_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/facade4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/firestorepolicy"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-dev/desk/backend/dal4desk"
	"github.com/sneat-dev/desk/backend/dbo4desk"
	"github.com/sneat-dev/desk/backend/facade4desk"
	"github.com/sneat-dev/desk/backend/spaces4desk"
	"github.com/sneat-dev/wb/api/desk"
	"github.com/strongo/strongoapp/person"
)

func newValidUser(status dbmodels.Status, spaces map[string]*dbo4userus.UserSpaceBrief) *dbo4userus.UserDbo {
	spaceIDs := make([]string, 0, len(spaces))
	for id := range spaces {
		spaceIDs = append(spaceIDs, id)
	}
	u := &dbo4userus.UserDbo{
		ContactBase: briefs4contactus.ContactBase{
			Status: status,
			ContactBrief: briefs4contactus.ContactBrief{
				Type:     briefs4contactus.ContactTypePerson,
				Gender:   dbmodels.GenderFemale,
				AgeGroup: dbmodels.AgeGroupAdult,
				Names:    &person.NameFields{FirstName: "Ada", LastName: "Lovelace"},
			},
		},
		Created: dbmodels.CreatedInfo{
			Client: dbmodels.RemoteClientInfo{
				HostOrApp:  "sneat.app",
				RemoteAddr: "127.0.0.1",
			},
		},
		Spaces:   spaces,
		SpaceIDs: spaceIDs,
	}
	return u
}

func seedUser(t *testing.T, db dal.DB, userID string, u *dbo4userus.UserDbo) {
	t.Helper()
	if err := u.Validate(); err != nil {
		t.Fatalf("seed user %s invalid: %v", userID, err)
	}
	entry := dbo4userus.NewUserEntryWithDbo(userID, u)
	err := db.RunReadwriteTransaction(context.Background(), func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(txCtx, entry.Record)
	})
	if err != nil {
		t.Fatalf("seed user %s: %v", userID, err)
	}
}

func seedSpace(t *testing.T, db dal.DB, spaceID string, spaceType coretypes.SpaceType, title string, now time.Time) {
	t.Helper()
	dbo := &dbo4spaceus.SpaceDbo{
		SpaceBrief: dbo4spaceus.SpaceBrief{
			Type:   spaceType,
			Title:  title,
			Status: dbmodels.StatusActive,
		},
	}
	dbo.CreatedAt = now
	dbo.CreatedBy = "u1"
	dbo.IncreaseVersion(now, "u1")
	dbo.UserIDs = []string{"u1"}
	entry := dbo4spaceus.NewSpaceEntryWithDbo(coretypes.SpaceID(spaceID), dbo)
	err := db.RunReadwriteTransaction(context.Background(), func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(txCtx, entry.Record)
	})
	if err != nil {
		t.Fatalf("seed space %s: %v", spaceID, err)
	}
}

type testContactusContributor struct{}

func (testContactusContributor) BuildSpaceCreationRecords(
	spaceID coretypes.SpaceID,
	userContactID string,
	_ briefs4contactus.ContactBrief,
	_ time.Time,
	_ string,
) ([]record.Record, error) {
	key := record.NewKeyWithParentAndID(
		coretypes.NewSpaceModuleKey(spaceID, "contactus"),
		"members",
		userContactID,
	)
	return []record.Record{
		record.NewRecordWithData(key, map[string]any{"userContactID": userContactID}),
	}, nil
}

func TestMapSpaceRolesCoversFullSneatRoleLadder(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		roles []string
		want  const4contactus.SpaceMemberRole
	}{
		{name: "owner", roles: []string{const4contactus.SpaceMemberRoleOwner}, want: const4contactus.SpaceMemberRoleOwner},
		{name: "creator maps to owner", roles: []string{const4contactus.SpaceMemberRoleCreator}, want: const4contactus.SpaceMemberRoleOwner},
		{name: "typical Sneat space creator slice", roles: []string{
			const4contactus.SpaceMemberRoleMember,
			const4contactus.SpaceMemberRoleCreator,
			const4contactus.SpaceMemberRoleOwner,
			const4contactus.SpaceMemberRoleContributor,
		}, want: const4contactus.SpaceMemberRoleOwner},
		{name: "admin", roles: []string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleAdmin}, want: const4contactus.SpaceMemberRoleAdmin},
		{name: "contributor", roles: []string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleContributor}, want: const4contactus.SpaceMemberRoleContributor},
		{name: "spectator", roles: []string{const4contactus.SpaceMemberRoleSpectator}, want: const4contactus.SpaceMemberRoleSpectator},
		{name: "ordinary member maps to spectator", roles: []string{const4contactus.SpaceMemberRoleMember}, want: const4contactus.SpaceMemberRoleSpectator},
		{name: "member plus spectator stays spectator", roles: []string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleSpectator}, want: const4contactus.SpaceMemberRoleSpectator},
		{name: "excluded overrides owner", roles: []string{const4contactus.SpaceMemberRoleOwner, const4contactus.SpaceMemberRoleExcluded}, want: const4contactus.SpaceMemberRoleExcluded},
		{name: "ex-member overrides admin", roles: []string{const4contactus.SpaceMemberRoleAdmin, const4contactus.SpaceMemberRoleExMember}, want: const4contactus.SpaceMemberRoleExcluded},
		{name: "customer maps to excluded", roles: []string{const4contactus.SpaceMemberRoleCustomer}, want: const4contactus.SpaceMemberRoleExcluded},
		{name: "family adult maps to excluded", roles: []string{const4contactus.SpaceMemberRoleAdult}, want: const4contactus.SpaceMemberRoleExcluded},
		{name: "family child maps to excluded", roles: []string{const4contactus.SpaceMemberRoleChild}, want: const4contactus.SpaceMemberRoleExcluded},
		{name: "empty maps to excluded", roles: nil, want: const4contactus.SpaceMemberRoleExcluded},
		{name: "unknown maps to excluded", roles: []string{"custom_unknown"}, want: const4contactus.SpaceMemberRoleExcluded},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := spaces4desk.MapSpaceRoles(tc.roles); got != tc.want {
				t.Fatalf("MapSpaceRoles(%v) = %q, want %q", tc.roles, got, tc.want)
			}
		})
	}
}

func TestPersonalSpaceIDResolvesExistingAndLegacyPrivateSpaces(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())

	if _, err := spaces4desk.NewAdapter(nil); err == nil {
		t.Fatal("expected error for nil DB")
	}
	adapter, err := spaces4desk.NewAdapter(db)
	if err != nil {
		t.Fatalf("NewAdapter: %v", err)
	}

	seedUser(t, db, "u_personal", newValidUser(dbmodels.StatusActive, map[string]*dbo4userus.UserSpaceBrief{
		"sp_personal1": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypePersonal, Status: dbmodels.StatusActive},
			UserContactID: "c1",
			Roles:         []string{const4contactus.SpaceMemberRoleOwner},
		},
	}))
	seedUser(t, db, "u_legacy", newValidUser(dbmodels.StatusActive, map[string]*dbo4userus.UserSpaceBrief{
		"sp_legacy1": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceType("private"), Status: dbmodels.StatusActive},
			UserContactID: "c2",
			Roles:         []string{const4contactus.SpaceMemberRoleOwner},
		},
	}))
	seedUser(t, db, "u_none", newValidUser(dbmodels.StatusActive, nil))
	merged := newValidUser(dbmodels.StatusActive, map[string]*dbo4userus.UserSpaceBrief{
		"sp_merged": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypePersonal, Status: dbmodels.StatusActive},
			UserContactID: "c3",
			Roles:         []string{const4contactus.SpaceMemberRoleOwner},
		},
	})
	merged.MergedIntoUserID = "u_personal"
	seedUser(t, db, "u_merged", merged)
	seedUser(t, db, "u_deleted", newValidUser(dbmodels.StatusDeleted, map[string]*dbo4userus.UserSpaceBrief{
		"sp_del": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypePersonal, Status: dbmodels.StatusActive},
			UserContactID: "c4",
			Roles:         []string{const4contactus.SpaceMemberRoleOwner},
		},
	}))

	cases := []struct {
		userID string
		want   string
	}{
		{userID: "u_personal", want: "sp_personal1"},
		{userID: "u_legacy", want: "sp_legacy1"},
		{userID: "u_none", want: ""},
		{userID: "u_missing", want: ""},
		{userID: "", want: ""},
		{userID: "u_merged", want: ""},
		{userID: "u_deleted", want: ""},
	}
	for _, tc := range cases {
		got, err := adapter.PersonalSpaceID(ctx, tc.userID)
		if err != nil || got != tc.want {
			t.Fatalf("PersonalSpaceID(%q) = %q, %v; want %q, nil", tc.userID, got, err, tc.want)
		}
	}
}

func TestUserSpacesFiltersEligibleSpacesAndLoadsDeskModuleSettings(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

	seedUser(t, db, "u1", newValidUser(dbmodels.StatusActive, map[string]*dbo4userus.UserSpaceBrief{
		"personal_u1": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypePersonal, Title: "Personal", Status: dbmodels.StatusActive},
			UserContactID: "c0", Roles: []string{const4contactus.SpaceMemberRoleOwner},
		},
		"team_default": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Team Default", Status: dbmodels.StatusActive},
			UserContactID: "c1", Roles: []string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleContributor},
		},
		"corp_default": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeCompany, Title: "Acme Corp", Status: dbmodels.StatusActive},
			UserContactID: "c2", Roles: []string{const4contactus.SpaceMemberRoleAdmin},
		},
		"team_custom": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Custom Team", Status: dbmodels.StatusActive},
			UserContactID: "c3", Roles: []string{const4contactus.SpaceMemberRoleCreator},
		},
		"team_archived": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Archived", Status: dbmodels.StatusArchived},
			UserContactID: "c4", Roles: []string{const4contactus.SpaceMemberRoleOwner},
		},
		"team_spectator": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Spectator", Status: dbmodels.StatusActive},
			UserContactID: "c5", Roles: []string{const4contactus.SpaceMemberRoleSpectator},
		},
		"team_member": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Ordinary Member", Status: dbmodels.StatusActive},
			UserContactID: "c6", Roles: []string{const4contactus.SpaceMemberRoleMember},
		},
		"team_excluded": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Excluded", Status: dbmodels.StatusActive},
			UserContactID: "c7", Roles: []string{const4contactus.SpaceMemberRoleOwner, const4contactus.SpaceMemberRoleExcluded},
		},
		"family_home": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeFamily, Title: "Family", Status: dbmodels.StatusActive},
			UserContactID: "c8", Roles: []string{const4contactus.SpaceMemberRoleOwner},
		},
		"club_chess": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeClub, Title: "Club", Status: dbmodels.StatusActive},
			UserContactID: "c9", Roles: []string{const4contactus.SpaceMemberRoleOwner},
		},
	}))

	seedSpace(t, db, "team_default", coretypes.SpaceTypeTeam, "Team Default", now)
	seedSpace(t, db, "corp_default", coretypes.SpaceTypeCompany, "Acme Corp", now)
	seedSpace(t, db, "team_custom", coretypes.SpaceTypeTeam, "Custom Team", now)

	// Seed custom Desk module settings on team_custom.
	err := db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		return dal4desk.SetSpaceModule(txCtx, tx, "team_custom", &dbo4desk.SpaceModuleDbo{
			RequireShareConfirmation: true,
			RequestedLevel:           desk.ShareSummary,
			SnapshotHistoryDays:      60,
			UpdatedAt:                now,
		})
	})
	if err != nil {
		t.Fatalf("seed team_custom desk module: %v", err)
	}

	adapter, _ := spaces4desk.NewAdapter(db)
	got, err := adapter.UserSpaces(ctx, "u1")
	if err != nil {
		t.Fatalf("UserSpaces: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 eligible spaces, got %+v", got)
	}
	// Sorted by SpaceID: corp_default, team_custom, team_default.
	if got[0].SpaceID != "corp_default" || got[0].Role != const4contactus.SpaceMemberRoleAdmin ||
		!got[0].RequireShareConfirmation || got[0].RequestedLevel != desk.ShareRepositories || got[0].SnapshotHistoryDays != 30 {
		t.Fatalf("unexpected corp_default: %+v", got[0])
	}
	if got[1].SpaceID != "team_custom" || got[1].Role != const4contactus.SpaceMemberRoleOwner ||
		!got[1].RequireShareConfirmation || got[1].RequestedLevel != desk.ShareSummary || got[1].SnapshotHistoryDays != 60 {
		t.Fatalf("unexpected team_custom: %+v", got[1])
	}
	if got[2].SpaceID != "team_default" || got[2].Role != const4contactus.SpaceMemberRoleContributor ||
		got[2].RequireShareConfirmation || got[2].RequestedLevel != desk.ShareRepositories || got[2].SnapshotHistoryDays != 30 {
		t.Fatalf("unexpected team_default: %+v", got[2])
	}

	// Unknown user returns nil, nil.
	if empty, err := adapter.UserSpaces(ctx, "missing"); err != nil || len(empty) != 0 {
		t.Fatalf("UserSpaces(missing) = %v, %v", empty, err)
	}
}

// Non-parallel because facade4spaceus.RegisterContactusSpaceContributor mutates package state.
func TestEnsurePersonalSpaceCreatesThroughSneatLifecycleAndRunsApprovalUnderRootPolicy(t *testing.T) {
	ctx := context.Background()
	protectedDB, err := firestorepolicy.ProtectRootCollections(dalgo2memory.New(dalgo2memory.FirestoreProfile()))
	if err != nil {
		t.Fatalf("ProtectRootCollections: %v", err)
	}

	// Seed a user with a team space and NO personal space yet.
	seedUser(t, protectedDB, "alice", newValidUser(dbmodels.StatusActive, map[string]*dbo4userus.UserSpaceBrief{
		"team_eng": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Engineering", Status: dbmodels.StatusActive},
			UserContactID: "c_eng",
			Roles:         []string{const4contactus.SpaceMemberRoleContributor},
		},
	}))

	adapter, err := spaces4desk.NewAdapter(protectedDB)
	if err != nil {
		t.Fatalf("NewAdapter: %v", err)
	}

	// Empty userID and unknown/inactive users fail closed.
	if _, err := adapter.EnsurePersonalSpace(ctx, ""); err == nil {
		t.Fatal("expected error for empty userID")
	}
	if _, err := adapter.EnsurePersonalSpace(ctx, "does_not_exist"); err == nil {
		t.Fatal("expected error for missing user")
	}

	// Without contactus contributor registered, CreateSpace fails closed cleanly.
	facade4spaceus.RegisterContactusSpaceContributor(nil)
	t.Cleanup(func() { facade4spaceus.RegisterContactusSpaceContributor(nil) })
	if _, err := adapter.EnsurePersonalSpace(ctx, "alice"); err == nil {
		t.Fatal("expected CreateSpace to fail closed when contactus contributor is unregistered")
	}

	// Register contactus contributor (as sneat-go's contactus.Extension() does at startup).
	facade4spaceus.RegisterContactusSpaceContributor(testContactusContributor{})

	// Drive full enrollment -> approval -> pickup through facade4desk.Service!
	svc, err := facade4desk.NewService(facade4desk.Config{
		DB:     protectedDB,
		Pepper: bytes.Repeat([]byte{0x33}, 32),
		Spaces: adapter,
	})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	started, err := svc.ConnectStart(ctx, desk.ConnectStartRequest{
		SchemaVersion: desk.SchemaVersion,
		Machine:       desk.MachineRef{ID: "053456789abcdef0123456789abcdef0", Name: "devbox"},
		WBVersion:     "0.211.0",
		OS:            "linux",
		Arch:          "amd64",
		Detail:        desk.LevelRepositories,
		SpaceHint:     "team_eng",
	})
	if err != nil {
		t.Fatalf("ConnectStart: %v", err)
	}
	view, err := svc.GetGrantForApproval(ctx, "alice", started.UserCode)
	if err != nil {
		t.Fatalf("GetGrantForApproval: %v", err)
	}
	if view.PersonalSpaceID != "" || len(view.EligibleSpaces) != 1 || view.EligibleSpaces[0].SpaceID != "team_eng" || !view.EligibleSpaces[0].Selected {
		t.Fatalf("unexpected approval view: %+v", view)
	}

	// Approving creates alice's personal space through Sneat's lifecycle AND ensures
	// spaces/{personal}/ext/desk inside the approval transaction!
	decided, err := svc.DecideGrant(ctx, "alice", facade4desk.DecideGrantRequest{
		UserCode: started.UserCode,
		Approve:  true,
		Shares:   []facade4desk.DecideShare{{SpaceID: "team_eng", Level: desk.ShareRepositories}},
	})
	if err != nil {
		t.Fatalf("DecideGrant: %v", err)
	}
	if decided.PersonalSpaceID == "" {
		t.Fatal("expected created personal space ID")
	}
	// Verify real SpaceDbo exists in Firestore and is type personal.
	spaceEntry := dbo4spaceus.NewSpaceEntry(coretypes.SpaceID(decided.PersonalSpaceID))
	if err := protectedDB.Get(ctx, spaceEntry.Record); err != nil || spaceEntry.Data.Type != coretypes.SpaceTypePersonal {
		t.Fatalf("expected created personal SpaceDbo: data=%+v err=%v", spaceEntry.Data, err)
	}
	// Verify Desk module record exists at spaces/{personal}/ext/desk.
	if mod, found, err := dal4desk.GetSpaceModule(ctx, protectedDB, decided.PersonalSpaceID); err != nil || !found || mod == nil {
		t.Fatalf("expected personal space Desk module record: found=%v err=%v", found, err)
	}
	// Second EnsurePersonalSpace reuses the existing personal space ID.
	again, err := adapter.EnsurePersonalSpace(ctx, "alice")
	if err != nil || again != decided.PersonalSpaceID {
		t.Fatalf("EnsurePersonalSpace second call = %q, %v; want %q", again, err, decided.PersonalSpaceID)
	}
	// Token pickup succeeds.
	tok, err := svc.ConnectToken(ctx, desk.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || tok.Error != "" || tok.PersonalSpaceID != decided.PersonalSpaceID {
		t.Fatalf("ConnectToken: resp=%+v err=%v", tok, err)
	}
}

type failingGetDB struct {
	dal.DB
	failOnKey string
	err       error
}

func (f failingGetDB) Get(ctx context.Context, rec record.Record) error {
	if f.failOnKey == "" || rec.Key().String() == f.failOnKey {
		return f.err
	}
	return f.DB.Get(ctx, rec)
}

func TestAdapterPropagatesDatabaseErrors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	boom := errors.New("db offline")
	baseDB := dalgo2memory.New(dalgo2memory.FirestoreProfile())

	seedUser(t, baseDB, "u1", newValidUser(dbmodels.StatusActive, map[string]*dbo4userus.UserSpaceBrief{
		"team_a": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Team A", Status: dbmodels.StatusActive},
			UserContactID: "c1",
			Roles:         []string{const4contactus.SpaceMemberRoleOwner},
		},
	}))

	// Error loading user record.
	a1, _ := spaces4desk.NewAdapter(failingGetDB{DB: baseDB, err: boom})
	if _, err := a1.PersonalSpaceID(ctx, "u1"); !errors.Is(err, boom) {
		t.Fatalf("PersonalSpaceID err=%v want boom", err)
	}
	if _, err := a1.EnsurePersonalSpace(ctx, "u1"); !errors.Is(err, boom) {
		t.Fatalf("EnsurePersonalSpace err=%v want boom", err)
	}
	if _, err := a1.UserSpaces(ctx, "u1"); !errors.Is(err, boom) {
		t.Fatalf("UserSpaces err=%v want boom", err)
	}

	// Error loading Desk module record for an eligible team space.
	a2, _ := spaces4desk.NewAdapter(failingGetDB{DB: baseDB, failOnKey: "spaces/team_a/ext/desk", err: boom})
	if _, err := a2.UserSpaces(ctx, "u1"); !errors.Is(err, boom) {
		t.Fatalf("UserSpaces module get err=%v want boom", err)
	}
}
