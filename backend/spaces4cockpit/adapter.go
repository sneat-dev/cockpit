// Package spaces4cockpit implements facade4cockpit.Spaces on top of Sneat's real
// userus, spaceus, and contactus data model (users/{uid}, spaces/{space},
// spaces/{space}/ext/contactus, spaces/{space}/ext/contactus/contacts/{cid},
// and spaces/{space}/ext/cockpit).
package spaces4cockpit

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-dev/cockpit/backend/dal4cockpit"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
	"github.com/sneat-co/sneat-core-modules/auth/contract4authority"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/facade4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// ErrPersonalSpaceRequiresAuthorityAdmission is returned when a user enrolled
// in Sneat's authority system (ext/auth/authorityPrincipals/{uid}) has no
// personal space yet and the request context carries no verified native
// authority admission. It wraps facade4cockpit.ErrPersonalSpaceRequired.
var ErrPersonalSpaceRequiresAuthorityAdmission = fmt.Errorf("%w: spaces4cockpit: personal space requires authority admission; create it in Sneat first", facade4cockpit.ErrPersonalSpaceRequired)

// CreateSpaceFunc matches facade4spaceus.CreateSpace for testability.
type CreateSpaceFunc func(ctx facade.ContextWithUser, request dto4spaceus.CreateSpaceRequest) (facade4spaceus.CreateSpaceParams, error)

// Adapter implements facade4cockpit.Spaces backed by Sneat's userus, spaceus, and
// contactus records in dalgo/Firestore.
type Adapter struct {
	db          dal.DB
	createSpace CreateSpaceFunc
}

var _ facade4cockpit.Spaces = (*Adapter)(nil)

// NewAdapter constructs a production Spaces adapter backed by db.
func NewAdapter(db dal.DB) (*Adapter, error) {
	if db == nil {
		return nil, errors.New("spaces4cockpit: db is required")
	}
	return &Adapter{
		db:          db,
		createSpace: facade4spaceus.CreateSpace,
	}, nil
}

// MapSpaceRoles maps Sneat's space member role slice (const4contactus) onto
// Cockpit's five-step role ladder (owner > admin > contributor > spectator > excluded):
//
//   - excluded, ex-member (deny override, regardless of other roles) -> excluded
//   - owner                                                          -> owner
//   - admin                                                          -> admin
//   - contributor                                                    -> contributor
//   - spectator, member                                              -> spectator
//   - creator, customer, adult, child, unknown, or empty             -> excluded
//
// `creator` maps to nothing because Sneat never removes it when a founder is
// demoted; ordinary `member` and `customer` roles cannot escalate into Cockpit
// sharing authority.
func MapSpaceRoles(roles []string) const4contactus.SpaceMemberRole {
	best := const4contactus.SpaceMemberRoleExcluded
	rank := 0
	for _, r := range roles {
		switch r {
		case const4contactus.SpaceMemberRoleExcluded, const4contactus.SpaceMemberRoleExMember:
			return const4contactus.SpaceMemberRoleExcluded
		case const4contactus.SpaceMemberRoleOwner:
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

func roleRank(role const4contactus.SpaceMemberRole) int {
	switch role {
	case const4contactus.SpaceMemberRoleOwner:
		return 4
	case const4contactus.SpaceMemberRoleAdmin:
		return 3
	case const4contactus.SpaceMemberRoleContributor:
		return 2
	case const4contactus.SpaceMemberRoleSpectator:
		return 1
	default:
		return 0
	}
}

func minRole(a, b const4contactus.SpaceMemberRole) const4contactus.SpaceMemberRole {
	if roleRank(a) <= roleRank(b) {
		return a
	}
	return b
}

func isReadableCockpitRole(role const4contactus.SpaceMemberRole) bool {
	return roleRank(role) >= 1
}

func contactBriefDisplayName(brief *briefs4contactus.ContactBrief) string {
	if brief.Title != "" {
		return brief.Title
	}
	if brief.Names != nil {
		return brief.Names.GetFullName()
	}
	return ""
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
		return nil, false, fmt.Errorf("spaces4cockpit: load user: %w", err)
	}
	if user.Data == nil || user.Data.MergedIntoUserID != "" {
		return nil, false, nil
	}
	if user.Data.Status != "" && user.Data.Status != dbmodels.StatusActive {
		return nil, false, nil
	}
	return user.Data, true, nil
}

// verifyExistingPersonalSpace reads spaces/{personalID} and requires that it
// is an active personal space whose record lists userID as its one and only
// user. Fails closed otherwise, so an archived, deleted, missing, foreign or
// mistyped personal space is never silently used or duplicated. Such a space,
// or a malformed ID, answers an error wrapping
// facade4cockpit.ErrPersonalSpaceUnavailable; a failed read answers the read
// error. Authority comes from the space record, never from users/{uid}.spaces.
func (a *Adapter) verifyExistingPersonalSpace(ctx context.Context, userID, personalID string) (string, error) {
	if coretypes.ValidateSpaceID(coretypes.SpaceID(personalID)) != nil {
		// NewSpaceKey panics on an invalid ID; a corrupt brief names no space.
		return "", fmt.Errorf("%w: spaces4cockpit: personal space ID is malformed", facade4cockpit.ErrPersonalSpaceUnavailable)
	}
	space := dbo4spaceus.NewSpaceEntry(coretypes.SpaceID(personalID))
	if err := a.db.Get(ctx, space.Record); err != nil {
		if record.IsNotFound(err) {
			return "", fmt.Errorf("%w: spaces4cockpit: personal space %q does not exist", facade4cockpit.ErrPersonalSpaceUnavailable, personalID)
		}
		return "", fmt.Errorf("spaces4cockpit: load personal space %q: %w", personalID, err)
	}
	if space.Data == nil || space.Data.Status != dbmodels.StatusActive {
		status := ""
		if space.Data != nil {
			status = space.Data.Status
		}
		return "", fmt.Errorf("%w: spaces4cockpit: personal space %q is not active (status %q)", facade4cockpit.ErrPersonalSpaceUnavailable, personalID, status)
	}
	if coretypes.CanonicalSpaceType(space.Data.Type) != coretypes.SpaceTypePersonal ||
		len(space.Data.UserIDs) != 1 || space.Data.UserIDs[0] != userID {
		return "", fmt.Errorf("%w: spaces4cockpit: space %q is not the user's own personal space", facade4cockpit.ErrPersonalSpaceUnavailable, personalID)
	}
	return personalID, nil
}

// resolvePersonalSpace checks every personal-typed brief in the user record,
// in ID order, and returns the first that verifyExistingPersonalSpace accepts.
// A stale brief for another user's personal space therefore never hides the
// user's own, and the answer does not depend on map iteration order. With no
// personal-typed brief it answers "", nil; when none verifies, the first
// brief's ErrPersonalSpaceUnavailable error; a failed read fails at once.
func (a *Adapter) resolvePersonalSpace(ctx context.Context, userID string, user *dbo4userus.UserDbo) (string, error) {
	ids := make([]string, 0, 1)
	for id := range user.GetSpaceBriefsByType(coretypes.SpaceTypePersonal) {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var firstErr error
	for _, id := range ids {
		personalID, err := a.verifyExistingPersonalSpace(ctx, userID, id)
		if err == nil {
			return personalID, nil
		}
		if !errors.Is(err, facade4cockpit.ErrPersonalSpaceUnavailable) {
			return "", err
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	return "", firstErr
}

// PersonalSpaceID returns the user's active personal space ID from users/{uid}
// and spaces/{personalID}, or "" if the user has no personal space yet.
// If the user references personal spaces none of which is an active personal
// space owned by the user alone, PersonalSpaceID fails closed with an error
// wrapping facade4cockpit.ErrPersonalSpaceUnavailable.
func (a *Adapter) PersonalSpaceID(ctx context.Context, userID string) (string, error) {
	user, found, err := a.loadActiveUser(ctx, userID)
	if err != nil || !found {
		return "", err
	}
	return a.resolvePersonalSpace(ctx, userID, user)
}

// EnsurePersonalSpace returns the user's active personal space ID, creating it
// via facade4spaceus.CreateSpace if the user does not have one yet.
// Fails closed if:
//   - userID is empty or does not correspond to an active Sneat user record,
//   - the user already references a personal space whose space record is missing,
//     archived, or deleted (never creates a second personal space),
//   - the user has an ext/auth/authorityPrincipals/{uid} claim and ctx carries
//     no verified authority admission, or
//   - the host has not registered contactus's space contributor.
//
// Note: the personal space's Cockpit module record (spaces/{personal}/ext/cockpit) is
// ensured atomically inside facade4cockpit's approval transaction.
func (a *Adapter) EnsurePersonalSpace(ctx context.Context, userID string) (string, error) {
	if userID == "" {
		return "", errors.New("spaces4cockpit: userID is required")
	}
	user, found, err := a.loadActiveUser(ctx, userID)
	if err != nil {
		return "", err
	}
	if !found {
		return "", fmt.Errorf("%w: spaces4cockpit: active user %q not found", facade4cockpit.ErrAccountUnavailable, userID)
	}
	if len(user.GetSpaceBriefsByType(coretypes.SpaceTypePersonal)) > 0 {
		return a.resolvePersonalSpace(ctx, userID, user)
	}

	if _, hasAdmission := contract4authority.FromContext(ctx); !hasAdmission {
		var claim struct {
			Version int `firestore:"version" json:"version"`
		}
		claimErr := a.db.Get(ctx, record.NewRecordWithData(contract4authority.PrincipalClaimKey(userID), &claim))
		if claimErr == nil {
			return "", ErrPersonalSpaceRequiresAuthorityAdmission
		}
		if !record.IsNotFound(claimErr) {
			return "", fmt.Errorf("spaces4cockpit: check authority claim: %w", claimErr)
		}
	}

	userCtx := facade.NewContextWithUserID(facade.WithSneatDB(ctx, a.db), userID)
	created, err := a.createSpace(userCtx, dto4spaceus.CreateSpaceRequest{
		Type: coretypes.SpaceTypePersonal,
	})
	if err != nil {
		if errors.Is(err, facade.ErrUnauthorized) {
			return "", ErrPersonalSpaceRequiresAuthorityAdmission
		}
		return "", fmt.Errorf("spaces4cockpit: ensure personal space: %w", err)
	}
	return string(created.Space.ID), nil
}

// resolveAuthoritativeMembership reads the authoritative space, contactus space
// module (spaces/{space}/ext/contactus), and contact record
// (spaces/{space}/ext/contactus/contacts/{cid}) from session.
// Authority comes strictly from ext/contactus (never users/{uid}.spaces).
func resolveAuthoritativeMembership(
	ctx context.Context,
	session dal.ReadSession,
	userID, spaceID string,
) (facade4cockpit.SpaceMemberInfo, error) {
	excluded := facade4cockpit.SpaceMemberInfo{Role: const4contactus.SpaceMemberRoleExcluded}
	if userID == "" || spaceID == "" {
		return excluded, nil
	}

	sid := coretypes.SpaceID(spaceID)
	if coretypes.ValidateSpaceID(sid) != nil {
		// NewSpaceKey panics on an invalid ID; a malformed ID names no space.
		return excluded, nil
	}
	space := dbo4spaceus.NewSpaceEntry(sid)
	if err := session.Get(ctx, space.Record); err != nil {
		if record.IsNotFound(err) {
			return excluded, nil
		}
		return facade4cockpit.SpaceMemberInfo{}, fmt.Errorf("spaces4cockpit: load space %s: %w", spaceID, err)
	}
	if space.Data == nil || space.Data.Status != dbmodels.StatusActive {
		return excluded, nil
	}
	info := facade4cockpit.SpaceMemberInfo{
		SpaceType:  coretypes.CanonicalSpaceType(space.Data.Type),
		SpaceTitle: space.Data.Title,
		Role:       const4contactus.SpaceMemberRoleExcluded,
	}
	info.PersonalOwner = info.SpaceType == coretypes.SpaceTypePersonal &&
		len(space.Data.UserIDs) == 1 && space.Data.UserIDs[0] == userID

	contactusSpace := dal4contactus.NewContactusSpaceEntry(sid)
	if err := session.Get(ctx, contactusSpace.Record); err != nil {
		if record.IsNotFound(err) {
			return info, nil
		}
		return facade4cockpit.SpaceMemberInfo{}, fmt.Errorf("spaces4cockpit: load contactus space %s: %w", spaceID, err)
	}
	if contactusSpace.Data == nil || !contactusSpace.Data.HasUserID(userID) {
		return info, nil
	}

	var (
		matchedID    string
		matchedBrief *briefs4contactus.ContactBrief
	)
	for cid, brief := range contactusSpace.Data.Contacts {
		if brief == nil || brief.UserID != userID {
			continue
		}
		if matchedID != "" {
			// Contradictory duplicate user bindings in ext/contactus: fail closed.
			return info, nil
		}
		matchedID = cid
		matchedBrief = brief
	}
	if matchedID == "" {
		return info, nil
	}

	contact := dal4contactus.NewContactEntry(sid, matchedID)
	if err := session.Get(ctx, contact.Record); err != nil {
		if record.IsNotFound(err) {
			return info, nil
		}
		return facade4cockpit.SpaceMemberInfo{}, fmt.Errorf("spaces4cockpit: load contact %s in space %s: %w", matchedID, spaceID, err)
	}
	if contact.Data == nil || contact.Data.UserID != userID || contact.Data.Status != dbmodels.StatusActive {
		return info, nil
	}

	// Both the ext/contactus brief and the contact document must grant the role;
	// taking the lower of the two prevents a stale projection from escalating.
	info.Role = minRole(MapSpaceRoles(matchedBrief.Roles), MapSpaceRoles(contact.Data.Roles))
	info.DisplayName = contactBriefDisplayName(matchedBrief)
	return info, nil
}

// SpaceMember reads the user's authoritative membership in spaceID from
// spaces/{spaceID}, spaces/{spaceID}/ext/contactus, and their contact document,
// returning their role, the space's type and title, and their display name.
func (a *Adapter) SpaceMember(ctx context.Context, userID, spaceID string) (facade4cockpit.SpaceMemberInfo, error) {
	info, err := resolveAuthoritativeMembership(ctx, a.db, userID, spaceID)
	if err != nil {
		return facade4cockpit.SpaceMemberInfo{}, err
	}
	if info.SpaceType == coretypes.SpaceTypePersonal && info.DisplayName == "" && userID != "" {
		if user, found, userErr := a.loadActiveUser(ctx, userID); userErr == nil && found {
			info.DisplayName = contactBriefDisplayName(&user.ContactBrief)
		}
	}
	return info, nil
}

// PortfolioMemberTx includes the sole-owner check for personal Spaces without a contact.
func (a *Adapter) PortfolioMemberTx(ctx context.Context, tx dal.ReadwriteTransaction, uid, sid string) (facade4cockpit.SpaceMemberInfo, error) {
	return resolveAuthoritativeMembership(ctx, tx, uid, sid)
}

// MemberRoleTx re-reads the user's authoritative membership role and space type
// from spaces/{space}, spaces/{space}/ext/contactus, and the user's contact
// document inside an open approval transaction.
func (a *Adapter) MemberRoleTx(
	ctx context.Context,
	tx dal.ReadwriteTransaction,
	userID, spaceID string,
) (const4contactus.SpaceMemberRole, coretypes.SpaceType, error) {
	if tx == nil {
		return "", "", errors.New("spaces4cockpit: tx is required")
	}
	info, err := resolveAuthoritativeMembership(ctx, tx, userID, spaceID)
	return info.Role, info.SpaceType, err
}

// UserSpaces lists the user's readable team and company spaces (where the
// authoritative role from spaces/{space}/ext/contactus is spectator or above)
// with their Cockpit settings from spaces/{space}/ext/cockpit, falling back to
// cockpit-spaces defaults when absent.
// The user record is used only to discover candidate space IDs; authority comes
// strictly from spaces/{space} and spaces/{space}/ext/contactus.
func (a *Adapter) UserSpaces(ctx context.Context, userID string) ([]facade4cockpit.SpaceSummary, error) {
	user, found, err := a.loadActiveUser(ctx, userID)
	if err != nil || !found {
		return nil, err
	}
	spaceIDs := make([]string, 0, len(user.Spaces))
	for id := range user.Spaces {
		if id != "" {
			spaceIDs = append(spaceIDs, id)
		}
	}
	sort.Strings(spaceIDs)

	var result []facade4cockpit.SpaceSummary
	for _, spaceID := range spaceIDs {
		info, err := resolveAuthoritativeMembership(ctx, a.db, userID, spaceID)
		if err != nil {
			return nil, err
		}
		if info.SpaceType != coretypes.SpaceTypeTeam && info.SpaceType != coretypes.SpaceTypeCompany {
			continue
		}
		if !isReadableCockpitRole(info.Role) {
			continue
		}

		defaults := dbo4cockpit.DefaultSpaceModule(info.SpaceType, time.Unix(0, 0).UTC())
		reqConfirm := defaults.RequireShareConfirmation
		reqLevel := defaults.RequestedLevel
		historyDays := defaults.SnapshotHistoryDays

		mod, modFound, err := dal4cockpit.GetSpaceModule(ctx, a.db, spaceID)
		if err != nil {
			return nil, fmt.Errorf("spaces4cockpit: load cockpit module for space %s: %w", spaceID, err)
		}
		if modFound && mod != nil {
			reqConfirm = mod.RequireShareConfirmation
			reqLevel = mod.RequestedLevel
			historyDays = mod.SnapshotHistoryDays
		}

		result = append(result, facade4cockpit.SpaceSummary{
			SpaceID:                  spaceID,
			SpaceType:                info.SpaceType,
			Title:                    info.SpaceTitle,
			Role:                     info.Role,
			RequireShareConfirmation: reqConfirm,
			RequestedLevel:           reqLevel,
			SnapshotHistoryDays:      historyDays,
		})
	}
	return result, nil
}
