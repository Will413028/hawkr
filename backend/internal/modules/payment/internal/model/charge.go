package model

import (
	"log/slog"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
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

type MovementKind string

const (
	MovementTransfer MovementKind = "TRANSFER"

	MovementReversal MovementKind = "REVERSAL"
)

func MovementKindValues() []MovementKind { return []MovementKind{MovementTransfer, MovementReversal} }

type MovementStatus string

const (
	MovementCalling MovementStatus = "CALLING"

	MovementSucceeded MovementStatus = "SUCCEEDED"

	MovementFailed MovementStatus = "FAILED"

	MovementAnomaly MovementStatus = "ANOMALY"
)

func MovementStatusValues() []MovementStatus {
	return []MovementStatus{MovementCalling, MovementSucceeded, MovementFailed, MovementAnomaly}
}

type Movement struct {
	ID               ids.MovementID
	PaymentOrderID   ids.PaymentOrderID
	StoreID          ids.StoreID
	Kind             MovementKind
	TargetMovementID *ids.MovementID
	Amount           int64
	Currency         string
	Status           MovementStatus

	FailureReason     string
	ProviderErrorCode string
	CreatedAt         time.Time
}

type SettleBlockedReason string

const (
	SettleFactsPending SettleBlockedReason = "FACTS_PENDING"

	SettleAccountInactive SettleBlockedReason = "ACCOUNT_INACTIVE"

	SettleProviderRefused SettleBlockedReason = "PROVIDER_REFUSED"

	SettlePlatformBalance SettleBlockedReason = "PLATFORM_BALANCE"

	SettleProviderThrottled SettleBlockedReason = "PROVIDER_THROTTLED"

	SettleReconcileError SettleBlockedReason = "RECONCILE_ERROR"

	SettleSourceCapacity SettleBlockedReason = "SOURCE_CAPACITY"
)

func SettleBlockedReasonValues() []SettleBlockedReason {
	return []SettleBlockedReason{SettleFactsPending, SettleAccountInactive, SettleProviderRefused, SettlePlatformBalance, SettleProviderThrottled, SettleReconcileError, SettleSourceCapacity}
}

type SettlementRelease struct {
	Amount     int64
	Currency   string
	ReleasedAt time.Time
}

type RefundStatus string

const (
	RefundPending RefundStatus = "PENDING"

	RefundRefunding RefundStatus = "REFUNDING"

	RefundSucceeded RefundStatus = "SUCCEEDED"

	RefundAnomaly RefundStatus = "ANOMALY"

	RefundNeedsAction RefundStatus = "NEEDS_ACTION"

	RefundRefundedExternally RefundStatus = "REFUNDED_EXTERNALLY"

	RefundRecoveredByDispute RefundStatus = "RECOVERED_BY_DISPUTE"

	RefundWaived RefundStatus = "WAIVED"
)

func RefundStatusValues() []RefundStatus {
	return []RefundStatus{RefundPending, RefundRefunding, RefundAnomaly, RefundNeedsAction, RefundSucceeded, RefundRefundedExternally, RefundRecoveredByDispute, RefundWaived}
}

type PaymentOrder struct {
	ID       ids.PaymentOrderID
	OrderNo  string
	StoreID  ids.StoreID
	Amount   int64
	Currency string

	ReleasedAt *time.Time
}

type Payment struct {
	ID        ids.PaymentID
	BuyerID   ids.BuyerID
	Amount    int64
	Currency  string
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
	PaymentID  ids.PaymentID
	BuyerID    ids.BuyerID

	Amount   int64
	Orders   []PaymentOrder
	Provider string
	Status   PaymentStatus

	Previous  PaymentStatus
	PaidAt    *time.Time
	LastError string
}

type ExcessPaid struct {
	AttemptID         ids.PaymentAttemptID
	PaymentID         ids.PaymentID
	Provider          string
	ExternalPaymentID string
	ExcessPaidAt      time.Time
}

type AnomalyKind string

const (
	AnomalyPayment  AnomalyKind = "payment"
	AnomalyRefund   AnomalyKind = "refund"
	AnomalyMovement AnomalyKind = "movement"
)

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

type RefundClosureKind string

const (
	ClosureExternal RefundClosureKind = "REFUNDED_EXTERNALLY"
	ClosureDispute  RefundClosureKind = "RECOVERED_BY_DISPUTE"
	ClosureWaived   RefundClosureKind = "WAIVED"
)

type DuplicateResolution string

const (
	DuplicateRecovered DuplicateResolution = "RECOVERED"
	DuplicateAbsorbed  DuplicateResolution = "ABSORBED"
)

type RefundWaiverVoided struct {
	OccurredAt time.Time
	RefundID   ids.RefundID
	PaymentID  ids.PaymentID
	OrderNo    string
	StoreID    ids.StoreID
	BuyerID    ids.BuyerID
	Amount     int64
	RequestKey string
}

type RefundRequest struct {
	OrderNo    string
	Amount     int64
	RequestKey string
	Auto       bool
}

type Refund struct {
	ID             ids.RefundID
	PaymentOrderID ids.PaymentOrderID

	OrderNo    string
	RequestKey string
	Amount     int64
	Currency   string
	Auto       bool
	Status     RefundStatus

	FailureReason string
	CreatedAt     time.Time
}

type RefundChanged struct {
	OccurredAt    time.Time
	RefundID      ids.RefundID
	PaymentID     ids.PaymentID
	OrderNo       string
	StoreID       ids.StoreID
	BuyerID       ids.BuyerID
	Amount        int64
	Currency      string
	Auto          bool
	RequestKey    string
	Status        RefundStatus
	Previous      RefundStatus
	FailureReason string
}

type TransferSucceeded struct {
	OccurredAt time.Time
	TransferID ids.MovementID
	StoreID    ids.StoreID
	OrderNo    string
	Amount     int64
	Currency   string
}

type AutoRefundCompleted struct {
	OccurredAt time.Time
	RefundID   ids.RefundID
	PaymentID  ids.PaymentID
	OrderNo    string
	StoreID    ids.StoreID
	BuyerID    ids.BuyerID
	Amount     int64
}

type OrderRefundClosure struct {
	OrderNo      string
	HasOpen      bool
	LastClosedAt *time.Time
}

type OrderDisputes struct {
	OrderNo      string
	HasOpen      bool
	LastClosedAt *time.Time
}

func (Payment) LogValue() slog.Value { return slog.StringValue("***") }
