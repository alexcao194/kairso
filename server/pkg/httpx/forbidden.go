package httpx

import "errors"

// ForbiddenError is a refusal by policy (disabled account, sign-up not allowed, quota reached).
// Handlers answer it with 403 and its message, whichever feature raised it.
type ForbiddenError struct{ Msg string }

func (e *ForbiddenError) Error() string { return e.Msg }

// Forbidden builds a ForbiddenError.
func Forbidden(msg string) error { return &ForbiddenError{Msg: msg} }

// AsForbidden reports whether err is (or wraps) a ForbiddenError, and its message.
func AsForbidden(err error) (string, bool) {
	var fe *ForbiddenError
	if errors.As(err, &fe) {
		return fe.Msg, true
	}
	return "", false
}
