package facade4console

import "errors"

// Domain sentinel errors mapped by api4console to spec status codes.
var (
	ErrNotConfigured = errors.New("console: service not configured")
	ErrUnauthorized  = errors.New("console: unauthorized")
	ErrNotFound      = errors.New("console: not found")
	// ErrPersonalSpaceUnavailable means a user's personal space is referenced
	// but missing, archived, deleted, or not a personal space owned by the user
	// alone: a data state, not a transient failure.
	ErrPersonalSpaceUnavailable = errors.New("console: personal space unavailable")
	ErrUnknownCode              = errors.New("console: unknown_code")
	ErrInvalidInput             = errors.New("console: invalid input")
	ErrInvalidSpace             = errors.New("console: invalid space")
	ErrDetailExceedsMachine     = errors.New("console: detail exceeds machine level")
	ErrTaskKeyMismatch          = errors.New("console: task_key_id mismatch")
	ErrPayloadTooLarge          = errors.New("console: payload too large")
)
