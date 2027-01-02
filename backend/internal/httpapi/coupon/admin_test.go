package coupon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/coupon/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/coupon/v1/couponv1connect"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/coupon/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var callerAdmin = idfixture.Admin(77)

type fakeAdminModule struct {
	err    error
	calls  []string
	events *[]string

	actor      adminaudit.Actor
	createIn   coupon.CreateCampaignInput
	endIn      coupon.EndCampaignInput
	issueIn    coupon.IssueInput
	voidIn     coupon.VoidVoucherInput
	quotaStore ids.StoreID
	quotaMax   int32
	quotaValue int32
	listIn     coupon.AdminListInput
	vouchersIn coupon.VoucherListInput

	created coupon.Campaign
	detail  coupon.CampaignDetail
	list    coupon.AdminCampaignPage
	page    coupon.VoucherPage
}

func (f *fakeAdminModule) AdminCreateCampaign(_ context.Context, a adminaudit.Actor, in coupon.CreateCampaignInput) (coupon.Campaign, error) {
	f.calls, f.actor, f.createIn = append(f.calls, "Create"), a, in
	return f.created, f.err
}

func (f *fakeAdminModule) AdminPublishCampaign(_ context.Context, a adminaudit.Actor, _ uuid.UUID) error {
	f.calls, f.actor = append(f.calls, "Publish"), a
	if f.events != nil {
		*f.events = append(*f.events, "Publish")
	}
	return f.err
}

func (f *fakeAdminModule) AdminEndCampaign(_ context.Context, a adminaudit.Actor, in coupon.EndCampaignInput) (coupon.EndCampaignResult, error) {
	f.calls, f.actor, f.endIn = append(f.calls, "End"), a, in
	if f.events != nil {
		*f.events = append(*f.events, "End")
	}
	return coupon.EndCampaignResult{Voided: 4}, f.err
}

func (f *fakeAdminModule) AdminIssue(_ context.Context, a adminaudit.Actor, in coupon.IssueInput) (coupon.IssueResult, error) {
	f.calls, f.actor, f.issueIn = append(f.calls, "Issue"), a, in
	return coupon.IssueResult{Issued: 2, AlreadyHeld: 1}, f.err
}

func (f *fakeAdminModule) AdminVoidVoucher(_ context.Context, a adminaudit.Actor, in coupon.VoidVoucherInput) error {
	f.calls, f.actor, f.voidIn = append(f.calls, "Void"), a, in
	return f.err
}

func (f *fakeAdminModule) AdminSetSellerQuota(_ context.Context, a adminaudit.Actor, storeID ids.StoreID, maxCount int32) error {
	f.calls, f.actor, f.quotaStore, f.quotaMax = append(f.calls, "Quota"), a, storeID, maxCount
	return f.err
}

func (f *fakeAdminModule) AdminGetSellerQuota(_ context.Context, storeID ids.StoreID) (int32, error) {
	f.calls, f.quotaStore = append(f.calls, "GetQuota"), storeID
	return f.quotaValue, f.err
}

func (f *fakeAdminModule) AdminListCampaigns(_ context.Context, in coupon.AdminListInput) (coupon.AdminCampaignPage, error) {
	f.calls, f.listIn = append(f.calls, "List"), in
	return f.list, f.err
}

func (f *fakeAdminModule) AdminGetCampaign(context.Context, uuid.UUID) (coupon.CampaignDetail, error) {
	f.calls = append(f.calls, "Get")
	if f.events != nil {
		*f.events = append(*f.events, "Get")
	}
	return f.detail, f.err
}

func (f *fakeAdminModule) ListVouchers(_ context.Context, in coupon.VoucherListInput) (coupon.VoucherPage, error) {
	f.calls, f.vouchersIn = append(f.calls, "ListVouchers"), in
	return f.page, f.err
}

type adminRig struct {
	admin  *Admin
	module *fakeAdminModule
	stores *fakeAdminStores
	client couponv1connect.CouponAdminServiceClient
	events *[]string
}

type fakeAdminStores struct {
	cards  []seller.StoreCard
	err    error
	asked  [][]ids.StoreID
	events *[]string
}

func (f *fakeAdminStores) StoreCards(_ context.Context, ids []ids.StoreID) ([]seller.StoreCard, error) {
	f.asked = append(f.asked, slices.Clone(ids))
	if f.events != nil {
		*f.events = append(*f.events, "StoreCards")
	}
	return f.cards, f.err
}

func adminAs(p identity.Principal) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(rpc.WithPrincipal(r.Context(), p)))
		})
	}
}

func newAdminRig(t *testing.T, p identity.Principal) *adminRig {
	t.Helper()
	storeName := "店家"
	events := []string{}
	m := &fakeAdminModule{}
	m.detail.Campaign.Currency = "TWD"
	m.events = &events
	stores := &fakeAdminStores{cards: []seller.StoreCard{{StoreID: callerStoreID, Name: &storeName, Status: seller.CardOpen}}, events: &events}
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	a := NewAdmin(m, stores, images, slog.New(slog.DiscardHandler))
	opts := connect.WithInterceptors(rpc.NewInterceptor(slog.New(slog.DiscardHandler)))
	path, h := couponv1connect.NewCouponAdminServiceHandler(a, opts)
	mux := http.NewServeMux()
	mux.Handle(path, h)
	srv := httptest.NewServer(adminAs(p)(mux))
	t.Cleanup(srv.Close)
	return &adminRig{admin: a, module: m, stores: stores, client: couponv1connect.NewCouponAdminServiceClient(srv.Client(), srv.URL), events: &events}
}

func adminPrincipal() identity.Principal {
	return identity.Principal{Kind: identity.PrincipalAdmin, AdminID: callerAdmin}
}

func adminCashInput() *adminpb.AdminCampaignInput {
	return &adminpb.AdminCampaignInput{
		Title: "平台券", Discount: &adminpb.AdminCampaignInput_Cash{Cash: &pb.CashDiscount{Amount: twd(50)}}, ThresholdAmount: twd(200),
		TargetType: pb.TargetType_TARGET_TYPE_ALL, StartTime: timestamppb.New(now), EndTime: timestamppb.New(now.Add(24 * time.Hour)),
	}
}

func platformCampaign() coupon.Campaign {
	c := campaign()
	c.StoreID, c.IssuerStoreID = nil, nil
	admin := callerAdmin
	c.IssuerAdminID, c.Status = &admin, coupon.StatusDraft
	return c
}

func campaignIDString() string { return campID.String() }

func TestAdminMethodsRejectNonAdminCallersBeforeAnyModuleCall(t *testing.T) {
	r := newAdminRig(t, identity.Principal{Kind: identity.PrincipalAccount, AccountID: callerAccount})
	ctx := context.Background()
	id, voucher := campaignIDString(), voucherA.String()
	calls := map[string]func() error{
		"CreateCampaign": func() error {
			_, e := r.client.CreateCampaign(ctx, connect.NewRequest(&adminpb.CreateCampaignRequest{Campaign: adminCashInput()}))
			return e
		},
		"PublishCampaign": func() error {
			_, e := r.client.PublishCampaign(ctx, connect.NewRequest(&adminpb.PublishCampaignRequest{CampaignId: id}))
			return e
		},
		"EndCampaign": func() error {
			_, e := r.client.EndCampaign(ctx, connect.NewRequest(&adminpb.EndCampaignRequest{CampaignId: id}))
			return e
		},
		"GrantVouchers": func() error {
			_, e := r.client.GrantVouchers(ctx, connect.NewRequest(&adminpb.GrantVouchersRequest{CampaignId: id, BuyerIds: []string{idfixture.Buyer(9).String()}}))
			return e
		},
		"VoidVoucher": func() error {
			_, e := r.client.VoidVoucher(ctx, connect.NewRequest(&adminpb.VoidVoucherRequest{VoucherId: voucher, Reason: "x"}))
			return e
		},
		"SetSellerQuota": func() error {
			_, e := r.client.SetSellerQuota(ctx, connect.NewRequest(&adminpb.SetSellerQuotaRequest{StoreId: idfixture.Store(11).String(), MaxActiveCampaigns: 3}))
			return e
		},
		"GetSellerQuota": func() error {
			_, e := r.client.GetSellerQuota(ctx, connect.NewRequest(&adminpb.GetSellerQuotaRequest{StoreId: idfixture.Store(11).String()}))
			return e
		},
		"ListCampaigns": func() error {
			_, e := r.client.ListCampaigns(ctx, connect.NewRequest(&adminpb.ListCampaignsRequest{}))
			return e
		},
		"GetCampaign": func() error {
			_, e := r.client.GetCampaign(ctx, connect.NewRequest(&adminpb.GetCampaignRequest{CampaignId: id}))
			return e
		},
		"ListBuyerVouchers": func() error {
			_, e := r.client.ListBuyerVouchers(ctx, connect.NewRequest(&adminpb.ListBuyerVouchersRequest{BuyerId: idfixture.Buyer(9).String()}))
			return e
		},
	}
	if len(calls) != couponAdminMethodCount() {
		t.Fatalf("測了 %d 支方法，service 有 %d 支", len(calls), couponAdminMethodCount())
	}
	for name, call := range calls {
		if err := call(); connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("%s：顧客帳號呼叫回 %v，預期 permission_denied", name, err)
		}
	}
	if len(r.module.calls) != 0 {
		t.Fatalf("被擋下的呼叫不能碰模組：%v", r.module.calls)
	}
}

func TestAdminGetSellerQuotaReturnsTheRequestedStoreQuota(t *testing.T) {
	r := newAdminRig(t, adminPrincipal())
	r.module.quotaValue = 13
	res, err := r.client.GetSellerQuota(context.Background(), connect.NewRequest(&adminpb.GetSellerQuotaRequest{StoreId: idfixture.Store(502).String()}))
	if err != nil {
		t.Fatal(err)
	}
	if res.Msg.GetMaxActiveCampaigns() != 13 || r.module.quotaStore != idfixture.Store(502) {
		t.Fatalf("配額 = %d、店家 = %s，預期 13、502", res.Msg.GetMaxActiveCampaigns(), r.module.quotaStore)
	}
}

func couponAdminMethodCount() int {
	return adminpb.File_hawkr_admin_coupon_v1_coupon_proto.Services().ByName("CouponAdminService").Methods().Len()
}

func TestAdminWritesCarryTheActorToTheModule(t *testing.T) {
	r := newAdminRig(t, adminPrincipal())
	ctx := context.Background()
	r.module.created = platformCampaign()
	id := campaignIDString()
	for procedure, call := range map[string]func() error{
		couponv1connect.CouponAdminServiceCreateCampaignProcedure: func() error {
			_, e := r.client.CreateCampaign(ctx, connect.NewRequest(&adminpb.CreateCampaignRequest{Campaign: adminCashInput()}))
			return e
		},
		couponv1connect.CouponAdminServicePublishCampaignProcedure: func() error {
			_, e := r.client.PublishCampaign(ctx, connect.NewRequest(&adminpb.PublishCampaignRequest{CampaignId: id}))
			return e
		},
		couponv1connect.CouponAdminServiceEndCampaignProcedure: func() error {
			_, e := r.client.EndCampaign(ctx, connect.NewRequest(&adminpb.EndCampaignRequest{CampaignId: id, Reason: "  收尾  "}))
			return e
		},
		couponv1connect.CouponAdminServiceGrantVouchersProcedure: func() error {
			_, e := r.client.GrantVouchers(ctx, connect.NewRequest(&adminpb.GrantVouchersRequest{CampaignId: id, BuyerIds: []string{idfixture.Buyer(9).String(), idfixture.Buyer(10).String()}}))
			return e
		},
		couponv1connect.CouponAdminServiceVoidVoucherProcedure: func() error {
			_, e := r.client.VoidVoucher(ctx, connect.NewRequest(&adminpb.VoidVoucherRequest{VoucherId: voucherA.String(), Reason: " 卡住 "}))
			return e
		},
		couponv1connect.CouponAdminServiceSetSellerQuotaProcedure: func() error {
			_, e := r.client.SetSellerQuota(ctx, connect.NewRequest(&adminpb.SetSellerQuotaRequest{StoreId: idfixture.Store(11).String(), MaxActiveCampaigns: 8}))
			return e
		},
	} {
		r.module.actor = adminaudit.Actor{}
		if err := call(); err != nil {
			t.Fatalf("%s：%v", procedure, err)
		}
		if want := (adminaudit.Actor{AdminID: callerAdmin, Action: procedure}); r.module.actor != want {
			t.Errorf("%s 交給模組的 actor = %+v，預期 %+v", procedure, r.module.actor, want)
		}
	}
	if r.module.voidIn.Reason != "卡住" || r.module.voidIn.VoucherID != voucherA {
		t.Errorf("作廢的輸入 = %+v，預期去空白的理由與券 ID", r.module.voidIn)
	}
	if !slices.Equal(r.module.issueIn.BuyerIDs, []ids.BuyerID{idfixture.Buyer(9), idfixture.Buyer(10)}) || r.module.issueIn.CampaignID != campID {
		t.Errorf("發放的輸入 = %+v", r.module.issueIn)
	}
	if r.module.endIn.CampaignID != campID || r.module.endIn.AdminID != idfixture.Admin(0) || !r.module.endIn.StoreID.IsZero() {
		t.Errorf("結束的輸入 = %+v：身分與店家範圍由模組依 actor 填，請求不帶", r.module.endIn)
	}
	if r.module.quotaStore != idfixture.Store(11) || r.module.quotaMax != 8 {
		t.Errorf("配額 = %s/%d，預期 11/8", r.module.quotaStore, r.module.quotaMax)
	}
}

func TestAdminPublishAndEndReturnSuccessAfterStoreCardReadFailure(t *testing.T) {
	for _, method := range []string{"publish", "end"} {
		t.Run(method, func(t *testing.T) {
			r := newAdminRig(t, adminPrincipal())
			r.module.detail = coupon.CampaignDetail{Campaign: campaign()}
			storeID := callerStoreID
			r.module.detail.Campaign.StoreID = &storeID
			r.stores.err = errors.New("seller unavailable")
			ctx := context.Background()
			var err error
			var storeCampaign *pb.Campaign
			if method == "publish" {
				res, callErr := r.client.PublishCampaign(ctx, connect.NewRequest(&adminpb.PublishCampaignRequest{CampaignId: campaignIDString()}))
				err = callErr
				if res != nil {
					storeCampaign = res.Msg.GetCampaign().GetCampaign().GetCampaign()
				}
			} else {
				res, callErr := r.client.EndCampaign(ctx, connect.NewRequest(&adminpb.EndCampaignRequest{CampaignId: campaignIDString(), Reason: "done"}))
				err = callErr
				if res != nil {
					storeCampaign = res.Msg.GetCampaign().GetCampaign().GetCampaign()
				}
			}
			if err != nil {
				t.Fatalf("店卡讀取失敗不得改變寫入回應：%v", err)
			}
			if storeCampaign == nil || storeCampaign.GetStoreId() != callerStoreID.String() || storeCampaign.GetStore() != nil {
				t.Fatalf("店卡讀取失敗時應保留 store_id 並省略卡片：%v", storeCampaign)
			}
			write := "Publish"
			if method == "end" {
				write = "End"
			}
			if got := *r.events; len(got) != 3 || got[0] != write || got[1] != "Get" || got[2] != "StoreCards" {
				t.Fatalf("應先寫入，再回讀活動與選擇性店卡：%v", got)
			}
		})
	}
}

func TestAdminCreateCampaignDistinguishesNoLimitFromZero(t *testing.T) {
	r := newAdminRig(t, adminPrincipal())
	ctx := context.Background()
	r.module.created = platformCampaign()
	in := adminCashInput()
	res, err := r.client.CreateCampaign(ctx, connect.NewRequest(&adminpb.CreateCampaignRequest{Campaign: in}))
	if err != nil || r.module.createIn.TotalLimit != 0 {
		t.Fatalf("不設上限：err=%v 傳給模組 %d，預期 0（無上限）", err, r.module.createIn.TotalLimit)
	}
	if res.Msg.GetCampaign().GetCampaign().TotalIssueLimit != nil {
		t.Fatalf("無上限的活動回應 total_issue_limit 應不設，得到 %d", res.Msg.GetCampaign().GetCampaign().GetTotalIssueLimit())
	}
	zero := int32(0)
	in.TotalIssueLimit = &zero
	r.module.calls = nil
	_, err = r.client.CreateCampaign(ctx, connect.NewRequest(&adminpb.CreateCampaignRequest{Campaign: in}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument || len(r.module.calls) != 0 {
		t.Fatalf("上限 0 要在入口擋下且不呼叫模組：err=%v calls=%v", err, r.module.calls)
	}
	five := int32(5)
	in.TotalIssueLimit = &five
	if _, err = r.client.CreateCampaign(ctx, connect.NewRequest(&adminpb.CreateCampaignRequest{Campaign: in})); err != nil || r.module.createIn.TotalLimit != 5 {
		t.Fatalf("上限 5：err=%v 傳給模組 %d", err, r.module.createIn.TotalLimit)
	}
	limited := platformCampaign()
	limit := int32(5)
	limited.TotalLimit = &limit
	limitedOut, err := toAdminCampaign(limited, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := limitedOut.GetCampaign().TotalIssueLimit; got == nil || *got != 5 {
		t.Fatalf("上限 5 的活動回應 = %v", got)
	}
}

func TestAdminCreateCampaignRejectsBadInputWithoutCallingTheModule(t *testing.T) {
	r := newAdminRig(t, adminPrincipal())
	ctx := context.Background()
	for name, mod := range map[string]func(*adminpb.AdminCampaignInput){
		"沒有折抵":   func(in *adminpb.AdminCampaignInput) { in.Discount = nil },
		"沒有開始時間": func(in *adminpb.AdminCampaignInput) { in.StartTime = nil },
		"沒有結束時間": func(in *adminpb.AdminCampaignInput) { in.EndTime = nil },
		"名單格式錯誤": func(in *adminpb.AdminCampaignInput) {
			in.DesignatedBuyerIds = []string{idfixture.Buyer(9).String(), "x"}
		},
		"名單過長": func(in *adminpb.AdminCampaignInput) {
			for range coupon.MaxTargetBuyers + 1 {
				in.DesignatedBuyerIds = append(in.DesignatedBuyerIds, idfixture.Buyer(9).String())
			}
		},
	} {
		in := adminCashInput()
		mod(in)
		_, err := r.client.CreateCampaign(ctx, connect.NewRequest(&adminpb.CreateCampaignRequest{Campaign: in}))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s：err=%v，預期 invalid_argument", name, err)
		}
	}
	if _, err := r.client.CreateCampaign(ctx, connect.NewRequest(&adminpb.CreateCampaignRequest{})); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("沒有 campaign：%v", err)
	}
	if len(r.module.calls) != 0 {
		t.Fatalf("不能呼叫模組：%v", r.module.calls)
	}
	in := adminCashInput()
	in.TargetType, in.DesignatedBuyerIds = pb.TargetType_TARGET_TYPE_DESIGNATED, []string{idfixture.Buyer(9).String()}
	r.module.created = platformCampaign()
	if _, err := r.client.CreateCampaign(ctx, connect.NewRequest(&adminpb.CreateCampaignRequest{Campaign: in})); err != nil {
		t.Fatal(err)
	}
	got := r.module.createIn
	if !got.StoreID.IsZero() || got.TargetType != coupon.TargetDesignated || !slices.Equal(got.TargetBuyers, []ids.BuyerID{idfixture.Buyer(9)}) || got.Title != "平台券" || got.DiscountAmount != 50 || got.ThresholdAmount != 200 || got.Issuer != (coupon.Issuer{}) {
		t.Fatalf("交給模組的輸入 = %+v", got)
	}
}

func TestAdminWriteInputValidation(t *testing.T) {
	r := newAdminRig(t, adminPrincipal())
	ctx := context.Background()
	id, voucher := campaignIDString(), voucherA.String()
	for name, call := range map[string]func() error{
		"作廢沒有理由": func() error {
			_, e := r.client.VoidVoucher(ctx, connect.NewRequest(&adminpb.VoidVoucherRequest{VoucherId: voucher}))
			return e
		},
		"作廢理由只有空白": func() error {
			_, e := r.client.VoidVoucher(ctx, connect.NewRequest(&adminpb.VoidVoucherRequest{VoucherId: voucher, Reason: " \t "}))
			return e
		},
		"券 ID 格式錯誤": func() error {
			_, e := r.client.VoidVoucher(ctx, connect.NewRequest(&adminpb.VoidVoucherRequest{VoucherId: "x", Reason: "r"}))
			return e
		},
		"活動 ID 格式錯誤": func() error {
			_, e := r.client.PublishCampaign(ctx, connect.NewRequest(&adminpb.PublishCampaignRequest{CampaignId: "x"}))
			return e
		},
		"結束的活動 ID 格式錯誤": func() error {
			_, e := r.client.EndCampaign(ctx, connect.NewRequest(&adminpb.EndCampaignRequest{CampaignId: "x"}))
			return e
		},
		"發放沒有買家": func() error {
			_, e := r.client.GrantVouchers(ctx, connect.NewRequest(&adminpb.GrantVouchersRequest{CampaignId: id}))
			return e
		},
		"發放買家 ID 格式錯誤": func() error {
			_, e := r.client.GrantVouchers(ctx, connect.NewRequest(&adminpb.GrantVouchersRequest{CampaignId: id, BuyerIds: []string{idfixture.Buyer(9).String(), uuid.Nil().String()}}))
			return e
		},
		"配額 0": func() error {
			_, e := r.client.SetSellerQuota(ctx, connect.NewRequest(&adminpb.SetSellerQuotaRequest{StoreId: idfixture.Store(11).String()}))
			return e
		},
		"配額負數": func() error {
			_, e := r.client.SetSellerQuota(ctx, connect.NewRequest(&adminpb.SetSellerQuotaRequest{StoreId: idfixture.Store(11).String(), MaxActiveCampaigns: -1}))
			return e
		},
		"配額店家 ID 格式錯誤": func() error {
			_, e := r.client.SetSellerQuota(ctx, connect.NewRequest(&adminpb.SetSellerQuotaRequest{StoreId: "x", MaxActiveCampaigns: 1}))
			return e
		},
		"讀取配額店家 ID 格式錯誤": func() error {
			_, e := r.client.GetSellerQuota(ctx, connect.NewRequest(&adminpb.GetSellerQuotaRequest{StoreId: "x"}))
			return e
		},
	} {
		if err := call(); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s：err=%v，預期 invalid_argument", name, err)
		}
	}
	if len(r.module.calls) != 0 {
		t.Fatalf("不能呼叫模組：%v", r.module.calls)
	}
}

func TestAdminListCampaignsFiltersAndBindsThePageTokenToThem(t *testing.T) {
	r := newAdminRig(t, adminPrincipal())
	ctx := context.Background()
	r.module.list = coupon.AdminCampaignPage{
		Campaigns: []coupon.SellerCampaign{{Campaign: platformCampaign(), Expired: true}, {Campaign: campaign()}},
		Next:      &coupon.Cursor{At: now, ID: voucherA.UUID()},
	}
	ended := pb.CampaignStatus_CAMPAIGN_STATUS_ENDED
	platform := &adminpb.IssuerFilter{Issuer: &adminpb.IssuerFilter_Platform{Platform: &adminpb.PlatformIssuer{}}}
	res, err := r.client.ListCampaigns(ctx, connect.NewRequest(&adminpb.ListCampaignsRequest{PageSize: 2, Status: &ended, Issuer: platform}))
	if err != nil {
		t.Fatal(err)
	}
	if got := r.module.listIn; got.Status != coupon.StatusEnded || !got.PlatformOnly || !got.StoreID.IsZero() || got.Size != 2 {
		t.Fatalf("交給模組的篩選 = %+v", got)
	}
	cs := res.Msg.GetCampaigns()
	if len(cs) != 2 || cs[0].GetIssuerAdminId() != idfixture.Admin(77).String() || !cs[0].GetCampaign().GetExpired() || cs[1].GetIssuerStoreId() != idfixture.Store(11).String() || cs[1].GetIssuerAdminId() != "" {
		t.Fatalf("回應的活動 = %+v，預期第一個是管理員 77 發行且 expired、第二個是店家 11", cs)
	}
	if cs[1].GetCampaign().GetCampaign().GetStore().GetName() != "店家" || len(r.stores.asked) != 1 || !slices.Equal(r.stores.asked[0], []ids.StoreID{callerStoreID}) {
		t.Fatalf("店家活動的卡片 = %+v，StoreCards 批次 = %v", cs[1].GetCampaign().GetCampaign().GetStore(), r.stores.asked)
	}
	token := res.Msg.GetNextPageToken()
	if token == "" {
		t.Fatal("有下一頁要回 token")
	}

	storeFilter := &adminpb.IssuerFilter{Issuer: &adminpb.IssuerFilter_StoreId{StoreId: idfixture.Store(11).String()}}
	if _, err = r.client.ListCampaigns(ctx, connect.NewRequest(&adminpb.ListCampaignsRequest{Issuer: storeFilter})); err != nil {
		t.Fatal(err)
	}
	if got := r.module.listIn; got.PlatformOnly || got.StoreID != idfixture.Store(11) || got.Status != "" {
		t.Fatalf("店家篩選交給模組的條件 = %+v", got)
	}
	if _, err = r.client.ListCampaigns(ctx, connect.NewRequest(&adminpb.ListCampaignsRequest{PageSize: 2, Status: &ended, Issuer: platform, PageToken: token})); err != nil {
		t.Fatalf("同一組篩選用 token：%v", err)
	}
	if r.module.listIn.After == nil || r.module.listIn.After.ID != voucherA.UUID() {
		t.Fatalf("After = %+v", r.module.listIn.After)
	}
	active := pb.CampaignStatus_CAMPAIGN_STATUS_ACTIVE
	unspecified := pb.CampaignStatus_CAMPAIGN_STATUS_UNSPECIFIED
	badStore := &adminpb.IssuerFilter{Issuer: &adminpb.IssuerFilter_StoreId{StoreId: "x"}}
	r.module.calls = nil
	for name, req := range map[string]*adminpb.ListCampaignsRequest{
		"換了狀態用舊 token":     {Status: &active, Issuer: platform, PageToken: token},
		"換了發行者用舊 token":    {Status: &ended, Issuer: storeFilter, PageToken: token},
		"拿掉篩選用舊 token":     {PageToken: token},
		"明確送出 UNSPECIFIED": {Status: &unspecified},
		"issuer 沒有內容":      {Issuer: &adminpb.IssuerFilter{}},
		"店家 ID 格式錯誤":       {Issuer: badStore},
		"page_size 負數":     {PageSize: -1},
	} {
		if _, err := r.client.ListCampaigns(ctx, connect.NewRequest(req)); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s：err=%v，預期 invalid_argument", name, err)
		}
	}
	if len(r.module.calls) != 0 {
		t.Fatalf("被拒絕的請求不能碰模組：%v", r.module.calls)
	}
}

func TestAdminListCampaignsKeepsRowsWithoutStoreCard(t *testing.T) {
	for _, readErr := range []error{nil, errors.New("seller unavailable")} {
		t.Run(fmt.Sprint(readErr), func(t *testing.T) {
			r := newAdminRig(t, adminPrincipal())
			storeID := callerStoreID
			c := campaign()
			c.StoreID = &storeID
			r.module.list = coupon.AdminCampaignPage{Campaigns: []coupon.SellerCampaign{{Campaign: c}}}
			r.stores.cards, r.stores.err = nil, readErr
			res, err := r.client.ListCampaigns(context.Background(), connect.NewRequest(&adminpb.ListCampaignsRequest{}))
			if err != nil || len(res.Msg.GetCampaigns()) != 1 {
				t.Fatalf("admin 必須保留缺卡活動列：res=%v err=%v", res, err)
			}
			out := res.Msg.GetCampaigns()[0].GetCampaign().GetCampaign()
			if out.GetStoreId() != callerStoreID.String() || out.GetStore() != nil {
				t.Fatalf("缺卡活動應保留 scope ID 並省略展示卡片：%v", out)
			}
		})
	}
}

func TestAdminPublishAndEndWriteBeforeStoreCardRead(t *testing.T) {
	for _, name := range []string{"publish", "end"} {
		t.Run(name, func(t *testing.T) {
			r := newAdminRig(t, adminPrincipal())
			storeID := callerStoreID
			r.module.detail.Campaign.StoreID = &storeID
			var err error
			if name == "publish" {
				_, err = r.client.PublishCampaign(context.Background(), connect.NewRequest(&adminpb.PublishCampaignRequest{CampaignId: campaignIDString()}))
			} else {
				_, err = r.client.EndCampaign(context.Background(), connect.NewRequest(&adminpb.EndCampaignRequest{CampaignId: campaignIDString(), Reason: "收尾"}))
			}
			if err != nil {
				t.Fatal(err)
			}
			write := "Publish"
			if name == "end" {
				write = "End"
			}
			writeAt, readAt := -1, -1
			for i, event := range *r.events {
				if event == "StoreCards" {
					readAt = i
				}
				if event == write {
					writeAt = i
				}
			}
			if readAt < 0 || writeAt < 0 || writeAt >= readAt {
				t.Fatalf("事件順序=%v，%s 必須早於 StoreCards", *r.events, write)
			}
		})
	}
}

func TestAdminGetCampaignShowsIssuedLimitStatusAndCounts(t *testing.T) {
	r := newAdminRig(t, adminPrincipal())
	c := campaign()
	limit := int32(10)
	c.TotalLimit, c.IssuedCount, c.Status, c.TargetType = &limit, 4, coupon.StatusActive, coupon.TargetDesignated
	r.module.detail = coupon.CampaignDetail{
		SellerCampaign: coupon.SellerCampaign{Campaign: c}, TargetBuyers: []ids.BuyerID{idfixture.Buyer(9), idfixture.Buyer(10)}, Available: 1, Locked: 2, Redeemed: 3, Voided: 4,
	}
	res, err := r.client.GetCampaign(context.Background(), connect.NewRequest(&adminpb.GetCampaignRequest{CampaignId: campaignIDString()}))
	if err != nil {
		t.Fatal(err)
	}
	m := res.Msg
	sc := m.GetCampaign().GetCampaign()
	if sc.GetIssuedCount() != 4 || sc.GetTotalIssueLimit() != 10 || sc.GetStatus() != pb.CampaignStatus_CAMPAIGN_STATUS_ACTIVE || m.GetCampaign().GetIssuerStoreId() != idfixture.Store(11).String() {
		t.Fatalf("活動 = %+v", m.GetCampaign())
	}
	if !slices.Equal(m.GetDesignatedBuyerIds(), []string{idfixture.Buyer(9).String(), idfixture.Buyer(10).String()}) || m.GetAvailableCount() != 1 || m.GetLockedCount() != 2 || m.GetRedeemedCount() != 3 || m.GetVoidedCount() != 4 {
		t.Fatalf("名單與券數 = %+v", m)
	}
	if _, err := r.client.GetCampaign(context.Background(), connect.NewRequest(&adminpb.GetCampaignRequest{CampaignId: "x"})); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("格式錯誤的 ID：%v", err)
	}
}

func TestAdminListBuyerVouchersMapsEveryVoucherField(t *testing.T) {
	r := newAdminRig(t, adminPrincipal())
	locked, redeemed, voided := now.Add(time.Minute), now.Add(2*time.Minute), now.Add(3*time.Minute)
	v := coupon.Voucher{
		ID: voucherA, CampaignID: campID, BuyerID: idfixture.Buyer(9), Origin: coupon.OriginGrant, Status: coupon.VoucherLocked, OrderNos: []string{"ORD-1", "ORD-2"},
		LockedAt: &locked, RedeemedAt: &redeemed, VoidedAt: &voided, CreatedAt: now,
	}
	r.module.page = coupon.VoucherPage{Vouchers: []coupon.VoucherView{{Voucher: v, Campaign: campaign(), Expired: true}}, Next: &coupon.Cursor{At: now, ID: voucherA.UUID()}}
	locked2 := pb.VoucherStatus_VOUCHER_STATUS_LOCKED
	res, err := r.client.ListBuyerVouchers(context.Background(), connect.NewRequest(&adminpb.ListBuyerVouchersRequest{
		BuyerId: idfixture.Buyer(9).String(), PageSize: 5, Statuses: []pb.VoucherStatus{locked2, locked2, pb.VoucherStatus_VOUCHER_STATUS_AVAILABLE},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got := r.module.vouchersIn; got.BuyerID != idfixture.Buyer(9) || got.Size != 5 || got.Checkout != nil ||
		!slices.Equal(got.Statuses, []coupon.VoucherStatus{coupon.VoucherAvailable, coupon.VoucherLocked}) {
		t.Fatalf("交給模組的輸入 = %+v", got)
	}
	out := res.Msg.GetVouchers()
	if len(out) != 1 || res.Msg.GetNextPageToken() == "" {
		t.Fatalf("回應 = %+v", res.Msg)
	}
	g := out[0]
	if g.GetId() != voucherA.String() || g.GetCampaign().GetId() != campID.String() || g.GetBuyerId() != idfixture.Buyer(9).String() ||
		g.GetStatus() != pb.VoucherStatus_VOUCHER_STATUS_LOCKED || g.GetOrigin() != pb.VoucherOrigin_VOUCHER_ORIGIN_GRANT || !g.GetExpired() ||
		!slices.Equal(g.GetOrderNos(), []string{"ORD-1", "ORD-2"}) || !g.GetLockedTime().AsTime().Equal(locked) || !g.GetRedeemedTime().AsTime().Equal(redeemed) ||
		!g.GetVoidedTime().AsTime().Equal(voided) || !g.GetCreateTime().AsTime().Equal(now) {
		t.Fatalf("券 = %+v", g)
	}
	plain, err := toAdminVoucher(coupon.VoucherView{Voucher: coupon.Voucher{ID: voucherA, BuyerID: idfixture.Buyer(9), Status: coupon.VoucherAvailable, Origin: coupon.OriginClaim, CreatedAt: now}, Campaign: campaign()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(plain.OrderNos) != 0 || plain.LockedTime != nil || plain.RedeemedTime != nil || plain.VoidedTime != nil {
		t.Fatalf("沒有的欄位不該設：%+v", plain)
	}
	for name, req := range map[string]*adminpb.ListBuyerVouchersRequest{
		"買家 ID 格式錯誤":      {BuyerId: "x"},
		"狀態是 UNSPECIFIED": {BuyerId: idfixture.Buyer(9).String(), Statuses: []pb.VoucherStatus{pb.VoucherStatus_VOUCHER_STATUS_UNSPECIFIED}},
		"page_size 負數":    {BuyerId: idfixture.Buyer(9).String(), PageSize: -1},
		"token 不屬於這位買家":   {BuyerId: idfixture.Buyer(10).String(), PageToken: res.Msg.GetNextPageToken()},
	} {
		if _, err := r.client.ListBuyerVouchers(context.Background(), connect.NewRequest(req)); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s：err=%v，預期 invalid_argument", name, err)
		}
	}
}

func wireReason(err error) string {
	var ce *connect.Error
	if !errors.As(err, &ce) {
		return ""
	}
	for _, d := range ce.Details() {
		if v, e := d.Value(); e == nil {
			if info, ok := v.(*errdetails.ErrorInfo); ok {
				return info.GetReason()
			}
		}
	}
	return ""
}

func TestAdminErrorsCarryTheContractReason(t *testing.T) {
	r := newAdminRig(t, adminPrincipal())
	r.module.err = apperr.DeveloperOnly(apperr.KindFailedPrecondition, "issue limit reached")
	r.admin.reasonOf = func(error) coupon.Reason { return coupon.ReasonIssueLimitReached }
	_, err := r.client.GrantVouchers(context.Background(), connect.NewRequest(&adminpb.GrantVouchersRequest{CampaignId: campaignIDString(), BuyerIds: []string{idfixture.Buyer(9).String()}}))
	if connect.CodeOf(err) != connect.CodeFailedPrecondition || wireReason(err) != "COUPON_ISSUE_LIMIT_REACHED" {
		t.Fatalf("err=%v reason=%q，預期 failed_precondition 與 COUPON_ISSUE_LIMIT_REACHED", err, wireReason(err))
	}
	r.module.err = apperr.DeveloperOnly(apperr.KindNotFound, "not found")
	r.admin.reasonOf = func(error) coupon.Reason { return coupon.ReasonVoucherNotFound }
	_, err = r.client.VoidVoucher(context.Background(), connect.NewRequest(&adminpb.VoidVoucherRequest{VoucherId: voucherA.String(), Reason: "r"}))
	if connect.CodeOf(err) != connect.CodeNotFound || wireReason(err) != "" {
		t.Fatalf("找不到：err=%v reason=%q，預期 not_found 且不帶原因", err, wireReason(err))
	}
}

func TestAdminFieldNamesMapToRequestPaths(t *testing.T) {
	for name, c := range map[string]struct {
		msg   proto.Message
		paths rpc.FieldPaths
	}{
		"建立": {&adminpb.CreateCampaignRequest{}, adminCreatePaths},
		"結束": {&adminpb.EndCampaignRequest{}, adminEndPaths},
		"發放": {&adminpb.GrantVouchersRequest{}, adminGrantPaths},
		"作廢": {&adminpb.VoidVoucherRequest{}, adminVoidPaths},
		"配額": {&adminpb.SetSellerQuotaRequest{}, adminQuotaPaths},
		"列表": {&adminpb.ListCampaignsRequest{}, adminListPaths},
	} {
		if missing := rpc.CheckFieldPaths(c.msg.ProtoReflect().Descriptor(), c.paths); len(missing) != 0 {
			t.Errorf("%s：對應表的路徑在請求裡不存在：%v", name, missing)
		}
	}
}

func fieldViolations(t *testing.T, err error) []string {
	t.Helper()
	var ce *connect.Error
	if !errors.As(err, &ce) {
		t.Fatalf("不是 connect 錯誤：%v", err)
	}
	var out []string
	for _, d := range ce.Details() {
		v, e := d.Value()
		if e != nil {
			continue
		}
		if br, ok := v.(*errdetails.BadRequest); ok {
			for _, fv := range br.GetFieldViolations() {
				out = append(out, fv.GetField())
			}
		}
	}
	return out
}

func TestAdminMapsTheModulesExistenceErrorsToRequestPaths(t *testing.T) {
	r := newAdminRig(t, adminPrincipal())
	ctx := context.Background()

	r.module.err = apperr.DeveloperOnly(apperr.KindInvalidInput, "buyer not found").On(apperr.IndexedField("TargetBuyers", 2))
	in := adminCashInput()
	in.TargetType, in.DesignatedBuyerIds = pb.TargetType_TARGET_TYPE_DESIGNATED, []string{idfixture.Buyer(9).String(), idfixture.Buyer(10).String(), idfixture.Buyer(13).String()}
	_, err := r.client.CreateCampaign(ctx, connect.NewRequest(&adminpb.CreateCampaignRequest{Campaign: in}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument || !slices.Equal(fieldViolations(t, err), []string{"campaign.designated_buyer_ids[2]"}) {
		t.Fatalf("建立：err=%v 欄位=%v，預期 invalid_argument 指出 designated_buyer_ids[2]", err, fieldViolations(t, err))
	}

	r.module.err = apperr.DeveloperOnly(apperr.KindInvalidInput, "buyer not found").On(apperr.IndexedField("BuyerIDs", 2))
	_, err = r.client.GrantVouchers(ctx, connect.NewRequest(&adminpb.GrantVouchersRequest{CampaignId: campaignIDString(), BuyerIds: []string{idfixture.Buyer(9).String(), idfixture.Buyer(9).String(), idfixture.Buyer(12).String()}}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument || !slices.Equal(fieldViolations(t, err), []string{"buyer_ids[2]"}) {
		t.Fatalf("發放：err=%v 欄位=%v，預期 invalid_argument 指出 buyer_ids[2]", err, fieldViolations(t, err))
	}

}

func TestAdminGetCampaignKeepsStoreScopeWhenStoreCardIsMissing(t *testing.T) {
	r := newAdminRig(t, adminPrincipal())
	r.stores.cards = nil
	r.module.detail = coupon.CampaignDetail{Campaign: campaign()}
	res, err := r.client.GetCampaign(context.Background(), connect.NewRequest(&adminpb.GetCampaignRequest{CampaignId: campaignIDString()}))
	if err != nil || res.Msg.GetCampaign().GetCampaign().GetCampaign().GetStoreId() != callerStoreID.String() || res.Msg.GetCampaign().GetCampaign().GetCampaign().GetStore() != nil {
		t.Fatalf("缺少店卡時 admin 明細仍須回傳 scope ID 與活動：res=%v err=%v", res, err)
	}
}

func TestAdminGrantBoundsTheRawBuyerList(t *testing.T) {
	r := newAdminRig(t, adminPrincipal())
	ctx := context.Background()
	ids := make([]string, 0, coupon.MaxIssueRequestBuyers+1)
	for i := range coupon.MaxIssueRequestBuyers + 1 {
		ids = append(ids, idfixture.Buyer(int64(i%7+1)).String())
	}
	_, err := r.client.GrantVouchers(ctx, connect.NewRequest(&adminpb.GrantVouchersRequest{CampaignId: campaignIDString(), BuyerIds: ids}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument || !slices.Equal(fieldViolations(t, err), []string{"buyer_ids"}) || len(r.module.calls) != 0 {
		t.Fatalf("原始長度 %d 超過上限：err=%v 欄位=%v calls=%v", len(ids), err, fieldViolations(t, err), r.module.calls)
	}
	ids = ids[:coupon.MaxIssueRequestBuyers]
	if _, err := r.client.GrantVouchers(ctx, connect.NewRequest(&adminpb.GrantVouchersRequest{CampaignId: campaignIDString(), BuyerIds: ids})); err != nil {
		t.Fatalf("上限內的重複名單：%v", err)
	}
	if len(r.module.issueIn.BuyerIDs) != coupon.MaxIssueRequestBuyers {
		t.Fatalf("交給模組 %d 個，預期原樣 %d 個（去重在模組）", len(r.module.issueIn.BuyerIDs), coupon.MaxIssueRequestBuyers)
	}
	if _, err := r.client.GrantVouchers(ctx, connect.NewRequest(&adminpb.GrantVouchersRequest{CampaignId: campaignIDString()})); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("空名單：%v", err)
	}
}
