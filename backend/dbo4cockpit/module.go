// Package dbo4cockpit defines Firestore/dalgo record types and validation for Cockpit.
package dbo4cockpit

import (
	"errors"
	"fmt"
	"time"

	"github.com/sneat-dev/cockpit/backend/const4cockpit"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-dev/wb/api/cockpit"
)

// ErrInvalidRecord is wrapped by every dbo validation error.
var ErrInvalidRecord = errors.New("dbo4cockpit: invalid record")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidRecord, fmt.Sprintf(format, args...))
}

// SpaceModuleDbo is stored at spaces/{space}/ext/cockpit (cockpit-spaces#req:cockpit-module-record).
type SpaceModuleDbo struct {
	Portfolio                *PortfolioRepository `json:"portfolio,omitempty" firestore:"portfolio,omitempty"`
	RequireShareConfirmation bool                 `json:"require_share_confirmation" firestore:"require_share_confirmation"`
	RequestedLevel           cockpit.ShareLevel   `json:"requested_level" firestore:"requested_level"`
	SnapshotHistoryDays      int                  `json:"snapshot_history_days" firestore:"snapshot_history_days"`
	UpdatedAt                time.Time            `json:"updated_at" firestore:"updated_at"`
}

// DefaultSpaceModule returns the default Cockpit module settings for spaceType.
func DefaultSpaceModule(spaceType coretypes.SpaceType, now time.Time) *SpaceModuleDbo {
	return &SpaceModuleDbo{
		RequireShareConfirmation: spaceType == coretypes.SpaceTypeCompany,
		RequestedLevel:           cockpit.ShareRepositories,
		SnapshotHistoryDays:      const4cockpit.DefaultSnapshotHistoryDays,
		UpdatedAt:                now.UTC(),
	}
}

// Validate checks the Cockpit space module record.
func (m *SpaceModuleDbo) Validate() error {
	if m == nil {
		return invalid("space module is nil")
	}
	if !m.RequestedLevel.Valid() {
		return invalid("requested_level")
	}
	if m.SnapshotHistoryDays < 1 || m.SnapshotHistoryDays > const4cockpit.MaxSnapshotHistoryDays {
		return invalid("snapshot_history_days")
	}
	if m.UpdatedAt.IsZero() {
		return invalid("updated_at")
	}
	return nil
}
