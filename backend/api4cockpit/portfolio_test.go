package api4cockpit_test

import (
	"strings"
	"testing"
)

func TestPortfolioRequest(t *testing.T) {
	e := newTestEnv(t)
	for _, tc := range []struct {
		uid, body string
		status    int
	}{
		{"", "{}", 401}, {"alice", `{"action":"open","spaceId":"abc","githubId":"1"}`, 400}, {"alice", `{"action":"replace"}`, 422}, {"alice", `{"action":"select","spaceId":"abc"}`, 422}, {"alice", strings.Repeat("x", 1025), 413},
	} {
		resp, data := e.doRaw(t, "POST", "/v0/cockpit/portfolio", strings.NewReader(tc.body), map[string]string{"X-Test-User": tc.uid})
		if resp.StatusCode != tc.status || resp.Header.Get("Cache-Control") != "private, no-store" {
			t.Fatalf("expected %d, got %d %s", tc.status, resp.StatusCode, data)
		}
	}
}
