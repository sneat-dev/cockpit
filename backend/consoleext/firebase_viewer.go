package consoleext

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"firebase.google.com/go/v4/auth"
	"github.com/sneat-co/console/backend/facade4console"
	"github.com/sneat-co/sneat-go-host/firebasehost"
)

// ErrViewerAuthentication is returned on any Firebase viewer authentication failure
// without leaking underlying verifier diagnostics or submitted tokens.
var ErrViewerAuthentication = errors.New("console host: Firebase authentication failed")

// FirebaseTokenVerifier verifies a Firebase ID token bearer.
type FirebaseTokenVerifier func(ctx context.Context, getToken firebasehost.TokenStrProvider, checkRevoked bool) (*auth.Token, error)

// FirebaseViewerResolver resolves signed-in Sneat users from Firebase ID-token bearers,
// following workbench/firebase_viewer.go.
type FirebaseViewerResolver struct {
	verify FirebaseTokenVerifier
}

var defaultFirebaseVerify FirebaseTokenVerifier = firebasehost.NewFirebaseAuthToken

// NewFirebaseViewerResolver returns a FirebaseViewerResolver backed by firebasehost.
func NewFirebaseViewerResolver() FirebaseViewerResolver {
	return FirebaseViewerResolver{verify: defaultFirebaseVerify}
}

// Viewer resolves the signed-in user from the request's Authorization: Bearer header.
func (r FirebaseViewerResolver) Viewer(request *http.Request) (facade4console.ViewerInfo, error) {
	bearer, present, err := requestBearer(request)
	if err != nil {
		return facade4console.ViewerInfo{}, ErrViewerAuthentication
	}
	if !present {
		return facade4console.ViewerInfo{}, nil
	}
	verify := r.verify
	if verify == nil {
		verify = defaultFirebaseVerify
	}
	token, err := verify(request.Context(), func() (string, error) { return bearer, nil }, true)
	if err != nil || token == nil || strings.TrimSpace(token.UID) == "" {
		return facade4console.ViewerInfo{}, ErrViewerAuthentication
	}
	return facade4console.ViewerInfo{Authenticated: true, UserID: token.UID}, nil
}

func requestBearer(request *http.Request) (bearer string, present bool, err error) {
	values := request.Header.Values("Authorization")
	if len(values) == 0 {
		return "", false, nil
	}
	if len(values) != 1 {
		return "", true, ErrViewerAuthentication
	}
	scheme, credential, found := strings.Cut(strings.TrimSpace(values[0]), " ")
	credential = strings.TrimSpace(credential)
	if !found || !strings.EqualFold(scheme, "Bearer") || credential == "" || strings.ContainsAny(credential, " \t\r\n") {
		return "", true, ErrViewerAuthentication
	}
	return credential, true, nil
}

var _ facade4console.Viewer = FirebaseViewerResolver{}
