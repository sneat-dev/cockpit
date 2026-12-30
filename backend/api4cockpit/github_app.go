package api4cockpit

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/sneat-dev/cockpit/backend/const4cockpit"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
)

func (h *Handler) handleGitHubWebhook(w http.ResponseWriter, r *http.Request, meta *requestMeta) {
	if r.Method != http.MethodPost {
		writeError(w, meta, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	body, ok := readBoundedBody(w, r, meta, const4cockpit.MaxGitHubWebhookBytes)
	if !ok {
		return
	}
	eventType := r.Header.Get(const4cockpit.HeaderGitHubEvent)
	deliveryID := r.Header.Get(const4cockpit.HeaderGitHubDelivery)
	signature := r.Header.Get(const4cockpit.HeaderGitHubSignature256)

	res, err := h.service.HandleGitHubWebhook(r.Context(), eventType, deliveryID, signature, body)
	if err != nil {
		h.writeServiceError(w, meta, err)
		return
	}
	if !res.Handled {
		h.logger.InfoContext(r.Context(), "cockpit github webhook discarded",
			"event_type", sanitizeLogValue(res.EventType, 64),
			"action", sanitizeLogValue(res.Action, 64),
			"delivery_id", sanitizeLogValue(deliveryID, 64),
		)
	}
	writeJSON(w, meta, http.StatusOK, map[string]bool{"ok": true})
}

func sanitizeLogValue(v string, maxLen int) string {
	v = strings.TrimSpace(v)
	v = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, v)
	if len(v) > maxLen {
		// Do not leave half of a multi-byte character at the cut.
		return strings.ToValidUTF8(v[:maxLen], "")
	}
	return v
}

func (h *Handler) handleGitHubInstallations(w http.ResponseWriter, r *http.Request, meta *requestMeta) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Authorization")
	if r.Method != http.MethodGet {
		writeError(w, meta, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	viewer, ok := h.requireViewer(w, r, meta)
	if !ok || !h.checkRateLimit(w, r, meta, facade4cockpit.LimitFleetRead, viewer.UserID) {
		return
	}
	resp, err := h.service.ListGitHubInstallations(r.Context(), viewer.UserID)
	if err != nil {
		h.writeServiceError(w, meta, err)
		return
	}
	writeJSON(w, meta, http.StatusOK, resp)
}

func (h *Handler) handleGitHubInstallationsLink(w http.ResponseWriter, r *http.Request, meta *requestMeta) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Authorization")
	if r.Method != http.MethodPost {
		writeError(w, meta, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	viewer, ok := h.requireViewer(w, r, meta)
	if !ok || !h.checkRateLimit(w, r, meta, facade4cockpit.LimitApprovalUser, viewer.UserID) {
		return
	}
	body, ok := readBoundedBody(w, r, meta, 512)
	if !ok {
		return
	}
	var req struct {
		InstallationID int64  `json:"installation_id"`
		Code           string `json:"code"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.Decode(new(any)) != io.EOF {
		writeDecodeError(w, meta, body)
		return
	}
	inst, err := h.service.LinkGitHubInstallation(r.Context(), viewer.UserID, req.InstallationID, req.Code)
	if err != nil {
		h.writeServiceError(w, meta, err)
		return
	}
	inst.LinkedUserIDs = nil
	writeJSON(w, meta, http.StatusOK, inst)
}

func (h *Handler) handleGitHubRepositories(w http.ResponseWriter, r *http.Request, meta *requestMeta) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Authorization")
	if r.Method != http.MethodGet {
		writeError(w, meta, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	viewer, ok := h.requireViewer(w, r, meta)
	if !ok || !h.checkRateLimit(w, r, meta, facade4cockpit.LimitFleetRead, viewer.UserID) {
		return
	}
	resp, err := h.service.ListGitHubRepositories(r.Context(), viewer.UserID)
	if err != nil {
		h.writeServiceError(w, meta, err)
		return
	}
	writeJSON(w, meta, http.StatusOK, resp)
}

func (h *Handler) handleGitHubRepoBranches(w http.ResponseWriter, r *http.Request, meta *requestMeta, owner, repo string) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Authorization")
	if r.Method != http.MethodGet {
		writeError(w, meta, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	viewer, ok := h.requireViewer(w, r, meta)
	if !ok || !h.checkRateLimit(w, r, meta, facade4cockpit.LimitFleetRead, viewer.UserID) {
		return
	}
	page := 1
	if rawPage := strings.TrimSpace(r.URL.Query().Get("page")); rawPage != "" {
		parsed, err := strconv.Atoi(rawPage)
		if err != nil || parsed < 1 {
			writeError(w, meta, http.StatusBadRequest, "invalid_page")
			return
		}
		page = parsed
	}
	resp, err := h.service.ListGitHubRepoBranches(r.Context(), viewer.UserID, owner, repo, page)
	if err != nil {
		h.writeServiceError(w, meta, err)
		return
	}
	writeJSON(w, meta, http.StatusOK, resp)
}

func parseGitHubRepoBranchesPath(path string) (owner, repo string, ok bool) {
	rest, found := strings.CutPrefix(path, const4cockpit.PathGitHubReposPrefix)
	if !found {
		return "", "", false
	}
	parts := strings.Split(rest, "/")
	if len(parts) != 3 || parts[2] != "branches" || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}
