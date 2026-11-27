// Package dbo4desk defines Firestore/dalgo record types and validation for Desk.
package dbo4desk

import (
	"errors"
	"fmt"
	"time"

	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-dev/desk/backend/const4desk"
	"github.com/sneat-dev/wb/api/desk"
)

// ErrInvalidRecord is wrapped by every dbo validation error.
var ErrInvalidRecord = errors.New("dbo4desk: invalid record")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidRecord, fmt.Sprintf(format, args...))
}

// SpaceModuleDbo is stored at spaces/{space}/ext/desk (desk-spaces#req:desk-module-record).
type SpaceModuleDbo struct {
	RequireShareConfirmation bool            `json:"require_share_confirmation" firestore:"require_share_confirmation"`
	RequestedLevel           desk.ShareLevel `json:"requested_level" firestore:"requested_level"`
	SnapshotHistoryDays      int             `json:"snapshot_history_days" firestore:"snapshot_history_days"`
	UpdatedAt                time.Time       `json:"updated_at" firestore:"updated_at"`
}

// DefaultSpaceModule returns the default Desk module settings for spaceType.
func DefaultSpaceModule(spaceType coretypes.SpaceType, now time.Time) *SpaceModuleDbo {
	return &SpaceModuleDbo{
		RequireShareConfirmation: spaceType == coretypes.SpaceTypeCompany,
		RequestedLevel:           desk.ShareRepositories,
		SnapshotHistoryDays:      const4desk.DefaultSnapshotHistoryDays,
		UpdatedAt:                now.UTC(),
	}
}

// Validate checks the Desk space module record.
func (m *SpaceModuleDbo) Validate() error {
	if m == nil {
		return invalid("space module is nil")
	}
	if !m.RequestedLevel.Valid() {
		return invalid("requested_level")
	}
	if m.SnapshotHistoryDays < 1 || m.SnapshotHistoryDays > const4desk.MaxSnapshotHistoryDays {
		return invalid("snapshot_history_days")
	}
	if m.UpdatedAt.IsZero() {
		return invalid("updated_at")
	}
	return nil
}
