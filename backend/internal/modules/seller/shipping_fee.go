package seller

import (
	"context"
	"errors"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/shipprofile"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/shipzone"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type ShippingProfile = model.ShippingProfile
type SaveShippingProfileInput = model.SaveShippingProfileInput
type ShippingQuoteLine = model.QuoteLine
type ShippingProfileQuote = model.ProfileQuote
type ShippingQuote = model.ShippingQuote
type ShippingRateQuote = model.RateQuote
type ShippingTemplate = shipzone.Template
type ProfileProducts = shipprofile.Products

const (
	MinHandlingDays = model.MinHandlingDays
	MaxHandlingDays = model.MaxHandlingDays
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

func ShippingTemplates() []ShippingTemplate { return shipzone.Templates() }

func (m *Module) ShippingFeeConfigured(ctx context.Context, storeID int64) (bool, error) {
	return m.shipProfile.Configured(ctx, storeID)
}

func (m *Module) ShippingProfileInStore(ctx context.Context, storeID, profileID int64) (bool, error) {
	return m.shipProfile.InStore(ctx, storeID, profileID)
}

func (m *Module) SaveShippingProfile(ctx context.Context, in SaveShippingProfileInput) (ShippingProfile, error) {
	return m.shipProfile.Save(ctx, in)
}

func (m *Module) DeleteShippingProfile(ctx context.Context, storeID, profileID, expectedVersion int64) error {
	return m.shipProfile.Delete(ctx, storeID, profileID, expectedVersion)
}

func (m *Module) QuoteStoreShippingFee(ctx context.Context, storeID int64, lines []ShippingQuoteLine, dest postaladdr.Address) (ShippingQuote, error) {
	return m.shipProfile.Quote(ctx, storeID, lines, dest)
}

type unconfiguredProfileProducts struct{}

func (unconfiguredProfileProducts) ProfileUsage(context.Context, int64) (map[int64]int64, error) {
	return nil, errors.New("seller: Deps.ProfileProducts is not configured")
}

func (unconfiguredProfileProducts) ReleaseProfile(context.Context, int64, int64) error {
	return errors.New("seller: Deps.ProfileProducts is not configured")
}
