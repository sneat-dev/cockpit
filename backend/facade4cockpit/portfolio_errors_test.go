package facade4cockpit_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-dev/cockpit/backend/dal4cockpit"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
	f "github.com/sneat-dev/cockpit/backend/facade4cockpit"
)

const (
	portfolioInstall = "GET /repos/org/site/installation"
	portfolioToken   = "POST /app/installations/777/access_tokens"
	portfolioUser    = "GET /user/42"
	portfolioGrant   = "GET /repositories/81/collaborators/member/permission"
	portfolioGraph   = "POST /graphql"
)

var (
	testCommit = strings.Repeat("a", 40)
	testBlob   = strings.Repeat("b", 40)
)

// portfolioGraphQL answers the reader's four queries: access check, branch, trees, blobs.
type portfolioGraphQL struct {
	repository map[string]any // merged into every reply
	branch     any
	trees      map[string]any
	blob       map[string]any
	replyAt    map[int]any // replaces the reply to the nth query
	queries    []string
}

func (g *portfolioGraphQL) reply(req *http.Request) any {
	var body struct{ Query string }
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		return err
	}
	g.queries = append(g.queries, body.Query)
	if reply, ok := g.replyAt[len(g.queries)]; ok {
		return reply
	}
	repository := map[string]any{"databaseId": 81, "nameWithOwner": "Org/Site"}
	maps.Copy(repository, g.repository)
	switch {
	case strings.Contains(body.Query, "defaultBranchRef"):
		repository["defaultBranchRef"] = g.branch
	case strings.Contains(body.Query, "d0:"):
		for i := range 7 { // GitHub answers null for a directory that does not exist.
			repository[fmt.Sprintf("d%d", i)] = nil
		}
		maps.Copy(repository, g.trees)
	case strings.Contains(body.Query, "f0:"):
		repository["f0"], repository["f1"] = g.blob, g.blob
	}
	return map[string]any{"data": map[string]any{"repository": repository}}
}

type portfolioFixture struct {
	stub    githubStub
	graph   *portfolioGraphQL
	config  f.Config
	spaces  *portfolioSpaces
	viewer  f.ViewerInfo
	request f.PortfolioRequest
}

func treeOf(name string, size int) map[string]any {
	return map[string]any{"entries": []any{map[string]any{"name": name, "type": "blob", "oid": testBlob, "mode": 0100644, "size": size}}}
}

func newPortfolioFixture() *portfolioFixture {
	graph := &portfolioGraphQL{
		branch:  map[string]any{"target": map[string]string{"oid": testCommit}},
		trees:   map[string]any{"d0": treeOf("focus.yaml", 4)},
		blob:    map[string]any{"oid": testBlob, "text": "text"},
		replyAt: map[int]any{},
	}
	empty := ""
	return &portfolioFixture{
		graph: graph,
		stub: githubStub{
			portfolioInstall: map[string]any{"id": 777},
			portfolioToken:   map[string]any{"token": "ghs"},
			portfolioUser:    map[string]any{"id": 42, "login": "member"},
			portfolioGrant:   map[string]any{"permission": "read", "user": map[string]int{"id": 42}},
			portfolioGraph:   graph.reply,
		},
		spaces: &portfolioSpaces{fakeSpaces: &fakeSpaces{spaces: map[string][]f.SpaceSummary{
			"u1": {{SpaceID: "group", Role: "admin", SpaceType: "team"}},
		}}},
		viewer:  f.ViewerInfo{UserID: "u1", Authenticated: true, GitHubID: "42"},
		request: f.PortfolioRequest{Action: "select", SpaceID: "group", Org: "org", Repo: "site", ExpectedID: &empty},
	}
}

func (p *portfolioFixture) service(t *testing.T) (*f.Service, dal.DB) {
	svc, db, _, _ := newTestService(t, withGitHub(p.stub), func(c *f.Config) {
		c.Spaces = p.spaces
		if p.config.Spaces != nil {
			c.Spaces = p.config.Spaces
		}
		if p.config.Limiter != nil {
			c.Limiter = p.config.Limiter
		}
		if p.config.GitHubApp.AppID == "none" {
			c.GitHubApp = f.GitHubAppConfig{}
		}
	})
	return svc, db
}

// bucketLimiter refuses, or fails for, a single bucket.
type bucketLimiter struct {
	bucket f.LimitBucket
	err    error
}

func (l bucketLimiter) Allow(_ context.Context, bucket f.LimitBucket, _ string) (bool, time.Duration, error) {
	if bucket == l.bucket {
		return false, 1500 * time.Millisecond, l.err
	}
	return true, 0, nil
}

// withoutTx hides the transactional membership check of the wrapped port.
type withoutTx struct{ f.Spaces }

func TestPortfolioSelectErrors(t *testing.T) {
	t.Parallel()
	big := strings.Repeat(" ", 8<<20+1)
	for name, tc := range map[string]struct {
		mutate func(*portfolioFixture)
		want   error
	}{
		"valid":                    {},
		"signed out":               {func(p *portfolioFixture) { p.viewer.Authenticated = false }, f.ErrUnauthorized},
		"unknown action":           {func(p *portfolioFixture) { p.request.Action = "drop" }, f.ErrInvalidInput},
		"no expected ID":           {func(p *portfolioFixture) { p.request.ExpectedID = nil }, f.ErrInvalidInput},
		"invalid space":            {func(p *portfolioFixture) { p.request.SpaceID = "a/b" }, f.ErrInvalidSpace},
		"membership failure":       {func(p *portfolioFixture) { p.spaces.spaceMemberErr = errInjected }, errInjected},
		"invalid repository":       {func(p *portfolioFixture) { p.request.Repo = ".." }, f.ErrInvalidInput},
		"app not configured":       {func(p *portfolioFixture) { p.config.GitHubApp.AppID = "none" }, f.ErrGitHubAppNotConfigured},
		"limiter failure":          {func(p *portfolioFixture) { p.config.Limiter = bucketLimiter{f.LimitSetup, errInjected} }, f.ErrGitHubUpstream},
		"content budget spent":     {func(p *portfolioFixture) { p.config.Limiter = bucketLimiter{f.LimitInstallation, nil} }, f.ErrPortfolioRate},
		"suspended installation":   {func(p *portfolioFixture) { p.stub[portfolioInstall] = `{"id":777,"suspended_at":"2026-01-01"}` }, f.ErrForbidden},
		"no installation":          {func(p *portfolioFixture) { p.stub[portfolioInstall] = `{}` }, f.ErrForbidden},
		"token failure":            {func(p *portfolioFixture) { p.stub[portfolioToken] = 500 }, f.ErrGitHubUpstream},
		"user lookup failure":      {func(p *portfolioFixture) { p.stub[portfolioUser] = 500 }, f.ErrGitHubUpstream},
		"user mismatch":            {func(p *portfolioFixture) { p.stub[portfolioUser] = `{"id":43,"login":"member"}` }, f.ErrForbidden},
		"user login unsafe":        {func(p *portfolioFixture) { p.stub[portfolioUser] = `{"id":42,"login":"a/b"}` }, f.ErrForbidden},
		"grant for another user":   {func(p *portfolioFixture) { p.stub[portfolioGrant] = `{"permission":"read","user":{"id":43}}` }, f.ErrForbidden},
		"no permission":            {func(p *portfolioFixture) { p.stub[portfolioGrant] = `{"permission":"none","user":{"id":42}}` }, f.ErrForbidden},
		"graph connection":         {func(p *portfolioFixture) { p.graph.replyAt[1] = errInjected }, f.ErrGitHubUpstream},
		"graph body":               {func(p *portfolioFixture) { p.graph.replyAt[1] = failingReader{} }, f.ErrGitHubUpstream},
		"graph oversized":          {func(p *portfolioFixture) { p.graph.replyAt[1] = big }, f.ErrPayloadTooLarge},
		"graph errors":             {func(p *portfolioFixture) { p.graph.replyAt[1] = `{"errors":[{}]}` }, f.ErrGitHubUpstream},
		"another repository":       {func(p *portfolioFixture) { p.graph.repository = map[string]any{"nameWithOwner": "org/other"} }, f.ErrForbidden},
		"branch query failure":     {func(p *portfolioFixture) { p.graph.replyAt[2] = 500 }, f.ErrGitHubUpstream},
		"empty repository":         {func(p *portfolioFixture) { p.graph.branch = nil }, f.ErrInvalidInput},
		"tree query failure":       {func(p *portfolioFixture) { p.graph.replyAt[3] = 500 }, f.ErrGitHubUpstream},
		"malformed tree":           {func(p *portfolioFixture) { p.graph.trees["d1"] = "text" }, f.ErrGitHubUpstream},
		"no files":                 {func(p *portfolioFixture) { p.graph.trees["d0"] = treeOf("other.yaml", 4) }, f.ErrInvalidInput},
		"blob query failure":       {func(p *portfolioFixture) { p.graph.replyAt[4] = 500 }, f.ErrGitHubUpstream},
		"truncated blob":           {func(p *portfolioFixture) { p.graph.blob["isTruncated"] = true }, f.ErrGitHubUpstream},
		"blob size mismatch":       {func(p *portfolioFixture) { p.graph.blob["text"] = "longer" }, f.ErrGitHubUpstream},
		"access revoked at finish": {func(p *portfolioFixture) { revokeAfterFirstGrant(p.stub) }, f.ErrForbidden},
		"personal with expected ID": {func(p *portfolioFixture) {
			id := "81"
			p.request.SpaceID, p.request.ExpectedID = "", &id
		}, f.ErrInvalidInput},
		"personal space failure": {func(p *portfolioFixture) {
			p.request.SpaceID, p.spaces.ensureErr = "", errInjected
		}, f.ErrPersonalSpaceUnavailable},
		"port without transactions": {func(p *portfolioFixture) { p.config.Spaces = withoutTx{p.spaces} }, f.ErrNotConfigured},
		"membership failure in transaction": {func(p *portfolioFixture) {
			calls := 0
			p.spaces.spaceMemberFn = func(context.Context, string, string) (f.SpaceMemberInfo, error) {
				if calls++; calls > 1 {
					return f.SpaceMemberInfo{}, errInjected
				}
				return f.SpaceMemberInfo{Role: "admin", SpaceType: "team"}, nil
			}
		}, errInjected},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fixture := newPortfolioFixture()
			if tc.mutate != nil {
				tc.mutate(fixture)
			}
			svc, db := fixture.service(t)
			got, err := svc.Portfolio(t.Context(), fixture.viewer, fixture.request)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			_, saved, dbErr := dal4cockpit.GetSpaceModule(t.Context(), db, "group")
			if dbErr != nil || saved != (tc.want == nil) || (len(got.Files) > 0) != (tc.want == nil) {
				t.Fatalf("saved=%v files=%v err=%v", saved, got.Files, dbErr)
			}
		})
	}
}

func revokeAfterFirstGrant(stub githubStub) {
	granted, calls := stub[portfolioGrant], 0
	stub[portfolioGrant] = func(*http.Request) any {
		if calls++; calls > 1 {
			return http.StatusNotFound
		}
		return granted
	}
}

func TestPortfolioReadsOnlyRecordFiles(t *testing.T) {
	t.Parallel()
	fixture := newPortfolioFixture()
	entries := func(names ...string) map[string]any {
		var all []any
		for _, name := range names {
			all = append(all, treeOf(name, 4)["entries"].([]any)...)
		}
		return map[string]any{"entries": all}
	}
	fixture.graph.trees = map[string]any{
		"d0": entries("other.yaml"),
		"d1": entries("product.yaml", "notes.txt", "-unsafe name.yaml"),
		"d4": entries("idea.md", "README.md", "idea.yaml"),
	}
	svc, _ := fixture.service(t)
	got, err := svc.Portfolio(t.Context(), fixture.viewer, fixture.request)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Files) != 2 || got.Files["portfolio/products/$records/product.yaml"] != "text" || got.Files["spec/ideas/idea.md"] != "text" {
		t.Fatalf("unexpected files: %v", got.Files)
	}
}

func seedPortfolio(t *testing.T, db dal.DB, source *dbo4cockpit.PortfolioRepository) {
	t.Helper()
	mod := dbo4cockpit.DefaultSpaceModule("team", time.Now())
	mod.Portfolio = source
	if err := db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return dal4cockpit.SetSpaceModule(ctx, tx, "group", mod)
	}); err != nil {
		t.Fatal(err)
	}
}

func TestPortfolioOpenProblems(t *testing.T) {
	t.Parallel()
	open := f.PortfolioRequest{Action: "open", SpaceID: "group"}
	for name, tc := range map[string]struct {
		source  dbo4cockpit.PortfolioRepository
		mutate  func(*portfolioFixture)
		problem string
		want    error
	}{
		"complete":            {source: dbo4cockpit.PortfolioRepository{Org: "org", Repo: "site", RepositoryID: "81"}},
		"repository replaced": {source: dbo4cockpit.PortfolioRepository{Org: "org", Repo: "site", RepositoryID: "80"}, problem: "unavailable"},
		"access lost during read": {
			source: dbo4cockpit.PortfolioRepository{Org: "org", Repo: "site", RepositoryID: "81"},
			mutate: func(p *portfolioFixture) {
				calls := 0
				p.spaces.spaceMemberFn = func(context.Context, string, string) (f.SpaceMemberInfo, error) {
					if calls++; calls > 1 {
						return f.SpaceMemberInfo{}, nil
					}
					return f.SpaceMemberInfo{Role: "spectator", SpaceType: "team"}, nil
				}
			},
			want: f.ErrForbidden,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fixture := newPortfolioFixture()
			if tc.mutate != nil {
				tc.mutate(fixture)
			}
			svc, db := fixture.service(t)
			seedPortfolio(t, db, &tc.source)
			got, err := svc.Portfolio(t.Context(), fixture.viewer, open)
			if !errors.Is(err, tc.want) || got.Problem != tc.problem {
				t.Fatalf("got %+v, %v; want problem %q, %v", got, err, tc.problem, tc.want)
			}
			if complete := tc.problem == "" && tc.want == nil; complete != (len(got.Files) == 1) {
				t.Fatalf("unexpected files: %v", got.Files)
			}
		})
	}
}

func TestPortfolioForgetWithoutSourceWritesNothing(t *testing.T) {
	t.Parallel()
	fixture := newPortfolioFixture()
	svc, db := fixture.service(t)
	request := f.PortfolioRequest{Action: "forget", SpaceID: "group", ExpectedID: new(string)}
	if _, err := svc.Portfolio(t.Context(), fixture.viewer, request); err != nil {
		t.Fatal(err)
	}
	if _, found, err := dal4cockpit.GetSpaceModule(t.Context(), db, "group"); err != nil || found {
		t.Fatalf("forgetting nothing created a module: found=%v err=%v", found, err)
	}
}

func TestPortfolioStorageFaults(t *testing.T) {
	t.Parallel()
	for name, request := range map[string]f.PortfolioRequest{
		"open":   {Action: "open", SpaceID: "group"},
		"select": newPortfolioFixture().request,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run := func(svc *f.Service, _ *fakeClock) error {
				_, err := svc.Portfolio(t.Context(), newPortfolioFixture().viewer, request)
				return err
			}
			sweepStorageFaults(t, nil, run, withGitHub(newPortfolioFixture().stub), func(c *f.Config) { c.Spaces = newPortfolioFixture().spaces })
		})
	}
}
