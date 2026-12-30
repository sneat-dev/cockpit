package api4cockpit

import (
	"fmt"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
)

func TestSanitizeLogValueCutsBetweenCharacters(t *testing.T) {
	t.Parallel()
	for input, want := range map[string]string{
		"  push ":        "push",
		"a\nb\x7fc":      "abc",
		"0123456789":     "01234567",
		"0123456\u00e9x": "0123456", // The cut falls inside the two bytes of é.
	} {
		if got := sanitizeLogValue(input, 8); got != want {
			t.Errorf("%q: got %q, want %q", input, got, want)
		}
	}
}

func TestGitHubUpstreamErrorIsABadGateway(t *testing.T) {
	t.Parallel()
	h := &Handler{logger: slog.New(slog.DiscardHandler)}
	recorder := httptest.NewRecorder()
	h.writeServiceError(recorder, &requestMeta{}, fmt.Errorf("wrapped: %w", facade4cockpit.ErrGitHubUpstream))
	if recorder.Code != 502 || !strings.Contains(recorder.Body.String(), "github_upstream_error") {
		t.Fatalf("got %d %s", recorder.Code, recorder.Body)
	}
}
