package textcheck

import (
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/textfilter"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Kind int

const (
	PostBody Kind = iota

	Comment
)

func Body(l uitext.Locale, field string, kind Kind, s string, maxRunes int, required bool) (string, error) {
	if !utf8.ValidString(s) {
		return "", apperr.InvalidInputOn([]string{field}, "%s", invalidText(l, kind))
	}
	s = trimtext.Trim(s)
	if required && s == "" {
		return "", apperr.InvalidInputOn([]string{field}, "%s", requiredText(l, kind))
	}
	if utf8.RuneCountInString(s) > maxRunes {
		return "", apperr.InvalidInputOn([]string{field}, "%s", tooLong(l, kind, maxRunes))
	}
	if hit, _ := textfilter.Check(s); hit {
		return "", apperr.InvalidInputOn([]string{field}, "%s", communityRules(l, kind))
	}
	return s, nil
}

func invalidText(l uitext.Locale, k Kind) uitext.Message {
	if k == PostBody {
		return text.PostBodyInvalidText(l)
	}
	return text.CommentBodyInvalidText(l)
}

func requiredText(l uitext.Locale, k Kind) uitext.Message {
	if k == PostBody {
		return text.PostBodyRequired(l)
	}
	return text.CommentBodyRequired(l)
}

func tooLong(l uitext.Locale, k Kind, max int) uitext.Message {
	if k == PostBody {
		return text.PostBodyTooLong(l, text.PostBodyTooLongArgs{Max: max})
	}
	return text.CommentBodyTooLong(l, text.CommentBodyTooLongArgs{Max: max})
}

func communityRules(l uitext.Locale, k Kind) uitext.Message {
	if k == PostBody {
		return text.PostBodyCommunityRules(l)
	}
	return text.CommentBodyCommunityRules(l)
}
