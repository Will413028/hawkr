package seller

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type kycReader func(ctx context.Context) (application model.KYCApplication, found bool, err error)

func readOnboarding(ctx context.Context, log *slog.Logger, store model.Store, kyc kycReader, payments PaymentReader, shippingFee model.OnboardingShippingFeeRead) model.Onboarding {
	in := model.OnboardingInput{Store: store, ShippingFee: shippingFee}
	app, found, err := kyc(ctx)
	switch {
	case err != nil:
		log.WarnContext(ctx, "seller.onboarding_kyc_unavailable", "store_id", store.StoreID, "error", err)
		in.KYC = model.OnboardingKYCRead{Err: err}
	default:
		in.KYC = model.OnboardingKYCRead{Found: found, Status: app.Status}
	}
	in.Payment = readPaymentAccount(ctx, log, store.StoreID, payments)
	return model.OnboardingTasksOf(uitext.LocaleFrom(ctx), in)
}

func readShippingFee(ctx context.Context, log *slog.Logger, storeID ids.StoreID, configured bool, err error) model.OnboardingShippingFeeRead {
	if err != nil {
		log.WarnContext(ctx, "seller.onboarding_shipping_unavailable", "store_id", storeID, "error", err)
	}
	return model.OnboardingShippingFeeRead{Configured: configured, Err: err}
}

func readPaymentAccount(ctx context.Context, log *slog.Logger, storeID ids.StoreID, payments PaymentReader) model.OnboardingPaymentRead {
	if payments == nil {
		return model.OnboardingPaymentRead{Err: errors.New("httpapi/seller：沒有收款帳戶的來源")}
	}
	acct, err := payments.Account(ctx, storeID)
	if err != nil && apperr.KindOf(err) != apperr.KindNotFound {
		log.WarnContext(ctx, "seller.onboarding_payment_account_unavailable", "store_id", storeID, "error", err)
		return model.OnboardingPaymentRead{Err: err}
	}
	configured := payments.Configured()
	read := model.OnboardingPaymentRead{Configured: configured}
	if err == nil {
		read.Found, read.Status, read.CreateFailed = true, string(acct.Status), acct.CreateFailedAt != nil
	}
	return read
}

func toOnboardingTasks(o model.Onboarding) []*pb.OnboardingTask {
	out := make([]*pb.OnboardingTask, 0, len(o.Tasks))
	for _, t := range o.Tasks {
		out = append(out, &pb.OnboardingTask{
			Id:     rpc.EnumToProto[pb.OnboardingTaskId](t.ID),
			State:  rpc.EnumToProto[pb.OnboardingTaskState](t.State),
			Action: rpc.EnumToProto[pb.OnboardingAction](t.Action),
			Title:  rpc.LocalizedMessage(t.Title), Status: rpc.LocalizedMessage(t.Status),
		})
	}
	return out
}

func (h *App) GetMyOnboarding(ctx context.Context, _ *connect.Request[pb.GetMyOnboardingRequest]) (*connect.Response[pb.GetMyOnboardingResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	kyc := func(ctx context.Context) (model.KYCApplication, bool, error) {
		app, err := h.m.MyKYC(ctx, current.AccountID)
		if apperr.KindOf(err) == apperr.KindNotFound {
			return model.KYCApplication{}, false, nil
		}
		return app, err == nil, err
	}
	shippingFeeConfigured, err := h.shipping.ShippingFeeConfigured(ctx, current.StoreID)
	shippingFee := readShippingFee(ctx, h.log, current.StoreID, shippingFeeConfigured, err)
	onboarding := readOnboarding(ctx, h.log, current, kyc, h.payments, shippingFee)
	return connect.NewResponse(&pb.GetMyOnboardingResponse{Tasks: toOnboardingTasks(onboarding), Complete: onboarding.Complete}), nil
}

func (h *Admin) GetStoreOnboarding(ctx context.Context, req *connect.Request[adminpb.GetStoreOnboardingRequest]) (*connect.Response[adminpb.GetStoreOnboardingResponse], error) {
	id, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	store, err := h.m.Store(ctx, id)
	if err != nil {
		return nil, err
	}
	kyc := func(ctx context.Context) (model.KYCApplication, bool, error) { return h.m.StoreKYC(ctx, id) }
	shippingFeeConfigured, err := h.shipping.ShippingFeeConfigured(ctx, id)
	shippingFee := readShippingFee(ctx, h.log, id, shippingFeeConfigured, err)
	onboarding := readOnboarding(ctx, h.log, store, kyc, h.payments, shippingFee)
	return connect.NewResponse(&adminpb.GetStoreOnboardingResponse{Tasks: toOnboardingTasks(onboarding), Complete: onboarding.Complete}), nil
}
