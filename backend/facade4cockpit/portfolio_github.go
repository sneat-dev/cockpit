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
	"time"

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

// ErrPortfolioRate marks a budget refusal before returning any content.
var ErrPortfolioRate = errors.New("portfolio rate limited")

// PortfolioBackoff preserves a provider retry interval without forwarding provider data.
type PortfolioBackoff struct{ Seconds int64 }

func (e *PortfolioBackoff) Error() string { return ErrPortfolioRate.Error() }
func (e *PortfolioBackoff) Unwrap() error { return ErrPortfolioRate }

func providerBackoff(res *http.Response) error {
	wait, _ := strconv.ParseInt(res.Header.Get("Retry-After"), 10, 64)
	reset, _ := strconv.ParseInt(res.Header.Get("X-RateLimit-Reset"), 10, 64)
	if res.Header.Get("X-RateLimit-Remaining") == "0" && reset > time.Now().Unix() {
		wait = max(wait, reset-time.Now().Unix()+1)
	}
	if wait <= 0 {
		wait = 60
	}
	return &PortfolioBackoff{Seconds: wait}
}
func (s *Service) portfolioQuota(ctx context.Context, bucket LimitBucket, key string) error {
	ok, delay, err := s.limiter.Allow(ctx, bucket, key)
	if err != nil {
		return ErrGitHubUpstream
	}
	if !ok {
		return &PortfolioBackoff{Seconds: max(1, int64((delay+time.Second-1)/time.Second))}
	}
	return nil
}

func gitAppDenied(resp *http.Response) bool {
	return resp.StatusCode == http.StatusForbidden && resp.Header.Get("X-RateLimit-Remaining") != "0" && resp.Header.Get("Retry-After") == ""
}
func gitAppLimited(resp *http.Response) bool {
	return resp.StatusCode == http.StatusTooManyRequests || (resp.StatusCode == http.StatusForbidden && !gitAppDenied(resp))
}
func portfolioGitError(err error) error {
	if errors.Is(err, ErrPortfolioRate) {
		return err
	}
	if errors.Is(err, ErrNotFound) || errors.Is(err, errAppAccess) {
		return ErrForbidden
	}
	return ErrGitHubUpstream
}

// Installation grants and the viewer's repository permission are independent.
// Resolve the viewer by the provider ID in the verified identity, never an input login.
func (s *Service) portfolioReader(ctx context.Context, viewerID string, ref dbo4cockpit.SavedRepository, sid string, selecting bool) (*portfolioReader, error) {
	ref, valid := ref.Normalize()
	if !valid || !githubID.MatchString(viewerID) {
		return nil, ErrForbidden
	}
	app := s.githubApp
	if app == nil || !app.isAppConfigured() {
		return nil, ErrGitHubAppNotConfigured
	}
	// Bound new connections before any provider request, separately from
	// opening an already approved source. These limits are per service instance.
	if sid == "" {
		sid = "personal:" + viewerID
	}
	if selecting {
		if err := s.portfolioQuota(ctx, LimitPortfolio, "select:"+sid+":"+viewerID); err != nil {
			return nil, err
		}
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
	// Keep setup requests separate from the read budget of another Space.
	key := fmt.Sprintf("lookup:%t:%d:%s", selecting, install.ID, sid)
	if err := s.portfolioQuota(ctx, LimitPortfolio, key); err != nil {
		return nil, err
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
	if err := s.portfolioQuota(ctx, LimitInstallation, strconv.FormatInt(install.ID, 10)); err != nil {
		return nil, err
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
		return nil, providerBackoff(res)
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
