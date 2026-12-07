package facade4cockpit

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"sort"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-dev/cockpit/backend/const4cockpit"
	"github.com/sneat-dev/cockpit/backend/dal4cockpit"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
	"github.com/sneat-dev/wb/api/cockpit"
)

func gzipBytes(raw []byte) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	_, _ = gz.Write(raw)
	_ = gz.Close()
	return buf.Bytes()
}

// compressEnvelopes gzips the envelope and the optional repositories copy for
// storage under the summed const4cockpit.MaxStoredEnvelopeBytes cap. An envelope
// over the cap on its own is refused with ErrPayloadTooLarge. When only the
// sum is over, the copy is dropped and the envelope is stored alone: the
// owner's own view keeps updating, and repositories-level team views degrade
// to summary with LevelNoteRepositoriesCopyMissing.
func compressEnvelopes(envelope, reposEnvelope []byte) (compressedEnvelope, compressedRepos []byte, err error) {
	compressedEnvelope = gzipBytes(envelope)
	if len(compressedEnvelope) > const4cockpit.MaxStoredEnvelopeBytes {
		return nil, nil, ErrPayloadTooLarge
	}
	if len(reposEnvelope) > 0 {
		compressedRepos = gzipBytes(reposEnvelope)
	}
	if len(compressedEnvelope)+len(compressedRepos) > const4cockpit.MaxStoredEnvelopeBytes {
		compressedRepos = nil
	}
	return compressedEnvelope, compressedRepos, nil
}

func resolveRetentionDays(ctx context.Context, tx dal.ReadSession, personalSpaceID, machineKeyID string, sharedSpaceIDs []string) (int, error) {
	maxDays := const4cockpit.DefaultSnapshotHistoryDays
	if mod, ok, err := dal4cockpit.GetSpaceModule(ctx, tx, personalSpaceID); err != nil {
		return 0, err
	} else if ok && mod.SnapshotHistoryDays > 0 {
		maxDays = mod.SnapshotHistoryDays
	}
	for _, sid := range sharedSpaceIDs {
		sh, ok, err := dal4cockpit.GetShare(ctx, tx, sid, machineKeyID)
		if err != nil {
			return 0, err
		}
		if !ok || sh.State != dbo4cockpit.ShareStateActive {
			continue
		}
		mod, modOK, err := dal4cockpit.GetSpaceModule(ctx, tx, sid)
		if err != nil {
			return 0, err
		}
		days := const4cockpit.DefaultSnapshotHistoryDays
		if modOK && mod.SnapshotHistoryDays > 0 {
			days = mod.SnapshotHistoryDays
		}
		if days > maxDays {
			maxDays = days
		}
	}
	if maxDays > const4cockpit.MaxSnapshotHistoryDays {
		maxDays = const4cockpit.MaxSnapshotHistoryDays
	}
	return maxDays, nil
}

// PublishSnapshot validates and stores a snapshot (cockpit-ingest#req:snapshot-acceptance).
func (s *Service) PublishSnapshot(ctx context.Context, auth *AuthMachine, req cockpit.SnapshotRequest) (cockpit.SnapshotReceipt, error) {
	if auth == nil {
		return cockpit.SnapshotReceipt{}, ErrUnauthorized
	}
	if err := req.Validate(); err != nil {
		return cockpit.SnapshotReceipt{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	return s.PublishValidatedSnapshot(ctx, auth, req)
}

// PublishValidatedSnapshot stores a SnapshotRequest already validated by cockpit.Decode.
// It compresses the envelope (and optional repositories copy) for Firestore storage
// (refusing an envelope over 900 KiB compressed with ErrPayloadTooLarge, and
// dropping the copy when only the combined size is over), verifies
// machine.CredentialDigest inside the transaction, skips writes on duplicate hash,
// stores the repositories copy in the latest snapshot only, and stamps expire_at on
// the history document.
func (s *Service) PublishValidatedSnapshot(ctx context.Context, auth *AuthMachine, req cockpit.SnapshotRequest) (cockpit.SnapshotReceipt, error) {
	if auth == nil {
		return cockpit.SnapshotReceipt{}, ErrUnauthorized
	}
	compressedEnvelope, compressedRepos, err := compressEnvelopes(req.Envelope, req.RepositoriesEnvelope)
	if err != nil {
		return cockpit.SnapshotReceipt{}, err
	}

	var receipt cockpit.SnapshotReceipt
	err = s.db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		// === READ PHASE ===
		machine, found, err := dal4cockpit.GetMachine(txCtx, tx, auth.PersonalSpaceID, auth.MachineKeyID)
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
			receipt = cockpit.SnapshotReceipt{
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
		latestSnap := &dbo4cockpit.SnapshotDbo{
			SchemaVersion:            req.SchemaVersion,
			Detail:                   req.Detail,
			TaskKeyID:                req.TaskKeyID,
			ObservedAt:               req.ObservedAt.UTC(),
			AcceptedAt:               now,
			Hash:                     req.Hash,
			EnvelopeGzip:             compressedEnvelope,
			RepositoriesEnvelopeGzip: compressedRepos,
		}
		historySnap := &dbo4cockpit.SnapshotDbo{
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

		if err := dal4cockpit.SetLatestSnapshot(txCtx, tx, auth.PersonalSpaceID, auth.MachineKeyID, latestSnap); err != nil {
			return err
		}
		if err := dal4cockpit.SetSnapshotHistory(txCtx, tx, auth.PersonalSpaceID, auth.MachineKeyID, historyID, historySnap); err != nil {
			return err
		}
		if machine.TaskKeyID == "" && req.TaskKeyID != "" {
			machine.TaskKeyID = req.TaskKeyID
		}
		machine.LastSnapshotHash = req.Hash
		machine.LastSnapshotAt = now
		machine.UpdatedAt = now
		if err := dal4cockpit.SetMachine(txCtx, tx, auth.PersonalSpaceID, auth.MachineKeyID, machine); err != nil {
			return err
		}

		receipt = cockpit.SnapshotReceipt{
			Hash:       req.Hash,
			AcceptedAt: now,
		}
		return nil
	})
	return receipt, err
}

// RecordHeartbeat updates last_heartbeat_at, wb_version, heartbeat_interval_seconds,
// and last_error at most once a minute per machine, except that a changed last_error
// is written immediately inside the throttle window (cockpit-ingest#req:heartbeat-acceptance).
func (s *Service) RecordHeartbeat(ctx context.Context, auth *AuthMachine, req cockpit.HeartbeatRequest) error {
	if auth == nil {
		return ErrUnauthorized
	}
	if err := req.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	return s.db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		machine, found, err := dal4cockpit.GetMachine(txCtx, tx, auth.PersonalSpaceID, auth.MachineKeyID)
		if err != nil {
			return err
		}
		if !found || machine.CredentialDigest != auth.CredentialDigest {
			return ErrUnauthorized
		}
		now := s.clock.Now().UTC()
		lastError := string(req.LastError)
		lastErrorChanged := lastError != machine.LastError
		if !lastErrorChanged && !machine.LastHeartbeatAt.IsZero() && now.Sub(machine.LastHeartbeatAt) < const4cockpit.HeartbeatMinWriteInterval {
			return nil
		}
		machine.LastHeartbeatAt = now
		machine.WBVersion = req.WBVersion
		if req.IntervalSeconds > 0 {
			machine.HeartbeatIntervalSeconds = req.IntervalSeconds
		}
		machine.LastError = lastError
		machine.UpdatedAt = now
		return dal4cockpit.SetMachine(txCtx, tx, auth.PersonalSpaceID, auth.MachineKeyID, machine)
	})
}

// GetMachineSelf builds a cockpit.MachineSelf from the machine record and its shares
// (cockpit-ingest#req:machine-self).
func (s *Service) GetMachineSelf(ctx context.Context, auth *AuthMachine) (cockpit.MachineSelf, error) {
	if auth == nil {
		return cockpit.MachineSelf{}, ErrUnauthorized
	}
	var self cockpit.MachineSelf
	err := s.db.RunReadonlyTransaction(ctx, func(txCtx context.Context, tx dal.ReadTransaction) error {
		machine, found, err := dal4cockpit.GetMachine(txCtx, tx, auth.PersonalSpaceID, auth.MachineKeyID)
		if err != nil {
			return err
		}
		if !found || machine.CredentialDigest != auth.CredentialDigest {
			return ErrUnauthorized
		}
		shares := make([]cockpit.Share, 0, len(machine.SharedSpaceIDs))
		for _, sid := range machine.SharedSpaceIDs {
			sh, ok, err := dal4cockpit.GetShare(txCtx, tx, sid, auth.MachineKeyID)
			if err != nil {
				return err
			}
			if !ok || sh.State == dbo4cockpit.ShareStateRevoked {
				continue
			}
			shares = append(shares, cockpit.Share{
				SpaceID: sh.SpaceID,
				Level:   sh.Level,
				State:   cockpit.ShareState(sh.State),
			})
		}
		sort.Slice(shares, func(i, j int) bool { return shares[i].SpaceID < shares[j].SpaceID })
		self = cockpit.MachineSelf{
			Machine:          cockpit.MachineRef{ID: machine.MachineID, Name: machine.Name},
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
// its snapshots, history, and shares (cockpit-ingest#req:revocation). If a reconnect
// committed after authentication so machine.CredentialDigest no longer matches
// auth.CredentialDigest, it refuses with ErrUnauthorized without touching the
// machine or the new credential. Returns ErrNotFound if already gone.
func (s *Service) DisconnectMachine(ctx context.Context, auth *AuthMachine) error {
	if auth == nil {
		return ErrUnauthorized
	}
	return s.removeMachine(ctx, auth.OwnerUserID, auth.PersonalSpaceID, auth.MachineID, auth.CredentialDigest, true, dbo4cockpit.RevokedReasonDisconnected, dbo4cockpit.AuditMachineDisconnected)
}

// DeleteMachine deletes a machine in Cockpit, revoking its credential and deleting
// its snapshots, history, and shares (cockpit-ingest#req:revocation, cockpit-spaces#req:snapshot-stored-once).
func (s *Service) DeleteMachine(ctx context.Context, ownerUserID, personalSpaceID, machineID string) error {
	return s.removeMachine(ctx, ownerUserID, personalSpaceID, machineID, "", false, dbo4cockpit.RevokedReasonDeleted, dbo4cockpit.AuditMachineDeleted)
}

func (s *Service) removeMachine(
	ctx context.Context,
	ownerUserID, personalSpaceID, machineID, callerCredDigest string,
	requireCredMatch bool,
	reason dbo4cockpit.RevokedReason,
	action dbo4cockpit.AuditAction,
) error {
	machineKeyID := dal4cockpit.OwnerScopedMachineKey(ownerUserID, machineID)
	var notFound bool

	err := s.db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		// === READ PHASE ===
		machine, machineFound, err := dal4cockpit.GetMachine(txCtx, tx, personalSpaceID, machineKeyID)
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
		var cred *dbo4cockpit.CredentialDbo
		var credFound bool
		if credDigest != "" {
			cred, credFound, err = dal4cockpit.GetCredential(txCtx, tx, credDigest)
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
				return dal4cockpit.SetCredential(txCtx, tx, cred)
			}
			return nil
		}

		_, latestFound, err := dal4cockpit.GetLatestSnapshot(txCtx, tx, personalSpaceID, machineKeyID)
		if err != nil {
			return err
		}
		historyKeys, err := dal4cockpit.ListSnapshotHistoryKeys(txCtx, tx, personalSpaceID, machineKeyID)
		if err != nil {
			return err
		}
		shares := make([]*dbo4cockpit.ShareDbo, 0, len(machine.SharedSpaceIDs))
		for _, sid := range machine.SharedSpaceIDs {
			sh, ok, err := dal4cockpit.GetShare(txCtx, tx, sid, machineKeyID)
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
			if err := dal4cockpit.SetCredential(txCtx, tx, cred); err != nil {
				return err
			}
		}
		if latestFound {
			if err := dal4cockpit.DeleteLatestSnapshot(txCtx, tx, personalSpaceID, machineKeyID); err != nil {
				return err
			}
		}
		if len(historyKeys) > 0 {
			if err := tx.DeleteMulti(txCtx, historyKeys); err != nil {
				return err
			}
		}
		for _, sh := range shares {
			if err := dal4cockpit.DeleteShare(txCtx, tx, sh.SpaceID, machineKeyID); err != nil {
				return err
			}
			evID, err := GenerateID(s.rand)
			if err != nil {
				return err
			}
			if err := dal4cockpit.SetAuditEvent(txCtx, tx, &dbo4cockpit.AuditEventDbo{
				ID:          evID,
				SpaceID:     sh.SpaceID,
				Action:      dbo4cockpit.AuditShareRevoked,
				ActorUserID: ownerUserID,
				OccurredAt:  now,
				OwnerUserID: ownerUserID,
				MachineID:   machineID,
				LevelBefore: string(sh.Level),
				ShareState:  string(dbo4cockpit.ShareStateRevoked),
			}); err != nil {
				return err
			}
		}
		if err := dal4cockpit.DeleteMachine(txCtx, tx, personalSpaceID, machineKeyID); err != nil {
			return err
		}
		evID, err := GenerateID(s.rand)
		if err != nil {
			return err
		}
		return dal4cockpit.SetAuditEvent(txCtx, tx, &dbo4cockpit.AuditEventDbo{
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
// const4cockpit.MaxCleanupBatchSize (400) deletes per transaction
// (cockpit-spaces#req:snapshot-stored-once, plan task-6).
func (s *Service) PruneSnapshotHistory(ctx context.Context, ownerUserID, personalSpaceID, machineID string) (int, error) {
	machineKeyID := dal4cockpit.OwnerScopedMachineKey(ownerUserID, machineID)
	var keys []*record.Key
	err := s.db.RunReadonlyTransaction(ctx, func(txCtx context.Context, tx dal.ReadTransaction) error {
		machine, found, err := dal4cockpit.GetMachine(txCtx, tx, personalSpaceID, machineKeyID)
		if err != nil || !found {
			return err
		}
		maxDays, err := resolveRetentionDays(txCtx, tx, personalSpaceID, machineKeyID, machine.SharedSpaceIDs)
		if err != nil {
			return err
		}
		cutoff := s.clock.Now().UTC().AddDate(0, 0, -maxDays)
		keys, err = dal4cockpit.ListSnapshotHistoryKeysBefore(txCtx, tx, personalSpaceID, machineKeyID, cutoff)
		return err
	})
	if err != nil || len(keys) == 0 {
		return 0, err
	}
	return deleteKeysInBatches(ctx, s.db, keys)
}
