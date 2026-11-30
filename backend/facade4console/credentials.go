package facade4console

import (
	"context"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/console/backend/const4console"
	"github.com/sneat-co/console/backend/dal4console"
	"github.com/sneat-co/console/backend/dbo4console"
	"github.com/sneat-dev/wb/api/console"
)

// AuthMachine is the verified machine identity resolved from a machine credential bearer.
type AuthMachine struct {
	CredentialDigest string
	OwnerUserID      string
	PersonalSpaceID  string
	MachineID        string
	MachineKeyID     string
	Scopes           []console.Scope
}

// AuthenticateMachine verifies rawToken, checks requiredScope and account status,
// and updates last_used_at at most once an hour (console-ingest#req:machine-credential).
// Every failure returns ErrUnauthorized (mapped to HTTP 401, never 403).
func (s *Service) AuthenticateMachine(ctx context.Context, rawToken string, requiredScope console.Scope) (*AuthMachine, error) {
	if rawToken == "" || len(rawToken) > console.MaxCredentialLength {
		return nil, ErrUnauthorized
	}
	digest := Digest(s.pepper, rawToken)
	cred, found, err := dal4console.GetCredential(ctx, s.db, digest)
	if err != nil {
		return nil, err
	}
	if !found || cred.Revoked || !cred.HasScope(requiredScope) {
		return nil, ErrUnauthorized
	}
	if s.accounts != nil {
		active, err := s.accounts.IsAccountActive(ctx, cred.OwnerUserID)
		if err != nil {
			return nil, err
		}
		if !active {
			return nil, ErrUnauthorized
		}
	}

	now := s.clock.Now().UTC()
	if cred.LastUsedAt.IsZero() || now.Sub(cred.LastUsedAt) >= const4console.CredentialLastUsedMinInterval {
		err = s.db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
			current, ok, err := dal4console.GetCredential(txCtx, tx, digest)
			if err != nil || !ok || current.Revoked {
				return err
			}
			if current.LastUsedAt.IsZero() || now.Sub(current.LastUsedAt) >= const4console.CredentialLastUsedMinInterval {
				current.LastUsedAt = now
				return dal4console.SetCredential(txCtx, tx, current)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	return &AuthMachine{
		CredentialDigest: cred.Digest,
		OwnerUserID:      cred.OwnerUserID,
		PersonalSpaceID:  cred.PersonalSpaceID,
		MachineID:        cred.MachineID,
		MachineKeyID:     cred.MachineKeyID,
		Scopes:           append([]console.Scope(nil), cred.Scopes...),
	}, nil
}

// AuthenticateMachineForDelete verifies rawToken for DELETE /v0/console/machines/self.
// If the credential was specifically revoked by a previous disconnect (and the owner's
// account is still active and scope matches), alreadyDisconnected is true so the handler
// can answer 404 (idempotent disconnect per console-ingest#ac:reconnect-and-disconnect).
// Reconnect-rotated, deleted, disabled-account, unscoped, or unknown credentials answer 401.
func (s *Service) AuthenticateMachineForDelete(ctx context.Context, rawToken string) (auth *AuthMachine, alreadyDisconnected bool, err error) {
	if rawToken == "" || len(rawToken) > console.MaxCredentialLength {
		return nil, false, ErrUnauthorized
	}
	digest := Digest(s.pepper, rawToken)
	cred, found, err := dal4console.GetCredential(ctx, s.db, digest)
	if err != nil {
		return nil, false, err
	}
	if !found || !cred.HasScope(console.ScopeMachineReadSelf) {
		return nil, false, ErrUnauthorized
	}
	if s.accounts != nil {
		active, err := s.accounts.IsAccountActive(ctx, cred.OwnerUserID)
		if err != nil {
			return nil, false, err
		}
		if !active {
			return nil, false, ErrUnauthorized
		}
	}
	if cred.Revoked {
		if cred.RevokedReason == dbo4console.RevokedReasonDisconnected || cred.RevokedReason == dbo4console.RevokedReasonDeleted {
			return &AuthMachine{
				CredentialDigest: cred.Digest,
				OwnerUserID:      cred.OwnerUserID,
				PersonalSpaceID:  cred.PersonalSpaceID,
				MachineID:        cred.MachineID,
				MachineKeyID:     cred.MachineKeyID,
				Scopes:           append([]console.Scope(nil), cred.Scopes...),
			}, true, nil
		}
		return nil, false, ErrUnauthorized
	}
	return &AuthMachine{
		CredentialDigest: cred.Digest,
		OwnerUserID:      cred.OwnerUserID,
		PersonalSpaceID:  cred.PersonalSpaceID,
		MachineID:        cred.MachineID,
		MachineKeyID:     cred.MachineKeyID,
		Scopes:           append([]console.Scope(nil), cred.Scopes...),
	}, false, nil
}

// RevokeOwnerCredentials revokes every credential belonging to ownerUserID
// when the owner's Sneat account is deleted or disabled (console-ingest#req:revocation).
func (s *Service) RevokeOwnerCredentials(ctx context.Context, ownerUserID string) (int, error) {
	creds, err := dal4console.ListCredentialsByOwner(ctx, s.db, ownerUserID)
	if err != nil {
		return 0, err
	}
	now := s.clock.Now().UTC()
	revoked := 0
	err = s.db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		toUpdate := make([]*dbo4console.CredentialDbo, 0, len(creds))
		for _, c := range creds {
			current, ok, err := dal4console.GetCredential(txCtx, tx, c.Digest)
			if err != nil {
				return err
			}
			if !ok || current.Revoked {
				continue
			}
			current.Revoked = true
			current.RevokedReason = dbo4console.RevokedReasonAccountDisabled
			current.RevokedAt = now
			toUpdate = append(toUpdate, current)
		}
		for _, current := range toUpdate {
			if err := dal4console.SetCredential(txCtx, tx, current); err != nil {
				return err
			}
		}
		revoked = len(toUpdate)
		return nil
	})
	if err == nil && s.accountCache != nil {
		s.accountCache.Invalidate(ownerUserID)
	}
	return revoked, err
}
