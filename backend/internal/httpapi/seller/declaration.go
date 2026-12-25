package seller

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/reflect/protoreflect"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1/sellerv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type declaration struct {
	capability   model.Capability
	exemptReason string
	limit        *accountLimit
}

type accountLimit struct {
	quota  int
	window time.Duration
}

func requires(c model.Capability) declaration { return declaration{capability: c} }

func exempt(reason string) declaration { return declaration{exemptReason: reason} }

func (d declaration) limitedTo(quota int, window time.Duration) declaration {
	d.limit = &accountLimit{quota: quota, window: window}
	return d
}

var declarations = map[string]declaration{
	sellerv1alpha1connect.SellerAppServiceApplyStoreProcedure:                exempt("申請開店時帳號還沒有店家，也還不是賣家"),
	sellerv1alpha1connect.SellerAppServiceGetMyStoreOpeningProcedure:         exempt("開店入口在送出之前讀取，帳號還沒有店家，也還不是賣家；帳號的措施與生命週期由模組以 account ID 判斷"),
	sellerv1alpha1connect.SellerAppServiceGetMyStoreProcedure:                requires(model.CapAccountSelfRead),
	sellerv1alpha1connect.SellerAppServiceGetMyOnboardingProcedure:           requires(model.CapAccountSelfRead),
	sellerv1alpha1connect.SellerAppServiceUpdateMyStoreProcedure:             requires(model.CapStorefrontWrite),
	sellerv1alpha1connect.SellerAppServiceCompleteMyStoreOnboardingProcedure: requires(model.CapStorefrontWrite),
	sellerv1alpha1connect.SellerAppServiceListMyFollowersProcedure:           requires(model.CapMarketing),
	sellerv1alpha1connect.SellerAppServiceGetMyDashboardProcedure:            requires(model.CapMarketing),
	sellerv1alpha1connect.SellerAppServiceCloseMyStoreProcedure:              requires(model.CapAccountClose),
	sellerv1alpha1connect.SellerAppServiceCancelMyStoreClosingProcedure:      requires(model.CapAccountSelfRead),
	sellerv1alpha1connect.SellerAppServiceListMyShippingProfilesProcedure:    requires(model.CapAccountSelfRead),
	sellerv1alpha1connect.SellerAppServiceGetMyShippingProfileProcedure:      requires(model.CapAccountSelfRead),
	sellerv1alpha1connect.SellerAppServiceListShippingZoneTemplatesProcedure: requires(model.CapAccountSelfRead),
	sellerv1alpha1connect.SellerAppServiceCreateMyShippingProfileProcedure:   requires(model.CapStorefrontWrite),
	sellerv1alpha1connect.SellerAppServiceUpdateMyShippingProfileProcedure:   requires(model.CapStorefrontWrite),
	sellerv1alpha1connect.SellerAppServiceDeleteMyShippingProfileProcedure:   requires(model.CapStorefrontWrite),
	sellerv1alpha1connect.SellerAppServiceListMyShippingOptionsProcedure:     requires(model.CapAccountSelfRead),
	sellerv1alpha1connect.SellerAppServiceCreateMyShippingOptionProcedure:    requires(model.CapStorefrontWrite),
	sellerv1alpha1connect.SellerAppServiceUpdateMyShippingOptionProcedure:    requires(model.CapStorefrontWrite),
	sellerv1alpha1connect.SellerAppServiceDeleteMyShippingOptionProcedure:    requires(model.CapStorefrontWrite),

	sellerv1alpha1connect.SellerAppServiceBlockBuyerProcedure:        requires(model.CapContentContract),
	sellerv1alpha1connect.SellerAppServiceUnblockBuyerProcedure:      requires(model.CapContentContract),
	sellerv1alpha1connect.SellerAppServiceListBlockedBuyersProcedure: requires(model.CapContentContract),

	sellerv1alpha1connect.SellerAppServiceSaveKYCDraftProcedure:                   requires(model.CapStorefrontWrite),
	sellerv1alpha1connect.SellerAppServiceGetMyKYCProcedure:                       requires(model.CapAccountSelfRead),
	sellerv1alpha1connect.SellerAppServiceCancelKYCProcedure:                      requires(model.CapStorefrontWrite),
	sellerv1alpha1connect.SellerAppServiceGetMyPaymentAccountProcedure:            exempt(ownedStoreReason),
	sellerv1alpha1connect.SellerAppServiceGetMyOrderEarningsProcedure:             exempt(ownedStoreReason),
	sellerv1alpha1connect.SellerAppServiceCreatePaymentOnboardingSessionProcedure: exempt(ownedStoreReason),
	sellerv1alpha1connect.SellerAppServiceRefreshMyPaymentAccountProcedure:        exempt(ownedStoreReason),
	sellerv1alpha1connect.SellerAppServiceSubmitKYCProcedure:                      requires(model.CapStorefrontWrite).limitedTo(5, time.Hour),
	sellerv1alpha1connect.SellerAppServiceLookupBusinessRegistrationProcedure:     requires(model.CapStorefrontWrite).limitedTo(10, time.Minute),

	sellerv1alpha1connect.SellerAppServiceGetMyPayoutStoresProcedure:       exempt(ownedStoreReason),
	sellerv1alpha1connect.SellerAppServiceGetMyEarningsBalancesProcedure:   exempt(ownedStoreReason),
	sellerv1alpha1connect.SellerAppServiceGetMyEarningsSummaryProcedure:    exempt(ownedStoreReason),
	sellerv1alpha1connect.SellerAppServiceListMyEarningsEntriesProcedure:   exempt(ownedStoreReason),
	sellerv1alpha1connect.SellerAppServiceListMyPayoutTransfersProcedure:   exempt(ownedStoreReason),
	sellerv1alpha1connect.SellerAppServiceCreatePayoutViewSessionProcedure: exempt(ownedStoreReason),

	sellerv1alpha1connect.SellerAppServiceGetMyClosedStorePayoutsProcedure:                   exempt(closedPayoutReason),
	sellerv1alpha1connect.SellerAppServiceCreateClosedStorePaymentOnboardingSessionProcedure: exempt(closedPayoutReason),
	sellerv1alpha1connect.SellerAppServiceRefreshClosedStorePaymentAccountProcedure:          exempt(closedPayoutReason),
	sellerv1alpha1connect.SellerAppServiceGetClosedStoreOrderEarningsProcedure:               exempt(closedPayoutReason),

	sellerv1alpha1connect.SellerAppServiceListMyMeasuresProcedure: exempt(appealReason),
	sellerv1alpha1connect.SellerAppServiceGetMyMeasureProcedure:   exempt(appealReason),
	sellerv1alpha1connect.SellerAppServiceSubmitAppealProcedure:   exempt(appealReason),

	sellerv1alpha1connect.SellerAppServiceRequestRemediationProcedure: exempt(appealReason),

	sellerv1alpha1connect.SellerAppServiceListMyInquiriesProcedure: exempt(inquiryReason),
	sellerv1alpha1connect.SellerAppServiceGetMyInquiryProcedure:    exempt(inquiryReason),
	sellerv1alpha1connect.SellerAppServiceReplyToInquiryProcedure:  exempt(inquiryReason),
}

const ownedStoreReason = "收款與收入以帳號擁有的店家為主體，不看店家狀態，方法自己驗證請求的 store_id 屬於帳號"

const closedPayoutReason = "以帳號為主體：已關閉的店家沒有賣家角色，方法自己驗證店家屬於帳號、已關閉且平台還欠款"

const inquiryReason = "詢問以帳號為範圍，店家關閉後開放中的詢問仍必須能讀與回覆"

const appealReason = "措施、申覆與解除請求以帳號為範圍，所有店家都已關閉的帳號仍受措施、必須還能申覆與請求解除"

const notDelegableReason = "代行不可用：這個方法屬於店主本人的帳號、開通、金流或申覆，代行 session 沒有對應的能力"

var delegatedMethods = map[string]moddelegation.DelegatedMethod{
	sellerv1alpha1connect.SellerAppServiceGetMyStoreProcedure: {
		Capability: moddelegation.CapabilityStorefrontRead, Action: moddelegation.AuditStorefrontRead, Resource: moddelegation.ResourceStorefront,
	},
	sellerv1alpha1connect.SellerAppServiceUpdateMyStoreProcedure: storeWrite(model.StoreProfileUpdated{}),
}

func storeWrite(e any) moddelegation.DelegatedMethod {
	w, ok := moddelegation.StoreWriteFor(e)
	if !ok {
		panic("httpapi/seller：沒有這個事件的代行寫入宣告")
	}
	return moddelegation.DelegatedMethod{Capability: w.Capability, Action: w.Action, Resource: moddelegation.ResourceStorefront}
}

var DelegatedDeclaration = delegatedDeclaration(declarations, delegatedMethods)

func delegatedDeclaration(table map[string]declaration, delegated map[string]moddelegation.DelegatedMethod) httpdelegation.Declaration {
	excluded := map[string]string{}
	for p := range table {
		if _, ok := delegated[p]; !ok {
			excluded[p] = notDelegableReason
		}
	}
	return httpdelegation.Declaration{Service: serviceDescriptor(), Methods: delegated, NotDelegable: excluded}
}

func serviceDescriptor() protoreflect.ServiceDescriptor {
	return pb.File_hawkr_seller_v1alpha1_seller_proto.Services().ByName("SellerAppService")
}

func checkDeclarations(table map[string]declaration, svc protoreflect.ServiceDescriptor) error {
	return rpc.CheckDeclarations("httpapi/seller", table, []protoreflect.ServiceDescriptor{svc}, func(d declaration) string {
		switch {
		case (d.capability == "") == (d.exemptReason == ""):
			return "的宣告必須是一個能力或一個有理由的豁免"
		case d.capability == model.CapPublicListing:
			return "宣告了 " + string(d.capability) + "：它是店家的狀態不是動作，沒有任何方法可以需要它"
		case d.capability != "" && !slices.Contains(model.Capabilities(), d.capability):
			return "宣告了不存在的能力 " + string(d.capability)
		case d.limit != nil && (d.limit.quota <= 0 || d.limit.window <= 0):
			return "的額度必須是正數的次數與時間窗"
		}
		return ""
	})
}

type Acting interface {
	ActingStore(ctx context.Context, accountID int64, c model.Capability) (model.Store, error)
}

type storeKey struct{}

func storeFrom(ctx context.Context) (model.Store, error) {
	s, ok := ctx.Value(storeKey{}).(model.Store)
	if !ok {
		return model.Store{}, errors.New("httpapi/seller：這個方法沒有宣告需要賣家能力，ctx 裡沒有店家")
	}
	return s, nil
}

type Limit struct {
	Key    string
	Quota  int
	Window time.Duration
}

type Limiter interface {
	Allow(limits ...Limit) (ok bool, wait time.Duration)
}

func NewInterceptor(acting Acting, limiter Limiter) (connect.Interceptor, error) {
	if err := checkDeclarations(declarations, serviceDescriptor()); err != nil {
		return nil, err
	}
	if limiter == nil {
		for procedure, d := range declarations {
			if d.limit != nil {
				return nil, fmt.Errorf("httpapi/seller：%s 宣告了每個帳號的額度，需要 limiter", procedure)
			}
		}
	}
	return &interceptor{acting: acting, limiter: limiter, table: declarations}, nil
}

type interceptor struct {
	acting  Acting
	limiter Limiter
	table   map[string]declaration
}

func (i *interceptor) enter(ctx context.Context, procedure string) (context.Context, error) {
	d, ok := i.table[procedure]
	if !ok {
		return ctx, fmt.Errorf("httpapi/seller：%s 沒有授權宣告", procedure)
	}
	if _, delegated := httpdelegation.CallerFrom(ctx); delegated == nil {
		if _, ok := delegatedMethods[procedure]; !ok {
			return ctx, fmt.Errorf("httpapi/seller：%s 不接受代行 session", procedure)
		}
		return ctx, nil
	}
	p, ok := rpc.PrincipalFrom(ctx)
	if d.exemptReason != "" {
		if d.limit != nil && !ok {
			return ctx, errNoPrincipal
		}
		return ctx, i.count(ctx, p.ID, procedure, d)
	}
	if !ok {
		return ctx, errNoPrincipal
	}
	s, err := i.acting.ActingStore(ctx, p.ID, d.capability)
	if err != nil {
		return ctx, err
	}
	if err := i.count(ctx, p.ID, procedure, d); err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, storeKey{}, s), nil
}

func (i *interceptor) count(ctx context.Context, accountID int64, procedure string, d declaration) error {
	if d.limit == nil {
		return nil
	}
	key := "seller|" + procedure + "|" + strconv.FormatInt(accountID, 10)
	if ok, wait := i.limiter.Allow(Limit{Key: key, Quota: d.limit.quota, Window: d.limit.window}); !ok {
		return apperr.ForUser(apperr.KindResourceExhausted, text.CommonTooFrequent(uitext.LocaleFrom(ctx))).WithRetryAfter(wait)
	}
	return nil
}

func (i *interceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		ctx, err := i.enter(ctx, req.Spec().Procedure)
		if err != nil {
			return nil, err
		}
		return next(ctx, req)
	}
}

func (i *interceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (i *interceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		ctx, err := i.enter(ctx, conn.Spec().Procedure)
		if err != nil {
			return err
		}
		return next(ctx, conn)
	}
}
