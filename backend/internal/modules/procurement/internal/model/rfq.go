package model

import (
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const PublicationStatePublished = "PUBLISHED"

type QuoteTotal struct {
	Currency                           string
	LowerBoundAmount, UpperBoundAmount int64
	Quantity                           int32
	Unit                               string
}

type PriceQuote struct {
	Currency                           string
	LowerBoundAmount, UpperBoundAmount int64
	Total                              *QuoteTotal
}

type SellerFacing struct {
	Item, ItemLabel    string
	Quantity           *int32
	Unit               *string
	Spec               string
	ReferenceImages    []ReferenceImage
	DeliveryArea       DeliveryArea
	DeliveryDate       *time.Time
	ResponseDate       time.Time
	BuyerNote          string
	ExactMatchRequired bool
	Currency           string
	LowerBoundAmount   int64
	UpperBoundAmount   int64
}

type PublicationPreview struct {
	ApprovalID       uuid.UUID
	ApprovalVersion  int32
	AudienceHash     string
	SellerFacingHash string
	Payload          SellerFacing
	ExpiresAt        time.Time
	RecipientCount   int32
}

type Publication struct {
	ID               uuid.UUID
	Version          int32
	State            string
	AudienceHash     string
	SellerFacingHash string
	PublishedAt      time.Time
	Replayed         bool
}

type RfqInvite struct {
	InviteID uuid.UUID
	StoreID  ids.StoreID
}

type RfqPublished struct {
	PublicationID, RequestID, ApprovalID uuid.UUID
	BuyerID                              ids.BuyerID
	PublishedAt                          time.Time
	Invites                              []RfqInvite
}

type ReferenceImage struct {
	ID        uuid.UUID
	ObjectKey string
}
