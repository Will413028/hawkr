package auditreason

import (
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

const MaxRunes = 1000

type Problem int

const (
	ReasonMissing Problem = iota + 1
	ReasonTooLong
	CommentTooLong
)

type Error struct {
	Problem Problem
	err     *apperr.Error
}

func (e *Error) Error() string { return e.err.Error() }
func (e *Error) Unwrap() error { return e.err }

func invalid(p Problem, field, developer string) error {
	return &Error{Problem: p, err: apperr.DeveloperOnly(apperr.KindInvalidInput, developer).On(field)}
}

func Required(raw, field string) (string, error) {
	reason := trimtext.Trim(raw)
	switch {
	case reason == "":
		return "", invalid(ReasonMissing, field, "a reason is required")
	case utf8.RuneCountInString(reason) > MaxRunes:
		return "", invalid(ReasonTooLong, field, "the reason is too long")
	}
	return reason, nil
}

func Optional(raw, field string) (string, error) {
	text := trimtext.Trim(raw)
	if utf8.RuneCountInString(text) > MaxRunes {
		return "", invalid(CommentTooLong, field, "the comment is too long")
	}
	return text, nil
}
