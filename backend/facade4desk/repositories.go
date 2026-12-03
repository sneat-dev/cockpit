package facade4desk

import (
	"context"
	"errors"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/desk/backend/dal4desk"
	"github.com/sneat-co/desk/backend/dbo4desk"
)

var ErrSavedRepositoriesLimit = errors.New("saved repository limit reached")

func (s *Service) GetSavedRepositories(ctx context.Context, uid string) (dbo4desk.SavedRepositories, error) {
	if !validPreferenceOwner(uid) {
		return dbo4desk.SavedRepositories{}, ErrUnauthorized
	}
	return dal4desk.GetSavedRepositories(ctx, s.db, uid)
}

// ChangeSavedRepository applies one idempotent change. A second browser cannot
// discard unrelated entries by writing a list it read before the first browser.
func (s *Service) ChangeSavedRepository(ctx context.Context, uid string, ref dbo4desk.SavedRepository, save bool) (list dbo4desk.SavedRepositories, err error) {
	if !validPreferenceOwner(uid) {
		return list, ErrUnauthorized
	}
	ref, valid := ref.Normalize()
	if !valid {
		return list, ErrInvalidInput
	}
	err = s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		current, err := dal4desk.GetSavedRepositories(ctx, tx, uid)
		if err != nil {
			return err
		}
		list = current
		index := slices.Index(list.Repositories, ref)
		if save == (index >= 0) {
			return nil
		}
		if save {
			if len(list.Repositories) >= dbo4desk.MaxSavedRepositories {
				return ErrSavedRepositoriesLimit
			}
			list.Repositories = append(list.Repositories, ref)
		} else {
			list.Repositories = slices.Delete(list.Repositories, index, index+1)
		}
		list.Version++
		return dal4desk.SetSavedRepositories(ctx, tx, uid, list)
	})
	return list, err
}
