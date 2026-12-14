// Package facade4cockpit implements Cockpit enrollment, approval, credential
// lifecycle, snapshot ingest, heartbeat handling, and rate limiting.
package facade4cockpit

import (
	"context"
	"net/http"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-dev/wb/api/cockpit"
)

// Clock supplies the current UTC time.
type Clock interface {
	Now() time.Time
}

// RealClock uses the system wall clock.
type RealClock struct{}

// Now returns the current UTC time.
func (RealClock) Now() time.Time { return time.Now().UTC() }

// ViewerInfo identifies the signed-in Sneat user for approval routes.
type ViewerInfo struct {
	GitHubID      string `json:"-"` // Verified provider identity. Never supplied by a client field.
	Authenticated bool
	UserID        string
}

// Viewer extracts the signed-in user identity from an HTTP request.
type Viewer interface {
	Viewer(r *http.Request) (ViewerInfo, error)
}

// SpaceSummary describes a space a user belongs to, with their role and Cockpit settings.
type SpaceSummary struct {
	SpaceID                  string
	SpaceType                coretypes.SpaceType
	Title                    string
	Role                     const4contactus.SpaceMemberRole
	RequireShareConfirmation bool
	RequestedLevel           cockpit.ShareLevel
	SnapshotHistoryDays      int
}

// SpaceMemberInfo describes a user's authoritative membership in a space,
// together with the space's type and title and the member's display name from
// the space's contactus brief.
type SpaceMemberInfo struct {
	SpaceType   coretypes.SpaceType
	SpaceTitle  string
	Role        const4contactus.SpaceMemberRole
	DisplayName string
	// PersonalOwner is true only for a personal space whose authoritative
	// space record lists userID as its one and only user. A personal space
	// may have no ext/contactus record, so Role cannot carry this.
	PersonalOwner bool
}

// Spaces integrates Cockpit with Sneat space membership and personal space lifecycle.
type Spaces interface {
	// PersonalSpaceID returns the user's personal space ID, or "" if not yet created.
	// It returns an error wrapping ErrPersonalSpaceUnavailable when the user's
	// record names a personal space that is missing, archived, or deleted.
	PersonalSpaceID(ctx context.Context, userID string) (string, error)
	// EnsurePersonalSpace returns the user's personal space ID, creating it if needed.
	EnsurePersonalSpace(ctx context.Context, userID string) (string, error)
	// UserSpaces returns the team and company spaces the user is a member of
	// (spectator or above) with their authoritative roles and Cockpit settings.
	UserSpaces(ctx context.Context, userID string) ([]SpaceSummary, error)
	// MemberRoleTx re-reads the user's authoritative membership role and space type
	// inside an open approval transaction.
	MemberRoleTx(ctx context.Context, tx dal.ReadwriteTransaction, userID, spaceID string) (const4contactus.SpaceMemberRole, coretypes.SpaceType, error)
	// SpaceMember reads the user's authoritative membership in spaceID, returning
	// their role, the space's type and title, and their display name from ext/contactus.
	SpaceMember(ctx context.Context, userID, spaceID string) (SpaceMemberInfo, error)
}

// AccountStatus reports whether a Sneat user account is still active.
// If nil on Service, account status is assumed active unless credentials are revoked.
type AccountStatus interface {
	IsAccountActive(ctx context.Context, userID string) (bool, error)
}

// LimitBucket identifies a rate-limited Cockpit operation.
type LimitBucket string

const (
	LimitSnapshot     LimitBucket = "snapshot"
	LimitHeartbeat    LimitBucket = "heartbeat"
	LimitConnectStart LimitBucket = "connect_start"
	LimitApprovalUser LimitBucket = "approval_user"
	LimitApprovalIP   LimitBucket = "approval_ip"
	LimitSetup        LimitBucket = "portfolio_setup"
	LimitInstallation LimitBucket = "portfolio_installation"
	LimitPortfolio    LimitBucket = "portfolio"
	LimitFleetRead    LimitBucket = "fleet_read"
)

// Limiter decides whether a request for (bucket, key) is within rate limits.
type Limiter interface {
	Allow(ctx context.Context, bucket LimitBucket, key string) (allowed bool, retryAfter time.Duration, err error)
}
