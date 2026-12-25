package model

import (
	"time"

	"uuid"

	sellertext "github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/shipzone"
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
	return sellertext.ShippingFeeDefaultOptionName(locale).String()
}

type ShippingProfile struct {
	shipzone.Profile
	CreatedAt time.Time
	UpdatedAt time.Time
}

const ShippingProfileCatalogSubscriber = "catalog.shipping_profile_deleted"

type ShippingProfileDeleted struct {
	StoreID   int64
	ProfileID int64
}

type ShippingProfileInput struct {
	StoreID         int64
	ProfileID       int64
	ExpectedVersion int64
	Name            string
	IsDefault       bool
	HandlingDays    int32
	Zones           []shipzone.Zone
}

type ShippingOption struct {
	ID        int64
	StoreID   int64
	Name      string
	Version   int64
	ZoneCount int32
	CreatedAt time.Time
	UpdatedAt time.Time
}

type ShippingOptionInput struct {
	StoreID         int64
	OptionID        int64
	ExpectedVersion int64
	Name            string
}

type QuoteLine struct {
	ProductID         uuid.UUID
	ShippingProfileID *int64
	Quantity          int32
	Subtotal          int64
}

type ProfileQuote struct {
	ProfileID             int64
	ProfileVersion        int64
	ZoneName              string
	IsRestOfWorld         bool
	OptionID              int64
	OptionName            string
	Kind                  shipzone.RateKind
	Fee                   int64
	FreeShippingRemaining *int64
	HandlingDays          int32
	TransitDaysMin        int32
	TransitDaysMax        int32
	Currency              string
}

type OptionQuote struct {
	Handle   string
	OptionID int64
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

func QuoteRate(locale uitext.Locale, rate shipzone.Rate, quantity int32, subtotal int64) (RateQuote, error) {
	if subtotal < 0 {
		return RateQuote{}, apperr.ForUser(apperr.KindInvalidInput, sellertext.ShippingFeeSubtotalNegative(locale)).On("subtotal")
	}
	if quantity < 1 {
		return RateQuote{}, apperr.ForUser(apperr.KindInvalidInput, sellertext.ShippingFeeQuantityInvalid(locale)).On("quantity")
	}
	fee := rate.Amount
	if rate.Kind == shipzone.RatePerItem {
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
