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
