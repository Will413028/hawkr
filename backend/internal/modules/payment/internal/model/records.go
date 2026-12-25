package model

import (
	"time"

	"uuid"
)

const (
	DefaultRecordPageSize int32 = 20
	MaxRecordPageSize     int32 = 100
)

type RecordCursor struct {
	ID uuid.UUID `json:"id"`
}

func (c RecordCursor) Valid() bool { return c.ID != uuid.UUID{} }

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
	Next    *RecordCursor
}

type MovementRecord struct {
	Movement
	PaymentID  uuid.UUID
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
	Next    *RecordCursor
}

type BlockedCursor struct {
	BlockedAt time.Time `json:"blocked_at"`
	ID        uuid.UUID `json:"id"`
}

func (c BlockedCursor) Valid() bool { return c.ID != uuid.UUID{} }

type BlockedSettlement struct {
	PaymentOrderID uuid.UUID
	PaymentID      uuid.UUID
	OrderNo        string
	StoreID        int64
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
	PaymentID        uuid.UUID
	OrderNo          string
	ExternalRefundID string

	NeedsActionSince          *time.Time
	CurrentAttemptID          uuid.UUID
	RetryRequiresConfirmation bool
	HasOpenDispute            bool
}

type RefundDuplicateRecord struct {
	ID               uuid.UUID
	RefundID         uuid.UUID
	OrderNo          string
	Amount           int64
	Currency         string
	ExternalRefundID string
	FoundAt          time.Time
}

type RefundDuplicatePage struct {
	Records []RefundDuplicateRecord
	Next    *RecordCursor
}

type RefundFilter struct {
	Status      RefundStatus
	OrderNo     string
	AnomalyOnly bool
}

type RefundRecordPage struct {
	Records []RefundRecord
	Next    *RecordCursor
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
	DisputeID           *uuid.UUID
}

type DisputeOrder struct {
	PaymentOrderID uuid.UUID
	OrderNo        string
	StoreID        int64
	OrderAmount    int64
	Currency       string
	Allocated      bool
	Weight         *int64
	Debited        *int64
	AssignedBy     *int64
	Deduction      int64
}

type DisputeRecord struct {
	ID                 uuid.UUID
	PaymentID          uuid.UUID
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
	Next    *RecordCursor
}

type EarningsHoldReason string

const (
	HoldPayoutAccountInactive EarningsHoldReason = "PAYOUT_ACCOUNT_INACTIVE"

	HoldProcessing EarningsHoldReason = "PROCESSING"

	HoldOrderNotCompleted EarningsHoldReason = "ORDER_NOT_COMPLETED"
)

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
	Held       int64
	OwedBack   int64
}

type StoreBalances struct {
	Currencies    []CurrencyBalance
	UnknownOrders int64
}
