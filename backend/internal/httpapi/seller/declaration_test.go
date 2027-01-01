package seller

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1/sellerv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestDeclarationsMatchTheServiceDescriptor(t *testing.T) {
	svc := serviceDescriptor()
	if err := rpc.CheckSellerDeclarations("httpapi/seller", declarations, svc); err != nil {
		t.Fatal(err)
	}
	if _, err := NewInterceptor(nil, &limiterFake{}); err != nil {
		t.Fatal(err)
	}
	if len(declarations) != svc.Methods().Len() {
		t.Fatalf("declarations=%d methods=%d", len(declarations), svc.Methods().Len())
	}

	for procedure := range declarations {
		table := maps.Clone(declarations)
		delete(table, procedure)
		if err := rpc.CheckSellerDeclarations("httpapi/seller", table, svc); err == nil || !strings.Contains(err.Error(), procedure+" 沒有授權宣告") {
			t.Errorf("移除 %s 的宣告：err=%v", procedure, err)
		}
	}

	stale := maps.Clone(declarations)
	stale["/hawkr.seller.v1alpha1.SellerAppService/NoSuchMethod"] = requires(model.CapStorefrontWrite)
	if err := rpc.CheckSellerDeclarations("httpapi/seller", stale, svc); err == nil || !strings.Contains(err.Error(), "NoSuchMethod 有宣告，但 service 沒有這個方法") {
		t.Errorf("多出不存在的方法：err=%v", err)
	}
}

func TestEachDeclarationIsExactlyOneCapabilityOrAnExemption(t *testing.T) {
	svc := serviceDescriptor()
	procedure := sellerv1alpha1connect.SellerAppServiceGetMyStoreProcedure
	for name, d := range map[string]declaration{
		"空宣告":     {},
		"能力又豁免":   {SellerAccess: rpc.SellerAccess{Capability: model.CapAccountSelfRead, Exemption: "理由"}},
		"不存在的能力":  requires("CAP_NO_SUCH"),
		"店家的狀態":   requires(model.CapPublicListing),
		"沒有理由的豁免": exempt(""),
	} {
		table := maps.Clone(declarations)
		table[procedure] = d
		if err := rpc.CheckSellerDeclarations("httpapi/seller", table, svc); err == nil {
			t.Errorf("%s 通過了檢查", name)
		}
	}
}

type actingFake struct {
	calls []model.Capability
	store model.Store
	err   error
}

func (a *actingFake) ActingStore(_ context.Context, accountID uuid.UUID, c model.Capability) (model.Store, error) {
	a.calls = append(a.calls, c)
	s := a.store
	s.AccountID = accountID
	return s, a.err
}

type fakeRequest struct {
	connect.AnyRequest
	procedure string
	msg       proto.Message
}

func (r fakeRequest) Spec() connect.Spec { return connect.Spec{Procedure: r.procedure} }

func (r fakeRequest) Any() any {
	if r.msg == nil {
		return nil
	}
	return r.msg
}

func (r fakeRequest) Header() http.Header { return http.Header{} }

var testAccess = map[string]rpc.Access{
	sellerv1alpha1connect.SellerAppServiceApplyStoreProcedure:                     {Identities: rpc.CallerAccount},
	sellerv1alpha1connect.SellerAppServiceGetMyStoreOpeningProcedure:              {Identities: rpc.CallerAccount},
	sellerv1alpha1connect.SellerAppServiceListMyMeasuresProcedure:                 {Identities: rpc.CallerAccount},
	sellerv1alpha1connect.SellerAppServiceGetMyMeasureProcedure:                   {Identities: rpc.CallerAccount},
	sellerv1alpha1connect.SellerAppServiceSubmitAppealProcedure:                   {Identities: rpc.CallerAccount},
	sellerv1alpha1connect.SellerAppServiceRequestRemediationProcedure:             {Identities: rpc.CallerAccount},
	sellerv1alpha1connect.SellerAppServiceListMyInquiriesProcedure:                {Identities: rpc.CallerAccount},
	sellerv1alpha1connect.SellerAppServiceGetMyInquiryProcedure:                   {Identities: rpc.CallerAccount},
	sellerv1alpha1connect.SellerAppServiceReplyToInquiryProcedure:                 {Identities: rpc.CallerAccount},
	sellerv1alpha1connect.SellerAppServiceGetMyPaymentAccountProcedure:            {Identities: rpc.CallerAccount},
	sellerv1alpha1connect.SellerAppServiceCreatePaymentOnboardingSessionProcedure: {Identities: rpc.CallerAccount},
	sellerv1alpha1connect.SellerAppServiceRefreshMyPaymentAccountProcedure:        {Identities: rpc.CallerAccount},
	sellerv1alpha1connect.SellerAppServiceGetMyOrderEarningsProcedure:             {Identities: rpc.CallerAccount},
	sellerv1alpha1connect.SellerAppServiceGetMyPayoutStoresProcedure:              {Identities: rpc.CallerAccount},
	sellerv1alpha1connect.SellerAppServiceGetMyEarningsBalancesProcedure:          {Identities: rpc.CallerAccount},
	sellerv1alpha1connect.SellerAppServiceGetMyEarningsSummaryProcedure:           {Identities: rpc.CallerAccount},
	sellerv1alpha1connect.SellerAppServiceListMyEarningsEntriesProcedure:          {Identities: rpc.CallerAccount},
	sellerv1alpha1connect.SellerAppServiceListMyPayoutTransfersProcedure:          {Identities: rpc.CallerAccount},
	sellerv1alpha1connect.SellerAppServiceCreatePayoutViewSessionProcedure:        {Identities: rpc.CallerAccount},
}

func declared(ctx context.Context, method string) context.Context {
	procedure := "/hawkr.seller.v1alpha1.SellerAppService/" + method
	return rpc.WithAccess(ctx, procedure, testAccess[procedure])
}

func declaredView(ctx context.Context) context.Context {
	return rpc.WithAccess(ctx, sellerv1alpha1connect.SellerPublicServiceRecordProductViewProcedure, rpc.Access{Identities: rpc.CallerAccount | rpc.CallerStoreOptional, ViewerReadable: true, Seller: SellerDeclarations()[sellerv1alpha1connect.SellerPublicServiceRecordProductViewProcedure]})
}

func accountContext(id uuid.UUID) context.Context {
	return rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: id})
}

func TestInterceptorEnforcesEachDeclaration(t *testing.T) {
	for procedure, d := range declarations {
		t.Run(procedure, func(t *testing.T) {
			acting := &actingFake{store: model.Store{StoreID: idfixture.Store(11)}}
			limiter := &limiterFake{}
			i, err := NewInterceptor(acting, limiter)
			if err != nil {
				t.Fatal(err)
			}
			var seen *model.Store
			next := func(ctx context.Context, _ connect.AnyRequest) (connect.AnyResponse, error) {
				if s, err := storeFrom(ctx); err == nil {
					seen = &s
				}
				return nil, nil
			}
			if _, err := i.WrapUnary(next)(accountContext(idfixture.Account(7)), fakeRequest{procedure: procedure}); err != nil {
				t.Fatal(err)
			}
			if d.Exemption != "" {
				if len(acting.calls) != 0 || seen != nil {
					t.Fatalf("豁免的方法查了店家：calls=%v store=%v", acting.calls, seen)
				}
				return
			}
			if !slices.Equal(acting.calls, []model.Capability{d.Capability}) || seen == nil || seen.StoreID != idfixture.Store(11) || seen.AccountID != idfixture.Account(7) {
				t.Fatalf("calls=%v store=%v", acting.calls, seen)
			}
		})
	}
}

type limiterFake struct {
	calls []limiterCall
	deny  bool
}

type limiterCall struct {
	key    string
	limit  int
	window time.Duration
}

func (l *limiterFake) Allow(limits ...rpc.Limit) (bool, time.Duration) {
	for _, lim := range limits {
		l.calls = append(l.calls, limiterCall{lim.Key, lim.Quota, lim.Window})
	}
	if l.deny {
		return false, 42 * time.Second
	}
	return true, 0
}

func TestOnlyIdentityMatchingAndTheExternalLookupHaveAnAccountLimit(t *testing.T) {
	want := map[string]accountLimit{
		sellerv1alpha1connect.SellerAppServiceSubmitKYCProcedure:                  {5, time.Hour},
		sellerv1alpha1connect.SellerAppServiceLookupBusinessRegistrationProcedure: {10, time.Minute},
	}
	for procedure, d := range declarations {
		got := d.limit
		w, limited := want[procedure]
		if limited != (got != nil) || (limited && *got != w) {
			t.Errorf("%s 的額度 = %+v，預期 %+v", procedure, got, w)
		}
	}
}

func TestLimitedDeclarationsNeedALimiterAndPositiveQuotas(t *testing.T) {
	if _, err := NewInterceptor(&actingFake{}, nil); err == nil || !strings.Contains(err.Error(), "需要 limiter") {
		t.Fatalf("err=%v", err)
	}
	svc := serviceDescriptor()
	for name, d := range map[string]declaration{
		"次數為零":  requires(model.CapStorefrontWrite).limitedTo(0, time.Hour),
		"時間窗為零": requires(model.CapStorefrontWrite).limitedTo(1, 0),
	} {
		table := maps.Clone(declarations)
		table[sellerv1alpha1connect.SellerAppServiceSubmitKYCProcedure] = d
		if err := rpc.CheckSellerDeclarations("httpapi/seller", table, svc); err == nil {
			t.Errorf("%s 通過了檢查", name)
		}
	}
}

func TestInterceptorCountsPerAccountAfterTheCapabilityCheck(t *testing.T) {
	procedure := sellerv1alpha1connect.SellerAppServiceSubmitKYCProcedure
	acting, limiter := &actingFake{}, &limiterFake{}
	i, err := NewInterceptor(acting, limiter)
	if err != nil {
		t.Fatal(err)
	}
	called := 0
	next := func(context.Context, connect.AnyRequest) (connect.AnyResponse, error) {
		called++
		return nil, nil
	}
	if _, err := i.WrapUnary(next)(accountContext(idfixture.Account(7)), fakeRequest{procedure: procedure}); err != nil {
		t.Fatal(err)
	}
	if _, err := i.WrapUnary(next)(accountContext(idfixture.Account(8)), fakeRequest{procedure: procedure}); err != nil {
		t.Fatal(err)
	}
	want := []limiterCall{
		{"seller|" + procedure + "|" + idfixture.Account(7).String(), 5, time.Hour},
		{"seller|" + procedure + "|" + idfixture.Account(8).String(), 5, time.Hour},
	}
	if !slices.Equal(limiter.calls, want) || called != 2 {
		t.Fatalf("calls=%+v called=%d", limiter.calls, called)
	}

	limiter.deny = true
	_, err = i.WrapUnary(next)(accountContext(idfixture.Account(7)), fakeRequest{procedure: procedure})
	var exhausted *apperr.Error
	if !errors.As(err, &exhausted) || apperr.KindOf(err) != apperr.KindResourceExhausted || called != 2 {
		t.Fatalf("err=%v called=%d", err, called)
	}
	if exhausted.RetryAfter != 42*time.Second {
		t.Fatalf("wait=%v", exhausted.RetryAfter)
	}

	denied := errors.New("suspended")
	blocked, counted := &actingFake{err: denied}, &limiterFake{}
	j, err := NewInterceptor(blocked, counted)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := j.WrapUnary(next)(accountContext(idfixture.Account(7)), fakeRequest{procedure: procedure}); !errors.Is(err, denied) || len(counted.calls) != 0 {
		t.Fatalf("err=%v counted=%+v", err, counted.calls)
	}

	if _, err := i.WrapUnary(next)(accountContext(idfixture.Account(7)), fakeRequest{procedure: sellerv1alpha1connect.SellerAppServiceGetMyKYCProcedure}); err != nil || len(limiter.calls) != 3 {
		t.Fatalf("err=%v calls=%d", err, len(limiter.calls))
	}
}

func TestAppealMethodsAreExemptFromTheSellerRoleAndTheStore(t *testing.T) {
	for _, procedure := range []string{
		sellerv1alpha1connect.SellerAppServiceListMyMeasuresProcedure,
		sellerv1alpha1connect.SellerAppServiceGetMyMeasureProcedure,
		sellerv1alpha1connect.SellerAppServiceSubmitAppealProcedure,
		sellerv1alpha1connect.SellerAppServiceRequestRemediationProcedure,
	} {
		d, ok := declarations[procedure]
		if !ok || d.Exemption == "" || d.Capability != "" {
			t.Errorf("%s 的宣告 = %+v，預期豁免", procedure, d)
			continue
		}
		acting := &actingFake{err: errors.New("沒有店家的帳號不該被查")}
		i, err := NewInterceptor(acting, &limiterFake{})
		if err != nil {
			t.Fatal(err)
		}
		called := false
		next := func(context.Context, connect.AnyRequest) (connect.AnyResponse, error) {
			called = true
			return nil, nil
		}
		if _, err := i.WrapUnary(next)(accountContext(idfixture.Account(7)), fakeRequest{procedure: procedure}); err != nil || !called || len(acting.calls) != 0 {
			t.Errorf("%s：err=%v called=%v acting=%v", procedure, err, called, acting.calls)
		}
	}
}

func TestInterceptorRejectsWithoutCallingTheHandler(t *testing.T) {
	boom := errors.New("denied")
	i, err := NewInterceptor(&actingFake{err: boom}, &limiterFake{})
	if err != nil {
		t.Fatal(err)
	}
	called := false
	next := func(context.Context, connect.AnyRequest) (connect.AnyResponse, error) {
		called = true
		return nil, nil
	}
	if _, err := i.WrapUnary(next)(accountContext(idfixture.Account(7)), fakeRequest{procedure: sellerv1alpha1connect.SellerAppServiceUpdateMyStoreProcedure}); !errors.Is(err, boom) || called {
		t.Fatalf("err=%v called=%v", err, called)
	}
	if _, err := i.WrapUnary(next)(context.Background(), fakeRequest{procedure: sellerv1alpha1connect.SellerAppServiceGetMyStoreProcedure}); apperr.KindOf(err) != apperr.KindInternal || called {
		t.Fatalf("err=%v called=%v", err, called)
	}
	if _, err := i.WrapUnary(next)(accountContext(idfixture.Account(7)), fakeRequest{procedure: "/hawkr.seller.v1alpha1.SellerAppService/Nope"}); err == nil || called {
		t.Fatalf("err=%v called=%v", err, called)
	}
}

func TestEnumsMatchTheModule(t *testing.T) {
	all := model.AllCapabilities()
	names := make([]string, len(all))
	for i, c := range all {
		names[i] = strings.TrimPrefix(string(c), "CAP_")
	}
	if mismatches := rpc.EnumMismatches[pb.SellerCapability](names); len(mismatches) > 0 {
		t.Errorf("SellerCapability：%v", mismatches)
	}
	for i := 1; i < len(all); i++ {
		if capabilityPB(all[i-1]) >= capabilityPB(all[i]) {
			t.Errorf("能力 %s 與 %s 的順序和契約的數字順序不一致", all[i-1], all[i])
		}
	}
	for i, r := range model.Requirements() {
		if got := rpc.EnumToProto[pb.SellerRequirement](r); got != pb.SellerRequirement(i+1) {
			t.Errorf("條件 %s 對應到 %s，預期數字 %d（模組的順序就是契約的數字順序）", r, got, i+1)
		}
	}
	if got := len(pb.SellerRequirement_name) - 1; got != len(model.Requirements()) {
		t.Errorf("契約有 %d 個條件，模組有 %d 個", got, len(model.Requirements()))
	}
	for name, mismatches := range map[string][]string{
		"SellerRequirement": rpc.EnumMismatches[pb.SellerRequirement](model.Requirements()),
		"AgreementKind":     rpc.EnumMismatches[pb.AgreementKind](model.AgreementKinds()),
	} {
		if len(mismatches) > 0 {
			t.Errorf("%s：%v", name, mismatches)
		}
	}
}

func TestEveryStoreStatusHasItsOwnProtoValue(t *testing.T) {
	for _, status := range model.StatusValues() {
		got := rpc.EnumToProto[pb.StoreStatus](status)
		if got == pb.StoreStatus_STORE_STATUS_UNSPECIFIED || rpc.EnumFromProto[model.Status](got) != status {
			t.Errorf("status %q maps to %v and back to %q", status, got, rpc.EnumFromProto[model.Status](got))
		}
	}
	if len(model.StatusValues()) != len(pb.StoreStatus_name)-1 {
		t.Errorf("the module has %d statuses, the contract has %d", len(model.StatusValues()), len(pb.StoreStatus_name)-1)
	}
}
