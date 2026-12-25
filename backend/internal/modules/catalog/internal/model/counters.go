package model

import (
	"context"
	"time"
	"uuid"
)

type SalesItem struct {
	ProductID uuid.UUID
	Quantity  int32
}

const MaxSalesItems = 1000

type RestockedSKU struct {
	ProductID  uuid.UUID
	SKUID      uuid.UUID
	StoreID    int64
	Name       string
	ImageKey   string
	OccurredAt time.Time
}

type RestockNotifier interface {
	NotifyRestocked(ctx context.Context, sku RestockedSKU) error

	PurgeSKUSubscriptions(ctx context.Context, skuIDs []uuid.UUID, release func(context.Context, []int64) ([]int64, error)) error

	SubscribedSKUs(ctx context.Context, after uuid.UUID, limit int) ([]uuid.UUID, error)
}

const MaxBatchIDs = 200

type SkuSnapshot struct {
	SkuID, ProductID uuid.UUID
	StoreID          int64
	ProductTitle     string

	ShippingProfileID *int64

	SkuName string

	CoverKey string

	Price          int64
	CompareAtPrice *int64
	Currency       string
	StockQty       int32
	Status         ProductStatus

	Deleted bool
	Active  bool
}

type Rating struct {
	StoreID int64
	Average float64
	Count   int32
}
