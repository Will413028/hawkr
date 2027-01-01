package characterization

import (
	"errors"
)

const (
	StoreSeller  = "1009"
	StoreSeller2 = "1004"
)

var ErrWrongStatus = errors.New("商品狀態不允許此操作")

var ErrStockMismatch = errors.New("庫存已經變動")

type Status string

const (
	StatusDraft    Status = "DRAFT"
	StatusActive   Status = "ACTIVE"
	StatusArchived Status = "ARCHIVED"
)

type ProductInput struct {
	Name       string
	CategoryID string
	Price      int64
	ListPrice  int64
	Stock      int64
	Hashtags   []string

	MainImage bool
}

type Product struct {
	ID          string
	Name        string
	StoreID     string
	CategoryID  string
	Status      Status
	PriceMin    int64
	PriceMax    int64
	Stock       int64
	Hashtags    []string
	Purchasable bool
}

type Category struct {
	ID       string
	Name     string
	ParentID string
	Leaf     bool
}

type PublicQuery struct {
	Keyword    string
	CategoryID string
	StoreID    string
	PriceMin   int64
	PriceMax   int64
}

type Hashtag struct {
	Name  string
	Count int64
}
