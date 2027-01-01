package read

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestAnOutOfRangeRatingFilterIsRejectedInTheRequestLocale(t *testing.T) {
	ctx := uitext.WithLocale(context.Background(), uitext.EN)
	_, err := (&Service{}).ListProductReviews(ctx, uuid.UUID{}, idfixture.Buyer(0), model.Filter{Rating: model.MaxRating + 1}, nil, 1)
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("err = %v", err)
	}
	message, ok := ae.UserSentence()
	sentence, locale := message.String(), message.Lang()
	want := text.ReviewFilterRatingInvalid(uitext.EN).String()
	if !ok || locale != uitext.EN || sentence != want || strings.ContainsFunc(sentence, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		t.Fatalf("sentence = %q %v %v, want %q", sentence, locale, ok, want)
	}
}
