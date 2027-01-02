package seller

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1/sellerv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type onboardingModule struct {
	Module
	Shipping
	kyc                   model.KYCApplication
	kycErr                error
	shippingFeeConfigured bool
	shippingFeeErr        error
}

func (m *onboardingModule) Store(context.Context, ids.StoreID) (model.Store, error) {
	return currentStore(), nil
}

func (m *onboardingModule) MyKYC(context.Context, ids.AccountID) (model.KYCApplication, error) {
	return m.kyc, m.kycErr
}

func (m *onboardingModule) ShippingFeeConfigured(context.Context, ids.StoreID) (bool, error) {
	return m.shippingFeeConfigured, m.shippingFeeErr
}

type onboardingAdminModule struct {
	AdminModule
	store                 model.Store
	kyc                   model.KYCApplication
	found                 bool
	kycErr                error
	shippingFeeConfigured bool
	shippingFeeErr        error
}

func (m *onboardingAdminModule) Store(context.Context, ids.StoreID) (model.Store, error) {
	return m.store, nil
}

func (m *onboardingAdminModule) StoreKYC(context.Context, ids.StoreID) (model.KYCApplication, bool, error) {
	return m.kyc, m.found, m.kycErr
}

func (m *onboardingAdminModule) ShippingFeeConfigured(context.Context, ids.StoreID) (bool, error) {
	return m.shippingFeeConfigured, m.shippingFeeErr
}

var quietLog = slog.New(slog.DiscardHandler)

func storeWithGate(kyc, transfers bool) model.Store {
	s := currentStore()
	s.Conditions.KYCApproved, s.Conditions.TransfersActive = kyc, transfers
	return s
}

func taskStates(resp *pb.GetMyOnboardingResponse) map[pb.OnboardingTaskId]pb.OnboardingTaskState {
	out := map[pb.OnboardingTaskId]pb.OnboardingTaskState{}
	for _, t := range resp.GetTasks() {
		out[t.GetId()] = t.GetState()
	}
	return out
}

func TestOnboardingEnumsMatchTheModule(t *testing.T) {
	for name, got := range map[string][]string{
		"OnboardingTaskId":    rpc.EnumMismatches[pb.OnboardingTaskId](model.OnboardingTaskIDValues()),
		"OnboardingTaskState": rpc.EnumMismatches[pb.OnboardingTaskState](model.OnboardingTaskStateValues()),
		"OnboardingAction":    rpc.EnumMismatches[pb.OnboardingAction](model.OnboardingActionValues()),
	} {
		if len(got) != 0 {
			t.Errorf("%s：%v", name, got)
		}
	}
}

func TestGetMyOnboardingReturnsOrderedTasksAndTheGate(t *testing.T) {
	m := &onboardingModule{kyc: model.KYCApplication{Status: model.KYCStatusSubmitted}}
	pay := &paymentModule{configured: true}
	h := &App{m: m, shipping: m, payments: pay, log: quietLog}
	got, err := h.GetMyOnboarding(ctxWithStore(storeWithGate(false, false)), connect.NewRequest(&pb.GetMyOnboardingRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	var ids []pb.OnboardingTaskId
	for _, task := range got.Msg.GetTasks() {
		ids = append(ids, task.GetId())
		if task.GetId() == pb.OnboardingTaskId_ONBOARDING_TASK_ID_UNSPECIFIED || task.GetState() == pb.OnboardingTaskState_ONBOARDING_TASK_STATE_UNSPECIFIED ||
			task.GetAction() == pb.OnboardingAction_ONBOARDING_ACTION_UNSPECIFIED || task.GetTitle().GetMessage() == "" || task.GetStatus().GetMessage() == "" || task.GetStatus().GetLocale() == "" {
			t.Errorf("任務有沒設的欄位：%v", task)
		}
	}
	want := []pb.OnboardingTaskId{pb.OnboardingTaskId_ONBOARDING_TASK_ID_PROFILE, pb.OnboardingTaskId_ONBOARDING_TASK_ID_PLATFORM_REVIEW, pb.OnboardingTaskId_ONBOARDING_TASK_ID_PAYMENT_ACCOUNT, pb.OnboardingTaskId_ONBOARDING_TASK_ID_SHIPPING_FEE}
	if !slices.Equal(ids, want) || got.Msg.GetComplete() {
		t.Fatalf("ids=%v complete=%v", ids, got.Msg.GetComplete())
	}
	states := taskStates(got.Msg)
	if states[pb.OnboardingTaskId_ONBOARDING_TASK_ID_PLATFORM_REVIEW] != pb.OnboardingTaskState_ONBOARDING_TASK_STATE_IN_PROGRESS ||
		states[pb.OnboardingTaskId_ONBOARDING_TASK_ID_PAYMENT_ACCOUNT] != pb.OnboardingTaskState_ONBOARDING_TASK_STATE_LOCKED {
		t.Fatalf("states=%v", states)
	}
	if len(pay.syncedFor) != 0 {
		t.Fatalf("唯讀的方法同步了金流商：%v", pay.syncedFor)
	}
}

func TestGetMyOnboardingMarksOnlyTheFailedSourceUnknown(t *testing.T) {
	const (
		review      = pb.OnboardingTaskId_ONBOARDING_TASK_ID_PLATFORM_REVIEW
		payment     = pb.OnboardingTaskId_ONBOARDING_TASK_ID_PAYMENT_ACCOUNT
		profile     = pb.OnboardingTaskId_ONBOARDING_TASK_ID_PROFILE
		shippingFee = pb.OnboardingTaskId_ONBOARDING_TASK_ID_SHIPPING_FEE
	)
	unknown, locked, done, progress := pb.OnboardingTaskState_ONBOARDING_TASK_STATE_UNKNOWN, pb.OnboardingTaskState_ONBOARDING_TASK_STATE_LOCKED,
		pb.OnboardingTaskState_ONBOARDING_TASK_STATE_COMPLETED, pb.OnboardingTaskState_ONBOARDING_TASK_STATE_IN_PROGRESS
	boom := errors.New("來源壞了")
	cases := []struct {
		name           string
		store          model.Store
		kycErr         error
		payErr         error
		shippingFeeErr error
		want           map[pb.OnboardingTaskId]pb.OnboardingTaskState
	}{
		{"KYC 讀不到", storeWithGate(false, false), boom, nil, nil, map[pb.OnboardingTaskId]pb.OnboardingTaskState{review: unknown, payment: locked}},
		{"收款帳戶讀不到", storeWithGate(true, false), nil, boom, nil, map[pb.OnboardingTaskId]pb.OnboardingTaskState{review: done, payment: unknown}},
		{"運費設定讀不到", storeWithGate(true, false), nil, nil, boom, map[pb.OnboardingTaskId]pb.OnboardingTaskState{review: done, payment: progress, shippingFee: unknown}},
		{"收款帳戶沒有列不是失敗", storeWithGate(true, false), nil, apperr.DeveloperOnly(apperr.KindNotFound, "none"), nil, map[pb.OnboardingTaskId]pb.OnboardingTaskState{review: done, payment: progress}},
		{"兩個來源都讀不到、閘門已通過：完成的任務不需要讀取結果", storeWithGate(true, true), boom, boom, boom, map[pb.OnboardingTaskId]pb.OnboardingTaskState{review: done, payment: done, shippingFee: unknown}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := &onboardingModule{kyc: model.KYCApplication{Status: model.KYCStatusApproved}, kycErr: tc.kycErr, shippingFeeErr: tc.shippingFeeErr}
			h := &App{m: m, shipping: m, payments: &paymentModule{err: tc.payErr}, log: quietLog}
			got, err := h.GetMyOnboarding(ctxWithStore(tc.store), connect.NewRequest(&pb.GetMyOnboardingRequest{}))
			if err != nil {
				t.Fatalf("單一來源讀取失敗讓方法失敗：%v", err)
			}
			states := taskStates(got.Msg)
			for id, want := range tc.want {
				if states[id] != want {
					t.Errorf("%v：%v，要 %v", id, states[id], want)
				}
			}
			if states[profile] != pb.OnboardingTaskState_ONBOARDING_TASK_STATE_ACTION_REQUIRED {
				t.Errorf("商店資料（缺 logo）：%v", states[profile])
			}
		})
	}
}

func TestRefreshMyPaymentAccountSyncsTheCallersStore(t *testing.T) {
	pay := &paymentModule{}
	h := &App{m: &onboardingModule{}, shipping: &onboardingModule{}, payments: pay, log: quietLog}
	if _, err := h.RefreshMyPaymentAccount(declared(accountContext(idfixture.Account(7)), "RefreshMyPaymentAccount"), connect.NewRequest(&pb.RefreshMyPaymentAccountRequest{StoreId: idfixture.Store(11).String()})); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(pay.syncedFor, []ids.StoreID{idfixture.Store(11)}) {
		t.Fatalf("同步的店家=%v，要 [11]", pay.syncedFor)
	}

	pay = &paymentModule{syncErr: apperr.DeveloperOnly(apperr.KindUnavailable, "payment provider unavailable")}
	h = &App{m: &onboardingModule{}, shipping: &onboardingModule{}, payments: pay, log: quietLog}
	_, err := h.RefreshMyPaymentAccount(declared(accountContext(idfixture.Account(7)), "RefreshMyPaymentAccount"), connect.NewRequest(&pb.RefreshMyPaymentAccountRequest{StoreId: idfixture.Store(11).String()}))
	if apperr.KindOf(err) != apperr.KindUnavailable || len(pay.syncedFor) != 1 {
		t.Fatalf("重讀失敗要回 unavailable：err=%v，同步 %v", err, pay.syncedFor)
	}
}

func TestOnboardingMethodsDeclareReadAndWriteCapabilities(t *testing.T) {
	read := declarations[sellerv1connect.SellerAppServiceGetMyOnboardingProcedure]
	refresh := declarations[sellerv1connect.SellerAppServiceRefreshMyPaymentAccountProcedure]
	if read.Capability != model.CapAccountSelfRead || refresh.Exemption != ownedStoreReason {
		t.Fatalf("宣告：GetMyOnboarding=%s、RefreshMyPaymentAccount=%q", read.Capability, refresh.Exemption)
	}
	suspended := storeWithGate(true, true)
	suspended.Sanctions = sanctionsOf(true)
	active := map[model.Capability]bool{}
	for _, c := range model.ActiveCapabilities(model.CapabilitiesOf(suspended)) {
		active[c] = true
	}
	if !active[read.Capability] {
		t.Fatalf("停權時要能讀開通任務：啟用的能力 %v", active)
	}
}

func TestGetMyOnboardingStartActionNeedsConfiguredPaymentOnboarding(t *testing.T) {
	for _, configured := range []bool{true, false} {
		h := &App{m: &onboardingModule{kyc: model.KYCApplication{Status: model.KYCStatusApproved}}, shipping: &onboardingModule{}, payments: &paymentModule{
			configured: configured, account: payment.Account{Status: payment.StatusActionRequired},
		}, log: quietLog}
		got, err := h.GetMyOnboarding(ctxWithStore(storeWithGate(true, false)), connect.NewRequest(&pb.GetMyOnboardingRequest{}))
		if err != nil {
			t.Fatal(err)
		}
		var action pb.OnboardingAction
		for _, task := range got.Msg.GetTasks() {
			if task.GetId() == pb.OnboardingTaskId_ONBOARDING_TASK_ID_PAYMENT_ACCOUNT {
				action = task.GetAction()
			}
		}
		want := pb.OnboardingAction_ONBOARDING_ACTION_NONE
		if configured {
			want = pb.OnboardingAction_ONBOARDING_ACTION_START_PAYMENT_ONBOARDING
		}
		if action != want {
			t.Errorf("configured=%v：action=%v，要 %v", configured, action, want)
		}
	}
}

func TestGetStoreOnboardingUsesTheSameDerivation(t *testing.T) {
	m := &onboardingAdminModule{store: storeWithGate(true, true)}
	h := NewAdmin(m, nil, m, rpc.Images{}, &paymentModule{account: payment.Account{Status: payment.StatusEnabled}}, fakeLinks{}, slog.New(slog.DiscardHandler))
	got, err := h.GetStoreOnboarding(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.GetStoreOnboardingRequest{StoreId: idfixture.Store(11).String()}))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Msg.GetComplete() || len(got.Msg.GetTasks()) != 4 {
		t.Fatalf("complete=%v tasks=%v", got.Msg.GetComplete(), got.Msg.GetTasks())
	}

	m = &onboardingAdminModule{store: storeWithGate(false, false), kycErr: errors.New("壞了"), shippingFeeErr: errors.New("壞了")}
	h = NewAdmin(m, nil, m, rpc.Images{}, nil, fakeLinks{}, slog.New(slog.DiscardHandler))
	got, err = h.GetStoreOnboarding(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.GetStoreOnboardingRequest{StoreId: idfixture.Store(11).String()}))
	if err != nil {
		t.Fatalf("讀取失敗讓方法失敗：%v", err)
	}
	var review, shippingFee pb.OnboardingTaskState
	for _, task := range got.Msg.GetTasks() {
		if task.GetId() == pb.OnboardingTaskId_ONBOARDING_TASK_ID_PLATFORM_REVIEW {
			review = task.GetState()
		}
		if task.GetId() == pb.OnboardingTaskId_ONBOARDING_TASK_ID_SHIPPING_FEE {
			shippingFee = task.GetState()
		}
	}
	if review != pb.OnboardingTaskState_ONBOARDING_TASK_STATE_UNKNOWN || shippingFee != pb.OnboardingTaskState_ONBOARDING_TASK_STATE_UNKNOWN || got.Msg.GetComplete() {
		t.Fatalf("review=%v shipping_fee=%v complete=%v", review, shippingFee, got.Msg.GetComplete())
	}

	_, err = h.GetStoreOnboarding(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.GetStoreOnboardingRequest{StoreId: "x"}))
	wantInvalidArgument(t, err)
}

func paymentTask(t *testing.T, resp *pb.GetMyOnboardingResponse) *pb.OnboardingTask {
	t.Helper()
	for _, task := range resp.GetTasks() {
		if task.GetId() == pb.OnboardingTaskId_ONBOARDING_TASK_ID_PAYMENT_ACCOUNT {
			return task
		}
	}
	t.Fatalf("沒有收款帳戶任務：%v", resp.GetTasks())
	return nil
}

func TestGetMyOnboardingReadsCreateFailedAndConfiguredFromPayment(t *testing.T) {
	failedAt := time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name       string
		pay        *paymentModule
		wantState  pb.OnboardingTaskState
		wantAction pb.OnboardingAction
	}{
		{"建立失敗", &paymentModule{configured: true, account: payment.Account{Status: payment.StatusNotCreated, CreateFailedAt: &failedAt}},
			pb.OnboardingTaskState_ONBOARDING_TASK_STATE_ACTION_REQUIRED, pb.OnboardingAction_ONBOARDING_ACTION_CONTACT_SUPPORT},
		{"設定好、還沒有帳戶列", &paymentModule{configured: true, err: apperr.DeveloperOnly(apperr.KindNotFound, "none")},
			pb.OnboardingTaskState_ONBOARDING_TASK_STATE_IN_PROGRESS, pb.OnboardingAction_ONBOARDING_ACTION_NONE},
		{"沒有設定收款開通、沒有帳戶列", &paymentModule{err: apperr.DeveloperOnly(apperr.KindNotFound, "none")},
			pb.OnboardingTaskState_ONBOARDING_TASK_STATE_IN_PROGRESS, pb.OnboardingAction_ONBOARDING_ACTION_NONE},
	}
	for _, tc := range cases {
		h := &App{m: &onboardingModule{kyc: model.KYCApplication{Status: model.KYCStatusApproved}}, shipping: &onboardingModule{}, payments: tc.pay, log: quietLog}
		got, err := h.GetMyOnboarding(ctxWithStore(storeWithGate(true, false)), connect.NewRequest(&pb.GetMyOnboardingRequest{}))
		if err != nil {
			t.Fatal(err)
		}
		task := paymentTask(t, got.Msg)
		if task.GetState() != tc.wantState || task.GetAction() != tc.wantAction {
			t.Errorf("%s：state=%v action=%v，要 %v %v", tc.name, task.GetState(), task.GetAction(), tc.wantState, tc.wantAction)
		}
	}
}

func TestGetMyOnboardingGivesNoWriteActionsToASuspendedStore(t *testing.T) {
	store := storeWithGate(false, false)
	store.Sanctions = sanctionsOf(true)
	h := &App{m: &onboardingModule{}, shipping: &onboardingModule{}, payments: &paymentModule{configured: true}, log: quietLog}
	got, err := h.GetMyOnboarding(ctxWithStore(store), connect.NewRequest(&pb.GetMyOnboardingRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range got.Msg.GetTasks() {
		if task.GetAction() != pb.OnboardingAction_ONBOARDING_ACTION_NONE {
			t.Errorf("停權的店家 %v 的下一步是 %v，要 NONE", task.GetId(), task.GetAction())
		}
	}
}

func TestGetMyOnboardingLogsToItsOwnLogger(t *testing.T) {
	var buf bytes.Buffer
	h := &App{m: &onboardingModule{kycErr: errors.New("壞了")}, shipping: &onboardingModule{}, payments: &paymentModule{}, log: slog.New(slog.NewTextHandler(&buf, nil))}
	if _, err := h.GetMyOnboarding(ctxWithStore(storeWithGate(false, false)), connect.NewRequest(&pb.GetMyOnboardingRequest{})); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "seller.onboarding_kyc_unavailable") {
		t.Fatalf("沒有記到 App 的 logger：%q", buf.String())
	}
}
