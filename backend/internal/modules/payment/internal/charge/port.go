package charge

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type State string

const (
	StateAwaitingPayment State = "awaiting_payment"

	StateProcessing State = "processing"

	StateSucceeded State = "succeeded"

	StateCanceled State = "canceled"

	StateUnknown State = "unknown"
)

func (s State) Valid() bool {
	switch s {
	case StateAwaitingPayment, StateProcessing, StateSucceeded, StateCanceled:
		return true
	case StateUnknown:
		return false
	}
	return false
}

type Settlement struct {
	Currency     string
	Amount       int64
	Fee          int64
	ExchangeRate string
}

type Snapshot struct {
	ExternalID    string
	State         State
	Amount        int64
	Currency      string
	ChargeID      string
	PaidAt        time.Time
	LastError     string
	ClientSecret  string
	Settlement    *Settlement
	SettlementErr error
}

type CreateInput struct {
	PaymentID      uuid.UUID
	OrderNos       []string
	Amount         int64
	Currency       string
	Description    string
	TransferGroup  string
	IdempotencyKey string
}

type RefundInput struct {
	ExternalPaymentID string
	Amount            int64
	Currency          string
	IdempotencyKey    string
}

type RefundState string

const (
	RefundPending RefundState = "pending"

	RefundSucceeded RefundState = "succeeded"

	RefundFailed RefundState = "failed"

	RefundUnknown RefundState = "unknown"
)

func (s RefundState) Valid() bool {
	switch s {
	case RefundPending, RefundSucceeded, RefundFailed:
		return true
	case RefundUnknown:
		return false
	}
	return false
}

type RefundSettlement struct {
	Currency     string
	Amount       int64
	ExchangeRate string
}

type RefundSnapshot struct {
	ExternalID string
	AttemptID  string
	State      RefundState
	Amount     int64
	Currency   string

	FailureReason string

	Settlement    *RefundSettlement
	SettlementErr error
}

type TransferInput struct {
	Amount               int64
	Currency             string
	SourceChargeID       string
	DestinationAccountID string
	TransferGroup        string
	IdempotencyKey       string
}

type TransferSnapshot struct {
	ExternalID     string
	Amount         int64
	Currency       string
	ReversedAmount int64
}

type ReversalInput struct {
	ExternalTransferID string
	Amount             int64
	Currency           string
	IdempotencyKey     string
}

type ReversalSnapshot struct {
	ExternalID string
	Amount     int64
	Currency   string
}

type DisputeStatus string

const (
	DisputeWarningNeedsResponse DisputeStatus = "warning_needs_response"

	DisputeWarningUnderReview DisputeStatus = "warning_under_review"

	DisputeWarningClosed DisputeStatus = "warning_closed"

	DisputeNeedsResponse DisputeStatus = "needs_response"

	DisputeUnderReview DisputeStatus = "under_review"

	DisputeAppealNeedsResponse DisputeStatus = "appeal_needs_response"

	DisputeAppealUnderReview DisputeStatus = "appeal_under_review"

	DisputeWon DisputeStatus = "won"

	DisputeLost DisputeStatus = "lost"

	DisputePrevented DisputeStatus = "prevented"
)

func (s DisputeStatus) Closed() bool {
	switch s {
	case DisputeWon, DisputeLost, DisputeWarningClosed, DisputePrevented:
		return true
	case DisputeWarningNeedsResponse, DisputeWarningUnderReview, DisputeNeedsResponse, DisputeUnderReview, DisputeAppealNeedsResponse, DisputeAppealUnderReview:
		return false
	}
	return false
}

func (s DisputeStatus) Known() bool {
	switch s {
	case DisputeWon, DisputeLost, DisputeWarningClosed, DisputePrevented,
		DisputeWarningNeedsResponse, DisputeWarningUnderReview, DisputeNeedsResponse, DisputeUnderReview, DisputeAppealNeedsResponse, DisputeAppealUnderReview:
		return true
	}
	return false
}

type DisputeSnapshot struct {
	ExternalID        string
	ExternalPaymentID string
	Status            DisputeStatus
	OpenedAt          time.Time
	Amount            int64
	Currency          string
	Debit             *DisputeDebit
	DebitErr          error
}

type DisputeDebit struct {
	Amount   int64
	Currency string
}

type EventKind string

const (
	EventPayment EventKind = "payment"

	EventRefund EventKind = "refund"

	EventDispute EventKind = "dispute"
)

type Event struct {
	ID       string
	Kind     EventKind
	ObjectID string
}

type Provider interface {
	Name() string

	CreatePayment(ctx context.Context, in CreateInput) (Snapshot, error)

	FindPayment(ctx context.Context, attemptID string, createdAfter time.Time) (Snapshot, bool, error)

	GetPayment(ctx context.Context, externalID string) (Snapshot, error)

	CancelPayment(ctx context.Context, externalID string) (Snapshot, error)

	CreateRefund(ctx context.Context, in RefundInput) (RefundSnapshot, error)

	FindRefund(ctx context.Context, externalPaymentID, attemptID string, createdAfter time.Time) (RefundSnapshot, bool, error)

	GetRefund(ctx context.Context, externalID string) (RefundSnapshot, error)

	CreateTransfer(ctx context.Context, in TransferInput) (TransferSnapshot, error)

	FindTransfer(ctx context.Context, transferGroup, attemptID string, createdAfter time.Time) (TransferSnapshot, bool, error)

	ReverseTransfer(ctx context.Context, in ReversalInput) (ReversalSnapshot, error)

	FindReversal(ctx context.Context, externalTransferID, attemptID string) (ReversalSnapshot, bool, error)

	ListReversals(ctx context.Context, externalTransferID string) ([]ReversalSnapshot, error)

	GetDispute(ctx context.Context, externalID string) (DisputeSnapshot, error)

	ListDisputes(ctx context.Context, createdAfter time.Time) ([]DisputeSnapshot, error)

	ParseEvent(header http.Header, body []byte) (Event, error)
}

var (
	ErrPermanent = errors.New("charge: permanent failure")

	ErrRetryableRefusal = errors.New("charge: retryable refusal")

	ErrAmountTooSmall = fmt.Errorf("%w：金額低於金流商可收款的最低金額", ErrPermanent)

	ErrThrottled = errors.New("charge: provider throttled the call")

	ErrPlatformBalance = errors.New("charge: platform balance is insufficient")

	ErrInvalidEvent = errors.New("charge: invalid event")

	ErrIgnoredEvent = errors.New("charge: ignored event")
)

type AuthRejectedError struct {
	Status int
	Code   string
	Err    error
}

func (e *AuthRejectedError) Error() string {
	return "charge: provider 拒絕認證或權限：" + e.Err.Error()
}

func (e *AuthRejectedError) Unwrap() error { return e.Err }

type RefusalError struct {
	Code string
	Err  error
}

func (e *RefusalError) Error() string {
	return "charge: provider 拒絕：" + e.Code + "：" + e.Err.Error()
}

func (e *RefusalError) Unwrap() error { return e.Err }

type Order struct {
	OrderNo string
	BuyerID ids.BuyerID
	StoreID ids.StoreID

	Amount   int64
	Currency string

	Payable bool

	Description string
}

func (Snapshot) LogValue() slog.Value { return slog.StringValue("***") }
