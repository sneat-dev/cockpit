package deskext

import (
	"context"
	"errors"

	"github.com/sneat-dev/desk/backend/facade4desk"
)

// ErrSpacesNotWired is returned by UnwiredSpaces until the Sneat spaceus
// adapter is wired in the host (sneat-go).
var ErrSpacesNotWired = errors.New("desk: spaces adapter not wired")

// UnwiredSpaces is a documented stub implementing facade4desk.Spaces.
//
// sneat-core-modules/spaceus requires a facade.ContextWithUser, userus worker,
// and registered contactus space contributor to create a personal space and
// enumerate user space memberships. Until sneat-go wires a concrete adapter
// bridging spaceus and userus into Desk, production defaults fail closed with
// ErrSpacesNotWired.
type UnwiredSpaces struct{}

// PersonalSpaceID returns ErrSpacesNotWired.
func (UnwiredSpaces) PersonalSpaceID(context.Context, string) (string, error) {
	return "", ErrSpacesNotWired
}

// EnsurePersonalSpace returns ErrSpacesNotWired.
func (UnwiredSpaces) EnsurePersonalSpace(context.Context, string) (string, error) {
	return "", ErrSpacesNotWired
}

// UserSpaces returns ErrSpacesNotWired.
func (UnwiredSpaces) UserSpaces(context.Context, string) ([]facade4desk.SpaceSummary, error) {
	return nil, ErrSpacesNotWired
}

var _ facade4desk.Spaces = UnwiredSpaces{}
