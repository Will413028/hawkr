package model

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
)

const (
	MaxLines        = 100
	MaxLineQuantity = 99
)

type Owner struct {
	BuyerID   int64
	AccountID int64
}

type Line struct {
	SkuID    uuid.UUID
	Quantity int32
	AddedAt  time.Time
}

type Purchased struct {
	SkuID    uuid.UUID
	Quantity int32
}

type LineView struct {
	Line
	Sku      *catalog.SkuSnapshot
	Purchase catalog.Purchase
}

type ShippingFeePreview struct {
	Configured bool
	Fee        int64
}

type StoreGroup struct {
	StoreID          int64
	Lines            []LineView
	SelectedSubtotal int64
	ShippingFee      *ShippingFeePreview
}

type Cart struct {
	Groups        []StoreGroup
	TotalQuantity int32
}
