package quote

import (
	"context"
	"errors"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/refimage"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type CheckoutInput struct {
	BuyerID         ids.BuyerID
	RequestID       ids.ProcurementRequestID
	ResponseID      ids.SellerResponseID
	ExpectedVersion int32
}

func (s Service) PreviewCheckout(ctx context.Context, in CheckoutInput) (model.QuoteCheckout, error) {
	switch {
	case in.ExpectedVersion <= 0:
		return model.QuoteCheckout{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "expected_seller_response_version must be a positive integer").On("expected_seller_response_version")
	case s.Buyers == nil || s.Stores == nil:
		return model.QuoteCheckout{}, errors.New("quote：Service.Buyers、Stores 必填：預覽與接受用同一個判斷")
	}
	var out model.QuoteCheckout
	err := s.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		j, err := s.judge(ctx, store.New(s.DB.Conn(ctx)), readFacts{s}, judgeInput{
			BuyerID: in.BuyerID, RequestID: in.RequestID, ResponseID: in.ResponseID, Version: in.ExpectedVersion,
			Now: s.Now().UTC().Truncate(time.Microsecond),
		})
		if err != nil {
			return err
		}
		if !j.hasVersion {
			return apperr.ForUser(apperr.KindNotFound, proctext.ErrorQuoteVersionNotFound(uitext.LocaleFrom(ctx)))
		}
		published := slots.FromRevision(j.published)
		if published.Item == nil || published.Unit == nil || published.Destination == nil {
			return errors.New("quote：發布的需求版本缺品項、單位或送達地區")
		}
		v := j.version
		out = model.QuoteCheckout{
			StoreID: j.response.StoreID, Item: *published.Item, Quantity: v.OfferedQuantity, Unit: *published.Unit,
			ReferenceImages: refimage.Of(j.published.ReferenceImageIds),
			Currency:        v.Currency, GoodsAmount: v.GoodsAmount, ShippingAmount: v.ShippingAmount, TotalAmount: v.TotalAmount,
			HandlingDays: v.HandlingDays, ValidUntil: v.ValidUntil, Acceptability: j.acceptability, SellerFacingHash: j.sellerHash, Version: v.Version,
			DeliveryArea: model.DeliveryArea{
				RegionCode: published.Destination.RegionCode, AdministrativeArea: published.Destination.AdministrativeArea, Locality: published.Destination.Locality,
			},
		}
		if published.Spec != nil {
			out.Spec = *published.Spec
		}
		return refimage.Fill(ctx, store.New(s.DB.Conn(ctx)), out.ReferenceImages)
	})
	if err != nil {
		return model.QuoteCheckout{}, err
	}
	return out, nil
}
