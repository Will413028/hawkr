package model

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

const (
	MinHandlingDays int32 = 1
	MaxHandlingDays int32 = 7
)

type ShippingFeeRule struct {
	FlatFee               int64
	FreeShippingThreshold *int64
	HandlingDays          int32
}

type ShippingFeeSettings struct {
	StoreID   int64
	Rule      ShippingFeeRule
	Version   int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

type SaveShippingFeeInput struct {
	StoreID         int64
	ExpectedVersion int64
	Rule            ShippingFeeRule
}

type ShippingFeeQuote struct {
	Fee                   int64
	FreeShippingRemaining *int64
}

func QuoteShippingFee(rule ShippingFeeRule, subtotal int64) (ShippingFeeQuote, error) {
	if subtotal < 0 {
		return ShippingFeeQuote{}, apperr.InvalidInputOn([]string{"subtotal"}, "subtotal must not be negative")
	}
	if rule.FreeShippingThreshold == nil {
		return ShippingFeeQuote{Fee: rule.FlatFee}, nil
	}
	threshold := *rule.FreeShippingThreshold
	if subtotal >= threshold {
		zero := int64(0)
		return ShippingFeeQuote{Fee: 0, FreeShippingRemaining: &zero}, nil
	}
	remaining := threshold - subtotal
	return ShippingFeeQuote{Fee: rule.FlatFee, FreeShippingRemaining: &remaining}, nil
}
