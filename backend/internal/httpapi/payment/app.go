package payment

import (
	"context"
	"errors"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	paymentpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/payment/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/payment/v1alpha1/paymentv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
)

type Orders interface {
	CreatePayment(ctx context.Context, buyerID int64, orderNos []string) (payment.Payment, error)
}

type AppModule interface {
	GetPayment(ctx context.Context, buyerID int64, orderNo string) (payment.Payment, error)
}

var (
	errNoPublishableKey = errors.New("httpapi/payment：Stripe 付款沒有設定公開金鑰")
	errUnknownProvider  = errors.New("httpapi/payment：付款的 provider 沒有對應的 client session")
)

type App struct {
	orders         Orders
	m              AppModule
	buyers         rpc.BuyerLookup
	publishableKey string
}

var _ paymentv1alpha1connect.PaymentAppServiceHandler = (*App)(nil)

func NewApp(orders Orders, m AppModule, buyers rpc.BuyerLookup, publishableKey string) *App {
	return &App{orders: orders, m: m, buyers: buyers, publishableKey: publishableKey}
}

const providerStripe = "stripe"

func (h *App) toPayment(p payment.Payment) (*paymentpb.Payment, error) {
	amounts := rpc.NewAmounts(p.Currency)
	orderNos := make([]string, len(p.Orders))
	for i, o := range p.Orders {
		orderNos[i] = o.OrderNo
	}
	out := &paymentpb.Payment{
		OrderNos: orderNos,
		Status:   rpc.EnumToProto[paymentpb.PaymentStatus](p.Status),
		Amount:   amounts.Of(p.Amount),
	}
	if err := amounts.Err(); err != nil {
		return nil, err
	}
	if p.PaidAt != nil {
		out.PaidTime = timestamppb.New(*p.PaidAt)
	}
	if p.ClientSecret == "" {
		return out, nil
	}
	switch p.Provider {
	case providerStripe:
		if h.publishableKey == "" {
			return nil, errNoPublishableKey
		}
		out.Session = &paymentpb.PaymentSession{Provider: &paymentpb.PaymentSession_Stripe{
			Stripe: &paymentpb.StripePaymentSession{ClientSecret: p.ClientSecret, PublishableKey: h.publishableKey},
		}}
	default:
		return nil, errUnknownProvider
	}
	return out, nil
}

func (h *App) CreatePayment(ctx context.Context, req *connect.Request[paymentpb.CreatePaymentRequest]) (*connect.Response[paymentpb.CreatePaymentResponse], error) {
	buyerID, err := rpc.AccountBuyerID(ctx, h.buyers)
	if err != nil {
		return nil, err
	}
	p, err := h.orders.CreatePayment(ctx, buyerID, req.Msg.GetOrderNos())
	if err != nil {
		return nil, err
	}
	out, err := h.toPayment(p)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&paymentpb.CreatePaymentResponse{Payment: out}), nil
}

func (h *App) GetPayment(ctx context.Context, req *connect.Request[paymentpb.GetPaymentRequest]) (*connect.Response[paymentpb.GetPaymentResponse], error) {
	buyerID, err := rpc.AccountBuyerID(ctx, h.buyers)
	if err != nil {
		return nil, err
	}
	p, err := h.m.GetPayment(ctx, buyerID, req.Msg.GetOrderNo())
	if err != nil {
		return nil, err
	}
	out, err := h.toPayment(p)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&paymentpb.GetPaymentResponse{Payment: out}), nil
}
