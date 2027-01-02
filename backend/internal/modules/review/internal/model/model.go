package model

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const (
	MinRating = 1
	MaxRating = 5

	MaxContentRunes = 1000

	MaxImages = 4

	ReviewWindow = 30 * 24 * time.Hour

	OrderStatusCompleted = "COMPLETED"

	DefaultPageSize = 20
	MaxPageSize     = 100

	MaxStoreRatingStatsBatch = 100
)

type Reason string

const (
	ReasonAlreadyExists      Reason = "REVIEW_ALREADY_EXISTS"
	ReasonOrderNotFound      Reason = "ORDER_NOT_FOUND"
	ReasonOrderNotReviewable Reason = "ORDER_NOT_REVIEWABLE"
	ReasonItemHasNoProduct   Reason = "REVIEW_ITEM_HAS_NO_PRODUCT"
	ReasonWindowExpired      Reason = "REVIEW_WINDOW_EXPIRED"
	ReasonHidden             Reason = "REVIEW_HIDDEN"
	ReasonReplyTakenDown     Reason = "REVIEW_REPLY_TAKEN_DOWN"
	ReasonModerationRejected Reason = "MODERATION_REJECTED"
)

type reasoned struct {
	err    *apperr.Error
	reason Reason
}

func (e *reasoned) Error() string { return e.err.Error() }
func (e *reasoned) Unwrap() error { return e.err }

func WithReason(err *apperr.Error, r Reason) error { return &reasoned{err: err, reason: r} }

func ReasonOf(err error) Reason {
	var r *reasoned
	if errors.As(err, &r) {
		return r.reason
	}
	return ""
}

var ErrOrderNotFound = errors.New("review：訂單不存在")

type OrderForReview struct {
	OrderNo       string
	BuyerID       ids.BuyerID
	StoreID       ids.StoreID
	Status        string
	CompletedAt   time.Time
	FullyRefunded bool
	Items         []OrderItem
}

type OrderItem struct {
	OrderItemID ids.OrderItemID
	ProductID   ids.ProductID
	SkuName     string
	Price       int64
}

type ItemState string

const (
	ItemReviewable    ItemState = "REVIEWABLE"
	ItemReviewed      ItemState = "REVIEWED"
	ItemNotReviewable ItemState = "NOT_REVIEWABLE"
)

type StateCandidate struct {
	OrderItemID   ids.OrderItemID
	OrderStatus   string
	CompletedAt   time.Time
	FullyRefunded bool
	ProductID     ids.ProductID
}

type Orders interface {
	OrderForReview(ctx context.Context, orderNo string) (OrderForReview, error)
}

type Image struct {
	AssetID   ids.AssetID
	ObjectKey string
}

type Reply struct {
	Content   string
	RepliedAt time.Time
}

type Review struct {
	ID          uuid.UUID
	OrderNo     string
	OrderItemID ids.OrderItemID
	BuyerID     ids.BuyerID
	StoreID     ids.StoreID
	ProductID   ids.ProductID
	Rating      int
	Content     string
	Images      []Image
	SkuName     string
	Price       int64
	Currency    string
	CreatedAt   time.Time
	Reply       *Reply
}

type ReportedReview struct {
	ID        uuid.UUID
	BuyerID   ids.BuyerID
	StoreID   ids.StoreID
	ProductID ids.ProductID
	Rating    int
	Content   string

	AssetIDs  []string
	CreatedAt time.Time
	Reply     *Reply
}

type ReviewStore struct {
	StoreID ids.StoreID
	Public  bool
}

type Cursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

type Page struct {
	Reviews []Review
	Next    *Cursor
}

type Filter struct {
	Rating     int
	WithImages bool
}

type SubmitInput struct {
	BuyerID      ids.BuyerID
	OrderNo      string
	OrderItemID  ids.OrderItemID
	Rating       int
	Content      string
	StagedTokens []string
}

type ReplyInput struct {
	Store    seller.Store
	ReviewID uuid.UUID
	Content  string
}

type ContentPreview struct {
	ContentID uuid.UUID
	StoreID   ids.StoreID
	Body      string
}

type ProductStats struct {
	Count int64

	WithImagesCount int64
	Average         float64
	Distribution    [5]int64
}

type StoreStats struct {
	Count        int64
	Average      float64
	Distribution [5]int64
}

type StoreRating struct {
	Count   int64
	Average float64
}

type ReviewCreated struct {
	EventID    uuid.UUID
	OccurredAt time.Time
	ReviewID   uuid.UUID
	BuyerID    ids.BuyerID
	StoreID    ids.StoreID
	ProductID  ids.ProductID
}

type Catalog interface {
	SetRating(ctx context.Context, productID ids.ProductID, average float64, count int32) (storeID ids.StoreID, changed bool, err error)
}
