package api4desk

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"

	"github.com/sneat-co/desk/backend/dbo4desk"
	"github.com/sneat-co/desk/backend/facade4desk"
)

func (h *Handler) handleThemePreference(w http.ResponseWriter, r *http.Request, meta *requestMeta) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Authorization")
	if r.Method != http.MethodGet && r.Method != http.MethodPut {
		writeError(w, meta, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	viewer, ok := h.requireViewer(w, r, meta)
	if !ok || !h.checkRateLimit(w, r, meta, facade4desk.LimitFleetRead, viewer.UserID) {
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
	var theme dbo4desk.ThemePreference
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
