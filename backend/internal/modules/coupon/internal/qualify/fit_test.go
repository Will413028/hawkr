package qualify

import (
	"context"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func fitCampaign() model.Campaign {
	return model.Campaign{Currency: "TWD", DiscountType: model.DiscountCash, DiscountAmount: 100, ThresholdAmount: 500}
}

func TestFitTreatsAnOrderInAnotherCurrencyAsNotApplicable(t *testing.T) {
	for _, currency := range []string{"USD", "twd", "TWD "} {
		_, err := Fit(context.Background(), fitCampaign(), 17, currency, 1000)
		if apperr.KindOf(err) != apperr.KindFailedPrecondition || model.ReasonOf(err) != model.ReasonNotApplicableToStore {
			t.Fatalf("currency %q: error = %v, kind=%q reason=%q", currency, err, apperr.KindOf(err), model.ReasonOf(err))
		}
	}
}

func TestFitComparesCurrencyBeforeTheThreshold(t *testing.T) {
	_, err := Fit(context.Background(), fitCampaign(), 17, "USD", 100)
	if model.ReasonOf(err) != model.ReasonNotApplicableToStore {
		t.Fatalf("below-threshold order in another currency: reason=%q err=%v", model.ReasonOf(err), err)
	}
	_, err = Fit(context.Background(), fitCampaign(), 17, "TWD", 100)
	if model.ReasonOf(err) != model.ReasonBelowThreshold {
		t.Fatalf("below-threshold order in the campaign currency: reason=%q err=%v", model.ReasonOf(err), err)
	}
}

func TestFitRequiresTheOrderCurrency(t *testing.T) {
	_, err := Fit(context.Background(), fitCampaign(), 17, "", 1000)
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("empty order currency: kind=%q err=%v", apperr.KindOf(err), err)
	}
}

func TestFitAppliesTheDiscountInTheCampaignCurrency(t *testing.T) {
	got, err := Fit(context.Background(), fitCampaign(), 17, "TWD", 1000)
	if err != nil || got != 100 {
		t.Fatalf("discount = %d, err=%v", got, err)
	}
}
