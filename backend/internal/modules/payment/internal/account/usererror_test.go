package account

import (
	"context"
	"errors"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestOnboardingWithoutAProviderAnswersTheSellerInTheRequestLocale(t *testing.T) {
	ctx := uitext.WithLocale(context.Background(), uitext.EN)
	_, err := (&Service{}).CreateOnboardingSession(ctx, idfixture.Store(1), "", "", nil)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindFailedPrecondition {
		t.Fatalf("err = %v", err)
	}
	message, ok := ae.UserSentence()
	sentence, locale := message.String(), message.Lang()
	if !ok || locale != uitext.EN || sentence != text.PaymentOnboardingNotConfigured(uitext.EN).String() {
		t.Fatalf("sentence = %q (%s), %v", sentence, locale, ok)
	}
}
