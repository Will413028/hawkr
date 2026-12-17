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
	Currency                           string
	LowerBoundAmount, UpperBoundAmount int64
}

func (s Service) PreviewPrice(ctx context.Context, in PriceInput) (model.PriceQuote, error) {
	if err := checkRange(in.Currency, in.LowerBoundAmount, in.UpperBoundAmount); err != nil {
		return model.PriceQuote{}, err
	}
	var out model.PriceQuote
	err := s.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		_, rev, err := readRequest(ctx, store.New(s.DB.Conn(ctx)), in.BuyerID, in.RequestID, in.ExpectedRevisionID)
		if err != nil {
			return err
		}
		out, err = quote(rev, in.Currency, in.LowerBoundAmount, in.UpperBoundAmount)
		return err
	})
	return out, err
}

func quote(rev store.ProcurementRequestRevision, currency string, lower, upper int64) (model.PriceQuote, error) {
	if rev.Unit == nil {
		return model.PriceQuote{}, notReady("request has no unit to price against")
	}
	basisQty, basisUnit := Basis(*rev.Unit)
	out := model.PriceQuote{Currency: currency, LowerBoundAmount: lower, UpperBoundAmount: upper, BasisQuantity: basisQty, BasisUnit: basisUnit}
	if rev.Quantity != nil {
		lo, up, ok := Total(lower, upper, *rev.Quantity, basisQty)
		if !ok {
			return model.PriceQuote{}, apperr.FailedPrecondition("數量與單價相乘超出可算的範圍，請縮小單價範圍")
		}
		out.Total = &model.QuoteTotal{Currency: currency, LowerBoundAmount: lo, UpperBoundAmount: up, Quantity: *rev.Quantity, Unit: basisUnit}
	}
	return out, nil
}

func checkRange(currency string, lower, upper int64) error {
	if currency == "" || currency != model.BuyerCurrency() {
		return apperr.InvalidInputOn([]string{"Currency"}, "預期單價的幣別必須是送貨地的幣別 %s", model.BuyerCurrency())
	}
	if !ValidRange(lower, upper) {
		return apperr.InvalidInputOn([]string{"LowerBoundAmount", "UpperBoundAmount"}, "預期單價的下界與上界必須是正整數，且下界不大於上界")
	}
	return nil
}

func Basis(unit string) (quantity int32, basisUnit string) {
	if unit == "GRAM" {
		return 1000, unit
	}
	return 1, unit
}

func ValidRange(lower, upper int64) bool { return lower > 0 && upper > 0 && lower <= upper }

func Total(lower, upper int64, quantity, basis int32) (totalLower, totalUpper int64, ok bool) {
	totalLower, ok = scale(lower, int64(quantity), int64(basis))
	if !ok {
		return 0, 0, false
	}
	totalUpper, ok = scale(upper, int64(quantity), int64(basis))
	return totalLower, totalUpper, ok
}

func scale(unitAmount, quantity, basis int64) (int64, bool) {
	if unitAmount > math.MaxInt64/quantity {
		return 0, false
	}
	product := unitAmount * quantity
	if product > math.MaxInt64-basis/2 {
		return 0, false
	}
	return (product + basis/2) / basis, true
}
