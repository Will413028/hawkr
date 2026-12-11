package model

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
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

	ErrActiveRequiresGalleryImage = errors.New("catalog: an active product needs at least one gallery image")
	ErrActiveMeasure              = errors.New("catalog: product is covered by an active measure")
	ErrMatchReviewPending         = errors.New("catalog: product has an open content match review")

	ErrInvalidInput = errors.New("catalog: invalid input")

	ErrVersionConflict = errors.New("catalog: product version conflict")
	ErrCreateReplayed  = errors.New("catalog: request_id already used for a product of this store")
	ErrStockReplayed   = errors.New("catalog: request_id already used for a stock write of this store")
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
	CategoryIDs []uuid.UUID
	PriceMin    *int64
	PriceMax    *int64
	Hashtags    []string
	HashtagAll  bool
	StoreIDs    []int64
	OnSale      bool

	Query string
}

type SellerFilter struct {
	Status      ProductStatus
	StockStatus StockStatus
	Query       string
}

type AdminFilter struct {
	StoreID *int64
	Query   string
}

type StockMismatchError struct {
	SkuID   uuid.UUID
	Current int32
}

func (e *StockMismatchError) Error() string {
	return fmt.Sprintf("catalog: stock of sku %s is %d, not the expected quantity", e.SkuID, e.Current)
}

func SuggestedSafetyStock(weeklySales []int32) int32 {
	weeklySales = weeklySales[max(0, len(weeklySales)-SalesWindowWeeks):]
	var sum int64
	for _, w := range weeklySales {
		sum += int64(w)
	}
	if sum <= 0 {
		return SafetyStockNoSales
	}
	n := (sum*SafeCoverWeeks + SalesWindowWeeks - 1) / SalesWindowWeeks
	return int32(min(max(n, int64(SafetyStockFloor)), int64(math.MaxInt32)))
}

const (
	SalesWindowWeeks         = 8
	SafeCoverWeeks           = 2
	SafetyStockFloor   int32 = 5
	SafetyStockNoSales int32 = 10
)

const (
	ReasonRequired   = "REQUIRED"
	ReasonTooLong    = "TOO_LONG"
	ReasonTooMany    = "TOO_MANY"
	ReasonDuplicate  = "DUPLICATE"
	ReasonUnknown    = "UNKNOWN"
	ReasonOutOfRange = "OUT_OF_RANGE"
	ReasonInvalid    = "INVALID"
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
	MarkDeleted(ctx context.Context, assetIDs []uuid.UUID) error
	CopyToSecure(context.Context, media.Uploader, uuid.UUID) (uuid.UUID, error)
}

type Image struct {
	Token     string
	AssetID   uuid.UUID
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
	StockQty         int32
}

type Sku struct {
	ID               uuid.UUID
	Option1, Option2 string
	Price            int64
	CompareAtPrice   *int64
	StockQty         int32
}

type SkuState struct {
	Sku          Sku
	Availability Availability
}

type Hashtag struct{ Name, Display string }

type ProductInput struct {
	Title       string
	CategoryID  uuid.UUID
	Description []Block
	Gallery     []Image
	Axes        []Axis
	Skus        []SkuInput
	Hashtags    []string

	LowStockThreshold *int32
}

type Product struct {
	ID               uuid.UUID
	StoreID          int64
	CategoryID       uuid.UUID
	Title            string
	Status           ProductStatus
	FirstPublishedAt *time.Time
	MinPrice         int64
	MaxPrice         int64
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

	Version int64
}

type ProductSummary struct {
	ID               uuid.UUID
	StoreID          int64
	CategoryID       uuid.UUID
	Title            string
	Status           ProductStatus
	FirstPublishedAt *time.Time
	MinPrice         int64
	MaxPrice         int64
	SalesCount       int32
	FavoriteCount    int32
	RatingAverage    float64
	ReviewCount      int32
	CoverKey         string
	CreatedAt        time.Time

	TotalStock        int32
	SingleSkuID       *uuid.UUID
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

type HashtagCount struct {
	Name         string
	Display      string
	ProductCount int64
}
