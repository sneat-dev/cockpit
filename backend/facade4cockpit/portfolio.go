package facade4cockpit

import (
	"context"
	"errors"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-dev/cockpit/backend/dal4cockpit"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
)

var ErrPortfolioChanged = errors.New("portfolio source changed")

type PortfolioRequest struct {
	SpaceID    string  `json:"spaceId"`
	Action     string  `json:"action"`
	Org        string  `json:"org"`
	Repo       string  `json:"repo"`
	ExpectedID *string `json:"expectedRepositoryId"`
}

type PortfolioSnapshot struct {
	SpaceID  string                           `json:"spaceId"`
	Source   *dbo4cockpit.PortfolioRepository `json:"source,omitempty"`
	Revision string                           `json:"revision,omitempty"`
	Files    map[string]string                `json:"files,omitempty"`
	Problem  string                           `json:"problem,omitempty"`
}

type portfolioSpaces interface {
	PortfolioMemberTx(context.Context, dal.ReadwriteTransaction, string, string) (SpaceMemberInfo, error)
}

func portfolioAllowed(info SpaceMemberInfo, edit bool) bool {
	switch info.SpaceType {
	case coretypes.SpaceTypePersonal:
		return info.PersonalOwner
	case coretypes.SpaceTypeCompany, coretypes.SpaceTypeTeam:
		if edit {
			return info.Role == const4contactus.SpaceMemberRoleOwner || info.Role == const4contactus.SpaceMemberRoleAdmin
		}
		return IsReadableRole(info.Role)
	}
	return false
}

func (s *Service) portfolioAccess(ctx context.Context, uid, sid string, edit bool) error {
	if coretypes.ValidateSpaceID(coretypes.SpaceID(sid)) != nil {
		return ErrInvalidSpace
	}
	info, err := s.spaces.SpaceMember(ctx, uid, sid)
	if err != nil {
		return err
	}
	if !portfolioAllowed(info, edit) {
		return ErrForbidden
	}
	return nil
}

// Portfolio resolves one Space. Even an installation owner needs a readable
// membership. A selection is committed only after the snapshot is complete.
func (s *Service) Portfolio(ctx context.Context, v ViewerInfo, in PortfolioRequest) (PortfolioSnapshot, error) {
	var empty PortfolioSnapshot
	if !v.Authenticated || !validPreferenceOwner(v.UserID) || s.spaces == nil {
		return empty, ErrUnauthorized
	}
	edit := in.Action != "open"
	if (edit && in.Action != "select" && in.Action != "forget") || edit != (in.ExpectedID != nil) || (in.Action != "select" && (in.Org != "" || in.Repo != "" || in.SpaceID == "")) {
		return empty, ErrInvalidInput
	}
	sid := in.SpaceID
	if sid != "" {
		if err := s.portfolioAccess(ctx, v.UserID, sid, edit); err != nil {
			return empty, err
		}
	}
	result := PortfolioSnapshot{SpaceID: sid}
	if !edit {
		mod, found, err := dal4cockpit.GetSpaceModule(ctx, s.db, sid)
		if err != nil {
			return empty, err
		}
		if !found || mod.Portfolio == nil {
			return result, nil
		}
		result.Source = mod.Portfolio
		in.Org, in.Repo = result.Source.Org, result.Source.Repo
	}
	if in.Action != "forget" {
		ref, valid := (dbo4cockpit.SavedRepository{Host: "github.com", Org: in.Org, Repo: in.Repo}).Normalize()
		if !valid {
			return empty, ErrInvalidInput
		}
		reader, err := s.portfolioReader(ctx, v.GitHubID, ref, sid, edit)
		if err == nil && !edit && reader.id != result.Source.RepositoryID {
			err = ErrForbidden
		}
		if err == nil {
			result.Revision, result.Files, err = reader.files(ctx)
		}
		if errors.Is(err, ErrPortfolioRate) {
			if sid != "" {
				if check := s.portfolioAccess(ctx, v.UserID, sid, edit); check != nil {
					return empty, check
				}
			}
			return empty, err
		}
		if !edit {
			if check := s.portfolioAccess(ctx, v.UserID, sid, false); check != nil {
				return empty, check
			}
			if err != nil {
				result.Revision, result.Files = "", nil
				result.Problem = "unavailable"
				if errors.Is(err, ErrGitHubUpstream) || errors.Is(err, ErrGitHubAppNotConfigured) {
					result.Problem = "upstream"
				}
				if errors.Is(err, ErrInvalidInput) {
					result.Problem = "invalid"
				}
				if errors.Is(err, ErrPayloadTooLarge) {
					result.Problem = "limit"
				}
			}
			return result, nil
		}
		if err != nil {
			return empty, err
		}
		result.Source = &dbo4cockpit.PortfolioRepository{Org: ref.Org, Repo: ref.Repo, RepositoryID: reader.id}
		if sid == "" {
			if *in.ExpectedID != "" {
				return empty, ErrInvalidInput
			}
			sid, err = s.spaces.EnsurePersonalSpace(ctx, v.UserID)
			if err != nil || sid == "" || coretypes.ValidateSpaceID(coretypes.SpaceID(sid)) != nil {
				return empty, ErrPersonalSpaceUnavailable
			}
			result.SpaceID = sid
		}
	}
	member, ok := s.spaces.(portfolioSpaces)
	if !ok {
		return empty, ErrNotConfigured
	}
	err := s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		info, err := member.PortfolioMemberTx(ctx, tx, v.UserID, sid)
		if err != nil {
			return err
		}
		if !portfolioAllowed(info, true) || (in.SpaceID == "" && !info.PersonalOwner) {
			return ErrForbidden
		}
		mod, found, err := dal4cockpit.GetSpaceModule(ctx, tx, sid)
		if err != nil {
			return err
		}
		now := s.clock.Now().UTC()
		if !found {
			mod = dbo4cockpit.DefaultSpaceModule(info.SpaceType, now)
		}
		id := ""
		if mod.Portfolio != nil {
			id = mod.Portfolio.RepositoryID
		}
		if id != *in.ExpectedID {
			return ErrPortfolioChanged
		}
		if mod.Portfolio == nil && result.Source == nil {
			return nil
		}
		mod.Portfolio = result.Source
		mod.UpdatedAt = now
		return dal4cockpit.SetSpaceModule(ctx, tx, sid, mod)
	})
	if err != nil {
		return empty, err
	}
	return result, nil
}
