package auditreason

import (
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

const MaxRunes = 1000

func Required(raw, field string) (string, error) {
	reason := trimtext.Trim(raw)
	switch {
	case reason == "":
		return "", apperr.InvalidInputOn([]string{field}, "必須說明理由")
	case utf8.RuneCountInString(reason) > MaxRunes:
		return "", apperr.InvalidInputOn([]string{field}, "理由不可超過 1000 字")
	}
	return reason, nil
}

func Optional(raw, field string) (string, error) {
	text := trimtext.Trim(raw)
	if utf8.RuneCountInString(text) > MaxRunes {
		return "", apperr.InvalidInputOn([]string{field}, "說明不可超過 1000 字")
	}
	return text, nil
}
