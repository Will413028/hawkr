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

const (
	ProvisioningCreating     = "CREATING_ORDER"
	ProvisioningOrderCreated = "ORDER_CREATED"
	ProvisioningOrderFailed  = "ORDER_FAILED"
)

type SellerQuote struct {
	ResponseType        string
	SpecNote            string
	UnitBasisQuantity   string
	UnitBasisUnit       string
	OfferedQuantity     string
	OfferedQuantityUnit string
	ConversionBasis     string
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

	OutsideBuyerRequestedRange bool
	Shortlisted                bool
	Acceptability              string
}

type SellerResponsePage struct {
	Responses     []BuyerSellerResponse
	NextPageToken string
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
	Provisioning      string
	OrderNo           *string
	PaymentDeadline   *time.Time
	Replayed          bool
}
