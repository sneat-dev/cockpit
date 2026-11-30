package facade4console_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/console/backend/dal4console"
	"github.com/sneat-co/console/backend/dbo4console"
	"github.com/sneat-co/console/backend/facade4console"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-dev/wb/api/console"
)

// unavailable is how the Spaces adapter reports a referenced personal space
// that is missing, archived or deleted.
var unavailable = fmt.Errorf("%w: personal space archived", facade4console.ErrPersonalSpaceUnavailable)

func newSharedFleetService(t *testing.T, spaces *fakeSpaces) *facade4console.Service {
	t.Helper()
	ctx := context.Background()
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	db := newProtectedMemoryDB(t)
	const mid = "99999999999999999999999999999997"
	mk := dal4console.OwnerScopedMachineKey("bob", mid)
	if err := db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		return dal4console.SetShare(txCtx, tx, &dbo4console.ShareDbo{
			OwnerUserID: "bob", MachineID: mid, MachineKeyID: mk, SpaceID: "team_a",
			Level: console.ShareFull, State: dbo4console.ShareStateActive,
			CreatedBy: "bob", CreatedAt: now, UpdatedAt: now,
		})
	}); err != nil {
		t.Fatal(err)
	}
	svc, err := facade4console.NewService(facade4console.Config{DB: db, Pepper: testPepper(), Clock: newFakeClock(now), Spaces: spaces})
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func teamASpaces() map[string][]facade4console.SpaceSummary {
	member := func(role const4contactus.SpaceMemberRole) []facade4console.SpaceSummary {
		return []facade4console.SpaceSummary{{SpaceID: "team_a", SpaceType: coretypes.SpaceTypeTeam, Title: "Team A", Role: role}}
	}
	return map[string][]facade4console.SpaceSummary{
		"alice": member(const4contactus.SpaceMemberRoleOwner),
		"bob":   member(const4contactus.SpaceMemberRoleOwner),
	}
}

// A share owner whose personal space is archived skips only that owner's
// shares: the team fleet still answers for every viewer.
func TestGetSpaceFleetSkipsShareOfOwnerWithUnavailablePersonalSpace(t *testing.T) {
	t.Parallel()
	spaces := &fakeSpaces{
		personal:       map[string]string{"alice": "personal_alice", "bob": "personal_bob"},
		personalErrFor: map[string]error{"bob": unavailable},
		spaces:         teamASpaces(),
	}
	doc, err := newSharedFleetService(t, spaces).GetSpaceFleet(context.Background(), "alice", "team_a")
	if err != nil {
		t.Fatalf("one owner's archived personal space failed the team fleet: %v", err)
	}
	if len(doc.Machines) != 0 {
		t.Fatalf("machines = %+v, want bob's share skipped", doc.Machines)
	}
}

// A viewer whose own personal space is archived still lists and reads team
// spaces, as a viewer with no personal space.
func TestViewerWithUnavailablePersonalSpaceReadsTeamSpaces(t *testing.T) {
	t.Parallel()
	spaces := &fakeSpaces{
		personal:       map[string]string{"bob": "personal_bob"},
		personalErrFor: map[string]error{"alice": unavailable},
		spaces:         teamASpaces(),
	}
	svc := newSharedFleetService(t, spaces)
	list, err := svc.ListViewerSpaces(context.Background(), "alice")
	if err != nil {
		t.Fatalf("ListViewerSpaces: %v", err)
	}
	if len(list.Spaces) != 1 || list.Spaces[0].ID != "team_a" || list.Spaces[0].Personal {
		t.Fatalf("spaces = %+v, want team_a only", list.Spaces)
	}
	if _, err = svc.GetSpaceFleet(context.Background(), "alice", "team_a"); err != nil {
		t.Fatalf("GetSpaceFleet team_a: %v", err)
	}
}

// Any other personal-space error still fails the read: only the known data
// state degrades.
func TestPersonalSpaceLookupFailureIsStillReturned(t *testing.T) {
	t.Parallel()
	boom := errors.New("datastore unavailable")
	for name, spaces := range map[string]*fakeSpaces{
		"viewer": {personalErrFor: map[string]error{"alice": boom}, spaces: teamASpaces()},
		"owner":  {personal: map[string]string{"alice": "personal_alice"}, personalErrFor: map[string]error{"bob": boom}, spaces: teamASpaces()},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := newSharedFleetService(t, spaces).GetSpaceFleet(context.Background(), "alice", "team_a"); !errors.Is(err, boom) {
				t.Fatalf("err = %v, want %v", err, boom)
			}
		})
	}
	if _, err := newSharedFleetService(t, &fakeSpaces{personalErrFor: map[string]error{"alice": boom}}).ListViewerSpaces(context.Background(), "alice"); !errors.Is(err, boom) {
		t.Fatalf("ListViewerSpaces err = %v, want %v", err, boom)
	}
}
