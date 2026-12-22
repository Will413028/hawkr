package read

import (
	"math/big"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestKeywordPatternEscapesWildcards(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"": "", "  ": "", "50%": `%50\%%`, "a_b": `%a\_b%`, `a\b`: `%a\\b%`, " tea ": "%tea%"} {
		if got := keywordPattern(in); got != want {
			t.Errorf("keywordPattern(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDecimalStringDropsTrailingZeros(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		digits int64
		exp    int32
		want   string
	}{{20000, -4, "2"}, {25000, -4, "2.5"}, {1, -4, "0.0001"}, {3, 1, "30"}, {100, 0, "100"}} {
		got, err := decimalString(pgtype.Numeric{Int: big.NewInt(c.digits), Exp: c.exp, Valid: true})
		if err != nil || got != c.want {
			t.Errorf("decimalString(%de%d) = %q, %v, want %q", c.digits, c.exp, got, err, c.want)
		}
	}
}
