package facade4console

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"time"

	"github.com/sneat-co/console/backend/const4console"
	"github.com/sneat-co/console/backend/dal4console"
	"github.com/sneat-co/console/backend/dbo4console"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-dev/wb/api/console"
)

// ConsoleState is a machine's freshness or error state in a Console fleet document
// (console-fleet-view#req:machine-freshness).
type ConsoleState string

const (
	ConsoleStateOnline  ConsoleState = "online"
	ConsoleStateStale   ConsoleState = "stale"
	ConsoleStateOffline ConsoleState = "offline"
	ConsoleStateError   ConsoleState = "error"
	ConsoleStateRevoked ConsoleState = "revoked"
)

// LevelNoteRepositoriesCopyMissing is set when a machine's effective level is
// repositories but its latest full snapshot carries no repositories copy.
const LevelNoteRepositoriesCopyMissing = "repositories_copy_missing"

// LevelNoteSnapshotUnreadable is set when a machine's stored snapshot cannot
// be decoded; the entry then carries the machine's facts only.
const LevelNoteSnapshotUnreadable = "snapshot_unreadable"

// ViewerSpace is one Console space returned by GET /v0/console/spaces.
type ViewerSpace struct {
	ID       string                          `json:"id"`
	Type     coretypes.SpaceType             `json:"type"`
	Title    string                          `json:"title"`
	Role     const4contactus.SpaceMemberRole `json:"role"`
	Personal bool                            `json:"personal"`
}

// ViewerSpacesResponse is the response body of GET /v0/console/spaces.
type ViewerSpacesResponse struct {
	Spaces []ViewerSpace `json:"spaces"`
}

// FleetSpace identifies the space in a SpaceFleetDocument.
type FleetSpace struct {
	ID    string              `json:"id"`
	Type  coretypes.SpaceType `json:"type"`
	Title string              `json:"title"`
}

// MachineOwner identifies a machine's owner in a SpaceFleetDocument.
type MachineOwner struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
}

// MachineSummary holds aggregate counts derived from a machine's snapshot
// without carrying any repository identity (console-spaces#req:share-levels).
type MachineSummary struct {
	Repositories       int            `json:"repositories"`
	RepositoriesByHost map[string]int `json:"repositories_by_host"`
	OpenPullRequests   int            `json:"open_pull_requests"`
	FailingChecks      int            `json:"failing_checks"`
	AgentsByState      map[string]int `json:"agents_by_state"`
}

// FleetMachine is one machine entry in GET /v0/console/spaces/{space}/fleet.
type FleetMachine struct {
	MachineID       string             `json:"machine_id"`
	Name            string             `json:"name"`
	WBVersion       string             `json:"wb_version"`
	OS              string             `json:"os"`
	Arch            string             `json:"arch"`
	Owner           MachineOwner       `json:"owner"`
	EffectiveLevel  console.ShareLevel `json:"effective_level"`
	LevelNote       string             `json:"level_note,omitempty"`
	LastHeartbeatAt time.Time          `json:"last_heartbeat_at,omitzero"`
	SnapshotAt      time.Time          `json:"snapshot_at,omitzero"`
	ConsoleState    ConsoleState       `json:"console_state"`
	ConsoleError    string             `json:"console_error,omitempty"`
	Summary         MachineSummary     `json:"summary"`
	Fleet           json.RawMessage    `json:"fleet,omitempty"`
}

// SpaceFleetDocument is the response body of GET /v0/console/spaces/{space}/fleet
// (console-fleet-view#req:space-fleet-document). It contains no wall-clock fields
// of its own so that ETags remain stable while the underlying data is unchanged.
type SpaceFleetDocument struct {
	SchemaVersion int            `json:"schema_version"`
	Space         FleetSpace     `json:"space"`
	Machines      []FleetMachine `json:"machines"`
}

// IsReadableRole reports whether role may read a Console space
// (spectator or above; excluded is refused).
func IsReadableRole(role const4contactus.SpaceMemberRole) bool {
	switch role {
	case const4contactus.SpaceMemberRoleOwner,
		const4contactus.SpaceMemberRoleAdmin,
		const4contactus.SpaceMemberRoleContributor,
		const4contactus.SpaceMemberRoleSpectator:
		return true
	default:
		return false
	}
}

// ReadShareLevel is the effective level a fleet read serves for a share
// stored at requested on a machine at machine detail. Unlike MinShareLevel
// (the approval preselect), an invalid or empty stored level fails closed to
// summary.
func ReadShareLevel(requested console.ShareLevel, machine console.Level) console.ShareLevel {
	if !requested.Valid() {
		return console.ShareSummary
	}
	return MinShareLevel(requested, machine)
}

func emptyMachineSummary() MachineSummary {
	return MachineSummary{
		RepositoriesByHost: map[string]int{},
		AgentsByState:      map[string]int{},
	}
}

// ListViewerSpaces returns the signed-in viewer's Console spaces: their personal
// space first (if it already exists; never creates one), followed by team and
// company spaces where their authoritative role is spectator or above, sorted
// by title.
func (s *Service) ListViewerSpaces(ctx context.Context, userID string) (ViewerSpacesResponse, error) {
	if userID == "" {
		return ViewerSpacesResponse{}, ErrUnauthorized
	}
	if s.spaces == nil {
		return ViewerSpacesResponse{}, fmt.Errorf("%w: spaces adapter not configured", ErrNotConfigured)
	}

	spaces := make([]ViewerSpace, 0)
	personalID, info, err := s.ownedPersonalSpace(ctx, userID)
	if err != nil {
		return ViewerSpacesResponse{}, err
	}
	if personalID != "" {
		title := info.SpaceTitle
		if title == "" {
			title = "Personal"
		}
		spaces = append(spaces, ViewerSpace{
			ID:       personalID,
			Type:     coretypes.SpaceTypePersonal,
			Title:    title,
			Role:     const4contactus.SpaceMemberRoleOwner,
			Personal: true,
		})
	}

	userSpaces, err := s.spaces.UserSpaces(ctx, userID)
	if err != nil {
		return ViewerSpacesResponse{}, err
	}
	shared := make([]ViewerSpace, 0, len(userSpaces))
	for _, sp := range userSpaces {
		if sp.SpaceID == "" || sp.SpaceID == personalID {
			continue
		}
		if sp.SpaceType != coretypes.SpaceTypeTeam && sp.SpaceType != coretypes.SpaceTypeCompany {
			continue
		}
		if !IsReadableRole(sp.Role) {
			continue
		}
		shared = append(shared, ViewerSpace{
			ID:       sp.SpaceID,
			Type:     sp.SpaceType,
			Title:    sp.Title,
			Role:     sp.Role,
			Personal: false,
		})
	}
	sort.Slice(shared, func(i, j int) bool {
		if shared[i].Title != shared[j].Title {
			return shared[i].Title < shared[j].Title
		}
		return shared[i].ID < shared[j].ID
	})
	spaces = append(spaces, shared...)
	return ViewerSpacesResponse{Spaces: spaces}, nil
}

// GetSpaceFleet builds the fleet document for spaceID for the signed-in viewer
// (console-fleet-view#req:space-fleet-document, console-spaces#req:read-authorisation).
// Returns ErrNotFound both when spaceID does not exist and when the viewer is
// not authorized to read it.
func (s *Service) GetSpaceFleet(ctx context.Context, userID, spaceID string) (SpaceFleetDocument, error) {
	if userID == "" {
		return SpaceFleetDocument{}, ErrUnauthorized
	}
	if s.spaces == nil {
		return SpaceFleetDocument{}, fmt.Errorf("%w: spaces adapter not configured", ErrNotConfigured)
	}
	if spaceID == "" {
		return SpaceFleetDocument{}, ErrNotFound
	}

	if coretypes.ValidateSpaceID(coretypes.SpaceID(spaceID)) != nil {
		return SpaceFleetDocument{}, ErrNotFound
	}

	personalID, info, err := s.ownedPersonalSpace(ctx, userID)
	if err != nil {
		return SpaceFleetDocument{}, err
	}
	now := s.clock.Now().UTC()

	if personalID != "" && spaceID == personalID {
		return s.getPersonalSpaceFleet(ctx, userID, personalID, info, now)
	}
	// Any other ID, including one the user record wrongly calls personal, is
	// read as a shared space, which answers ErrNotFound unless the viewer is a
	// member of a team or company space.
	return s.getSharedSpaceFleet(ctx, userID, spaceID, now)
}

// ownedPersonalSpace returns the viewer's personal space ID and membership
// info, or "" when the user record names none, or names one that the
// authoritative space record does not show as personal and owned by userID
// alone. Authority never comes from the users/{uid}.spaces projection.
func (s *Service) ownedPersonalSpace(ctx context.Context, userID string) (string, SpaceMemberInfo, error) {
	personalID, err := s.readablePersonalSpaceID(ctx, userID)
	if err != nil || personalID == "" {
		return "", SpaceMemberInfo{}, err
	}
	info, err := s.spaces.SpaceMember(ctx, userID, personalID)
	if err != nil {
		return "", SpaceMemberInfo{}, err
	}
	if info.SpaceType != coretypes.SpaceTypePersonal || !info.PersonalOwner {
		return "", SpaceMemberInfo{}, nil
	}
	return personalID, info, nil
}

func (s *Service) getPersonalSpaceFleet(ctx context.Context, userID, personalID string, info SpaceMemberInfo, now time.Time) (SpaceFleetDocument, error) {
	title := info.SpaceTitle
	if title == "" {
		title = "Personal"
	}

	machines, err := dal4console.ListMachines(ctx, s.db, personalID)
	if err != nil {
		return SpaceFleetDocument{}, err
	}
	owner := MachineOwner{UserID: userID, Name: info.DisplayName}
	entries := make([]FleetMachine, 0, len(machines))
	for _, m := range machines {
		if m.OwnerUserID != userID {
			// A personal space only ever serves its owner's own machines.
			continue
		}
		machineKeyID := dal4console.OwnerScopedMachineKey(m.OwnerUserID, m.MachineID)
		snap, snapFound, err := dal4console.GetLatestSnapshot(ctx, s.db, personalID, machineKeyID)
		if err != nil {
			return SpaceFleetDocument{}, err
		}
		if !snapFound {
			snap = nil
		}
		revoked, err := s.isMachineCredentialRevoked(ctx, m)
		if err != nil {
			return SpaceFleetDocument{}, err
		}
		entry, err := buildFleetMachine(m, snap, owner, shareLevelForMachine(m.Detail), revoked, now)
		if err != nil {
			return SpaceFleetDocument{}, err
		}
		entries = append(entries, entry)
	}
	sortFleetMachines(entries)
	return SpaceFleetDocument{
		SchemaVersion: console.SchemaVersion,
		Space: FleetSpace{
			ID:    personalID,
			Type:  coretypes.SpaceTypePersonal,
			Title: title,
		},
		Machines: entries,
	}, nil
}

func (s *Service) getSharedSpaceFleet(ctx context.Context, userID, spaceID string, now time.Time) (SpaceFleetDocument, error) {
	viewerMember, err := s.spaces.SpaceMember(ctx, userID, spaceID)
	if err != nil {
		return SpaceFleetDocument{}, err
	}
	if (viewerMember.SpaceType != coretypes.SpaceTypeTeam && viewerMember.SpaceType != coretypes.SpaceTypeCompany) ||
		!IsReadableRole(viewerMember.Role) {
		return SpaceFleetDocument{}, ErrNotFound
	}

	shares, err := dal4console.ListShares(ctx, s.db, spaceID)
	if err != nil {
		return SpaceFleetDocument{}, err
	}

	ownerMembers := make(map[string]SpaceMemberInfo)
	ownerPersonalSpaces := make(map[string]string)
	entries := make([]FleetMachine, 0, len(shares))

	for _, sh := range shares {
		if sh.State != dbo4console.ShareStateActive {
			continue
		}
		ownerMember, checked := ownerMembers[sh.OwnerUserID]
		if !checked {
			ownerMember, err = s.spaces.SpaceMember(ctx, sh.OwnerUserID, spaceID)
			if err != nil {
				return SpaceFleetDocument{}, err
			}
			ownerMembers[sh.OwnerUserID] = ownerMember
		}
		// Defence in depth: re-check on every read that the share's owner is still an active member.
		if !IsReadableRole(ownerMember.Role) {
			continue
		}

		ownerPersonalID, resolved := ownerPersonalSpaces[sh.OwnerUserID]
		if !resolved {
			// A share owner's broken personal space skips only that owner's
			// shares; it must not fail the fleet for every viewer.
			ownerPersonalID, err = s.readablePersonalSpaceID(ctx, sh.OwnerUserID)
			if err != nil {
				return SpaceFleetDocument{}, err
			}
			ownerPersonalSpaces[sh.OwnerUserID] = ownerPersonalID
		}
		if ownerPersonalID == "" {
			continue
		}

		m, found, err := dal4console.GetMachine(ctx, s.db, ownerPersonalID, sh.MachineKeyID)
		if err != nil {
			return SpaceFleetDocument{}, err
		}
		if !found {
			continue
		}
		snap, snapFound, err := dal4console.GetLatestSnapshot(ctx, s.db, ownerPersonalID, sh.MachineKeyID)
		if err != nil {
			return SpaceFleetDocument{}, err
		}
		if !snapFound {
			snap = nil
		}

		revoked, err := s.isMachineCredentialRevoked(ctx, m)
		if err != nil {
			return SpaceFleetDocument{}, err
		}
		effectiveLevel := ReadShareLevel(sh.Level, m.Detail)
		owner := MachineOwner{UserID: sh.OwnerUserID, Name: ownerMember.DisplayName}
		entry, err := buildFleetMachine(m, snap, owner, effectiveLevel, revoked, now)
		if err != nil {
			return SpaceFleetDocument{}, err
		}
		entries = append(entries, entry)
	}

	sortFleetMachines(entries)
	return SpaceFleetDocument{
		SchemaVersion: console.SchemaVersion,
		Space: FleetSpace{
			ID:    spaceID,
			Type:  viewerMember.SpaceType,
			Title: viewerMember.SpaceTitle,
		},
		Machines: entries,
	}, nil
}

func sortFleetMachines(machines []FleetMachine) {
	sort.Slice(machines, func(i, j int) bool {
		if machines[i].Owner.Name != machines[j].Owner.Name {
			return machines[i].Owner.Name < machines[j].Owner.Name
		}
		if machines[i].Name != machines[j].Name {
			return machines[i].Name < machines[j].Name
		}
		return machines[i].MachineID < machines[j].MachineID
	})
}

// isMachineCredentialRevoked reads the credential the machine record links to
// (machine.CredentialDigest) and reports whether it is revoked. A machine with
// no credential yet (approved, token not collected) is not revoked; a linked
// credential that no longer exists cannot authenticate, so it reads as revoked.
func (s *Service) isMachineCredentialRevoked(ctx context.Context, m *dbo4console.MachineDbo) (bool, error) {
	if m.CredentialDigest == "" {
		return false, nil
	}
	cred, found, err := dal4console.GetCredential(ctx, s.db, m.CredentialDigest)
	if err != nil {
		return false, err
	}
	return !found || cred.Revoked, nil
}

// computeConsoleState derives a machine's console_state
// (console-fleet-view#req:machine-freshness): revoked wins over every other
// state; a machine with no heartbeat, or none within the stale window, is
// offline even if it last reported an error; otherwise a reported error wins
// over online and stale.
func computeConsoleState(m *dbo4console.MachineDbo, revoked bool, now time.Time) ConsoleState {
	if revoked {
		return ConsoleStateRevoked
	}
	if m.LastHeartbeatAt.IsZero() {
		return ConsoleStateOffline
	}
	age := now.Sub(m.LastHeartbeatAt)
	if age > const4console.StaleHeartbeatWindow {
		return ConsoleStateOffline
	}
	if m.LastError != "" {
		return ConsoleStateError
	}
	intervalSec := m.HeartbeatIntervalSeconds
	if intervalSec <= 0 {
		intervalSec = const4console.DefaultHeartbeatIntervalSeconds
	}
	if age <= 2*time.Duration(intervalSec)*time.Second {
		return ConsoleStateOnline
	}
	return ConsoleStateStale
}

func buildFleetMachine(
	m *dbo4console.MachineDbo,
	snap *dbo4console.SnapshotDbo,
	owner MachineOwner,
	effectiveLevel console.ShareLevel,
	revoked bool,
	now time.Time,
) (FleetMachine, error) {
	entry := FleetMachine{
		MachineID:       m.MachineID,
		Name:            m.Name,
		WBVersion:       m.WBVersion,
		OS:              m.OS,
		Arch:            m.Arch,
		Owner:           owner,
		EffectiveLevel:  effectiveLevel,
		LastHeartbeatAt: m.LastHeartbeatAt.UTC(),
		SnapshotAt:      m.LastSnapshotAt.UTC(),
		ConsoleState:    computeConsoleState(m, revoked, now),
		ConsoleError:    m.LastError,
		Summary:         emptyMachineSummary(),
	}
	if snap == nil {
		return entry, nil
	}
	if !snap.AcceptedAt.IsZero() {
		entry.SnapshotAt = snap.AcceptedAt.UTC()
	}

	var (
		includeFleet bool
		sourceGzip   []byte
	)
	switch effectiveLevel {
	case console.ShareFull:
		if snap.Detail == console.LevelFull {
			includeFleet = true
			sourceGzip = snap.EnvelopeGzip
		} else {
			entry.EffectiveLevel = console.ShareRepositories
			includeFleet = true
			sourceGzip = snap.EnvelopeGzip
		}
	case console.ShareRepositories:
		if snap.Detail == console.LevelRepositories {
			includeFleet = true
			sourceGzip = snap.EnvelopeGzip
		} else if len(snap.RepositoriesEnvelopeGzip) > 0 {
			includeFleet = true
			sourceGzip = snap.RepositoriesEnvelopeGzip
		} else {
			entry.EffectiveLevel = console.ShareSummary
			entry.LevelNote = LevelNoteRepositoriesCopyMissing
			sourceGzip = snap.EnvelopeGzip
		}
	default:
		entry.EffectiveLevel = console.ShareSummary
		if len(snap.RepositoriesEnvelopeGzip) > 0 {
			sourceGzip = snap.RepositoriesEnvelopeGzip
		} else {
			sourceGzip = snap.EnvelopeGzip
		}
	}

	fleetRaw, summary, err := readStoredFleet(sourceGzip)
	if err != nil {
		// One unreadable stored snapshot must not take down the whole space's
		// fleet: that machine shows its facts only, with a note.
		entry.EffectiveLevel = console.ShareSummary
		entry.LevelNote = LevelNoteSnapshotUnreadable
		return entry, nil
	}
	entry.Summary = summary
	if includeFleet && len(fleetRaw) > 0 {
		entry.Fleet = fleetRaw
	}
	return entry, nil
}

func readStoredFleet(compressed []byte) (json.RawMessage, MachineSummary, error) {
	rawEnvelope, err := decompressEnvelope(compressed)
	if err != nil {
		return nil, MachineSummary{}, err
	}
	fleetRaw, err := extractFleetObject(rawEnvelope)
	if err != nil {
		return nil, MachineSummary{}, err
	}
	summary, err := computeMachineSummary(fleetRaw)
	if err != nil {
		return nil, MachineSummary{}, err
	}
	return fleetRaw, summary, nil
}

func decompressEnvelope(compressed []byte) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("console: open snapshot gzip: %w", err)
	}
	defer func() { _ = gz.Close() }()
	out, err := io.ReadAll(io.LimitReader(gz, console.MaxDecodedSnapshotBytes+1))
	if err != nil {
		return nil, fmt.Errorf("console: read snapshot gzip: %w", err)
	}
	if int64(len(out)) > console.MaxDecodedSnapshotBytes {
		return nil, fmt.Errorf("console: stored snapshot exceeds max decoded size")
	}
	return out, nil
}

func extractFleetObject(rawEnvelope []byte) (json.RawMessage, error) {
	var env struct {
		Fleet json.RawMessage `json:"fleet"`
	}
	if err := json.Unmarshal(rawEnvelope, &env); err != nil {
		return nil, fmt.Errorf("console: decode snapshot envelope: %w", err)
	}
	trimmed := bytes.TrimSpace(env.Fleet)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	if trimmed[0] != '{' {
		return nil, fmt.Errorf("console: snapshot fleet is not a JSON object")
	}
	return json.RawMessage(trimmed), nil
}

type fleetSummarySource struct {
	Repositories []struct {
		Host string `json:"host"`
	} `json:"repositories"`
	PullRequests []struct {
		State        string `json:"state"`
		ChecksFailed *int   `json:"checks_failed"`
	} `json:"pull_requests"`
	Agents []struct {
		State string `json:"state"`
	} `json:"agents"`
}

func computeMachineSummary(fleetRaw json.RawMessage) (MachineSummary, error) {
	summary := emptyMachineSummary()
	if len(fleetRaw) == 0 {
		return summary, nil
	}
	var src fleetSummarySource
	if err := json.Unmarshal(fleetRaw, &src); err != nil {
		return MachineSummary{}, fmt.Errorf("console: decode fleet summary: %w", err)
	}
	summary.Repositories = len(src.Repositories)
	for _, repo := range src.Repositories {
		if repo.Host != "" {
			summary.RepositoriesByHost[repo.Host]++
		}
	}
	for _, pr := range src.PullRequests {
		if pr.State == "merged" || pr.State == "closed" {
			continue
		}
		summary.OpenPullRequests++
		if pr.ChecksFailed != nil && *pr.ChecksFailed > 0 {
			summary.FailingChecks += *pr.ChecksFailed
		}
	}
	for _, agent := range src.Agents {
		if agent.State != "" {
			summary.AgentsByState[agent.State]++
		}
	}
	return summary, nil
}

// readablePersonalSpaceID returns the user's personal space ID for fleet
// reads. A personal space that is referenced but missing, archived or deleted
// reads as "no personal space" (logged), so one broken record degrades only
// its own entries; any other error is returned.
func (s *Service) readablePersonalSpaceID(ctx context.Context, userID string) (string, error) {
	id, err := s.spaces.PersonalSpaceID(ctx, userID)
	if errors.Is(err, ErrPersonalSpaceUnavailable) {
		slog.WarnContext(ctx, "console fleet: personal space unavailable, treated as none", "error", err)
		return "", nil
	}
	return id, err
}
