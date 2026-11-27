// Package deskext wires the Sneat Dev Desk extension into a Sneat host,
// enforcing known-host and origin-secret checks and providing production
// Firebase, Firestore, pepper, and Spaces adapters.
package deskext

import (
	"context"
	"crypto/subtle"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"

	"cloud.google.com/go/firestore"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/dalgo2firestore"
	"github.com/sneat-co/sneat-go-core/extension"
	"github.com/sneat-co/sneat-go-host/firebasehost"
	"github.com/sneat-dev/desk/backend/api4desk"
	"github.com/sneat-dev/desk/backend/const4desk"
	"github.com/sneat-dev/desk/backend/facade4desk"
	"github.com/sneat-dev/wb/api/desk"
)

var (
	defaultHandlerMu   sync.Mutex
	defaultHandler     http.Handler
	defaultEnvLookup   = os.Getenv
	newFirestoreClient = func(ctx context.Context) (*firestore.Client, error) {
		return firestore.NewClient(ctx, firebasehost.GetFirebaseProjectID())
	}
	newFirestoreDB = defaultNewFirestoreDB
)

func defaultNewFirestoreDB(ctx context.Context) (dal.DB, error) {
	client, err := newFirestoreClient(ctx)
	if err != nil {
		return nil, err
	}
	return dalgo2firestore.NewDatabase(const4desk.FirestoreDatabaseID, client), nil
}

// MinSchemaVersionFromEnv reads DESK_MIN_SCHEMA_VERSION, defaulting to desk.SchemaVersion.
func MinSchemaVersionFromEnv(lookup func(string) string) int {
	raw := strings.TrimSpace(lookup(const4desk.EnvMinSchemaVersion))
	if raw == "" {
		return desk.SchemaVersion
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 1 {
		return desk.SchemaVersion
	}
	return v
}

// AllowedRequestHost checks whether request arrived on a permitted host
// (localhost for development/tests, desk.sneat.dev, or a Cloud Run *.run.app
// origin with X-Forwarded-Host: desk.sneat.dev). Non-local hosts must also
// carry X-Desk-Origin-Secret matching originSecret in constant time.
func AllowedRequestHost(request *http.Request, originSecret []byte) bool {
	if localHost(request.Host) {
		return true
	}
	if deskHost(request.Host) {
		return validOriginSecret(request.Header.Get(const4desk.HeaderOriginSecret), originSecret)
	}
	originHost := hostWithoutPort(request.Host)
	forwardedHost := request.Header.Get("X-Forwarded-Host")
	return strings.HasSuffix(strings.ToLower(originHost), ".run.app") &&
		!strings.Contains(forwardedHost, ",") && deskHost(forwardedHost) &&
		validOriginSecret(request.Header.Get(const4desk.HeaderOriginSecret), originSecret)
}

func validOriginSecret(supplied string, expected []byte) bool {
	return len(expected) > 0 && subtle.ConstantTimeCompare([]byte(supplied), expected) == 1
}

func deskHost(host string) bool {
	return strings.EqualFold(hostWithoutPort(host), const4desk.KnownHost)
}

func localHost(host string) bool {
	h := strings.ToLower(hostWithoutPort(host))
	return h == "localhost" || h == "127.0.0.1" || h == "::1" || h == "local-api.sneat.ws"
}

func hostWithoutPort(host string) string {
	if parsed, _, err := net.SplitHostPort(host); err == nil {
		return parsed
	}
	return strings.Trim(host, "[]")
}

// WrapWithHostCheck enforces AllowedRequestHost before delegating to next.
// Disallowed hosts or bad origin secrets receive 404 (never 403).
func WrapWithHostCheck(next http.Handler, originSecret []byte) http.Handler {
	secretCopy := append([]byte(nil), originSecret...)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !AllowedRequestHost(r, secretCopy) {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func getDefaultHandler(ctx context.Context) http.Handler {
	defaultHandlerMu.Lock()
	defer defaultHandlerMu.Unlock()
	if defaultHandler != nil {
		return defaultHandler
	}
	originSecret := []byte(defaultEnvLookup(const4desk.EnvOriginSecret))
	pepper := MachineCredentialPepperFromEnv(defaultEnvLookup)
	minSchema := MinSchemaVersionFromEnv(defaultEnvLookup)

	var inner http.Handler
	db, err := newFirestoreDB(ctx)
	if err == nil && db != nil {
		svc, svcErr := facade4desk.NewService(facade4desk.Config{
			DB:               db,
			Pepper:           pepper,
			Spaces:           UnwiredSpaces{},
			MinSchemaVersion: minSchema,
		})
		if svcErr == nil {
			inner = api4desk.NewHandler(api4desk.HandlerOptions{
				Service: svc,
				Viewer:  NewFirebaseViewerResolver(),
			})
		}
	}
	if inner == nil {
		// Service is not configured (e.g. missing pepper or Firestore client).
		inner = api4desk.NewHandler(api4desk.HandlerOptions{})
	}
	defaultHandler = WrapWithHostCheck(inner, originSecret)
	return defaultHandler
}

func serve(w http.ResponseWriter, r *http.Request) {
	getDefaultHandler(r.Context()).ServeHTTP(w, r)
}

// RegisterHttpRoutes registers GET, POST, PUT, DELETE, and OPTIONS for /v0/desk/*path.
func RegisterHttpRoutes(register extension.HTTPHandleFunc) {
	for _, method := range []string{
		http.MethodGet,
		http.MethodPost,
		http.MethodPut,
		http.MethodDelete,
		http.MethodOptions,
	} {
		register(method, const4desk.RoutePrefix+"/*path", serve)
	}
}

// Extension returns the Sneat extension configuration for Desk.
func Extension() extension.Config {
	return extension.NewExtension(
		const4desk.ExtensionID,
		extension.RegisterRoutes(RegisterHttpRoutes),
		extension.RegisterKnownHosts(const4desk.KnownHost),
	)
}
