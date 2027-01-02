package model

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type ProductStatus string

const (
	StatusDraft    ProductStatus = "DRAFT"
	StatusActive   ProductStatus = "ACTIVE"
	StatusArchived ProductStatus = "ARCHIVED"
)

func (s ProductStatus) Valid() bool {
	return s == StatusDraft || s == StatusActive || s == StatusArchived
}

type Availability string

const (
	AvailabilityInStock      Availability = "IN_STOCK"
	AvailabilityOutOfStock   Availability = "OUT_OF_STOCK"
	AvailabilityDiscontinued Availability = "DISCONTINUED"
)

func AvailabilityOf(status ProductStatus, inStock bool) Availability {
	switch {
	case status != StatusActive:
		return AvailabilityDiscontinued
	case inStock:
		return AvailabilityInStock
	default:
		return AvailabilityOutOfStock
	}
}

const MaxListPageSize int32 = 100

var (
	ErrProductNotFound = errors.New("catalog: product not found")

	ErrLinkProductUnavailable = errors.New("catalog: linked product does not exist or is not listed")
	ErrLinkProductNotOwned    = errors.New("catalog: linked product belongs to another store")

	ErrActiveRequiresGalleryImage = errors.New("catalog: an active product needs at least one gallery image")
	ErrActiveMeasure              = errors.New("catalog: product is covered by an active measure")

	ErrInvalidInput = errors.New("catalog: invalid input")

	ErrVersionConflict = errors.New("catalog: product version conflict")
	ErrNotPublished    = errors.New("catalog: a draft product cannot be unpublished by delegation")
)

const (
	DefaultLowStockThreshold int32 = 5
	MaxLowStockThreshold     int32 = 9999
)

func Etag(version int64) string { return strconv.FormatInt(version, 10) }

func ParseEtag(etag string) (int64, error) {
	v, err := strconv.ParseInt(etag, 10, 64)
	if err != nil || v < 1 || Etag(v) != etag {
		return 0, Invalid("Etag", ReasonInvalid)
	}
	return v, nil
}

type ProductSort string

const (
	SortLatest    ProductSort = "LATEST"
	SortPriceAsc  ProductSort = "PRICE_ASC"
	SortPriceDesc ProductSort = "PRICE_DESC"
	SortSales     ProductSort = "SALES"
	SortRating    ProductSort = "RATING"
	SortRelevance ProductSort = "RELEVANCE"
)

type StockStatus string

const (
	StockLow        StockStatus = "LOW"
	StockOutOfStock StockStatus = "OUT_OF_STOCK"
)

type PublicFilter struct {
	CategoryIDs   []ids.CategoryID
	PriceMin      *int64
	PriceMax      *int64
	PriceCurrency string
	Hashtags      []string
	HashtagAll    bool
	StoreIDs      []ids.StoreID
	OnSale        bool

	Query string
}

type SellerFilter struct {
	Status      ProductStatus
	StockStatus StockStatus
	Query       string
}

type AdminFilter struct {
	StoreID *ids.StoreID
	Status  ProductStatus
	Query   string
}

type AdminProductStats struct {
	Total    int32
	Draft    int32
	Active   int32
	Archived int32
}

type StockMismatchError struct {
	SkuID   ids.SkuID
	Current int32
}

func (e *StockMismatchError) Error() string {
	return fmt.Sprintf("catalog: stock of sku %s is %d, not the expected quantity", e.SkuID, e.Current)
}

const (
	ReasonRequired         = "REQUIRED"
	ReasonTooLong          = "TOO_LONG"
	ReasonTooMany          = "TOO_MANY"
	ReasonDuplicate        = "DUPLICATE"
	ReasonUnknown          = "UNKNOWN"
	ReasonOutOfRange       = "OUT_OF_RANGE"
	ReasonInvalid          = "INVALID"
	ReasonCurrencyMismatch = "CURRENCY_MISMATCH"
)

type InvalidInputError struct {
	Field  string
	Reason string
	Cause  error
}

func (e *InvalidInputError) Error() string {
	return fmt.Sprintf("catalog: invalid input: %s: %s", e.Field, e.Reason)
}

func (e *InvalidInputError) Is(target error) bool { return target == ErrInvalidInput }

func (e *InvalidInputError) Unwrap() error { return e.Cause }

func Invalid(field, reason string) *InvalidInputError {
	return &InvalidInputError{Field: field, Reason: reason}
}

type Media interface {
	Confirm(ctx context.Context, uploader media.Uploader, token string, want media.Visibility) (media.ConfirmedAsset, error)
	MarkDeleted(ctx context.Context, assetIDs []ids.AssetID) error
	CopyToSecure(context.Context, media.Uploader, ids.AssetID) (ids.AssetID, error)
}

type Image struct {
	Token     string
	AssetID   ids.AssetID
	ObjectKey string
	Alt       string
}

type BlockKind string

const (
	BlockParagraph BlockKind = "paragraph"
	BlockImage     BlockKind = "image"
	BlockList      BlockKind = "list"
	BlockTable     BlockKind = "table"
)

type Block struct {
	Kind  BlockKind
	Text  string
	Image *Image
	Items []string
	Rows  [][]string
}

type Axis struct {
	Name   string
	Values []string
}

type SkuInput struct {
	Option1, Option2 string
	Price            int64
	CompareAtPrice   *int64
	Currency         string
	StockQty         int32
}

type Sku struct {
	ID               ids.SkuID
	Option1, Option2 string
	Price            int64
	CompareAtPrice   *int64
	Currency         string
	StockQty         int32
}

type SkuState struct {
	Sku          Sku
	Availability Availability
}

type Hashtag struct{ Name, Display string }

type ProductInput struct {
	Title       string
	CategoryID  ids.CategoryID
	Description []Block
	Gallery     []Image
	Axes        []Axis
	Skus        []SkuInput
	Hashtags    []string

	LowStockThreshold *int32
	ShippingProfileID *ids.ShippingProfileID
}

type Product struct {
	ID               ids.ProductID
	StoreID          ids.StoreID
	CategoryID       ids.CategoryID
	Title            string
	Status           ProductStatus
	FirstPublishedAt *time.Time
	MinPrice         int64
	MaxPrice         int64
	Currency         string
	SalesCount       int32
	FavoriteCount    int32
	RatingAverage    float64
	ReviewCount      int32
	Description      []Block
	Gallery          []Image
	Axes             []Axis
	Skus             []Sku
	Hashtags         []Hashtag
	CreatedAt        time.Time
	UpdatedAt        time.Time

	LowStockThreshold *int32
	ShippingProfileID *ids.ShippingProfileID

	Version int64
}

type ProductSummary struct {
	ID               ids.ProductID
	StoreID          ids.StoreID
	CategoryID       ids.CategoryID
	Title            string
	Status           ProductStatus
	FirstPublishedAt *time.Time
	MinPrice         int64
	MaxPrice         int64
	Currency         string
	SalesCount       int32
	FavoriteCount    int32
	RatingAverage    float64
	ReviewCount      int32
	CoverKey         string
	CreatedAt        time.Time

	TotalStock        int32
	SingleSkuID       *ids.SkuID
	LowStockThreshold *int32
	Version           int64

	CompareAtMinPrice *int64
	CompareAtMaxPrice *int64
}

type ProductCard struct {
	ProductSummary
	Visible bool
}

type ListCursor struct {
	Key int64
	ID  uuid.UUID
}

type ProductPage struct {
	Items []ProductSummary
	Next  *ListCursor
}

type CappedCount struct {
	Size       int32
	LowerBound bool
}

type CategoryCount struct {
	CategoryID ids.CategoryID
	Count      int32
}

type PriceRange struct {
	Min      int64
	Max      int64
	Currency string
}

type FilterOptions struct {
	Categories  []CategoryCount
	OnSaleCount int32
	Price       *PriceRange
	Total       CappedCount
}

type HashtagCount struct {
	Name         string
	Display      string
	ProductCount int64
}
