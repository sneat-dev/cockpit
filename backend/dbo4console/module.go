// Package dbo4console defines Firestore/dalgo record types and validation for Console.
package dbo4console

import (
	"errors"
	"fmt"
	"time"

	"github.com/sneat-co/console/backend/const4console"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-dev/wb/api/console"
)

// ErrInvalidRecord is wrapped by every dbo validation error.
var ErrInvalidRecord = errors.New("dbo4console: invalid record")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidRecord, fmt.Sprintf(format, args...))
}

// SpaceModuleDbo is stored at spaces/{space}/ext/console (console-spaces#req:console-module-record).
type SpaceModuleDbo struct {
	RequireShareConfirmation bool               `json:"require_share_confirmation" firestore:"require_share_confirmation"`
	RequestedLevel           console.ShareLevel `json:"requested_level" firestore:"requested_level"`
	SnapshotHistoryDays      int                `json:"snapshot_history_days" firestore:"snapshot_history_days"`
	UpdatedAt                time.Time          `json:"updated_at" firestore:"updated_at"`
}

// DefaultSpaceModule returns the default Console module settings for spaceType.
func DefaultSpaceModule(spaceType coretypes.SpaceType, now time.Time) *SpaceModuleDbo {
	return &SpaceModuleDbo{
		RequireShareConfirmation: spaceType == coretypes.SpaceTypeCompany,
		RequestedLevel:           console.ShareRepositories,
		SnapshotHistoryDays:      const4console.DefaultSnapshotHistoryDays,
		UpdatedAt:                now.UTC(),
	}
}

// Validate checks the Console space module record.
func (m *SpaceModuleDbo) Validate() error {
	if m == nil {
		return invalid("space module is nil")
	}
	if !m.RequestedLevel.Valid() {
		return invalid("requested_level")
	}
	if m.SnapshotHistoryDays < 1 || m.SnapshotHistoryDays > const4console.MaxSnapshotHistoryDays {
		return invalid("snapshot_history_days")
	}
	if m.UpdatedAt.IsZero() {
		return invalid("updated_at")
	}
	return nil
}
