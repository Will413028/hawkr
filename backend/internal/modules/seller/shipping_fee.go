package seller

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/shipprofile"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/shipzone"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type ShippingProfile = model.ShippingProfile
type ShippingProfileInput = model.ShippingProfileInput
type ShippingQuoteLine = model.QuoteLine
type ShippingProfileQuote = model.ProfileQuote
type ShippingQuote = model.ShippingQuote
type ShippingOptionQuote = model.OptionQuote
type ShippingOption = model.ShippingOption
type ShippingOptionInput = model.ShippingOptionInput
type ShippingRateQuote = model.RateQuote
type ShippingTemplate = shipzone.Template
type ProfileProducts = shipprofile.Products

const (
	MinHandlingDays      = model.MinHandlingDays
	MaxHandlingDays      = model.MaxHandlingDays
	CombinedOptionHandle = model.CombinedOptionHandle
	MaxOptionsPerStore   = model.MaxOptionsPerStore
	MaxRatesPerZone      = model.MaxRatesPerZone
)

func QuoteShippingRate(locale uitext.Locale, rate shipzone.Rate, quantity int32, subtotal int64) (ShippingRateQuote, error) {
	return model.QuoteRate(locale, rate, quantity, subtotal)
}

func (m *Module) ShippingProfiles(ctx context.Context, storeID int64) ([]ShippingProfile, error) {
	return m.shipProfile.List(ctx, storeID)
}

func (m *Module) ShippingProfile(ctx context.Context, storeID, profileID int64) (ShippingProfile, error) {
	return m.shipProfile.Get(ctx, storeID, profileID)
}

func (m *Module) ShippingProfileUsage(ctx context.Context, storeID int64) (map[int64]int64, error) {
	return m.shipProfile.Usage(ctx, storeID)
}

func (m *Module) ShippingOptions(ctx context.Context, storeID int64) ([]ShippingOption, error) {
	return m.shipProfile.Options(ctx, storeID)
}

func (m *Module) CreateShippingOption(ctx context.Context, in ShippingOptionInput) (ShippingOption, error) {
	return m.shipProfile.CreateOption(ctx, in)
}

func (m *Module) UpdateShippingOption(ctx context.Context, in ShippingOptionInput) (ShippingOption, error) {
	return m.shipProfile.UpdateOption(ctx, in)
}

func (m *Module) DeleteShippingOption(ctx context.Context, storeID, optionID, expectedVersion int64) error {
	return m.shipProfile.DeleteOption(ctx, storeID, optionID, expectedVersion)
}

func ShippingTemplates() []ShippingTemplate { return shipzone.Templates() }

func (m *Module) ShippingFeeConfigured(ctx context.Context, storeID int64) (bool, error) {
	return m.shipProfile.Configured(ctx, storeID)
}

func (m *Module) ShippingProfileInStore(ctx context.Context, storeID, profileID int64) (bool, error) {
	return m.shipProfile.InStore(ctx, storeID, profileID)
}

func (m *Module) CreateShippingProfile(ctx context.Context, in ShippingProfileInput) (ShippingProfile, error) {
	return m.shipProfile.Create(ctx, in)
}

func (m *Module) UpdateShippingProfile(ctx context.Context, in ShippingProfileInput) (ShippingProfile, error) {
	return m.shipProfile.Update(ctx, in)
}

func (m *Module) DeleteShippingProfile(ctx context.Context, storeID, profileID, expectedVersion int64) error {
	return m.shipProfile.Delete(ctx, storeID, profileID, expectedVersion)
}

func (m *Module) QuoteStoreShippingFee(ctx context.Context, storeID int64, lines []ShippingQuoteLine, dest postaladdr.Address) (ShippingQuote, error) {
	return m.shipProfile.Quote(ctx, storeID, lines, dest)
}
