package mq

import (
	"context"
	"errors"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
)

var ErrPeerClientUnavailable = errors.New("invoice: peer gRPC client is not wired yet (see 58 §6.2)")

var ErrAdjustmentNotImplemented = errors.New("invoice: refund adjustment (VOID/ALLOWANCE) is not implemented in this wave (see 58 §7.2.2)")

type OrderFacts struct {
	Snapshot        domain.OrderSnapshot
	SnapshotVersion int32

	BuyerTaxID   string
	BuyerTitle   string
	CarrierType  codemeta.InvoiceCarrierType
	CarrierID1   string
	CarrierID2   string
	DonationCode string
	NotifyEmail  string

	HasPlatformFundedDiscount bool
	IsConsolidatedOrder       bool

	PreferenceOwnershipMismatch bool
}

type PaymentFacts struct {
	TradeNo        string
	ProviderPaidAt *time.Time
	PayTime        time.Time
	IsDuplicate    bool
}

func (f PaymentFacts) PaidAt() time.Time {
	if f.ProviderPaidAt != nil && !f.ProviderPaidAt.IsZero() {
		return f.ProviderPaidAt.UTC()
	}
	return f.PayTime.UTC()
}

type OrderFactsClient interface {
	GetOrderInvoiceSnapshot(ctx context.Context, orderNo string, buyerID int64) (OrderFacts, error)
}

type PaymentFactsClient interface {
	GetPaymentFacts(ctx context.Context, orderNo string) (PaymentFacts, error)
}

type RefundFinalized struct {
	OrderNo      string
	RefundRef    string
	RefundSource string

	RefundOutcome string

	RefundAmount int64

	OrderTotalActualAmount int64

	CumulativeRefundAmount int64

	CaseNo   string
	CancelID string

	PaymentMethod string

	RefundedAt time.Time

	OccurredAt time.Time
}

type RefundDisposition struct {
	Disposition string

	Reason string
}

type AdjustmentApplier interface {
	ApplyRefund(ctx context.Context, in RefundFinalized, doc domain.Document) (*RefundDisposition, error)
}

type IssuancePreparer interface {
	Prepare(ctx context.Context, in usecase.OrderPaidInput) (usecase.PrepareResult, error)
}

type UnavailableOrderFactsClient struct{}

func (UnavailableOrderFactsClient) GetOrderInvoiceSnapshot(context.Context, string, int64) (OrderFacts, error) {
	return OrderFacts{}, ErrPeerClientUnavailable
}

type UnavailablePaymentFactsClient struct{}

func (UnavailablePaymentFactsClient) GetPaymentFacts(context.Context, string) (PaymentFacts, error) {
	return PaymentFacts{}, ErrPeerClientUnavailable
}

type UnimplementedAdjustmentApplier struct{}

func (UnimplementedAdjustmentApplier) ApplyRefund(
	context.Context, RefundFinalized, domain.Document,
) (*RefundDisposition, error) {
	return nil, ErrAdjustmentNotImplemented
}
