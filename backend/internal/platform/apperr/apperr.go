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
	Field     string
	sentence  string
	locale    uitext.Locale
	developer string
	own       bool
}

func UserViolation(field string, m uitext.Message) FieldViolation {
	return FieldViolation{Field: field, sentence: m.String(), locale: m.Lang()}
}

func DeveloperViolation(field, message string) FieldViolation {
	return FieldViolation{Field: field, developer: message}
}

func LegacyViolation(field, sentence string) FieldViolation {
	return FieldViolation{Field: field, sentence: sentence, locale: uitext.ZhTW}
}

func (v FieldViolation) Sentence() (string, uitext.Locale, bool) {
	return v.sentence, v.locale, v.sentence != ""
}

func (v FieldViolation) Message() string {
	if v.sentence != "" {
		return v.sentence
	}
	return v.developer
}

func (v FieldViolation) SameText(o FieldViolation) bool {
	return v.sentence == o.sentence && v.locale == o.locale && v.developer == o.developer
}

func IndexedField(field string, i int) string { return fmt.Sprintf("%s[%d]", field, i) }

type audience int

const (
	audienceLegacy audience = iota
	audienceUser
	audienceDeveloper
)

type Error struct {
	kind       Kind
	Message    string
	Reason     Reason
	violations []FieldViolation
	RetryAfter time.Duration
	Metadata   map[string]string
	locale     uitext.Locale
	audience   audience
}

func (e *Error) Locale() uitext.Locale {
	if e.locale == "" {
		return uitext.ZhTW
	}
	return e.locale
}

func (e *Error) UserSentence() (string, uitext.Locale, bool) {
	switch e.audience {
	case audienceUser:
	case audienceLegacy:
		if e.Reason != (Reason{}) {
			return "", "", false
		}
	case audienceDeveloper:
		return "", "", false
	}
	return e.Message, e.Locale(), e.Message != ""
}

func ForUser(kind Kind, m uitext.Message) *Error {
	e := &Error{kind: kind, Message: m.String(), locale: m.Lang(), audience: audienceUser}
	if kind == KindVersionConflict {
		e.Reason = ReasonVersionConflict
	}
	return e
}

func DeveloperOnly(kind Kind, message string) *Error {
	e := &Error{kind: kind, Message: message, audience: audienceDeveloper}
	if kind == KindVersionConflict {
		return e.WithReason(ReasonVersionConflict)
	}
	return e
}

func newError(kind Kind, format string, args []any) *Error {
	e := &Error{kind: kind, Message: fmt.Sprintf(format, args...)}
	for _, a := range args {
		if m, ok := a.(uitext.Message); ok {
			e.locale = m.Lang()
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
	if !testing.Testing() || e.Reason == (Reason{}) || e.audience == audienceUser {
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

func (e *Error) WithRetryAfter(d time.Duration) *Error {
	e.RetryAfter = d
	return e
}

func (e *Error) On(fields ...string) *Error {
	out := *e
	out.violations = slices.Clone(e.violations)
	for _, f := range fields {
		out.violations = append(out.violations, FieldViolation{Field: f, own: true})
	}
	return &out
}

func (e *Error) WithViolations(violations ...FieldViolation) *Error {
	out := *e
	out.violations = append(slices.Clone(e.violations), violations...)
	return &out
}

func (e *Error) ViolationFor(field string) FieldViolation {
	if sentence, locale, ok := e.UserSentence(); ok {
		return FieldViolation{Field: field, sentence: sentence, locale: locale}
	}
	return FieldViolation{Field: field, developer: e.Message}
}

func (e *Error) ForwardAsInvalidInput(violations ...FieldViolation) *Error {
	out := &Error{kind: KindInvalidInput, Message: e.Message, locale: e.locale, violations: slices.Clone(violations), audience: audienceDeveloper}
	if _, _, ok := e.UserSentence(); ok {
		out.audience = e.audience
	}
	return out
}

func (e *Error) FieldViolations() []FieldViolation {
	out := slices.Clone(e.violations)
	for i, v := range out {
		if v.own {
			out[i] = e.ViolationFor(v.Field)
		}
	}
	return out
}

func (e *Error) Kind() Kind { return e.kind }

func (e *Error) Error() string { return e.kind.String() + ": " + e.Message }

func (e *Error) Cause() error { return errors.New(e.Message) }

func InvalidInput(format string, args ...any) *Error {
	return newError(KindInvalidInput, format, args)
}

func InvalidInputOn(fields []string, format string, args ...any) *Error {
	return InvalidInput(format, args...).On(fields...)
}

func InvalidInputFields(violations []FieldViolation, format string, args ...any) *Error {
	return InvalidInput(format, args...).WithViolations(violations...)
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
