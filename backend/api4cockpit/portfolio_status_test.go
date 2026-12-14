package api4cockpit

import (
	"net/http/httptest"
	"testing"

	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
)

func TestPortfolioErrors(t *testing.T) {
	for e, code := range map[error]int{facade4cockpit.ErrPortfolioRate: 429, facade4cockpit.ErrForbidden: 403, facade4cockpit.ErrPortfolioChanged: 409, facade4cockpit.ErrPayloadTooLarge: 413, facade4cockpit.ErrGitHubUpstream: 503, facade4cockpit.ErrGitHubAppNotConfigured: 503} {
		w := httptest.NewRecorder()
		new(Handler).writePortfolio(w, &requestMeta{}, facade4cockpit.PortfolioSnapshot{}, e)
		if code == 429 && w.Header().Get("Retry-After") != "60" {
			t.Fatal("missing retry interval")
		}
		if w.Code != code {
			t.Errorf("%v returned %d, want %d", e, w.Code, code)
		}
	}
}
