package model

import (
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type SalesItem struct {
	ProductID ids.ProductID
	Quantity  int32
}

const MaxSalesItems = 1000

const MaxBatchIDs = 200

type SkuSnapshot struct {
	SkuID        ids.SkuID
	ProductID    ids.ProductID
	StoreID      ids.StoreID
	ProductTitle string

	ShippingProfileID *ids.ShippingProfileID

	SkuName string

	CoverKey string

	Price          int64
	CompareAtPrice *int64
	Currency       string
	StockQty       int32
	Status         ProductStatus

	Deleted bool
	Active  bool
	Public  bool
}
