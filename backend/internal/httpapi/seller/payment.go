package seller

import (
	"context"
	"fmt"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	paymentpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/payment/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func returnPage(d pb.OnboardingReturnDestination) (rpc.ReturnPage, error) {
	switch d {
	case pb.OnboardingReturnDestination_ONBOARDING_RETURN_DESTINATION_WEBSITE_CERTIFICATION:
		return rpc.ReturnPageCertification, nil
	case pb.OnboardingReturnDestination_ONBOARDING_RETURN_DESTINATION_SELLER_APP:
		return rpc.ReturnPageSellerApp, nil
	case pb.OnboardingReturnDestination_ONBOARDING_RETURN_DESTINATION_WEBSITE_PAYOUTS:
		return rpc.ReturnPagePayouts, nil
	case pb.OnboardingReturnDestination_ONBOARDING_RETURN_DESTINATION_UNSPECIFIED:
	}
	return 0, rpc.RequiredField("destination", "destination 必須是有效的回跳目的地")
}

type PaymentReader interface {
	Account(ctx context.Context, storeID int64) (payment.Account, error)
	Configured() bool
}

type Payments interface {
	PaymentReader
	HasUnsettledPayouts(ctx context.Context, storeID int64) (bool, error)
	CreateOnboardingSession(ctx context.Context, storeID int64, returnURL, refreshURL string, runtimes []payment.EmbeddedRuntime) (payment.OnboardingSession, error)
	SyncAccountUnlessFresh(ctx context.Context, storeID int64) error

	OrderEarnings(ctx context.Context, storeID int64, orderNo string) (payment.OrderEarnings, error)
}

func optTimestamp(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}

func (h *App) GetMyPaymentAccount(ctx context.Context, _ *connect.Request[pb.GetMyPaymentAccountRequest]) (*connect.Response[pb.GetMyPaymentAccountResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.paymentAccount(ctx, current.StoreID)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetMyPaymentAccountResponse{Account: out}), nil
}

func (h *App) paymentAccount(ctx context.Context, storeID int64) (*pb.PaymentAccount, error) {
	acct, err := h.payments.Account(ctx, storeID)
	if err != nil {
		return nil, err
	}
	return &pb.PaymentAccount{
		Status:        rpc.EnumToProto[paymentpb.PaymentAccountStatus](acct.Status),
		PayoutsActive: acct.PayoutsActive, FetchTime: optTimestamp(acct.FetchedAt),
	}, nil
}

func (h *App) CreatePaymentOnboardingSession(ctx context.Context, req *connect.Request[pb.CreatePaymentOnboardingSessionRequest]) (*connect.Response[pb.CreatePaymentOnboardingSessionResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	page, err := returnPage(req.Msg.GetDestination())
	if err != nil {
		return nil, err
	}
	returnURL, refreshURL, err := h.web.OnboardingReturnURLs(page, uitext.LocaleFrom(ctx))
	if err != nil {
		return nil, err
	}
	session, err := h.payments.CreateOnboardingSession(ctx, current.StoreID, returnURL, refreshURL, embeddedRuntimes(req.Msg.GetEmbeddedRuntimes()))
	if err != nil {
		return nil, err
	}
	out, err := sessionToProto(session)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func embeddedRuntimes(in []paymentpb.EmbeddedOnboardingRuntime) []payment.EmbeddedRuntime {
	var out []payment.EmbeddedRuntime
	for _, r := range in {
		if r.Descriptor().Values().ByNumber(r.Number()) == nil {
			continue
		}
		if v := rpc.EnumFromProto[payment.EmbeddedRuntime](r); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func sessionToProto(session payment.OnboardingSession) (*pb.CreatePaymentOnboardingSessionResponse, error) {
	switch v := session.(type) {
	case payment.HostedSession:
		return &pb.CreatePaymentOnboardingSessionResponse{Session: &pb.CreatePaymentOnboardingSessionResponse_Hosted{
			Hosted: &pb.HostedOnboarding{Url: v.URL},
		}}, nil
	case payment.StripeEmbeddedSession:
		return &pb.CreatePaymentOnboardingSessionResponse{Session: &pb.CreatePaymentOnboardingSessionResponse_Embedded{
			Embedded: &pb.EmbeddedOnboarding{Provider: &pb.EmbeddedOnboarding_Stripe{
				Stripe: &pb.StripeEmbeddedOnboarding{ClientSecret: v.ClientSecret, PublishableKey: v.PublishableKey},
			}},
		}}, nil
	}
	return nil, fmt.Errorf("seller：不認得的開通 session 形狀 %T", session)
}

func (h *App) RefreshMyPaymentAccount(ctx context.Context, _ *connect.Request[pb.RefreshMyPaymentAccountRequest]) (*connect.Response[pb.RefreshMyPaymentAccountResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.payments.SyncAccountUnlessFresh(ctx, current.StoreID); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.RefreshMyPaymentAccountResponse{}), nil
}

func (h *App) GetMyOrderEarnings(ctx context.Context, req *connect.Request[pb.GetMyOrderEarningsRequest]) (*connect.Response[pb.GetMyOrderEarningsResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.orderEarnings(ctx, current.StoreID, req.Msg.GetOrderNo())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) orderEarnings(ctx context.Context, storeID int64, orderNo string) (*pb.GetMyOrderEarningsResponse, error) {
	got, err := h.payments.OrderEarnings(ctx, storeID, orderNo)
	if err != nil {
		return nil, err
	}
	amounts := rpc.NewAmounts(got.Currency)
	out := &pb.GetMyOrderEarningsResponse{NetAmount: amounts.Opt(got.NetAmount), OutstandingAmount: amounts.Opt(got.Outstanding), HoldReason: rpc.EnumToProto[paymentpb.EarningsHoldReason](got.HoldReason)}
	if err := amounts.Err(); err != nil {
		return nil, err
	}
	if out.Disputes, err = orderDisputes(got.Disputes); err != nil {
		return nil, err
	}
	return out, nil
}

func orderDisputes(in []payment.SellerDispute) ([]*pb.OrderDispute, error) {
	out := make([]*pb.OrderDispute, len(in))
	for i, d := range in {
		amounts := rpc.NewAmounts(d.Currency)
		out[i] = &pb.OrderDispute{
			Status: rpc.EnumToProto[paymentpb.PaymentDisputeStatus](d.Outcome), Amount: amounts.Opt(d.Amount),
			CloseTime: optTimestamp(d.ClosedAt), PlatformAbsorbed: d.PlatformAbsorbed,
		}
		if err := amounts.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}
