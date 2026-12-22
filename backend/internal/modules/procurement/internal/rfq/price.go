package rfq

import (
	"context"
	"math"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

type PriceInput struct {
	BuyerID                            int64
	RequestID, ExpectedRevisionID      uuid.UUID
	LowerBoundAmount, UpperBoundAmount int64
}

func (s Service) PreviewPrice(ctx context.Context, in PriceInput) (model.PriceQuote, error) {
	if err := checkRange(in.LowerBoundAmount, in.UpperBoundAmount); err != nil {
		return model.PriceQuote{}, err
	}
	var out model.PriceQuote
	err := s.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		_, rev, err := readRequest(ctx, store.New(s.DB.Conn(ctx)), in.BuyerID, in.RequestID, in.ExpectedRevisionID)
		if err != nil {
			return err
		}
		out, err = quote(rev, model.BuyerCurrency(), in.LowerBoundAmount, in.UpperBoundAmount)
		return err
	})
	return out, err
}

func quote(rev store.ProcurementRequestRevision, currency string, lower, upper int64) (model.PriceQuote, error) {
	if rev.Unit == nil || rev.Quantity == nil {
		return model.PriceQuote{}, notReady("request has no quantity and unit to price against")
	}
	lo, up, ok := Total(lower, upper, *rev.Quantity)
	if !ok {
		return model.PriceQuote{}, apperr.FailedPrecondition("數量與單價相乘超出可算的範圍，請縮小單價範圍")
	}
	return model.PriceQuote{
		Currency: currency, LowerBoundAmount: lower, UpperBoundAmount: upper,
		Total: &model.QuoteTotal{Currency: currency, LowerBoundAmount: lo, UpperBoundAmount: up, Quantity: *rev.Quantity, Unit: *rev.Unit},
	}, nil
}

func checkRange(lower, upper int64) error {
	if !ValidRange(lower, upper) {
		return apperr.InvalidInputOn([]string{"LowerBoundAmount", "UpperBoundAmount"}, "預期單價的下界與上界必須是正整數，且下界不大於上界")
	}
	return nil
}

func ValidRange(lower, upper int64) bool { return lower > 0 && upper > 0 && lower <= upper }

func Total(lower, upper int64, quantity int32) (totalLower, totalUpper int64, ok bool) {
	q := int64(quantity)
	if q <= 0 || lower > math.MaxInt64/q || upper > math.MaxInt64/q {
		return 0, 0, false
	}
	return lower * q, upper * q, true
}
