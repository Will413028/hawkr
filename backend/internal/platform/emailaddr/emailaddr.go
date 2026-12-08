package emailaddr

import (
	"net/mail"
	"strings"
	"unicode"
)

const MaxLen = 254

func Normalize(raw string) (string, bool) {
	addr, err := mail.ParseAddress(strings.TrimSpace(raw))
	if err != nil || addr.Name != "" {
		return "", false
	}
	email := strings.ToLower(addr.Address)
	at := strings.Index(email, "@")
	ok := at > 0 && at < len(email)-1 && strings.Count(email, "@") == 1 &&
		strings.Contains(email[at+1:], ".") && len(email) <= MaxLen &&
		strings.IndexFunc(email, unicode.IsSpace) < 0
	return email, ok
}
