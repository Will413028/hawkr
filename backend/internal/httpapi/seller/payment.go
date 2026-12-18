package seller

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	paymentpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/payment/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1/sellerv1alpha1connect"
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
	CreateOnboardingSession(ctx context.Context, storeID int64, returnURL, refreshURL string, runtimes []payment.EmbeddedRuntime) (payment.OnboardingSession, error)
	SyncAccountUnlessFresh(ctx context.Context, storeID int64) error

	ListEarnings(ctx context.Context, storeID int64, f payment.EarningsFilter, after *payment.RecordCursor, size int32) (payment.EarningsPage, error)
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
	acct, err := h.payments.Account(ctx, current.StoreID)
	if err != nil {
		return nil, err
	}
	out := &pb.PaymentAccount{
		Status:        rpc.EnumToProto[paymentpb.PaymentAccountStatus](acct.Status),
		PayoutsActive: acct.PayoutsActive, FetchTime: optTimestamp(acct.FetchedAt),
	}
	return connect.NewResponse(&pb.GetMyPaymentAccountResponse{Account: out}), nil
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

func earningsToProto(e payment.EarningsEntry) *paymentpb.EarningsEntry {
	return &paymentpb.EarningsEntry{
		Id:         e.ID.String(),
		Type:       rpc.EnumToProto[paymentpb.EarningsEntryType](e.Type),
		OrderNo:    e.OrderNo,
		Amount:     e.Amount,
		Status:     rpc.EnumToProto[paymentpb.EarningsEntryStatus](e.Status),
		CreateTime: timestamppb.New(e.CreatedAt),
	}
}

func optTime(t *timestamppb.Timestamp) *time.Time {
	if t == nil {
		return nil
	}
	v := t.AsTime()
	return &v
}

func (h *App) ListMyEarnings(ctx context.Context, req *connect.Request[pb.ListMyEarningsRequest]) (*connect.Response[pb.ListMyEarningsResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	f := payment.EarningsFilter{OrderNo: req.Msg.GetOrderNo(), From: optTime(req.Msg.GetFromTime()), To: optTime(req.Msg.GetToTime())}
	scope := rpc.FilterScope(sellerv1alpha1connect.SellerAppServiceListMyEarningsProcedure,
		strconv.FormatInt(current.StoreID, 10), f.OrderNo, timeKey(f.From), timeKey(f.To))
	after, err := rpc.ValidCursor[payment.RecordCursor](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.payments.ListEarnings(ctx, current.StoreID, f, after, req.Msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	out := &pb.ListMyEarningsResponse{Entries: make([]*paymentpb.EarningsEntry, len(page.Entries))}
	for i, e := range page.Entries {
		out.Entries[i] = earningsToProto(e)
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func timeKey(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func (h *App) GetMyOrderEarnings(ctx context.Context, req *connect.Request[pb.GetMyOrderEarningsRequest]) (*connect.Response[pb.GetMyOrderEarningsResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	got, err := h.payments.OrderEarnings(ctx, current.StoreID, req.Msg.GetOrderNo())
	if err != nil {
		return nil, err
	}
	out := &pb.GetMyOrderEarningsResponse{Entries: make([]*paymentpb.EarningsEntry, len(got.Entries)), NetAmount: got.NetAmount, OutstandingAmount: got.Outstanding, HoldReason: rpc.EnumToProto[paymentpb.EarningsHoldReason](got.HoldReason)}
	for i, e := range got.Entries {
		out.Entries[i] = earningsToProto(e)
	}
	return connect.NewResponse(out), nil
}
