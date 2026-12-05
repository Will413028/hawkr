package seller

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	sellertext "github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type ShippingFeeRule = model.ShippingFeeRule
type ShippingFeeSettings = model.ShippingFeeSettings
type SaveShippingFeeInput = model.SaveShippingFeeInput
type ShippingFeeQuote = model.ShippingFeeQuote

func QuoteShippingFee(locale uitext.Locale, rule ShippingFeeRule, subtotal int64) (ShippingFeeQuote, error) {
	return model.QuoteShippingFee(locale, rule, subtotal)
}

func (m *Module) ShippingFee(ctx context.Context, storeID int64) (*ShippingFeeSettings, error) {
	settings, err := m.shipFee.Get(ctx, storeID)
	if err != nil {
		return nil, err
	}
	if settings == nil {
		return nil, apperr.NotFound("%s", sellertext.ShippingFeeSettingsNotFound(uitext.LocaleFrom(ctx))).WithReason(apperr.ReasonShippingFeeNotConfigured)
	}
	return settings, nil
}

func (m *Module) ShippingFeeConfigured(ctx context.Context, storeID int64) (bool, error) {
	return m.shipFee.Configured(ctx, storeID)
}

func (m *Module) SaveShippingFee(ctx context.Context, in SaveShippingFeeInput) (ShippingFeeSettings, error) {
	return m.shipFee.Save(ctx, in)
}

func (m *Module) QuoteStoreShippingFee(ctx context.Context, storeID, subtotal int64) (ShippingFeeQuote, error) {
	return m.shipFee.Quote(ctx, storeID, subtotal)
}
