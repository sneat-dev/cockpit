package cockpitext

import (
	"context"
	"testing"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/auth"
	"google.golang.org/api/option"
)

func TestDefaultClientsAreBuiltWithoutNetwork(t *testing.T) {
	t.Setenv("FIRESTORE_EMULATOR_HOST", "127.0.0.1:1") // Never dialed: building a client is lazy.
	client, err := newFirestoreClient(t.Context())
	if err != nil || client == nil {
		t.Fatalf("firestore client: %v, %v", client, err)
	}
	if err := client.Close(); err != nil {
		t.Error(err)
	}

	original := newFirebaseApp
	t.Cleanup(func() { newFirebaseApp = original })
	var projectID string
	newFirebaseApp = func(ctx context.Context, config *firebase.Config, _ ...option.ClientOption) (*firebase.App, error) {
		projectID = config.ProjectID
		return original(ctx, config, option.WithoutAuthentication())
	}
	t.Setenv("GOOGLE_CLOUD_PROJECT", "demo-cockpit")
	getter, err := defaultNewFirebaseAuthClient(t.Context())
	if err != nil || projectID != "demo-cockpit" {
		t.Fatalf("auth client for %q: %v", projectID, err)
	}
	if _, ok := getter.(*auth.Client); !ok {
		t.Fatalf("unexpected client %T", getter)
	}
}
