package model

import (
	"uuid"
)

type SalesItem struct {
	ProductID uuid.UUID
	Quantity  int32
}

const MaxSalesItems = 1000

const MaxBatchIDs = 200

type SkuSnapshot struct {
	SkuID, ProductID uuid.UUID
	StoreID          int64
	ProductTitle     string

	ShippingProfileID *uuid.UUID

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
