package model

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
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
	ResponseType         string
	SpecNote             string
	OfferedQuantity      int32
	Currency             string
	GoodsAmount          int64
	ShippingAmount       int64
	TotalAmount          int64
	HandlingDays         int32
	PromisedDeliveryDate *time.Time
	ValidUntil           time.Time
	TermsNote            string
	DeviationDisclosure  string
}

type BuyerSellerResponse struct {
	ID          ids.SellerResponseID
	Version     int32
	Status      string
	PayloadHash string
	SubmittedAt time.Time
	StoreID     ids.StoreID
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
	StoreID          ids.StoreID
	Item, Spec       string
	ReferenceImages  []ReferenceImage
	Quantity         int32
	Unit             string
	Currency         string
	GoodsAmount      int64
	ShippingAmount   int64
	TotalAmount      int64
	HandlingDays     int32
	ValidUntil       time.Time
	DeliveryArea     DeliveryArea
	Acceptability    string
	SellerFacingHash string
	Version          int32
}

type ShortlistEntry struct {
	SellerResponseID ids.SellerResponseID
	Version          int32
	Present          bool
}

type Acceptance struct {
	ID                ids.QuoteAcceptanceID
	SellerResponseID  ids.SellerResponseID
	Version           int32
	Currency          string
	AcceptedDealPrice int64
	AcceptedAt        time.Time
	OrderNo           string
	PaymentDeadline   *time.Time
	Replayed          bool
}
