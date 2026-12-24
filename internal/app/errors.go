package app

import (
	"net/http"
	"time"
)

// Error is an expected failure that is shown to the client.
type Error struct {
	Status     int
	Code       string
	Message    string
	Field      string         // for "validation"
	RetryAfter time.Duration  // for "rate_limited"
	Details    map[string]any // extra members of the error object
}

func (e *Error) Error() string { return e.Message }

// Is matches on the code, so errors.Is works with the variables below.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Code == e.Code
}

var (
	ErrUnauthorized           = &Error{Status: http.StatusUnauthorized, Code: "unauthorized", Message: "Sign in to continue."}
	ErrPasswordChangeRequired = &Error{Status: http.StatusForbidden, Code: "password_change_required", Message: "Choose a new password first."}
	ErrForbidden              = &Error{Status: http.StatusForbidden, Code: "forbidden", Message: "You are not allowed to do this."}
	ErrNotFound               = &Error{Status: http.StatusNotFound, Code: "not_found", Message: "Not found."}
	ErrTooLarge               = &Error{Status: http.StatusRequestEntityTooLarge, Code: "too_large", Message: "The request is too large."}

	ErrSetupDone          = &Error{Status: http.StatusConflict, Code: "setup_done", Message: "Setup is already complete."}
	ErrInvalidSetupToken  = &Error{Status: http.StatusForbidden, Code: "invalid_setup_token", Message: "The setup token is wrong. The current one is in the server log."}
	ErrRegistrationClosed = &Error{Status: http.StatusForbidden, Code: "registration_closed", Message: "Registration is closed."}
	ErrUsernameTaken      = &Error{Status: http.StatusConflict, Code: "username_taken", Message: "This username is taken."}
	ErrInvalidCredentials = &Error{Status: http.StatusUnauthorized, Code: "invalid_credentials", Message: "Wrong username or password."}
	ErrTempExpired        = &Error{Status: http.StatusForbidden, Code: "temporary_password_expired", Message: "This temporary password has expired. Ask an administrator for a new one."}
	ErrWrongPassword      = &Error{Status: http.StatusForbidden, Code: "wrong_password", Message: "The current password is wrong."}
	ErrLastAdmin          = &Error{Status: http.StatusConflict, Code: "last_admin", Message: "The last enabled administrator must stay."}
	ErrModifySelf         = &Error{Status: http.StatusConflict, Code: "cannot_modify_self", Message: "You cannot disable or delete your own account."}

	ErrInvalidToken      = &Error{Status: http.StatusUnauthorized, Code: "invalid_token", Message: "This API token is invalid, expired or revoked."}
	ErrTokenNotAllowed   = &Error{Status: http.StatusForbidden, Code: "token_not_allowed", Message: "API tokens cannot be used here."}
	ErrInsufficientScope = &Error{Status: http.StatusForbidden, Code: "insufficient_scope", Message: "This API token does not have the required scope."}
	ErrTokenLimit        = &Error{Status: http.StatusConflict, Code: "token_limit", Message: "You already have 20 API tokens. Revoke one first."}

	// Not 408: browsers may repeat such a request by themselves.
	ErrUploadTooSlow   = &Error{Status: http.StatusBadRequest, Code: "upload_too_slow", Message: "The upload stopped or was too slow."}
	ErrUserQuota       = &Error{Status: http.StatusConflict, Code: "user_quota_exceeded", Message: "Your storage is full."}
	ErrServerQuota     = &Error{Status: http.StatusConflict, Code: "server_quota_exceeded", Message: "The storage of this server is full."}
	ErrSealLimit       = &Error{Status: http.StatusConflict, Code: "seal_limit", Message: "You already have 1000 active seals. Burn one first."}
	ErrSealBurned      = &Error{Status: http.StatusConflict, Code: "seal_burned", Message: "This seal is burned."}
	ErrSealUnavailable = &Error{Status: http.StatusNotFound, Code: "seal_unavailable", Message: "This seal cannot be opened."}
	ErrTicketUsed      = Invalid("ticket", "This ticket belongs to another seal. Choose a new random one.")
	ErrLoginRequired   = &Error{Status: http.StatusUnauthorized, Code: "login_required", Message: "Sign in to open this seal."}
)

func BadRequest(message string) *Error {
	return &Error{Status: http.StatusBadRequest, Code: "bad_request", Message: message}
}

func Invalid(field, message string) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: "validation", Message: message, Field: field}
}

func RateLimited(retryAfter time.Duration) *Error {
	return &Error{Status: http.StatusTooManyRequests, Code: "rate_limited", Message: "Too many attempts. Try again later.", RetryAfter: retryAfter}
}
