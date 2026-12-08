package hashtag

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

const (
	MaxLength = 40

	MaxCount = 10
)

var (
	ErrEmpty = errors.New("hashtag: empty")

	ErrInvalidChars = errors.New("hashtag: invalid characters")

	ErrLength = errors.New("hashtag: invalid length")

	ErrTooMany = errors.New("hashtag: too many")
)

type Tag struct {
	Name    string
	Display string
}

func Normalize(raw string) (name, display string, ok bool) {
	trimmed := trimtext.Trim(raw)
	stripped := strings.TrimLeft(trimmed, "#")
	if stripped == "" {
		return "", "", false
	}
	display = norm.NFC.String(stripped)
	return lowerASCII(display), display, true
}

func lowerASCII(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		b.WriteRune(r)
	}
	return b.String()
}

func allowed(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		return true
	}
	return unicode.Is(unicode.Han, r)
}

func ValidName(name string) error {
	for _, r := range name {
		if !allowed(r) {
			return ErrInvalidChars
		}
	}
	if n := utf8.RuneCountInString(name); n < 1 || n > MaxLength {
		return ErrLength
	}
	return nil
}

func RequireSet(raw []string) ([]Tag, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	seen := make(map[string]bool, len(raw))
	out := make([]Tag, 0, len(raw))
	for _, r := range raw {
		name, display, ok := Normalize(r)
		if !ok {
			return nil, ErrEmpty
		}
		if err := ValidName(name); err != nil {
			return nil, err
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, Tag{Name: name, Display: display})
	}
	if len(out) > MaxCount {
		return nil, ErrTooMany
	}
	return out, nil
}
