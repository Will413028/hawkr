package charge

import (
	"context"
	"errors"
	"net/http"
	"time"

	"uuid"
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

type Snapshot struct {
	ExternalID   string
	State        State
	Amount       int64
	ChargeID     string
	PaidAt       time.Time
	LastError    string
	ClientSecret string
}

type CreateInput struct {
	PaymentID      uuid.UUID
	OrderNos       []string
	Amount         int64
	Description    string
	TransferGroup  string
	IdempotencyKey string
}

type RefundInput struct {
	ExternalPaymentID string
	Amount            int64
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

type RefundSnapshot struct {
	ExternalID string
	State      RefundState
	Amount     int64

	FailureReason string
}

type TransferInput struct {
	Amount               int64
	SourceChargeID       string
	DestinationAccountID string
	TransferGroup        string
	IdempotencyKey       string
}

type TransferSnapshot struct {
	ExternalID     string
	Amount         int64
	ReversedAmount int64
}

type ReversalInput struct {
	ExternalTransferID string
	Amount             int64
	IdempotencyKey     string
}

type ReversalSnapshot struct {
	ExternalID string
	Amount     int64
}

type EventKind string

const (
	EventPayment EventKind = "payment"

	EventRefund EventKind = "refund"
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

	ParseEvent(header http.Header, body []byte) (Event, error)
}

var (
	ErrPermanent = errors.New("charge: permanent failure")

	ErrRetryableRefusal = errors.New("charge: retryable refusal")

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
	BuyerID int64
	StoreID int64

	Amount int64

	Payable bool

	Description string
}

type Orders interface {
	OrderForPayment(ctx context.Context, orderNo string) (Order, error)
}
