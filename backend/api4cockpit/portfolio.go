package api4cockpit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
)

func (h *Handler) handlePortfolio(w http.ResponseWriter, r *http.Request, meta *requestMeta) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Authorization")
	if r.Method != http.MethodPost {
		writeError(w, meta, 405, "method_not_allowed")
		return
	}
	v, ok := h.requireViewer(w, r, meta)
	if !ok || !h.checkRateLimit(w, r, meta, facade4cockpit.LimitPortfolio, "user:"+v.UserID) {
		return
	}
	body, ok := readBoundedBody(w, r, meta, 1024)
	if !ok {
		return
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	var in facade4cockpit.PortfolioRequest
	if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF {
		writeError(w, meta, 400, "invalid_portfolio")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	result, err := h.service.Portfolio(ctx, v, in)
	h.writePortfolio(w, meta, result, err)
}

func (h *Handler) writePortfolio(w http.ResponseWriter, meta *requestMeta, result facade4cockpit.PortfolioSnapshot, err error) {
	switch {
	case err == nil:
		writeJSON(w, meta, 200, result)
	case errors.Is(err, facade4cockpit.ErrPortfolioRate):
		wait := int64(60)
		var backoff *facade4cockpit.PortfolioBackoff
		if errors.As(err, &backoff) {
			wait = backoff.Seconds
		}
		w.Header().Set("Retry-After", strconv.FormatInt(wait, 10))
		writeError(w, meta, http.StatusTooManyRequests, "rate_limited")
	case errors.Is(err, facade4cockpit.ErrPortfolioChanged):
		writeError(w, meta, 409, "portfolio_changed")
	case errors.Is(err, facade4cockpit.ErrPayloadTooLarge):
		writeError(w, meta, 413, "portfolio_limit")
	case errors.Is(err, facade4cockpit.ErrGitHubUpstream), errors.Is(err, facade4cockpit.ErrGitHubAppNotConfigured):
		writeError(w, meta, 503, "github_unavailable")
	default:
		h.writeServiceError(w, meta, err)
	}
}
