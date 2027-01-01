package request

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"unicode"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestAFailedOpenOrderCheckAnswersInTheRequestLocale(t *testing.T) {
	t.Parallel()
	s := &Service{d: Deps{Logger: slog.New(slog.DiscardHandler), HasUnsettledOrders: func(context.Context, ids.BuyerID, uuid.UUID) (bool, error) {
		return false, errors.New("orders unavailable")
	}}}
	_, err := s.openOrders(uitext.WithLocale(t.Context(), uitext.EN), snapshot{})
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
