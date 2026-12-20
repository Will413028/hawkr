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
)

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
	Zones           []shipzone.Zone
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
	Fee                   int64
	FreeShippingRemaining *int64
	HandlingDays          int32
	TransitDaysMin        int32
	TransitDaysMax        int32
	Currency              string
}

type ShippingQuote struct {
	Profiles []ProfileQuote
	Total    int64
	Currency string
}

type RateQuote struct {
	Fee                   int64
	FreeShippingRemaining *int64
}

func QuoteRate(locale uitext.Locale, rate shipzone.Rate, quantity int32, subtotal int64) (RateQuote, error) {
	if subtotal < 0 {
		return RateQuote{}, apperr.InvalidInputOn([]string{"subtotal"}, "%s", sellertext.ShippingFeeSubtotalNegative(locale))
	}
	if quantity < 1 {
		return RateQuote{}, apperr.InvalidInputOn([]string{"quantity"}, "%s", sellertext.ShippingFeeQuantityInvalid(locale))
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
