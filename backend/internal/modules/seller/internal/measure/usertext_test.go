package measure

import (
	"errors"
	"strings"
	"testing"
	"unicode"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestAMissingMeasureIsReportedInTheRequestLocale(t *testing.T) {
	t.Parallel()
	err := errMeasureNotFound(uitext.WithLocale(t.Context(), uitext.EN))
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("err = %v", err)
	}
	message, ok := ae.UserSentence()
	sentence, locale := message.String(), message.Lang()
	if !ok || locale != uitext.EN || strings.ContainsFunc(sentence, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		t.Fatalf("sentence = %q %q %v", sentence, locale, ok)
	}
}
