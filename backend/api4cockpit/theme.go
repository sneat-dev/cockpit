package api4cockpit

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"

	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
)

func (h *Handler) handleThemePreference(w http.ResponseWriter, r *http.Request, meta *requestMeta) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Authorization")
	if r.Method != http.MethodGet && r.Method != http.MethodPut {
		writeError(w, meta, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	viewer, ok := h.requireViewer(w, r, meta)
	if !ok || !h.checkRateLimit(w, r, meta, facade4cockpit.LimitFleetRead, viewer.UserID) {
		return
	}
	if r.Method == http.MethodGet {
		theme, err := h.service.GetThemePreference(r.Context(), viewer.UserID)
		if err != nil {
			h.writeServiceError(w, meta, err)
			return
		}
		writeJSON(w, meta, http.StatusOK, theme)
		return
	}
	body, ok := readBoundedBody(w, r, meta, 128)
	if !ok {
		return
	}
	var theme dbo4cockpit.ThemePreference
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&theme) != nil || decoder.Decode(new(any)) != io.EOF || !theme.Valid() {
		writeError(w, meta, http.StatusBadRequest, "invalid_theme")
		return
	}
	if err := h.service.SetThemePreference(r.Context(), viewer.UserID, theme); err != nil {
		h.writeServiceError(w, meta, err)
		return
	}
	writeJSON(w, meta, http.StatusOK, theme)
}
