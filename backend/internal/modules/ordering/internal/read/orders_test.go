package read

import "testing"

func TestKeywordPatternEscapesWildcards(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"": "", "  ": "", "50%": `%50\%%`, "a_b": `%a\_b%`, `a\b`: `%a\\b%`, " tea ": "%tea%"} {
		if got := keywordPattern(in); got != want {
			t.Errorf("keywordPattern(%q) = %q, want %q", in, got, want)
		}
	}
}
