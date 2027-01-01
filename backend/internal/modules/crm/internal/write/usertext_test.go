package write

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode"

	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestAnEmptyTagNameIsRejectedInTheRequestLocale(t *testing.T) {
	ctx := uitext.WithLocale(context.Background(), uitext.EN)
	_, err := (&Service{}).CreateTag(ctx, idfixture.Store(1), "")
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("err = %v", err)
	}
	message, ok := ae.UserSentence()
	sentence, locale := message.String(), message.Lang()
	want := text.CrmTagNameInvalid(uitext.EN, text.CrmTagNameInvalidArgs{Max: model.MaxTagNameRunes}).String()
	if !ok || locale != uitext.EN || sentence != want || strings.ContainsFunc(sentence, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		t.Fatalf("sentence = %q %v %v, want %q", sentence, locale, ok, want)
	}
}
