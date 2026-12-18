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

	Outstanding *int64

	LastRefused *Movement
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

type EarningsType string

const (
	EarningsOrder EarningsType = "ORDER"

	EarningsRefund EarningsType = "REFUND"

	EarningsTransfer EarningsType = "TRANSFER"

	EarningsReversal EarningsType = "REVERSAL"
)

func EarningsTypeValues() []EarningsType {
	return []EarningsType{EarningsOrder, EarningsRefund, EarningsTransfer, EarningsReversal}
}

type EarningsStatus string

const (
	EarningsPending EarningsStatus = "PENDING"

	EarningsCompleted EarningsStatus = "COMPLETED"

	EarningsFailed EarningsStatus = "FAILED"
)

func EarningsStatusValues() []EarningsStatus {
	return []EarningsStatus{EarningsPending, EarningsCompleted, EarningsFailed}
}

type EarningsEntry struct {
	ID        uuid.UUID
	Type      EarningsType
	OrderNo   string
	Amount    int64
	Status    EarningsStatus
	CreatedAt time.Time
}

type EarningsFilter struct {
	OrderNo string
	From    *time.Time
	To      *time.Time
}

type EarningsPage struct {
	Entries []EarningsEntry
	Next    *RecordCursor
}

type EarningsHoldReason string

const (
	HoldPayoutAccountInactive EarningsHoldReason = "PAYOUT_ACCOUNT_INACTIVE"

	HoldProcessing EarningsHoldReason = "PROCESSING"
)

type OrderEarnings struct {
	Entries   []EarningsEntry
	NetAmount int64

	Outstanding *int64
	HoldReason  EarningsHoldReason
}
