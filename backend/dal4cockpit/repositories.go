package dal4cockpit

import (
	"context"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
)

func GetSavedRepositories(ctx context.Context, db dal.Getter, uid string) (dbo4cockpit.SavedRepositories, error) {
	data, found, err := getOptional[dbo4cockpit.SavedRepositories](ctx, db, preferenceKey(uid, "repositories"))
	if !found || err != nil {
		return dbo4cockpit.SavedRepositories{Repositories: []dbo4cockpit.SavedRepository{}}, err
	}
	if data.Repositories == nil {
		data.Repositories = []dbo4cockpit.SavedRepository{}
	}
	return *data, nil
}

func SetSavedRepositories(ctx context.Context, db dal.Setter, uid string, data dbo4cockpit.SavedRepositories) error {
	return db.Set(ctx, record.NewRecordWithData(preferenceKey(uid, "repositories"), &data))
}
