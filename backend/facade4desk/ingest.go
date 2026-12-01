package facade4desk

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"sort"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/desk/backend/const4desk"
	"github.com/sneat-co/desk/backend/dal4desk"
	"github.com/sneat-co/desk/backend/dbo4desk"
	"github.com/sneat-dev/wb/api/desk"
)

func gzipBytes(raw []byte) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	_, _ = gz.Write(raw)
	_ = gz.Close()
	return buf.Bytes()
}

// compressEnvelopes gzips the envelope and the optional repositories copy for
// storage under the summed const4desk.MaxStoredEnvelopeBytes cap. An envelope
// over the cap on its own is refused with ErrPayloadTooLarge. When only the
// sum is over, the copy is dropped and the envelope is stored alone: the
// owner's own view keeps updating, and repositories-level team views degrade
// to summary with LevelNoteRepositoriesCopyMissing.
func compressEnvelopes(envelope, reposEnvelope []byte) (compressedEnvelope, compressedRepos []byte, err error) {
	compressedEnvelope = gzipBytes(envelope)
	if len(compressedEnvelope) > const4desk.MaxStoredEnvelopeBytes {
		return nil, nil, ErrPayloadTooLarge
	}
	if len(reposEnvelope) > 0 {
		compressedRepos = gzipBytes(reposEnvelope)
	}
	if len(compressedEnvelope)+len(compressedRepos) > const4desk.MaxStoredEnvelopeBytes {
		compressedRepos = nil
	}
	return compressedEnvelope, compressedRepos, nil
}

func resolveRetentionDays(ctx context.Context, tx dal.ReadSession, personalSpaceID, machineKeyID string, sharedSpaceIDs []string) (int, error) {
	maxDays := const4desk.DefaultSnapshotHistoryDays
	if mod, ok, err := dal4desk.GetSpaceModule(ctx, tx, personalSpaceID); err != nil {
		return 0, err
	} else if ok && mod.SnapshotHistoryDays > 0 {
		maxDays = mod.SnapshotHistoryDays
	}
	for _, sid := range sharedSpaceIDs {
		sh, ok, err := dal4desk.GetShare(ctx, tx, sid, machineKeyID)
		if err != nil {
			return 0, err
		}
		if !ok || sh.State != dbo4desk.ShareStateActive {
			continue
		}
		mod, modOK, err := dal4desk.GetSpaceModule(ctx, tx, sid)
		if err != nil {
			return 0, err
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
	return maxDays, nil
}

// PublishSnapshot validates and stores a snapshot (desk-ingest#req:snapshot-acceptance).
func (s *Service) PublishSnapshot(ctx context.Context, auth *AuthMachine, req desk.SnapshotRequest) (desk.SnapshotReceipt, error) {
	if auth == nil {
		return desk.SnapshotReceipt{}, ErrUnauthorized
	}
	if err := req.Validate(); err != nil {
		return desk.SnapshotReceipt{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	return s.PublishValidatedSnapshot(ctx, auth, req)
}

// PublishValidatedSnapshot stores a SnapshotRequest already validated by desk.Decode.
// It compresses the envelope (and optional repositories copy) for Firestore storage
// (refusing an envelope over 900 KiB compressed with ErrPayloadTooLarge, and
// dropping the copy when only the combined size is over), verifies
// machine.CredentialDigest inside the transaction, skips writes on duplicate hash,
// stores the repositories copy in the latest snapshot only, and stamps expire_at on
// the history document.
func (s *Service) PublishValidatedSnapshot(ctx context.Context, auth *AuthMachine, req desk.SnapshotRequest) (desk.SnapshotReceipt, error) {
	if auth == nil {
		return desk.SnapshotReceipt{}, ErrUnauthorized
	}
	compressedEnvelope, compressedRepos, err := compressEnvelopes(req.Envelope, req.RepositoriesEnvelope)
	if err != nil {
		return desk.SnapshotReceipt{}, err
	}

	var receipt desk.SnapshotReceipt
	err = s.db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		// === READ PHASE ===
		machine, found, err := dal4desk.GetMachine(txCtx, tx, auth.PersonalSpaceID, auth.MachineKeyID)
		if err != nil {
			return err
		}
		if !found || machine.CredentialDigest != auth.CredentialDigest {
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
		maxDays, err := resolveRetentionDays(txCtx, tx, auth.PersonalSpaceID, auth.MachineKeyID, machine.SharedSpaceIDs)
		if err != nil {
			return err
		}

		// === WRITE PHASE ===
		now := s.clock.Now().UTC()
		latestSnap := &dbo4desk.SnapshotDbo{
			SchemaVersion:            req.SchemaVersion,
			Detail:                   req.Detail,
			TaskKeyID:                req.TaskKeyID,
			ObservedAt:               req.ObservedAt.UTC(),
			AcceptedAt:               now,
			Hash:                     req.Hash,
			EnvelopeGzip:             compressedEnvelope,
			RepositoriesEnvelopeGzip: compressedRepos,
		}
		historySnap := &dbo4desk.SnapshotDbo{
			SchemaVersion: req.SchemaVersion,
			Detail:        req.Detail,
			TaskKeyID:     req.TaskKeyID,
			ObservedAt:    req.ObservedAt.UTC(),
			AcceptedAt:    now,
			ExpireAt:      now.AddDate(0, 0, maxDays),
			Hash:          req.Hash,
			EnvelopeGzip:  compressedEnvelope,
		}
		histSuffix, err := GenerateID(s.rand)
		if err != nil {
			return err
		}
		historyID := fmt.Sprintf("%020d_%s", now.UnixNano(), histSuffix[:8])

		if err := dal4desk.SetLatestSnapshot(txCtx, tx, auth.PersonalSpaceID, auth.MachineKeyID, latestSnap); err != nil {
			return err
		}
		if err := dal4desk.SetSnapshotHistory(txCtx, tx, auth.PersonalSpaceID, auth.MachineKeyID, historyID, historySnap); err != nil {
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

// RecordHeartbeat updates last_heartbeat_at, wb_version, heartbeat_interval_seconds,
// and last_error at most once a minute per machine, except that a changed last_error
// is written immediately inside the throttle window (desk-ingest#req:heartbeat-acceptance).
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
		if !found || machine.CredentialDigest != auth.CredentialDigest {
			return ErrUnauthorized
		}
		now := s.clock.Now().UTC()
		lastError := string(req.LastError)
		lastErrorChanged := lastError != machine.LastError
		if !lastErrorChanged && !machine.LastHeartbeatAt.IsZero() && now.Sub(machine.LastHeartbeatAt) < const4desk.HeartbeatMinWriteInterval {
			return nil
		}
		machine.LastHeartbeatAt = now
		machine.WBVersion = req.WBVersion
		if req.IntervalSeconds > 0 {
			machine.HeartbeatIntervalSeconds = req.IntervalSeconds
		}
		machine.LastError = lastError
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
		if !found || machine.CredentialDigest != auth.CredentialDigest {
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

// DisconnectMachine revokes the caller's own credential and deletes the machine,
// its snapshots, history, and shares (desk-ingest#req:revocation). If a reconnect
// committed after authentication so machine.CredentialDigest no longer matches
// auth.CredentialDigest, it refuses with ErrUnauthorized without touching the
// machine or the new credential. Returns ErrNotFound if already gone.
func (s *Service) DisconnectMachine(ctx context.Context, auth *AuthMachine) error {
	if auth == nil {
		return ErrUnauthorized
	}
	return s.removeMachine(ctx, auth.OwnerUserID, auth.PersonalSpaceID, auth.MachineID, auth.CredentialDigest, true, dbo4desk.RevokedReasonDisconnected, dbo4desk.AuditMachineDisconnected)
}

// DeleteMachine deletes a machine in Desk, revoking its credential and deleting
// its snapshots, history, and shares (desk-ingest#req:revocation, desk-spaces#req:snapshot-stored-once).
func (s *Service) DeleteMachine(ctx context.Context, ownerUserID, personalSpaceID, machineID string) error {
	return s.removeMachine(ctx, ownerUserID, personalSpaceID, machineID, "", false, dbo4desk.RevokedReasonDeleted, dbo4desk.AuditMachineDeleted)
}

func (s *Service) removeMachine(
	ctx context.Context,
	ownerUserID, personalSpaceID, machineID, callerCredDigest string,
	requireCredMatch bool,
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
		if machineFound && requireCredMatch && machine.CredentialDigest != callerCredDigest {
			return ErrUnauthorized
		}

		// When called from a machine credential (requireCredMatch), always revoke
		// the caller's own credential digest rather than whatever machine currently holds.
		credDigest := callerCredDigest
		if !requireCredMatch && machineFound {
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
// among the machine's personal space and every space with an active share, batching at most
// const4desk.MaxCleanupBatchSize (400) deletes per transaction
// (desk-spaces#req:snapshot-stored-once, plan task-6).
func (s *Service) PruneSnapshotHistory(ctx context.Context, ownerUserID, personalSpaceID, machineID string) (int, error) {
	machineKeyID := dal4desk.OwnerScopedMachineKey(ownerUserID, machineID)
	var keys []*record.Key
	err := s.db.RunReadonlyTransaction(ctx, func(txCtx context.Context, tx dal.ReadTransaction) error {
		machine, found, err := dal4desk.GetMachine(txCtx, tx, personalSpaceID, machineKeyID)
		if err != nil || !found {
			return err
		}
		maxDays, err := resolveRetentionDays(txCtx, tx, personalSpaceID, machineKeyID, machine.SharedSpaceIDs)
		if err != nil {
			return err
		}
		cutoff := s.clock.Now().UTC().AddDate(0, 0, -maxDays)
		keys, err = dal4desk.ListSnapshotHistoryKeysBefore(txCtx, tx, personalSpaceID, machineKeyID, cutoff)
		return err
	})
	if err != nil || len(keys) == 0 {
		return 0, err
	}
	return deleteKeysInBatches(ctx, s.db, keys)
}
