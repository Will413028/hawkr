package model

import (
	"errors"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type StockItem struct {
	SkuID    ids.SkuID
	Quantity int32
}

const MaxStockItems = 100

var (
	ErrInvalidStockInput = errors.New("catalog: invalid stock input")

	ErrSkuNotFound           = errors.New("catalog: sku not found")
	ErrProductNotPurchasable = errors.New("catalog: product not purchasable")

	ErrIdempotencyKeyReused = errors.New("catalog: idempotency key reused with a different request")

	ErrDeductionNotFound = errors.New("catalog: deduction not found")

	ErrRestoreExceedsDeduction = errors.New("catalog: restore exceeds the original deduction")
)

type InsufficientStockError struct{ SkuID ids.SkuID }

func (e *InsufficientStockError) Error() string {
	return fmt.Sprintf("catalog: insufficient stock for sku %s", e.SkuID)
}

type Category struct {
	ID                ids.CategoryID
	ParentID          *ids.CategoryID
	NameZhTW          string
	NameEn            string
	ShopifyTaxonomyID string
	Position          int32
}

func (c Category) IsLeaf() bool { return c.ParentID != nil }
