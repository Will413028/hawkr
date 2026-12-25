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
	sentence  uitext.Message
	developer string
	own       bool
}

func UserViolation(field string, m uitext.Message) FieldViolation {
	return FieldViolation{Field: field, sentence: m, developer: m.Key()}
}

func DeveloperViolation(field, message string) FieldViolation {
	return FieldViolation{Field: field, developer: message}
}

func (v FieldViolation) Sentence() (uitext.Message, bool) {
	return v.sentence, v.sentence.String() != ""
}

func (v FieldViolation) DeveloperMessage() string { return v.developer }

func (v FieldViolation) SameText(o FieldViolation) bool {
	return v.sentence == o.sentence && v.developer == o.developer
}

func IndexedField(field string, i int) string { return fmt.Sprintf("%s[%d]", field, i) }

type Error struct {
	kind       Kind
	sentence   uitext.Message
	developer  string
	Reason     Reason
	violations []FieldViolation
	RetryAfter time.Duration
	Metadata   map[string]string
}

func (e *Error) DeveloperMessage() string { return e.developer }

func (e *Error) UserSentence() (uitext.Message, bool) {
	return e.sentence, e.sentence.String() != ""
}

func ForUser(kind Kind, m uitext.Message) *Error {
	e := &Error{kind: kind, sentence: m, developer: m.Key()}
	if kind == KindVersionConflict {
		e.Reason = ReasonVersionConflict
	}
	return e
}

func DeveloperOnly(kind Kind, message string) *Error {
	e := &Error{kind: kind, developer: message}
	if kind == KindVersionConflict {
		return e.WithReason(ReasonVersionConflict)
	}
	return e
}

func (e *Error) WithReason(r Reason) *Error {
	e.Reason = r
	e.AssertDeveloperMessage()
	return e
}

func (e *Error) AssertDeveloperMessage() {
	if !testing.Testing() || e.Reason == (Reason{}) || e.sentence.String() != "" {
		return
	}
	for _, r := range e.developer {
		if unicode.Is(unicode.Han, r) {
			panic(fmt.Sprintf("apperr: reason %s carries a message with Han text %q; the user sentence belongs to the reason, write an English developer message", e.Reason, e.developer))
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
	return FieldViolation{Field: field, sentence: e.sentence, developer: e.developer}
}

func (e *Error) ForwardAsInvalidInput(violations ...FieldViolation) *Error {
	return &Error{kind: KindInvalidInput, sentence: e.sentence, developer: e.developer, violations: slices.Clone(violations)}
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

func (e *Error) Error() string { return e.kind.String() + ": " + e.developer }

func (e *Error) Cause() error { return errors.New(e.developer) }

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
