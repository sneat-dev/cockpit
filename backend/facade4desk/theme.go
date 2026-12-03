package facade4desk

import (
	"context"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/desk/backend/dal4desk"
	"github.com/sneat-co/desk/backend/dbo4desk"
)

func validPreferenceOwner(uid string) bool {
	return uid != "" && uid != "." && uid != ".." && !strings.Contains(uid, "/")
}

func (s *Service) GetThemePreference(ctx context.Context, uid string) (dbo4desk.ThemePreference, error) {
	if !validPreferenceOwner(uid) {
		return dbo4desk.ThemePreference{}, ErrUnauthorized
	}
	return dal4desk.GetThemePreference(ctx, s.db, uid)
}

func (s *Service) SetThemePreference(ctx context.Context, uid string, preference dbo4desk.ThemePreference) error {
	if !validPreferenceOwner(uid) {
		return ErrUnauthorized
	}
	if !preference.Valid() {
		return ErrInvalidInput
	}
	return s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return dal4desk.SetThemePreference(ctx, tx, uid, preference)
	})
}
