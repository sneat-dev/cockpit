package api4cockpit_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/sneat-dev/cockpit/backend/const4cockpit"
)

func TestAccountTheme(t *testing.T) {
	e := newTestEnv(t)
	path := const4cockpit.PathThemePreference
	request := func(method, user, body string, status int, value string) {
		t.Helper()
		resp, data := e.doRaw(t, method, path, strings.NewReader(body), map[string]string{"X-Test-User": user})
		if resp.StatusCode != status || !strings.Contains(string(data), value) || resp.Header.Get("Cache-Control") != "private, no-store" {
			t.Fatalf("%s: status=%d body=%s", method, resp.StatusCode, data)
		}
	}
	request(http.MethodGet, "", "", 401, "")
	request(http.MethodPut, "", `{"theme":"dark"}`, 401, "")
	request(http.MethodGet, "alice", "", 200, "{}")
	for _, value := range []string{"light", "dark", "system"} {
		body := `{"theme":"` + value + `"}`
		request(http.MethodPut, "alice", body, 200, body)
		request(http.MethodGet, "alice", "", 200, body)
	}
	request(http.MethodGet, "bob", "", 200, "{}")
	request(http.MethodPut, "bob", `{"uid":"alice","theme":"light"}`, 400, "invalid_theme")
	request(http.MethodPut, "alice", `{"theme":"blue"}`, 400, "invalid_theme")
	request(http.MethodPut, "alice", `{"theme":"dark"}{}`, 400, "invalid_theme")
	request(http.MethodPut, "alice", strings.Repeat("x", 130), 413, "")
	request(http.MethodDelete, "alice", "", 405, "")
	request(http.MethodGet, "alice", "", 200, `{"theme":"system"}`)
}
