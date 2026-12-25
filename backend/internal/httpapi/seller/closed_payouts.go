package seller

import (
	"context"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (h *App) closedPayoutStore(ctx context.Context, rawStoreID string) (model.Store, error) {
	s, err := h.ownedStore(ctx, rawStoreID)
	if err != nil {
		return model.Store{}, err
	}
	if s.Status != model.Closed {
		return model.Store{}, errStoreNotFound(ctx)
	}
	owed, err := h.payments.HasUnsettledPayouts(ctx, s.StoreID)
	if err != nil {
		return model.Store{}, err
	}
	if !owed {
		return model.Store{}, errStoreNotFound(ctx)
	}
	return s, nil
}

func (h *App) GetMyClosedStorePayouts(ctx context.Context, _ *connect.Request[pb.GetMyClosedStorePayoutsRequest]) (*connect.Response[pb.GetMyClosedStorePayoutsResponse], error) {
	p, ok := rpc.PrincipalFrom(ctx)
	if !ok {
		return nil, errNoPrincipal
	}
	stores, err := h.m.AccountStores(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	out := &pb.GetMyClosedStorePayoutsResponse{}
	for _, s := range stores {
		if s.Status != model.Closed {
			continue
		}
		owed, err := h.payments.HasUnsettledPayouts(ctx, s.StoreID)
		if err != nil {
			return nil, err
		}
		if !owed {
			continue
		}
		account, task, err := h.payoutSetup(ctx, s)
		if err != nil {
			return nil, err
		}
		out.Stores = append(out.Stores, &pb.ClosedStorePayout{
			StoreId: rpc.FormatID(s.StoreID), StoreName: s.StoreName, PaymentAccount: account, PaymentTask: task,
		})
	}
	return connect.NewResponse(out), nil
}

func (h *App) CreateClosedStorePaymentOnboardingSession(ctx context.Context, req *connect.Request[pb.CreateClosedStorePaymentOnboardingSessionRequest]) (*connect.Response[pb.CreateClosedStorePaymentOnboardingSessionResponse], error) {
	s, err := h.closedPayoutStore(ctx, req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	returnURL, refreshURL, err := h.web.OnboardingReturnURLs(rpc.ReturnPagePayouts, uitext.LocaleFrom(ctx))
	if err != nil {
		return nil, err
	}
	store := "&store=" + rpc.FormatID(s.StoreID)
	got, err := h.onboardingSession(ctx, s.StoreID, returnURL+store, refreshURL+store, req.Msg.GetEmbeddedRuntimes())
	if err != nil {
		return nil, err
	}
	out := &pb.CreateClosedStorePaymentOnboardingSessionResponse{}
	if hosted := got.GetHosted(); hosted != nil {
		out.Session = &pb.CreateClosedStorePaymentOnboardingSessionResponse_Hosted{Hosted: hosted}
	}
	if embedded := got.GetEmbedded(); embedded != nil {
		out.Session = &pb.CreateClosedStorePaymentOnboardingSessionResponse_Embedded{Embedded: embedded}
	}
	return connect.NewResponse(out), nil
}

func (h *App) RefreshClosedStorePaymentAccount(ctx context.Context, req *connect.Request[pb.RefreshClosedStorePaymentAccountRequest]) (*connect.Response[pb.RefreshClosedStorePaymentAccountResponse], error) {
	s, err := h.closedPayoutStore(ctx, req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	if err := h.payments.SyncAccountUnlessFresh(ctx, s.StoreID); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.RefreshClosedStorePaymentAccountResponse{}), nil
}

func (h *App) GetClosedStoreOrderEarnings(ctx context.Context, req *connect.Request[pb.GetClosedStoreOrderEarningsRequest]) (*connect.Response[pb.GetClosedStoreOrderEarningsResponse], error) {
	s, err := h.closedPayoutStore(ctx, req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	got, err := h.orderEarnings(ctx, s.StoreID, req.Msg.GetOrderNo())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetClosedStoreOrderEarningsResponse{
		NetAmount: got.NetAmount, OutstandingAmount: got.OutstandingAmount, HoldReason: got.HoldReason, Disputes: got.Disputes,
	}), nil
}
