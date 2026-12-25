package cockpitext

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-dev/cockpit/backend/const4cockpit"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
)

func TestGitHubAppSettingsReachTheService(t *testing.T) {
	origEnv, origDB, origSvc := defaultEnvLookup, newFirestoreDB, newCockpitService
	t.Cleanup(func() {
		defaultEnvLookup, newFirestoreDB, newCockpitService = origEnv, origDB, origSvc
		defaultHandlerMu.Lock()
		defaultHandler, lastInitFailure = nil, time.Time{}
		defaultHandlerMu.Unlock()
	})
	defaultHandlerMu.Lock()
	defaultHandler, lastInitFailure = nil, time.Time{}
	defaultHandlerMu.Unlock()
	defaultEnvLookup = func(name string) string {
		switch name {
		case const4cockpit.EnvMachineCredentialPepper:
			return base64.StdEncoding.EncodeToString(make([]byte, 32))
		case const4cockpit.EnvMinSchemaVersion:
			return ""
		}
		return name
	}
	newFirestoreDB = func(context.Context) (dal.DB, io.Closer, error) {
		return dalgo2memory.New(dalgo2memory.FirestoreProfile()), io.NopCloser(nil), nil
	}
	var got facade4cockpit.GitHubAppConfig
	newCockpitService = func(cfg facade4cockpit.Config) (*facade4cockpit.Service, error) {
		got = cfg.GitHubApp
		return nil, errors.New("seen enough")
	}
	getDefaultHandler(t.Context())
	if want := (facade4cockpit.GitHubAppConfig{
		AppID:             "SNEAT_DEV_GITHUB_APP_ID",
		PrivateKeyPEM:     "SNEAT_DEV_GITHUB_APP_PRIVATE_KEY",
		WebhookSecret:     "SNEAT_DEV_GITHUB_WEBHOOK_SECRET",
		OAuthClientID:     "SNEAT_DEV_GITHUB_OAUTH_CLIENT_ID",
		OAuthClientSecret: "SNEAT_DEV_GITHUB_OAUTH_CLIENT_SECRET",
	}); got != want {
		t.Fatalf("GitHub App settings = %+v", got)
	}
}
