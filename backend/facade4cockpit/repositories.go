package facade4cockpit

import (
	"context"
	"errors"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-dev/cockpit/backend/dal4cockpit"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
)

var ErrSavedRepositoriesLimit = errors.New("saved repository limit reached")

func (s *Service) GetSavedRepositories(ctx context.Context, uid string) (dbo4cockpit.SavedRepositories, error) {
	if !validPreferenceOwner(uid) {
		return dbo4cockpit.SavedRepositories{}, ErrUnauthorized
	}
	return dal4cockpit.GetSavedRepositories(ctx, s.db, uid)
}

// ChangeSavedRepository applies one idempotent change. A second browser cannot
// discard unrelated entries by writing a list it read before the first browser.
func (s *Service) ChangeSavedRepository(ctx context.Context, uid string, ref dbo4cockpit.SavedRepository, save bool) (list dbo4cockpit.SavedRepositories, err error) {
	if !validPreferenceOwner(uid) {
		return list, ErrUnauthorized
	}
	ref, valid := ref.Normalize()
	if !valid {
		return list, ErrInvalidInput
	}
	err = s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		current, err := dal4cockpit.GetSavedRepositories(ctx, tx, uid)
		if err != nil {
			return err
		}
		list = current
		index := slices.Index(list.Repositories, ref)
		if save == (index >= 0) {
			return nil
		}
		if save {
			if len(list.Repositories) >= dbo4cockpit.MaxSavedRepositories {
				return ErrSavedRepositoriesLimit
			}
			list.Repositories = append(list.Repositories, ref)
		} else {
			list.Repositories = slices.Delete(list.Repositories, index, index+1)
		}
		list.Version++
		return dal4cockpit.SetSavedRepositories(ctx, tx, uid, list)
	})
	return list, err
}
