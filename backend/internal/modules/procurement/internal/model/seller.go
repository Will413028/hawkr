package model

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const (
	MaxSpecNoteRunes            = 1000
	MaxTermsNoteRunes           = 1000
	MaxDeviationDisclosureRunes = 1000
	MaxReasonCodeRunes          = 64
	MaxQuantity                 = 1_000_000
	MinHandlingDays             = 1
	MaxHandlingDays             = 30
)

const (
	ResponseTypeManualQuote   = "MANUAL_QUOTE"
	ResponseTypeAcceptNonTerm = "ACCEPT_NON_PRICE_TERMS_WITH_QUOTE"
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
	ResponseType         string
	SpecNote             string
	OfferedQuantity      int32
	Currency             string
	GoodsAmount          int64
	ShippingAmount       int64
	TotalAmount          int64
	HandlingDays         *int32
	PromisedDeliveryDate *time.Time
	ValidDays            int32
	TermsNote            string
	DeviationDisclosure  string
}

type SellerPublicationSummary struct {
	PublicationID    ids.RfqPublicationID
	Version          int32
	SellerFacingHash string
	PublishedAt      time.Time
}

type SellerResponseVersion struct {
	ResponseID          ids.SellerResponseID
	Version             int32
	PublicationID       ids.RfqPublicationID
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
	WriteClosedReason    string
	Acceptance           *SellerAcceptance
}

type SellerAcceptance struct {
	OrderNo string
	Version int32
}

type SellerPublicationPage struct {
	Items         []SellerPublicationItem
	NextPageToken string
}

type SellerPublicationDetail struct {
	Summary SellerPublicationSummary
	Payload SellerFacing
	Latest  *SellerResponseVersion

	WriteClosedReason string
	Acceptance        *SellerAcceptance
}

type ResponseClosure struct {
	ResponseID        ids.SellerResponseID
	PublicationID     ids.RfqPublicationID
	LatestVersion     int32
	WithdrawnVersion  int32
	WriteClosedAt     *time.Time
	WriteClosedReason string
}
