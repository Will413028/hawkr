package seller

import (
	"context"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func errNoClosedPayoutStore() error { return apperr.NotFound("找不到店家") }

func (h *App) closedPayoutStore(ctx context.Context, rawStoreID string) (model.Store, error) {
	p, ok := rpc.PrincipalFrom(ctx)
	if !ok {
		return model.Store{}, errNoPrincipal
	}
	storeID, err := rpc.ParseID("store_id", rawStoreID)
	if err != nil {
		return model.Store{}, err
	}
	s, err := h.m.Store(ctx, storeID)
	if err != nil {
		return model.Store{}, err
	}
	if s.AccountID != p.ID {
		return model.Store{}, errNoClosedPayoutStore()
	}
	if s.Status != model.Closed {
		return model.Store{}, errNoClosedPayoutStore()
	}
	owed, err := h.payments.HasUnsettledPayouts(ctx, s.StoreID)
	if err != nil {
		return model.Store{}, err
	}
	if !owed {
		return model.Store{}, errNoClosedPayoutStore()
	}
	return s, nil
}

func (h *App) GetMyClosedStorePayouts(ctx context.Context, _ *connect.Request[pb.GetMyClosedStorePayoutsRequest]) (*connect.Response[pb.GetMyClosedStorePayoutsResponse], error) {
	p, ok := rpc.PrincipalFrom(ctx)
	if !ok {
		return nil, errNoPrincipal
	}
	stores, err := h.m.ClosedStores(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	out := &pb.GetMyClosedStorePayoutsResponse{}
	for _, s := range stores {
		owed, err := h.payments.HasUnsettledPayouts(ctx, s.StoreID)
		if err != nil {
			return nil, err
		}
		if !owed {
			continue
		}
		account, err := h.paymentAccount(ctx, s.StoreID)
		if err != nil && apperr.KindOf(err) != apperr.KindNotFound {
			return nil, err
		}
		task := model.ClosedStorePaymentTask(uitext.LocaleFrom(ctx), s, readPaymentAccount(ctx, h.log, s.StoreID, h.payments))
		out.Stores = append(out.Stores, &pb.ClosedStorePayout{
			StoreId: rpc.FormatID(s.StoreID), StoreName: s.StoreName, PaymentAccount: account,
			PaymentTask: toOnboardingTasks(model.Onboarding{Tasks: []model.OnboardingTask{task}})[0],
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
	session, err := h.payments.CreateOnboardingSession(ctx, s.StoreID, returnURL+store, refreshURL+store, embeddedRuntimes(req.Msg.GetEmbeddedRuntimes()))
	if err != nil {
		return nil, err
	}
	got, err := sessionToProto(session)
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
