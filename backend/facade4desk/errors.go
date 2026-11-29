package facade4desk

import "errors"

// Domain sentinel errors mapped by api4desk to spec status codes.
var (
	ErrNotConfigured = errors.New("desk: service not configured")
	ErrUnauthorized  = errors.New("desk: unauthorized")
	ErrNotFound      = errors.New("desk: not found")
	// ErrPersonalSpaceUnavailable means a user's personal space is referenced
	// but missing, archived, deleted, or not a personal space owned by the user
	// alone: a data state, not a transient failure.
	ErrPersonalSpaceUnavailable = errors.New("desk: personal space unavailable")
	ErrUnknownCode              = errors.New("desk: unknown_code")
	ErrInvalidInput             = errors.New("desk: invalid input")
	ErrInvalidSpace             = errors.New("desk: invalid space")
	ErrDetailExceedsMachine     = errors.New("desk: detail exceeds machine level")
	ErrTaskKeyMismatch          = errors.New("desk: task_key_id mismatch")
	ErrPayloadTooLarge          = errors.New("desk: payload too large")
)
