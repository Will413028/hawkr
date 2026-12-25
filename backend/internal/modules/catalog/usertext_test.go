package catalog

import (
	"context"
	"strings"
	"testing"
	"unicode"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestTheStockSentenceFollowsTheRequestLocale(t *testing.T) {
	m := StockBelowZeroText(uitext.WithLocale(context.Background(), uitext.EN))
	if m.Lang() != uitext.EN || m.String() != text.StockBelowZero(uitext.EN).String() || strings.ContainsFunc(m.String(), func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		t.Fatalf("sentence = %q %v", m.String(), m.Lang())
	}
}
