package usecase

import (
	"strings"
	"unicode/utf8"
)

const maskFill = "••••"

func MaskEmail(s string) string {
	if s == "" {
		return ""
	}
	at := strings.LastIndex(s, "@")
	if at <= 0 || at == len(s)-1 {
		return maskFill
	}
	local, domain := s[:at], s[at:]
	keep := 4
	if utf8.RuneCountInString(local) < keep {
		keep = 1
	}
	r := []rune(local)
	return string(r[:keep]) + "***" + domain
}

func MaskPhone(s string) string {
	if s == "" {
		return ""
	}
	r := []rune(s)
	if len(r) < 7 {
		return maskFill
	}
	return string(r[:2]) + strings.Repeat("•", len(r)-6) + string(r[len(r)-4:])
}

const (
	amegoCarrierMobileBarcode = "3J0002"
	amegoCarrierCitizenCert   = "CQ0001"
)

func MaskCarrierID(carrierType, value string) string {
	if value == "" {
		return ""
	}
	r := []rune(value)
	switch carrierType {
	case amegoCarrierMobileBarcode, amegoCarrierCitizenCert:
		if len(r) < 6 {
			return maskFill
		}
		return string(r[:2]) + strings.Repeat("•", len(r)-4) + string(r[len(r)-2:])
	default:
		return maskFill
	}
}

func MaskDisplayName(s string, deleted bool) string {
	if s == "" {
		return ""
	}
	if deleted {
		return s
	}
	r := []rune(s)
	if len(r) == 1 {
		return s
	}
	return string(r[:1]) + "•••"
}
