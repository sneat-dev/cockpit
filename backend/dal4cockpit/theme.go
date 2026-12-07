package dal4cockpit

import (
	"context"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-dev/cockpit/backend/const4cockpit"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
)

func preferenceKey(uid, name string) *record.Key {
	user := record.NewKeyWithID("users", uid)
	module := record.NewKeyWithParentAndID(user, const4cockpit.ExtCollection, string(const4cockpit.ExtensionID))
	return record.NewKeyWithParentAndID(module, "preferences", name)
}

func GetThemePreference(ctx context.Context, db dal.Getter, uid string) (dbo4cockpit.ThemePreference, error) {
	data, found, err := getOptional[dbo4cockpit.ThemePreference](ctx, db, preferenceKey(uid, "appearance"))
	if err != nil || !found {
		return dbo4cockpit.ThemePreference{}, err
	}
	return *data, nil
}

func SetThemePreference(ctx context.Context, db dal.Setter, uid string, preference dbo4cockpit.ThemePreference) error {
	return db.Set(ctx, record.NewRecordWithData(preferenceKey(uid, "appearance"), &preference))
}
