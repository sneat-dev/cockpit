package api4cockpit_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/sneat-dev/cockpit/backend/const4cockpit"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
)

func TestAccountSavedRepositories(t *testing.T) {
	e := newTestEnv(t)
	path := const4cockpit.PathSavedRepositories
	ref := dbo4cockpit.SavedRepository{Host: "github.com", Org: "sneat-dev", Repo: "cockpit"}
	mixed := `{"host":" GitHub.com","org":"Sneat-Dev ","repo":"COCKPIT"}`
	query := "?host=github.com&org=SNEAT-DEV&repo=cockpit"
	request := func(method, user, suffix, body string, want int) dbo4cockpit.SavedRepositories {
		t.Helper()
		resp, data := e.doRaw(t, method, path+suffix, strings.NewReader(body), map[string]string{"X-Test-User": user})
		if resp.StatusCode != want || resp.Header.Get("Cache-Control") != "private, no-store" {
			t.Fatalf("%s %s: status=%d body=%s", method, suffix, resp.StatusCode, data)
		}
		var list dbo4cockpit.SavedRepositories
		if want == http.StatusOK {
			if err := json.Unmarshal(data, &list); err != nil || list.Repositories == nil {
				t.Fatalf("invalid response: %s (%v)", data, err)
			}
		}
		return list
	}
	for _, m := range []string{"GET", "PUT", "DELETE"} {
		request(m, "", "", "", 401)
	}
	request("PATCH", "alice", "", "", 405)
	for _, body := range []string{`{"host":"github.com","org":"a","repo":"../x"}`, `{"host":"gitlab.com","org":"a","repo":"x"}`, `{"host":"github.com","org":"a","repo":"x","uid":"bob"}`, mixed + "{}"} {
		request("PUT", "alice", "", body, 400)
	}
	request("PUT", "alice", "", strings.Repeat("x", 513), 413)
	request("DELETE", "alice", query+"&uid=bob", "", 400)
	request("DELETE", "alice", query+"&org=bob", "", 400)
	for range 2 {
		list := request("PUT", "alice", "", mixed, 200)
		if list.Version != 1 || len(list.Repositories) != 1 || list.Repositories[0] != ref {
			t.Fatalf("non-idempotent canonical add: %+v", list)
		}
	}
	request("PUT", "alice", "", `{"host":"github.com","org":"dal-go","repo":"dalgo"}`, 200)
	if list := request("GET", "bob", "", "", 200); list.Version != 0 || len(list.Repositories) != 0 {
		t.Fatal(list)
	}
	for range 2 {
		list := request("DELETE", "alice", query, "", 200)
		if list.Version != 3 || len(list.Repositories) != 1 || list.Repositories[0].Repo != "dalgo" {
			t.Fatalf("non-idempotent remove: %+v", list)
		}
	}
}

func TestAccountSavedRepositoryLimit(t *testing.T) {
	e := newTestEnv(t)
	for i := range dbo4cockpit.MaxSavedRepositories {
		_, err := e.svc.ChangeSavedRepository(t.Context(), "alice", dbo4cockpit.SavedRepository{Host: "github.com", Org: "org", Repo: fmt.Sprintf("repo-%d", i)}, true)
		if err != nil {
			t.Fatal(err)
		}
	}
	r, data := e.doRaw(t, "PUT", const4cockpit.PathSavedRepositories, strings.NewReader(`{"host":"github.com","org":"org","repo":"extra"}`), map[string]string{"X-Test-User": "alice"})
	if r.StatusCode != 409 || !strings.Contains(string(data), "repository_limit") {
		t.Fatalf("status=%d body=%s", r.StatusCode, data)
	}
}
