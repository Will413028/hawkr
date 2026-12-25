package hashtag

import (
	"errors"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/hashtag"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	MaxLength = hashtag.MaxLength

	MaxCount = hashtag.MaxCount
)

type Tag = hashtag.Tag

func Normalize(raw string) (name, display string, ok bool) { return hashtag.Normalize(raw) }

func invalid(l uitext.Locale, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, hashtag.ErrEmpty):
		return apperr.ForUser(apperr.KindInvalidInput, text.HashtagEmpty(l))
	case errors.Is(err, hashtag.ErrInvalidChars):
		return apperr.ForUser(apperr.KindInvalidInput, text.HashtagInvalidChars(l))
	case errors.Is(err, hashtag.ErrLength):
		return apperr.ForUser(apperr.KindInvalidInput, text.HashtagLength(l, text.HashtagLengthArgs{Max: MaxLength}))
	case errors.Is(err, hashtag.ErrTooMany):
		return apperr.ForUser(apperr.KindInvalidInput, text.HashtagTooMany(l, text.HashtagTooManyArgs{Max: MaxCount}))
	}
	return err
}

func ValidName(l uitext.Locale, name string) error { return invalid(l, hashtag.ValidName(name)) }

func RequireSet(l uitext.Locale, raw []string) ([]Tag, error) {
	tags, err := hashtag.RequireSet(raw)
	if err != nil {
		return nil, invalid(l, err)
	}
	return tags, nil
}

func SearchPattern(l uitext.Locale, q string, contains bool) (pattern string, ok bool, err error) {
	name, _, nonEmpty := Normalize(q)
	if !nonEmpty {
		return "", false, nil
	}
	if err := ValidName(l, name); err != nil {
		return "", false, err
	}
	if contains {
		return "%" + name + "%", true, nil
	}
	return name + "%", true, nil
}
