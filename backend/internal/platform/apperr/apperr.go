package apperr

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
	"unicode"

	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Kind int

const (
	KindInternal Kind = iota

	KindInvalidInput

	KindNotFound

	KindVersionConflict

	KindAlreadyExists

	KindFailedPrecondition

	KindUnauthenticated

	KindPermissionDenied

	KindUnavailable

	KindResourceExhausted
)

func (k Kind) String() string {
	switch k {
	case KindInvalidInput:
		return "invalid_input"
	case KindNotFound:
		return "not_found"
	case KindVersionConflict:
		return "version_conflict"
	case KindAlreadyExists:
		return "already_exists"
	case KindFailedPrecondition:
		return "failed_precondition"
	case KindUnauthenticated:
		return "unauthenticated"
	case KindPermissionDenied:
		return "permission_denied"
	case KindUnavailable:
		return "unavailable"
	case KindResourceExhausted:
		return "resource_exhausted"
	case KindInternal:
		return "internal"
	default:
		return "internal"
	}
}

type Reason struct{ name string }

func (r Reason) String() string { return r.name }

func Reasons() []Reason { return slices.Clone(allReasons) }

type FieldViolation struct {
	Field   string
	Message string
}

func IndexedField(field string, i int) string { return fmt.Sprintf("%s[%d]", field, i) }

type Error struct {
	kind       Kind
	Message    string
	Reason     Reason
	violations []FieldViolation
	RetryAfter time.Duration
	Metadata   map[string]string
	locale     uitext.Locale
}

func (e *Error) Locale() uitext.Locale {
	if e.locale == "" {
		return uitext.ZhTW
	}
	return e.locale
}

func newError(kind Kind, format string, args []any) *Error {
	e := &Error{kind: kind, Message: fmt.Sprintf(format, args...)}
	for _, a := range args {
		if m, ok := a.(uitext.Message); ok {
			e.locale = m.Locale
			break
		}
	}
	return e
}

func (e *Error) WithReason(r Reason) *Error {
	e.Reason = r
	e.AssertDeveloperMessage()
	return e
}

func (e *Error) AssertDeveloperMessage() {
	if !testing.Testing() || e.Reason == (Reason{}) {
		return
	}
	for _, r := range e.Message {
		if unicode.Is(unicode.Han, r) {
			panic(fmt.Sprintf("apperr: reason %s carries a message with Han text %q; the user sentence belongs to the reason, write an English developer message", e.Reason, e.Message))
		}
	}
}

func (e *Error) WithMetadata(key, value string) *Error {
	if e.Metadata == nil {
		e.Metadata = map[string]string{}
	}
	e.Metadata[key] = value
	return e
}

func (e *Error) FieldViolations() []FieldViolation { return slices.Clone(e.violations) }

func (e *Error) Kind() Kind { return e.kind }

func (e *Error) Error() string { return e.kind.String() + ": " + e.Message }

func InvalidInput(format string, args ...any) *Error {
	return newError(KindInvalidInput, format, args)
}

func InvalidInputOn(fields []string, format string, args ...any) *Error {
	e := InvalidInput(format, args...)
	for _, f := range fields {
		e.violations = append(e.violations, FieldViolation{Field: f, Message: e.Message})
	}
	return e
}

func InvalidInputFields(violations []FieldViolation, format string, args ...any) *Error {
	e := InvalidInput(format, args...)
	e.violations = slices.Clone(violations)
	return e
}

func NotFound(format string, args ...any) *Error {
	return newError(KindNotFound, format, args)
}

func VersionConflict(format string, args ...any) *Error {
	return newError(KindVersionConflict, format, args).WithReason(ReasonVersionConflict)
}

func AlreadyExists(format string, args ...any) *Error {
	return newError(KindAlreadyExists, format, args)
}

func FailedPrecondition(format string, args ...any) *Error {
	return newError(KindFailedPrecondition, format, args)
}

func Unauthenticated(format string, args ...any) *Error {
	return newError(KindUnauthenticated, format, args)
}

func PermissionDenied(format string, args ...any) *Error {
	return newError(KindPermissionDenied, format, args)
}

func Unavailable(format string, args ...any) *Error {
	return newError(KindUnavailable, format, args)
}

func ResourceExhausted(retryAfter time.Duration, format string, args ...any) *Error {
	e := newError(KindResourceExhausted, format, args)
	e.RetryAfter = retryAfter
	return e
}

func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.kind
	}
	return KindInternal
}

func WithCause(public, cause error) error {
	if cause == nil {
		return public
	}
	return &causedError{public: public, cause: cause}
}

type causedError struct{ public, cause error }

func (e *causedError) Error() string { return e.public.Error() + "：" + e.cause.Error() }
func (e *causedError) Unwrap() error { return e.public }
