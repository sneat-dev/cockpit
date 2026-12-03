package api4desk

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/sneat-co/desk/backend/dbo4desk"
	"github.com/sneat-co/desk/backend/facade4desk"
)

func (h *Handler) handleSavedRepositories(w http.ResponseWriter, r *http.Request, meta *requestMeta) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Authorization")
	switch r.Method {
	case http.MethodGet, http.MethodPut, http.MethodDelete:
	default:
		writeError(w, meta, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	viewer, ok := h.requireViewer(w, r, meta)
	if !ok || !h.checkRateLimit(w, r, meta, facade4desk.LimitFleetRead, viewer.UserID) {
		return
	}
	var list dbo4desk.SavedRepositories
	var err error
	if r.Method == http.MethodGet {
		list, err = h.service.GetSavedRepositories(r.Context(), viewer.UserID)
	} else {
		var ref dbo4desk.SavedRepository
		if r.Method == http.MethodPut {
			body, ok := readBoundedBody(w, r, meta, 512)
			if !ok {
				return
			}
			d := json.NewDecoder(bytes.NewReader(body))
			d.DisallowUnknownFields()
			if d.Decode(&ref) != nil || d.Decode(new(any)) != io.EOF {
				writeError(w, meta, http.StatusBadRequest, "invalid_repository")
				return
			}
		} else {
			q := r.URL.Query()
			if len(q) != 3 || len(q["host"]) != 1 || len(q["org"]) != 1 || len(q["repo"]) != 1 {
				writeError(w, meta, http.StatusBadRequest, "invalid_repository")
				return
			}
			ref = dbo4desk.SavedRepository{Host: q.Get("host"), Org: q.Get("org"), Repo: q.Get("repo")}
		}
		list, err = h.service.ChangeSavedRepository(r.Context(), viewer.UserID, ref, r.Method == http.MethodPut)
	}
	if errors.Is(err, facade4desk.ErrInvalidInput) {
		writeError(w, meta, http.StatusBadRequest, "invalid_repository")
		return
	}
	if errors.Is(err, facade4desk.ErrSavedRepositoriesLimit) {
		writeError(w, meta, http.StatusConflict, "repository_limit")
		return
	}
	if err != nil {
		h.writeServiceError(w, meta, err)
		return
	}
	writeJSON(w, meta, http.StatusOK, list)
}
