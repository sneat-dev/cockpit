package cockpitext

import (
	"context"
	"sync"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/auth"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
	"github.com/sneat-co/sneat-go-host/firebasehost"
)

// FirebaseUserGetter fetches a Firebase Auth user record by UID.
type FirebaseUserGetter interface {
	GetUser(ctx context.Context, uid string) (*auth.UserRecord, error)
}

var (
	newFirebaseApp        = firebase.NewApp
	newFirebaseAuthClient = defaultNewFirebaseAuthClient
)

func defaultNewFirebaseAuthClient(ctx context.Context) (FirebaseUserGetter, error) {
	var cfg *firebase.Config
	if projectID := firebasehost.GetFirebaseProjectID(); projectID != "" {
		cfg = &firebase.Config{ProjectID: projectID}
	}
	app, err := newFirebaseApp(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return app.Auth(ctx)
}

// FirebaseAccountStatus checks whether a Sneat user's Firebase Auth account
// exists and is enabled (cockpit-ingest#req:revocation). Deleted (not found) or
// disabled accounts return active=false.
type FirebaseAccountStatus struct {
	mu     sync.Mutex
	client FirebaseUserGetter
	initFn func(ctx context.Context) (FirebaseUserGetter, error)
}

// NewFirebaseAccountStatus returns a Firebase Auth AccountStatus adapter.
func NewFirebaseAccountStatus() *FirebaseAccountStatus {
	return &FirebaseAccountStatus{initFn: newFirebaseAuthClient}
}

func (a *FirebaseAccountStatus) getClient(ctx context.Context) (FirebaseUserGetter, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client != nil {
		return a.client, nil
	}
	fn := a.initFn
	if fn == nil {
		fn = newFirebaseAuthClient
	}
	client, err := fn(ctx)
	if err != nil {
		return nil, err
	}
	a.client = client
	return client, nil
}

var isFirebaseUserNotFound = auth.IsUserNotFound

// IsAccountActive reports whether uid exists in Firebase Auth and is not disabled.
func (a *FirebaseAccountStatus) IsAccountActive(ctx context.Context, uid string) (bool, error) {
	client, err := a.getClient(ctx)
	if err != nil {
		return false, err
	}
	rec, err := client.GetUser(ctx, uid)
	if err != nil {
		if isFirebaseUserNotFound(err) {
			return false, nil
		}
		return false, err
	}
	if rec == nil || rec.Disabled {
		return false, nil
	}
	return true, nil
}

var _ facade4cockpit.AccountStatus = (*FirebaseAccountStatus)(nil)
