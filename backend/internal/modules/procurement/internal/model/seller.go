package model

import (
	"time"

	"uuid"
)

const (
	MaxSpecNoteRunes            = 1000
	MaxTermsNoteRunes           = 1000
	MaxDeviationDisclosureRunes = 1000
	MaxConversionBasisRunes     = 500
	MaxQuoteUnitRunes           = 32
	MaxQuantityTextRunes        = 32
	MaxReasonCodeRunes          = 64
	MinHandlingDays             = 1
	MaxHandlingDays             = 30
)

const (
	ResponseTypeManualQuote   = "MANUAL_QUOTE"
	ResponseTypeAcceptNonTerm = "ACCEPT_NON_PRICE_TERMS_WITH_QUOTE"
	TaxIncluded               = "TAX_INCLUDED"
	TaxExcluded               = "TAX_EXCLUDED"
	WriteClosedDeclined       = "DECLINED"
)

const (
	WriteClosedRequesterDeleted = "REQUESTER_DELETED"
	WriteClosedDeadlinePassed   = "DEADLINE_PASSED"
	WriteClosedActiveAcceptance = "ACTIVE_ACCEPTANCE"
	WriteClosedRequestChanged   = "REQUEST_CHANGED"
	WriteClosedRequestClosed    = "REQUEST_CLOSED"
)

type QuoteInput struct {
	ResponseType        string     `json:"responseType,omitempty"`
	SpecNote            string     `json:"specNote,omitempty"`
	UnitBasisQuantity   string     `json:"unitBasisQuantity,omitempty"`
	UnitBasisUnit       string     `json:"unitBasisUnit,omitempty"`
	OfferedQuantity     string     `json:"offeredQuantity,omitempty"`
	OfferedQuantityUnit string     `json:"offeredQuantityUnit,omitempty"`
	ConversionBasis     string     `json:"conversionBasis,omitempty"`
	Currency            string     `json:"currency,omitempty"`
	GoodsAmount         int64      `json:"goodsAmount,omitempty"`
	ShippingAmount      int64      `json:"shippingAmount,omitempty"`
	TaxAmount           int64      `json:"taxAmount,omitempty"`
	TaxInclusionBasis   string     `json:"taxInclusionBasis,omitempty"`
	TotalAmount         int64      `json:"totalAmount,omitempty"`
	HandlingDays        *int32     `json:"handlingDays,omitempty"`
	PromisedDelivery    *time.Time `json:"promisedDelivery,omitempty"`
	ValidUntil          *time.Time `json:"validUntil,omitempty"`
	TermsNote           string     `json:"termsNote,omitempty"`
	DeviationDisclosure string     `json:"deviationDisclosure,omitempty"`
}

type SellerPublicationSummary struct {
	PublicationID    uuid.UUID
	Version          int32
	SellerFacingHash string
	PublishedAt      time.Time
}

type SellerDraft struct {
	Version   int32
	UpdatedAt time.Time
	Quote     QuoteInput
}

type SellerResponseVersion struct {
	ResponseID          uuid.UUID
	Version             int32
	PublicationID       uuid.UUID
	Status              string
	PayloadHash         string
	SubmittedAt         time.Time
	SupersededByVersion int32
	OutsideRange        bool
	Quote               SellerQuote
	Replayed            bool
}

type SellerPublicationItem struct {
	Summary              SellerPublicationSummary
	Payload              SellerFacing
	LatestResponseStatus *string
	HasDraft             bool
	WriteClosedReason    string
}

type SellerPublicationPage struct {
	Items         []SellerPublicationItem
	NextPageToken string
}

type SellerPublicationDetail struct {
	Summary SellerPublicationSummary
	Payload SellerFacing
	Draft   *SellerDraft
	Latest  *SellerResponseVersion

	WriteClosedReason string
}

type ResponseClosure struct {
	ResponseID        uuid.UUID
	PublicationID     uuid.UUID
	LatestVersion     int32
	WithdrawnVersion  int32
	WriteClosedAt     *time.Time
	WriteClosedReason string
}
