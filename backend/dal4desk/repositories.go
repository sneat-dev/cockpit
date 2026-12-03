package dal4desk

import (
	"context"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/desk/backend/dbo4desk"
)

func GetSavedRepositories(ctx context.Context, db dal.Getter, uid string) (dbo4desk.SavedRepositories, error) {
	data, found, err := getOptional[dbo4desk.SavedRepositories](ctx, db, preferenceKey(uid, "repositories"))
	if !found || err != nil {
		return dbo4desk.SavedRepositories{Repositories: []dbo4desk.SavedRepository{}}, err
	}
	if data.Repositories == nil {
		data.Repositories = []dbo4desk.SavedRepository{}
	}
	return *data, nil
}

func SetSavedRepositories(ctx context.Context, db dal.Setter, uid string, data dbo4desk.SavedRepositories) error {
	return db.Set(ctx, record.NewRecordWithData(preferenceKey(uid, "repositories"), &data))
}
