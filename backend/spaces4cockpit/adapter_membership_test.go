package spaces4cockpit_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/facade4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
	"github.com/sneat-dev/cockpit/backend/spaces4cockpit"
	"github.com/strongo/strongoapp/person"
)

func TestContactBriefDisplayName(t *testing.T) {
	t.Parallel()
	names := &person.NameFields{FirstName: "Ada", LastName: "Lovelace"}
	for want, brief := range map[string]briefs4contactus.ContactBrief{
		"Countess":     {Title: "Countess", Names: names},
		"Ada Lovelace": {Names: names},
		"":             {},
	} {
		if got := spaces4cockpit.ContactBriefDisplayName(&brief); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestEnsurePersonalSpaceReportsRefusedCreation(t *testing.T) {
	t.Parallel()
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	seedUser(t, db, "u1", newValidUser(dbmodels.StatusActive, nil))
	adapter, err := spaces4cockpit.NewAdapter(db)
	if err != nil {
		t.Fatal(err)
	}
	offline := errors.New("db offline")
	for _, tc := range []struct{ created, want error }{
		{facade.ErrUnauthorized, spaces4cockpit.ErrPersonalSpaceRequiresAuthorityAdmission},
		{offline, offline},
	} {
		adapter.SetCreateSpace(func(ctx facade.ContextWithUser, request dto4spaceus.CreateSpaceRequest) (result facade4spaceus.CreateSpaceParams, err error) {
			if request.Type != coretypes.SpaceTypePersonal {
				t.Errorf("created a %s space", request.Type)
			}
			return result, tc.created
		})
		if id, err := adapter.EnsurePersonalSpace(t.Context(), "u1"); id != "" || !errors.Is(err, tc.want) {
			t.Errorf("creation failed with %v: got %q, %v", tc.created, id, err)
		}
	}
}

// A user who has to create a personal space in Sneat first, and a user without
// an active account record, get errors that the API can tell apart from a failure.
func TestEnsurePersonalSpaceNamesTheAccountProblem(t *testing.T) {
	t.Parallel()
	if !errors.Is(spaces4cockpit.ErrPersonalSpaceRequiresAuthorityAdmission, facade4cockpit.ErrPersonalSpaceRequired) {
		t.Error("ErrPersonalSpaceRequiresAuthorityAdmission does not wrap ErrPersonalSpaceRequired")
	}
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	merged := newValidUser(dbmodels.StatusActive, nil)
	merged.MergedIntoUserID = "u1"
	seedUser(t, db, "merged", merged)
	seedUser(t, db, "archived", newValidUser(dbmodels.StatusArchived, nil))
	adapter, err := spaces4cockpit.NewAdapter(db)
	if err != nil {
		t.Fatal(err)
	}
	for _, uid := range []string{"missing", "merged", "archived"} {
		if id, err := adapter.EnsurePersonalSpace(t.Context(), uid); id != "" || !errors.Is(err, facade4cockpit.ErrAccountUnavailable) {
			t.Errorf("EnsurePersonalSpace(%s) = %q, %v; want ErrAccountUnavailable", uid, id, err)
		}
	}
}

func TestPortfolioMemberTx(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	admin := []string{const4contactus.SpaceMemberRoleAdmin}
	seedSpaceWithStatus(t, db, "personal_u1", coretypes.SpaceTypePersonal, "Mine", dbmodels.StatusActive, []string{"u1"}, now)
	seedSpaceWithStatus(t, db, "team_a", coretypes.SpaceTypeTeam, "Team A", dbmodels.StatusActive, []string{"u1", "u2"}, now)
	seedContactusMembership(t, db, "team_a", "c1", "u1", admin, admin, dbmodels.StatusActive, true, true, now)
	adapter, err := spaces4cockpit.NewAdapter(db)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		uid, space string
		want       facade4cockpit.SpaceMemberInfo
	}{
		{"u1", "personal_u1", facade4cockpit.SpaceMemberInfo{SpaceType: coretypes.SpaceTypePersonal, SpaceTitle: "Mine", Role: const4contactus.SpaceMemberRoleExcluded, PersonalOwner: true}},
		{"u2", "personal_u1", facade4cockpit.SpaceMemberInfo{SpaceType: coretypes.SpaceTypePersonal, SpaceTitle: "Mine", Role: const4contactus.SpaceMemberRoleExcluded}},
		{"u1", "team_a", facade4cockpit.SpaceMemberInfo{SpaceType: coretypes.SpaceTypeTeam, SpaceTitle: "Team A", Role: const4contactus.SpaceMemberRoleAdmin, DisplayName: "Ada Lovelace"}},
	} {
		if err := db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			got, err := adapter.PortfolioMemberTx(ctx, tx, tc.uid, tc.space)
			if got != tc.want {
				t.Errorf("%s in %s: got %+v, want %+v", tc.uid, tc.space, got, tc.want)
			}
			return err
		}); err != nil {
			t.Error(err)
		}
	}
}

// A user listed in a space without a contact of their own gets no role from someone else's.
func TestMembershipIgnoresOtherUsersContacts(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	owner := []string{const4contactus.SpaceMemberRoleOwner}
	seedSpaceWithStatus(t, db, "team_a", coretypes.SpaceTypeTeam, "Team A", dbmodels.StatusActive, []string{"u1", "u2"}, now)
	seedContactusMembership(t, db, "team_a", "c1", "u1", owner, owner, dbmodels.StatusActive, true, true, now, "u2")
	adapter, err := spaces4cockpit.NewAdapter(db)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := adapter.SpaceMember(t.Context(), "u2", "team_a"); err != nil || got.Role != const4contactus.SpaceMemberRoleExcluded {
		t.Fatalf("u2 got %+v, %v", got, err)
	}
}
