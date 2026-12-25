package facade4cockpit

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-dev/cockpit/backend/const4cockpit"
	"github.com/sneat-dev/cockpit/backend/dal4cockpit"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-dev/wb/api/cockpit"
)

// EligibleSpace describes a team or company space the user may share into during approval.
type EligibleSpace struct {
	SpaceID                  string                          `json:"space_id"`
	SpaceType                coretypes.SpaceType             `json:"space_type"`
	Title                    string                          `json:"title"`
	Role                     const4contactus.SpaceMemberRole `json:"role"`
	RequireShareConfirmation bool                            `json:"require_share_confirmation"`
	RequestedLevel           cockpit.ShareLevel                 `json:"requested_level"`
	PreselectedLevel         cockpit.ShareLevel                 `json:"preselected_level"`
	Selected                 bool                            `json:"selected"`
}

// GrantApprovalView is returned by GET /v0/cockpit/connect/grant.
type GrantApprovalView struct {
	Machine           cockpit.MachineRef `json:"machine"`
	WBVersion         string          `json:"wb_version"`
	OS                string          `json:"os"`
	Arch              string          `json:"arch"`
	Detail            cockpit.Level      `json:"detail"`
	DetailDescription string          `json:"detail_description"`
	StartedAt         time.Time       `json:"started_at"`
	ExpiresAt         time.Time       `json:"expires_at"`
	PersonalSpaceID   string          `json:"personal_space_id,omitempty"`
	EligibleSpaces    []EligibleSpace `json:"eligible_spaces"`
}

// DecideShare is one space share requested during approval.
type DecideShare struct {
	SpaceID string          `json:"space_id"`
	Level   cockpit.ShareLevel `json:"level"`
}

// DecideGrantRequest is the body of POST /v0/cockpit/connect/decide.
type DecideGrantRequest struct {
	UserCode string        `json:"user_code"`
	Approve  bool          `json:"approve"`
	Shares   []DecideShare `json:"shares,omitempty"`
}

// DecideGrantResult is the result of POST /v0/cockpit/connect/decide.
type DecideGrantResult struct {
	Status          string       `json:"status"`
	PersonalSpaceID string       `json:"personal_space_id,omitempty"`
	Shares          []cockpit.Share `json:"shares,omitempty"`
}

// DetailDescription returns a one-sentence description of what level sends and withholds.
func DetailDescription(level cockpit.Level) string {
	switch level {
	case cockpit.LevelFull:
		return "Sends repository status, branches, worktrees, pull requests, agents, and task names."
	default:
		return "Sends repository status and aggregate counts while withholding task names, worktree names, and non-default branch names."
	}
}

func levelRank(level cockpit.Level) int {
	switch level {
	case cockpit.LevelRepositories:
		return 2
	case cockpit.LevelFull:
		return 3
	default:
		return 0
	}
}

// shareLevelRank orders the valid share levels from 1; an unknown level ranks 0.
func shareLevelRank(level cockpit.ShareLevel) int {
	return 1 + slices.Index([]cockpit.ShareLevel{cockpit.ShareSummary, cockpit.ShareRepositories, cockpit.ShareFull}, level)
}

func shareLevelAllowed(share cockpit.ShareLevel, machine cockpit.Level) bool {
	shareRank := shareLevelRank(share)
	machineRank := levelRank(machine)
	return shareRank > 0 && machineRank > 0 && shareRank <= machineRank
}

func shareLevelForMachine(level cockpit.Level) cockpit.ShareLevel {
	if level == cockpit.LevelFull {
		return cockpit.ShareFull
	}
	return cockpit.ShareRepositories
}

// MinShareLevel returns the lower of requested and machine detail level.
func MinShareLevel(requested cockpit.ShareLevel, machine cockpit.Level) cockpit.ShareLevel {
	if !requested.Valid() {
		requested = cockpit.ShareRepositories
	}
	machineShare := shareLevelForMachine(machine)
	if shareLevelRank(requested) <= shareLevelRank(machineShare) {
		return requested
	}
	return machineShare
}

// IsEligibleSpace reports whether space is a team or company space where the
// user holds contributor, admin, or owner role (cockpit-spaces#req:who-may-share).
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

// ConnectStart creates a pending device-authorization grant (cockpit-ingest#req:device-authorization).
func (s *Service) ConnectStart(ctx context.Context, req cockpit.ConnectStartRequest) (cockpit.ConnectStartResponse, error) {
	if err := req.Validate(); err != nil {
		return cockpit.ConnectStartResponse{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	deviceCode, err := GenerateDeviceCode(s.rand)
	if err != nil {
		return cockpit.ConnectStartResponse{}, err
	}
	userCode, err := GenerateUserCode(s.rand)
	if err != nil {
		return cockpit.ConnectStartResponse{}, err
	}
	now := s.clock.Now().UTC()
	expiresAt := now.Add(time.Duration(cockpit.MaxGrantSeconds) * time.Second)
	grant := &dbo4cockpit.GrantDbo{
		DeviceCodeDigest: Digest(s.pepper, deviceCode),
		UserCodeDigest:   Digest(s.pepper, userCode),
		Machine:          req.Machine,
		WBVersion:        req.WBVersion,
		OS:               req.OS,
		Arch:             req.Arch,
		Detail:           req.Detail,
		SpaceHint:        req.SpaceHint,
		State:            dbo4cockpit.GrantStatePending,
		StartedAt:        now,
		ExpiresAt:        expiresAt,
		IntervalSeconds:  const4cockpit.DefaultPollIntervalSeconds,
		DeleteAfter:      expiresAt.Add(const4cockpit.GrantRetentionDuration),
	}
	err = s.db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		return dal4cockpit.SetGrant(txCtx, tx, grant)
	})
	if err != nil {
		return cockpit.ConnectStartResponse{}, err
	}
	return cockpit.ConnectStartResponse{
		DeviceCode:              deviceCode,
		UserCode:                userCode,
		VerificationURI:         const4cockpit.VerificationURI,
		VerificationURIComplete: const4cockpit.VerificationURI + "?user_code=" + userCode,
		ExpiresIn:               cockpit.MaxGrantSeconds,
		Interval:                const4cockpit.DefaultPollIntervalSeconds,
	}, nil
}

// GetGrantForApproval loads a pending, unexpired grant by user_code for a signed-in user.
// Unknown, expired, or used codes all return ErrUnknownCode (cockpit-ingest#req:approval-page).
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
	grant, found, err := dal4cockpit.FindGrantByUserCodeDigest(ctx, s.db, Digest(s.pepper, userCode))
	if err != nil {
		return GrantApprovalView{}, err
	}
	now := s.clock.Now().UTC()
	if !found || grant.State != dbo4cockpit.GrantStatePending || !now.Before(grant.ExpiresAt) {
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
			reqLevel = cockpit.ShareRepositories
		}
		requireConfirm := sp.RequireShareConfirmation
		if mod, modFound, modErr := dal4cockpit.GetSpaceModule(ctx, s.db, sp.SpaceID); modErr != nil {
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
// (cockpit-ingest#req:approval-is-one-time, cockpit-ingest#req:reconnect-rotates).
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
			grant, found, err := dal4cockpit.FindGrantByUserCodeDigest(txCtx, tx, userCodeDigest)
			if err != nil {
				return err
			}
			now := s.clock.Now().UTC()
			if !found || grant.State != dbo4cockpit.GrantStatePending || !now.Before(grant.ExpiresAt) {
				return ErrUnknownCode
			}
			grant.State = dbo4cockpit.GrantStateDenied
			grant.DecidedAt = now
			grant.DeleteAfter = now.Add(const4cockpit.GrantRetentionDuration)
			return dal4cockpit.SetGrant(txCtx, tx, grant)
		})
		if err != nil {
			return DecideGrantResult{}, err
		}
		return DecideGrantResult{Status: "denied"}, nil
	}

	if s.spaces == nil {
		return DecideGrantResult{}, fmt.Errorf("%w: spaces adapter not configured", ErrNotConfigured)
	}
	if len(req.Shares) > cockpit.MaxShares {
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
	requestedShares := make(map[string]cockpit.ShareLevel, len(req.Shares))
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

	var result DecideGrantResult
	err = s.db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		// === READ PHASE (all reads before any writes for Firestore compatibility) ===
		grant, found, err := dal4cockpit.FindGrantByUserCodeDigest(txCtx, tx, userCodeDigest)
		if err != nil {
			return err
		}
		now := s.clock.Now().UTC()
		if !found || grant.State != dbo4cockpit.GrantStatePending || !now.Before(grant.ExpiresAt) {
			return ErrUnknownCode
		}
		if levelRank(grant.Detail) == 0 {
			return fmt.Errorf("%w: invalid machine detail level %q", ErrInvalidInput, grant.Detail)
		}
		for _, sh := range req.Shares {
			if !shareLevelAllowed(sh.Level, grant.Detail) {
				return fmt.Errorf("%w: share level %q exceeds machine detail level %q", ErrInvalidInput, sh.Level, grant.Detail)
			}
		}
		machineKeyID := dal4cockpit.OwnerScopedMachineKey(userID, grant.Machine.ID)

		_, personalModuleExists, err := dal4cockpit.GetSpaceModule(txCtx, tx, personalSpaceID)
		if err != nil {
			return err
		}
		existingMachine, isReconnect, err := dal4cockpit.GetMachine(txCtx, tx, personalSpaceID, machineKeyID)
		if err != nil {
			return err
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

		spaceModules := make(map[string]*dbo4cockpit.SpaceModuleDbo, len(spaceIDs))
		existingShares := make(map[string]*dbo4cockpit.ShareDbo, len(spaceIDs))
		eligibleInTx := make(map[string]bool, len(spaceIDs))
		for _, sid := range spaceIDs {
			_, isRequested := requestedShares[sid]
			mod, modFound, err := dal4cockpit.GetSpaceModule(txCtx, tx, sid)
			if err != nil {
				return err
			}
			if modFound {
				spaceModules[sid] = mod
			}
			sh, shFound, err := dal4cockpit.GetShare(txCtx, tx, sid, machineKeyID)
			if err != nil {
				return err
			}
			if shFound {
				existingShares[sid] = sh
			}
			// Re-verify authoritative membership inside the approval transaction for
			// every requested share and every existing non-revoked share on reconnect.
			if isRequested || (shFound && sh.State != dbo4cockpit.ShareStateRevoked) {
				role, spaceType, err := s.spaces.MemberRoleTx(txCtx, tx, userID, sid)
				if err != nil {
					return err
				}
				eligible := IsEligibleSpace(SpaceSummary{SpaceID: sid, SpaceType: spaceType, Role: role})
				if isRequested && !eligible {
					return fmt.Errorf("%w: space %q is not eligible", ErrInvalidSpace, sid)
				}
				eligibleInTx[sid] = eligible
			}
		}

		// === WRITE PHASE ===
		// Approval writes no credential record and does not revoke an existing
		// credential on reconnect; credential minting and rotation happen in one
		// transaction on the first /connect/token pickup.
		if !personalModuleExists {
			if err := dal4cockpit.SetSpaceModule(txCtx, tx, personalSpaceID, dbo4cockpit.DefaultSpaceModule(coretypes.SpaceTypePersonal, now)); err != nil {
				return err
			}
		}

		var audits []*dbo4cockpit.AuditEventDbo
		newAudit := func(spaceID string, action dbo4cockpit.AuditAction, before, after, shareState, reason string) error {
			id, idErr := GenerateID(s.rand)
			if idErr != nil {
				return idErr
			}
			audits = append(audits, &dbo4cockpit.AuditEventDbo{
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
				Reason:      reason,
			})
			return nil
		}

		finalShares := make([]cockpit.Share, 0, len(spaceIDs))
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
				state := dbo4cockpit.ShareStateActive
				if requireConfirm {
					state = dbo4cockpit.ShareStatePending
				}
				shareRec := &dbo4cockpit.ShareDbo{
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
				if err := dal4cockpit.SetShare(txCtx, tx, shareRec); err != nil {
					return err
				}
				before := ""
				if prevShare != nil && prevShare.State != dbo4cockpit.ShareStateRevoked {
					before = string(prevShare.Level)
				}
				if err := newAudit(sid, dbo4cockpit.AuditShareCreated, before, string(reqLevel), string(state), ""); err != nil {
					return err
				}
				finalShares = append(finalShares, cockpit.Share{
					SpaceID: sid,
					Level:   reqLevel,
					State:   cockpit.ShareState(state),
				})
				finalSpaceIDs = append(finalSpaceIDs, sid)
				continue
			}

			// Reconnect re-checks existing non-revoked shares; revoke any whose space
			// no longer qualifies without refusing the approval, and lower any kept
			// share above a lowered machine level.
			if prevShare == nil || prevShare.State == dbo4cockpit.ShareStateRevoked {
				continue
			}
			if !eligibleInTx[sid] {
				oldLevel := prevShare.Level
				prevShare.State = dbo4cockpit.ShareStateRevoked
				prevShare.UpdatedAt = now
				if err := dal4cockpit.SetShare(txCtx, tx, prevShare); err != nil {
					return err
				}
				if err := newAudit(sid, dbo4cockpit.AuditShareRevoked, string(oldLevel), "", string(dbo4cockpit.ShareStateRevoked), dbo4cockpit.AuditReasonMembershipLost); err != nil {
					return err
				}
				continue
			}
			if isReconnect && shareLevelRank(prevShare.Level) > levelRank(grant.Detail) {
				oldLevel := prevShare.Level
				prevShare.Level = shareLevelForMachine(grant.Detail)
				prevShare.UpdatedAt = now
				if err := dal4cockpit.SetShare(txCtx, tx, prevShare); err != nil {
					return err
				}
				if err := newAudit(sid, dbo4cockpit.AuditShareLowered, string(oldLevel), string(prevShare.Level), string(prevShare.State), ""); err != nil {
					return err
				}
			}
			finalShares = append(finalShares, cockpit.Share{
				SpaceID: sid,
				Level:   prevShare.Level,
				State:   cockpit.ShareState(prevShare.State),
			})
			finalSpaceIDs = append(finalSpaceIDs, sid)
		}

		machine := &dbo4cockpit.MachineDbo{
			OwnerUserID:     userID,
			PersonalSpaceID: personalSpaceID,
			MachineID:       grant.Machine.ID,
			Name:            grant.Machine.Name,
			WBVersion:       grant.WBVersion,
			OS:              grant.OS,
			Arch:            grant.Arch,
			Detail:          grant.Detail,
			PendingGrant:    grant.DeviceCodeDigest,
			SharedSpaceIDs:  finalSpaceIDs,
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		if isReconnect {
			machine.CredentialDigest = existingMachine.CredentialDigest
			machine.TaskKeyID = existingMachine.TaskKeyID
			machine.LastHeartbeatAt = existingMachine.LastHeartbeatAt
			machine.HeartbeatIntervalSeconds = existingMachine.HeartbeatIntervalSeconds
			machine.LastError = existingMachine.LastError
			machine.LastSnapshotHash = existingMachine.LastSnapshotHash
			machine.LastSnapshotAt = existingMachine.LastSnapshotAt
			machine.CreatedAt = existingMachine.CreatedAt
			if err := newAudit(personalSpaceID, dbo4cockpit.AuditMachineReconnected, string(existingMachine.Detail), string(grant.Detail), "", ""); err != nil {
				return err
			}
		} else {
			if err := newAudit(personalSpaceID, dbo4cockpit.AuditMachineConnected, "", string(grant.Detail), "", ""); err != nil {
				return err
			}
		}
		if err := dal4cockpit.SetMachine(txCtx, tx, personalSpaceID, machineKeyID, machine); err != nil {
			return err
		}

		pickupDeadline := now.Add(time.Duration(cockpit.MaxGrantSeconds) * time.Second)
		grant.State = dbo4cockpit.GrantStateApproved
		grant.DecidedAt = now
		grant.PickupExpiresAt = pickupDeadline
		grant.DeleteAfter = pickupDeadline.Add(const4cockpit.GrantRetentionDuration)
		grant.OwnerUserID = userID
		grant.PersonalSpaceID = personalSpaceID
		grant.MachineKeyID = machineKeyID
		grant.ApprovedShares = finalShares
		if err := dal4cockpit.SetGrant(txCtx, tx, grant); err != nil {
			return err
		}

		for _, ev := range audits {
			if err := dal4cockpit.SetAuditEvent(txCtx, tx, ev); err != nil {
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

// ConnectToken polls a device grant (cockpit-ingest#req:token-polling).
// Grant polling outcomes (authorization_pending, slow_down, access_denied, expired_token)
// are returned in ConnectTokenResponse.Error with a nil Go error.
func (s *Service) ConnectToken(ctx context.Context, req cockpit.ConnectTokenRequest) (cockpit.ConnectTokenResponse, error) {
	if err := req.Validate(); err != nil {
		return cockpit.ConnectTokenResponse{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	deviceDigest := Digest(s.pepper, req.DeviceCode)

	// Pre-generate the credential outside the transaction so the plaintext is never persisted.
	finalCredential, err := GenerateCredential(s.rand)
	if err != nil {
		return cockpit.ConnectTokenResponse{}, err
	}
	finalDigest := Digest(s.pepper, finalCredential)

	var resp cockpit.ConnectTokenResponse
	err = s.db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
		grant, found, err := dal4cockpit.GetGrant(txCtx, tx, deviceDigest)
		if err != nil {
			return err
		}
		if !found {
			resp = cockpit.ConnectTokenResponse{Error: cockpit.GrantExpired}
			return nil
		}
		now := s.clock.Now().UTC()

		switch grant.State {
		case dbo4cockpit.GrantStateConsumed:
			if !now.Before(grant.DeleteAfter) {
				if err := dal4cockpit.DeleteGrant(txCtx, tx, grant.DeviceCodeDigest); err != nil {
					return err
				}
			}
			resp = cockpit.ConnectTokenResponse{Error: cockpit.GrantExpired}
			return nil

		case dbo4cockpit.GrantStateDenied:
			if !now.Before(grant.DeleteAfter) {
				if err := dal4cockpit.DeleteGrant(txCtx, tx, grant.DeviceCodeDigest); err != nil {
					return err
				}
				resp = cockpit.ConnectTokenResponse{Error: cockpit.GrantExpired}
				return nil
			}
			resp = cockpit.ConnectTokenResponse{Error: cockpit.GrantAccessDenied}
			return nil

		case dbo4cockpit.GrantStatePending:
			if !now.Before(grant.ExpiresAt) {
				if !now.Before(grant.DeleteAfter) {
					if err := dal4cockpit.DeleteGrant(txCtx, tx, grant.DeviceCodeDigest); err != nil {
						return err
					}
				}
				resp = cockpit.ConnectTokenResponse{Error: cockpit.GrantExpired}
				return nil
			}
			interval := time.Duration(grant.IntervalSeconds) * time.Second
			if !grant.LastPollAt.IsZero() && now.Sub(grant.LastPollAt) < interval {
				grant.IntervalSeconds += const4cockpit.SlowDownIncrementSeconds
				grant.LastPollAt = now
				if err := dal4cockpit.SetGrant(txCtx, tx, grant); err != nil {
					return err
				}
				resp = cockpit.ConnectTokenResponse{Error: cockpit.GrantSlowDown}
				return nil
			}
			grant.LastPollAt = now
			if err := dal4cockpit.SetGrant(txCtx, tx, grant); err != nil {
				return err
			}
			resp = cockpit.ConnectTokenResponse{Error: cockpit.GrantPending}
			return nil

		case dbo4cockpit.GrantStateApproved:
			pickupDeadline := grant.PickupExpiresAt
			if pickupDeadline.IsZero() {
				pickupDeadline = grant.DecidedAt.Add(time.Duration(cockpit.MaxGrantSeconds) * time.Second)
			}
			if !now.Before(pickupDeadline) {
				if !now.Before(grant.DeleteAfter) {
					if err := dal4cockpit.DeleteGrant(txCtx, tx, grant.DeviceCodeDigest); err != nil {
						return err
					}
				}
				resp = cockpit.ConnectTokenResponse{Error: cockpit.GrantExpired}
				return nil
			}

			// === READ PHASE ===
			if s.accounts != nil {
				active, err := s.accounts.IsAccountActive(txCtx, grant.OwnerUserID)
				if err != nil {
					return err
				}
				if !active {
					grant.State = dbo4cockpit.GrantStateConsumed
					grant.ConsumedAt = now
					grant.DeleteAfter = now.Add(const4cockpit.GrantRetentionDuration)
					if err := dal4cockpit.SetGrant(txCtx, tx, grant); err != nil {
						return err
					}
					resp = cockpit.ConnectTokenResponse{Error: cockpit.GrantExpired}
					return nil
				}
			}

			machine, machineFound, err := dal4cockpit.GetMachine(txCtx, tx, grant.PersonalSpaceID, grant.MachineKeyID)
			if err != nil {
				return err
			}
			var prevCred *dbo4cockpit.CredentialDbo
			var prevCredFound bool
			if machineFound && machine.PendingGrant == grant.DeviceCodeDigest && machine.CredentialDigest != "" {
				prevCred, prevCredFound, err = dal4cockpit.GetCredential(txCtx, tx, machine.CredentialDigest)
				if err != nil {
					return err
				}
			}

			// === WRITE PHASE ===
			// Mark grant consumed (one-time delivery).
			grant.State = dbo4cockpit.GrantStateConsumed
			grant.ConsumedAt = now
			grant.DeleteAfter = now.Add(const4cockpit.GrantRetentionDuration)

			// If the machine is gone or a newer approval superseded this grant,
			// consume the grant and answer expired_token without minting or revoking.
			if !machineFound || machine.PendingGrant != grant.DeviceCodeDigest {
				if err := dal4cockpit.SetGrant(txCtx, tx, grant); err != nil {
					return err
				}
				resp = cockpit.ConnectTokenResponse{Error: cockpit.GrantExpired}
				return nil
			}

			// On reconnect, revoke the machine's previous credential in the same transaction.
			if prevCredFound && !prevCred.Revoked {
				prevCred.Revoked = true
				prevCred.RevokedReason = dbo4cockpit.RevokedReasonReconnected
				prevCred.RevokedAt = now
				if err := dal4cockpit.SetCredential(txCtx, tx, prevCred); err != nil {
					return err
				}
			}

			finalCredRec := &dbo4cockpit.CredentialDbo{
				Digest:          finalDigest,
				OwnerUserID:     grant.OwnerUserID,
				PersonalSpaceID: grant.PersonalSpaceID,
				MachineID:       grant.Machine.ID,
				MachineKeyID:    grant.MachineKeyID,
				Scopes:          cockpit.Scopes(),
				IssuedAt:        now,
			}
			if err := dal4cockpit.SetCredential(txCtx, tx, finalCredRec); err != nil {
				return err
			}
			machine.CredentialDigest = finalDigest
			machine.PendingGrant = ""
			machine.UpdatedAt = now
			if err := dal4cockpit.SetMachine(txCtx, tx, grant.PersonalSpaceID, grant.MachineKeyID, machine); err != nil {
				return err
			}
			if err := dal4cockpit.SetGrant(txCtx, tx, grant); err != nil {
				return err
			}

			resp = cockpit.ConnectTokenResponse{
				Credential:      finalCredential,
				Machine:         grant.Machine,
				PersonalSpaceID: grant.PersonalSpaceID,
				Shares:          grant.ApprovedShares,
				Scopes:          cockpit.Scopes(),
			}
			return nil
		default:
			resp = cockpit.ConnectTokenResponse{Error: cockpit.GrantExpired}
			return nil
		}
	})
	if err != nil {
		return cockpit.ConnectTokenResponse{}, err
	}
	return resp, nil
}

// CleanupExpiredGrants deletes grants past their 24-hour delete_after retention
// using a single-field query, batching at most const4cockpit.MaxCleanupBatchSize (400)
// deletes per transaction (cockpit-ingest#req:token-polling).
func (s *Service) CleanupExpiredGrants(ctx context.Context) (int, error) {
	now := s.clock.Now().UTC()
	keys, err := dal4cockpit.ListGrantsDeleteBefore(ctx, s.db, now)
	if err != nil {
		return 0, err
	}
	return deleteKeysInBatches(ctx, s.db, keys)
}

func deleteKeysInBatches(ctx context.Context, db dal.DB, keys []*record.Key) (int, error) {
	deleted := 0
	for start := 0; start < len(keys); start += const4cockpit.MaxCleanupBatchSize {
		end := min(start+const4cockpit.MaxCleanupBatchSize, len(keys))
		batch := keys[start:end]
		err := db.RunReadwriteTransaction(ctx, func(txCtx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.DeleteMulti(txCtx, batch)
		})
		if err != nil {
			return deleted, err
		}
		deleted += len(batch)
	}
	return deleted, nil
}
