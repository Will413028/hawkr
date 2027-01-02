package sanction

import (
	"slices"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	ListDefaultPageSize int32 = 20
	ListMaxPageSize     int32 = 100
)

func Required(value string, limit int, field string, invalid func(limit int) uitext.Message) (string, error) {
	value = trimtext.Trim(value)
	if n := utf8.RuneCountInString(value); n == 0 || n > limit {
		return "", apperr.ForUser(apperr.KindInvalidInput, invalid(limit)).On(field)
	}
	return value, nil
}

func Optional(value string, limit int, field string, tooLong func(limit int) uitext.Message) (*string, error) {
	text := Text(value)
	if text != nil && utf8.RuneCountInString(*text) > limit {
		return nil, apperr.ForUser(apperr.KindInvalidInput, tooLong(limit)).On(field)
	}
	return text, nil
}

func OneOf[T ~string](value T, values []T, field string, invalid *apperr.Error) error {
	if !slices.Contains(values, value) {
		return invalid.On(field)
	}
	return nil
}

const (
	NoteBodyMaxRunes  = 2000
	StatementMaxRunes = 2000
)

func NoteBody(body, field string) (string, error) {
	trimmed := trimtext.Trim(body)
	if n := utf8.RuneCountInString(trimmed); n == 0 || n > NoteBodyMaxRunes {
		return "", apperr.ForUser(apperr.KindInvalidInput, text.NoteBodyLength()).On(field)
	}
	return trimmed, nil
}

func Positive[I comparable](ids ...I) error {
	var zero I
	for _, id := range ids {
		if id == zero {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "ID must be positive")
		}
	}
	return nil
}

func NonNil[I comparable](ids ...I) error {
	var zero I
	for _, id := range ids {
		if id == zero {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "ID is required")
		}
	}
	return nil
}

func Text(value string) *string {
	value = trimtext.Trim(value)
	if value == "" {
		return nil
	}
	return &value
}
