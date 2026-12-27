package model

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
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
	MaxHideReasonRunes       = 500
	MaxSourceRefRunes        = 200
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
	BuyerID       int64
	StoreID       int64
	Status        string
	CompletedAt   time.Time
	FullyRefunded bool
	Items         []OrderItem
}

type OrderItem struct {
	OrderItemID uuid.UUID
	ProductID   uuid.UUID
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
	OrderItemID   uuid.UUID
	OrderStatus   string
	CompletedAt   time.Time
	FullyRefunded bool
	ProductID     uuid.UUID
}

type Orders interface {
	OrderForReview(ctx context.Context, orderNo string) (OrderForReview, error)
}

type Image struct {
	AssetID   uuid.UUID
	ObjectKey string
}

type Reply struct {
	Content   string
	RepliedAt time.Time
}

type Review struct {
	ID          uuid.UUID
	OrderNo     string
	OrderItemID uuid.UUID
	BuyerID     int64
	StoreID     int64
	ProductID   uuid.UUID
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
	BuyerID   int64
	StoreID   int64
	ProductID uuid.UUID
	Rating    int
	Content   string

	AssetIDs  []string
	CreatedAt time.Time
	Reply     *Reply
}

type ReviewStore struct {
	StoreID int64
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
	BuyerID      int64
	OrderNo      string
	OrderItemID  uuid.UUID
	Rating       int
	Content      string
	StagedTokens []string
}

type ReplyInput struct {
	Store    seller.Store
	ReviewID uuid.UUID
	Content  string
}

type HideInput struct {
	EnforcementID  uuid.UUID
	AppealDeadline time.Time
	ReviewID       uuid.UUID
	Category       string
	Text           string
	SourceRef      string
	AdminID        int64
}

type RestoreInput struct {
	EnforcementID uuid.UUID
	ReviewID      uuid.UUID
	AdminID       int64
	Reason        string
	Cause         policy.RestoreCause

	SourceRef string
}

type HiddenContent struct {
	HideID    uuid.UUID
	ContentID uuid.UUID
	StoreID   int64
	Body      string
	Text      string
}

type Hide struct {
	ID         uuid.UUID
	ReviewID   uuid.UUID
	Category   string
	Text       string
	SourceRef  string
	AdminID    int64
	HiddenAt   time.Time
	RestoredAt *time.Time
	Created    bool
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
	BuyerID    int64
	StoreID    int64
	ProductID  uuid.UUID
}

type Catalog interface {
	LockProduct(ctx context.Context, productID uuid.UUID) (catalog.Rating, error)
	SetRating(ctx context.Context, productID uuid.UUID, average float64, count int32) error
}

type ReviewHidden struct {
	EventID        uuid.UUID
	OccurredAt     time.Time
	SanctionID     uuid.UUID
	ReviewID       uuid.UUID
	BuyerID        int64
	Category       policy.Category
	SourceRef      string
	EnforcementID  uuid.UUID
	AppealDeadline time.Time
}

type ReviewRestored struct {
	EventID       uuid.UUID
	OccurredAt    time.Time
	SanctionID    uuid.UUID
	ReviewID      uuid.UUID
	BuyerID       int64
	Category      policy.Category
	SourceRef     string
	EnforcementID uuid.UUID
	Cause         policy.RestoreCause
}
