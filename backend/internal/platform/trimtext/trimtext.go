package trimtext

import (
	"fmt"
	"strings"
	"unicode"
)

var SpaceClass = spaceClass()

var Pattern = `^` + SpaceClass + `|` + SpaceClass + `$`

func Check(column string) string { return column + " !~ '" + Pattern + "'" }

func Trim(s string) string { return strings.TrimSpace(s) }

func spaceClass() string {
	var b strings.Builder
	b.WriteByte('[')
	for _, r := range unicode.White_Space.R16 {
		for c := r.Lo; c <= r.Hi; c += r.Stride {
			fmt.Fprintf(&b, "\\u%04x", c)
		}
	}
	for _, r := range unicode.White_Space.R32 {
		for c := r.Lo; c <= r.Hi; c += r.Stride {
			fmt.Fprintf(&b, "\\u%04x", c)
		}
	}
	b.WriteByte(']')
	return b.String()
}
