package model

import (
	"time"

	"uuid"
)

const (
	ResponseActive     = "ACTIVE"
	ResponseSuperseded = "SUPERSEDED"
	ResponseWithdrawn  = "WITHDRAWN"
	ResponseExpired    = "EXPIRED"
)

const (
	AcceptabilityAcceptable = "ACCEPTABLE"
	AcceptabilityExpired    = "EXPIRED"
	AcceptabilityWithdrawn  = "WITHDRAWN"
	AcceptabilitySuperseded = "SUPERSEDED"
	AcceptabilityIneligible = "INELIGIBLE"

	AcceptabilityRequestChanged = "REQUEST_CHANGED"
)

type SellerQuote struct {
	ResponseType        string
	SpecNote            string
	OfferedQuantity     int32
	Currency            string
	GoodsAmount         int64
	ShippingAmount      int64
	TaxAmount           int64
	TaxInclusionBasis   string
	TotalAmount         int64
	HandlingDays        int32
	PromisedDelivery    *time.Time
	ValidUntil          time.Time
	TermsNote           string
	DeviationDisclosure string
}

type BuyerSellerResponse struct {
	ID          uuid.UUID
	Version     int32
	Status      string
	PayloadHash string
	SubmittedAt time.Time
	StoreID     int64
	Quote       SellerQuote
	Unit        string

	OutsideBuyerRequestedRange bool
	Shortlisted                bool
	Acceptability              string
}

type SellerResponsePage struct {
	Responses     []BuyerSellerResponse
	NextPageToken string
}

type QuoteCheckout struct {
	StoreID          int64
	Item, Spec       string
	ReferenceImages  []ReferenceImage
	Quantity         int32
	Unit             string
	Currency         string
	GoodsAmount      int64
	ShippingAmount   int64
	TaxAmount        int64
	TotalAmount      int64
	HandlingDays     int32
	ValidUntil       time.Time
	DeliveryArea     DeliveryArea
	Acceptability    string
	SellerFacingHash string
	Version          int32
}

type ShortlistEntry struct {
	SellerResponseID uuid.UUID
	Version          int32
	Present          bool
}

type Acceptance struct {
	ID                uuid.UUID
	SellerResponseID  uuid.UUID
	Version           int32
	Currency          string
	AcceptedDealPrice int64
	AcceptedAt        time.Time
	OrderNo           string
	PaymentDeadline   *time.Time
	Replayed          bool
}
