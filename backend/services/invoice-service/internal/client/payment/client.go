package payment

import (
	"context"
	stderrors "errors"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/go-pkg/grpcclient"
	"github.com/Will413028/hawkr/go-pkg/middleware/grpc/interceptor"
	pb "github.com/Will413028/hawkr/go-pkg/proto/payment"
	"github.com/Will413028/hawkr/go-pkg/timeutil"
	invoicemq "github.com/Will413028/hawkr/invoice-service/internal/mq"
	"go.uber.org/fx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var ErrPaymentFactsNotFound = stderrors.New("invoice: payment facts not found for order_no")

const DefaultDeadline = 3 * time.Second

type Client struct {
	stub     pb.PaymentServiceClient
	deadline time.Duration
}

var _ invoicemq.PaymentFactsClient = (*Client)(nil)

func NewClient(lc fx.Lifecycle, addr string) (*Client, error) {
	if addr == "" {
		return nil, fmt.Errorf("invoice: payment peer addr is empty (PAYMENT_SERVICE_ADDR)")
	}
	conn, err := grpcclient.Dial(addr,
		grpc.WithUnaryInterceptor(interceptor.InternalAuthClientInterceptor("invoice-service", false)),
		grpc.WithStatsHandler(interceptor.OTelClientStatsHandler()),
	)
	if err != nil {
		return nil, fmt.Errorf("invoice: dial payment-service %s: %w", addr, err)
	}
	lc.Append(fx.Hook{OnStop: func(context.Context) error { return conn.Close() }})
	return NewClientWithStub(pb.NewPaymentServiceClient(conn), DefaultDeadline), nil
}

func NewClientWithStub(stub pb.PaymentServiceClient, deadline time.Duration) *Client {
	if deadline <= 0 {
		deadline = DefaultDeadline
	}
	return &Client{stub: stub, deadline: deadline}
}

func (c *Client) GetPaymentFacts(ctx context.Context, orderNo string) (invoicemq.PaymentFacts, error) {
	if orderNo == "" {
		return invoicemq.PaymentFacts{}, fmt.Errorf("invoice: get payment facts: empty order_no")
	}

	ctx, cancel := context.WithTimeout(ctx, c.deadline)
	defer cancel()

	resp, err := c.stub.GetPaymentFactsInternal(ctx, &pb.GetPaymentFactsInternalRequest{OrderNo: orderNo})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return invoicemq.PaymentFacts{}, fmt.Errorf("%w (order_no=%s)", ErrPaymentFactsNotFound, orderNo)
		}
		return invoicemq.PaymentFacts{}, fmt.Errorf("invoice: get payment facts (order_no=%s): %w", orderNo, err)
	}
	if code := resp.GetCode(); code != 0 {
		return invoicemq.PaymentFacts{}, fmt.Errorf("invoice: get payment facts (order_no=%s): downstream code=%d message=%q: %w",
			orderNo, code, resp.GetMessage(), ErrPaymentFactsNotFound)
	}
	data := resp.GetData()
	if data == nil {
		return invoicemq.PaymentFacts{}, fmt.Errorf("invoice: get payment facts (order_no=%s): code=0 with nil data: %w",
			orderNo, ErrPaymentFactsNotFound)
	}
	if data.GetIsDuplicate() {
		return invoicemq.PaymentFacts{}, fmt.Errorf(
			"invoice: get payment facts (order_no=%s): downstream returned a duplicate transaction (trade_no=%s)",
			orderNo, data.GetTradeNo())
	}

	payTime, err := timeutil.ParseISO8601(data.GetPayTime())
	if err != nil {
		return invoicemq.PaymentFacts{}, fmt.Errorf("invoice: get payment facts (order_no=%s): parse pay_time %q: %w",
			orderNo, data.GetPayTime(), err)
	}
	if payTime.IsZero() {
		return invoicemq.PaymentFacts{}, fmt.Errorf("invoice: get payment facts (order_no=%s): pay_time is zero", orderNo)
	}

	var providerPaidAt *time.Time
	if data.ProviderPaidAt != nil {
		raw := *data.ProviderPaidAt
		if raw == "" {
			return invoicemq.PaymentFacts{}, fmt.Errorf(
				"invoice: get payment facts (order_no=%s): provider_paid_at is set but empty (upstream must omit the field instead)",
				orderNo)
		}
		t, perr := timeutil.ParseISO8601(raw)
		if perr != nil {
			return invoicemq.PaymentFacts{}, fmt.Errorf("invoice: get payment facts (order_no=%s): parse provider_paid_at %q: %w",
				orderNo, raw, perr)
		}
		utc := t.UTC()
		providerPaidAt = &utc
	}

	return invoicemq.PaymentFacts{
		TradeNo:        data.GetTradeNo(),
		ProviderPaidAt: providerPaidAt,
		PayTime:        payTime.UTC(),
		IsDuplicate:    false,
	}, nil
}
