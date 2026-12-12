package relay

import "fmt"

// Error is a relay refusal: the HTTP status and the protocol error code from the
// response body ("" when the body was not a protocol error).
type Error struct {
	Status int
	Code   string
}

func (e *Error) Error() string { return fmt.Sprintf("relay: %d %s", e.Status, e.Code) }

// Is matches the sentinel errors below by protocol code, so errors.Is(err, ErrUnauthorized) works.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Status == 0 && t.Code == e.Code && e.Code != ""
}

// Sentinels for errors.Is; they match any *Error with the same code.
var (
	ErrNotConfigured   = &Error{Code: "relay_not_configured"}
	ErrBadTarget       = &Error{Code: "bad_target"}
	ErrUnauthorized    = &Error{Code: "unauthorized"}
	ErrForbiddenTarget = &Error{Code: "forbidden_target"}
	ErrConnectFailed   = &Error{Code: "connect_failed"}
)
