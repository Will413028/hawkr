package model

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

const (
	PaymentWindow          = 30 * time.Minute
	MaxItemQuantity        = 99
	MaxIdempotencyKeyRunes = 128
	MaxReceiverNameRunes   = 100
	MaxBuyerNoteRunes      = 500
)

type Owner struct {
	BuyerID   int64
	AccountID int64
}

type CheckoutItemInput struct {
	SkuID             uuid.UUID
	Quantity          int32
	ExpectedUnitPrice int64
	ExpectedCurrency  string
}

type PreviewStoreSelection struct {
	StoreID              int64
	ShippingOptionHandle string
}

type ConfirmStoreSelection struct {
	StoreID                  int64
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
	VoucherID       *uuid.UUID
}

type CheckoutItemPreview struct {
	SkuID        uuid.UUID
	ProductID    uuid.UUID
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
	StoreID                      int64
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
	VoucherID       *uuid.UUID
}

type CreatedOrder struct {
	OrderID        uuid.UUID
	OrderNo        string
	StoreID        int64
	Status         Status
	Currency       string
	ItemsSubtotal  int64
	ShippingFee    int64
	DiscountAmount int64
	PayableAmount  int64
	PaymentDueAt   time.Time
}

type ConfirmCheckoutResult struct {
	CheckoutID   uuid.UUID
	Currency     string
	Orders       []CreatedOrder
	PayableTotal int64
}

type OrderPlaced struct {
	OrderID       uuid.UUID
	OrderNo       string
	CheckoutID    *uuid.UUID
	BuyerID       int64
	StoreID       int64
	Status        Status
	Currency      string
	PayableAmount int64
	PlacedAt      time.Time
}

type CancellationReason string

const (
	CancelReasonPaymentTimeout         CancellationReason = "PAYMENT_TIMEOUT"
	CancelReasonStoreSuspended         CancellationReason = "STORE_SUSPENDED"
	CancelReasonCheckoutGroupCancelled CancellationReason = "CHECKOUT_GROUP_CANCELLED"
)

type OrderPaid struct {
	OrderID       uuid.UUID
	OrderNo       string
	CheckoutID    *uuid.UUID
	BuyerID       int64
	StoreID       int64
	Currency      string
	PayableAmount int64
	PaidAt        time.Time
	HandlingDueAt time.Time
}

type OrderCancelled struct {
	OrderID     uuid.UUID
	OrderNo     string
	CheckoutID  *uuid.UUID
	BuyerID     int64
	StoreID     int64
	Role        CancellationRole
	ReasonCode  CancellationReason
	CancelledAt time.Time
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
)
