// Package spaces4desk implements facade4desk.Spaces on top of Sneat's real
// userus and spaceus data model (users/{uid}, spaces/{space}, and
// spaces/{space}/ext/desk).
package spaces4desk

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/facade4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-dev/desk/backend/dal4desk"
	"github.com/sneat-dev/desk/backend/dbo4desk"
	"github.com/sneat-dev/desk/backend/facade4desk"
)

// CreateSpaceFunc matches facade4spaceus.CreateSpace for testability.
type CreateSpaceFunc func(ctx facade.ContextWithUser, request dto4spaceus.CreateSpaceRequest) (facade4spaceus.CreateSpaceParams, error)

// Adapter implements facade4desk.Spaces backed by Sneat's userus and spaceus
// records in dalgo/Firestore.
type Adapter struct {
	db          dal.DB
	createSpace CreateSpaceFunc
}

var _ facade4desk.Spaces = (*Adapter)(nil)

// NewAdapter constructs a production Spaces adapter backed by db.
func NewAdapter(db dal.DB) (*Adapter, error) {
	if db == nil {
		return nil, errors.New("spaces4desk: db is required")
	}
	return &Adapter{
		db:          db,
		createSpace: facade4spaceus.CreateSpace,
	}, nil
}

// MapSpaceRoles maps Sneat's space member role slice (const4contactus) onto
// Desk's five-step role ladder (owner > admin > contributor > spectator > excluded):
//
//   - excluded, ex-member (deny override, regardless of other roles) -> excluded
//   - owner, creator                                                 -> owner
//   - admin                                                          -> admin
//   - contributor                                                    -> contributor
//   - spectator, member                                              -> spectator
//   - customer, adult, child, unknown, or empty                      -> excluded
//
// This aligns with Sneat's AuthorityConferringSpaceMemberRoles (owner, admin,
// creator, contributor) while ensuring ordinary `member` and `customer` roles
// cannot escalate into Desk sharing authority.
func MapSpaceRoles(roles []string) const4contactus.SpaceMemberRole {
	best := const4contactus.SpaceMemberRoleExcluded
	rank := 0
	for _, r := range roles {
		switch r {
		case const4contactus.SpaceMemberRoleExcluded, const4contactus.SpaceMemberRoleExMember:
			return const4contactus.SpaceMemberRoleExcluded
		case const4contactus.SpaceMemberRoleOwner, const4contactus.SpaceMemberRoleCreator:
			if rank < 4 {
				best = const4contactus.SpaceMemberRoleOwner
				rank = 4
			}
		case const4contactus.SpaceMemberRoleAdmin:
			if rank < 3 {
				best = const4contactus.SpaceMemberRoleAdmin
				rank = 3
			}
		case const4contactus.SpaceMemberRoleContributor:
			if rank < 2 {
				best = const4contactus.SpaceMemberRoleContributor
				rank = 2
			}
		case const4contactus.SpaceMemberRoleSpectator, const4contactus.SpaceMemberRoleMember:
			if rank < 1 {
				best = const4contactus.SpaceMemberRoleSpectator
				rank = 1
			}
		}
	}
	return best
}

func isEligibleDeskRole(role const4contactus.SpaceMemberRole) bool {
	switch role {
	case const4contactus.SpaceMemberRoleOwner,
		const4contactus.SpaceMemberRoleAdmin,
		const4contactus.SpaceMemberRoleContributor:
		return true
	default:
		return false
	}
}

func (a *Adapter) loadActiveUser(ctx context.Context, userID string) (*dbo4userus.UserDbo, bool, error) {
	if userID == "" {
		return nil, false, nil
	}
	user := dbo4userus.NewUserEntry(userID)
	if err := a.db.Get(ctx, user.Record); err != nil {
		if record.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("spaces4desk: load user: %w", err)
	}
	if user.Data == nil || user.Data.MergedIntoUserID != "" {
		return nil, false, nil
	}
	if user.Data.Status != "" && user.Data.Status != dbmodels.StatusActive {
		return nil, false, nil
	}
	return user.Data, true, nil
}

// PersonalSpaceID returns the user's personal space ID from users/{uid}, or ""
// if the user has no personal space yet (canonicalizing legacy "private" briefs).
func (a *Adapter) PersonalSpaceID(ctx context.Context, userID string) (string, error) {
	user, found, err := a.loadActiveUser(ctx, userID)
	if err != nil || !found {
		return "", err
	}
	return string(user.GetPersonalSpaceID()), nil
}

// EnsurePersonalSpace returns the user's personal space ID, creating it via
// facade4spaceus.CreateSpace if the user does not have one yet.
// Fails closed if userID is empty or does not correspond to an active Sneat
// user record, or if the host has not registered contactus's space contributor.
// Note: the personal space's Desk module record (spaces/{personal}/ext/desk) is
// ensured atomically inside facade4desk's approval transaction.
func (a *Adapter) EnsurePersonalSpace(ctx context.Context, userID string) (string, error) {
	if userID == "" {
		return "", errors.New("spaces4desk: userID is required")
	}
	user, found, err := a.loadActiveUser(ctx, userID)
	if err != nil {
		return "", err
	}
	if !found {
		return "", fmt.Errorf("spaces4desk: active user %q not found", userID)
	}
	if existing := string(user.GetPersonalSpaceID()); existing != "" {
		return existing, nil
	}
	userCtx := facade.NewContextWithUserID(facade.WithSneatDB(ctx, a.db), userID)
	created, err := a.createSpace(userCtx, dto4spaceus.CreateSpaceRequest{
		Type: coretypes.SpaceTypePersonal,
	})
	if err != nil {
		return "", fmt.Errorf("spaces4desk: ensure personal space: %w", err)
	}
	return string(created.Space.ID), nil
}

// UserSpaces lists the user's eligible team and company spaces (where the
// mapped Desk role is contributor or above) with their Desk settings from
// spaces/{space}/ext/desk, falling back to desk-spaces defaults when absent.
func (a *Adapter) UserSpaces(ctx context.Context, userID string) ([]facade4desk.SpaceSummary, error) {
	user, found, err := a.loadActiveUser(ctx, userID)
	if err != nil || !found {
		return nil, err
	}
	spaceIDs := make([]string, 0, len(user.Spaces))
	for id := range user.Spaces {
		spaceIDs = append(spaceIDs, id)
	}
	sort.Strings(spaceIDs)

	var result []facade4desk.SpaceSummary
	for _, spaceID := range spaceIDs {
		brief := user.Spaces[spaceID]
		if spaceID == "" || brief == nil {
			continue
		}
		if brief.Status != "" && brief.Status != dbmodels.StatusActive {
			continue
		}
		spaceType := coretypes.CanonicalSpaceType(brief.Type)
		if spaceType != coretypes.SpaceTypeTeam && spaceType != coretypes.SpaceTypeCompany {
			continue
		}
		role := MapSpaceRoles(brief.Roles)
		if !isEligibleDeskRole(role) {
			continue
		}

		defaults := dbo4desk.DefaultSpaceModule(spaceType, time.Unix(0, 0).UTC())
		reqConfirm := defaults.RequireShareConfirmation
		reqLevel := defaults.RequestedLevel
		historyDays := defaults.SnapshotHistoryDays

		mod, modFound, err := dal4desk.GetSpaceModule(ctx, a.db, spaceID)
		if err != nil {
			return nil, fmt.Errorf("spaces4desk: load desk module for space %s: %w", spaceID, err)
		}
		if modFound && mod != nil {
			reqConfirm = mod.RequireShareConfirmation
			reqLevel = mod.RequestedLevel
			historyDays = mod.SnapshotHistoryDays
		}

		result = append(result, facade4desk.SpaceSummary{
			SpaceID:                  spaceID,
			SpaceType:                spaceType,
			Title:                    brief.Title,
			Role:                     role,
			RequireShareConfirmation: reqConfirm,
			RequestedLevel:           reqLevel,
			SnapshotHistoryDays:      historyDays,
		})
	}
	return result, nil
}
