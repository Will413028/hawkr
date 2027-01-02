package model

import (
	"time"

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
	ApprovalID       ids.PublicationApprovalID
	ApprovalVersion  int32
	AudienceHash     string
	SellerFacingHash string
	Payload          SellerFacing
	ExpiresAt        time.Time
	RecipientCount   int32
}

type Publication struct {
	ID               ids.RfqPublicationID
	Version          int32
	State            string
	AudienceHash     string
	SellerFacingHash string
	PublishedAt      time.Time
	Replayed         bool
}

type RfqInvite struct {
	InviteID ids.PublicationInviteID
	StoreID  ids.StoreID
}

type RfqPublished struct {
	PublicationID ids.RfqPublicationID
	RequestID     ids.ProcurementRequestID
	ApprovalID    ids.PublicationApprovalID
	BuyerID       ids.BuyerID
	PublishedAt   time.Time
	Invites       []RfqInvite
}

type ReferenceImage struct {
	ID        ids.ReferenceImageID
	ObjectKey string
}
