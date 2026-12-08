package characterization

import (
	"context"
	"errors"

	ch "github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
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

type Driver interface {
	Legacy() bool

	StoreOf(c ch.Caller) string

	Unknown() string

	Categories(ctx context.Context, c ch.Caller) ([]Category, error)

	SellerCreate(ctx context.Context, c ch.Caller, in ProductInput) (Product, error)
	SellerGet(ctx context.Context, c ch.Caller, id string) (Product, error)

	SellerList(ctx context.Context, c ch.Caller, keyword string) ([]Product, error)

	SellerUpdate(ctx context.Context, c ch.Caller, id string, in ProductInput) (Product, error)

	SellerSetStock(ctx context.Context, c ch.Caller, id string, quantity, expected int64) error

	SellerSetListed(ctx context.Context, c ch.Caller, id string, listed bool) error
	SellerDelete(ctx context.Context, c ch.Caller, id string) error

	PublicGet(ctx context.Context, c ch.Caller, id string) (Product, error)
	PublicList(ctx context.Context, c ch.Caller, q PublicQuery) ([]Product, error)
	Search(ctx context.Context, c ch.Caller, keyword string) ([]Product, error)
	Suggest(ctx context.Context, c ch.Caller, prefix string) ([]string, error)
	HashtagAutocomplete(ctx context.Context, c ch.Caller, prefix string) ([]Hashtag, error)

	AdminList(ctx context.Context, c ch.Caller, keyword string) ([]Product, error)
	AdminGet(ctx context.Context, c ch.Caller, id string) (Product, error)
}
