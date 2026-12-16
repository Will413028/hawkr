package httputil

import (
	"fmt"
	"strconv"
	"strings"
)

func ContentDisposition(disposition, fileName, fallback string) string {
	return disposition + "; filename=" + strconv.Quote(asciiFallbackName(fileName, fallback)) +
		"; filename*=UTF-8''" + rfc5987Encode(fileName)
}

func asciiFallbackName(s, fallback string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 || c >= 0x7F {
			b.WriteByte('_')
		} else {
			b.WriteByte(c)
		}
	}
	out := b.String()
	if strings.Trim(out, "_") == "" {
		return fallback
	}
	return out
}

func rfc5987Encode(s string) string {
	const attrChar = "!#$&+-.^_`|~"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9',
			strings.IndexByte(attrChar, c) >= 0:
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
