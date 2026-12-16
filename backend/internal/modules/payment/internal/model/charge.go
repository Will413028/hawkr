package model

import (
	"time"

	"uuid"
)

type PaymentStatus string

const (
	PaymentCreating PaymentStatus = "CREATING"

	PaymentAwaitingPayment PaymentStatus = "AWAITING_PAYMENT"

	PaymentProcessing PaymentStatus = "PROCESSING"

	PaymentSucceeded PaymentStatus = "SUCCEEDED"

	PaymentCanceled PaymentStatus = "CANCELED"

	PaymentCreateFailed PaymentStatus = "CREATE_FAILED"

	PaymentAnomaly PaymentStatus = "ANOMALY"
)

func PaymentStatusValues() []PaymentStatus {
	return []PaymentStatus{PaymentCreating, PaymentAwaitingPayment, PaymentProcessing, PaymentSucceeded, PaymentCanceled, PaymentCreateFailed, PaymentAnomaly}
}

type TransferStatus string

const (
	TransferPending TransferStatus = "PENDING"

	TransferSucceeded TransferStatus = "SUCCEEDED"

	TransferFailed TransferStatus = "FAILED"

	TransferAnomaly TransferStatus = "ANOMALY"
)

func TransferStatusValues() []TransferStatus {
	return []TransferStatus{TransferPending, TransferSucceeded, TransferFailed, TransferAnomaly}
}

type Transfer struct {
	ID             uuid.UUID
	PaymentOrderID uuid.UUID
	StoreID        int64
	Amount         int64
	ReversedAmount int64
	Status         TransferStatus

	FailureReason string
	CreatedAt     time.Time
}

type RefundStatus string

const (
	RefundPending RefundStatus = "PENDING"

	RefundRefunding RefundStatus = "REFUNDING"

	RefundSucceeded RefundStatus = "SUCCEEDED"

	RefundFailed RefundStatus = "FAILED"

	RefundAnomaly RefundStatus = "ANOMALY"
)

func RefundStatusValues() []RefundStatus {
	return []RefundStatus{RefundPending, RefundRefunding, RefundSucceeded, RefundFailed, RefundAnomaly}
}

type ReversalStatus string

const (
	ReversalNone ReversalStatus = "NONE"

	ReversalWaiting ReversalStatus = "WAITING"

	ReversalReversing ReversalStatus = "REVERSING"

	ReversalReversed ReversalStatus = "REVERSED"

	ReversalReleased ReversalStatus = "RELEASED"

	ReversalAnomaly ReversalStatus = "ANOMALY"
)

func ReversalStatusValues() []ReversalStatus {
	return []ReversalStatus{ReversalNone, ReversalWaiting, ReversalReversing, ReversalReversed, ReversalReleased, ReversalAnomaly}
}

type TopupStatus string

const (
	TopupNone TopupStatus = "NONE"

	TopupWaiting TopupStatus = "WAITING"

	TopupSending TopupStatus = "SENDING"

	TopupDone TopupStatus = "DONE"

	TopupReleased TopupStatus = "RELEASED"

	TopupAnomaly TopupStatus = "ANOMALY"
)

func TopupStatusValues() []TopupStatus {
	return []TopupStatus{TopupNone, TopupWaiting, TopupSending, TopupDone, TopupReleased, TopupAnomaly}
}

type PaymentOrder struct {
	ID      uuid.UUID
	OrderNo string
	StoreID int64
	Amount  int64
}

type Payment struct {
	ID        uuid.UUID
	BuyerID   int64
	Amount    int64
	Provider  string
	Status    PaymentStatus
	PaidAt    *time.Time
	LastError string
	CreatedAt time.Time

	Orders []PaymentOrder

	ClientSecret string
}

type OrderPayment struct {
	Payment
	Order PaymentOrder
}

type PaymentChanged struct {
	OccurredAt time.Time
	PaymentID  uuid.UUID
	BuyerID    int64

	Amount   int64
	Orders   []PaymentOrder
	Provider string
	Status   PaymentStatus

	Previous  PaymentStatus
	PaidAt    *time.Time
	LastError string
}

type ExcessPaid struct {
	AttemptID         uuid.UUID
	PaymentID         uuid.UUID
	Provider          string
	ExternalPaymentID string
	ExcessPaidAt      time.Time
}

type AnomalyKind string

const (
	AnomalyPayment  AnomalyKind = "payment"
	AnomalyTransfer AnomalyKind = "transfer"
	AnomalyRefund   AnomalyKind = "refund"

	AnomalyReversal AnomalyKind = "reversal"

	AnomalyTopup AnomalyKind = "topup"
)

type MoneyAnomaly struct {
	OccurredAt time.Time
	Kind       AnomalyKind
	ObjectID   uuid.UUID
	PaymentID  uuid.UUID

	PaymentOrderID uuid.UUID
	Reason         string
}

type AnomalyOutcome string

const (
	AnomalySucceeded AnomalyOutcome = "SUCCEEDED"
	AnomalyFailed    AnomalyOutcome = "FAILED"
)

type AnomalyResolutionReason string

const (
	ResolutionProviderExecutedNotRecorded AnomalyResolutionReason = "PROVIDER_EXECUTED_NOT_RECORDED"

	ResolutionProviderNotExecuted AnomalyResolutionReason = "PROVIDER_NOT_EXECUTED"

	ResolutionDuplicate AnomalyResolutionReason = "DUPLICATE"

	ResolutionOther AnomalyResolutionReason = "OTHER"
)

func AnomalyResolutionReasonValues() []AnomalyResolutionReason {
	return []AnomalyResolutionReason{ResolutionProviderExecutedNotRecorded, ResolutionProviderNotExecuted, ResolutionDuplicate, ResolutionOther}
}

const ResolutionNoteMaxRunes = 255

type RefundRequest struct {
	OrderNo    string
	Amount     int64
	RequestKey string
	Auto       bool
}

type Refund struct {
	ID             uuid.UUID
	PaymentOrderID uuid.UUID

	OrderNo        string
	RequestKey     string
	Amount         int64
	Auto           bool
	Status         RefundStatus
	ReversalAmount int64
	ReversalStatus ReversalStatus

	TopupStatus TopupStatus

	FailureReason string
	CreatedAt     time.Time
}

type RefundChanged struct {
	OccurredAt    time.Time
	RefundID      uuid.UUID
	PaymentID     uuid.UUID
	OrderNo       string
	StoreID       int64
	BuyerID       int64
	Amount        int64
	Auto          bool
	RequestKey    string
	Status        RefundStatus
	Previous      RefundStatus
	FailureReason string
}

type AutoRefundCompleted struct {
	OccurredAt time.Time
	RefundID   uuid.UUID
	PaymentID  uuid.UUID
	OrderNo    string
	StoreID    int64
	BuyerID    int64
	Amount     int64
}
