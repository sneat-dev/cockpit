package api4cockpit

import (
	"testing"

	"github.com/sneat-dev/cockpit/backend/const4cockpit"
)

func TestSanitizeLogValue(t *testing.T) {
	for _, tc := range []struct {
		raw   string
		limit int
		want  string
	}{
		{" ok ", 2, "ok"},
		{" a\r\nb\x7fc ", 10, "abc"},
		{"ab\tcd", 3, "abc"},
	} {
		if got := sanitizeLogValue(tc.raw, tc.limit); got != tc.want {
			t.Errorf("sanitizeLogValue(%q, %d) = %q, want %q", tc.raw, tc.limit, got, tc.want)
		}
	}
}

func TestParseGitHubRepoBranchesPath(t *testing.T) {
	const prefix = const4cockpit.PathGitHubReposPrefix
	if owner, repo, ok := parseGitHubRepoBranchesPath(prefix + "org/project/branches"); !ok || owner != "org" || repo != "project" {
		t.Fatalf("got (%q, %q, %v)", owner, repo, ok)
	}
	for _, path := range []string{"org/project/branches", prefix + "/project/branches", prefix + "org//branches", prefix + "org/project/tags", prefix + "org/project/branches/extra"} {
		if _, _, ok := parseGitHubRepoBranchesPath(path); ok {
			t.Errorf("accepted invalid path %q", path)
		}
	}
}
