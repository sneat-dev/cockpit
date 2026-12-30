// Package api4cockpit implements the HTTP handlers, schema gate, size bounds,
// rate limiting, and safe request logging for Sneat Cockpit.
package api4cockpit

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/sneat-dev/cockpit/backend/const4cockpit"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
	"github.com/sneat-dev/cockpit/backend/messageboard"
	"github.com/sneat-dev/wb/api/cockpit"
)

type originSecretVerifiedKey struct{}

// WithOriginSecretVerified marks ctx as belonging to a request that passed the
// Cloudflare origin-secret check so CF-Connecting-IP may be trusted.
func WithOriginSecretVerified(ctx context.Context) context.Context {
	return context.WithValue(ctx, originSecretVerifiedKey{}, true)
}

// OriginSecretVerified reports whether the request passed the origin-secret check.
func OriginSecretVerified(ctx context.Context) bool {
	verified, _ := ctx.Value(originSecretVerifiedKey{}).(bool)
	return verified
}

// HandlerOptions configures an api4cockpit Handler.
type HandlerOptions struct {
	MessageBoard *messageboard.Service
	Service      *facade4cockpit.Service
	Viewer       facade4cockpit.Viewer
	Logger       *slog.Logger
	Clock        facade4cockpit.Clock
}

// Handler serves the Cockpit HTTP API routes.
type Handler struct {
	messageBoard *messageboard.Service
	boardLimiter facade4cockpit.Limiter
	service      *facade4cockpit.Service
	viewer       facade4cockpit.Viewer
	logger       *slog.Logger
	clock        facade4cockpit.Clock
}

// NewHandler builds a Cockpit HTTP Handler.
func NewHandler(opts HandlerOptions) *Handler {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	clock := opts.Clock
	if clock == nil {
		clock = facade4cockpit.RealClock{}
	}
	return &Handler{
		service:      opts.Service,
		messageBoard: opts.MessageBoard,
		boardLimiter: facade4cockpit.NewTokenBucketLimiter(clock),
		viewer:       opts.Viewer,
		logger:       logger,
		clock:        clock,
	}
}

type requestMeta struct {
	status        int
	machineDigest string
}

type errorBody struct {
	Error string `json:"error"`
}

// ServeHTTP routes Cockpit API requests and emits one sanitized log line per request
// (cockpit-ingest#req:no-content-in-logs).
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := h.clock.Now()
	meta := &requestMeta{status: http.StatusOK}
	route := r.URL.Path

	defer func() {
		latency := h.clock.Now().Sub(start)
		if latency < 0 {
			latency = 0
		}
		h.logger.InfoContext(r.Context(), "cockpit http request",
			"route", route,
			"method", r.Method,
			"status", meta.status,
			"machine_digest", meta.machineDigest,
			"latency_ms", latency.Milliseconds(),
		)
	}()

	if strings.HasPrefix(r.URL.Path, MessageBoardPrefix) && r.Method != http.MethodOptions {
		route = MessageBoardPrefix + "{space}/{operation}"
		h.handleMessageBoard(w, r, meta)
		return
	}

	if h.service == nil {
		route = "unconfigured"
		writeError(w, meta, http.StatusServiceUnavailable, "service_unavailable")
		return
	}

	if r.Method == http.MethodOptions {
		route = "options"
		meta.status = http.StatusNoContent
		w.WriteHeader(http.StatusNoContent)
		return
	}

	switch r.URL.Path {
	case cockpit.PathConnectStart:
		route = cockpit.PathConnectStart
		if r.Method != http.MethodPost {
			writeError(w, meta, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		h.handleConnectStart(w, r, meta)

	case cockpit.PathConnectToken:
		route = cockpit.PathConnectToken
		if r.Method != http.MethodPost {
			writeError(w, meta, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		h.handleConnectToken(w, r, meta)

	case const4cockpit.PathConnectGrant:
		route = const4cockpit.PathConnectGrant
		if r.Method != http.MethodGet {
			writeError(w, meta, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		h.handleConnectGrant(w, r, meta)

	case const4cockpit.PathConnectDecide:
		route = const4cockpit.PathConnectDecide
		if r.Method != http.MethodPost {
			writeError(w, meta, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		h.handleConnectDecide(w, r, meta)

	case cockpit.PathMachineSelf:
		route = cockpit.PathMachineSelf
		switch r.Method {
		case http.MethodGet:
			h.handleMachineSelfGet(w, r, meta)
		case http.MethodDelete:
			h.handleMachineSelfDelete(w, r, meta)
		default:
			writeError(w, meta, http.StatusMethodNotAllowed, "method_not_allowed")
		}

	case cockpit.PathSnapshot:
		route = cockpit.PathSnapshot
		if r.Method != http.MethodPut {
			writeError(w, meta, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		h.handleSnapshotPut(w, r, meta)

	case cockpit.PathHeartbeat:
		route = cockpit.PathHeartbeat
		if r.Method != http.MethodPost {
			writeError(w, meta, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		h.handleHeartbeatPost(w, r, meta)

	case const4cockpit.PathPortfolio:
		route = const4cockpit.PathPortfolio
		h.handlePortfolio(w, r, meta)

	case const4cockpit.PathSavedRepositories:
		route = const4cockpit.PathSavedRepositories
		h.handleSavedRepositories(w, r, meta)

	case const4cockpit.PathThemePreference:
		route = const4cockpit.PathThemePreference
		h.handleThemePreference(w, r, meta)

	case const4cockpit.PathSpaces:
		route = const4cockpit.PathSpaces
		if r.Method != http.MethodGet {
			writeError(w, meta, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		h.handleSpacesGet(w, r, meta)

	case const4cockpit.PathGitHubWebhook:
		route = const4cockpit.PathGitHubWebhook
		h.handleGitHubWebhook(w, r, meta)

	case const4cockpit.PathGitHubInstallations:
		route = const4cockpit.PathGitHubInstallations
		h.handleGitHubInstallations(w, r, meta)

	case const4cockpit.PathGitHubInstallationsLink:
		route = const4cockpit.PathGitHubInstallationsLink
		h.handleGitHubInstallationsLink(w, r, meta)

	case const4cockpit.PathGitHubRepositories:
		route = const4cockpit.PathGitHubRepositories
		h.handleGitHubRepositories(w, r, meta)

	default:
		if spaceID, ok := parseSpaceFleetPath(r.URL.Path); ok {
			route = const4cockpit.PathSpaces + "/{space}/fleet"
			if r.Method != http.MethodGet {
				writeError(w, meta, http.StatusMethodNotAllowed, "method_not_allowed")
				return
			}
			h.handleSpaceFleetGet(w, r, meta, spaceID)
			return
		}
		if owner, repo, ok := parseGitHubRepoBranchesPath(r.URL.Path); ok {
			route = const4cockpit.PathGitHubReposPrefix + "{owner}/{repo}/branches"
			h.handleGitHubRepoBranches(w, r, meta, owner, repo)
			return
		}
		route = "not_found"
		writeError(w, meta, http.StatusNotFound, "not_found")
	}
}

func (h *Handler) handleConnectStart(w http.ResponseWriter, r *http.Request, meta *requestMeta) {
	if !h.checkRateLimit(w, r, meta, facade4cockpit.LimitConnectStart, clientIP(r)) {
		return
	}
	body, ok := readBoundedBody(w, r, meta, cockpit.MaxResponseBytes)
	if !ok {
		return
	}
	if !h.checkSchemaGate(w, meta, body) {
		return
	}
	var req cockpit.ConnectStartRequest
	if err := cockpit.Decode(bytes.NewReader(body), cockpit.MaxResponseBytes, &req); err != nil {
		writeDecodeError(w, meta, body)
		return
	}
	meta.machineDigest = h.service.MachineLogDigest(req.Machine.ID)

	resp, err := h.service.ConnectStart(r.Context(), req)
	if err != nil {
		h.writeServiceError(w, meta, err)
		return
	}
	writeJSON(w, meta, http.StatusOK, resp)
}

func (h *Handler) handleConnectToken(w http.ResponseWriter, r *http.Request, meta *requestMeta) {
	body, ok := readBoundedBody(w, r, meta, cockpit.MaxResponseBytes)
	if !ok {
		return
	}
	var req cockpit.ConnectTokenRequest
	if err := cockpit.Decode(bytes.NewReader(body), cockpit.MaxResponseBytes, &req); err != nil {
		writeDecodeError(w, meta, body)
		return
	}
	resp, err := h.service.ConnectToken(r.Context(), req)
	if err != nil {
		h.writeServiceError(w, meta, err)
		return
	}
	if resp.Error != "" {
		// RFC 8628 §3.5 and wb/internal/cockpitclient expect 400 Bad Request for grant errors.
		writeJSON(w, meta, http.StatusBadRequest, resp)
		return
	}
	meta.machineDigest = h.service.MachineLogDigest(resp.Machine.ID)
	writeJSON(w, meta, http.StatusOK, resp)
}

func (h *Handler) handleConnectGrant(w http.ResponseWriter, r *http.Request, meta *requestMeta) {
	if !h.checkRateLimit(w, r, meta, facade4cockpit.LimitApprovalIP, clientIP(r)) {
		return
	}
	viewer, ok := h.requireViewer(w, r, meta)
	if !ok {
		return
	}
	if !h.checkRateLimit(w, r, meta, facade4cockpit.LimitApprovalUser, viewer.UserID) {
		return
	}
	userCode := r.URL.Query().Get("user_code")
	view, err := h.service.GetGrantForApproval(r.Context(), viewer.UserID, userCode)
	if err != nil {
		h.writeServiceError(w, meta, err)
		return
	}
	meta.machineDigest = h.service.MachineLogDigest(view.Machine.ID)
	writeJSON(w, meta, http.StatusOK, view)
}

func (h *Handler) handleConnectDecide(w http.ResponseWriter, r *http.Request, meta *requestMeta) {
	if !h.checkRateLimit(w, r, meta, facade4cockpit.LimitApprovalIP, clientIP(r)) {
		return
	}
	viewer, ok := h.requireViewer(w, r, meta)
	if !ok {
		return
	}
	if !h.checkRateLimit(w, r, meta, facade4cockpit.LimitApprovalUser, viewer.UserID) {
		return
	}
	body, ok := readBoundedBody(w, r, meta, cockpit.MaxResponseBytes)
	if !ok {
		return
	}
	var req facade4cockpit.DecideGrantRequest
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.More() {
		writeDecodeError(w, meta, body)
		return
	}
	res, err := h.service.DecideGrant(r.Context(), viewer.UserID, req)
	if err != nil {
		h.writeServiceError(w, meta, err)
		return
	}
	writeJSON(w, meta, http.StatusOK, res)
}

func (h *Handler) handleMachineSelfGet(w http.ResponseWriter, r *http.Request, meta *requestMeta) {
	auth, ok := h.requireMachine(w, r, meta, cockpit.ScopeMachineReadSelf)
	if !ok {
		return
	}
	self, err := h.service.GetMachineSelf(r.Context(), auth)
	if err != nil {
		h.writeServiceError(w, meta, err)
		return
	}
	writeJSON(w, meta, http.StatusOK, self)
}

func (h *Handler) handleMachineSelfDelete(w http.ResponseWriter, r *http.Request, meta *requestMeta) {
	token, ok := extractBearer(r)
	if !ok {
		writeError(w, meta, http.StatusUnauthorized, "unauthorized")
		return
	}
	auth, alreadyDisconnected, err := h.service.AuthenticateMachineForDelete(r.Context(), token)
	if err != nil {
		h.writeServiceError(w, meta, err)
		return
	}
	meta.machineDigest = h.service.MachineLogDigest(auth.MachineID)
	if alreadyDisconnected {
		writeError(w, meta, http.StatusNotFound, "not_found")
		return
	}
	if err := h.service.DisconnectMachine(r.Context(), auth); err != nil {
		h.writeServiceError(w, meta, err)
		return
	}
	meta.status = http.StatusNoContent
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleSnapshotPut(w http.ResponseWriter, r *http.Request, meta *requestMeta) {
	auth, ok := h.requireMachine(w, r, meta, cockpit.ScopeSnapshotPublish)
	if !ok {
		return
	}
	if !h.checkRateLimit(w, r, meta, facade4cockpit.LimitSnapshot, auth.CredentialDigest) {
		return
	}
	if !strings.EqualFold(strings.TrimSpace(r.Header.Get("Content-Encoding")), "gzip") {
		writeError(w, meta, http.StatusBadRequest, "invalid_encoding")
		return
	}
	compressed, tooLarge, err := readBounded(r.Body, cockpit.MaxCompressedSnapshotBytes)
	if err != nil {
		writeError(w, meta, http.StatusBadRequest, "invalid_body")
		return
	}
	if tooLarge {
		writeError(w, meta, http.StatusRequestEntityTooLarge, "too_large")
		return
	}
	decoded, tooLarge, err := gunzipBounded(compressed, cockpit.MaxDecodedSnapshotBytes)
	if err != nil {
		writeError(w, meta, http.StatusBadRequest, "invalid_gzip")
		return
	}
	if tooLarge {
		writeError(w, meta, http.StatusRequestEntityTooLarge, "too_large")
		return
	}
	if !h.checkSchemaGate(w, meta, decoded) {
		return
	}
	var req cockpit.SnapshotRequest
	if err := cockpit.Decode(bytes.NewReader(decoded), cockpit.MaxDecodedSnapshotBytes, &req); err != nil {
		writeDecodeError(w, meta, decoded)
		return
	}
	// cockpit.Decode already ran req.Validate() (including cockpit.CheckLevel),
	// so PublishValidatedSnapshot avoids a redundant second validation pass.
	receipt, err := h.service.PublishValidatedSnapshot(r.Context(), auth, req)
	if err != nil {
		h.writeServiceError(w, meta, err)
		return
	}
	writeJSON(w, meta, http.StatusOK, receipt)
}

func (h *Handler) handleHeartbeatPost(w http.ResponseWriter, r *http.Request, meta *requestMeta) {
	auth, ok := h.requireMachine(w, r, meta, cockpit.ScopeHeartbeatWrite)
	if !ok {
		return
	}
	if !h.checkRateLimit(w, r, meta, facade4cockpit.LimitHeartbeat, auth.CredentialDigest) {
		return
	}
	body, ok := readBoundedBody(w, r, meta, cockpit.MaxResponseBytes)
	if !ok {
		return
	}
	if !h.checkSchemaGate(w, meta, body) {
		return
	}
	var req cockpit.HeartbeatRequest
	if err := cockpit.Decode(bytes.NewReader(body), cockpit.MaxResponseBytes, &req); err != nil {
		writeDecodeError(w, meta, body)
		return
	}
	if err := h.service.RecordHeartbeat(r.Context(), auth, req); err != nil {
		h.writeServiceError(w, meta, err)
		return
	}
	meta.status = http.StatusNoContent
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleSpacesGet(w http.ResponseWriter, r *http.Request, meta *requestMeta) {
	viewer, ok := h.requireViewer(w, r, meta)
	if !ok {
		return
	}
	if !h.checkRateLimit(w, r, meta, facade4cockpit.LimitFleetRead, viewer.UserID) {
		return
	}
	resp, err := h.service.ListViewerSpaces(r.Context(), viewer.UserID)
	if err != nil {
		h.writeServiceError(w, meta, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("Vary", "Authorization")
	writeJSON(w, meta, http.StatusOK, resp)
}

func (h *Handler) handleSpaceFleetGet(w http.ResponseWriter, r *http.Request, meta *requestMeta, spaceID string) {
	viewer, ok := h.requireViewer(w, r, meta)
	if !ok {
		return
	}
	if !h.checkRateLimit(w, r, meta, facade4cockpit.LimitFleetRead, viewer.UserID) {
		return
	}
	doc, err := h.service.GetSpaceFleet(r.Context(), viewer.UserID, spaceID)
	if err != nil {
		h.writeServiceError(w, meta, err)
		return
	}
	data, _ := json.Marshal(doc)
	sum := sha256.Sum256(data)
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("Vary", "Authorization")
	if ifNoneMatchMatches(r.Header.Values("If-None-Match"), etag) {
		meta.status = http.StatusNotModified
		w.WriteHeader(http.StatusNotModified)
		return
	}
	meta.status = http.StatusOK
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func parseSpaceFleetPath(path string) (string, bool) {
	rest, found := strings.CutPrefix(path, const4cockpit.PathSpaces+"/")
	if !found {
		return "", false
	}
	spaceID, found := strings.CutSuffix(rest, "/fleet")
	if !found || spaceID == "" || strings.Contains(spaceID, "/") {
		return "", false
	}
	return spaceID, true
}

func ifNoneMatchMatches(headers []string, etag string) bool {
	for _, header := range headers {
		rest := strings.TrimSpace(header)
		if rest == "*" {
			return true
		}
		for rest != "" {
			rest = strings.TrimLeft(rest, " \t,")
			if rest == "" {
				break
			}
			var token string
			if strings.HasPrefix(rest, `W/"`) || strings.HasPrefix(rest, `"`) {
				startQuote := strings.IndexByte(rest, '"')
				endQuote := strings.IndexByte(rest[startQuote+1:], '"')
				if endQuote < 0 {
					break
				}
				token = rest[:startQuote+1+endQuote+1]
				rest = rest[startQuote+1+endQuote+1:]
			} else if comma := strings.IndexByte(rest, ','); comma >= 0 {
				token = strings.TrimSpace(rest[:comma])
				rest = rest[comma+1:]
			} else {
				token = strings.TrimSpace(rest)
				rest = ""
			}
			if token == "*" || strings.TrimPrefix(token, "W/") == etag {
				return true
			}
		}
	}
	return false
}

func (h *Handler) requireViewer(w http.ResponseWriter, r *http.Request, meta *requestMeta) (facade4cockpit.ViewerInfo, bool) {
	if h.viewer == nil {
		writeError(w, meta, http.StatusUnauthorized, "unauthorized")
		return facade4cockpit.ViewerInfo{}, false
	}
	viewer, err := h.viewer.Viewer(r)
	if err != nil || !viewer.Authenticated || strings.TrimSpace(viewer.UserID) == "" {
		writeError(w, meta, http.StatusUnauthorized, "unauthorized")
		return facade4cockpit.ViewerInfo{}, false
	}
	return viewer, true
}

func (h *Handler) requireMachine(w http.ResponseWriter, r *http.Request, meta *requestMeta, scope cockpit.Scope) (*facade4cockpit.AuthMachine, bool) {
	token, ok := extractBearer(r)
	if !ok {
		writeError(w, meta, http.StatusUnauthorized, "unauthorized")
		return nil, false
	}
	auth, err := h.service.AuthenticateMachine(r.Context(), token, scope)
	if err != nil {
		h.writeServiceError(w, meta, err)
		return nil, false
	}
	meta.machineDigest = h.service.MachineLogDigest(auth.MachineID)
	return auth, true
}

func (h *Handler) checkRateLimit(w http.ResponseWriter, r *http.Request, meta *requestMeta, bucket facade4cockpit.LimitBucket, key string) bool {
	allowed, retryAfter, err := h.service.Limiter().Allow(r.Context(), bucket, key)
	if err != nil {
		writeError(w, meta, http.StatusInternalServerError, "internal_error")
		return false
	}
	if !allowed {
		seconds := int(math.Ceil(retryAfter.Seconds()))
		if seconds < 1 {
			seconds = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		writeError(w, meta, http.StatusTooManyRequests, "rate_limited")
		return false
	}
	return true
}

// checkSchemaGate scans all top-level keys using a streaming JSON decoder,
// matching "schema_version" case-insensitively and keeping the LAST match to
// agree with encoding/json, without allocating or unmarshaling nested values.
func (h *Handler) checkSchemaGate(w http.ResponseWriter, meta *requestMeta, body []byte) bool {
	version, found, syntaxErr := peekSchemaVersion(body)
	if syntaxErr {
		writeError(w, meta, http.StatusBadRequest, "invalid_json")
		return false
	}
	if !found {
		return true
	}
	minVersion := h.service.MinSchemaVersion()
	if version < minVersion || version > cockpit.SchemaVersion {
		writeJSON(w, meta, http.StatusUpgradeRequired, cockpit.SchemaUnsupported{
			MinimumSchemaVersion: minVersion,
		})
		return false
	}
	return true
}

func peekSchemaVersion(body []byte) (version int, found bool, syntaxErr bool) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return 0, false, true
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return 0, false, false
	}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return 0, false, true
		}
		key, _ := keyTok.(string)
		if strings.EqualFold(key, "schema_version") {
			valTok, err := dec.Token()
			if err != nil {
				return 0, false, true
			}
			if d, isDelim := valTok.(json.Delim); isDelim {
				if err := skipCompositeRemainder(dec, d); err != nil {
					return 0, false, true
				}
				found = false
				continue
			}
			num, ok := valTok.(json.Number)
			if !ok {
				found = false
				continue
			}
			parsed, err := strconv.Atoi(num.String())
			if err != nil {
				found = false
				continue
			}
			version = parsed
			found = true
			continue
		}
		if err := skipJSONValue(dec); err != nil {
			return 0, false, true
		}
	}
	// Consume the closing '}' so malformed trailing tokens inside the object are caught.
	if _, err := dec.Token(); err != nil {
		return 0, false, true
	}
	return version, found, false
}

func skipJSONValue(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if d, ok := tok.(json.Delim); ok {
		return skipCompositeRemainder(dec, d)
	}
	return nil
}

func skipCompositeRemainder(dec *json.Decoder, open json.Delim) error {
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		if d, ok := tok.(json.Delim); ok {
			switch d {
			case '{', '[':
				depth++
			case '}', ']':
				depth--
			}
		}
	}
	_ = open
	return nil
}

func (h *Handler) writeServiceError(w http.ResponseWriter, meta *requestMeta, err error) {
	switch {
	case errors.Is(err, facade4cockpit.ErrUnauthorized):
		writeError(w, meta, http.StatusUnauthorized, "unauthorized")
	case errors.Is(err, facade4cockpit.ErrUnknownCode):
		writeError(w, meta, http.StatusNotFound, "unknown_code")
	case errors.Is(err, facade4cockpit.ErrNotFound):
		writeError(w, meta, http.StatusNotFound, "not_found")
	case errors.Is(err, facade4cockpit.ErrPayloadTooLarge):
		writeError(w, meta, http.StatusRequestEntityTooLarge, "too_large")
	case errors.Is(err, facade4cockpit.ErrDetailExceedsMachine):
		writeError(w, meta, http.StatusUnprocessableEntity, "detail_exceeds_machine_level")
	case errors.Is(err, facade4cockpit.ErrTaskKeyMismatch):
		writeError(w, meta, http.StatusUnprocessableEntity, "task_key_id_mismatch")
	case errors.Is(err, facade4cockpit.ErrPersonalSpaceUnavailable):
		// A permanent data state (e.g. the user record names only a foreign,
		// mistyped or archived personal space), not a transient failure.
		writeError(w, meta, http.StatusConflict, "personal_space_unavailable")
	case errors.Is(err, facade4cockpit.ErrPersonalSpaceRequired):
		writeError(w, meta, http.StatusConflict, "personal_space_required")
	case errors.Is(err, facade4cockpit.ErrAccountUnavailable):
		writeError(w, meta, http.StatusConflict, "account_unavailable")
	case errors.Is(err, facade4cockpit.ErrInvalidSpace):
		writeError(w, meta, http.StatusUnprocessableEntity, "invalid_space")
	case errors.Is(err, facade4cockpit.ErrInvalidInput):
		writeError(w, meta, http.StatusUnprocessableEntity, "invalid_payload")
	case errors.Is(err, facade4cockpit.ErrForbidden):
		writeError(w, meta, http.StatusForbidden, "forbidden")
	case errors.Is(err, facade4cockpit.ErrGitHubAppNotConfigured):
		writeError(w, meta, http.StatusServiceUnavailable, "github_app_not_configured")
	case errors.Is(err, facade4cockpit.ErrGitHubCodeRejected):
		writeError(w, meta, http.StatusUnprocessableEntity, "github_code_rejected")
	case errors.Is(err, facade4cockpit.ErrInvalidWebhookSignature):
		writeError(w, meta, http.StatusUnauthorized, "invalid_signature")
	case errors.Is(err, facade4cockpit.ErrGitHubUpstream):
		writeError(w, meta, http.StatusBadGateway, "github_upstream_error")
	default:
		writeError(w, meta, http.StatusInternalServerError, "internal_error")
	}
}

func readBoundedBody(w http.ResponseWriter, r *http.Request, meta *requestMeta, limit int64) ([]byte, bool) {
	body, tooLarge, err := readBounded(r.Body, limit)
	if err != nil {
		writeError(w, meta, http.StatusBadRequest, "invalid_body")
		return nil, false
	}
	if tooLarge {
		writeError(w, meta, http.StatusRequestEntityTooLarge, "too_large")
		return nil, false
	}
	return body, true
}

func writeDecodeError(w http.ResponseWriter, meta *requestMeta, body []byte) {
	if !json.Valid(body) {
		writeError(w, meta, http.StatusBadRequest, "invalid_json")
		return
	}
	writeError(w, meta, http.StatusUnprocessableEntity, "invalid_payload")
}

func readBounded(reader io.Reader, limit int64) ([]byte, bool, error) {
	if reader == nil {
		return nil, false, io.ErrUnexpectedEOF
	}
	body, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(body)) > limit {
		return nil, true, nil
	}
	return body, false, nil
}

func gunzipBounded(compressed []byte, limit int64) ([]byte, bool, error) {
	gz, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = gz.Close() }()
	decoded, tooLarge, err := readBounded(gz, limit)
	if err != nil {
		return nil, false, err
	}
	if tooLarge {
		return nil, true, nil
	}
	return decoded, false, nil
}

func extractBearer(r *http.Request) (string, bool) {
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return "", false
	}
	scheme, token, found := strings.Cut(strings.TrimSpace(values[0]), " ")
	token = strings.TrimSpace(token)
	if !found || !strings.EqualFold(scheme, "Bearer") || token == "" || strings.ContainsAny(token, " \t\r\n") {
		return "", false
	}
	return token, true
}

// clientIP returns CF-Connecting-IP only when the request passed the Cloudflare
// origin-secret check; otherwise it uses RemoteAddr. X-Forwarded-For is never trusted.
func clientIP(r *http.Request) string {
	if OriginSecretVerified(r.Context()) {
		if cfIP := strings.TrimSpace(r.Header.Get(const4cockpit.HeaderCFConnectingIP)); cfIP != "" {
			return cfIP
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

func writeError(w http.ResponseWriter, meta *requestMeta, status int, code string) {
	writeJSON(w, meta, status, errorBody{Error: code})
}

func writeJSON(w http.ResponseWriter, meta *requestMeta, status int, payload any) {
	data, _ := json.Marshal(payload)
	meta.status = status
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}
