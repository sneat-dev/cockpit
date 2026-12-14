package facade4cockpit

import (
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-dev/cockpit/backend/const4cockpit"
	"github.com/sneat-dev/cockpit/backend/dal4cockpit"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
)

const (
	defaultGitHubAPIBaseURL        = "https://api.github.com"
	githubAPIVersion               = "2022-11-28"
	githubAppUserAgent             = "sneat-dev-cockpit"
	installationTokenRefreshMargin = 5 * time.Minute
	maxGitHubResponseBytes         = 5 << 20
	maxGitHubRepoPages             = 10
	githubBranchesPerPage          = 30
)

// PushEvent describes a normalized GitHub push webhook event delivered to PushIndexer.
type PushEvent struct {
	DeliveryID     string
	InstallationID int64
	Owner          string
	Repo           string
	FullName       string
	Ref            string
	DefaultBranch  string
	BeforeSHA      string
	AfterSHA       string
	PushedAt       time.Time
}

// PushIndexer receives GitHub push webhook notifications (e.g., to trigger CodeGrapher indexing).
type PushIndexer interface {
	OnPush(ctx context.Context, event PushEvent)
}

// GitHubAppConfig configures Sneat.dev GitHub App integration on Service.
type GitHubAppConfig struct {
	AppID         string
	PrivateKeyPEM string
	WebhookSecret string
	APIBaseURL    string
	HTTPClient    *http.Client
	PushIndexer   PushIndexer
}

type cachedInstallationToken struct {
	token     string
	expiresAt time.Time
}

type githubAppClient struct {
	clock         Clock
	appID         string
	privateKey    *rsa.PrivateKey
	webhookSecret []byte
	apiBaseURL    string
	httpClient    *http.Client
	pushIndexer   PushIndexer

	mu     sync.Mutex
	tokens map[int64]cachedInstallationToken
}

func newGitHubAppClient(cfg GitHubAppConfig, clock Clock) *githubAppClient {
	appID := strings.TrimSpace(cfg.AppID)
	if appID == "" {
		appID = const4cockpit.DefaultGitHubAppID
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.APIBaseURL), "/")
	if baseURL == "" {
		baseURL = defaultGitHubAPIBaseURL
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	var parsedKey *rsa.PrivateKey
	if strings.TrimSpace(cfg.PrivateKeyPEM) != "" {
		if k, err := ParseRSAPrivateKeyPEM(cfg.PrivateKeyPEM); err == nil {
			parsedKey = k
		}
	}
	return &githubAppClient{
		clock:         clock,
		appID:         appID,
		privateKey:    parsedKey,
		webhookSecret: []byte(strings.TrimSpace(cfg.WebhookSecret)),
		apiBaseURL:    baseURL,
		httpClient:    httpClient,
		pushIndexer:   cfg.PushIndexer,
		tokens:        make(map[int64]cachedInstallationToken),
	}
}

func (c *githubAppClient) isAppConfigured() bool {
	return c != nil && c.appID != "" && c.privateKey != nil
}

func (c *githubAppClient) isWebhookConfigured() bool {
	return c != nil && len(c.webhookSecret) > 0
}

// ParseRSAPrivateKeyPEM parses either PKCS#1 ("RSA PRIVATE KEY") or PKCS#8 ("PRIVATE KEY") RSA PEM data.
func ParseRSAPrivateKeyPEM(pemStr string) (*rsa.PrivateKey, error) {
	normalized := strings.TrimSpace(pemStr)
	if normalized == "" {
		return nil, errors.New("empty private key PEM")
	}
	if !strings.Contains(normalized, "\n") && strings.Contains(normalized, `\n`) {
		normalized = strings.ReplaceAll(normalized, `\n`, "\n")
	}
	block, _ := pem.Decode([]byte(normalized))
	if block == nil {
		return nil, errors.New("invalid PEM block")
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse private key: %w", err)
	}
	rsaKey, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("private key is not RSA")
	}
	return rsaKey, nil
}

// SignGitHubAppJWT signs a short-lived RS256 JWT for authenticating as a GitHub App.
func SignGitHubAppJWT(appID string, key *rsa.PrivateKey, now time.Time) (string, error) {
	if strings.TrimSpace(appID) == "" || key == nil {
		return "", ErrGitHubAppNotConfigured
	}
	headerJSON, err := json.Marshal(map[string]string{
		"alg": "RS256",
		"typ": "JWT",
	})
	if err != nil {
		return "", err
	}
	issuedAt := now.UTC().Add(-60 * time.Second).Unix()
	expiresAt := now.UTC().Add(9 * time.Minute).Unix()
	payloadJSON, err := json.Marshal(map[string]any{
		"iat": issuedAt,
		"exp": expiresAt,
		"iss": strings.TrimSpace(appID),
	})
	if err != nil {
		return "", err
	}
	signingInput := base64.RawURLEncoding.EncodeToString(headerJSON) + "." +
		base64.RawURLEncoding.EncodeToString(payloadJSON)
	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// VerifyGitHubWebhookSignature verifies a GitHub X-Hub-Signature-256 header ("sha256=<hex>").
func VerifyGitHubWebhookSignature(secret []byte, payload []byte, signatureHeader string) bool {
	if len(secret) == 0 {
		return false
	}
	hexSig, ok := strings.CutPrefix(strings.TrimSpace(signatureHeader), "sha256=")
	if !ok || len(hexSig) != sha256.Size*2 {
		return false
	}
	supplied, err := hex.DecodeString(hexSig)
	if err != nil || len(supplied) != sha256.Size {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write(payload)
	expected := mac.Sum(nil)
	return subtle.ConstantTimeCompare(supplied, expected) == 1
}

// GitHubInstallationsResponse is returned by GET /v0/cockpit/github/installations.
type GitHubInstallationsResponse struct {
	Configured    bool                             `json:"configured"`
	Installations []dbo4cockpit.GitHubInstallation `json:"installations"`
}

// GitHubRepositorySummary describes a repository accessible through a linked GitHub App installation.
type GitHubRepositorySummary struct {
	ID              int64                             `json:"id"`
	Name            string                            `json:"name"`
	FullName        string                            `json:"full_name"`
	Owner           string                            `json:"owner"`
	OwnerType       string                            `json:"owner_type,omitempty"`
	OwnerAvatarURL  string                            `json:"owner_avatar_url,omitempty"`
	Private         bool                              `json:"private"`
	Description     string                            `json:"description,omitempty"`
	HTMLURL         string                            `json:"html_url"`
	DefaultBranch   string                            `json:"default_branch"`
	Archived        bool                              `json:"archived"`
	Fork            bool                              `json:"fork"`
	Language        string                            `json:"language,omitempty"`
	PushedAt        string                            `json:"pushed_at,omitempty"`
	UpdatedAt       string                            `json:"updated_at,omitempty"`
	StargazersCount int                               `json:"stargazers_count"`
	OpenIssuesCount int                               `json:"open_issues_count"`
	InstallationID  int64                             `json:"installation_id"`
	EventState      *dbo4cockpit.GitHubRepoEventState `json:"event_state,omitempty"`
}

// GitHubRepositoriesResponse is returned by GET /v0/cockpit/github/repositories.
type GitHubRepositoriesResponse struct {
	Installations []dbo4cockpit.GitHubInstallation `json:"installations"`
	Repositories  []GitHubRepositorySummary        `json:"repositories"`
}

// GitHubBranchSummary describes a branch returned by GET /v0/cockpit/github/repos/{owner}/{repo}/branches.
type GitHubBranchSummary struct {
	Name      string `json:"name"`
	CommitSHA string `json:"commit_sha"`
	Protected bool   `json:"protected"`
}

// GitHubBranchesResponse is returned by GET /v0/cockpit/github/repos/{owner}/{repo}/branches.
type GitHubBranchesResponse struct {
	Owner    string                `json:"owner"`
	Repo     string                `json:"repo"`
	Page     int                   `json:"page"`
	HasMore  bool                  `json:"has_more"`
	Branches []GitHubBranchSummary `json:"branches"`
}

// GitHubWebhookResult summarizes how HandleGitHubWebhook disposed of a verified event.
type GitHubWebhookResult struct {
	EventType string
	Action    string
	Handled   bool
}

// HandleGitHubWebhook validates the HMAC signature and processes a Sneat.dev GitHub App webhook.
func (s *Service) HandleGitHubWebhook(ctx context.Context, eventType, deliveryID, signature string, payload []byte) (GitHubWebhookResult, error) {
	if !s.githubApp.isWebhookConfigured() {
		return GitHubWebhookResult{}, ErrGitHubAppNotConfigured
	}
	if !VerifyGitHubWebhookSignature(s.githubApp.webhookSecret, payload, signature) {
		return GitHubWebhookResult{}, ErrInvalidWebhookSignature
	}
	eventType = strings.ToLower(strings.TrimSpace(eventType))
	now := s.clock.Now().UTC()
	res := GitHubWebhookResult{EventType: eventType, Handled: true}

	switch eventType {
	case "ping":
		return res, nil
	case "installation":
		return res, s.handleInstallationWebhook(ctx, payload, now)
	case "installation_repositories":
		return res, s.handleInstallationRepositoriesWebhook(ctx, payload, now)
	case "push":
		return res, s.handlePushWebhook(ctx, deliveryID, payload, now)
	case "create", "delete":
		return res, s.handleRepoEventWebhook(ctx, eventType, deliveryID, payload, now)
	case "pull_request":
		return res, s.handlePullRequestWebhook(ctx, deliveryID, payload, now)
	case "pull_request_review":
		return res, s.handleRepoEventWebhook(ctx, eventType, deliveryID, payload, now)
	case "check_suite":
		return res, s.handleCheckSuiteWebhook(ctx, deliveryID, payload, now)
	case "repository":
		return res, s.handleRepoEventWebhook(ctx, eventType, deliveryID, payload, now)
	default:
		var env struct {
			Action string `json:"action"`
		}
		_ = json.Unmarshal(payload, &env)
		res.Action = strings.ToLower(strings.TrimSpace(env.Action))
		res.Handled = false
		return res, nil
	}
}

type githubAccountPayload struct {
	ID        int64  `json:"id"`
	Login     string `json:"login"`
	Type      string `json:"type"`
	AvatarURL string `json:"avatar_url"`
}

type githubInstallationPayload struct {
	ID                  int64                `json:"id"`
	Account             githubAccountPayload `json:"account"`
	RepositorySelection string               `json:"repository_selection"`
	SuspendedAt         *string              `json:"suspended_at"`
}

func (s *Service) handleInstallationWebhook(ctx context.Context, payload []byte, now time.Time) error {
	var body struct {
		Action       string                    `json:"action"`
		Installation githubInstallationPayload `json:"installation"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		return ErrInvalidInput
	}
	if body.Installation.ID <= 0 {
		return ErrInvalidInput
	}
	if body.Action == "deleted" {
		s.githubApp.invalidateToken(body.Installation.ID)
		return s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return dal4cockpit.DeleteGitHubInstallation(ctx, tx, body.Installation.ID)
		})
	}
	return s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		existing, found, err := dal4cockpit.GetGitHubInstallation(ctx, tx, body.Installation.ID)
		if err != nil {
			return err
		}
		var linked []string
		if found && existing != nil {
			linked = existing.LinkedUserIDs
		}
		suspended := body.Installation.SuspendedAt != nil
		switch body.Action {
		case "suspend":
			suspended = true
			s.githubApp.invalidateToken(body.Installation.ID)
		case "unsuspend":
			suspended = false
		}
		rec := &dbo4cockpit.GitHubInstallation{
			InstallationID:      body.Installation.ID,
			AccountLogin:        body.Installation.Account.Login,
			AccountID:           body.Installation.Account.ID,
			AccountType:         body.Installation.Account.Type,
			AccountAvatarURL:    body.Installation.Account.AvatarURL,
			RepositorySelection: body.Installation.RepositorySelection,
			Suspended:           suspended,
			LinkedUserIDs:       linked,
			UpdatedAt:           now,
		}
		return dal4cockpit.SetGitHubInstallation(ctx, tx, rec)
	})
}

func (s *Service) handleInstallationRepositoriesWebhook(ctx context.Context, payload []byte, now time.Time) error {
	var body struct {
		RepositorySelection string                    `json:"repository_selection"`
		Installation        githubInstallationPayload `json:"installation"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		return ErrInvalidInput
	}
	if body.Installation.ID <= 0 {
		return ErrInvalidInput
	}
	return s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		existing, found, err := dal4cockpit.GetGitHubInstallation(ctx, tx, body.Installation.ID)
		if err != nil {
			return err
		}
		if !found || existing == nil {
			existing = &dbo4cockpit.GitHubInstallation{
				InstallationID:   body.Installation.ID,
				AccountLogin:     body.Installation.Account.Login,
				AccountID:        body.Installation.Account.ID,
				AccountType:      body.Installation.Account.Type,
				AccountAvatarURL: body.Installation.Account.AvatarURL,
			}
		}
		if body.RepositorySelection != "" {
			existing.RepositorySelection = body.RepositorySelection
		} else if body.Installation.RepositorySelection != "" {
			existing.RepositorySelection = body.Installation.RepositorySelection
		}
		existing.UpdatedAt = now
		return dal4cockpit.SetGitHubInstallation(ctx, tx, existing)
	})
}

type githubWebhookRepo struct {
	Name          string               `json:"name"`
	FullName      string               `json:"full_name"`
	DefaultBranch string               `json:"default_branch"`
	Owner         githubAccountPayload `json:"owner"`
}

func (s *Service) handlePushWebhook(ctx context.Context, deliveryID string, payload []byte, now time.Time) error {
	var body struct {
		Ref          string            `json:"ref"`
		Before       string            `json:"before"`
		After        string            `json:"after"`
		Repository   githubWebhookRepo `json:"repository"`
		Installation struct {
			ID int64 `json:"id"`
		} `json:"installation"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		return ErrInvalidInput
	}
	owner, repo := extractWebhookOwnerRepo(body.Repository)
	if owner == "" || repo == "" {
		return ErrInvalidInput
	}
	if err := s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		state, found, err := dal4cockpit.GetGitHubRepoState(ctx, tx, owner, repo)
		if err != nil {
			return err
		}
		if !found || state == nil {
			state = &dbo4cockpit.GitHubRepoEventState{Owner: owner, Repo: repo}
		}
		if body.Repository.DefaultBranch != "" {
			state.DefaultBranch = body.Repository.DefaultBranch
		}
		if body.After != "" {
			state.LastPushSHA = body.After
		}
		state.LastPushedAt = now
		state.LastWebhookEvent = "push"
		state.LastDeliveryID = deliveryID
		state.UpdatedAt = now
		return dal4cockpit.SetGitHubRepoState(ctx, tx, state)
	}); err != nil {
		return err
	}
	if s.githubApp.pushIndexer != nil {
		fullName := body.Repository.FullName
		if fullName == "" {
			fullName = owner + "/" + repo
		}
		s.githubApp.pushIndexer.OnPush(ctx, PushEvent{
			DeliveryID:     deliveryID,
			InstallationID: body.Installation.ID,
			Owner:          owner,
			Repo:           repo,
			FullName:       fullName,
			Ref:            body.Ref,
			DefaultBranch:  body.Repository.DefaultBranch,
			BeforeSHA:      body.Before,
			AfterSHA:       body.After,
			PushedAt:       now,
		})
	}
	return nil
}

func (s *Service) handlePullRequestWebhook(ctx context.Context, deliveryID string, payload []byte, now time.Time) error {
	var body struct {
		Action     string            `json:"action"`
		Repository githubWebhookRepo `json:"repository"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		return ErrInvalidInput
	}
	owner, repo := extractWebhookOwnerRepo(body.Repository)
	if owner == "" || repo == "" {
		return ErrInvalidInput
	}
	return s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		state, found, err := dal4cockpit.GetGitHubRepoState(ctx, tx, owner, repo)
		if err != nil {
			return err
		}
		if !found || state == nil {
			state = &dbo4cockpit.GitHubRepoEventState{Owner: owner, Repo: repo}
		}
		if body.Repository.DefaultBranch != "" {
			state.DefaultBranch = body.Repository.DefaultBranch
		}
		switch body.Action {
		case "opened", "reopened":
			state.OpenPRCount++
		case "closed":
			if state.OpenPRCount > 0 {
				state.OpenPRCount--
			}
		}
		state.LastWebhookEvent = "pull_request"
		state.LastDeliveryID = deliveryID
		state.UpdatedAt = now
		return dal4cockpit.SetGitHubRepoState(ctx, tx, state)
	})
}

func (s *Service) handleCheckSuiteWebhook(ctx context.Context, deliveryID string, payload []byte, now time.Time) error {
	var body struct {
		Action     string            `json:"action"`
		Repository githubWebhookRepo `json:"repository"`
		CheckSuite struct {
			Conclusion string `json:"conclusion"`
		} `json:"check_suite"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		return ErrInvalidInput
	}
	owner, repo := extractWebhookOwnerRepo(body.Repository)
	if owner == "" || repo == "" {
		return ErrInvalidInput
	}
	return s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		state, found, err := dal4cockpit.GetGitHubRepoState(ctx, tx, owner, repo)
		if err != nil {
			return err
		}
		if !found || state == nil {
			state = &dbo4cockpit.GitHubRepoEventState{Owner: owner, Repo: repo}
		}
		if body.Repository.DefaultBranch != "" {
			state.DefaultBranch = body.Repository.DefaultBranch
		}
		if body.Action == "completed" {
			switch body.CheckSuite.Conclusion {
			case "failure", "timed_out", "action_required":
				state.FailingCheckCount++
			case "success":
				if state.FailingCheckCount > 0 {
					state.FailingCheckCount--
				}
			}
		}
		state.LastWebhookEvent = "check_suite"
		state.LastDeliveryID = deliveryID
		state.UpdatedAt = now
		return dal4cockpit.SetGitHubRepoState(ctx, tx, state)
	})
}

func (s *Service) handleRepoEventWebhook(ctx context.Context, eventType, deliveryID string, payload []byte, now time.Time) error {
	var body struct {
		Repository githubWebhookRepo `json:"repository"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		return ErrInvalidInput
	}
	owner, repo := extractWebhookOwnerRepo(body.Repository)
	if owner == "" || repo == "" {
		return ErrInvalidInput
	}
	return s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		state, found, err := dal4cockpit.GetGitHubRepoState(ctx, tx, owner, repo)
		if err != nil {
			return err
		}
		if !found || state == nil {
			state = &dbo4cockpit.GitHubRepoEventState{Owner: owner, Repo: repo}
		}
		if body.Repository.DefaultBranch != "" {
			state.DefaultBranch = body.Repository.DefaultBranch
		}
		state.LastWebhookEvent = eventType
		state.LastDeliveryID = deliveryID
		state.UpdatedAt = now
		return dal4cockpit.SetGitHubRepoState(ctx, tx, state)
	})
}

func extractWebhookOwnerRepo(r githubWebhookRepo) (string, string) {
	owner := strings.TrimSpace(r.Owner.Login)
	repo := strings.TrimSpace(r.Name)
	if (owner == "" || repo == "") && strings.Contains(r.FullName, "/") {
		o, n, ok := strings.Cut(strings.TrimSpace(r.FullName), "/")
		if ok {
			if owner == "" {
				owner = strings.TrimSpace(o)
			}
			if repo == "" {
				repo = strings.TrimSpace(n)
			}
		}
	}
	return owner, repo
}

// LinkGitHubInstallation verifies installationID against GitHub and links it to uid.
func (s *Service) LinkGitHubInstallation(ctx context.Context, uid string, installationID int64) (dbo4cockpit.GitHubInstallation, error) {
	if !validPreferenceOwner(uid) {
		return dbo4cockpit.GitHubInstallation{}, ErrUnauthorized
	}
	if installationID <= 0 {
		return dbo4cockpit.GitHubInstallation{}, ErrInvalidInput
	}
	if !s.githubApp.isAppConfigured() {
		return dbo4cockpit.GitHubInstallation{}, ErrGitHubAppNotConfigured
	}

	appJWT, err := SignGitHubAppJWT(s.githubApp.appID, s.githubApp.privateKey, s.clock.Now())
	if err != nil {
		return dbo4cockpit.GitHubInstallation{}, err
	}

	var ghInst githubInstallationPayload
	instURL := fmt.Sprintf("%s/app/installations/%d", s.githubApp.apiBaseURL, installationID)
	if err := s.githubApp.doJSON(ctx, http.MethodGet, instURL, appJWT, &ghInst); err != nil {
		return dbo4cockpit.GitHubInstallation{}, err
	}

	now := s.clock.Now().UTC()
	var saved dbo4cockpit.GitHubInstallation
	err = s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		existing, found, err := dal4cockpit.GetGitHubInstallation(ctx, tx, installationID)
		if err != nil {
			return err
		}
		userInsts, err := dal4cockpit.GetUserGitHubInstallations(ctx, tx, uid)
		if err != nil {
			return err
		}
		var linked []string
		if found && existing != nil {
			linked = append(linked, existing.LinkedUserIDs...)
		}
		if !slices.Contains(linked, uid) {
			linked = append(linked, uid)
		}
		saved = dbo4cockpit.GitHubInstallation{
			InstallationID:      installationID,
			AccountLogin:        ghInst.Account.Login,
			AccountID:           ghInst.Account.ID,
			AccountType:         ghInst.Account.Type,
			AccountAvatarURL:    ghInst.Account.AvatarURL,
			RepositorySelection: ghInst.RepositorySelection,
			Suspended:           ghInst.SuspendedAt != nil,
			LinkedUserIDs:       linked,
			UpdatedAt:           now,
		}
		if !slices.Contains(userInsts.InstallationIDs, installationID) {
			userInsts.InstallationIDs = append(userInsts.InstallationIDs, installationID)
		}
		userInsts.UserID = uid
		userInsts.UpdatedAt = now
		if err := dal4cockpit.SetGitHubInstallation(ctx, tx, &saved); err != nil {
			return err
		}
		return dal4cockpit.SetUserGitHubInstallations(ctx, tx, userInsts)
	})
	if err != nil {
		return dbo4cockpit.GitHubInstallation{}, err
	}
	return saved, nil
}

// ListGitHubInstallations returns the GitHub App installations linked to uid.
func (s *Service) ListGitHubInstallations(ctx context.Context, uid string) (GitHubInstallationsResponse, error) {
	if !validPreferenceOwner(uid) {
		return GitHubInstallationsResponse{}, ErrUnauthorized
	}
	userInsts, err := dal4cockpit.GetUserGitHubInstallations(ctx, s.db, uid)
	if err != nil {
		return GitHubInstallationsResponse{}, err
	}
	installations := make([]dbo4cockpit.GitHubInstallation, 0, len(userInsts.InstallationIDs))
	for _, id := range userInsts.InstallationIDs {
		inst, found, err := dal4cockpit.GetGitHubInstallation(ctx, s.db, id)
		if err != nil {
			return GitHubInstallationsResponse{}, err
		}
		if !found || inst == nil {
			continue
		}
		// Omit other users' IDs from the returned summary.
		sanitized := *inst
		sanitized.LinkedUserIDs = nil
		installations = append(installations, sanitized)
	}
	return GitHubInstallationsResponse{
		Configured:    s.githubApp.isAppConfigured(),
		Installations: installations,
	}, nil
}

// ListGitHubRepositories fetches repositories across all active GitHub App installations linked to uid.
func (s *Service) ListGitHubRepositories(ctx context.Context, uid string) (GitHubRepositoriesResponse, error) {
	if !validPreferenceOwner(uid) {
		return GitHubRepositoriesResponse{}, ErrUnauthorized
	}
	if !s.githubApp.isAppConfigured() {
		return GitHubRepositoriesResponse{}, ErrGitHubAppNotConfigured
	}
	instResp, err := s.ListGitHubInstallations(ctx, uid)
	if err != nil {
		return GitHubRepositoriesResponse{}, err
	}
	repos := make([]GitHubRepositorySummary, 0)
	seen := make(map[int64]struct{})

	for _, inst := range instResp.Installations {
		if inst.Suspended {
			continue
		}
		token, err := s.getInstallationToken(ctx, inst.InstallationID)
		if err != nil {
			return GitHubRepositoriesResponse{}, err
		}
		for page := 1; page <= maxGitHubRepoPages; page++ {
			var pageResp struct {
				TotalCount   int `json:"total_count"`
				Repositories []struct {
					ID              int64                `json:"id"`
					Name            string               `json:"name"`
					FullName        string               `json:"full_name"`
					Private         bool                 `json:"private"`
					Description     string               `json:"description"`
					HTMLURL         string               `json:"html_url"`
					DefaultBranch   string               `json:"default_branch"`
					Archived        bool                 `json:"archived"`
					Fork            bool                 `json:"fork"`
					Language        string               `json:"language"`
					PushedAt        string               `json:"pushed_at"`
					UpdatedAt       string               `json:"updated_at"`
					StargazersCount int                  `json:"stargazers_count"`
					OpenIssuesCount int                  `json:"open_issues_count"`
					Owner           githubAccountPayload `json:"owner"`
				} `json:"repositories"`
			}
			reposURL := fmt.Sprintf("%s/installation/repositories?per_page=100&page=%d", s.githubApp.apiBaseURL, page)
			if err := s.githubApp.doJSON(ctx, http.MethodGet, reposURL, token, &pageResp); err != nil {
				return GitHubRepositoriesResponse{}, err
			}
			for _, r := range pageResp.Repositories {
				if _, dup := seen[r.ID]; dup {
					continue
				}
				seen[r.ID] = struct{}{}
				state, found, stateErr := dal4cockpit.GetGitHubRepoState(ctx, s.db, r.Owner.Login, r.Name)
				var eventState *dbo4cockpit.GitHubRepoEventState
				if stateErr == nil && found && state != nil {
					eventState = state
				}
				repos = append(repos, GitHubRepositorySummary{
					ID:              r.ID,
					Name:            r.Name,
					FullName:        r.FullName,
					Owner:           r.Owner.Login,
					OwnerType:       r.Owner.Type,
					OwnerAvatarURL:  r.Owner.AvatarURL,
					Private:         r.Private,
					Description:     r.Description,
					HTMLURL:         r.HTMLURL,
					DefaultBranch:   r.DefaultBranch,
					Archived:        r.Archived,
					Fork:            r.Fork,
					Language:        r.Language,
					PushedAt:        r.PushedAt,
					UpdatedAt:       r.UpdatedAt,
					StargazersCount: r.StargazersCount,
					OpenIssuesCount: r.OpenIssuesCount,
					InstallationID:  inst.InstallationID,
					EventState:      eventState,
				})
			}
			if len(pageResp.Repositories) < 100 {
				break
			}
		}
	}

	return GitHubRepositoriesResponse{
		Installations: instResp.Installations,
		Repositories:  repos,
	}, nil
}

// ListGitHubRepoBranches proxies branch listing for a repository via the user's linked GitHub App installation.
func (s *Service) ListGitHubRepoBranches(ctx context.Context, uid, owner, repo string, page int) (GitHubBranchesResponse, error) {
	if !validPreferenceOwner(uid) {
		return GitHubBranchesResponse{}, ErrUnauthorized
	}
	if !s.githubApp.isAppConfigured() {
		return GitHubBranchesResponse{}, ErrGitHubAppNotConfigured
	}
	ref, ok := (dbo4cockpit.SavedRepository{Host: "github.com", Org: owner, Repo: repo}).Normalize()
	if !ok {
		return GitHubBranchesResponse{}, ErrInvalidInput
	}
	if page < 1 {
		page = 1
	}

	instResp, err := s.ListGitHubInstallations(ctx, uid)
	if err != nil {
		return GitHubBranchesResponse{}, err
	}
	var targetInstallationID int64
	for _, inst := range instResp.Installations {
		if !inst.Suspended && strings.EqualFold(inst.AccountLogin, owner) {
			targetInstallationID = inst.InstallationID
			break
		}
	}
	if targetInstallationID == 0 {
		return GitHubBranchesResponse{}, ErrForbidden
	}

	token, err := s.getInstallationToken(ctx, targetInstallationID)
	if err != nil {
		return GitHubBranchesResponse{}, err
	}

	var ghBranches []struct {
		Name   string `json:"name"`
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
		Protected bool `json:"protected"`
	}
	branchesURL := fmt.Sprintf(
		"%s/repos/%s/%s/branches?per_page=%d&page=%d",
		s.githubApp.apiBaseURL,
		url.PathEscape(ref.Org),
		url.PathEscape(ref.Repo),
		githubBranchesPerPage,
		page,
	)
	if err := s.githubApp.doJSON(ctx, http.MethodGet, branchesURL, token, &ghBranches); err != nil {
		return GitHubBranchesResponse{}, err
	}
	out := make([]GitHubBranchSummary, 0, len(ghBranches))
	for _, b := range ghBranches {
		out = append(out, GitHubBranchSummary{
			Name:      b.Name,
			CommitSHA: b.Commit.SHA,
			Protected: b.Protected,
		})
	}
	return GitHubBranchesResponse{
		Owner:    owner,
		Repo:     repo,
		Page:     page,
		HasMore:  len(out) == githubBranchesPerPage,
		Branches: out,
	}, nil
}

func (s *Service) getInstallationToken(ctx context.Context, installationID int64) (string, error) {
	now := s.clock.Now().UTC()
	s.githubApp.mu.Lock()
	if cached, ok := s.githubApp.tokens[installationID]; ok && cached.expiresAt.Sub(now) > installationTokenRefreshMargin {
		s.githubApp.mu.Unlock()
		return cached.token, nil
	}
	s.githubApp.mu.Unlock()

	appJWT, err := SignGitHubAppJWT(s.githubApp.appID, s.githubApp.privateKey, now)
	if err != nil {
		return "", err
	}
	var tokenResp struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	tokenURL := fmt.Sprintf("%s/app/installations/%d/access_tokens", s.githubApp.apiBaseURL, installationID)
	if err := s.githubApp.doJSON(ctx, http.MethodPost, tokenURL, appJWT, &tokenResp); err != nil {
		return "", err
	}
	if tokenResp.Token == "" {
		return "", ErrGitHubUpstream
	}
	if tokenResp.ExpiresAt.IsZero() {
		tokenResp.ExpiresAt = now.Add(time.Hour)
	}
	s.githubApp.mu.Lock()
	s.githubApp.tokens[installationID] = cachedInstallationToken{
		token:     tokenResp.Token,
		expiresAt: tokenResp.ExpiresAt,
	}
	s.githubApp.mu.Unlock()
	return tokenResp.Token, nil
}

func (c *githubAppClient) invalidateToken(installationID int64) {
	if c == nil {
		return
	}
	c.mu.Lock()
	delete(c.tokens, installationID)
	c.mu.Unlock()
}

func (c *githubAppClient) doJSON(ctx context.Context, method, targetURL, bearerToken string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, targetURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+bearerToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", githubAPIVersion)
	req.Header.Set("User-Agent", githubAppUserAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrGitHubUpstream, err)
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxGitHubResponseBytes))
	if err != nil {
		return fmt.Errorf("%w: read body: %v", ErrGitHubUpstream, err)
	}
	if gitAppLimited(resp) {
		return fmt.Errorf("%w: %w", ErrGitHubUpstream, c.providerBackoff(resp))
	}
	if gitAppDenied(resp) {
		return fmt.Errorf("%w: %w", ErrGitHubUpstream, errAppAccess)
	}
	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%w: status %s", ErrGitHubUpstream, strconv.Itoa(resp.StatusCode))
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%w: decode response: %v", ErrGitHubUpstream, err)
	}
	return nil
}
