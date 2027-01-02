package model

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	ReceiptConfirmedWindow    = 7 * 24 * time.Hour
	UnconfirmedTransitGrace   = 14 * 24 * time.Hour
	UnconfirmedMinimumWindow  = 21 * 24 * time.Hour
	AfterSaleClosedGrace      = 3 * 24 * time.Hour
	NotReceivedRejectedWindow = 7 * 24 * time.Hour

	PaymentWindow          = 30 * time.Minute
	MaxItemQuantity        = 99
	MaxIdempotencyKeyRunes = 128
	MaxReceiverNameRunes   = 100
	MaxBuyerNoteRunes      = 500
)

type SellerOrdersChanged struct{ StoreID ids.StoreID }

const SellerOrdersChangedSubscriber = "notification.seller_workspace"

func PublishSellerOrdersChanged(ctx context.Context, bus *events.Bus, storeID ids.StoreID) error {
	return events.PublishRequired(ctx, bus, SellerOrdersChanged{StoreID: storeID}, SellerOrdersChangedSubscriber)
}

type Owner struct {
	BuyerID   ids.BuyerID
	AccountID ids.AccountID
}

type CheckoutItemInput struct {
	SkuID             ids.SkuID
	Quantity          int32
	ExpectedUnitPrice int64
	ExpectedCurrency  string
}

type PreviewStoreSelection struct {
	StoreID              ids.StoreID
	ShippingOptionHandle string
}

type ConfirmStoreSelection struct {
	StoreID                  ids.StoreID
	ShippingOptionHandle     string
	ExpectedShippingFee      int64
	ExpectedShippingCurrency string
	BuyerNote                string
}

type PreviewCheckoutInput struct {
	Owner           Owner
	Items           []CheckoutItemInput
	Destination     postaladdr.Address
	StoreSelections []PreviewStoreSelection
	VoucherID       *ids.VoucherID
}

type CheckoutItemPreview struct {
	SkuID        ids.SkuID
	ProductID    ids.ProductID
	ProductTitle string
	SkuName      string
	CoverKey     string
	Quantity     int32
	UnitPrice    int64
	LineTotal    int64
}

type CheckoutShippingOption struct {
	Handle         string
	Name           string
	Combined       bool
	Fee            int64
	TransitDaysMin int32
	TransitDaysMax int32
}

type CheckoutStorePreview struct {
	StoreID                      ids.StoreID
	Currency                     string
	Items                        []CheckoutItemPreview
	ItemsSubtotal                int64
	ShippingOptions              []CheckoutShippingOption
	SelectedShippingOptionHandle string
	ShippingFee                  int64
	DiscountAmount               int64
	PayableAmount                int64
	HandlingDays                 int32
}

type PreviewCheckoutResult struct {
	Currency         string
	Stores           []CheckoutStorePreview
	ItemsSubtotal    int64
	ShippingFeeTotal int64
	DiscountTotal    int64
	PayableTotal     int64
}

type ConfirmCheckoutInput struct {
	Owner           Owner
	IdempotencyKey  string
	Items           []CheckoutItemInput
	ReceiverName    string
	ReceiverPhone   string
	Destination     postaladdr.Address
	StoreSelections []ConfirmStoreSelection
	VoucherID       *ids.VoucherID
}

type CreatedOrder struct {
	OrderID        ids.OrderID
	OrderNo        string
	StoreID        ids.StoreID
	Status         Status
	Currency       string
	ItemsSubtotal  int64
	ShippingFee    int64
	DiscountAmount int64
	PayableAmount  int64
	PaymentDueAt   time.Time
}

type ConfirmCheckoutResult struct {
	CheckoutID   ids.CheckoutID
	Currency     string
	Orders       []CreatedOrder
	PayableTotal int64
}

type ShippingRecipient struct {
	ReceiverName  string
	ReceiverPhone string
	Destination   postaladdr.Address
}

func (r ShippingRecipient) AddressLines() (string, *string) {
	var first string
	var second *string
	if len(r.Destination.Lines) > 0 {
		first = r.Destination.Lines[0]
	}
	if len(r.Destination.Lines) > 1 {
		second = &r.Destination.Lines[1]
	}
	return first, second
}

type AcceptanceOrderInput struct {
	AcceptanceID   ids.QuoteAcceptanceID
	BuyerID        ids.BuyerID
	StoreID        ids.StoreID
	Currency       string
	GoodsAmount    int64
	ShippingAmount int64
	DealPrice      int64
	Recipient      ShippingRecipient
	HandlingDays   int32
	ProductTitle   string
	Quantity       int32
	Unit           string
	AcceptedAt     time.Time
}

type AcceptanceOrderResult struct {
	OrderNo       string
	PayableAmount int64
	PaymentDueAt  time.Time
}

type OrderPlaced struct {
	OrderID       ids.OrderID
	OrderNo       string
	CheckoutID    *ids.CheckoutID
	BuyerID       ids.BuyerID
	StoreID       ids.StoreID
	Status        Status
	Currency      string
	PayableAmount int64
	PlacedAt      time.Time
}

type CancellationReason string

const (
	CancelReasonPaymentTimeout         CancellationReason = "PAYMENT_TIMEOUT"
	CancelReasonStoreSuspended         CancellationReason = "STORE_SUSPENDED"
	CancelReasonStoreTerminated        CancellationReason = "STORE_TERMINATED"
	CancelReasonCheckoutGroupCancelled CancellationReason = "CHECKOUT_GROUP_CANCELLED"
	CancelReasonHandlingOverdue        CancellationReason = "HANDLING_OVERDUE"
	CancelReasonSellerCancelled        CancellationReason = "SELLER_CANCELLED"
	CancelReasonBuyerRequested         CancellationReason = "BUYER_REQUESTED"
)

type OrderPaid struct {
	OrderID       ids.OrderID
	OrderNo       string
	CheckoutID    *ids.CheckoutID
	BuyerID       ids.BuyerID
	StoreID       ids.StoreID
	Currency      string
	PayableAmount int64
	PaidAt        time.Time
	HandlingDueAt time.Time
}

type OrderCancelled struct {
	OrderID      ids.OrderID
	OrderNo      string
	CheckoutID   *ids.CheckoutID
	BuyerID      ids.BuyerID
	StoreID      ids.StoreID
	Role         CancellationRole
	ReasonCode   CancellationReason
	CancelledAt  time.Time
	Paid         bool
	Remark       string
	Currency     string
	RefundAmount int64

	GroupOrderNos     []string
	SuspensionEventID *uuid.UUID
	Actor             *delegatedactor.Actor
}

type OrderPersonalDataCleared struct {
	OrderID           ids.OrderID
	OrderNo           string
	QuoteAcceptanceID *ids.QuoteAcceptanceID
	OccurredAt        time.Time
}

type CheckoutPaid struct {
	CheckoutID   ids.CheckoutID
	BuyerID      ids.BuyerID
	Currency     string
	OrderIDs     []ids.OrderID
	OrderNos     []string
	PayableTotal int64
	PaidAt       time.Time
}

type OrderHandlingDueSoon struct {
	OrderID       ids.OrderID
	OrderNo       string
	StoreID       ids.StoreID
	HandlingDueAt time.Time
	WarnAt        time.Time
}

type Status string

const (
	StatusPendingPayment Status = "PENDING_PAYMENT"
	StatusPaid           Status = "PAID"
	StatusShipped        Status = "SHIPPED"
	StatusCompleted      Status = "COMPLETED"
	StatusCancelled      Status = "CANCELLED"
)

type SourceKind string

const (
	SourceCatalog SourceKind = "CATALOG"
	SourceQuote   SourceKind = "QUOTE"
)

type RateKind string

const (
	RateFlat    RateKind = "FLAT"
	RatePerItem RateKind = "PER_ITEM"
)

type CancellationRole string

const (
	RoleBuyer  CancellationRole = "BUYER"
	RoleSeller CancellationRole = "SELLER"
	RoleSystem CancellationRole = "SYSTEM"
)

type RefundState string

const (
	RefundStateInProgress   RefundState = "IN_PROGRESS"
	RefundStateRefunded     RefundState = "REFUNDED"
	RefundStateNotCompleted RefundState = "NOT_COMPLETED"
	RefundStateRevoked      RefundState = "REVOKED"
)

type OrderRefund struct {
	SourceID uuid.UUID
	State    RefundState
	Amount   int64
}

type ReturnStatus string

const (
	ReturnRequested   ReturnStatus = "REQUESTED"
	ReturnApproved    ReturnStatus = "APPROVED"
	ReturnShippedBack ReturnStatus = "SHIPPED_BACK"
	ReturnReceived    ReturnStatus = "RECEIVED"
	ReturnRejected    ReturnStatus = "REJECTED"
	ReturnWithdrawn   ReturnStatus = "WITHDRAWN"
	ReturnLapsed      ReturnStatus = "LAPSED"
)

type ReturnReasonCode string

const (
	ReturnReasonDefective      ReturnReasonCode = "DEFECTIVE"
	ReturnReasonWrongItem      ReturnReasonCode = "WRONG_ITEM"
	ReturnReasonNotAsDescribed ReturnReasonCode = "NOT_AS_DESCRIBED"
	ReturnReasonChangeOfMind   ReturnReasonCode = "CHANGE_OF_MIND"
	ReturnReasonOther          ReturnReasonCode = "OTHER"
)

type NotReceivedStatus string

const (
	NotReceivedReported  NotReceivedStatus = "REPORTED"
	NotReceivedApproved  NotReceivedStatus = "APPROVED"
	NotReceivedRejected  NotReceivedStatus = "REJECTED"
	NotReceivedWithdrawn NotReceivedStatus = "WITHDRAWN"
)

type EvidenceRole string

const (
	EvidenceBuyerClaim       EvidenceRole = "BUYER_CLAIM"
	EvidenceSellerInspection EvidenceRole = "SELLER_INSPECTION"
	EvidenceReturnLabel      EvidenceRole = "RETURN_LABEL"
)

type ReturnShippingPayer string

const (
	ShippingPaidByBuyer  ReturnShippingPayer = "BUYER"
	ShippingPaidBySeller ReturnShippingPayer = "SELLER"
)

type ReturnReceivedBy string

const (
	ReceivedBySeller   ReturnReceivedBy = "SELLER"
	ReceivedByDeadline ReturnReceivedBy = "DEADLINE"
)

type OrderShipped struct {
	OrderID         ids.OrderID
	OrderNo         string
	CheckoutID      *ids.CheckoutID
	BuyerID         ids.BuyerID
	StoreID         ids.StoreID
	Carrier         Carrier
	CarrierName     *string
	TrackingNo      string
	ShippedAt       time.Time
	CompletionDueAt time.Time
	Actor           *delegatedactor.Actor
}

type OrderReceiptConfirmed struct {
	OrderID         ids.OrderID
	OrderNo         string
	CheckoutID      *ids.CheckoutID
	BuyerID         ids.BuyerID
	StoreID         ids.StoreID
	ConfirmedAt     time.Time
	CompletionDueAt time.Time
}

type OrderCompleted struct {
	OrderID       ids.OrderID
	OrderNo       string
	CheckoutID    *ids.CheckoutID
	BuyerID       ids.BuyerID
	StoreID       ids.StoreID
	Currency      string
	PayableAmount int64
	CompletedAt   time.Time
	FullyRefunded bool
}

type Carrier string

const (
	CarrierBlackCat         Carrier = "BLACK_CAT"
	CarrierHsinchuLogistics Carrier = "HSINCHU_LOGISTICS"
	CarrierChunghwaPost     Carrier = "CHUNGHWA_POST"
	CarrierKerryTJLogistics Carrier = "KERRY_TJ_LOGISTICS"
	CarrierEcan             Carrier = "ECAN"
	CarrierSevenEleven      Carrier = "SEVEN_ELEVEN"
	CarrierFamilyMart       Carrier = "FAMILY_MART"
	CarrierHiLife           Carrier = "HILIFE"
	CarrierOKMart           Carrier = "OK_MART"
	CarrierOther            Carrier = "OTHER"
)

var Carriers = []Carrier{
	CarrierBlackCat, CarrierHsinchuLogistics, CarrierChunghwaPost, CarrierKerryTJLogistics, CarrierEcan,
	CarrierSevenEleven, CarrierFamilyMart, CarrierHiLife, CarrierOKMart, CarrierOther,
}

func (c Carrier) Valid() bool { return slices.Contains(Carriers, c) }

type CarrierDetails struct {
	Carrier    Carrier
	StoredName *string
	TrackingNo string
}

func NewCarrierDetails(l uitext.Locale, carrier Carrier, carrierName, trackingNo string) (CarrierDetails, error) {
	carrierName, trackingNo = trimtext.Trim(carrierName), trimtext.Trim(trackingNo)
	if !carrier.Valid() {
		return CarrierDetails{}, apperr.ForUser(apperr.KindInvalidInput, text.OrderingCarrierRequired(l)).On("carrier")
	}
	out := CarrierDetails{Carrier: carrier, TrackingNo: trackingNo}
	if carrier == CarrierOther {
		if n := utf8.RuneCountInString(carrierName); n < 1 || n > MaxShipOrderRequestCarrierNameRunes {
			return CarrierDetails{}, apperr.ForUser(apperr.KindInvalidInput, text.OrderingCarrierNameRequired(l, text.OrderingCarrierNameRequiredArgs{Max: MaxShipOrderRequestCarrierNameRunes})).On("carrier_name")
		}
		out.StoredName = &carrierName
	} else if carrierName != "" {
		return CarrierDetails{}, apperr.ForUser(apperr.KindInvalidInput, text.OrderingCarrierNameNotAllowed(l)).On("carrier_name")
	}
	if n := utf8.RuneCountInString(trackingNo); n < 1 || n > MaxShipOrderRequestTrackingNoRunes {
		return CarrierDetails{}, apperr.ForUser(apperr.KindInvalidInput, text.OrderingTrackingNoInvalid(l, text.OrderingTrackingNoInvalidArgs{Max: MaxShipOrderRequestTrackingNoRunes})).On("tracking_no")
	}
	return out, nil
}

func BusinessDayEnd(cal *bizcalendar.Calendar, from time.Time, days int) (time.Time, bool) {
	var day time.Time
	if days <= 0 {
		if _, ok := cal.IsBusinessDay(from); !ok {
			return time.Time{}, false
		}
		day = twtime.Day(from)
	} else {
		d, ok := cal.AddBusinessDays(from, days)
		if !ok {
			return time.Time{}, false
		}
		day = d
	}
	return time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, twtime.Taipei), true
}

func TransitEnd(cal *bizcalendar.Calendar, from time.Time, days int) (end time.Time, covered bool) {
	if end, ok := BusinessDayEnd(cal, from, days); ok {
		return end, true
	}
	day := twtime.Day(from).AddDate(0, 0, 2*max(days, 0)+1)
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, twtime.Taipei), false
}

type CompletionTrigger int

const (
	CompletionShipped CompletionTrigger = iota + 1
	CompletionReceiptConfirmed
	CompletionAfterSaleClosed
	CompletionNotReceivedRejected
)

type CompletionFacts struct {
	At         time.Time
	TransitEnd time.Time
	Current    time.Time
}

func CompletionDue(trigger CompletionTrigger, f CompletionFacts) time.Time {
	switch trigger {
	case CompletionShipped:
		return laterOf(f.TransitEnd.Add(UnconfirmedTransitGrace), f.At.Add(UnconfirmedMinimumWindow))
	case CompletionReceiptConfirmed:
		return f.At.Add(ReceiptConfirmedWindow)
	case CompletionAfterSaleClosed:
		return laterOf(f.Current, f.At.Add(AfterSaleClosedGrace))
	case CompletionNotReceivedRejected:
		return laterOf(f.Current, f.At.Add(NotReceivedRejectedWindow))
	}
	return f.Current
}

func CompletionDueAfterShipment(cal *bizcalendar.Calendar, shippedAt time.Time, transitDaysMax int) (time.Time, bool) {
	transitEnd, ok := BusinessDayEnd(cal, shippedAt, transitDaysMax)
	if !ok {
		return time.Time{}, false
	}
	return CompletionDue(CompletionShipped, CompletionFacts{At: shippedAt, TransitEnd: transitEnd}), true
}

func CompletionCovered(cal *bizcalendar.Calendar, from time.Time, handlingDays, transitDaysMax int) bool {
	handlingEnd, ok := BusinessDayEnd(cal, from, handlingDays)
	if !ok {
		return false
	}
	lastShipment := handlingEnd.Add(-time.Nanosecond)
	due, ok := CompletionDueAfterShipment(cal, lastShipment, transitDaysMax)
	if !ok {
		return false
	}
	through, ok := cal.CoveredThrough(lastShipment)
	return ok && !twtime.Day(due).After(through)
}

func laterOf(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func HandlingWarningAt(cal *bizcalendar.Calendar, paidAt, handlingDueAt time.Time) (time.Time, bool) {
	deadlineDay := twtime.Day(handlingDueAt.Add(-time.Nanosecond))
	for back := 1; back <= maxWarningLookback; back++ {
		day := deadlineDay.AddDate(0, 0, -back)
		business, ok := cal.IsBusinessDay(day)
		if !ok {
			return time.Time{}, false
		}
		if !business {
			continue
		}
		at := time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, twtime.Taipei)
		if !at.After(paidAt) || !at.Before(handlingDueAt) {
			return time.Time{}, false
		}
		return at, true
	}
	return time.Time{}, false
}

const maxWarningLookback = 31

const (
	cancellationRefundPrefix = "cancel"
	latePaymentRefundPrefix  = "late_pay"
)

func LatePaymentRefundKey(paymentID ids.PaymentID, orderNo string) string {
	return latePaymentRefundPrefix + ":" + paymentID.String() + ":" + orderNo
}

func CancellationRefundKey(cancellationID ids.CancellationID) string {
	return cancellationRefundPrefix + ":" + cancellationID.String()
}

func RefundCommandSource(requestKey string) (kind string, id uuid.UUID) {
	kind, raw, found := strings.Cut(requestKey, ":")
	if !found || kind == latePaymentRefundPrefix {
		return kind, uuid.Nil()
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return "", uuid.Nil()
	}
	return kind, id
}
