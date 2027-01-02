package model

import (
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const (
	DefaultRecordPageSize int32 = 20
	MaxRecordPageSize     int32 = 100
)

type RecordCursor[I comparable] struct {
	ID I `json:"id"`
}

func (c RecordCursor[I]) Valid() bool {
	var zero I
	return c.ID != zero
}

type PaymentRecord struct {
	Payment
	ExternalPaymentID string

	FailureReason string
	UpdatedAt     time.Time
}

type PaymentFilter struct {
	Status  PaymentStatus
	OrderNo string
}

type PaymentRecordPage struct {
	Records []PaymentRecord
	Next    *RecordCursor[ids.PaymentID]
}

type MovementRecord struct {
	Movement
	PaymentID  ids.PaymentID
	OrderNo    string
	ExternalID string
}

type MovementFilter struct {
	Status  MovementStatus
	Kind    MovementKind
	OrderNo string
}

type MovementRecordPage struct {
	Records []MovementRecord
	Next    *RecordCursor[ids.MovementID]
}

type BlockedCursor struct {
	BlockedAt time.Time          `json:"blocked_at"`
	ID        ids.PaymentOrderID `json:"id"`
}

func (c BlockedCursor) Valid() bool { return !c.ID.IsZero() }

type BlockedSettlement struct {
	PaymentOrderID ids.PaymentOrderID
	PaymentID      ids.PaymentID
	OrderNo        string
	StoreID        ids.StoreID
	Reason         SettleBlockedReason
	BlockedAt      time.Time

	Outstanding        *int64
	SettlementCurrency string

	LastRefused *Movement

	CanRecordExternalPayout bool
}

type ExternalPayout struct {
	ExpectedAmount int64
	Currency       string
	TransferredOn  time.Time
	Reference      string
}

type BlockedSettlementFilter struct {
	Reason  SettleBlockedReason
	OrderNo string
}

type BlockedSettlementPage struct {
	Settlements []BlockedSettlement
	Next        *BlockedCursor
}

type RefundRecord struct {
	Refund
	PaymentID        ids.PaymentID
	OrderNo          string
	ExternalRefundID string

	NeedsActionSince          *time.Time
	CurrentAttemptID          ids.RefundAttemptID
	RetryRequiresConfirmation bool
	HasOpenDispute            bool
}

type RefundDuplicateRecord struct {
	ID               ids.RefundDuplicateID
	RefundID         ids.RefundID
	OrderNo          string
	Amount           int64
	Currency         string
	ExternalRefundID string
	FoundAt          time.Time
}

type RefundDuplicatePage struct {
	Records []RefundDuplicateRecord
	Next    *RecordCursor[ids.RefundDuplicateID]
}

type RefundFilter struct {
	Status      RefundStatus
	OrderNo     string
	AnomalyOnly bool
}

type RefundRecordPage struct {
	Records []RefundRecord
	Next    *RecordCursor[ids.RefundID]
}

type DisputeAllocation string

const (
	DisputeAllocationAuto   DisputeAllocation = "AUTO"
	DisputeAllocationManual DisputeAllocation = "MANUAL"
)

type DisputeOutcome string

const (
	DisputeOutcomeOpen   DisputeOutcome = "OPEN"
	DisputeOutcomeWon    DisputeOutcome = "WON"
	DisputeOutcomeLost   DisputeOutcome = "LOST"
	DisputeOutcomeClosed DisputeOutcome = "CLOSED"
)

func DisputeOutcomeValues() []DisputeOutcome {
	return []DisputeOutcome{DisputeOutcomeOpen, DisputeOutcomeWon, DisputeOutcomeLost, DisputeOutcomeClosed}
}

type SellerDispute struct {
	Outcome          DisputeOutcome
	Amount           *int64
	Currency         string
	ClosedAt         *time.Time
	PlatformAbsorbed bool
}

type DisputeFilter struct {
	OrderNo             string
	NeedsAssignmentOnly bool
	DisputeID           *ids.DisputeID
}

type DisputeOrder struct {
	PaymentOrderID ids.PaymentOrderID
	OrderNo        string
	StoreID        ids.StoreID
	OrderAmount    int64
	Currency       string
	Allocated      bool
	Weight         *int64
	Debited        *int64
	AssignedBy     *ids.AdminID
	Deduction      int64
}

type DisputeRecord struct {
	ID                 ids.DisputeID
	PaymentID          ids.PaymentID
	ExternalDisputeID  string
	Status             string
	Outcome            DisputeOutcome
	OpenedAt           time.Time
	ClosedAt           *time.Time
	Amount             *int64
	Currency           string
	Debited            *int64
	SettlementCurrency string
	PlatformAbsorbedAt *time.Time
	Allocation         DisputeAllocation
	DebitUnreadable    bool
	DebitBlocked       bool
	Superseded         bool
	NeedsAssignment    bool
	Orders             []DisputeOrder
}

type DisputeRecordPage struct {
	Records []DisputeRecord
	Next    *RecordCursor[ids.DisputeID]
}

type EarningsMismatch struct {
	Recorded int64
	Expected int64
	Currency string
}

type EarningsHoldReason string

const (
	HoldPayoutAccountInactive EarningsHoldReason = "PAYOUT_ACCOUNT_INACTIVE"

	HoldProcessing EarningsHoldReason = "PROCESSING"

	HoldOrderNotCompleted EarningsHoldReason = "ORDER_NOT_COMPLETED"
)

func EarningsHoldReasonValues() []EarningsHoldReason {
	return []EarningsHoldReason{HoldPayoutAccountInactive, HoldProcessing, HoldOrderNotCompleted}
}

type OrderEarnings struct {
	NetAmount *int64
	Currency  string

	Outstanding *int64
	HoldReason  EarningsHoldReason
	Disputes    []SellerDispute
}

type CurrencyBalance struct {
	Currency   string
	Processing int64
	Pending    int64
	PendingBy  []HoldAmount
	Held       int64
	OwedBack   int64
}

type HoldAmount struct {
	Reason EarningsHoldReason
	Amount int64
}

type EarningsSource string

const (
	EarningsSourceCapture  EarningsSource = "CAPTURE"
	EarningsSourceRefund   EarningsSource = "REFUND"
	EarningsSourceDispute  EarningsSource = "DISPUTE"
	EarningsSourcePlatform EarningsSource = "PLATFORM"
)

func EarningsSourceValues() []EarningsSource {
	return []EarningsSource{EarningsSourceCapture, EarningsSourceRefund, EarningsSourceDispute, EarningsSourcePlatform}
}

type EarningsEntryKind string

const (
	EarningsEntryOriginal   EarningsEntryKind = "ORIGINAL"
	EarningsEntryAdjustment EarningsEntryKind = "ADJUSTMENT"
	EarningsEntryReversal   EarningsEntryKind = "REVERSAL"
)

func EarningsEntryKindValues() []EarningsEntryKind {
	return []EarningsEntryKind{EarningsEntryOriginal, EarningsEntryAdjustment, EarningsEntryReversal}
}

type PayoutTransferKind string

const (
	PayoutTransferToSeller PayoutTransferKind = "TRANSFER"
	PayoutTransferReversal PayoutTransferKind = "REVERSAL"
	PayoutTransferExternal PayoutTransferKind = "EXTERNAL"
)

func PayoutTransferKindValues() []PayoutTransferKind {
	return []PayoutTransferKind{PayoutTransferToSeller, PayoutTransferReversal, PayoutTransferExternal}
}

type EarningsMonth struct {
	Year  int
	Month time.Month
}

type CurrencySummary struct {
	Currency        string
	OrderPayments   int64
	Fees            int64
	Refunds         int64
	Disputes        int64
	PlatformCovered int64
	Net             int64
	Transferred     int64
}

type TimeCursor[I comparable] struct {
	At time.Time `json:"at"`
	ID I         `json:"id"`
}

func (c TimeCursor[I]) Valid() bool {
	var zero I
	return !c.At.IsZero() && c.ID != zero
}

type EarningsEntry struct {
	ID            ids.EarningsEntryID
	Source        EarningsSource
	Kind          EarningsEntryKind
	OrderNo       string
	Currency      string
	Gross         int64
	Fee           int64
	Net           int64
	OrderAmount   int64
	OrderCurrency string
	RecordedAt    time.Time
}

type EarningsEntryPage struct {
	Entries []EarningsEntry
	Next    *TimeCursor[ids.EarningsEntryID]
}

type PayoutTransfer struct {
	ID       uuid.UUID
	Kind     PayoutTransferKind
	OrderNo  string
	Amount   int64
	Currency string
	At       time.Time
	SentOn   *time.Time
}

type PayoutTransferPage struct {
	Transfers []PayoutTransfer
	Next      *TimeCursor[uuid.UUID]
}

type StoreBalances struct {
	Currencies    []CurrencyBalance
	UnknownOrders int64
}
