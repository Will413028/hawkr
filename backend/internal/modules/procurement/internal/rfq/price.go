package rfq

import (
	"context"
	"math"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type PriceInput struct {
	BuyerID                            ids.BuyerID
	RequestID                          ids.ProcurementRequestID
	ExpectedRevisionID                 ids.RequestRevisionID
	LowerBoundAmount, UpperBoundAmount int64
}

func (s Service) PreviewPrice(ctx context.Context, in PriceInput) (model.PriceQuote, error) {
	if err := checkRange(uitext.LocaleFrom(ctx), in.LowerBoundAmount, in.UpperBoundAmount); err != nil {
		return model.PriceQuote{}, err
	}
	var out model.PriceQuote
	err := s.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		_, rev, err := readRequest(ctx, store.New(s.DB.Conn(ctx)), in.BuyerID, in.RequestID, in.ExpectedRevisionID)
		if err != nil {
			return err
		}
		out, err = quote(uitext.LocaleFrom(ctx), rev, model.BuyerCurrency(), in.LowerBoundAmount, in.UpperBoundAmount)
		return err
	})
	return out, err
}

func quote(l uitext.Locale, rev store.ProcurementRequestRevision, currency string, lower, upper int64) (model.PriceQuote, error) {
	if rev.Unit == nil || rev.Quantity == nil {
		return model.PriceQuote{}, notReady("request has no quantity and unit to price against")
	}
	lo, up, ok := Total(lower, upper, *rev.Quantity)
	if !ok {
		return model.PriceQuote{}, apperr.ForUser(apperr.KindFailedPrecondition, proctext.ErrorPriceOverflow(l))
	}
	return model.PriceQuote{
		Currency: currency, LowerBoundAmount: lower, UpperBoundAmount: upper,
		Total: &model.QuoteTotal{Currency: currency, LowerBoundAmount: lo, UpperBoundAmount: up, Quantity: *rev.Quantity, Unit: *rev.Unit},
	}, nil
}

func checkRange(l uitext.Locale, lower, upper int64) error {
	if !ValidRange(lower, upper) {
		return apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorPriceRangeInvalid(l)).On("LowerBoundAmount", "UpperBoundAmount")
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
