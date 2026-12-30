package facade4cockpit

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-dev/cockpit/backend/dal4cockpit"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
)

const (
	defaultGitHubOAuthBaseURL = "https://github.com"
	githubPageSize            = 100
)

// githubPage is one page of either installations or repositories.
type githubPage struct {
	Installations []githubInstallationPayload `json:"installations"`
	Repositories  []githubRepositoryPayload   `json:"repositories"`
}

type githubRepositoryPayload struct {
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
}

// eachPage reads the pages of a GitHub list until yield returns false.
func (c *githubAppClient) eachPage(ctx context.Context, path, token string, yield func(githubPage) bool) error {
	for page := 1; page <= maxGitHubRepoPages; page++ {
		var data githubPage
		pageURL := fmt.Sprintf("%s%s?per_page=%d&page=%d", c.apiBaseURL, path, githubPageSize, page)
		if err := c.doJSON(ctx, http.MethodGet, pageURL, token, &data); err != nil {
			return err
		}
		if !yield(data) || len(data.Installations)+len(data.Repositories) < githubPageSize {
			break
		}
	}
	return nil
}

func (c *githubAppClient) isOAuthConfigured() bool {
	return c.linksEnabled && c.isAppConfigured() && c.oauthClientID != "" && c.oauthClientSecret != ""
}

// exchangeUserCode swaps the code GitHub gave the user's browser for a token
// that acts as that user. The caller uses it at once and never stores it.
func (c *githubAppClient) exchangeUserCode(ctx context.Context, code string) (string, error) {
	form := url.Values{"client_id": {c.oauthClientID}, "client_secret": {c.oauthClientSecret}, "code": {code}}
	resp, body, err := c.send(ctx, http.MethodPost, c.oauthBaseURL+"/login/oauth/access_token", "", strings.NewReader(form.Encode()),
		map[string]string{"Accept": "application/json", "Content-Type": "application/x-www-form-urlencoded"}, maxGitHubResponseBytes)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%w: OAuth status %d", ErrGitHubUpstream, resp.StatusCode)
	}
	var reply struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err = json.Unmarshal(body, &reply); err != nil {
		return "", fmt.Errorf("%w: decode OAuth response: %v", ErrGitHubUpstream, err)
	}
	// GitHub reports a refused exchange with status 200.
	if reply.Error == "bad_verification_code" {
		return "", ErrGitHubCodeRejected
	}
	if reply.Error != "" || reply.AccessToken == "" {
		return "", fmt.Errorf("%w: OAuth exchange refused: %s", ErrGitHubUpstream, reply.Error)
	}
	return reply.AccessToken, nil
}

// userAccess asks GitHub, as the user, whether they can see the installation and
// which of its repositories they may read.
func (c *githubAppClient) userAccess(
	ctx context.Context, code string, installationID int64,
) (install githubInstallationPayload, access dbo4cockpit.GitHubInstallationAccess, err error) {
	token, err := c.exchangeUserCode(ctx, code)
	if err != nil {
		return install, access, err
	}
	var user githubAccountPayload
	if err = c.doJSON(ctx, http.MethodGet, c.apiBaseURL+"/user", token, &user); err != nil {
		return install, access, err
	}
	if user.ID <= 0 {
		return install, access, ErrGitHubUpstream
	}
	if err = c.eachPage(ctx, "/user/installations", token, func(page githubPage) bool {
		i := slices.IndexFunc(page.Installations, func(it githubInstallationPayload) bool { return it.ID == installationID })
		if i >= 0 {
			install = page.Installations[i]
		}
		return i < 0
	}); err != nil {
		return install, access, err
	}
	if install.ID != installationID {
		return install, access, ErrForbidden
	}
	access = dbo4cockpit.GitHubInstallationAccess{GitHubUserID: user.ID, OwnsAccount: install.Account.ID == user.ID}
	if access.OwnsAccount || install.SuspendedAt != nil {
		return install, access, nil // GitHub refuses to list the repositories of a suspended installation.
	}
	err = c.eachPage(ctx, fmt.Sprintf("/user/installations/%d/repositories", installationID), token, func(page githubPage) bool {
		for _, repo := range page.Repositories {
			access.RepositoryIDs = append(access.RepositoryIDs, repo.ID)
		}
		return true
	})
	return install, access, err
}

// LinkGitHubInstallation links an installation to uid. The code comes from the
// user's GitHub sign-in and proves that they can see the installation: its ID
// alone is not a secret, so anyone could send someone else's.
func (s *Service) LinkGitHubInstallation(
	ctx context.Context, uid string, installationID int64, code string,
) (saved dbo4cockpit.GitHubInstallation, err error) {
	if !validPreferenceOwner(uid) {
		return saved, ErrUnauthorized
	}
	code = strings.TrimSpace(code)
	if installationID <= 0 || code == "" {
		return saved, ErrInvalidInput
	}
	if !s.githubApp.isOAuthConfigured() {
		return saved, ErrGitHubAppNotConfigured
	}
	install, access, err := s.githubApp.userAccess(ctx, code, installationID)
	if err != nil {
		return saved, err
	}
	now := s.clock.Now().UTC()
	access.VerifiedAt = now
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
			AccountLogin:        install.Account.Login,
			AccountID:           install.Account.ID,
			AccountType:         install.Account.Type,
			AccountAvatarURL:    install.Account.AvatarURL,
			RepositorySelection: install.RepositorySelection,
			Suspended:           install.SuspendedAt != nil,
			LinkedUserIDs:       linked,
			UpdatedAt:           now,
		}
		if !slices.Contains(userInsts.InstallationIDs, installationID) {
			userInsts.InstallationIDs = append(userInsts.InstallationIDs, installationID)
		}
		userInsts.SetAccess(installationID, access)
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

// userInstallations returns the installations that uid proved to have access to,
// with that access, and the IDs of the others: those linked before a proof was
// required and, while links are off, all of them. Every read of a linked
// installation starts here.
func (s *Service) userInstallations(ctx context.Context, uid string) (
	verified []dbo4cockpit.GitHubInstallation, access map[int64]dbo4cockpit.GitHubInstallationAccess, unverified []int64, err error,
) {
	userInsts, err := dal4cockpit.GetUserGitHubInstallations(ctx, s.db, uid)
	if err != nil {
		return nil, nil, nil, err
	}
	verified = make([]dbo4cockpit.GitHubInstallation, 0, len(userInsts.InstallationIDs))
	access = make(map[int64]dbo4cockpit.GitHubInstallationAccess, len(userInsts.InstallationIDs))
	for _, id := range userInsts.InstallationIDs {
		inst, found, err := dal4cockpit.GetGitHubInstallation(ctx, s.db, id)
		if err != nil {
			return nil, nil, nil, err
		}
		if !found {
			continue
		}
		granted, ok := userInsts.GetAccess(id)
		if !ok || !s.githubApp.linksEnabled {
			unverified = append(unverified, id)
			continue
		}
		// Omit other users' IDs from the returned summary.
		sanitized := *inst
		sanitized.LinkedUserIDs = nil
		verified = append(verified, sanitized)
		access[id] = granted
	}
	return verified, access, unverified, nil
}

// authorizeRepository refuses a private repository that the installation covers
// but the user may not read, the same way as one that does not exist.
func (s *Service) authorizeRepository(
	ctx context.Context, access dbo4cockpit.GitHubInstallationAccess, token string, ref dbo4cockpit.SavedRepository,
) error {
	var repo githubRepositoryPayload
	repoURL := fmt.Sprintf("%s/repos/%s/%s", s.githubApp.apiBaseURL, url.PathEscape(ref.Org), url.PathEscape(ref.Repo))
	if err := s.githubApp.doJSON(ctx, http.MethodGet, repoURL, token, &repo); err != nil {
		return err
	}
	if repo.ID <= 0 || !access.CanRead(repo.ID, repo.Private) {
		return ErrNotFound
	}
	return nil
}
