package seller

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type kycReader func(ctx context.Context) (application model.KYCApplication, found bool, err error)

func readOnboarding(ctx context.Context, log *slog.Logger, store model.Store, kyc kycReader, payments PaymentReader, shippingFee model.OnboardingShippingFeeRead) model.Onboarding {
	in := model.OnboardingInput{Store: store, ShippingFee: shippingFee}
	app, found, err := kyc(ctx)
	switch {
	case err != nil:
		log.WarnContext(ctx, "httpapi/seller：開通任務讀不到 KYC 申請，平台審核標為未知", "store_id", store.StoreID, "error", err)
		in.KYC = model.OnboardingKYCRead{Err: err}
	default:
		in.KYC = model.OnboardingKYCRead{Found: found, Status: app.Status}
	}
	in.Payment = readPaymentAccount(ctx, log, store.StoreID, payments)
	return model.OnboardingTasksOf(uitext.LocaleFrom(ctx), in)
}

func readShippingFee(ctx context.Context, log *slog.Logger, storeID int64, configured bool, err error) model.OnboardingShippingFeeRead {
	if err != nil {
		log.WarnContext(ctx, "httpapi/seller：開通任務讀不到運費設定，運費設定標為未知", "store_id", storeID, "error", err)
	}
	return model.OnboardingShippingFeeRead{Configured: configured, Err: err}
}

func readPaymentAccount(ctx context.Context, log *slog.Logger, storeID int64, payments PaymentReader) model.OnboardingPaymentRead {
	if payments == nil {
		return model.OnboardingPaymentRead{Err: errors.New("httpapi/seller：沒有收款帳戶的來源")}
	}
	acct, err := payments.Account(ctx, storeID)
	if err != nil && apperr.KindOf(err) != apperr.KindNotFound {
		log.WarnContext(ctx, "httpapi/seller：開通任務讀不到收款帳戶，收款帳戶標為未知", "store_id", storeID, "error", err)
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

// GetMyOnboarding 回傳呼叫者店家的開通任務。唯讀：不呼叫金流商，收款帳戶讀的是 payment 的快取，完成與否看讀店家時帶上的條件（seller 自存的副本）；
// 要最新的收款帳戶狀態先呼叫 RefreshMyPaymentAccount（D33）。停權的店家也可以讀（能力 CAP_ACCOUNT_SELF_READ）。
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
	shippingFeeConfigured, err := h.m.ShippingFeeConfigured(ctx, current.StoreID)
	shippingFee := readShippingFee(ctx, h.log, current.StoreID, shippingFeeConfigured, err)
	onboarding := readOnboarding(ctx, h.log, current, kyc, h.payments, shippingFee)
	return connect.NewResponse(&pb.GetMyOnboardingResponse{Tasks: toOnboardingTasks(onboarding), Complete: onboarding.Complete}), nil
}

// GetStoreOnboarding 回傳一家店的開通任務（後台只讀，不重讀金流商）；與賣家端是同一個函式，後台讀不到草稿。
func (h *Admin) GetStoreOnboarding(ctx context.Context, req *connect.Request[adminpb.GetStoreOnboardingRequest]) (*connect.Response[adminpb.GetStoreOnboardingResponse], error) {
	id, err := rpc.ParseID("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	store, err := h.m.Store(ctx, id)
	if err != nil {
		return nil, err
	}
	kyc := func(ctx context.Context) (model.KYCApplication, bool, error) { return h.m.StoreKYC(ctx, id) }
	shippingFeeConfigured, err := h.m.ShippingFeeConfigured(ctx, id)
	shippingFee := readShippingFee(ctx, h.log, id, shippingFeeConfigured, err)
	onboarding := readOnboarding(ctx, h.log, store, kyc, h.payments, shippingFee)
	return connect.NewResponse(&adminpb.GetStoreOnboardingResponse{Tasks: toOnboardingTasks(onboarding), Complete: onboarding.Complete}), nil
}
