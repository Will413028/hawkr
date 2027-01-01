//go:build integration

package characterization

import (
	"errors"
)

var (
	ErrNotPurchasable    = errors.New("買不到")
	ErrInsufficientStock = errors.New("庫存不足")
	ErrRejected          = errors.New("前置條件不成立")
)

type StockError struct {
	Available int64
}

func (e *StockError) Error() string { return "庫存不足" }

func (e *StockError) Is(target error) bool { return target == ErrInsufficientStock }

type Unavailable string

const (
	Available          Unavailable = ""
	NotPurchasable     Unavailable = "NOT_PURCHASABLE"
	OutOfStock         Unavailable = "OUT_OF_STOCK"
	InsufficientStock  Unavailable = "INSUFFICIENT_STOCK"
	UnspecifiedUnavail Unavailable = "UNSPECIFIED"
)

type Line struct {
	SkuID       string
	ProductID   string
	Title       string
	Price       *int64
	Quantity    int32
	Available   int32
	Unavailable Unavailable
	HasMessage  bool
}

type Group struct {
	StoreID          string
	Lines            []Line
	SelectedSubtotal int64
	HasFeePreview    bool
	FeeNotConfigured bool
	FeeAmount        *int64
	FeeAddressNeeded bool
}

type Cart struct {
	Groups        []Group
	TotalQuantity int32
	Destination   string
}

func (c Cart) Line(sku string) (Line, bool) {
	for _, g := range c.Groups {
		for _, l := range g.Lines {
			if l.SkuID == sku {
				return l, true
			}
		}
	}
	return Line{}, false
}

type Sku struct {
	SkuID     string
	ProductID string
	StoreID   string
	Title     string
	Price     int64
}
