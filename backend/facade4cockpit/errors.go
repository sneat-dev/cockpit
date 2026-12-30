package facade4cockpit

import "errors"

// Domain sentinel errors mapped by api4cockpit to spec status codes.
var (
	ErrNotConfigured = errors.New("cockpit: service not configured")
	ErrUnauthorized  = errors.New("cockpit: unauthorized")
	ErrNotFound      = errors.New("cockpit: not found")
	// ErrPersonalSpaceUnavailable means a user's personal space is referenced
	// but missing, archived, deleted, or not a personal space owned by the user
	// alone: a data state, not a transient failure.
	ErrPersonalSpaceUnavailable = errors.New("cockpit: personal space unavailable")
	ErrUnknownCode              = errors.New("cockpit: unknown_code")
	ErrInvalidInput             = errors.New("cockpit: invalid input")
	ErrInvalidSpace             = errors.New("cockpit: invalid space")
	ErrDetailExceedsMachine     = errors.New("cockpit: detail exceeds machine level")
	ErrTaskKeyMismatch          = errors.New("cockpit: task_key_id mismatch")
	ErrPayloadTooLarge          = errors.New("cockpit: payload too large")
	ErrForbidden                = errors.New("cockpit: forbidden")
	ErrGitHubAppNotConfigured   = errors.New("cockpit: github app not configured")
	// ErrGitHubCodeRejected means that a GitHub sign-in code was used before,
	// expired or never existed, so the user has to sign in again.
	ErrGitHubCodeRejected      = errors.New("cockpit: github sign-in code rejected")
	ErrInvalidWebhookSignature = errors.New("cockpit: invalid webhook signature")
	ErrGitHubUpstream          = errors.New("cockpit: github upstream error")
	// ErrPersonalSpaceRequired means that the user has no personal space and that
	// Cockpit may not create it for them: they have to create it in Sneat first.
	ErrPersonalSpaceRequired = errors.New("cockpit: personal space required")
	// ErrAccountUnavailable means that the signed-in user has no active Sneat
	// user record: it was never created, was merged, or is no longer active.
	ErrAccountUnavailable = errors.New("cockpit: account unavailable")
)
