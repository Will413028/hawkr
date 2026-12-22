package model

import (
	"time"

	"uuid"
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
	BasisQuantity                      int32
	BasisUnit                          string
	Total                              *QuoteTotal
}

type SellerFacing struct {
	Item, ItemLabel            string
	Quantity                   *int32
	Unit, Packaging            *string
	DeliveryArea               DeliveryArea
	DeliveryDate, ResponseDate *time.Time
	BuyerNote                  string
	BasisQuantity              int32
	BasisUnit                  string
	Currency                   string
	LowerBoundAmount           int64
	UpperBoundAmount           int64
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
	StoreID  int64
}

type RfqPublished struct {
	PublicationID, RequestID, ApprovalID uuid.UUID
	BuyerID                              int64
	PublishedAt                          time.Time
	Invites                              []RfqInvite
}
