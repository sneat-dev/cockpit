package facade4cockpit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
)

var (
	errAppAccess   = errors.New("github app access denied")
	githubLogin    = regexp.MustCompile("^[a-zA-Z0-9-]{1,39}$")
	gitOID         = regexp.MustCompile("^[a-f0-9]{40}$")
	githubID       = regexp.MustCompile("^[1-9][0-9]{0,18}$")
	portfolioEntry = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9._-]{0,254}$")
)

type portfolioReader struct {
	app                                  *githubAppClient
	token, fullName, id, viewerID, login string
}

var ErrPortfolioRate = errors.New("portfolio rate limited")

func gitAppDenied(resp *http.Response) bool {
	return resp.StatusCode == http.StatusForbidden && resp.Header.Get("X-RateLimit-Remaining") != "0" && resp.Header.Get("Retry-After") == ""
}
func gitAppLimited(resp *http.Response) bool {
	return resp.StatusCode == http.StatusTooManyRequests || (resp.StatusCode == http.StatusForbidden && !gitAppDenied(resp))
}
func portfolioGitError(err error) error {
	if errors.Is(err, ErrPortfolioRate) {
		return ErrPortfolioRate
	}
	if errors.Is(err, ErrNotFound) || errors.Is(err, errAppAccess) {
		return ErrForbidden
	}
	return ErrGitHubUpstream
}

// Installation grants and the viewer's repository permission are independent.
// Resolve the viewer by the provider ID in the verified identity, never an input login.
func (s *Service) portfolioReader(ctx context.Context, viewerID string, ref dbo4cockpit.SavedRepository) (*portfolioReader, error) {
	ref, valid := ref.Normalize()
	if !valid || !githubID.MatchString(viewerID) {
		return nil, ErrForbidden
	}
	app := s.githubApp
	if app == nil || !app.isAppConfigured() {
		return nil, ErrGitHubAppNotConfigured
	}
	jwt, err := SignGitHubAppJWT(app.appID, app.privateKey, s.clock.Now())
	if err != nil {
		return nil, ErrGitHubAppNotConfigured
	}
	name := ref.Org + "/" + ref.Repo
	var install githubInstallationPayload
	if err = app.doJSON(ctx, http.MethodGet, app.apiBaseURL+"/repos/"+name+"/installation", jwt, &install); err != nil {
		return nil, portfolioGitError(err)
	}
	if install.ID <= 0 || install.SuspendedAt != nil {
		return nil, ErrForbidden
	}
	token, err := s.getInstallationToken(ctx, install.ID)
	if err != nil {
		return nil, err
	}
	var user struct {
		ID    int64
		Login string
	}
	if err = app.doJSON(ctx, http.MethodGet, app.apiBaseURL+"/user/"+viewerID, token, &user); err != nil {
		return nil, portfolioGitError(err)
	}
	if strconv.FormatInt(user.ID, 10) != viewerID || !githubLogin.MatchString(user.Login) {
		return nil, ErrForbidden
	}
	reader := &portfolioReader{app: app, token: token, fullName: name, viewerID: viewerID, login: user.Login}
	if _, err = reader.query(ctx, ""); err != nil {
		return nil, err
	}
	if err = reader.authorize(ctx, viewerID, user.Login); err != nil {
		return nil, err
	}
	// Only a confirmed reader can consume the installation's content budget.
	allowed, _, err := s.limiter.Allow(ctx, LimitInstallation, strconv.FormatInt(install.ID, 10))
	if err != nil {
		return nil, ErrGitHubUpstream
	}
	if !allowed {
		return nil, ErrPortfolioRate
	}
	return reader, nil
}

func (r *portfolioReader) authorize(ctx context.Context, viewerID, login string) error {
	var grant struct {
		Permission string
		User       struct{ ID int64 }
	}
	url := r.app.apiBaseURL + "/repositories/" + r.id + "/collaborators/" + login + "/permission"
	if err := r.app.doJSON(ctx, http.MethodGet, url, r.token, &grant); err != nil {
		return portfolioGitError(err)
	}
	if strconv.FormatInt(grant.User.ID, 10) != viewerID {
		return ErrForbidden
	}
	switch grant.Permission {
	case "read", "write", "admin", "triage", "maintain":
		return nil
	}
	return ErrForbidden
}

const maxPortfolioBytes = 8 << 20

// Owner and name are normalized GitHub components. Additional fields are
// constructed solely from fixed paths, integer aliases and validated Git OIDs.
func (r *portfolioReader) query(ctx context.Context, fields string) (map[string]json.RawMessage, error) {
	owner, repo, _ := strings.Cut(r.fullName, "/")
	query := fmt.Sprintf("query { repository(owner:%q,name:%q){databaseId nameWithOwner %s} }", owner, repo, fields)
	payload, _ := json.Marshal(map[string]string{"query": query})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.app.apiBaseURL+"/graphql", bytes.NewReader(payload))
	if err != nil {
		return nil, ErrGitHubUpstream
	}
	req.Header.Set("Authorization", "Bearer "+r.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", githubAppUserAgent)
	res, err := r.app.httpClient.Do(req)
	if err != nil {
		return nil, ErrGitHubUpstream
	}
	defer func() { _ = res.Body.Close() }()
	if gitAppLimited(res) {
		return nil, ErrPortfolioRate
	}
	if gitAppDenied(res) {
		return nil, ErrForbidden
	}
	if res.StatusCode != http.StatusOK {
		return nil, ErrGitHubUpstream
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxPortfolioBytes+1))
	if err != nil {
		return nil, ErrGitHubUpstream
	}
	if len(body) > maxPortfolioBytes {
		return nil, ErrPayloadTooLarge
	}
	var result struct {
		Data   struct{ Repository map[string]json.RawMessage }
		Errors []json.RawMessage
	}
	if json.Unmarshal(body, &result) != nil || len(result.Errors) > 0 {
		return nil, ErrGitHubUpstream
	}
	m := result.Data.Repository
	var name string
	id := string(m["databaseId"])
	if !githubID.MatchString(id) || (r.id != "" && r.id != id) || json.Unmarshal(m["nameWithOwner"], &name) != nil || !strings.EqualFold(name, r.fullName) {
		return nil, ErrForbidden
	}
	r.id = id
	return m, nil
}

type portfolioObject struct {
	Name, Type, OID string
	Mode, Size      int
}

var portfolioDirectories = []string{"portfolio/products/$records", "portfolio/projects/$records", "portfolio/websites/$records", "spec/ideas", "spec/ideas/archived", "spec/ideas/seeds"}

// Pin directory reads to a single default-branch commit. Read only the
// approved record paths, not a tarball of the private repository.
func (r *portfolioReader) files(ctx context.Context) (string, map[string]string, error) {
	meta, err := r.query(ctx, "defaultBranchRef{target{oid}}")
	if err != nil {
		return "", nil, err
	}
	var branch struct{ Target struct{ OID string } }
	if json.Unmarshal(meta["defaultBranchRef"], &branch) != nil || !gitOID.MatchString(branch.Target.OID) {
		return "", nil, ErrInvalidInput
	}
	rev := branch.Target.OID
	var fields strings.Builder
	dirs := append([]string{"portfolio"}, portfolioDirectories...)
	for i, dir := range dirs {
		fmt.Fprintf(&fields, " d%d:object(expression:%q){... on Tree{entries{name mode type oid size}}}", i, rev+":"+dir)
	}
	trees, err := r.query(ctx, fields.String())
	if err != nil {
		return "", nil, err
	}
	type file struct {
		path, oid string
		size      int
	}
	var files []file
	total := 0
	for i, dir := range dirs {
		var tree struct{ Entries []portfolioObject }
		if json.Unmarshal(trees[fmt.Sprintf("d%d", i)], &tree) != nil {
			return "", nil, ErrGitHubUpstream
		}
		for _, e := range tree.Entries {
			if !portfolioEntry.MatchString(e.Name) {
				continue
			}
			switch {
			case dir == "portfolio":
				if e.Name != "focus.yaml" {
					continue
				}
			case strings.HasPrefix(dir, "spec/"):
				if e.Name == "README.md" || !strings.HasSuffix(e.Name, ".md") {
					continue
				}
			default:
				if !strings.HasSuffix(e.Name, ".yaml") {
					continue
				}
			}
			if e.Type != "blob" || (e.Mode != 0100644 && e.Mode != 0100755) || !gitOID.MatchString(e.OID) {
				return "", nil, ErrInvalidInput
			}
			if len(files) >= 2000 || e.Size < 0 || e.Size > 1<<20 || total+e.Size > maxPortfolioBytes {
				return "", nil, ErrPayloadTooLarge
			}
			files = append(files, file{dir + "/" + e.Name, e.OID, e.Size})
			total += e.Size
		}
	}
	if len(files) == 0 {
		return "", nil, ErrInvalidInput
	}
	out := make(map[string]string, len(files))
	for start := 0; start < len(files); {
		fields.Reset()
		end, n := start, 0
		for end < len(files) && end-start < 100 && n+files[end].size <= 1<<20 {
			fmt.Fprintf(&fields, " f%d:object(oid:%q){... on Blob{oid isBinary isTruncated text}}", end, files[end].oid)
			n += files[end].size
			end++
		}
		blobs, err := r.query(ctx, fields.String())
		if err != nil {
			return "", nil, err
		}
		for j := start; j < end; j++ {
			var b struct {
				OID                   string
				Text                  *string
				IsBinary, IsTruncated bool
			}
			if json.Unmarshal(blobs[fmt.Sprintf("f%d", j)], &b) != nil || b.OID != files[j].oid || b.Text == nil || b.IsBinary || b.IsTruncated || len(*b.Text) != files[j].size {
				return "", nil, ErrGitHubUpstream
			}
			out[files[j].path] = *b.Text
		}
		start = end
	}
	if err := r.authorize(ctx, r.viewerID, r.login); err != nil {
		return "", nil, err
	}
	return rev, out, nil
}
