package seller

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	paymentpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/payment/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func returnPage(d pb.OnboardingReturnDestination) (rpc.ReturnPage, error) {
	switch d {
	case pb.OnboardingReturnDestination_ONBOARDING_RETURN_DESTINATION_WEBSITE_CERTIFICATION:
		return rpc.ReturnPageCertification, nil
	case pb.OnboardingReturnDestination_ONBOARDING_RETURN_DESTINATION_SELLER_APP:
		return rpc.ReturnPageSellerApp, nil
	case pb.OnboardingReturnDestination_ONBOARDING_RETURN_DESTINATION_WEBSITE_EARNINGS:
		return rpc.ReturnPageEarnings, nil
	case pb.OnboardingReturnDestination_ONBOARDING_RETURN_DESTINATION_UNSPECIFIED:
	}
	return 0, rpc.DeveloperFieldError("destination", "destination must be a valid return destination")
}

type PaymentReader interface {
	Account(ctx context.Context, storeID ids.StoreID) (payment.Account, error)
	Configured() bool
}

type Payments interface {
	PaymentReader
	HasUnsettledPayouts(ctx context.Context, storeID ids.StoreID) (bool, error)
	CreateOnboardingSession(ctx context.Context, storeID ids.StoreID, returnURL, refreshURL string, runtimes []payment.EmbeddedRuntime) (payment.OnboardingSession, error)
	SyncAccountUnlessFresh(ctx context.Context, storeID ids.StoreID) error

	OrderEarnings(ctx context.Context, storeID ids.StoreID, orderNo string) (payment.OrderEarnings, error)
	StoreBalances(ctx context.Context, storeID ids.StoreID) (payment.StoreBalances, error)
	EarningsSummary(ctx context.Context, storeID ids.StoreID, month payment.EarningsMonth) ([]payment.CurrencySummary, error)
	EarningsEntries(ctx context.Context, storeID ids.StoreID, pageSize int32, after *payment.TimeCursor[ids.EarningsEntryID]) (payment.EarningsEntryPage, error)
	PayoutTransfers(ctx context.Context, storeID ids.StoreID, pageSize int32, after *payment.TimeCursor[uuid.UUID]) (payment.PayoutTransferPage, error)
	CreatePayoutViewSession(ctx context.Context, storeID ids.StoreID, runtimes []payment.EmbeddedRuntime) (payment.StripeEmbeddedSession, error)
}

func optTimestamp(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}

func errStoreNotFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, text.CommonStoreNotFound(uitext.LocaleFrom(ctx)))
}

func (h *App) ownedStore(ctx context.Context, rawStoreID string) (model.Store, error) {
	p, err := h.caller.Account(ctx)
	if err != nil {
		return model.Store{}, err
	}
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", rawStoreID)
	if err != nil {
		return model.Store{}, err
	}
	s, err := h.m.Store(ctx, storeID)
	if apperr.KindOf(err) == apperr.KindNotFound {
		return model.Store{}, errStoreNotFound(ctx)
	}
	if err != nil {
		return model.Store{}, err
	}
	if s.AccountID != p.AccountID {
		return model.Store{}, errStoreNotFound(ctx)
	}
	return s, nil
}

func (h *App) GetMyPaymentAccount(ctx context.Context, req *connect.Request[pb.GetMyPaymentAccountRequest]) (*connect.Response[pb.GetMyPaymentAccountResponse], error) {
	s, err := h.ownedStore(ctx, req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	out, err := h.paymentAccount(ctx, s.StoreID)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetMyPaymentAccountResponse{Account: out}), nil
}

func (h *App) paymentAccount(ctx context.Context, storeID ids.StoreID) (*pb.PaymentAccount, error) {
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
	owned, err := h.ownedStore(ctx, req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	page, err := returnPage(req.Msg.GetDestination())
	if err != nil {
		return nil, err
	}
	returnURL, refreshURL, err := h.web.OnboardingReturnURLs(page, uitext.LocaleFrom(ctx), owned.StoreID)
	if err != nil {
		return nil, err
	}
	out, err := h.onboardingSession(ctx, owned.StoreID, returnURL, refreshURL, req.Msg.GetEmbeddedRuntimes())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) onboardingSession(ctx context.Context, storeID ids.StoreID, returnURL, refreshURL string, runtimes []paymentpb.EmbeddedRuntime) (*pb.CreatePaymentOnboardingSessionResponse, error) {
	session, err := h.payments.CreateOnboardingSession(ctx, storeID, returnURL, refreshURL, embeddedRuntimes(runtimes))
	if err != nil {
		return nil, err
	}
	return sessionToProto(session)
}

func embeddedRuntimes(in []paymentpb.EmbeddedRuntime) []payment.EmbeddedRuntime {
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

func (h *App) RefreshMyPaymentAccount(ctx context.Context, req *connect.Request[pb.RefreshMyPaymentAccountRequest]) (*connect.Response[pb.RefreshMyPaymentAccountResponse], error) {
	owned, err := h.ownedStore(ctx, req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	if err := h.payments.SyncAccountUnlessFresh(ctx, owned.StoreID); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.RefreshMyPaymentAccountResponse{}), nil
}

func (h *App) GetMyOrderEarnings(ctx context.Context, req *connect.Request[pb.GetMyOrderEarningsRequest]) (*connect.Response[pb.GetMyOrderEarningsResponse], error) {
	owned, err := h.ownedStore(ctx, req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	out, err := h.orderEarnings(ctx, owned.StoreID, req.Msg.GetOrderNo())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) orderEarnings(ctx context.Context, storeID ids.StoreID, orderNo string) (*pb.GetMyOrderEarningsResponse, error) {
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
