package facade4cockpit_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-dev/cockpit/backend/dal4cockpit"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
	f "github.com/sneat-dev/cockpit/backend/facade4cockpit"
)

type portfolioSpaces struct {
	*fakeSpaces
	demoted bool
}

func (p *portfolioSpaces) PortfolioMemberTx(ctx context.Context, _ dal.ReadwriteTransaction, uid, sid string) (f.SpaceMemberInfo, error) {
	if p.demoted {
		return f.SpaceMemberInfo{}, nil
	}
	return p.SpaceMember(ctx, uid, sid)
}

func TestPortfolioSpace(t *testing.T) {
	_, _, key := generateTestRSAKeys(t)
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	ctx := t.Context()
	spaces := &portfolioSpaces{fakeSpaces: &fakeSpaces{spaces: map[string][]f.SpaceSummary{
		"admin":  {{SpaceID: "group", Role: "admin", SpaceType: "team"}},
		"reader": {{SpaceID: "group", Role: "spectator", SpaceType: "team"}},
	}}}
	var denied, oversize, replace, broken, symlink atomic.Bool
	var failure atomic.Int32
	var resetAt atomic.Int64
	var graph atomic.Bool
	var installations, lookups atomic.Int32
	rev := strings.Repeat("a", 40)
	blob := strings.Repeat("b", 40)
	text := "items: []"
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		respond := func(v any) { _ = json.NewEncoder(w).Encode(v) }
		if code := failure.Load(); code != 0 && ((graph.Load() && r.URL.Path == "/graphql") || (!graph.Load() && r.URL.Path == "/repos/org/site/installation")) {
			if code == 430 {
				w.Header().Set("Retry-After", "180")
				code = 403
			}
			if code == 431 {
				w.Header().Set("X-RateLimit-Remaining", "0")
				w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(resetAt.Load(), 10))
				code = 403
			}
			w.WriteHeader(int(code))
			return
		}
		switch r.URL.Path {
		case "/repos/org/site/installation":
			installations.Add(1)
			if broken.Load() {
				w.WriteHeader(503)
				return
			}
			respond(map[string]any{"id": 777})
		case "/app/installations/777/access_tokens":
			respond(map[string]any{"token": "fixture", "expires_at": time.Now().Add(time.Hour)})
		case "/user/42", "/user/43", "/user/44", "/user/81":
			lookups.Add(1)
			id, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/user/"))
			respond(map[string]any{"id": id, "login": "member"})
		case "/repositories/81/collaborators/member/permission":
			if denied.Load() {
				w.WriteHeader(404)
				return
			}
			respond(map[string]any{"permission": "read", "user": map[string]int{"id": 42}})
		case "/graphql":
			var q struct{ Query string }
			if json.NewDecoder(r.Body).Decode(&q) != nil {
				w.WriteHeader(400)
				return
			}
			m := map[string]any{"databaseId": 81, "nameWithOwner": "org/site"}
			if replace.Load() {
				m["databaseId"] = 82
			}
			switch {
			case strings.Contains(q.Query, "defaultBranchRef"):
				m["defaultBranchRef"] = map[string]any{"target": map[string]string{"oid": rev}}
			case strings.Contains(q.Query, "d0:"):
				if !strings.Contains(q.Query, rev+":portfolio") {
					t.Error("not pinned")
				}
				n := len(text)
				if oversize.Load() {
					n = 1 << 21
				}
				m["d0"] = map[string]any{"entries": []any{map[string]any{"name": "focus.yaml", "type": "blob", "oid": blob, "mode": map[bool]int{true: 0120000, false: 33188}[symlink.Load()], "size": n}, map[string]any{"name": "notes.txt"}}}
				for _, k := range []string{"d1", "d2", "d3", "d4", "d5", "d6"} {
					m[k] = nil
				}
			case strings.Contains(q.Query, "f0:"):
				m["f0"] = map[string]any{"oid": blob, "text": text}
			}
			respond(map[string]any{"data": map[string]any{"repository": m}})
		default:
			w.WriteHeader(404)
		}
	}))
	defer mock.Close()
	clock := &stepClock{now: time.Now()}
	svc, err := f.NewService(f.Config{Clock: clock, DB: db, Pepper: make([]byte, 32), Spaces: spaces, GitHubApp: f.GitHubAppConfig{PrivateKeyPEM: key, APIBaseURL: mock.URL, HTTPClient: mock.Client()}})
	if err != nil {
		t.Fatal(err)
	}
	mod := dbo4cockpit.DefaultSpaceModule("team", time.Now())
	mod.RequireShareConfirmation = true
	if err = db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return dal4cockpit.SetSpaceModule(ctx, tx, "group", mod)
	}); err != nil {
		t.Fatal(err)
	}
	admin := f.ViewerInfo{UserID: "admin", Authenticated: true, GitHubID: "42"}
	reader := admin
	reader.UserID = "reader"
	blank, id := "", "81"
	set := f.PortfolioRequest{Action: "select", SpaceID: "group", Org: "Org", Repo: "Site", ExpectedID: &blank}
	open := f.PortfolioRequest{Action: "open", SpaceID: "group"}
	forget := f.PortfolioRequest{Action: "forget", SpaceID: "group", ExpectedID: &id}
	check := func(v f.ViewerInfo, req f.PortfolioRequest, want error) f.PortfolioSnapshot {
		t.Helper()
		clock.now = clock.now.Add(61 * time.Second)
		got, err := svc.Portfolio(ctx, v, req)
		if !errors.Is(err, want) || (err != nil && got.Files != nil) {
			t.Fatalf("%v %v, want %v", req, err, want)
		}
		return got
	}
	unlinked := admin
	unlinked.GitHubID = ""
	check(unlinked, set, f.ErrForbidden)
	check(reader, set, f.ErrForbidden)
	for _, useGraph := range []bool{false, true} {
		graph.Store(useGraph)
		for status, want := range map[int32]error{401: f.ErrGitHubUpstream, 403: f.ErrForbidden, 429: f.ErrPortfolioRate, 430: f.ErrPortfolioRate, 431: f.ErrPortfolioRate} {
			failure.Store(status)
			check(admin, set, want)
		}
		failure.Store(0)
	}
	checkRevoked := func(req f.PortfolioRequest) {
		t.Helper()
		info, err := spaces.SpaceMember(ctx, admin.UserID, set.SpaceID)
		if err != nil {
			t.Fatal(err)
		}
		calls := 0
		spaces.spaceMemberFn = func(context.Context, string, string) (f.SpaceMemberInfo, error) {
			calls++
			if calls == 1 {
				return info, nil
			}
			return f.SpaceMemberInfo{}, nil
		}
		failure.Store(429)
		check(admin, req, f.ErrForbidden)
		if calls != 2 {
			t.Fatalf("expected access recheck, got %d checks", calls)
		}
		failure.Store(0)
		spaces.spaceMemberFn = nil
	}
	checkRevoked(set)
	failure.Store(431)
	for delta, expected := range map[int64]int64{100: 101, 7200: 3600} {
		clock.now = clock.now.Add(61 * time.Second)
		resetAt.Store(clock.now.Unix() + delta)
		_, err := svc.Portfolio(ctx, admin, set)
		var backoff *f.PortfolioBackoff
		if !errors.As(err, &backoff) || backoff.Seconds != expected {
			t.Fatalf("expected backoff %d, got %+v", expected, backoff)
		}
	}
	failure.Store(0)
	denied.Store(true)
	beforeLookups := lookups.Load()
	clock.now = clock.now.Add(61 * time.Second)
	for _, githubID := range []string{"42", "43", "44"} {
		v := admin
		v.GitHubID = githubID
		req := set
		if githubID != "42" {
			v.UserID = "guest" + githubID
			req.SpaceID = ""
		}
		for range 2 {
			if _, err := svc.Portfolio(ctx, v, req); !errors.Is(err, f.ErrForbidden) {
				t.Fatal(err)
			}
		}
		before := installations.Load()
		if _, err := svc.Portfolio(ctx, v, req); !errors.Is(err, f.ErrPortfolioRate) || installations.Load() != before {
			t.Fatal("viewer cap did not stop setup before GitHub", err)
		}
	}
	// A different viewer and Personal Space still share the installation's setup cap.
	other := f.ViewerInfo{UserID: "other", Authenticated: true, GitHubID: "81"}
	another := set
	another.SpaceID = ""
	if _, err := svc.Portfolio(ctx, other, another); !errors.Is(err, f.ErrPortfolioRate) {
		t.Fatal(err)
	}
	if lookups.Load() != beforeLookups+6 {
		t.Fatal("unexpected installation-scoped calls")
	}
	denied.Store(false)
	spaces.demoted = true
	check(admin, set, f.ErrForbidden)
	spaces.demoted = false
	if got := check(admin, set, nil); got.Revision != rev || len(got.Files) != 1 {
		t.Fatal(got)
	}
	checkRevoked(open)
	beforeInstallations := installations.Load()
	check(other, open, f.ErrForbidden)
	if installations.Load() != beforeInstallations {
		t.Fatal("nonmember reached GitHub")
	}
	check(admin, set, f.ErrPortfolioChanged)
	if got := check(reader, open, nil); got.Files["portfolio/focus.yaml"] != text {
		t.Fatal(got)
	}
	check(reader, forget, f.ErrForbidden)
	denied.Store(true)
	if got := check(reader, open, nil); got.Problem == "" || len(got.Files) > 0 {
		t.Fatal(got)
	}
	denied.Store(false)
	broken.Store(true)
	if got := check(admin, open, nil); got.Problem != "upstream" || got.Files != nil {
		t.Fatal(got)
	}
	broken.Store(false)
	symlink.Store(true)
	if got := check(admin, open, nil); got.Problem != "invalid" || got.Files != nil {
		t.Fatal(got)
	}
	symlink.Store(false)
	oversize.Store(true)
	if got := check(admin, open, nil); got.Problem != "limit" || len(got.Files) > 0 {
		t.Fatal(got)
	}
	oversize.Store(false)
	replace.Store(true)
	if got := check(admin, open, nil); got.Problem == "" || len(got.Files) > 0 {
		t.Fatal(got)
	}
	replace.Store(false)
	for _, first := range []f.SpaceSummary{
		{SpaceID: "newteam", Role: "admin", SpaceType: "team"},
		{SpaceID: "newcompany", Role: "admin", SpaceType: "company"},
	} {
		spaces.spaces["admin"] = append(spaces.spaces["admin"], first)
		fresh := set
		fresh.SpaceID = first.SpaceID
		check(admin, f.PortfolioRequest{Action: "open", SpaceID: first.SpaceID}, nil)
		denied.Store(true)
		check(admin, fresh, f.ErrForbidden)
		if _, found, err := dal4cockpit.GetSpaceModule(ctx, db, first.SpaceID); err != nil || found {
			t.Fatal("premature first-use settings", first.SpaceID, err)
		}
		denied.Store(false)
		check(admin, fresh, nil)
		initial, found, err := dal4cockpit.GetSpaceModule(ctx, db, first.SpaceID)
		if err != nil || !found || initial.Portfolio == nil || initial.Portfolio.RepositoryID != id ||
			initial.RequireShareConfirmation != (first.SpaceType == "company") || initial.RequestedLevel != "repositories" ||
			initial.SnapshotHistoryDays != 30 || initial.UpdatedAt.IsZero() {
			t.Fatal("first-use settings", first.SpaceID, initial, err)
		}
	}
	// Two connected Spaces on the same installation can each serve seven
	// opens in a burst without drawing on the setup budget. Exercise the
	// service directly, independently of the per-viewer HTTP allowance.
	clock.now = clock.now.Add(61 * time.Second)
	for range 7 {
		for _, sid := range []string{"newteam", "newcompany"} {
			got, err := svc.Portfolio(ctx, admin, f.PortfolioRequest{Action: "open", SpaceID: sid})
			if err != nil || len(got.Files) != 1 {
				t.Fatal("shared open", sid, err, got.Problem)
			}
		}
	}
	personal := set
	personal.SpaceID = ""
	p := check(admin, personal, nil)
	if p.SpaceID != "personal_admin" {
		t.Fatal(p)
	}
	check(reader, f.PortfolioRequest{Action: "open", SpaceID: p.SpaceID}, f.ErrForbidden)
	denied.Store(true)
	check(admin, forget, nil)
	if got := check(reader, open, nil); got.Source != nil {
		t.Fatal(got)
	}
	saved, _, err := dal4cockpit.GetSpaceModule(ctx, db, "group")
	if err != nil || !saved.RequireShareConfirmation || saved.Portfolio != nil {
		t.Fatal(saved, err)
	}
}
