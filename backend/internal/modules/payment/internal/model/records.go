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

type TransferRecord struct {
	Transfer
	PaymentID          uuid.UUID
	OrderNo            string
	ExternalTransferID string
}

type TransferFilter struct {
	Status  TransferStatus
	OrderNo string
}

type TransferRecordPage struct {
	Records []TransferRecord
	Next    *RecordCursor
}

type ReversalRecord struct {
	ID         uuid.UUID
	Seq        int32
	Amount     int64
	Status     ReversalStatus
	Reason     string
	ExternalID string
	CreatedAt  time.Time
}

type RefundRecord struct {
	Refund
	PaymentID        uuid.UUID
	OrderNo          string
	ExternalRefundID string
	Reversals        []ReversalRecord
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
	EarningsTransfer EarningsType = "TRANSFER"

	EarningsReversal EarningsType = "REVERSAL"

	EarningsTopUp EarningsType = "TOP_UP"
)

func EarningsTypeValues() []EarningsType {
	return []EarningsType{EarningsTransfer, EarningsReversal, EarningsTopUp}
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

type OrderEarnings struct {
	Entries   []EarningsEntry
	NetAmount int64
}
