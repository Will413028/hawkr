package line

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestTooManySelectedSkusIsRejectedInTheRequestLocale(t *testing.T) {
	ctx := uitext.WithLocale(context.Background(), uitext.EN)
	selected := make([]ids.SkuID, model.MaxGetCartRequestSelectedSkuIds+1)
	for i := range selected {
		selected[i] = ids.New[ids.SkuID](uuid.New)
	}
	_, err := (&Service{}).Get(ctx, idfixture.Buyer(1), selected)
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("err = %v", err)
	}
	message, ok := ae.UserSentence()
	sentence, locale := message.String(), message.Lang()
	want := text.CartSkuIdsInvalid(uitext.EN, text.CartSkuIdsInvalidArgs{Max: model.MaxGetCartRequestSelectedSkuIds}).String()
	if !ok || locale != uitext.EN || sentence != want || strings.ContainsFunc(sentence, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		t.Fatalf("sentence = %q %v %v, want %q", sentence, locale, ok, want)
	}
}
