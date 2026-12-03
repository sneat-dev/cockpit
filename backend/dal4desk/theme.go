package dal4desk

import (
	"context"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/desk/backend/const4desk"
	"github.com/sneat-co/desk/backend/dbo4desk"
)

func preferenceKey(uid, name string) *record.Key {
	user := record.NewKeyWithID("users", uid)
	module := record.NewKeyWithParentAndID(user, const4desk.ExtCollection, string(const4desk.ExtensionID))
	return record.NewKeyWithParentAndID(module, "preferences", name)
}

func GetThemePreference(ctx context.Context, db dal.Getter, uid string) (dbo4desk.ThemePreference, error) {
	data, found, err := getOptional[dbo4desk.ThemePreference](ctx, db, preferenceKey(uid, "appearance"))
	if err != nil || !found {
		return dbo4desk.ThemePreference{}, err
	}
	return *data, nil
}

func SetThemePreference(ctx context.Context, db dal.Setter, uid string, preference dbo4desk.ThemePreference) error {
	return db.Set(ctx, record.NewRecordWithData(preferenceKey(uid, "appearance"), &preference))
}
