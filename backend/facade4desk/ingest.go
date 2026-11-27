package facade4desk

import (
	"context"
	"fmt"
	"sort"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-dev/desk/backend/const4desk"
	"github.com/sneat-dev/desk/backend/dal4desk"
	"github.com/sneat-dev/desk/backend/dbo4desk"
	"github.com/sneat-dev/wb/api/desk"
)

// PublishSnapshot validates and stores a snapshot (desk-ingest#req:snapshot-acceptance).
// When hash matches the latest accepted hash, it returns the existing receipt and writes nothing.
func (s *Service) PublishSnapshot(ctx context.Context, auth *AuthMachine, req desk.SnapshotRequest) (desk.SnapshotReceipt, error) {
	if auth == nil {
		return desk.SnapshotReceipt{}, ErrUnauthorized
	}
	// SnapshotRequest.Validate checks fields and runs desk.CheckLevel.
	if err := req.Validate(); err != nil {
		return desk.SnapshotReceipt{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}

	var receipt desk.SnapshotReceipt
	err := s.db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		machine, found, err := dal4desk.GetMachine(txCtx, tx, auth.PersonalSpaceID, auth.MachineKeyID)
		if err != nil {
			return err
		}
		if !found {
			return ErrUnauthorized
		}
		if levelRank(req.Detail) > levelRank(machine.Detail) {
			return ErrDetailExceedsMachine
		}
		if req.TaskKeyID != "" && machine.TaskKeyID != "" && machine.TaskKeyID != req.TaskKeyID {
			return ErrTaskKeyMismatch
		}
		if machine.LastSnapshotHash != "" && machine.LastSnapshotHash == req.Hash {
			receipt = desk.SnapshotReceipt{
				Hash:       machine.LastSnapshotHash,
				AcceptedAt: machine.LastSnapshotAt,
			}
			return nil
		}

		now := s.clock.Now().UTC()
		snap := &dbo4desk.SnapshotDbo{
			SchemaVersion: req.SchemaVersion,
			Detail:        req.Detail,
			TaskKeyID:     req.TaskKeyID,
			ObservedAt:    req.ObservedAt.UTC(),
			AcceptedAt:    now,
			Hash:          req.Hash,
			Envelope:      string(req.Envelope),
		}
		histSuffix, err := GenerateID(s.rand)
		if err != nil {
			return err
		}
		historyID := fmt.Sprintf("%020d_%s", now.UnixNano(), histSuffix[:8])

		if err := dal4desk.SetLatestSnapshot(txCtx, tx, auth.PersonalSpaceID, auth.MachineKeyID, snap); err != nil {
			return err
		}
		if err := dal4desk.SetSnapshotHistory(txCtx, tx, auth.PersonalSpaceID, auth.MachineKeyID, historyID, snap); err != nil {
			return err
		}
		if machine.TaskKeyID == "" && req.TaskKeyID != "" {
			machine.TaskKeyID = req.TaskKeyID
		}
		machine.LastSnapshotHash = req.Hash
		machine.LastSnapshotAt = now
		machine.UpdatedAt = now
		if err := dal4desk.SetMachine(txCtx, tx, auth.PersonalSpaceID, auth.MachineKeyID, machine); err != nil {
			return err
		}

		receipt = desk.SnapshotReceipt{
			Hash:       req.Hash,
			AcceptedAt: now,
		}
		return nil
	})
	return receipt, err
}

// RecordHeartbeat updates only last_heartbeat_at and wb_version at most once a minute
// per machine (desk-ingest#req:heartbeat-acceptance).
func (s *Service) RecordHeartbeat(ctx context.Context, auth *AuthMachine, req desk.HeartbeatRequest) error {
	if auth == nil {
		return ErrUnauthorized
	}
	if err := req.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	return s.db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		machine, found, err := dal4desk.GetMachine(txCtx, tx, auth.PersonalSpaceID, auth.MachineKeyID)
		if err != nil {
			return err
		}
		if !found {
			return ErrUnauthorized
		}
		now := s.clock.Now().UTC()
		if !machine.LastHeartbeatAt.IsZero() && now.Sub(machine.LastHeartbeatAt) < const4desk.HeartbeatMinWriteInterval {
			return nil
		}
		machine.LastHeartbeatAt = now
		machine.WBVersion = req.WBVersion
		machine.UpdatedAt = now
		return dal4desk.SetMachine(txCtx, tx, auth.PersonalSpaceID, auth.MachineKeyID, machine)
	})
}

// GetMachineSelf builds a desk.MachineSelf from the machine record and its shares
// (desk-ingest#req:machine-self).
func (s *Service) GetMachineSelf(ctx context.Context, auth *AuthMachine) (desk.MachineSelf, error) {
	if auth == nil {
		return desk.MachineSelf{}, ErrUnauthorized
	}
	var self desk.MachineSelf
	err := s.db.RunReadonlyTransaction(ctx, func(txCtx context.Context, tx dal.ReadTransaction) error {
		machine, found, err := dal4desk.GetMachine(txCtx, tx, auth.PersonalSpaceID, auth.MachineKeyID)
		if err != nil {
			return err
		}
		if !found {
			return ErrUnauthorized
		}
		shares := make([]desk.Share, 0, len(machine.SharedSpaceIDs))
		for _, sid := range machine.SharedSpaceIDs {
			sh, ok, err := dal4desk.GetShare(txCtx, tx, sid, auth.MachineKeyID)
			if err != nil {
				return err
			}
			if !ok || sh.State == dbo4desk.ShareStateRevoked {
				continue
			}
			shares = append(shares, desk.Share{
				SpaceID: sh.SpaceID,
				Level:   sh.Level,
				State:   desk.ShareState(sh.State),
			})
		}
		sort.Slice(shares, func(i, j int) bool { return shares[i].SpaceID < shares[j].SpaceID })
		self = desk.MachineSelf{
			Machine:          desk.MachineRef{ID: machine.MachineID, Name: machine.Name},
			PersonalSpaceID:  machine.PersonalSpaceID,
			Shares:           shares,
			Detail:           machine.Detail,
			LastSnapshotHash: machine.LastSnapshotHash,
			LastSnapshotAt:   machine.LastSnapshotAt,
			LastHeartbeatAt:  machine.LastHeartbeatAt,
		}
		return nil
	})
	return self, err
}

// DisconnectMachine revokes the credential and deletes the machine, its snapshots,
// history, and shares (desk-ingest#req:revocation). Returns ErrNotFound if already gone.
func (s *Service) DisconnectMachine(ctx context.Context, auth *AuthMachine) error {
	if auth == nil {
		return ErrUnauthorized
	}
	return s.removeMachine(ctx, auth.OwnerUserID, auth.PersonalSpaceID, auth.MachineID, auth.CredentialDigest, dbo4desk.RevokedReasonDisconnected, dbo4desk.AuditMachineDisconnected)
}

// DeleteMachine deletes a machine in Desk, revoking its credential and deleting
// its snapshots, history, and shares (desk-ingest#req:revocation, desk-spaces#req:snapshot-stored-once).
func (s *Service) DeleteMachine(ctx context.Context, ownerUserID, personalSpaceID, machineID string) error {
	return s.removeMachine(ctx, ownerUserID, personalSpaceID, machineID, "", dbo4desk.RevokedReasonDeleted, dbo4desk.AuditMachineDeleted)
}

func (s *Service) removeMachine(
	ctx context.Context,
	ownerUserID, personalSpaceID, machineID, explicitCredDigest string,
	reason dbo4desk.RevokedReason,
	action dbo4desk.AuditAction,
) error {
	machineKeyID := dal4desk.OwnerScopedMachineKey(ownerUserID, machineID)
	var notFound bool

	err := s.db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		// === READ PHASE ===
		machine, machineFound, err := dal4desk.GetMachine(txCtx, tx, personalSpaceID, machineKeyID)
		if err != nil {
			return err
		}
		credDigest := explicitCredDigest
		if machineFound && machine.CredentialDigest != "" {
			credDigest = machine.CredentialDigest
		}
		var cred *dbo4desk.CredentialDbo
		var credFound bool
		if credDigest != "" {
			cred, credFound, err = dal4desk.GetCredential(txCtx, tx, credDigest)
			if err != nil {
				return err
			}
		}
		if !machineFound {
			notFound = true
			if credFound && !cred.Revoked {
				cred.Revoked = true
				cred.RevokedReason = reason
				cred.RevokedAt = s.clock.Now().UTC()
				return dal4desk.SetCredential(txCtx, tx, cred)
			}
			return nil
		}

		_, latestFound, err := dal4desk.GetLatestSnapshot(txCtx, tx, personalSpaceID, machineKeyID)
		if err != nil {
			return err
		}
		historyKeys, err := dal4desk.ListSnapshotHistoryKeys(txCtx, tx, personalSpaceID, machineKeyID)
		if err != nil {
			return err
		}
		shares := make([]*dbo4desk.ShareDbo, 0, len(machine.SharedSpaceIDs))
		for _, sid := range machine.SharedSpaceIDs {
			sh, ok, err := dal4desk.GetShare(txCtx, tx, sid, machineKeyID)
			if err != nil {
				return err
			}
			if ok {
				shares = append(shares, sh)
			}
		}

		// === WRITE PHASE ===
		now := s.clock.Now().UTC()
		if credFound && !cred.Revoked {
			cred.Revoked = true
			cred.RevokedReason = reason
			cred.RevokedAt = now
			if err := dal4desk.SetCredential(txCtx, tx, cred); err != nil {
				return err
			}
		}
		if latestFound {
			if err := dal4desk.DeleteLatestSnapshot(txCtx, tx, personalSpaceID, machineKeyID); err != nil {
				return err
			}
		}
		if len(historyKeys) > 0 {
			if err := tx.DeleteMulti(txCtx, historyKeys); err != nil {
				return err
			}
		}
		for _, sh := range shares {
			if err := dal4desk.DeleteShare(txCtx, tx, sh.SpaceID, machineKeyID); err != nil {
				return err
			}
			evID, err := GenerateID(s.rand)
			if err != nil {
				return err
			}
			if err := dal4desk.SetAuditEvent(txCtx, tx, &dbo4desk.AuditEventDbo{
				ID:          evID,
				SpaceID:     sh.SpaceID,
				Action:      dbo4desk.AuditShareRevoked,
				ActorUserID: ownerUserID,
				OccurredAt:  now,
				OwnerUserID: ownerUserID,
				MachineID:   machineID,
				LevelBefore: string(sh.Level),
				ShareState:  string(dbo4desk.ShareStateRevoked),
			}); err != nil {
				return err
			}
		}
		if err := dal4desk.DeleteMachine(txCtx, tx, personalSpaceID, machineKeyID); err != nil {
			return err
		}
		evID, err := GenerateID(s.rand)
		if err != nil {
			return err
		}
		return dal4desk.SetAuditEvent(txCtx, tx, &dbo4desk.AuditEventDbo{
			ID:          evID,
			SpaceID:     personalSpaceID,
			Action:      action,
			ActorUserID: ownerUserID,
			OccurredAt:  now,
			OwnerUserID: ownerUserID,
			MachineID:   machineID,
			LevelBefore: string(machine.Detail),
		})
	})
	if err != nil {
		return err
	}
	if notFound {
		return ErrNotFound
	}
	return nil
}

// PruneSnapshotHistory removes history entries older than the longest snapshot_history_days
// among the machine's personal space and every space with an active share
// (desk-spaces#req:snapshot-stored-once, plan task-6).
func (s *Service) PruneSnapshotHistory(ctx context.Context, ownerUserID, personalSpaceID, machineID string) (int, error) {
	machineKeyID := dal4desk.OwnerScopedMachineKey(ownerUserID, machineID)
	var pruned int
	err := s.db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		machine, found, err := dal4desk.GetMachine(txCtx, tx, personalSpaceID, machineKeyID)
		if err != nil || !found {
			return err
		}
		maxDays := const4desk.DefaultSnapshotHistoryDays
		if mod, ok, err := dal4desk.GetSpaceModule(txCtx, tx, personalSpaceID); err != nil {
			return err
		} else if ok && mod.SnapshotHistoryDays > 0 {
			maxDays = mod.SnapshotHistoryDays
		}
		for _, sid := range machine.SharedSpaceIDs {
			sh, ok, err := dal4desk.GetShare(txCtx, tx, sid, machineKeyID)
			if err != nil {
				return err
			}
			if !ok || sh.State != dbo4desk.ShareStateActive {
				continue
			}
			mod, modOK, err := dal4desk.GetSpaceModule(txCtx, tx, sid)
			if err != nil {
				return err
			}
			days := const4desk.DefaultSnapshotHistoryDays
			if modOK && mod.SnapshotHistoryDays > 0 {
				days = mod.SnapshotHistoryDays
			}
			if days > maxDays {
				maxDays = days
			}
		}
		if maxDays > const4desk.MaxSnapshotHistoryDays {
			maxDays = const4desk.MaxSnapshotHistoryDays
		}
		cutoff := s.clock.Now().UTC().AddDate(0, 0, -maxDays)
		var keys []*record.Key
		keys, err = dal4desk.ListSnapshotHistoryKeysBefore(txCtx, tx, personalSpaceID, machineKeyID, cutoff)
		if err != nil {
			return err
		}
		if len(keys) == 0 {
			return nil
		}
		if err := tx.DeleteMulti(txCtx, keys); err != nil {
			return err
		}
		pruned = len(keys)
		return nil
	})
	return pruned, err
}
