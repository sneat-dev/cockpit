//go:build e2e

package journey_test

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-dev/cockpit/backend/api4cockpit"
	"github.com/sneat-dev/cockpit/backend/const4cockpit"
	"github.com/sneat-dev/cockpit/backend/dal4cockpit"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
	"github.com/sneat-dev/cockpit/backend/cockpitext"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/firestorepolicy"
	"github.com/sneat-dev/wb/api/cockpit"
)

const (
	testUserID          = "alice"
	testPersonalSpaceID = "personal_alice"
	testTeamSpaceID     = "team_eng"
	testMachineName     = "journey-box"

	secretWorktreeTask     = "secret-worktree-task-alpha"
	secretWorktreeBranch   = "feat/secret-worktree-branch-zeta"
	secretThroughputTask   = "secret-throughput-task-omega"
	secretThroughputBranch = "feat/secret-landed-branch-theta"
)

var userCodePattern = regexp.MustCompile(`\b([BCDFGHJKLMNPQRSTVWXZ]{4}-[BCDFGHJKLMNPQRSTVWXZ]{4})\b`)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type fakeViewer struct{}

func (fakeViewer) Viewer(r *http.Request) (facade4cockpit.ViewerInfo, error) {
	uid := strings.TrimSpace(r.Header.Get("X-Test-User"))
	if uid == "" {
		return facade4cockpit.ViewerInfo{}, nil
	}
	return facade4cockpit.ViewerInfo{Authenticated: true, UserID: uid}, nil
}

type fakeSpaces struct {
	mu           sync.Mutex
	personal     map[string]string
	spaces       map[string][]facade4cockpit.SpaceSummary
	displayNames map[string]string
}

func (s *fakeSpaces) PersonalSpaceID(_ context.Context, userID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.personal[userID], nil
}

func (s *fakeSpaces) EnsurePersonalSpace(_ context.Context, userID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.personal[userID] == "" {
		s.personal[userID] = "personal_" + userID
	}
	return s.personal[userID], nil
}

func (s *fakeSpaces) UserSpaces(_ context.Context, userID string) ([]facade4cockpit.SpaceSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]facade4cockpit.SpaceSummary, len(s.spaces[userID]))
	copy(out, s.spaces[userID])
	return out, nil
}

func (s *fakeSpaces) MemberRoleTx(_ context.Context, _ dal.ReadwriteTransaction, userID, spaceID string) (const4contactus.SpaceMemberRole, coretypes.SpaceType, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sp := range s.spaces[userID] {
		if sp.SpaceID == spaceID {
			return sp.Role, sp.SpaceType, nil
		}
	}
	return const4contactus.SpaceMemberRoleExcluded, "", nil
}

func (s *fakeSpaces) SpaceMember(_ context.Context, userID, spaceID string) (facade4cockpit.SpaceMemberInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := s.displayNames[userID]
	if s.personal[userID] == spaceID && spaceID != "" {
		return facade4cockpit.SpaceMemberInfo{
			SpaceType:     coretypes.SpaceTypePersonal,
			SpaceTitle:    "Personal",
			Role:          const4contactus.SpaceMemberRoleOwner,
			DisplayName:   name,
			PersonalOwner: true,
		}, nil
	}
	for _, sp := range s.spaces[userID] {
		if sp.SpaceID == spaceID {
			return facade4cockpit.SpaceMemberInfo{
				SpaceType:   sp.SpaceType,
				SpaceTitle:  sp.Title,
				Role:        sp.Role,
				DisplayName: name,
			}, nil
		}
	}
	return facade4cockpit.SpaceMemberInfo{Role: const4contactus.SpaceMemberRoleExcluded}, nil
}

type fakeAccountStatus struct{}

func (fakeAccountStatus) IsAccountActive(_ context.Context, userID string) (bool, error) {
	return userID == testUserID, nil
}

type journeyEnv struct {
	server       *httptest.Server
	db           dal.DB
	serverLogs   *syncBuffer
	wbBin        string
	baseDir      string
	homeDir      string
	xdgConfigDir string
	xdgStateDir  string
	projectsRoot string
	configPath   string
	env          []string
	cmdLogMu     sync.Mutex
	cmdLogs      []string
}

func (e *journeyEnv) recordCommand(label string, args []string, stdout, stderr string, err error) {
	e.cmdLogMu.Lock()
	defer e.cmdLogMu.Unlock()
	e.cmdLogs = append(e.cmdLogs, fmt.Sprintf("=== %s: wb %s (err=%v) ===\n--- stdout ---\n%s\n--- stderr ---\n%s",
		label, strings.Join(args, " "), err, stdout, stderr))
}

func (e *journeyEnv) dumpDiagnostics(t *testing.T) {
	t.Helper()
	e.cmdLogMu.Lock()
	logs := append([]string(nil), e.cmdLogs...)
	e.cmdLogMu.Unlock()
	for _, entry := range logs {
		t.Log(entry)
	}
	t.Logf("=== cockpit server logs ===\n%s", e.serverLogs.String())
	runtimeDir := filepath.Join(e.projectsRoot, ".wb", "runtime")
	daemonLog := filepath.Join(runtimeDir, "daemon.log")
	if raw, err := os.ReadFile(daemonLog); err == nil {
		t.Logf("=== wb daemon log (%s) ===\n%s", daemonLog, string(raw))
	} else {
		t.Logf("=== wb daemon log (%s) unavailable: %v ===", daemonLog, err)
	}
	if entries, err := os.ReadDir(runtimeDir); err == nil {
		for _, entry := range entries {
			if strings.HasSuffix(entry.Name(), ".log") && entry.Name() != "daemon.log" {
				p := filepath.Join(runtimeDir, entry.Name())
				if raw, readErr := os.ReadFile(p); readErr == nil {
					t.Logf("=== wb daemon extra log (%s) ===\n%s", p, string(raw))
				}
			}
		}
	}
}

func (e *journeyEnv) runWB(t *testing.T, timeout time.Duration, label string, args ...string) (string, string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, e.wbBin, args...)
	cmd.Dir = e.projectsRoot
	cmd.Env = e.env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	e.recordCommand(label, args, stdout.String(), stderr.String(), err)
	return stdout.String(), stderr.String(), err
}

func TestJourneyRealWBDaemon(t *testing.T) {
	env := setupJourneyEnv(t)

	// Step 1: `wb cockpit connect` prints the user code; approve via GET /grant + POST /decide.
	machineID, credFile, credential := runConnectStep(t, env, "", "")

	// Step 2: Start the real daemon on isolated ports/dirs and wait for automatic publish at repositories detail.
	startIsolatedDaemon(t, env)

	machineKeyID := dal4cockpit.OwnerScopedMachineKey(testUserID, machineID)
	snap := waitForSnapshot(t, env.db, testPersonalSpaceID, machineKeyID, 60*time.Second)
	if snap.Detail != cockpit.LevelRepositories {
		t.Fatalf("first snapshot detail = %q, want %q", snap.Detail, cockpit.LevelRepositories)
	}
	if snap.TaskKeyID == "" {
		t.Fatal("first snapshot missing task_key_id at repositories detail")
	}
	rawEnvelope := gunzipBytes(t, snap.EnvelopeGzip)
	assertCleanRepositoriesEnvelope(t, rawEnvelope)

	// Step 3: `wb cockpit status` reports published (not "never").
	// Note: `wb cockpit status` does not accept --projects-root (it reads wb.yaml via XDG_CONFIG_HOME).
	statusOut, statusErr, err := env.runWB(t, 20*time.Second, "cockpit status", "cockpit", "status")
	if err != nil {
		t.Fatalf("wb cockpit status failed: %v\nstdout:\n%s\nstderr:\n%s", err, statusOut, statusErr)
	}
	assertStatusPublished(t, statusOut, env.server.URL)

	// Step 4: `wb cockpit push` succeeds, and the server's latest snapshot carries a throughput block.
	pushOut, pushErr, err := env.runWB(t, 30*time.Second, "cockpit push", "--projects-root", env.projectsRoot, "cockpit", "push")
	if err != nil {
		t.Fatalf("wb cockpit push failed: %v\nstdout:\n%s\nstderr:\n%s", err, pushOut, pushErr)
	}
	if !strings.Contains(pushOut, "Published to "+env.server.URL) {
		t.Fatalf("unexpected wb cockpit push output:\n%s", pushOut)
	}
	latestSnap, found, err := dal4cockpit.GetLatestSnapshot(context.Background(), env.db, testPersonalSpaceID, machineKeyID)
	if err != nil || !found {
		t.Fatalf("GetLatestSnapshot after push: found=%v err=%v", found, err)
	}
	pushedEnvelope := gunzipBytes(t, latestSnap.EnvelopeGzip)
	assertCleanRepositoriesEnvelope(t, pushedEnvelope)
	assertHasThroughputBlock(t, pushedEnvelope)

	// Step 5: `wb cockpit disconnect` succeeds, removes local credential, and old credential answers 401.
	discOut, discErr, err := env.runWB(t, 30*time.Second, "cockpit disconnect", "--projects-root", env.projectsRoot, "cockpit", "disconnect")
	if err != nil {
		t.Fatalf("wb cockpit disconnect failed: %v\nstdout:\n%s\nstderr:\n%s", err, discOut, discErr)
	}
	if !strings.Contains(discOut, "Disconnected from Cockpit") || !strings.Contains(discOut, "revoked     true") {
		t.Fatalf("unexpected wb cockpit disconnect output:\n%s", discOut)
	}
	if _, statErr := os.Stat(credFile); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("credential file %s still exists after disconnect: %v", credFile, statErr)
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, env.server.URL+cockpit.PathMachineSelf, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+credential)
	resp, err := env.server.Client().Do(req)
	if err != nil {
		t.Fatalf("GET %s with revoked credential: %v", cockpit.PathMachineSelf, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET %s with revoked credential status = %d, want 401; body=%s", cockpit.PathMachineSelf, resp.StatusCode, string(body))
	}
}

func TestJourneyFleetReadFullAndRepositories(t *testing.T) {
	env := setupJourneyEnv(t)

	// Connect at full detail and share into the team space at repositories level.
	machineID, _, _ := runConnectStep(t, env, cockpit.LevelFull, cockpit.ShareRepositories)
	startIsolatedDaemon(t, env)

	machineKeyID := dal4cockpit.OwnerScopedMachineKey(testUserID, machineID)
	snap := waitForSnapshot(t, env.db, testPersonalSpaceID, machineKeyID, 60*time.Second)
	if snap.Detail != cockpit.LevelFull {
		t.Fatalf("snapshot detail = %q, want %q", snap.Detail, cockpit.LevelFull)
	}
	if snap.TaskKeyID == "" || len(snap.RepositoriesEnvelopeGzip) == 0 {
		t.Fatalf("full snapshot missing task_key_id (%q) or repositories copy (%d bytes)", snap.TaskKeyID, len(snap.RepositoriesEnvelopeGzip))
	}

	// Verify GET /v0/cockpit/spaces lists personal space first, then team space.
	spacesResp, spacesBody := getViewerEndpoint(t, env, const4cockpit.PathSpaces, "")
	if spacesResp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s status=%d body=%s", const4cockpit.PathSpaces, spacesResp.StatusCode, string(spacesBody))
	}
	var spacesOut facade4cockpit.ViewerSpacesResponse
	if err := json.Unmarshal(spacesBody, &spacesOut); err != nil {
		t.Fatalf("unmarshal spaces: %v\n%s", err, string(spacesBody))
	}
	if len(spacesOut.Spaces) != 2 || spacesOut.Spaces[0].ID != testPersonalSpaceID || !spacesOut.Spaces[0].Personal ||
		spacesOut.Spaces[1].ID != testTeamSpaceID || spacesOut.Spaces[1].Personal {
		t.Fatalf("unexpected spaces response: %+v", spacesOut.Spaces)
	}

	// Team fleet shows the machine at repositories level with no task or branch name from the temp fleet.
	teamPath := const4cockpit.PathSpaces + "/" + testTeamSpaceID + "/fleet"
	teamResp, teamBody := getViewerEndpoint(t, env, teamPath, "")
	if teamResp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s status=%d body=%s", teamPath, teamResp.StatusCode, string(teamBody))
	}
	teamETag := teamResp.Header.Get("ETag")
	if teamETag == "" {
		t.Fatal("team fleet response missing ETag")
	}
	var teamDoc facade4cockpit.SpaceFleetDocument
	if err := json.Unmarshal(teamBody, &teamDoc); err != nil {
		t.Fatalf("unmarshal team fleet: %v\n%s", err, string(teamBody))
	}
	if len(teamDoc.Machines) != 1 {
		t.Fatalf("team fleet machines = %d, want 1", len(teamDoc.Machines))
	}
	tm := teamDoc.Machines[0]
	if tm.MachineID != machineID || tm.EffectiveLevel != cockpit.ShareRepositories || tm.Owner.UserID != testUserID || tm.Owner.Name != "Alice Journey" {
		t.Fatalf("unexpected team machine entry: %+v", tm)
	}
	if tm.Summary.Repositories < 1 || len(tm.Fleet) == 0 {
		t.Fatalf("team machine missing summary or fleet: summary=%+v fleetLen=%d", tm.Summary, len(tm.Fleet))
	}
	teamText := string(teamBody)
	if !strings.Contains(teamText, "demo") || !strings.Contains(teamText, "task_key") {
		t.Fatalf("team fleet missing expected repo/task_key:\n%s", teamText)
	}
	for _, forbidden := range []string{
		secretWorktreeTask,
		secretWorktreeBranch,
		secretThroughputTask,
		secretThroughputBranch,
	} {
		if strings.Contains(teamText, forbidden) {
			t.Fatalf("team fleet at repositories level leaked %q:\n%s", forbidden, teamText)
		}
	}

	// Matching If-None-Match returns 304 with empty body.
	resp304, body304 := getViewerEndpoint(t, env, teamPath, teamETag)
	if resp304.StatusCode != http.StatusNotModified || len(body304) != 0 {
		t.Fatalf("GET %s with matching ETag = %d len=%d, want 304 empty", teamPath, resp304.StatusCode, len(body304))
	}

	// Personal fleet shows the machine at full level with the temp fleet's task and branch names.
	personalPath := const4cockpit.PathSpaces + "/" + testPersonalSpaceID + "/fleet"
	personalResp, personalBody := getViewerEndpoint(t, env, personalPath, "")
	if personalResp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s status=%d body=%s", personalPath, personalResp.StatusCode, string(personalBody))
	}
	var personalDoc facade4cockpit.SpaceFleetDocument
	if err := json.Unmarshal(personalBody, &personalDoc); err != nil {
		t.Fatalf("unmarshal personal fleet: %v\n%s", err, string(personalBody))
	}
	if len(personalDoc.Machines) != 1 || personalDoc.Machines[0].EffectiveLevel != cockpit.ShareFull || len(personalDoc.Machines[0].Fleet) == 0 {
		t.Fatalf("unexpected personal fleet machines: %+v", personalDoc.Machines)
	}
	personalText := string(personalBody)
	if !strings.Contains(personalText, secretWorktreeTask) || !strings.Contains(personalText, secretWorktreeBranch) {
		t.Fatalf("personal fleet at full level missing worktree task/branch:\n%s", personalText)
	}
}

func getViewerEndpoint(t *testing.T, env *journeyEnv, path, ifNoneMatch string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, env.server.URL+path, nil)
	if err != nil {
		t.Fatalf("new request %s: %v", path, err)
	}
	req.Header.Set("X-Test-User", testUserID)
	if ifNoneMatch != "" {
		req.Header.Set("If-None-Match", ifNoneMatch)
	}
	resp, err := env.server.Client().Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	return resp, body
}

func setupJourneyEnv(t *testing.T) *journeyEnv {
	t.Helper()

	// Use a short base directory under /tmp so the daemon's Unix domain socket
	// path stays comfortably below the OS sun_path length limit (~108 bytes).
	baseDir, err := os.MkdirTemp("", "wb-cockpit-e2e-")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	if resolved, evalErr := filepath.EvalSymlinks(baseDir); evalErr == nil {
		baseDir = resolved
	}
	t.Cleanup(func() { _ = os.RemoveAll(baseDir) })

	wbBin := buildWBBinary(t, baseDir)

	protectedDB, err := firestorepolicy.ProtectRootCollections(dalgo2memory.New(dalgo2memory.FirestoreProfile()))
	if err != nil {
		t.Fatalf("ProtectRootCollections: %v", err)
	}
	spaces := &fakeSpaces{
		personal:     map[string]string{testUserID: testPersonalSpaceID},
		displayNames: map[string]string{testUserID: "Alice Journey"},
		spaces: map[string][]facade4cockpit.SpaceSummary{
			testUserID: {
				{
					SpaceID:                  testTeamSpaceID,
					SpaceType:                coretypes.SpaceTypeTeam,
					Title:                    "Engineering",
					Role:                     const4contactus.SpaceMemberRoleOwner,
					RequestedLevel:           cockpit.ShareFull,
					RequireShareConfirmation: false,
				},
			},
		},
	}
	svc, err := facade4cockpit.NewService(facade4cockpit.Config{
		DB:               protectedDB,
		Pepper:           bytes.Repeat([]byte{0x42}, 32),
		Clock:            facade4cockpit.RealClock{},
		Spaces:           spaces,
		Accounts:         fakeAccountStatus{},
		MinSchemaVersion: cockpit.SchemaVersion,
	})
	if err != nil {
		t.Fatalf("facade4cockpit.NewService: %v", err)
	}

	serverLogs := &syncBuffer{}
	inner := api4cockpit.NewHandler(api4cockpit.HandlerOptions{
		Service: svc,
		Viewer:  fakeViewer{},
		Logger:  slog.New(slog.NewJSONHandler(serverLogs, nil)),
		Clock:   facade4cockpit.RealClock{},
	})
	// Wrap with cockpitext's host check using local-hosts enabled (same as COCKPIT_ALLOW_LOCAL_HOSTS=true).
	handler := cockpitext.WrapWithHostCheck(inner, nil, true)
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	homeDir := filepath.Join(baseDir, "home")
	xdgConfigDir := filepath.Join(baseDir, "xdg-cfg")
	xdgStateDir := filepath.Join(baseDir, "xdg-state")
	projectsRoot := filepath.Join(baseDir, "proj")
	for _, dir := range []string{homeDir, xdgConfigDir, xdgStateDir, projectsRoot} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("MkdirAll %s: %v", dir, err)
		}
	}

	configPath := filepath.Join(xdgConfigDir, "wb", "wb.yaml")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o700); err != nil {
		t.Fatalf("MkdirAll config dir: %v", err)
	}
	initialYAML := fmt.Sprintf("cockpit:\n  cloud:\n    url: %s\n", srv.URL)
	if err := os.WriteFile(configPath, []byte(initialYAML), 0o600); err != nil {
		t.Fatalf("write initial wb.yaml: %v", err)
	}

	env := &journeyEnv{
		server:       srv,
		db:           protectedDB,
		serverLogs:   serverLogs,
		wbBin:        wbBin,
		baseDir:      baseDir,
		homeDir:      homeDir,
		xdgConfigDir: xdgConfigDir,
		xdgStateDir:  xdgStateDir,
		projectsRoot: projectsRoot,
		configPath:   configPath,
		env:          isolatedEnv(homeDir, xdgConfigDir, xdgStateDir, projectsRoot),
	}
	t.Cleanup(func() {
		if t.Failed() {
			env.dumpDiagnostics(t)
		}
	})

	createTempFleet(t, projectsRoot)
	return env
}

func isolatedEnv(homeDir, xdgConfigDir, xdgStateDir, projectsRoot string) []string {
	drop := map[string]bool{
		"HOME":                     true,
		"XDG_CONFIG_HOME":          true,
		"XDG_STATE_HOME":           true,
		"WB_PROJECTS_ROOT":         true,
		"WB_HOME":                  true,
		"WB_HOME_MIGRATION_COMPAT": true,
		"BROWSER":                  true,
		"INVOCATION_ID":            true,
		"SYSTEMD_EXEC_PID":         true,
		"JOURNAL_STREAM":           true,
		"XPC_SERVICE_NAME":         true,
		"HTTP_PROXY":               true,
		"HTTPS_PROXY":              true,
		"ALL_PROXY":                true,
		"NO_PROXY":                 true,
		"http_proxy":               true,
		"https_proxy":              true,
		"all_proxy":                true,
		"no_proxy":                 true,
	}
	var out []string
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if drop[name] {
			continue
		}
		out = append(out, entry)
	}
	return append(out,
		"HOME="+homeDir,
		"XDG_CONFIG_HOME="+xdgConfigDir,
		"XDG_STATE_HOME="+xdgStateDir,
		"WB_PROJECTS_ROOT="+projectsRoot,
		"BROWSER=true",
	)
}

func buildWBBinary(t *testing.T, outDir string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	// Locate the exact github.com/sneat-dev/wb module directory required by go.mod.
	listCmd := exec.CommandContext(ctx, "go", "list", "-m", "-f", "{{.Dir}}", "github.com/sneat-dev/wb")
	dirOut, err := listCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list -m github.com/sneat-dev/wb: %v\n%s", err, string(dirOut))
	}
	wbDir := strings.TrimSpace(string(dirOut))
	if wbDir == "" {
		t.Fatal("go list -m github.com/sneat-dev/wb returned empty directory")
	}

	binPath := filepath.Join(outDir, "wb")
	// Build from inside the wb module directory so its own go.mod/go.sum resolve cmd/wb's dependencies
	// without adding cmd/wb dependencies to cockpit/backend's go.mod.
	buildCmd := exec.CommandContext(ctx, "go", "build", "-o", binPath, "./cmd/wb")
	buildCmd.Dir = wbDir
	if out, buildErr := buildCmd.CombinedOutput(); buildErr != nil {
		t.Fatalf("build wb from %s: %v\n%s", wbDir, buildErr, string(out))
	}
	return binPath
}

func createTempFleet(t *testing.T, projectsRoot string) {
	t.Helper()
	repoDir := filepath.Join(projectsRoot, "github.com", "acme", "demo")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatalf("MkdirAll repoDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("# Demo\n"), 0o644); err != nil {
		t.Fatalf("write README: %v", err)
	}
	runGit := func(dir string, args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test User",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test User",
			"GIT_COMMITTER_EMAIL=test@example.com",
			"GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_CONFIG_NOSYSTEM=1",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v in %s: %v\n%s", args, dir, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}

	runGit(repoDir, "init", "--initial-branch=main")
	runGit(repoDir, "remote", "add", "origin", "https://github.com/acme/demo.git")
	runGit(repoDir, "add", "README.md")
	runGit(repoDir, "commit", "-m", "initial commit")
	headSHA := runGit(repoDir, "rev-parse", "HEAD")

	// Add a linked worktree on a non-default branch under <projectsRoot>/.worktrees
	// so the daemon observes a real worktree + branch + task name and we verify
	// that repositories detail withholds all of them.
	wtDir := filepath.Join(projectsRoot, ".worktrees", secretWorktreeTask, "github.com", "acme", "demo")
	if err := os.MkdirAll(filepath.Dir(wtDir), 0o755); err != nil {
		t.Fatalf("MkdirAll worktree parent: %v", err)
	}
	runGit(repoDir, "worktree", "add", "-b", secretWorktreeBranch, wtDir, "HEAD")

	// Write a WB worktree manifest (<wtDir>/.wb/local/manifest.yaml) so the daemon's
	// LocalCollectors.Record recognises it as a WB task worktree with a real task and branch.
	now := time.Now().UTC().Truncate(time.Second)
	manifestDir := filepath.Join(wtDir, ".wb", "local")
	if err := os.MkdirAll(manifestDir, 0o700); err != nil {
		t.Fatalf("MkdirAll manifestDir: %v", err)
	}
	manifestYAML := fmt.Sprintf("version: 1\neffort_id: %s\neffort_kind: task\nrepository: acme/demo\nworktree: %s\nbranch: %s\nbase: main\nbase_sha: %s\ncreated_at: %s\nprovenance: created\n",
		secretWorktreeTask, wtDir, secretWorktreeBranch, headSHA, now.Add(-time.Hour).Format(time.RFC3339))
	if err := os.WriteFile(filepath.Join(manifestDir, "manifest.yaml"), []byte(manifestYAML), 0o600); err != nil {
		t.Fatalf("write worktree manifest: %v", err)
	}

	// Plant one sealed Work Log terminal record under <projectsRoot>/.wb/worklogs
	// so the daemon's LocalTerminals collector builds a real throughput block.
	sum := sha256.Sum256([]byte("journey-terminal-1"))
	claimID := hex.EncodeToString(sum[:])
	termDir := filepath.Join(projectsRoot, ".wb", "worklogs", secretThroughputTask, "runs", "run-1", "terminals")
	if err := os.MkdirAll(termDir, 0o700); err != nil {
		t.Fatalf("MkdirAll terminals dir: %v", err)
	}
	termRec := map[string]any{
		"version":              1,
		"effort_id":            secretThroughputTask,
		"run_id":               "run-1",
		"claim_id":             claimID,
		"task":                 secretThroughputTask,
		"repository":           "acme/demo",
		"worktree":             wtDir,
		"branch":               secretThroughputBranch,
		"base":                 "main",
		"base_sha":             headSHA,
		"lifecycle":            "sealed",
		"recorded_at":          now.Add(-2 * time.Hour),
		"final_commit":         headSHA,
		"worktree_disposition": "landed",
		"sealed_at":            now.Add(-1 * time.Hour),
	}
	rawTerm, err := json.Marshal(termRec)
	if err != nil {
		t.Fatalf("marshal terminal record: %v", err)
	}
	termPath := filepath.Join(termDir, claimID+".json")
	if err := os.WriteFile(termPath, rawTerm, 0o600); err != nil {
		t.Fatalf("write terminal record: %v", err)
	}
}

func runConnectStep(t *testing.T, env *journeyEnv, detail cockpit.Level, shareLevel cockpit.ShareLevel) (machineID, credFile, credential string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	args := []string{
		"--projects-root", env.projectsRoot,
		"cockpit", "connect",
		"--no-browser",
		"--no-restart",
		"--machine", testMachineName,
		"--space", testTeamSpaceID,
	}
	if detail != "" {
		args = append(args, "--detail", string(detail))
	}
	cmd := exec.CommandContext(ctx, env.wbBin, args...)
	cmd.Dir = env.projectsRoot
	cmd.Env = env.env

	var stdoutBuf bytes.Buffer
	stderrBuf := &syncBuffer{}
	cmd.Stdout = &stdoutBuf

	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		t.Fatalf("StderrPipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start wb cockpit connect: %v", err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil && cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
		}
	})

	userCodeCh := make(chan string, 1)
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		scanner := bufio.NewScanner(io.TeeReader(stderrPipe, stderrBuf))
		for scanner.Scan() {
			line := scanner.Text()
			if m := userCodePattern.FindStringSubmatch(line); len(m) == 2 {
				select {
				case userCodeCh <- m[1]:
				default:
				}
			}
		}
	}()

	var userCode string
	select {
	case userCode = <-userCodeCh:
	case <-time.After(15 * time.Second):
		_ = cmd.Process.Kill()
		<-readDone
		env.recordCommand("cockpit connect", args, stdoutBuf.String(), stderrBuf.String(), errors.New("timed out waiting for user code"))
		t.Fatalf("timed out waiting for user code from wb cockpit connect; stderr:\n%s", stderrBuf.String())
	}

	// Approve through GET /v0/cockpit/connect/grant and POST /v0/cockpit/connect/decide.
	grantReq, err := http.NewRequestWithContext(ctx, http.MethodGet,
		env.server.URL+const4cockpit.PathConnectGrant+"?user_code="+userCode, nil)
	if err != nil {
		t.Fatalf("new grant request: %v", err)
	}
	grantReq.Header.Set("X-Test-User", testUserID)
	grantResp, err := env.server.Client().Do(grantReq)
	if err != nil {
		t.Fatalf("GET %s: %v", const4cockpit.PathConnectGrant, err)
	}
	grantBody, _ := io.ReadAll(grantResp.Body)
	_ = grantResp.Body.Close()
	if grantResp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s status=%d body=%s", const4cockpit.PathConnectGrant, grantResp.StatusCode, string(grantBody))
	}
	var view facade4cockpit.GrantApprovalView
	if err := json.Unmarshal(grantBody, &view); err != nil {
		t.Fatalf("unmarshal GrantApprovalView: %v\n%s", err, string(grantBody))
	}
	wantDetail := detail
	if wantDetail == "" {
		wantDetail = cockpit.LevelRepositories
	}
	if view.Machine.Name != testMachineName || view.Detail != wantDetail {
		t.Fatalf("unexpected grant view machine/detail: %+v", view)
	}
	if len(view.EligibleSpaces) != 1 || view.EligibleSpaces[0].SpaceID != testTeamSpaceID || !view.EligibleSpaces[0].Selected {
		t.Fatalf("unexpected eligible spaces: %+v", view.EligibleSpaces)
	}
	machineID = view.Machine.ID

	chosenShareLevel := shareLevel
	if chosenShareLevel == "" {
		chosenShareLevel = view.EligibleSpaces[0].PreselectedLevel
	}
	decidePayload, err := json.Marshal(facade4cockpit.DecideGrantRequest{
		UserCode: userCode,
		Approve:  true,
		Shares: []facade4cockpit.DecideShare{
			{SpaceID: testTeamSpaceID, Level: chosenShareLevel},
		},
	})
	if err != nil {
		t.Fatalf("marshal DecideGrantRequest: %v", err)
	}
	decideReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		env.server.URL+const4cockpit.PathConnectDecide, bytes.NewReader(decidePayload))
	if err != nil {
		t.Fatalf("new decide request: %v", err)
	}
	decideReq.Header.Set("Content-Type", "application/json")
	decideReq.Header.Set("X-Test-User", testUserID)
	decideResp, err := env.server.Client().Do(decideReq)
	if err != nil {
		t.Fatalf("POST %s: %v", const4cockpit.PathConnectDecide, err)
	}
	decideBody, _ := io.ReadAll(decideResp.Body)
	_ = decideResp.Body.Close()
	if decideResp.StatusCode != http.StatusOK {
		t.Fatalf("POST %s status=%d body=%s", const4cockpit.PathConnectDecide, decideResp.StatusCode, string(decideBody))
	}

	waitErr := cmd.Wait()
	<-readDone
	env.recordCommand("cockpit connect", args, stdoutBuf.String(), stderrBuf.String(), waitErr)
	if waitErr != nil {
		t.Fatalf("wb cockpit connect failed: %v\nstdout:\n%s\nstderr:\n%s", waitErr, stdoutBuf.String(), stderrBuf.String())
	}
	if !strings.Contains(stdoutBuf.String(), "Connected "+testMachineName+" to "+env.server.URL) {
		t.Fatalf("unexpected wb cockpit connect output:\n%s", stdoutBuf.String())
	}

	credFile = filepath.Join(env.xdgConfigDir, "wb", "credentials", "cockpit-"+testMachineName+".token")
	rawCred, err := os.ReadFile(credFile)
	if err != nil {
		t.Fatalf("read credential file %s: %v", credFile, err)
	}
	credential = strings.TrimSpace(string(rawCred))
	if !strings.HasPrefix(credential, const4cockpit.CredentialPrefix) {
		t.Fatalf("unexpected credential prefix in %s", credFile)
	}
	return machineID, credFile, credential
}

func startIsolatedDaemon(t *testing.T, env *journeyEnv) {
	t.Helper()
	listenAddr := freeLoopbackAddr(t)

	// Register cleanup BEFORE starting the daemon so even a partial start is cleaned up.
	t.Cleanup(func() {
		stopIsolatedDaemon(env)
	})

	stdout, stderr, err := env.runWB(t, 30*time.Second, "daemon start",
		"--projects-root", env.projectsRoot, "daemon", "start", "--listen", listenAddr, "--force-detached", "--json")
	if err != nil {
		t.Fatalf("wb daemon start failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
	}
}

func stopIsolatedDaemon(env *journeyEnv) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, env.wbBin, "--projects-root", env.projectsRoot, "daemon", "stop", "--json")
	cmd.Dir = env.projectsRoot
	cmd.Env = env.env
	out, err := cmd.CombinedOutput()
	env.recordCommand("cleanup daemon stop", []string{"daemon", "stop", "--json"}, string(out), "", err)

	// Fallback: inspect lifecycle state and kill any surviving daemon PID.
	statePath := filepath.Join(env.projectsRoot, ".wb", "runtime", "daemon-state.json")
	raw, readErr := os.ReadFile(statePath)
	if readErr != nil {
		return
	}
	var state struct {
		PID int `json:"pid"`
	}
	if json.Unmarshal(raw, &state) == nil && state.PID > 0 {
		if err := syscall.Kill(state.PID, 0); err == nil {
			_ = syscall.Kill(state.PID, syscall.SIGKILL)
		}
	}
}

func freeLoopbackAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen ephemeral loopback port: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func waitForSnapshot(t *testing.T, db dal.DB, personalSpaceID, machineKeyID string, timeout time.Duration) *dbo4cockpit.SnapshotDbo {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		snap, found, err := dal4cockpit.GetLatestSnapshot(context.Background(), db, personalSpaceID, machineKeyID)
		if err != nil {
			t.Fatalf("GetLatestSnapshot: %v", err)
		}
		if found && snap != nil {
			return snap
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out after %s waiting for daemon to publish initial snapshot", timeout)
		}
		time.Sleep(150 * time.Millisecond)
	}
}

func gunzipBytes(t *testing.T, compressed []byte) []byte {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	defer func() { _ = gz.Close() }()
	out, err := io.ReadAll(gz)
	if err != nil {
		t.Fatalf("read gzipped envelope: %v", err)
	}
	return out
}

func assertCleanRepositoriesEnvelope(t *testing.T, rawEnvelope []byte) {
	t.Helper()
	if err := cockpit.CheckLevel(json.RawMessage(rawEnvelope), cockpit.LevelRepositories); err != nil {
		t.Fatalf("cockpit.CheckLevel(repositories) failed: %v\nenvelope=%s", err, string(rawEnvelope))
	}
	var parsed struct {
		Fleet struct {
			Repositories []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"repositories"`
			Worktrees []struct {
				ID      string `json:"id"`
				Task    string `json:"task"`
				TaskKey string `json:"task_key"`
				Branch  string `json:"branch"`
				Name    string `json:"name"`
			} `json:"worktrees"`
		} `json:"fleet"`
	}
	if err := json.Unmarshal(rawEnvelope, &parsed); err != nil {
		t.Fatalf("unmarshal envelope: %v\nenvelope=%s", err, string(rawEnvelope))
	}
	if len(parsed.Fleet.Repositories) == 0 {
		t.Fatalf("expected at least 1 repository in published envelope:\n%s", string(rawEnvelope))
	}
	if len(parsed.Fleet.Worktrees) == 0 {
		t.Fatalf("expected at least 1 worktree in published envelope (so redaction is exercised):\n%s", string(rawEnvelope))
	}
	for _, wt := range parsed.Fleet.Worktrees {
		if wt.Task != "" || wt.Branch != "" || wt.Name != "" {
			t.Fatalf("worktree in repositories-detail envelope leaked field: %+v\nenvelope=%s", wt, string(rawEnvelope))
		}
		if wt.TaskKey == "" {
			t.Fatalf("worktree in repositories-detail envelope missing task_key: %+v\nenvelope=%s", wt, string(rawEnvelope))
		}
	}
	text := string(rawEnvelope)
	if !strings.Contains(text, "demo") {
		t.Fatalf("expected temp fleet repository demo in published envelope:\n%s", text)
	}
	for _, forbidden := range []string{
		secretWorktreeTask,
		secretWorktreeBranch,
		secretThroughputTask,
		secretThroughputBranch,
	} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("repositories-detail envelope leaked %q:\n%s", forbidden, text)
		}
	}
}

func assertStatusPublished(t *testing.T, output, serverURL string) {
	t.Helper()
	if !strings.Contains(output, "Connected to "+serverURL) {
		t.Fatalf("status missing connected URL %s:\n%s", serverURL, output)
	}
	if !strings.Contains(output, "detail      repositories") {
		t.Fatalf("status missing repositories detail:\n%s", output)
	}
	if !strings.Contains(output, "shared      "+testTeamSpaceID+" (repositories, active)") {
		t.Fatalf("status missing active team share:\n%s", output)
	}
	var publishedLine string
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, "published") {
			publishedLine = line
			break
		}
	}
	if publishedLine == "" {
		t.Fatalf("status output missing published line:\n%s", output)
	}
	if strings.Contains(publishedLine, "never") || !strings.Contains(publishedLine, "ago") {
		t.Fatalf("status did not report a published snapshot (line=%q):\n%s", publishedLine, output)
	}
}

func assertHasThroughputBlock(t *testing.T, rawEnvelope []byte) {
	t.Helper()
	var parsed struct {
		Fleet struct {
			Throughput *struct {
				WindowDays int `json:"window_days"`
				PerDay     []struct {
					Date     string `json:"date"`
					Finished int    `json:"finished"`
					Landed   int    `json:"landed"`
				} `json:"per_day"`
				Slowest []struct {
					TaskKey         string `json:"task_key"`
					Task            string `json:"task"`
					DurationSeconds int    `json:"duration_seconds"`
				} `json:"slowest"`
			} `json:"throughput"`
		} `json:"fleet"`
	}
	if err := json.Unmarshal(rawEnvelope, &parsed); err != nil {
		t.Fatalf("unmarshal pushed envelope: %v\n%s", err, string(rawEnvelope))
	}
	tp := parsed.Fleet.Throughput
	if tp == nil {
		t.Fatalf("pushed snapshot missing fleet.throughput block:\n%s", string(rawEnvelope))
	}
	if tp.WindowDays <= 0 || len(tp.PerDay) == 0 || len(tp.Slowest) == 0 {
		t.Fatalf("pushed throughput block incomplete: %+v\nenvelope=%s", tp, string(rawEnvelope))
	}
	if tp.Slowest[0].Task != "" || tp.Slowest[0].TaskKey == "" || tp.Slowest[0].DurationSeconds != 3600 {
		t.Fatalf("unexpected reduced slowest task entry (want task redacted, task_key set, duration 3600): %+v", tp.Slowest[0])
	}
}
