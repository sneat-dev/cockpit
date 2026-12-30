// Package cockpitext wires the Sneat Cockpit extension into a Sneat host,
// enforcing known-host and origin-secret checks and providing production
// Firebase, Firestore, pepper, and Spaces adapters.
package cockpitext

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
	"github.com/sneat-co/sneat-go-core/extension"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-host/firebasehost"
	"github.com/sneat-dev/cockpit/backend/api4cockpit"
	"github.com/sneat-dev/cockpit/backend/const4cockpit"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
	"github.com/sneat-dev/cockpit/backend/messageboard"
	"github.com/sneat-dev/cockpit/backend/spaces4cockpit"
	"github.com/sneat-dev/wb/api/cockpit"
)

var (
	defaultHandlerMu   sync.Mutex
	defaultHandler     http.Handler
	lastInitFailure    time.Time
	defaultClock       facade4cockpit.Clock = facade4cockpit.RealClock{}
	defaultEnvLookup                        = os.Getenv
	newFirestoreClient                      = func(ctx context.Context) (*firestore.Client, error) {
		return firestore.NewClient(ctx, firebasehost.GetFirebaseProjectID())
	}
	protectSneatDB       = facade.ProtectSneatDB
	closeFirestoreClient = (*firestore.Client).Close
	newFirestoreDB       = defaultNewFirestoreDB
	newCockpitService    = facade4cockpit.NewService
)

func defaultNewFirestoreDB(ctx context.Context) (dal.DB, io.Closer, error) {
	client, err := newFirestoreClient(ctx)
	if err != nil {
		return nil, nil, err
	}
	db, err := protectSneatDB(dalgo2firestore.NewDatabase(const4cockpit.FirestoreDatabaseID, client))
	if err != nil {
		_ = closeFirestoreClient(client)
		return nil, nil, err
	}
	return db, client, nil
}

// MinSchemaVersionFromEnv reads COCKPIT_MIN_SCHEMA_VERSION, defaulting to cockpit.SchemaVersion.
func MinSchemaVersionFromEnv(lookup func(string) string) int {
	raw := strings.TrimSpace(lookup(const4cockpit.EnvMinSchemaVersion))
	if raw == "" {
		return cockpit.SchemaVersion
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 1 {
		return cockpit.SchemaVersion
	}
	return v
}

// AllowLocalHostsFromEnv returns true only when COCKPIT_ALLOW_LOCAL_HOSTS=true (dev only).
func AllowLocalHostsFromEnv(lookup func(string) string) bool {
	return strings.EqualFold(strings.TrimSpace(lookup(const4cockpit.EnvAllowLocalHosts)), "true")
}

// CheckRequestHost validates request host and origin secret.
// Localhost hosts bypass the origin secret ONLY when allowLocalHosts is true
// (COCKPIT_ALLOW_LOCAL_HOSTS=true, dev only); otherwise they are rejected like any
// other host. viaOriginSecret is true only when X-Cockpit-Origin-Secret matched.
func CheckRequestHost(request *http.Request, originSecret []byte, allowLocalHosts bool) (allowed bool, viaOriginSecret bool) {
	if allowLocalHosts && localHost(request.Host) {
		return true, false
	}
	if cockpitHost(request.Host) {
		if validOriginSecret(request.Header.Get(const4cockpit.HeaderOriginSecret), originSecret) {
			return true, true
		}
		return false, false
	}
	originHost := hostWithoutPort(request.Host)
	forwardedHost := request.Header.Get("X-Forwarded-Host")
	if strings.HasSuffix(strings.ToLower(originHost), ".run.app") &&
		!strings.Contains(forwardedHost, ",") && cockpitHost(forwardedHost) &&
		validOriginSecret(request.Header.Get(const4cockpit.HeaderOriginSecret), originSecret) {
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

func cockpitHost(host string) bool {
	name := hostWithoutPort(host)
	return strings.EqualFold(name, const4cockpit.APIHost)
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
// origin secret is verified, the request context is marked so api4cockpit may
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
			r = r.WithContext(api4cockpit.WithOriginSecretVerified(r.Context()))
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
	originSecret := []byte(defaultEnvLookup(const4cockpit.EnvOriginSecret))
	allowLocal := AllowLocalHostsFromEnv(defaultEnvLookup)
	unavailable := WrapWithHostCheck(api4cockpit.NewHandler(api4cockpit.HandlerOptions{}), originSecret, allowLocal)

	now := defaultClock.Now().UTC()
	if !lastInitFailure.IsZero() && now.Sub(lastInitFailure) < const4cockpit.InitRetryInterval {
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
	spacesAdapter, _ := spaces4cockpit.NewAdapter(db) // db is non-nil
	svc, err := newCockpitService(facade4cockpit.Config{
		DB:               db,
		Pepper:           pepper,
		Clock:            defaultClock,
		Spaces:           spacesAdapter,
		Accounts:         NewFirebaseAccountStatus(),
		MinSchemaVersion: minSchema,
		GitHubApp: facade4cockpit.GitHubAppConfig{
			AppID:             defaultEnvLookup(const4cockpit.EnvGitHubAppID),
			PrivateKeyPEM:     defaultEnvLookup(const4cockpit.EnvGitHubAppPrivateKey),
			WebhookSecret:     defaultEnvLookup(const4cockpit.EnvGitHubWebhookSecret),
			OAuthClientID:     defaultEnvLookup(const4cockpit.EnvGitHubOAuthClientID),
			OAuthClientSecret: defaultEnvLookup(const4cockpit.EnvGitHubOAuthClientSecret),
		},
	})
	if err != nil {
		if closer != nil {
			_ = closer.Close()
		}
		lastInitFailure = now
		return unavailable
	}
	inner := api4cockpit.NewHandler(api4cockpit.HandlerOptions{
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

// RegisterHttpRoutes registers GET, POST, PUT, and DELETE for /v0/cockpit/*path.
// OPTIONS is intentionally omitted so httprouter delegates browser CORS
// preflight requests to GlobalOPTIONS in sneat-go-host.
func RegisterHttpRoutes(register extension.HTTPHandleFunc) {
	registerRoutes(register, serve)
}

func registerRoutes(register extension.HTTPHandleFunc, handler http.HandlerFunc) {
	for _, method := range []string{
		http.MethodGet,
		http.MethodPost,
		http.MethodPut,
		http.MethodDelete,
	} {
		register(method, const4cockpit.RoutePrefix+"/*path", handler)
	}
}

// Extension returns the Sneat extension configuration for Cockpit.
func Extension() extension.Config {
	return extension.NewExtension(
		const4cockpit.ExtensionID,
		extension.RegisterRoutes(RegisterHttpRoutes),
		extension.RegisterKnownHosts(const4cockpit.KnownHost),
	)
}

// ExtensionWithMessageBoard mounts an isolated, qualified MessageBoard service
// with the existing origin policy. Ordinary Extension leaves it disabled.
func ExtensionWithMessageBoard(board *messageboard.Service) extension.Config {
	if board == nil {
		return Extension()
	}
	pilot := WrapWithHostCheck(
		api4cockpit.NewHandler(api4cockpit.HandlerOptions{MessageBoard: board}),
		[]byte(defaultEnvLookup(const4cockpit.EnvOriginSecret)), AllowLocalHostsFromEnv(defaultEnvLookup),
	)
	return extension.NewExtension(
		const4cockpit.ExtensionID,
		extension.RegisterRoutes(func(register extension.HTTPHandleFunc) {
			registerRoutes(register, func(w http.ResponseWriter, r *http.Request) {
				if strings.HasPrefix(r.URL.Path, api4cockpit.MessageBoardPrefix) {
					pilot.ServeHTTP(w, r)
					return
				}
				serve(w, r)
			})
		}),
		extension.RegisterKnownHosts(const4cockpit.KnownHost),
	)
}
