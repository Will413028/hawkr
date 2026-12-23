package redact

import (
	"strings"

	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

const (
	hidden            = "***"
	visiblePhoneRunes = 3
	minPhoneRunes     = 9
)

func Name(name string) string {
	r := []rune(name)
	switch len(r) {
	case 0:
		return ""
	case 1:
		return hidden
	case 2:
		return string(r[0]) + hidden
	default:
		return string(r[0]) + hidden + string(r[len(r)-1])
	}
}

func Phone(phone string) string {
	r := []rune(phone)
	switch {
	case len(r) == 0:
		return ""
	case len(r) < minPhoneRunes:
		return hidden
	}
	return hidden + "-" + string(r[len(r)-visiblePhoneRunes:])
}

func Email(email string) string {
	if email == "" {
		return ""
	}
	at := strings.LastIndex(email, "@")
	if at < 0 {
		return hidden
	}
	local := []rune(email[:at])
	if len(local) <= 1 {
		return hidden + email[at:]
	}
	return string(local[0]) + hidden + email[at:]
}

func Address(a postaladdr.Address) postaladdr.Address {
	a.PostalCode = ""
	a.Lines = nil
	return a
}
