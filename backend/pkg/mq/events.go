package mq

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type EventType string

const (
	EventTypePaymentSuccess EventType = "PAYMENT_SUCCESS"
	EventTypePaymentFailed  EventType = "PAYMENT_FAILED"
	EventTypePaymentExpired EventType = "PAYMENT_EXPIRED"

	EventTypeReviewCreated EventType = "REVIEW_CREATED"
	EventTypeReviewHidden  EventType = "REVIEW_HIDDEN"

	EventTypeAccountDeleted EventType = "ACCOUNT_DELETED"

	EventTypeSellerOnboarded   EventType = "SELLER_ONBOARDED"
	EventTypeSellerSuspended   EventType = "SELLER_SUSPENDED"
	EventTypeSellerUnsuspended EventType = "SELLER_UNSUSPENDED"

	EventTypeBuyerDeleted EventType = "BUYER_DELETED"
)

type BaseEvent struct {
	EventID       string            `json:"event_id"`
	EventType     EventType         `json:"event_type"`
	Version       string            `json:"version"`
	Timestamp     time.Time         `json:"timestamp"`
	Source        string            `json:"source"`
	CorrelationID string            `json:"correlation_id,omitempty"`
	Metadata      map[string]string `json:"metadata,omitempty"`
}

func NewBaseEvent(eventType EventType, source string) BaseEvent {
	return BaseEvent{
		EventID:   uuid.New().String(),
		EventType: eventType,
		Version:   "1.0",
		Timestamp: time.Now().UTC(),
		Source:    source,
		Metadata:  make(map[string]string),
	}
}

type ReviewCreatedEvent struct {
	BaseEvent
	ReviewID    int64    `json:"review_id"`
	OrderNo     string   `json:"order_no"`
	OrderItemID int64    `json:"order_item_id"`
	StoreID     int64    `json:"store_id"`
	BuyerID     int64    `json:"buyer_id"`
	Rating      int32    `json:"rating"`
	Content     string   `json:"content,omitempty"`
	ImageKeys   []string `json:"image_keys,omitempty"`
	CreatedAt   string   `json:"created_at,omitempty"`
	AvgRating   float64  `json:"avg_rating"`
	TotalCount  int64    `json:"total_count"`
}

func NewReviewCreatedEvent(reviewID int64, orderNo string, orderItemID int64, storeID, buyerID int64, rating int32, content string, imageKeys []string, createdAt string, avgRating float64, totalCount int64) *ReviewCreatedEvent {
	return &ReviewCreatedEvent{
		BaseEvent:   NewBaseEvent(EventTypeReviewCreated, "review-service"),
		ReviewID:    reviewID,
		OrderNo:     orderNo,
		OrderItemID: orderItemID,
		StoreID:     storeID,
		BuyerID:     buyerID,
		Rating:      rating,
		Content:     content,
		ImageKeys:   imageKeys,
		CreatedAt:   createdAt,
		AvgRating:   avgRating,
		TotalCount:  totalCount,
	}
}

type ProductViewedEvent struct {
	BaseEvent
	SellerID    int64  `json:"seller_id"`
	ProductName string `json:"product_name"`
	ProductID   int64  `json:"product_id"`
	StoreID     int64  `json:"store_id"`
}

type AccountDeletedEvent struct {
	BaseEvent
	AccountID int64 `json:"accountId"`
}

type BuyerDeletedEvent struct {
	BaseEvent
	AccountID int64 `json:"accountId"`
	BuyerID   int64 `json:"buyerId"`
}

type SellerOnboardedEvent struct {
	BaseEvent
	AccountID int64 `json:"accountId"`
	StoreID   int64 `json:"store_id"`
}

type SellerSuspendedEvent struct {
	BaseEvent
	SuspensionID int64  `json:"suspensionId,string"`
	AccountID    int64  `json:"accountId,string"`
	ReasonCode   string `json:"reasonCode"`
	ReasonLabel  string `json:"reasonLabel,omitempty"`
	StoreID      int64  `json:"store_id,string"`
}

type SellerUnsuspendedEvent struct {
	BaseEvent
	SuspensionID int64 `json:"suspensionId,string"`
	AccountID    int64 `json:"accountId,string"`
	StoreID      int64 `json:"store_id,string"`
}

func ToJSON(event interface{}) ([]byte, error) {
	return json.Marshal(event)
}

func FromJSON[T any](data []byte) (*T, error) {
	var event T
	if err := json.Unmarshal(data, &event); err != nil {
		return nil, err
	}
	return &event, nil
}
