// Package consoleext wires the Sneat Dev Console extension into a Sneat host,
// enforcing known-host and origin-secret checks and providing production
// Firebase, Firestore, pepper, and Spaces adapters.
package consoleext

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/dalgo2firestore"
	"github.com/sneat-co/console/backend/api4console"
	"github.com/sneat-co/console/backend/const4console"
	"github.com/sneat-co/console/backend/facade4console"
	"github.com/sneat-co/console/backend/spaces4console"
	"github.com/sneat-co/sneat-go-core/extension"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-host/firebasehost"
	"github.com/sneat-dev/wb/api/console"
)

var (
	defaultHandlerMu   sync.Mutex
	defaultHandler     http.Handler
	lastInitFailure    time.Time
	defaultClock       facade4console.Clock = facade4console.RealClock{}
	defaultEnvLookup                        = os.Getenv
	newFirestoreClient                      = func(ctx context.Context) (*firestore.Client, error) {
		return firestore.NewClient(ctx, firebasehost.GetFirebaseProjectID())
	}
	protectSneatDB       = facade.ProtectSneatDB
	closeFirestoreClient = (*firestore.Client).Close
	newFirestoreDB       = defaultNewFirestoreDB
	newConsoleService    = facade4console.NewService
)

func defaultNewFirestoreDB(ctx context.Context) (dal.DB, io.Closer, error) {
	client, err := newFirestoreClient(ctx)
	if err != nil {
		return nil, nil, err
	}
	db, err := protectSneatDB(dalgo2firestore.NewDatabase(const4console.FirestoreDatabaseID, client))
	if err != nil {
		_ = closeFirestoreClient(client)
		return nil, nil, err
	}
	return db, client, nil
}

// MinSchemaVersionFromEnv reads CONSOLE_MIN_SCHEMA_VERSION, defaulting to console.SchemaVersion.
func MinSchemaVersionFromEnv(lookup func(string) string) int {
	raw := strings.TrimSpace(lookup(const4console.EnvMinSchemaVersion))
	if raw == "" {
		return console.SchemaVersion
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 1 {
		return console.SchemaVersion
	}
	return v
}

// AllowLocalHostsFromEnv returns true only when CONSOLE_ALLOW_LOCAL_HOSTS=true (dev only).
func AllowLocalHostsFromEnv(lookup func(string) string) bool {
	return strings.EqualFold(strings.TrimSpace(lookup(const4console.EnvAllowLocalHosts)), "true")
}

// CheckRequestHost validates request host and origin secret.
// Localhost hosts bypass the origin secret ONLY when allowLocalHosts is true
// (CONSOLE_ALLOW_LOCAL_HOSTS=true, dev only); otherwise they are rejected like any
// other host. viaOriginSecret is true only when X-Console-Origin-Secret matched.
func CheckRequestHost(request *http.Request, originSecret []byte, allowLocalHosts bool) (allowed bool, viaOriginSecret bool) {
	if allowLocalHosts && localHost(request.Host) {
		return true, false
	}
	if consoleHost(request.Host) {
		if validOriginSecret(request.Header.Get(const4console.HeaderOriginSecret), originSecret) {
			return true, true
		}
		return false, false
	}
	originHost := hostWithoutPort(request.Host)
	forwardedHost := request.Header.Get("X-Forwarded-Host")
	if strings.HasSuffix(strings.ToLower(originHost), ".run.app") &&
		!strings.Contains(forwardedHost, ",") && consoleHost(forwardedHost) &&
		validOriginSecret(request.Header.Get(const4console.HeaderOriginSecret), originSecret) {
		return true, true
	}
	return false, false
}

// AllowedRequestHost reports whether request arrived on a permitted host with
// valid origin authentication.
func AllowedRequestHost(request *http.Request, originSecret []byte, allowLocalHosts bool) bool {
	allowed, _ := CheckRequestHost(request, originSecret, allowLocalHosts)
	return allowed
}

func validOriginSecret(supplied string, expected []byte) bool {
	return len(expected) > 0 && subtle.ConstantTimeCompare([]byte(supplied), expected) == 1
}

func consoleHost(host string) bool {
	return strings.EqualFold(hostWithoutPort(host), const4console.KnownHost)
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

// WrapWithHostCheck enforces CheckRequestHost before delegating to next.
// Disallowed hosts or bad origin secrets receive 404 (never 403). When the
// origin secret is verified, the request context is marked so api4console may
// trust CF-Connecting-IP.
func WrapWithHostCheck(next http.Handler, originSecret []byte, allowLocalHosts bool) http.Handler {
	secretCopy := append([]byte(nil), originSecret...)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		allowed, viaOriginSecret := CheckRequestHost(r, secretCopy, allowLocalHosts)
		if !allowed {
			http.NotFound(w, r)
			return
		}
		if viaOriginSecret {
			r = r.WithContext(api4console.WithOriginSecretVerified(r.Context()))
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
	originSecret := []byte(defaultEnvLookup(const4console.EnvOriginSecret))
	allowLocal := AllowLocalHostsFromEnv(defaultEnvLookup)
	unavailable := WrapWithHostCheck(api4console.NewHandler(api4console.HandlerOptions{}), originSecret, allowLocal)

	now := defaultClock.Now().UTC()
	if !lastInitFailure.IsZero() && now.Sub(lastInitFailure) < const4console.InitRetryInterval {
		return unavailable
	}

	// Validate configuration before opening a Firestore client so bad config
	// never leaks a client across retries.
	pepper := MachineCredentialPepperFromEnv(defaultEnvLookup)
	if len(pepper) < sha256.Size {
		lastInitFailure = now
		return unavailable
	}
	minSchema := MinSchemaVersionFromEnv(defaultEnvLookup)

	db, closer, err := newFirestoreDB(ctx)
	if err != nil || db == nil {
		if closer != nil {
			_ = closer.Close()
		}
		lastInitFailure = now
		return unavailable
	}
	spacesAdapter, _ := spaces4console.NewAdapter(db) // db is non-nil
	svc, err := newConsoleService(facade4console.Config{
		DB:               db,
		Pepper:           pepper,
		Clock:            defaultClock,
		Spaces:           spacesAdapter,
		Accounts:         NewFirebaseAccountStatus(),
		MinSchemaVersion: minSchema,
	})
	if err != nil {
		if closer != nil {
			_ = closer.Close()
		}
		lastInitFailure = now
		return unavailable
	}
	inner := api4console.NewHandler(api4console.HandlerOptions{
		Service: svc,
		Viewer:  NewFirebaseViewerResolver(),
		Clock:   defaultClock,
	})
	defaultHandler = WrapWithHostCheck(inner, originSecret, allowLocal)
	lastInitFailure = time.Time{}
	return defaultHandler
}

func serve(w http.ResponseWriter, r *http.Request) {
	getDefaultHandler(r.Context()).ServeHTTP(w, r)
}

// RegisterHttpRoutes registers GET, POST, PUT, DELETE, and OPTIONS for /v0/console/*path.
func RegisterHttpRoutes(register extension.HTTPHandleFunc) {
	for _, method := range []string{
		http.MethodGet,
		http.MethodPost,
		http.MethodPut,
		http.MethodDelete,
		http.MethodOptions,
	} {
		register(method, const4console.RoutePrefix+"/*path", serve)
	}
}

// Extension returns the Sneat extension configuration for Console.
func Extension() extension.Config {
	return extension.NewExtension(
		const4console.ExtensionID,
		extension.RegisterRoutes(RegisterHttpRoutes),
		extension.RegisterKnownHosts(const4console.KnownHost),
	)
}
