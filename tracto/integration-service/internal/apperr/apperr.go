// Package apperr defines the service's error codes and the redaction of secrets from messages.
package apperr

import (
	"errors"
	"net/http"
	"sort"
	"strings"
)

const (
	AuthFailed      = "AUTH_FAILED"
	MailUnreachable = "MAIL_UNREACHABLE"
	PathNotAllowed  = "PATH_NOT_ALLOWED"
	MailSendFailed  = "MAIL_SEND_FAILED"
	InvalidRequest  = "INVALID_REQUEST"
	NotFound        = "NOT_FOUND"
	Internal        = "INTERNAL"
)

// Error is a failure with a code the caller can act on.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// New returns an Error.
func New(code, msg string) *Error { return &Error{Code: code, Message: msg} }

// Status maps a code to its HTTP status.
func Status(code string) int {
	switch code {
	case AuthFailed:
		return http.StatusUnauthorized
	case MailUnreachable:
		return http.StatusBadGateway
	case PathNotAllowed:
		return http.StatusForbidden
	case MailSendFailed:
		return http.StatusBadGateway
	case InvalidRequest:
		return http.StatusBadRequest
	case NotFound:
		return http.StatusNotFound
	}
	return http.StatusInternalServerError
}

// Of returns the code and message of err; an error that is not an *Error is INTERNAL with a
// generic message (its text is never passed on).
func Of(err error) (code, msg string) {
	var e *Error
	if errors.As(err, &e) {
		return e.Code, e.Message
	}
	return Internal, "internal error"
}

// Redact replaces every secret in s with ****. Secrets shorter than 3 characters are ignored so
// that an empty or trivial value does not mangle the text.
func Redact(s string, secrets []string) string {
	list := make([]string, 0, len(secrets))
	for _, x := range secrets {
		if len(x) >= 3 {
			list = append(list, x)
		}
	}
	sort.Slice(list, func(i, j int) bool { return len(list[i]) > len(list[j]) })
	for _, x := range list {
		s = strings.ReplaceAll(s, x, "****")
	}
	return s
}
