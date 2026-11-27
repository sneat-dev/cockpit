package facade4desk

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-dev/desk/backend/const4desk"
	"github.com/sneat-dev/desk/backend/dal4desk"
	"github.com/sneat-dev/desk/backend/dbo4desk"
	"github.com/sneat-dev/wb/api/desk"
)

// EligibleSpace describes a team or company space the user may share into during approval.
type EligibleSpace struct {
	SpaceID                  string                          `json:"space_id"`
	SpaceType                coretypes.SpaceType             `json:"space_type"`
	Title                    string                          `json:"title"`
	Role                     const4contactus.SpaceMemberRole `json:"role"`
	RequireShareConfirmation bool                            `json:"require_share_confirmation"`
	RequestedLevel           desk.ShareLevel                 `json:"requested_level"`
	PreselectedLevel         desk.ShareLevel                 `json:"preselected_level"`
	Selected                 bool                            `json:"selected"`
}

// GrantApprovalView is returned by GET /v0/desk/connect/grant.
type GrantApprovalView struct {
	Machine           desk.MachineRef `json:"machine"`
	WBVersion         string          `json:"wb_version"`
	OS                string          `json:"os"`
	Arch              string          `json:"arch"`
	Detail            desk.Level      `json:"detail"`
	DetailDescription string          `json:"detail_description"`
	StartedAt         time.Time       `json:"started_at"`
	ExpiresAt         time.Time       `json:"expires_at"`
	PersonalSpaceID   string          `json:"personal_space_id,omitempty"`
	EligibleSpaces    []EligibleSpace `json:"eligible_spaces"`
}

// DecideShare is one space share requested during approval.
type DecideShare struct {
	SpaceID string          `json:"space_id"`
	Level   desk.ShareLevel `json:"level"`
}

// DecideGrantRequest is the body of POST /v0/desk/connect/decide.
type DecideGrantRequest struct {
	UserCode string        `json:"user_code"`
	Approve  bool          `json:"approve"`
	Shares   []DecideShare `json:"shares,omitempty"`
}

// DecideGrantResult is the result of POST /v0/desk/connect/decide.
type DecideGrantResult struct {
	Status          string       `json:"status"`
	PersonalSpaceID string       `json:"personal_space_id,omitempty"`
	Shares          []desk.Share `json:"shares,omitempty"`
}

// DetailDescription returns a one-sentence description of what level sends and withholds.
func DetailDescription(level desk.Level) string {
	switch level {
	case desk.LevelFull:
		return "Sends repository status, branches, worktrees, pull requests, agents, and task names."
	default:
		return "Sends repository status and aggregate counts while withholding task names, worktree names, and non-default branch names."
	}
}

func levelRank(level desk.Level) int {
	if level == desk.LevelFull {
		return 3
	}
	return 2
}

func shareLevelRank(level desk.ShareLevel) int {
	switch level {
	case desk.ShareSummary:
		return 1
	case desk.ShareRepositories:
		return 2
	case desk.ShareFull:
		return 3
	default:
		return 0
	}
}

func shareLevelForMachine(level desk.Level) desk.ShareLevel {
	if level == desk.LevelFull {
		return desk.ShareFull
	}
	return desk.ShareRepositories
}

// MinShareLevel returns the lower of requested and machine detail level.
func MinShareLevel(requested desk.ShareLevel, machine desk.Level) desk.ShareLevel {
	if !requested.Valid() {
		requested = desk.ShareRepositories
	}
	machineShare := shareLevelForMachine(machine)
	if shareLevelRank(requested) <= shareLevelRank(machineShare) {
		return requested
	}
	return machineShare
}

// IsEligibleSpace reports whether space is a team or company space where the
// user holds contributor, admin, or owner role (desk-spaces#req:who-may-share).
func IsEligibleSpace(space SpaceSummary) bool {
	if space.SpaceID == "" {
		return false
	}
	if space.SpaceType != coretypes.SpaceTypeTeam && space.SpaceType != coretypes.SpaceTypeCompany {
		return false
	}
	switch space.Role {
	case const4contactus.SpaceMemberRoleOwner,
		const4contactus.SpaceMemberRoleAdmin,
		const4contactus.SpaceMemberRoleContributor:
		return true
	default:
		return false
	}
}

// ConnectStart creates a pending device-authorization grant (desk-ingest#req:device-authorization).
func (s *Service) ConnectStart(ctx context.Context, req desk.ConnectStartRequest) (desk.ConnectStartResponse, error) {
	if err := req.Validate(); err != nil {
		return desk.ConnectStartResponse{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	deviceCode, err := GenerateDeviceCode(s.rand)
	if err != nil {
		return desk.ConnectStartResponse{}, err
	}
	userCode, err := GenerateUserCode(s.rand)
	if err != nil {
		return desk.ConnectStartResponse{}, err
	}
	now := s.clock.Now().UTC()
	expiresAt := now.Add(time.Duration(desk.MaxGrantSeconds) * time.Second)
	grant := &dbo4desk.GrantDbo{
		DeviceCodeDigest: Digest(s.pepper, deviceCode),
		UserCodeDigest:   Digest(s.pepper, userCode),
		Machine:          req.Machine,
		WBVersion:        req.WBVersion,
		OS:               req.OS,
		Arch:             req.Arch,
		Detail:           req.Detail,
		SpaceHint:        req.SpaceHint,
		State:            dbo4desk.GrantStatePending,
		StartedAt:        now,
		ExpiresAt:        expiresAt,
		IntervalSeconds:  const4desk.DefaultPollIntervalSeconds,
		DeleteAfter:      expiresAt.Add(const4desk.GrantRetentionDuration),
	}
	err = s.db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		return dal4desk.SetGrant(txCtx, tx, grant)
	})
	if err != nil {
		return desk.ConnectStartResponse{}, err
	}
	return desk.ConnectStartResponse{
		DeviceCode:              deviceCode,
		UserCode:                userCode,
		VerificationURI:         const4desk.VerificationURI,
		VerificationURIComplete: const4desk.VerificationURI + "?user_code=" + userCode,
		ExpiresIn:               desk.MaxGrantSeconds,
		Interval:                const4desk.DefaultPollIntervalSeconds,
	}, nil
}

// GetGrantForApproval loads a pending, unexpired grant by user_code for a signed-in user.
// Unknown, expired, or used codes all return ErrUnknownCode (desk-ingest#req:approval-page).
func (s *Service) GetGrantForApproval(ctx context.Context, userID, rawUserCode string) (GrantApprovalView, error) {
	if userID == "" {
		return GrantApprovalView{}, ErrUnauthorized
	}
	if s.spaces == nil {
		return GrantApprovalView{}, fmt.Errorf("%w: spaces adapter not configured", ErrNotConfigured)
	}
	userCode, ok := NormalizeUserCode(rawUserCode)
	if !ok {
		return GrantApprovalView{}, ErrUnknownCode
	}
	grant, found, err := dal4desk.FindGrantByUserCodeDigest(ctx, s.db, Digest(s.pepper, userCode))
	if err != nil {
		return GrantApprovalView{}, err
	}
	now := s.clock.Now().UTC()
	if !found || grant.State != dbo4desk.GrantStatePending || !now.Before(grant.ExpiresAt) {
		return GrantApprovalView{}, ErrUnknownCode
	}
	personalSpaceID, err := s.spaces.PersonalSpaceID(ctx, userID)
	if err != nil {
		return GrantApprovalView{}, err
	}
	userSpaces, err := s.spaces.UserSpaces(ctx, userID)
	if err != nil {
		return GrantApprovalView{}, err
	}
	eligible := make([]EligibleSpace, 0, len(userSpaces))
	for _, sp := range userSpaces {
		if !IsEligibleSpace(sp) {
			continue
		}
		reqLevel := sp.RequestedLevel
		if !reqLevel.Valid() {
			reqLevel = desk.ShareRepositories
		}
		requireConfirm := sp.RequireShareConfirmation
		if mod, modFound, modErr := dal4desk.GetSpaceModule(ctx, s.db, sp.SpaceID); modErr != nil {
			return GrantApprovalView{}, modErr
		} else if modFound {
			requireConfirm = mod.RequireShareConfirmation
			reqLevel = mod.RequestedLevel
		}
		eligible = append(eligible, EligibleSpace{
			SpaceID:                  sp.SpaceID,
			SpaceType:                sp.SpaceType,
			Title:                    sp.Title,
			Role:                     sp.Role,
			RequireShareConfirmation: requireConfirm,
			RequestedLevel:           reqLevel,
			PreselectedLevel:         MinShareLevel(reqLevel, grant.Detail),
			Selected:                 grant.SpaceHint != "" && grant.SpaceHint == sp.SpaceID,
		})
	}
	return GrantApprovalView{
		Machine:           grant.Machine,
		WBVersion:         grant.WBVersion,
		OS:                grant.OS,
		Arch:              grant.Arch,
		Detail:            grant.Detail,
		DetailDescription: DetailDescription(grant.Detail),
		StartedAt:         grant.StartedAt,
		ExpiresAt:         grant.ExpiresAt,
		PersonalSpaceID:   personalSpaceID,
		EligibleSpaces:    eligible,
	}, nil
}

// DecideGrant approves or denies a pending grant in one dalgo transaction
// (desk-ingest#req:approval-is-one-time, desk-ingest#req:reconnect-rotates).
func (s *Service) DecideGrant(ctx context.Context, userID string, req DecideGrantRequest) (DecideGrantResult, error) {
	if userID == "" {
		return DecideGrantResult{}, ErrUnauthorized
	}
	userCode, ok := NormalizeUserCode(req.UserCode)
	if !ok {
		return DecideGrantResult{}, ErrUnknownCode
	}
	userCodeDigest := Digest(s.pepper, userCode)

	if !req.Approve {
		err := s.db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
			grant, found, err := dal4desk.FindGrantByUserCodeDigest(txCtx, tx, userCodeDigest)
			if err != nil {
				return err
			}
			now := s.clock.Now().UTC()
			if !found || grant.State != dbo4desk.GrantStatePending || !now.Before(grant.ExpiresAt) {
				return ErrUnknownCode
			}
			grant.State = dbo4desk.GrantStateDenied
			grant.DecidedAt = now
			grant.DeleteAfter = now.Add(const4desk.GrantRetentionDuration)
			return dal4desk.SetGrant(txCtx, tx, grant)
		})
		if err != nil {
			return DecideGrantResult{}, err
		}
		return DecideGrantResult{Status: "denied"}, nil
	}

	if s.spaces == nil {
		return DecideGrantResult{}, fmt.Errorf("%w: spaces adapter not configured", ErrNotConfigured)
	}
	if len(req.Shares) > desk.MaxShares {
		return DecideGrantResult{}, fmt.Errorf("%w: too many shares", ErrInvalidInput)
	}
	userSpaces, err := s.spaces.UserSpaces(ctx, userID)
	if err != nil {
		return DecideGrantResult{}, err
	}
	eligibleByID := make(map[string]SpaceSummary, len(userSpaces))
	for _, sp := range userSpaces {
		if IsEligibleSpace(sp) {
			eligibleByID[sp.SpaceID] = sp
		}
	}
	requestedShares := make(map[string]desk.ShareLevel, len(req.Shares))
	for _, sh := range req.Shares {
		if sh.SpaceID == "" || !sh.Level.Valid() {
			return DecideGrantResult{}, fmt.Errorf("%w: invalid share", ErrInvalidInput)
		}
		if _, dup := requestedShares[sh.SpaceID]; dup {
			return DecideGrantResult{}, fmt.Errorf("%w: duplicate share space", ErrInvalidInput)
		}
		if _, allowed := eligibleByID[sh.SpaceID]; !allowed {
			return DecideGrantResult{}, fmt.Errorf("%w: space %q is not eligible", ErrInvalidSpace, sh.SpaceID)
		}
		requestedShares[sh.SpaceID] = sh.Level
	}

	personalSpaceID, err := s.spaces.EnsurePersonalSpace(ctx, userID)
	if err != nil {
		return DecideGrantResult{}, err
	}
	if personalSpaceID == "" {
		return DecideGrantResult{}, fmt.Errorf("%w: empty personal space id", ErrInvalidSpace)
	}
	if _, sharingPersonal := requestedShares[personalSpaceID]; sharingPersonal {
		return DecideGrantResult{}, fmt.Errorf("%w: cannot share into personal space", ErrInvalidSpace)
	}

	// Pre-generate placeholder credential digest and audit IDs before entering the transaction.
	placeholderCred, err := GenerateCredential(s.rand)
	if err != nil {
		return DecideGrantResult{}, err
	}
	placeholderDigest := Digest(s.pepper, placeholderCred)

	var result DecideGrantResult
	err = s.db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		// === READ PHASE (all reads before any writes for Firestore compatibility) ===
		grant, found, err := dal4desk.FindGrantByUserCodeDigest(txCtx, tx, userCodeDigest)
		if err != nil {
			return err
		}
		now := s.clock.Now().UTC()
		if !found || grant.State != dbo4desk.GrantStatePending || !now.Before(grant.ExpiresAt) {
			return ErrUnknownCode
		}
		machineKeyID := dal4desk.OwnerScopedMachineKey(userID, grant.Machine.ID)

		_, personalModuleExists, err := dal4desk.GetSpaceModule(txCtx, tx, personalSpaceID)
		if err != nil {
			return err
		}
		existingMachine, isReconnect, err := dal4desk.GetMachine(txCtx, tx, personalSpaceID, machineKeyID)
		if err != nil {
			return err
		}
		var oldCred *dbo4desk.CredentialDbo
		var oldCredFound bool
		if isReconnect && existingMachine.CredentialDigest != "" {
			oldCred, oldCredFound, err = dal4desk.GetCredential(txCtx, tx, existingMachine.CredentialDigest)
			if err != nil {
				return err
			}
		}

		// Union of existing shared space IDs and newly requested space IDs.
		spaceSet := make(map[string]struct{}, len(requestedShares))
		if isReconnect {
			for _, sid := range existingMachine.SharedSpaceIDs {
				spaceSet[sid] = struct{}{}
			}
		}
		for sid := range requestedShares {
			spaceSet[sid] = struct{}{}
		}
		spaceIDs := make([]string, 0, len(spaceSet))
		for sid := range spaceSet {
			spaceIDs = append(spaceIDs, sid)
		}
		sort.Strings(spaceIDs)

		spaceModules := make(map[string]*dbo4desk.SpaceModuleDbo, len(spaceIDs))
		existingShares := make(map[string]*dbo4desk.ShareDbo, len(spaceIDs))
		for _, sid := range spaceIDs {
			mod, modFound, err := dal4desk.GetSpaceModule(txCtx, tx, sid)
			if err != nil {
				return err
			}
			if modFound {
				spaceModules[sid] = mod
			}
			sh, shFound, err := dal4desk.GetShare(txCtx, tx, sid, machineKeyID)
			if err != nil {
				return err
			}
			if shFound {
				existingShares[sid] = sh
			}
		}

		// === WRITE PHASE ===
		if !personalModuleExists {
			if err := dal4desk.SetSpaceModule(txCtx, tx, personalSpaceID, dbo4desk.DefaultSpaceModule(coretypes.SpaceTypePersonal, now)); err != nil {
				return err
			}
		}

		if isReconnect && oldCredFound && !oldCred.Revoked {
			oldCred.Revoked = true
			oldCred.RevokedReason = dbo4desk.RevokedReasonReconnected
			oldCred.RevokedAt = now
			if err := dal4desk.SetCredential(txCtx, tx, oldCred); err != nil {
				return err
			}
		}

		var audits []*dbo4desk.AuditEventDbo
		newAudit := func(spaceID string, action dbo4desk.AuditAction, before, after, shareState string) error {
			id, idErr := GenerateID(s.rand)
			if idErr != nil {
				return idErr
			}
			audits = append(audits, &dbo4desk.AuditEventDbo{
				ID:          id,
				SpaceID:     spaceID,
				Action:      action,
				ActorUserID: userID,
				OccurredAt:  now,
				OwnerUserID: userID,
				MachineID:   grant.Machine.ID,
				LevelBefore: before,
				LevelAfter:  after,
				ShareState:  shareState,
			})
			return nil
		}

		finalShares := make([]desk.Share, 0, len(spaceIDs))
		finalSpaceIDs := make([]string, 0, len(spaceIDs))

		for _, sid := range spaceIDs {
			reqLevel, isRequested := requestedShares[sid]
			prevShare := existingShares[sid]

			if isRequested {
				requireConfirm := false
				if mod, ok := spaceModules[sid]; ok {
					requireConfirm = mod.RequireShareConfirmation
				} else if sp, ok := eligibleByID[sid]; ok {
					requireConfirm = sp.RequireShareConfirmation
				}
				state := dbo4desk.ShareStateActive
				if requireConfirm {
					state = dbo4desk.ShareStatePending
				}
				shareRec := &dbo4desk.ShareDbo{
					OwnerUserID:  userID,
					MachineID:    grant.Machine.ID,
					MachineKeyID: machineKeyID,
					SpaceID:      sid,
					Level:        reqLevel,
					State:        state,
					CreatedBy:    userID,
					CreatedAt:    now,
					UpdatedAt:    now,
				}
				if err := dal4desk.SetShare(txCtx, tx, shareRec); err != nil {
					return err
				}
				before := ""
				if prevShare != nil && prevShare.State != dbo4desk.ShareStateRevoked {
					before = string(prevShare.Level)
				}
				if err := newAudit(sid, dbo4desk.AuditShareCreated, before, string(reqLevel), string(state)); err != nil {
					return err
				}
				finalShares = append(finalShares, desk.Share{
					SpaceID: sid,
					Level:   reqLevel,
					State:   desk.ShareState(state),
				})
				finalSpaceIDs = append(finalSpaceIDs, sid)
				continue
			}

			// Reconnect keeps existing non-revoked shares; lower any share above a lowered machine level.
			if prevShare == nil || prevShare.State == dbo4desk.ShareStateRevoked {
				continue
			}
			if isReconnect && levelRank(grant.Detail) < levelRank(existingMachine.Detail) &&
				shareLevelRank(prevShare.Level) > levelRank(grant.Detail) {
				oldLevel := prevShare.Level
				prevShare.Level = shareLevelForMachine(grant.Detail)
				prevShare.UpdatedAt = now
				if err := dal4desk.SetShare(txCtx, tx, prevShare); err != nil {
					return err
				}
				if err := newAudit(sid, dbo4desk.AuditShareLowered, string(oldLevel), string(prevShare.Level), string(prevShare.State)); err != nil {
					return err
				}
			}
			finalShares = append(finalShares, desk.Share{
				SpaceID: sid,
				Level:   prevShare.Level,
				State:   desk.ShareState(prevShare.State),
			})
			finalSpaceIDs = append(finalSpaceIDs, sid)
		}

		machine := &dbo4desk.MachineDbo{
			OwnerUserID:      userID,
			PersonalSpaceID:  personalSpaceID,
			MachineID:        grant.Machine.ID,
			Name:             grant.Machine.Name,
			WBVersion:        grant.WBVersion,
			OS:               grant.OS,
			Arch:             grant.Arch,
			Detail:           grant.Detail,
			CredentialDigest: placeholderDigest,
			SharedSpaceIDs:   finalSpaceIDs,
			CreatedAt:        now,
			UpdatedAt:        now,
		}
		if isReconnect {
			machine.TaskKeyID = existingMachine.TaskKeyID
			machine.LastHeartbeatAt = existingMachine.LastHeartbeatAt
			machine.LastSnapshotHash = existingMachine.LastSnapshotHash
			machine.LastSnapshotAt = existingMachine.LastSnapshotAt
			machine.CreatedAt = existingMachine.CreatedAt
			if err := newAudit(personalSpaceID, dbo4desk.AuditMachineReconnected, string(existingMachine.Detail), string(grant.Detail), ""); err != nil {
				return err
			}
		} else {
			if err := newAudit(personalSpaceID, dbo4desk.AuditMachineConnected, "", string(grant.Detail), ""); err != nil {
				return err
			}
		}
		if err := dal4desk.SetMachine(txCtx, tx, personalSpaceID, machineKeyID, machine); err != nil {
			return err
		}

		credRec := &dbo4desk.CredentialDbo{
			Digest:          placeholderDigest,
			OwnerUserID:     userID,
			PersonalSpaceID: personalSpaceID,
			MachineID:       grant.Machine.ID,
			MachineKeyID:    machineKeyID,
			Scopes:          desk.Scopes(),
			IssuedAt:        now,
		}
		if err := dal4desk.SetCredential(txCtx, tx, credRec); err != nil {
			return err
		}

		pickupDeadline := now.Add(time.Duration(desk.MaxGrantSeconds) * time.Second)
		grant.State = dbo4desk.GrantStateApproved
		grant.DecidedAt = now
		grant.PickupExpiresAt = pickupDeadline
		grant.DeleteAfter = pickupDeadline.Add(const4desk.GrantRetentionDuration)
		grant.OwnerUserID = userID
		grant.PersonalSpaceID = personalSpaceID
		grant.MachineKeyID = machineKeyID
		grant.PendingCredentialDigest = placeholderDigest
		grant.ApprovedShares = finalShares
		if err := dal4desk.SetGrant(txCtx, tx, grant); err != nil {
			return err
		}

		for _, ev := range audits {
			if err := dal4desk.SetAuditEvent(txCtx, tx, ev); err != nil {
				return err
			}
		}

		result = DecideGrantResult{
			Status:          "approved",
			PersonalSpaceID: personalSpaceID,
			Shares:          finalShares,
		}
		return nil
	})
	if err != nil {
		return DecideGrantResult{}, err
	}
	return result, nil
}

// ConnectToken polls a device grant (desk-ingest#req:token-polling).
// Grant polling outcomes (authorization_pending, slow_down, access_denied, expired_token)
// are returned in ConnectTokenResponse.Error with a nil Go error.
func (s *Service) ConnectToken(ctx context.Context, req desk.ConnectTokenRequest) (desk.ConnectTokenResponse, error) {
	if err := req.Validate(); err != nil {
		return desk.ConnectTokenResponse{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	deviceDigest := Digest(s.pepper, req.DeviceCode)

	// Pre-generate the final credential outside the transaction so it is never persisted
	// in plaintext or encrypted form anywhere in Firestore.
	finalCredential, err := GenerateCredential(s.rand)
	if err != nil {
		return desk.ConnectTokenResponse{}, err
	}
	finalDigest := Digest(s.pepper, finalCredential)

	var resp desk.ConnectTokenResponse
	err = s.db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		grant, found, err := dal4desk.GetGrant(txCtx, tx, deviceDigest)
		if err != nil {
			return err
		}
		if !found {
			resp = desk.ConnectTokenResponse{Error: desk.GrantExpired}
			return nil
		}
		now := s.clock.Now().UTC()

		switch grant.State {
		case dbo4desk.GrantStateConsumed:
			if !now.Before(grant.DeleteAfter) {
				if err := dal4desk.DeleteGrant(txCtx, tx, grant.DeviceCodeDigest); err != nil {
					return err
				}
			}
			resp = desk.ConnectTokenResponse{Error: desk.GrantExpired}
			return nil

		case dbo4desk.GrantStateDenied:
			if !now.Before(grant.DeleteAfter) {
				if err := dal4desk.DeleteGrant(txCtx, tx, grant.DeviceCodeDigest); err != nil {
					return err
				}
				resp = desk.ConnectTokenResponse{Error: desk.GrantExpired}
				return nil
			}
			resp = desk.ConnectTokenResponse{Error: desk.GrantAccessDenied}
			return nil

		case dbo4desk.GrantStatePending:
			if !now.Before(grant.ExpiresAt) {
				if !now.Before(grant.DeleteAfter) {
					if err := dal4desk.DeleteGrant(txCtx, tx, grant.DeviceCodeDigest); err != nil {
						return err
					}
				}
				resp = desk.ConnectTokenResponse{Error: desk.GrantExpired}
				return nil
			}
			interval := time.Duration(grant.IntervalSeconds) * time.Second
			if !grant.LastPollAt.IsZero() && now.Sub(grant.LastPollAt) < interval {
				grant.IntervalSeconds += const4desk.SlowDownIncrementSeconds
				grant.LastPollAt = now
				if err := dal4desk.SetGrant(txCtx, tx, grant); err != nil {
					return err
				}
				resp = desk.ConnectTokenResponse{Error: desk.GrantSlowDown}
				return nil
			}
			grant.LastPollAt = now
			if err := dal4desk.SetGrant(txCtx, tx, grant); err != nil {
				return err
			}
			resp = desk.ConnectTokenResponse{Error: desk.GrantPending}
			return nil

		case dbo4desk.GrantStateApproved:
			pickupDeadline := grant.PickupExpiresAt
			if pickupDeadline.IsZero() {
				pickupDeadline = grant.DecidedAt.Add(time.Duration(desk.MaxGrantSeconds) * time.Second)
			}
			if !now.Before(pickupDeadline) {
				var pendingCred *dbo4desk.CredentialDbo
				var pendingFound bool
				if grant.PendingCredentialDigest != "" {
					pendingCred, pendingFound, err = dal4desk.GetCredential(txCtx, tx, grant.PendingCredentialDigest)
					if err != nil {
						return err
					}
				}
				if pendingFound && !pendingCred.Revoked {
					pendingCred.Revoked = true
					pendingCred.RevokedReason = dbo4desk.RevokedReasonExpired
					pendingCred.RevokedAt = now
					if err := dal4desk.SetCredential(txCtx, tx, pendingCred); err != nil {
						return err
					}
				}
				if !now.Before(grant.DeleteAfter) {
					if err := dal4desk.DeleteGrant(txCtx, tx, grant.DeviceCodeDigest); err != nil {
						return err
					}
				} else {
					grant.State = dbo4desk.GrantStateConsumed
					grant.ConsumedAt = now
					if err := dal4desk.SetGrant(txCtx, tx, grant); err != nil {
						return err
					}
				}
				resp = desk.ConnectTokenResponse{Error: desk.GrantExpired}
				return nil
			}
			// Read machine and placeholder credential before any writes.
			machine, machineFound, err := dal4desk.GetMachine(txCtx, tx, grant.PersonalSpaceID, grant.MachineKeyID)
			if err != nil {
				return err
			}
			_, pendingCredFound, err := dal4desk.GetCredential(txCtx, tx, grant.PendingCredentialDigest)
			if err != nil {
				return err
			}

			// Mark grant consumed (one-time delivery).
			grant.State = dbo4desk.GrantStateConsumed
			grant.ConsumedAt = now
			grant.DeleteAfter = now.Add(const4desk.GrantRetentionDuration)

			// If the machine was deleted or already superseded by a newer reconnect, expire.
			if !machineFound || machine.CredentialDigest != grant.PendingCredentialDigest {
				if err := dal4desk.SetGrant(txCtx, tx, grant); err != nil {
					return err
				}
				resp = desk.ConnectTokenResponse{Error: desk.GrantExpired}
				return nil
			}

			if pendingCredFound {
				if err := dal4desk.DeleteCredential(txCtx, tx, grant.PendingCredentialDigest); err != nil {
					return err
				}
			}
			finalCredRec := &dbo4desk.CredentialDbo{
				Digest:          finalDigest,
				OwnerUserID:     grant.OwnerUserID,
				PersonalSpaceID: grant.PersonalSpaceID,
				MachineID:       grant.Machine.ID,
				MachineKeyID:    grant.MachineKeyID,
				Scopes:          desk.Scopes(),
				IssuedAt:        now,
			}
			if err := dal4desk.SetCredential(txCtx, tx, finalCredRec); err != nil {
				return err
			}
			machine.CredentialDigest = finalDigest
			machine.UpdatedAt = now
			if err := dal4desk.SetMachine(txCtx, tx, grant.PersonalSpaceID, grant.MachineKeyID, machine); err != nil {
				return err
			}
			if err := dal4desk.SetGrant(txCtx, tx, grant); err != nil {
				return err
			}

			resp = desk.ConnectTokenResponse{
				Credential:      finalCredential,
				Machine:         grant.Machine,
				PersonalSpaceID: grant.PersonalSpaceID,
				Shares:          grant.ApprovedShares,
				Scopes:          desk.Scopes(),
			}
			return nil
		default:
			resp = desk.ConnectTokenResponse{Error: desk.GrantExpired}
			return nil
		}
	})
	if err != nil {
		return desk.ConnectTokenResponse{}, err
	}
	return resp, nil
}

// CleanupExpiredGrants revokes placeholder credentials of approved grants whose
// pickup window lapsed unconsumed and deletes grants past their 24-hour
// delete_after retention (desk-ingest#req:token-polling).
func (s *Service) CleanupExpiredGrants(ctx context.Context) (int, error) {
	now := s.clock.Now().UTC()
	lapsedApproved, err := dal4desk.ListExpiredApprovedGrants(ctx, s.db, now)
	if err != nil {
		return 0, err
	}
	toDelete, err := dal4desk.ListGrantsRecordsDeleteBefore(ctx, s.db, now)
	if err != nil {
		return 0, err
	}
	if len(lapsedApproved) == 0 && len(toDelete) == 0 {
		return 0, nil
	}

	deleteSet := make(map[string]struct{}, len(toDelete))
	deleteKeys := make([]*record.Key, 0, len(toDelete))
	credDigestSet := make(map[string]struct{})
	for _, g := range toDelete {
		deleteSet[g.DeviceCodeDigest] = struct{}{}
		deleteKeys = append(deleteKeys, dal4desk.NewGrantKey(g.DeviceCodeDigest))
		if g.State == dbo4desk.GrantStateApproved && g.PendingCredentialDigest != "" {
			credDigestSet[g.PendingCredentialDigest] = struct{}{}
		}
	}
	lapsedToMark := make([]*dbo4desk.GrantDbo, 0, len(lapsedApproved))
	for _, g := range lapsedApproved {
		if g.PendingCredentialDigest != "" {
			credDigestSet[g.PendingCredentialDigest] = struct{}{}
		}
		if _, deleting := deleteSet[g.DeviceCodeDigest]; !deleting {
			lapsedToMark = append(lapsedToMark, g)
		}
	}

	err = s.db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		// === READ PHASE ===
		credsToRevoke := make([]*dbo4desk.CredentialDbo, 0, len(credDigestSet))
		for digest := range credDigestSet {
			cred, found, err := dal4desk.GetCredential(txCtx, tx, digest)
			if err != nil {
				return err
			}
			if found && !cred.Revoked {
				credsToRevoke = append(credsToRevoke, cred)
			}
		}
		// === WRITE PHASE ===
		for _, cred := range credsToRevoke {
			cred.Revoked = true
			cred.RevokedReason = dbo4desk.RevokedReasonExpired
			cred.RevokedAt = now
			if err := dal4desk.SetCredential(txCtx, tx, cred); err != nil {
				return err
			}
		}
		for _, g := range lapsedToMark {
			g.State = dbo4desk.GrantStateConsumed
			g.ConsumedAt = now
			if err := dal4desk.SetGrant(txCtx, tx, g); err != nil {
				return err
			}
		}
		if len(deleteKeys) > 0 {
			if err := tx.DeleteMulti(txCtx, deleteKeys); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(deleteKeys), nil
}
