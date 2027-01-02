package model

import (
	"time"

	"uuid"

	shippingtext "github.com/Will413028/hawkr/backend/internal/modules/shipping/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping/internal/zone"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	MinHandlingDays int32 = 1
	MaxHandlingDays int32 = 7
	MinTransitDays  int32 = 1
	MaxTransitDays  int32 = 90

	MaxShippingAmount int64 = 1_000_000_000

	MaxProfilesPerStore  = 20
	MaxZonesPerProfile   = 50
	MaxMembersPerZone    = 250
	MaxShippingNameRunes = 50
	MaxOptionsPerStore   = 10
	MaxRatesPerZone      = 10
)

const CombinedOptionHandle = "combined"

func DefaultShippingOptionName(locale uitext.Locale) string {
	return shippingtext.ShippingFeeDefaultOptionName(locale).String()
}

type ShippingProfile struct {
	zone.Profile
	Position  int32
	CreatedAt time.Time
	UpdatedAt time.Time
}

const ShippingProfileCatalogSubscriber = "catalog.shipping_profile_deleted"

type ShippingProfileDeleted struct {
	StoreID   ids.StoreID
	ProfileID ids.ShippingProfileID
}

type ShippingProfileInput struct {
	StoreID         ids.StoreID
	ProfileID       ids.ShippingProfileID
	ExpectedVersion int64
	Name            string
	IsDefault       bool
	HandlingDays    int32
	Zones           []zone.Zone
}

type ShippingOption struct {
	ID        ids.ShippingOptionID
	StoreID   ids.StoreID
	Name      string
	Version   int64
	ZoneCount int32
	CreatedAt time.Time
	UpdatedAt time.Time
}

type ShippingOptionInput struct {
	StoreID         ids.StoreID
	OptionID        ids.ShippingOptionID
	ExpectedVersion int64
	Name            string
}

type QuoteLine struct {
	ProductID         ids.ProductID
	ShippingProfileID *ids.ShippingProfileID
	Quantity          int32
	Subtotal          int64
}

type ProfileQuote struct {
	ProfileID             ids.ShippingProfileID
	ProfileVersion        int64
	ZoneName              string
	IsRestOfWorld         bool
	OptionID              ids.ShippingOptionID
	OptionName            string
	Kind                  zone.RateKind
	Fee                   int64
	FreeShippingRemaining *int64
	HandlingDays          int32
	TransitDaysMin        int32
	TransitDaysMax        int32
	Currency              string
}

type OptionQuote struct {
	Handle   string
	OptionID ids.ShippingOptionID
	Combined bool
	Name     string
	Fee      int64
	Profiles []ProfileQuote
}

type ShippingQuote struct {
	Options      []OptionQuote
	HandlingDays int32
	Currency     string
}

type RateQuote struct {
	Fee                   int64
	FreeShippingRemaining *int64
}

func QuoteRate(locale uitext.Locale, rate zone.Rate, quantity int32, subtotal int64) (RateQuote, error) {
	if subtotal < 0 {
		return RateQuote{}, apperr.ForUser(apperr.KindInvalidInput, shippingtext.ShippingFeeSubtotalNegative(locale)).On("subtotal")
	}
	if quantity < 1 {
		return RateQuote{}, apperr.ForUser(apperr.KindInvalidInput, shippingtext.ShippingFeeQuantityInvalid(locale)).On("quantity")
	}
	fee := rate.Amount
	if rate.Kind == zone.RatePerItem {
		fee += int64(quantity-1) * rate.AdditionalItemAmount
	}
	if rate.FreeShippingThreshold == nil {
		return RateQuote{Fee: fee}, nil
	}
	threshold := *rate.FreeShippingThreshold
	if subtotal >= threshold {
		zero := int64(0)
		return RateQuote{Fee: 0, FreeShippingRemaining: &zero}, nil
	}
	remaining := threshold - subtotal
	return RateQuote{Fee: fee, FreeShippingRemaining: &remaining}, nil
}

func Present(ids ...uuid.UUID) error {
	for _, id := range ids {
		if id == uuid.Nil() {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "ID is required")
		}
	}
	return nil
}

func Positive[I comparable](ids ...I) error {
	var zero I
	for _, id := range ids {
		if id == zero {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "ID must be positive")
		}
	}
	return nil
}
