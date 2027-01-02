package model

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	MaxLines        = 100
	MaxLineQuantity = 99
)

const ExpireAfter = 90 * 24 * time.Hour

type Owner struct {
	BuyerID   ids.BuyerID
	AccountID ids.AccountID
}

type Line struct {
	SkuID    ids.SkuID
	Quantity int32
	AddedAt  time.Time
}

type Purchased struct {
	SkuID    ids.SkuID
	Quantity int32
}

type LineView struct {
	Line
	Sku                *catalog.SkuSnapshot
	Purchase           catalog.Purchase
	MaxQuantity        int32
	MaxQuantityMessage *uitext.Message
}

type ShippingFeeState int

const (
	ShippingFeeNotConfigured ShippingFeeState = iota
	ShippingFeeAmount
	ShippingFeeAddressRequired
	ShippingFeeNotServed
)

type ShippingOption struct {
	Handle string
	Name   string
	Fee    int64
}

type ShippingFeePreview struct {
	State            ShippingFeeState
	Fee              int64
	Options          []ShippingOption
	SelectedHandle   string
	SelectionChanged bool
}

type ShippingDestination struct {
	RegionCode         string
	AdministrativeArea string
	Locality           string
}

type StoreGroup struct {
	StoreID          uuid.UUID
	Currency         string
	Lines            []LineView
	SelectedSubtotal int64
	ShippingFee      *ShippingFeePreview
}

type Cart struct {
	Groups              []StoreGroup
	TotalQuantity       int32
	ShippingDestination *ShippingDestination
}
