package charge

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestAStaffSentenceStaysZhTWForAnEnglishRequest(t *testing.T) {
	ctx := uitext.WithLocale(context.Background(), uitext.EN)
	err := (&Service{}).AssignDispute(ctx, adminaudit.Actor{}, ids.New[ids.DisputeID](uuid.NewV7), ids.New[ids.PaymentOrderID](uuid.NewV7), "")
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput {
		t.Fatalf("err = %v", err)
	}
	message, ok := ae.UserSentence()
	sentence, locale := message.String(), message.Lang()
	want := text.PaymentReasonInvalid(text.PaymentReasonInvalidArgs{Max: closureTextMax})
	if !ok || locale != uitext.ZhTW || sentence != want.String() {
		t.Fatalf("sentence = %q (%s), %v", sentence, locale, ok)
	}
}
