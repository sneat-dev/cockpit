package facade4cockpit

import (
	"context"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-dev/cockpit/backend/dal4cockpit"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
)

func validPreferenceOwner(uid string) bool {
	return uid != "" && uid != "." && uid != ".." && !strings.Contains(uid, "/")
}

func (s *Service) GetThemePreference(ctx context.Context, uid string) (dbo4cockpit.ThemePreference, error) {
	if !validPreferenceOwner(uid) {
		return dbo4cockpit.ThemePreference{}, ErrUnauthorized
	}
	return dal4cockpit.GetThemePreference(ctx, s.db, uid)
}

func (s *Service) SetThemePreference(ctx context.Context, uid string, preference dbo4cockpit.ThemePreference) error {
	if !validPreferenceOwner(uid) {
		return ErrUnauthorized
	}
	if !preference.Valid() {
		return ErrInvalidInput
	}
	return s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return dal4cockpit.SetThemePreference(ctx, tx, uid, preference)
	})
}
