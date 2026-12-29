package api4cockpit

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
	"github.com/sneat-dev/cockpit/backend/messageboard"
)

// MessageBoardPrefix is the authenticated, space-scoped pilot route.
var (
	boardQueryValue  = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
	boardWaitSeconds = regexp.MustCompile(`^[0-9]{1,2}$`)
)

const MessageBoardPrefix = "/v0/cockpit/messageboard/"

func (h *Handler) handleMessageBoard(w http.ResponseWriter, r *http.Request, meta *requestMeta) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Authorization")
	if h.messageBoard == nil {
		writeError(w, meta, http.StatusServiceUnavailable, "unavailable")
		return
	}
	credential, ok := extractBearer(r)
	if !ok {
		writeError(w, meta, http.StatusUnauthorized, "denied")
		return
	}
	allowed, retryAfter, limitErr := h.boardLimiter.Allow(r.Context(), facade4cockpit.LimitFleetRead, clientIP(r))
	if limitErr != nil {
		writeError(w, meta, http.StatusServiceUnavailable, "unavailable")
		return
	}
	if !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(retryAfter.Round(time.Second).Seconds()))))
		writeError(w, meta, http.StatusTooManyRequests, "rate_limited")
		return
	}
	segments := strings.Split(strings.TrimPrefix(r.URL.Path, MessageBoardPrefix), "/")
	if len(segments) < 2 || len(segments) > 4 {
		writeError(w, meta, http.StatusNotFound, "not_found")
		return
	}
	space, route := segments[0], segments[1]
	ctx := messageboard.WithSessionAssertion(r.Context(), r.Header.Values("X-WB-Session-ID"))
	var result messageboard.Result
	var err error
	query, queryErr := url.ParseQuery(r.URL.RawQuery)
	allowedQuery := ""
	if r.Method == http.MethodGet {
		switch {
		case len(segments) == 2 && route == "history":
			allowedQuery = " session page "
		case len(segments) == 2 || len(segments) == 3:
			allowedQuery = " page "
		case len(segments) == 4 && segments[3] == "wait":
			allowedQuery = " timeout "
		}
	}
	for name, values := range query {
		if len(values) != 1 || !strings.Contains(allowedQuery, " "+name+" ") || len(values[0]) > 1024 || !boardQueryValue.MatchString(values[0]) {
			queryErr = messageboard.ErrInvalid
		}
	}
	if queryErr != nil {
		writeError(w, meta, http.StatusBadRequest, "invalid_request")
		return
	}
	switch {
	case r.Method == http.MethodGet && len(segments) == 2 && (route == "pending" || route == "history" || route == "inbox"):
		result, err = h.messageBoard.List(ctx, space, credential, route, query.Get("session"), query.Get("page"))
	case r.Method == http.MethodGet && route == "threads" && len(segments) == 3:
		result, err = h.messageBoard.List(ctx, space, credential, "thread", segments[2], query.Get("page"))
	case r.Method == http.MethodGet && route == "threads" && len(segments) == 4 && segments[3] == "wait":
		seconds, parseErr := strconv.Atoi(query.Get("timeout"))
		if parseErr != nil || !boardWaitSeconds.MatchString(query.Get("timeout")) || seconds > 25 {
			err = messageboard.ErrInvalid
		} else {
			result, err = h.messageBoard.WaitDecision(ctx, space, credential, segments[2], time.Duration(seconds)*time.Second)
		}
	case r.Method == http.MethodPost && (route == "ask" && len(segments) == 2 || route == "threads" && len(segments) == 4 && segments[3] != "ask"):
		var in messageboard.Input
		data, ok := readBoundedBody(w, r, meta, 400*1024)
		if !ok {
			return
		}
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		if !utf8.Valid(data) || decoder.Decode(&in) != nil || decoder.Decode(new(any)) != io.EOF {
			err = messageboard.ErrInvalid
		} else if route == "ask" {
			result, err = h.messageBoard.Mutate(ctx, space, credential, "ask", "", in)
		} else {
			result, err = h.messageBoard.Mutate(ctx, space, credential, segments[3], segments[2], in)
		}
	default:
		writeError(w, meta, http.StatusNotFound, "not_found")
		return
	}
	status := http.StatusOK
	switch {
	case err == nil:
	case errors.Is(err, messageboard.ErrDenied):
		status, result.Error = http.StatusForbidden, "denied"
	case errors.Is(err, messageboard.ErrConflict):
		status, result.Error = http.StatusConflict, "conflict"
	case errors.Is(err, messageboard.ErrStale):
		status, result.Error = http.StatusConflict, "stale"
	case errors.Is(err, messageboard.ErrInvalid):
		status, result.Error = http.StatusBadRequest, "invalid_request"
	case errors.Is(err, messageboard.ErrCapacity):
		status, result.Error = http.StatusTooManyRequests, "capacity"
	default:
		status, result.Error = http.StatusServiceUnavailable, "unavailable"
	}
	writeJSON(w, meta, status, result)
}
