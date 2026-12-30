package spaces4cockpit_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-dev/cockpit/backend/dal4cockpit"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
	"github.com/sneat-dev/cockpit/backend/spaces4cockpit"
	"github.com/sneat-co/sneat-core-modules/auth/contract4authority"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/facade4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/firestorepolicy"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-dev/wb/api/cockpit"
	"github.com/strongo/strongoapp/person"
)

func newValidUser(status dbmodels.Status, spaces map[string]*dbo4userus.UserSpaceBrief) *dbo4userus.UserDbo {
	spaceIDs := make([]string, 0, len(spaces))
	for id, brief := range spaces {
		spaceIDs = append(spaceIDs, id)
		if brief != nil && brief.UserContactID == "" {
			brief.UserContactID = "c_" + id
		}
	}
	return &dbo4userus.UserDbo{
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

func seedSpaceWithStatus(t *testing.T, db dal.DB, spaceID string, spaceType coretypes.SpaceType, title string, status dbmodels.Status, userIDs []string, now time.Time) {
	t.Helper()
	dbo := &dbo4spaceus.SpaceDbo{
		SpaceBrief: dbo4spaceus.SpaceBrief{
			Type:   spaceType,
			Title:  title,
			Status: status,
		},
	}
	dbo.CreatedAt = now
	dbo.CreatedBy = "u1"
	dbo.IncreaseVersion(now, "u1")
	dbo.UserIDs = userIDs
	entry := dbo4spaceus.NewSpaceEntryWithDbo(coretypes.SpaceID(spaceID), dbo)
	err := db.RunReadwriteTransaction(context.Background(), func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(txCtx, entry.Record)
	})
	if err != nil {
		t.Fatalf("seed space %s: %v", spaceID, err)
	}
}

func newValidContactBrief(userID string, roles []string) *briefs4contactus.ContactBrief {
	b := &briefs4contactus.ContactBrief{
		Type:     briefs4contactus.ContactTypePerson,
		Gender:   dbmodels.GenderFemale,
		AgeGroup: dbmodels.AgeGroupAdult,
		Names:    &person.NameFields{FirstName: "Ada", LastName: "Lovelace"},
		Joined:   true,
	}
	b.UserID = userID
	b.Roles = roles
	return b
}

func newValidContactDbo(userID string, status dbmodels.Status, roles []string, now time.Time) *dbo4contactus.ContactDbo {
	c := &dbo4contactus.ContactDbo{
		ContactBase: briefs4contactus.ContactBase{
			Status:       status,
			ContactBrief: *newValidContactBrief(userID, roles),
		},
	}
	c.RelatedIDs = []string{"-"}
	c.CreatedAt = now
	c.CreatedBy = userID
	c.IncreaseVersion(now, userID)
	return c
}

// seedContactusMembership seeds spaces/{spaceID}/ext/contactus and
// spaces/{spaceID}/ext/contactus/contacts/{contactID} using the real
// dbo4contactus types.
func seedContactusMembership(
	t *testing.T,
	db dal.DB,
	spaceID, contactID, userID string,
	briefRoles, contactRoles []string,
	contactStatus dbmodels.Status,
	includeInUserIDs bool,
	writeContactDoc bool,
	now time.Time,
	otherUserIDs ...string,
) {
	t.Helper()
	sid := coretypes.SpaceID(spaceID)
	cs := dal4contactus.NewContactusSpaceEntry(sid)
	if contactID != "" {
		cs.Data.AddContact(contactID, newValidContactBrief(userID, briefRoles))
	}
	if includeInUserIDs {
		cs.Data.AddUserID(userID)
	}
	for _, id := range otherUserIDs {
		cs.Data.AddUserID(id)
	}
	err := db.RunReadwriteTransaction(context.Background(), func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Set(txCtx, cs.Record); err != nil {
			return err
		}
		if writeContactDoc && contactID != "" {
			c := dal4contactus.NewContactEntryWithData(sid, contactID, newValidContactDbo(userID, contactStatus, contactRoles, now))
			if err := tx.Set(txCtx, c.Record); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed contactus membership for %s: %v", spaceID, err)
	}
}

type testContactusContributor struct{}

func (testContactusContributor) BuildSpaceCreationRecords(
	spaceID coretypes.SpaceID,
	userContactID string,
	creatorBrief briefs4contactus.ContactBrief,
	createdAt time.Time,
	byUserID string,
) ([]record.Record, error) {
	cs := dal4contactus.NewContactusSpaceEntry(spaceID)
	cs.Data.AddContact(userContactID, &creatorBrief)
	if creatorBrief.UserID != "" {
		cs.Data.AddUserID(creatorBrief.UserID)
	}
	contact := dal4contactus.NewContactEntryWithData(spaceID, userContactID, &dbo4contactus.ContactDbo{
		ContactBase: briefs4contactus.ContactBase{
			Status:       dbmodels.StatusActive,
			ContactBrief: creatorBrief,
		},
	})
	contact.Data.RelatedIDs = []string{"-"}
	contact.Data.CreatedAt = createdAt
	contact.Data.CreatedBy = byUserID
	contact.Data.IncreaseVersion(createdAt, byUserID)
	return []record.Record{cs.Record, contact.Record}, nil
}

func TestMapSpaceRolesCoversFullSneatRoleLadder(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		roles []string
		want  const4contactus.SpaceMemberRole
	}{
		{name: "owner", roles: []string{const4contactus.SpaceMemberRoleOwner}, want: const4contactus.SpaceMemberRoleOwner},
		{name: "creator alone maps to excluded", roles: []string{const4contactus.SpaceMemberRoleCreator}, want: const4contactus.SpaceMemberRoleExcluded},
		{name: "demoted founder with creator and member maps to spectator", roles: []string{
			const4contactus.SpaceMemberRoleCreator,
			const4contactus.SpaceMemberRoleMember,
		}, want: const4contactus.SpaceMemberRoleSpectator},
		{name: "creator plus contributor maps to contributor", roles: []string{
			const4contactus.SpaceMemberRoleCreator,
			const4contactus.SpaceMemberRoleMember,
			const4contactus.SpaceMemberRoleContributor,
		}, want: const4contactus.SpaceMemberRoleContributor},
		{name: "typical Sneat space founder with owner", roles: []string{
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
			if got := spaces4cockpit.MapSpaceRoles(tc.roles); got != tc.want {
				t.Fatalf("MapSpaceRoles(%v) = %q, want %q", tc.roles, got, tc.want)
			}
		})
	}
}

func TestPersonalSpaceValidationFailsClosedWhenMissingArchivedOrDeleted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

	if _, err := spaces4cockpit.NewAdapter(nil); err == nil {
		t.Fatal("expected error for nil DB")
	}
	adapter, err := spaces4cockpit.NewAdapter(db)
	if err != nil {
		t.Fatalf("NewAdapter: %v", err)
	}

	// Active personal space and legacy "private" personal space both backed by active SpaceDbo records.
	seedUser(t, db, "u_personal", newValidUser(dbmodels.StatusActive, map[string]*dbo4userus.UserSpaceBrief{
		"sp_personal1": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypePersonal, Status: dbmodels.StatusActive},
			UserContactID: "c1",
			Roles:         []string{const4contactus.SpaceMemberRoleOwner},
		},
	}))
	seedSpaceWithStatus(t, db, "sp_personal1", coretypes.SpaceTypePersonal, "Personal", dbmodels.StatusActive, []string{"u_personal"}, now)

	seedUser(t, db, "u_legacy", newValidUser(dbmodels.StatusActive, map[string]*dbo4userus.UserSpaceBrief{
		"sp_legacy1": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceType("private"), Status: dbmodels.StatusActive},
			UserContactID: "c2",
			Roles:         []string{const4contactus.SpaceMemberRoleOwner},
		},
	}))
	seedSpaceWithStatus(t, db, "sp_legacy1", coretypes.SpaceTypePersonal, "Legacy Personal", dbmodels.StatusActive, []string{"u_legacy"}, now)

	// Users whose referenced personal space is missing, archived, or deleted.
	seedUser(t, db, "u_missing_space", newValidUser(dbmodels.StatusActive, map[string]*dbo4userus.UserSpaceBrief{
		"sp_ghost": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypePersonal, Status: dbmodels.StatusActive},
			UserContactID: "c5",
			Roles:         []string{const4contactus.SpaceMemberRoleOwner},
		},
	}))
	seedUser(t, db, "u_archived_space", newValidUser(dbmodels.StatusActive, map[string]*dbo4userus.UserSpaceBrief{
		"sp_archived": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypePersonal, Status: dbmodels.StatusActive},
			UserContactID: "c6",
			Roles:         []string{const4contactus.SpaceMemberRoleOwner},
		},
	}))
	seedSpaceWithStatus(t, db, "sp_archived", coretypes.SpaceTypePersonal, "Archived", dbmodels.StatusArchived, []string{"u_archived_space"}, now)

	seedUser(t, db, "u_deleted_space", newValidUser(dbmodels.StatusActive, map[string]*dbo4userus.UserSpaceBrief{
		"sp_deleted": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypePersonal, Status: dbmodels.StatusActive},
			UserContactID: "c7",
			Roles:         []string{const4contactus.SpaceMemberRoleOwner},
		},
	}))
	seedSpaceWithStatus(t, db, "sp_deleted", coretypes.SpaceTypePersonal, "Deleted", dbmodels.StatusDeleted, []string{"u_deleted_space"}, now)

	// Users without a personal space or inactive/merged users.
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

	okCases := []struct {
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
	for _, tc := range okCases {
		got, err := adapter.PersonalSpaceID(ctx, tc.userID)
		if err != nil || got != tc.want {
			t.Fatalf("PersonalSpaceID(%q) = %q, %v; want %q, nil", tc.userID, got, err, tc.want)
		}
	}

	// EnsurePersonalSpace returns active existing spaces as-is.
	if got, err := adapter.EnsurePersonalSpace(ctx, "u_personal"); err != nil || got != "sp_personal1" {
		t.Fatalf("EnsurePersonalSpace(u_personal) = %q, %v", got, err)
	}

	// Missing, archived, or deleted existing personal spaces must fail closed on BOTH
	// PersonalSpaceID and EnsurePersonalSpace and never create a second space.
	for _, uid := range []string{"u_missing_space", "u_archived_space", "u_deleted_space"} {
		if id, err := adapter.PersonalSpaceID(ctx, uid); !errors.Is(err, facade4cockpit.ErrPersonalSpaceUnavailable) || id != "" {
			t.Fatalf("PersonalSpaceID(%q) = %q, %v; want ErrPersonalSpaceUnavailable", uid, id, err)
		}
		if id, err := adapter.EnsurePersonalSpace(ctx, uid); !errors.Is(err, facade4cockpit.ErrPersonalSpaceUnavailable) || id != "" {
			t.Fatalf("EnsurePersonalSpace(%q) = %q, %v; want ErrPersonalSpaceUnavailable", uid, id, err)
		}
		// Verify user record still has only its original 1 space (no duplicate created).
		userEntry := dbo4userus.NewUserEntry(uid)
		if err := db.Get(ctx, userEntry.Record); err != nil {
			t.Fatalf("reload %s: %v", uid, err)
		}
		if len(userEntry.Data.Spaces) != 1 {
			t.Fatalf("EnsurePersonalSpace(%q) must not create a second space; got %d spaces", uid, len(userEntry.Data.Spaces))
		}
	}
}

func TestUserSpacesUsesAuthoritativeContactusMembership(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

	// Intentionally seed STALE roles on users/u1.spaces to prove authority comes
	// strictly from spaces/{x} + spaces/{x}/ext/contactus + contacts/{cid}.
	seedUser(t, db, "u1", newValidUser(dbmodels.StatusActive, map[string]*dbo4userus.UserSpaceBrief{
		"personal_u1": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypePersonal, Title: "Personal", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		},
		// Stale user brief says spectator, but authoritative ext/contactus promoted to contributor -> ELIGIBLE.
		"team_promoted": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Stale Title", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleSpectator},
		},
		// Stale user brief says owner, authoritative ext/contactus is admin on company -> ELIGIBLE (admin).
		"corp_default": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeCompany, Title: "Acme Corp", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		},
		// Eligible owner with custom ext/cockpit settings.
		"team_custom": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Custom Team", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		},
		// Stale user brief says owner, but ext/contactus demoted to spectator -> EXCLUDED.
		"team_demoted_spectator": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Demoted", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		},
		// Stale user brief says owner, but ext/contactus only has creator+member -> EXCLUDED.
		"team_creator_only": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Creator Only", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		},
		// Stale user brief says owner, but contact doc is archived -> EXCLUDED.
		"team_contact_archived": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Contact Archived", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		},
		// Stale user brief says owner, but contact doc is deleted -> EXCLUDED.
		"team_contact_deleted": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Contact Deleted", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		},
		// Stale user brief says owner, contact brief removed from ext/contactus -> EXCLUDED.
		"team_brief_removed": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Brief Removed", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		},
		// Stale user brief says owner, contact doc missing -> EXCLUDED.
		"team_contact_missing": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Contact Missing", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		},
		// Stale user brief says owner, user not in ext/contactus.UserIDs -> EXCLUDED.
		"team_not_in_userids": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Not In UserIDs", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		},
		// Brief/contact drift: brief still says owner, contact doc demoted to spectator -> EXCLUDED.
		"team_drifted_contact": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Drifted", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		},
		// Duplicate contacts bound to u1 in ext/contactus -> EXCLUDED (fail closed).
		"team_duplicate_contacts": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Dup", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		},
		// Missing ext/contactus doc -> EXCLUDED.
		"team_no_contactus": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "No Contactus", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		},
		// Archived space -> EXCLUDED.
		"team_archived_space": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Archived Space", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		},
		// Missing space doc -> EXCLUDED.
		"team_missing_space": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Missing Space", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		},
		// Non-team/company space types -> EXCLUDED even with owner role.
		"family_home": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeFamily, Title: "Family", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		},
	}))

	// Seed authoritative SpaceDbo + ContactusSpaceDbo + ContactDbo records.
	seedSpaceWithStatus(t, db, "personal_u1", coretypes.SpaceTypePersonal, "Personal", dbmodels.StatusActive, []string{"u1"}, now)
	seedContactusMembership(t, db, "personal_u1", "c0", "u1", []string{const4contactus.SpaceMemberRoleOwner}, []string{const4contactus.SpaceMemberRoleOwner}, dbmodels.StatusActive, true, true, now)

	seedSpaceWithStatus(t, db, "team_promoted", coretypes.SpaceTypeTeam, "Promoted Team", dbmodels.StatusActive, []string{"u1"}, now)
	seedContactusMembership(t, db, "team_promoted", "c1", "u1", []string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleContributor}, []string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleContributor}, dbmodels.StatusActive, true, true, now)

	seedSpaceWithStatus(t, db, "corp_default", coretypes.SpaceTypeCompany, "Acme Corp", dbmodels.StatusActive, []string{"u1"}, now)
	seedContactusMembership(t, db, "corp_default", "c2", "u1", []string{const4contactus.SpaceMemberRoleAdmin}, []string{const4contactus.SpaceMemberRoleAdmin}, dbmodels.StatusActive, true, true, now)

	seedSpaceWithStatus(t, db, "team_custom", coretypes.SpaceTypeTeam, "Custom Team", dbmodels.StatusActive, []string{"u1"}, now)
	seedContactusMembership(t, db, "team_custom", "c3", "u1", []string{const4contactus.SpaceMemberRoleOwner}, []string{const4contactus.SpaceMemberRoleOwner}, dbmodels.StatusActive, true, true, now)

	seedSpaceWithStatus(t, db, "team_demoted_spectator", coretypes.SpaceTypeTeam, "Demoted", dbmodels.StatusActive, []string{"u1"}, now)
	seedContactusMembership(t, db, "team_demoted_spectator", "c4", "u1", []string{const4contactus.SpaceMemberRoleSpectator}, []string{const4contactus.SpaceMemberRoleSpectator}, dbmodels.StatusActive, true, true, now)

	seedSpaceWithStatus(t, db, "team_creator_only", coretypes.SpaceTypeTeam, "Creator Only", dbmodels.StatusActive, []string{"u1"}, now)
	seedContactusMembership(t, db, "team_creator_only", "c5", "u1", []string{const4contactus.SpaceMemberRoleCreator, const4contactus.SpaceMemberRoleMember}, []string{const4contactus.SpaceMemberRoleCreator, const4contactus.SpaceMemberRoleMember}, dbmodels.StatusActive, true, true, now)

	seedSpaceWithStatus(t, db, "team_contact_archived", coretypes.SpaceTypeTeam, "Contact Archived", dbmodels.StatusActive, []string{"u1"}, now)
	seedContactusMembership(t, db, "team_contact_archived", "c6", "u1", []string{const4contactus.SpaceMemberRoleOwner}, []string{const4contactus.SpaceMemberRoleOwner}, dbmodels.StatusArchived, true, true, now)

	seedSpaceWithStatus(t, db, "team_contact_deleted", coretypes.SpaceTypeTeam, "Contact Deleted", dbmodels.StatusActive, []string{"u1"}, now)
	seedContactusMembership(t, db, "team_contact_deleted", "c7", "u1", []string{const4contactus.SpaceMemberRoleOwner}, []string{const4contactus.SpaceMemberRoleOwner}, dbmodels.StatusDeleted, true, true, now)

	seedSpaceWithStatus(t, db, "team_brief_removed", coretypes.SpaceTypeTeam, "Brief Removed", dbmodels.StatusActive, []string{"u1"}, now)
	seedContactusMembership(t, db, "team_brief_removed", "", "u1", nil, nil, dbmodels.StatusActive, true, false, now)

	seedSpaceWithStatus(t, db, "team_contact_missing", coretypes.SpaceTypeTeam, "Contact Missing", dbmodels.StatusActive, []string{"u1"}, now)
	seedContactusMembership(t, db, "team_contact_missing", "c9", "u1", []string{const4contactus.SpaceMemberRoleOwner}, nil, dbmodels.StatusActive, true, false, now)

	seedSpaceWithStatus(t, db, "team_not_in_userids", coretypes.SpaceTypeTeam, "Not In UserIDs", dbmodels.StatusActive, []string{"u1"}, now)
	seedContactusMembership(t, db, "team_not_in_userids", "c10", "u1", []string{const4contactus.SpaceMemberRoleOwner}, []string{const4contactus.SpaceMemberRoleOwner}, dbmodels.StatusActive, false, true, now)

	seedSpaceWithStatus(t, db, "team_drifted_contact", coretypes.SpaceTypeTeam, "Drifted", dbmodels.StatusActive, []string{"u1"}, now)
	seedContactusMembership(t, db, "team_drifted_contact", "c11", "u1", []string{const4contactus.SpaceMemberRoleOwner}, []string{const4contactus.SpaceMemberRoleSpectator}, dbmodels.StatusActive, true, true, now)

	seedSpaceWithStatus(t, db, "team_duplicate_contacts", coretypes.SpaceTypeTeam, "Dup", dbmodels.StatusActive, []string{"u1"}, now)
	{
		cs := dal4contactus.NewContactusSpaceEntry("team_duplicate_contacts")
		cs.Data.AddContact("c12a", newValidContactBrief("u1", []string{const4contactus.SpaceMemberRoleOwner}))
		cs.Data.AddContact("c12b", newValidContactBrief("u1", []string{const4contactus.SpaceMemberRoleOwner}))
		cs.Data.AddUserID("u1")
		if err := db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Set(txCtx, cs.Record)
		}); err != nil {
			t.Fatalf("seed dup contacts: %v", err)
		}
	}

	seedSpaceWithStatus(t, db, "team_no_contactus", coretypes.SpaceTypeTeam, "No Contactus", dbmodels.StatusActive, []string{"u1"}, now)
	seedSpaceWithStatus(t, db, "team_archived_space", coretypes.SpaceTypeTeam, "Archived Space", dbmodels.StatusArchived, []string{"u1"}, now)
	seedContactusMembership(t, db, "team_archived_space", "c13", "u1", []string{const4contactus.SpaceMemberRoleOwner}, []string{const4contactus.SpaceMemberRoleOwner}, dbmodels.StatusActive, true, true, now)

	seedSpaceWithStatus(t, db, "family_home", coretypes.SpaceTypeFamily, "Family", dbmodels.StatusActive, []string{"u1"}, now)
	seedContactusMembership(t, db, "family_home", "c14", "u1", []string{const4contactus.SpaceMemberRoleOwner}, []string{const4contactus.SpaceMemberRoleOwner}, dbmodels.StatusActive, true, true, now)

	// Seed custom Cockpit module settings on team_custom.
	if err := db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		return dal4cockpit.SetSpaceModule(txCtx, tx, "team_custom", &dbo4cockpit.SpaceModuleDbo{
			RequireShareConfirmation: true,
			RequestedLevel:           cockpit.ShareSummary,
			SnapshotHistoryDays:      60,
			UpdatedAt:                now,
		})
	}); err != nil {
		t.Fatalf("seed team_custom cockpit module: %v", err)
	}

	adapter, _ := spaces4cockpit.NewAdapter(db)
	got, err := adapter.UserSpaces(ctx, "u1")
	if err != nil {
		t.Fatalf("UserSpaces: %v", err)
	}
	// Readable team/company spaces (spectator or above), sorted by SpaceID:
	// corp_default (admin), team_creator_only (spectator via member), team_custom (owner),
	// team_demoted_spectator (spectator), team_drifted_contact (spectator via minRole),
	// team_promoted (contributor).
	if len(got) != 6 {
		t.Fatalf("expected 6 readable spaces, got %d: %+v", len(got), got)
	}
	byID := make(map[string]facade4cockpit.SpaceSummary, len(got))
	for _, sp := range got {
		byID[sp.SpaceID] = sp
	}
	if sp := byID["corp_default"]; sp.Role != const4contactus.SpaceMemberRoleAdmin ||
		!sp.RequireShareConfirmation || sp.RequestedLevel != cockpit.ShareRepositories || sp.SnapshotHistoryDays != 30 {
		t.Fatalf("unexpected corp_default: %+v", sp)
	}
	if sp := byID["team_custom"]; sp.Role != const4contactus.SpaceMemberRoleOwner ||
		!sp.RequireShareConfirmation || sp.RequestedLevel != cockpit.ShareSummary || sp.SnapshotHistoryDays != 60 {
		t.Fatalf("unexpected team_custom: %+v", sp)
	}
	if sp := byID["team_promoted"]; sp.Title != "Promoted Team" || sp.Role != const4contactus.SpaceMemberRoleContributor ||
		sp.RequireShareConfirmation || sp.RequestedLevel != cockpit.ShareRepositories || sp.SnapshotHistoryDays != 30 {
		t.Fatalf("unexpected team_promoted: %+v", sp)
	}
	for _, specID := range []string{"team_creator_only", "team_demoted_spectator", "team_drifted_contact"} {
		sp, ok := byID[specID]
		if !ok || sp.Role != const4contactus.SpaceMemberRoleSpectator {
			t.Fatalf("expected %s with spectator role, got ok=%v sp=%+v", specID, ok, sp)
		}
		if facade4cockpit.IsEligibleSpace(sp) {
			t.Fatalf("spectator space %s must not be eligible for sharing", specID)
		}
	}

	// SpaceMember returns role, space type, title, and display name from ext/contactus.
	info, err := adapter.SpaceMember(ctx, "u1", "team_promoted")
	if err != nil {
		t.Fatalf("SpaceMember(team_promoted): %v", err)
	}
	if info.Role != const4contactus.SpaceMemberRoleContributor || info.SpaceType != coretypes.SpaceTypeTeam ||
		info.SpaceTitle != "Promoted Team" || info.DisplayName != "Ada Lovelace" {
		t.Fatalf("unexpected SpaceMember(team_promoted): %+v", info)
	}
	// SpaceMember on personal space without ext/contactus falls back to user record display name.
	seedSpaceWithStatus(t, db, "personal_nocontact", coretypes.SpaceTypePersonal, "My Personal", dbmodels.StatusActive, []string{"u1"}, now)
	personalInfo, err := adapter.SpaceMember(ctx, "u1", "personal_nocontact")
	if err != nil {
		t.Fatalf("SpaceMember(personal_nocontact): %v", err)
	}
	if personalInfo.SpaceType != coretypes.SpaceTypePersonal || personalInfo.SpaceTitle != "My Personal" || personalInfo.DisplayName != "Ada Lovelace" {
		t.Fatalf("unexpected SpaceMember(personal_nocontact): %+v", personalInfo)
	}
	// PersonalOwner comes from the space record's user list: only its one and
	// only user owns a personal space, never another user whose record names it.
	if !personalInfo.PersonalOwner {
		t.Fatalf("u1 must own personal_nocontact: %+v", personalInfo)
	}
	if other, err := adapter.SpaceMember(ctx, "u2", "personal_nocontact"); err != nil || other.PersonalOwner {
		t.Fatalf("u2 must not own personal_nocontact: %+v err=%v", other, err)
	}
	seedSpaceWithStatus(t, db, "personal_shared", coretypes.SpaceTypePersonal, "Two Users", dbmodels.StatusActive, []string{"u1", "u2"}, now)
	if shared, err := adapter.SpaceMember(ctx, "u1", "personal_shared"); err != nil || shared.PersonalOwner {
		t.Fatalf("a personal space listing two users has no personal owner: %+v err=%v", shared, err)
	}
	if teamInfo, err := adapter.SpaceMember(ctx, "u1", "team_promoted"); err != nil || teamInfo.PersonalOwner {
		t.Fatalf("a team space has no personal owner: %+v err=%v", teamInfo, err)
	}
	// A malformed space ID names no space: excluded, never a panic in the key builder.
	for _, bad := range []string{"a-b", "a.b", "has space", strings.Repeat("x", 31)} {
		badInfo, err := adapter.SpaceMember(ctx, "u1", bad)
		if err != nil || badInfo.Role != const4contactus.SpaceMemberRoleExcluded || badInfo.SpaceType != "" {
			t.Fatalf("SpaceMember(%q) = %+v err=%v, want excluded", bad, badInfo, err)
		}
	}
	// SpaceMember on non-existent space fails closed with excluded.
	missingInfo, err := adapter.SpaceMember(ctx, "u1", "no_such_space")
	if err != nil || missingInfo.Role != const4contactus.SpaceMemberRoleExcluded || missingInfo.SpaceType != "" {
		t.Fatalf("unexpected SpaceMember(missing): %+v err=%v", missingInfo, err)
	}
	// SpaceMember prefers brief.Title when set, and falls back to contact doc name if brief has no name.
	seedSpaceWithStatus(t, db, "team_titled_brief", coretypes.SpaceTypeTeam, "Titled Team", dbmodels.StatusActive, []string{"u1"}, now)
	{
		cs := dal4contactus.NewContactusSpaceEntry("team_titled_brief")
		b := newValidContactBrief("u1", []string{const4contactus.SpaceMemberRoleOwner})
		b.Title = "Countess Ada"
		cs.Data.AddContact("ct1", b)
		cs.Data.AddUserID("u1")
		c := dal4contactus.NewContactEntryWithData("team_titled_brief", "ct1", newValidContactDbo("u1", dbmodels.StatusActive, []string{const4contactus.SpaceMemberRoleOwner}, now))
		if err := db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
			if err := tx.Set(txCtx, cs.Record); err != nil {
				return err
			}
			return tx.Set(txCtx, c.Record)
		}); err != nil {
			t.Fatalf("seed team_titled_brief: %v", err)
		}
	}
	titledInfo, err := adapter.SpaceMember(ctx, "u1", "team_titled_brief")
	if err != nil || titledInfo.DisplayName != "Countess Ada" {
		t.Fatalf("SpaceMember(team_titled_brief) = %+v, %v", titledInfo, err)
	}

	// Unknown user returns nil, nil.
	if empty, err := adapter.UserSpaces(ctx, "missing"); err != nil || len(empty) != 0 {
		t.Fatalf("UserSpaces(missing) = %v, %v", empty, err)
	}

	// MemberRoleTx validates nil tx and empty args cleanly.
	if _, _, err := adapter.MemberRoleTx(ctx, nil, "u1", "team_promoted"); err == nil {
		t.Fatal("expected error for nil tx")
	}
	if err := db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		role, st, err := adapter.MemberRoleTx(txCtx, tx, "", "team_promoted")
		if err != nil || role != const4contactus.SpaceMemberRoleExcluded || st != "" {
			t.Fatalf("empty userID MemberRoleTx = %q, %q, %v", role, st, err)
		}
		// Reverse drift: brief says spectator, contact says owner -> minRole picks spectator.
		return nil
	}); err != nil {
		t.Fatalf("tx: %v", err)
	}
}

// Non-parallel because facade4spaceus.RegisterContactusSpaceContributor mutates package state.
func TestEnsurePersonalSpaceCreatesThroughSneatLifecycleAndRunsApprovalUnderRootPolicy(t *testing.T) {
	ctx := context.Background()
	protectedDB, err := firestorepolicy.ProtectRootCollections(dalgo2memory.New(dalgo2memory.FirestoreProfile()))
	if err != nil {
		t.Fatalf("ProtectRootCollections: %v", err)
	}
	now := time.Date(2026, 11, 27, 14, 0, 0, 0, time.UTC)

	// Seed a user with an eligible team space (in real SpaceDbo + ContactusSpaceDbo + ContactDbo) and NO personal space yet.
	seedUser(t, protectedDB, "alice", newValidUser(dbmodels.StatusActive, map[string]*dbo4userus.UserSpaceBrief{
		"team_eng": {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Engineering", Status: dbmodels.StatusActive},
			UserContactID: "c_eng",
			Roles:         []string{const4contactus.SpaceMemberRoleContributor},
		},
	}))
	seedSpaceWithStatus(t, protectedDB, "team_eng", coretypes.SpaceTypeTeam, "Engineering", dbmodels.StatusActive, []string{"alice"}, now)
	seedContactusMembership(t, protectedDB, "team_eng", "c_eng", "alice",
		[]string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleContributor},
		[]string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleContributor},
		dbmodels.StatusActive, true, true, now)

	adapter, err := spaces4cockpit.NewAdapter(protectedDB)
	if err != nil {
		t.Fatalf("NewAdapter: %v", err)
	}

	// Empty userID and unknown users fail closed.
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

	// Drive full enrollment -> approval -> pickup through facade4cockpit.Service!
	svc, err := facade4cockpit.NewService(facade4cockpit.Config{
		DB:     protectedDB,
		Pepper: bytes.Repeat([]byte{0x33}, 32),
		Spaces: adapter,
	})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	started, err := svc.ConnectStart(ctx, cockpit.ConnectStartRequest{
		SchemaVersion: cockpit.SchemaVersion,
		Machine:       cockpit.MachineRef{ID: "053456789abcdef0123456789abcdef0", Name: "devbox"},
		WBVersion:     "0.211.0",
		OS:            "linux",
		Arch:          "amd64",
		Detail:        cockpit.LevelRepositories,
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
	// spaces/{personal}/ext/cockpit inside the approval transaction!
	decided, err := svc.DecideGrant(ctx, "alice", facade4cockpit.DecideGrantRequest{
		UserCode: started.UserCode,
		Approve:  true,
		Shares:   []facade4cockpit.DecideShare{{SpaceID: "team_eng", Level: cockpit.ShareRepositories}},
	})
	if err != nil {
		t.Fatalf("DecideGrant: %v", err)
	}
	if decided.PersonalSpaceID == "" {
		t.Fatal("expected created personal space ID")
	}
	// Verify real SpaceDbo exists in Firestore and is type personal + active.
	spaceEntry := dbo4spaceus.NewSpaceEntry(coretypes.SpaceID(decided.PersonalSpaceID))
	if err := protectedDB.Get(ctx, spaceEntry.Record); err != nil || spaceEntry.Data.Type != coretypes.SpaceTypePersonal || spaceEntry.Data.Status != dbmodels.StatusActive {
		t.Fatalf("expected active personal SpaceDbo: data=%+v err=%v", spaceEntry.Data, err)
	}
	// Verify Cockpit module record exists at spaces/{personal}/ext/cockpit.
	if mod, found, err := dal4cockpit.GetSpaceModule(ctx, protectedDB, decided.PersonalSpaceID); err != nil || !found || mod == nil {
		t.Fatalf("expected personal space Cockpit module record: found=%v err=%v", found, err)
	}
	// Second EnsurePersonalSpace reuses the existing personal space ID.
	again, err := adapter.EnsurePersonalSpace(ctx, "alice")
	if err != nil || again != decided.PersonalSpaceID {
		t.Fatalf("EnsurePersonalSpace second call = %q, %v; want %q", again, err, decided.PersonalSpaceID)
	}
	// Token pickup succeeds.
	tok, err := svc.ConnectToken(ctx, cockpit.ConnectTokenRequest{DeviceCode: started.DeviceCode})
	if err != nil || tok.Error != "" || tok.PersonalSpaceID != decided.PersonalSpaceID {
		t.Fatalf("ConnectToken: resp=%+v err=%v", tok, err)
	}
}

// Non-parallel because facade4spaceus.RegisterContactusSpaceContributor mutates package state.
func TestEnsurePersonalSpaceFailsClosedForAuthorityPrincipalWithoutAdmission(t *testing.T) {
	ctx := context.Background()
	protectedDB, err := firestorepolicy.ProtectRootCollections(dalgo2memory.New(dalgo2memory.FirestoreProfile()))
	if err != nil {
		t.Fatalf("ProtectRootCollections: %v", err)
	}
	facade4spaceus.RegisterContactusSpaceContributor(testContactusContributor{})
	t.Cleanup(func() { facade4spaceus.RegisterContactusSpaceContributor(nil) })

	// Seed an active user with NO personal space and an authority principal claim.
	seedUser(t, protectedDB, "auth_user", newValidUser(dbmodels.StatusActive, nil))
	if err := protectedDB.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(txCtx, record.NewRecordWithData(contract4authority.PrincipalClaimKey("auth_user"), map[string]any{"version": 1}))
	}); err != nil {
		t.Fatalf("seed authority claim: %v", err)
	}

	adapter, err := spaces4cockpit.NewAdapter(protectedDB)
	if err != nil {
		t.Fatalf("NewAdapter: %v", err)
	}
	gotID, err := adapter.EnsurePersonalSpace(ctx, "auth_user")
	if !errors.Is(err, spaces4cockpit.ErrPersonalSpaceRequiresAuthorityAdmission) || gotID != "" {
		t.Fatalf("EnsurePersonalSpace(auth_user) = %q, %v; want ErrPersonalSpaceRequiresAuthorityAdmission", gotID, err)
	}
	if !strings.Contains(err.Error(), "spaces4cockpit: personal space requires authority admission; create it in Sneat first") {
		t.Fatalf("unexpected error string: %q", err.Error())
	}

	// Verify no personal space was created.
	userEntry := dbo4userus.NewUserEntry("auth_user")
	if err := protectedDB.Get(ctx, userEntry.Record); err != nil {
		t.Fatalf("reload user: %v", err)
	}
	if userEntry.Data.GetPersonalSpaceID() != "" {
		t.Fatalf("expected no personal space created, got %q", userEntry.Data.GetPersonalSpaceID())
	}
}

// beforeTxHookDB runs a one-shot hook right before the next RunReadwriteTransaction,
// simulating a concurrent membership change committed between UserSpaces pre-check
// and DecideGrant's approval transaction.
type beforeTxHookDB struct {
	dal.DB
	mu    sync.Mutex
	hook  func(ctx context.Context) error
	armed bool
}

func (d *beforeTxHookDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	d.mu.Lock()
	var fn func(context.Context) error
	if d.armed && d.hook != nil {
		d.armed = false
		fn = d.hook
	}
	d.mu.Unlock()
	if fn != nil {
		if err := fn(ctx); err != nil {
			return err
		}
	}
	return d.DB.RunReadwriteTransaction(ctx, f, options...)
}

func TestDecideGrantRefusesConcurrentDemotionInTransaction(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	rawDB := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	now := time.Date(2026, 11, 27, 15, 0, 0, 0, time.UTC)

	// Seed bob with an active personal space and an active team space where bob is contributor.
	seedUser(t, rawDB, "bob", newValidUser(dbmodels.StatusActive, map[string]*dbo4userus.UserSpaceBrief{
		"personal_bob": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypePersonal, Title: "Bob", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		},
		"team_race": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Race Team", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleContributor},
		},
	}))
	seedSpaceWithStatus(t, rawDB, "personal_bob", coretypes.SpaceTypePersonal, "Bob", dbmodels.StatusActive, []string{"bob"}, now)
	seedSpaceWithStatus(t, rawDB, "team_race", coretypes.SpaceTypeTeam, "Race Team", dbmodels.StatusActive, []string{"bob"}, now)
	seedContactusMembership(t, rawDB, "team_race", "c_bob", "bob",
		[]string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleContributor},
		[]string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleContributor},
		dbmodels.StatusActive, true, true, now)

	hookDB := &beforeTxHookDB{DB: rawDB}
	adapter, err := spaces4cockpit.NewAdapter(hookDB)
	if err != nil {
		t.Fatalf("NewAdapter: %v", err)
	}
	svc, err := facade4cockpit.NewService(facade4cockpit.Config{
		DB:     hookDB,
		Pepper: bytes.Repeat([]byte{0x44}, 32),
		Spaces: adapter,
	})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	const mid = "063456789abcdef0123456789abcdef0"
	started, err := svc.ConnectStart(ctx, cockpit.ConnectStartRequest{
		SchemaVersion: cockpit.SchemaVersion,
		Machine:       cockpit.MachineRef{ID: mid, Name: "laptop"},
		WBVersion:     "0.211.0",
		OS:            "linux",
		Arch:          "amd64",
		Detail:        cockpit.LevelRepositories,
		SpaceHint:     "team_race",
	})
	if err != nil {
		t.Fatalf("ConnectStart: %v", err)
	}

	// Arm concurrent demotion: runs right before DecideGrant's approval transaction,
	// AFTER UserSpaces pre-check has already seen bob as contributor!
	hookDB.mu.Lock()
	hookDB.armed = true
	hookDB.hook = func(hCtx context.Context) error {
		seedContactusMembership(t, rawDB, "team_race", "c_bob", "bob",
			[]string{const4contactus.SpaceMemberRoleSpectator},
			[]string{const4contactus.SpaceMemberRoleSpectator},
			dbmodels.StatusActive, true, true, now)
		return nil
	}
	hookDB.mu.Unlock()

	_, err = svc.DecideGrant(ctx, "bob", facade4cockpit.DecideGrantRequest{
		UserCode: started.UserCode,
		Approve:  true,
		Shares:   []facade4cockpit.DecideShare{{SpaceID: "team_race", Level: cockpit.ShareRepositories}},
	})
	if !errors.Is(err, facade4cockpit.ErrInvalidSpace) {
		t.Fatalf("expected ErrInvalidSpace after concurrent demotion, got %v", err)
	}
	// Verify zero writes: grant is still pending, no share or machine exists.
	g, found, err := dal4cockpit.GetGrant(ctx, rawDB, facade4cockpit.Digest(bytes.Repeat([]byte{0x44}, 32), started.DeviceCode))
	if err != nil || !found || g.State != dbo4cockpit.GrantStatePending {
		t.Fatalf("expected grant to stay pending, got found=%v state=%q err=%v", found, g.State, err)
	}
	if _, shFound, err := dal4cockpit.GetShare(ctx, rawDB, "team_race", dal4cockpit.OwnerScopedMachineKey("bob", mid)); err != nil || shFound {
		t.Fatalf("expected no share after refused approval: found=%v err=%v", shFound, err)
	}
}

func TestReconnectWithRealContactusRevokesLostSharesAndKeepsIntact(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	protectedDB, err := firestorepolicy.ProtectRootCollections(dalgo2memory.New(dalgo2memory.FirestoreProfile()))
	if err != nil {
		t.Fatalf("ProtectRootCollections: %v", err)
	}
	now := time.Date(2026, 11, 27, 16, 0, 0, 0, time.UTC)

	seedUser(t, protectedDB, "carol", newValidUser(dbmodels.StatusActive, map[string]*dbo4userus.UserSpaceBrief{
		"personal_carol": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypePersonal, Title: "Carol", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		},
		"team_demoted": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Demoted Team", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleContributor},
		},
		"team_archived": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Archived Contact Team", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleContributor},
		},
		"team_removed": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Removed Team", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleContributor},
		},
		"team_intact": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Intact Team", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleContributor},
		},
	}))
	seedSpaceWithStatus(t, protectedDB, "personal_carol", coretypes.SpaceTypePersonal, "Carol", dbmodels.StatusActive, []string{"carol"}, now)
	for _, sid := range []string{"team_demoted", "team_archived", "team_removed", "team_intact"} {
		seedSpaceWithStatus(t, protectedDB, sid, coretypes.SpaceTypeTeam, sid, dbmodels.StatusActive, []string{"carol"}, now)
		seedContactusMembership(t, protectedDB, sid, "c_"+sid, "carol",
			[]string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleContributor},
			[]string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleContributor},
			dbmodels.StatusActive, true, true, now)
	}

	adapter, err := spaces4cockpit.NewAdapter(protectedDB)
	if err != nil {
		t.Fatalf("NewAdapter: %v", err)
	}
	svc, err := facade4cockpit.NewService(facade4cockpit.Config{
		DB:     protectedDB,
		Pepper: bytes.Repeat([]byte{0x55}, 32),
		Spaces: adapter,
	})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	const mid = "073456789abcdef0123456789abcdef0"
	s1, err := svc.ConnectStart(ctx, cockpit.ConnectStartRequest{
		SchemaVersion: cockpit.SchemaVersion,
		Machine:       cockpit.MachineRef{ID: mid, Name: "workstation"},
		WBVersion:     "0.211.0",
		OS:            "linux",
		Arch:          "amd64",
		Detail:        cockpit.LevelFull,
	})
	if err != nil {
		t.Fatalf("ConnectStart initial: %v", err)
	}
	if _, err := svc.DecideGrant(ctx, "carol", facade4cockpit.DecideGrantRequest{
		UserCode: s1.UserCode,
		Approve:  true,
		Shares: []facade4cockpit.DecideShare{
			{SpaceID: "team_demoted", Level: cockpit.ShareFull},
			{SpaceID: "team_archived", Level: cockpit.ShareRepositories},
			{SpaceID: "team_removed", Level: cockpit.ShareSummary},
			{SpaceID: "team_intact", Level: cockpit.ShareRepositories},
		},
	}); err != nil {
		t.Fatalf("DecideGrant initial: %v", err)
	}

	// Mutate authoritative contactus records (leaving stale users/carol.spaces untouched):
	// 1. Demote carol in team_demoted to spectator.
	seedContactusMembership(t, protectedDB, "team_demoted", "c_team_demoted", "carol",
		[]string{const4contactus.SpaceMemberRoleSpectator},
		[]string{const4contactus.SpaceMemberRoleSpectator},
		dbmodels.StatusActive, true, true, now)
	// 2. Archive carol's contact in team_archived (and remove brief from ext/contactus as SetContactsStatus does).
	seedContactusMembership(t, protectedDB, "team_archived", "", "carol",
		nil, nil, dbmodels.StatusArchived, true, false, now)
	if err := protectedDB.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		c := dal4contactus.NewContactEntryWithData("team_archived", "c_team_archived",
			newValidContactDbo("carol", dbmodels.StatusArchived, []string{const4contactus.SpaceMemberRoleContributor}, now))
		return tx.Set(txCtx, c.Record)
	}); err != nil {
		t.Fatalf("archive contact: %v", err)
	}
	// 3. Remove carol from team_removed (removed from UserIDs and Contacts).
	seedContactusMembership(t, protectedDB, "team_removed", "", "carol",
		nil, nil, dbmodels.StatusDeleted, false, false, now)
	// 4. team_intact remains contributor + active.

	// Reconnect without re-requesting any shares.
	s2, err := svc.ConnectStart(ctx, cockpit.ConnectStartRequest{
		SchemaVersion: cockpit.SchemaVersion,
		Machine:       cockpit.MachineRef{ID: mid, Name: "workstation"},
		WBVersion:     "0.211.0",
		OS:            "linux",
		Arch:          "amd64",
		Detail:        cockpit.LevelFull,
	})
	if err != nil {
		t.Fatalf("ConnectStart reconnect: %v", err)
	}
	decided, err := svc.DecideGrant(ctx, "carol", facade4cockpit.DecideGrantRequest{
		UserCode: s2.UserCode,
		Approve:  true,
	})
	if err != nil {
		t.Fatalf("DecideGrant reconnect: %v", err)
	}
	if len(decided.Shares) != 1 || decided.Shares[0].SpaceID != "team_intact" || decided.Shares[0].State != cockpit.ShareActive {
		t.Fatalf("expected only team_intact kept on reconnect, got %+v", decided.Shares)
	}

	mk := dal4cockpit.OwnerScopedMachineKey("carol", mid)
	for _, sid := range []string{"team_demoted", "team_archived", "team_removed"} {
		sh, ok, err := dal4cockpit.GetShare(ctx, protectedDB, sid, mk)
		if err != nil || !ok || sh.State != dbo4cockpit.ShareStateRevoked {
			t.Fatalf("expected %s share revoked, got ok=%v sh=%+v err=%v", sid, ok, sh, err)
		}
		audits, err := dal4cockpit.ListAuditEvents(ctx, protectedDB, sid)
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
			t.Fatalf("expected AuditShareRevoked(reason=%q) in %s, got %+v", dbo4cockpit.AuditReasonMembershipLost, sid, audits)
		}
	}
	shIntact, ok, err := dal4cockpit.GetShare(ctx, protectedDB, "team_intact", mk)
	if err != nil || !ok || shIntact.State != dbo4cockpit.ShareStateActive {
		t.Fatalf("expected team_intact active, got ok=%v sh=%+v err=%v", ok, shIntact, err)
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
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

	seedUser(t, baseDB, "u1", newValidUser(dbmodels.StatusActive, map[string]*dbo4userus.UserSpaceBrief{
		"personal_u1": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypePersonal, Title: "Personal", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		},
		"team_a": {
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeTeam, Title: "Team A", Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		},
	}))
	seedUser(t, baseDB, "u_nopersonal", newValidUser(dbmodels.StatusActive, nil))
	seedSpaceWithStatus(t, baseDB, "personal_u1", coretypes.SpaceTypePersonal, "Personal", dbmodels.StatusActive, []string{"u1"}, now)
	seedSpaceWithStatus(t, baseDB, "team_a", coretypes.SpaceTypeTeam, "Team A", dbmodels.StatusActive, []string{"u1"}, now)
	seedContactusMembership(t, baseDB, "team_a", "c1", "u1",
		[]string{const4contactus.SpaceMemberRoleOwner},
		[]string{const4contactus.SpaceMemberRoleOwner},
		dbmodels.StatusActive, true, true, now)

	// Error loading user record.
	a1, _ := spaces4cockpit.NewAdapter(failingGetDB{DB: baseDB, err: boom})
	if _, err := a1.PersonalSpaceID(ctx, "u1"); !errors.Is(err, boom) {
		t.Fatalf("PersonalSpaceID err=%v want boom", err)
	}
	if _, err := a1.EnsurePersonalSpace(ctx, "u1"); !errors.Is(err, boom) {
		t.Fatalf("EnsurePersonalSpace err=%v want boom", err)
	}
	if _, err := a1.UserSpaces(ctx, "u1"); !errors.Is(err, boom) {
		t.Fatalf("UserSpaces err=%v want boom", err)
	}
	if _, err := a1.SpaceMember(ctx, "u1", "team_a"); !errors.Is(err, boom) {
		t.Fatalf("SpaceMember err=%v want boom", err)
	}

	// Error loading personal space record.
	aPersonal, _ := spaces4cockpit.NewAdapter(failingGetDB{DB: baseDB, failOnKey: "spaces/personal_u1", err: boom})
	if _, err := aPersonal.PersonalSpaceID(ctx, "u1"); !errors.Is(err, boom) || errors.Is(err, facade4cockpit.ErrPersonalSpaceUnavailable) {
		t.Fatalf("PersonalSpaceID space get err=%v want boom, not ErrPersonalSpaceUnavailable", err)
	}

	// Error checking authority claim before creating personal space.
	aClaim, _ := spaces4cockpit.NewAdapter(failingGetDB{DB: baseDB, failOnKey: contract4authority.PrincipalClaimKey("u_nopersonal").String(), err: boom})
	if _, err := aClaim.EnsurePersonalSpace(ctx, "u_nopersonal"); !errors.Is(err, boom) {
		t.Fatalf("EnsurePersonalSpace claim get err=%v want boom", err)
	}

	// Error loading space, contactus space, contact, or Cockpit module record during UserSpaces.
	for _, key := range []string{
		"spaces/team_a",
		"spaces/team_a/ext/contactus",
		"spaces/team_a/ext/contactus/contacts/c1",
		"spaces/team_a/ext/cockpit",
	} {
		a, _ := spaces4cockpit.NewAdapter(failingGetDB{DB: baseDB, failOnKey: key, err: boom})
		if _, err := a.UserSpaces(ctx, "u1"); !errors.Is(err, boom) {
			t.Fatalf("UserSpaces failOnKey=%s err=%v want boom", key, err)
		}
	}
}

// The personal space is located from the space record, not the user record:
// a stale brief for another user's personal space, a team space typed
// personal in the brief, or a malformed brief key never hides or replaces the
// user's own personal space, whatever order the user record's map yields.
func TestPersonalSpaceLookupTrustsOnlyTheSpaceRecord(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	adapter, err := spaces4cockpit.NewAdapter(db)
	if err != nil {
		t.Fatalf("NewAdapter: %v", err)
	}
	personalBrief := func() *dbo4userus.UserSpaceBrief {
		return &dbo4userus.UserSpaceBrief{
			SpaceBrief: dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypePersonal, Status: dbmodels.StatusActive},
			Roles:      []string{const4contactus.SpaceMemberRoleOwner},
		}
	}
	seedSpaceWithStatus(t, db, "personal_alice", coretypes.SpaceTypePersonal, "Alice", dbmodels.StatusActive, []string{"alice"}, now)
	seedSpaceWithStatus(t, db, "personal_bob", coretypes.SpaceTypePersonal, "Bob", dbmodels.StatusActive, []string{"bob"}, now)
	// Both list dave as their user, so only the type check and the sole-user
	// check reject them.
	seedSpaceWithStatus(t, db, "team_typed_personal", coretypes.SpaceTypeTeam, "Team", dbmodels.StatusActive, []string{"dave"}, now)
	seedSpaceWithStatus(t, db, "personal_two_users", coretypes.SpaceTypePersonal, "Two", dbmodels.StatusActive, []string{"dave", "erin"}, now)

	// bob: his own personal space plus a stale brief for alice's, sorting first.
	seedUser(t, db, "bob", newValidUser(dbmodels.StatusActive, map[string]*dbo4userus.UserSpaceBrief{
		"personal_alice": personalBrief(),
		"personal_bob":   personalBrief(),
	}))
	for range 20 {
		if id, err := adapter.PersonalSpaceID(ctx, "bob"); err != nil || id != "personal_bob" {
			t.Fatalf("PersonalSpaceID(bob) = %q, %v; want personal_bob", id, err)
		}
	}
	if id, err := adapter.EnsurePersonalSpace(ctx, "bob"); err != nil || id != "personal_bob" {
		t.Fatalf("EnsurePersonalSpace(bob) = %q, %v; want personal_bob", id, err)
	}

	// Each rejected brief on its own: foreign, mistyped (a team space listing
	// the user), shared (a personal space listing two users) and malformed.
	// Every lookup fails closed, and EnsurePersonalSpace never creates a
	// second space.
	for _, brief := range []string{"personal_alice", "team_typed_personal", "personal_two_users", "a-b"} {
		const uid = "dave"
		seedUser(t, db, uid, newValidUser(dbmodels.StatusActive, map[string]*dbo4userus.UserSpaceBrief{brief: personalBrief()}))
		if id, err := adapter.PersonalSpaceID(ctx, uid); !errors.Is(err, facade4cockpit.ErrPersonalSpaceUnavailable) || id != "" {
			t.Fatalf("PersonalSpaceID(%s with %s) = %q, %v; want ErrPersonalSpaceUnavailable", uid, brief, id, err)
		}
		if id, err := adapter.EnsurePersonalSpace(ctx, uid); !errors.Is(err, facade4cockpit.ErrPersonalSpaceUnavailable) || id != "" {
			t.Fatalf("EnsurePersonalSpace(%s with %s) = %q, %v; want ErrPersonalSpaceUnavailable", uid, brief, id, err)
		}
	}
}
