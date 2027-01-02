package coupon

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/coupon/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/coupon/v1/couponv1connect"
	httptext "github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var (
	callerAccount = idfixture.Account(1)
	callerBuyerID = idfixture.Buyer(501)
	callerStoreID = idfixture.Store(11)
)

var (
	now      = time.Date(2026, 11, 24, 3, 0, 0, 0, time.UTC)
	campID   = ids.From[ids.CampaignID](uuid.UUID{7})
	voucherA = ids.From[ids.VoucherID](uuid.UUID{8})
)

type fakeModule struct {
	err    error
	calls  []string
	events *[]string

	voucherIn    coupon.VoucherListInput
	claimableIn  coupon.ClaimableInput
	sellerListIn coupon.SellerListInput
	createIn     coupon.CreateCampaignInput
	endIn        coupon.EndCampaignInput
	claimedBy    ids.BuyerID
	claimedWith  coupon.MemberStores
	detailStore  ids.StoreID

	vouchers  coupon.VoucherPage
	view      coupon.VoucherView
	claimable coupon.CampaignPage
	created   coupon.Campaign
	list      coupon.SellerCampaignPage
	detail    coupon.CampaignDetail
}

func (f *fakeModule) ListVouchers(_ context.Context, in coupon.VoucherListInput) (coupon.VoucherPage, error) {
	f.calls = append(f.calls, "ListVouchers")
	f.voucherIn = in
	return f.vouchers, f.err
}

func (f *fakeModule) ListClaimable(_ context.Context, in coupon.ClaimableInput) (coupon.CampaignPage, error) {
	f.calls = append(f.calls, "ListClaimable")
	f.claimableIn = in
	return f.claimable, f.err
}

func (f *fakeModule) GetVoucher(context.Context, ids.BuyerID, ids.VoucherID) (coupon.VoucherView, error) {
	f.calls = append(f.calls, "GetVoucher")
	if f.events != nil {
		*f.events = append(*f.events, "GetVoucher")
	}
	return f.view, f.err
}

func (f *fakeModule) Claim(_ context.Context, _ ids.CampaignID, buyerID ids.BuyerID, members coupon.MemberStores) (coupon.ClaimResult, error) {
	f.claimedWith = members
	f.calls = append(f.calls, "Claim")
	if f.events != nil {
		*f.events = append(*f.events, "Claim")
	}
	f.claimedBy = buyerID
	return coupon.ClaimResult{Voucher: f.view.Voucher}, f.err
}

func (f *fakeModule) CreateCampaign(_ context.Context, in coupon.CreateCampaignInput) (coupon.Campaign, error) {
	f.calls = append(f.calls, "CreateCampaign")
	if f.events != nil {
		*f.events = append(*f.events, "CreateCampaign")
	}
	f.createIn = in
	return f.created, f.err
}

func (f *fakeModule) ListSellerCampaigns(_ context.Context, in coupon.SellerListInput) (coupon.SellerCampaignPage, error) {
	f.calls = append(f.calls, "ListSellerCampaigns")
	f.sellerListIn = in
	return f.list, f.err
}

func (f *fakeModule) GetSellerCampaign(_ context.Context, storeID ids.StoreID, _ ids.CampaignID) (coupon.CampaignDetail, error) {
	f.calls = append(f.calls, "GetSellerCampaign")
	if f.events != nil {
		*f.events = append(*f.events, "GetSellerCampaign")
	}
	f.detailStore = storeID
	return f.detail, f.err
}

func (f *fakeModule) EndCampaign(_ context.Context, in coupon.EndCampaignInput) (coupon.EndCampaignResult, error) {
	f.calls = append(f.calls, "EndCampaign")
	if f.events != nil {
		*f.events = append(*f.events, "EndCampaign")
	}
	f.endIn = in
	return coupon.EndCampaignResult{Voided: 3}, f.err
}

type fakeBuyers struct {
	displays []buyer.Display
	err      error
}

func (f *fakeBuyers) CurrentBuyerID(_ context.Context, accountID ids.AccountID) (ids.BuyerID, error) {
	if accountID != callerAccount {
		return ids.BuyerID{}, apperr.DeveloperOnly(apperr.KindNotFound, "no buyer")
	}
	return callerBuyerID, nil
}

func (f *fakeBuyers) BatchDisplay(context.Context, []ids.BuyerID) ([]buyer.Display, error) {
	return f.displays, f.err
}

type fakeCustomers struct {
	customers map[ids.BuyerID]bool
	err       error
	asked     []ids.BuyerID
	calls     int
}

func (f *fakeCustomers) CustomersAmong(_ context.Context, storeID ids.StoreID, buyerIDs []ids.BuyerID) (map[ids.BuyerID]bool, error) {
	f.calls++
	f.asked = append(f.asked, buyerIDs...)
	if f.err != nil {
		return nil, f.err
	}
	out := map[ids.BuyerID]bool{}
	for _, id := range buyerIDs {
		if storeID == callerStoreID && f.customers[id] {
			out[id] = true
		}
	}
	return out, nil
}

type fakeStores struct {
	suspended  bool
	asked      []seller.Capability
	cards      []seller.StoreCard
	cardsErr   error
	cardsCalls int
	events     *[]string
}

func (f *fakeStores) ActingStore(_ context.Context, _ ids.AccountID, c seller.Capability) (seller.Store, error) {
	f.asked = append(f.asked, c)
	if f.suspended {
		return seller.Store{}, apperr.DeveloperOnly(apperr.KindPermissionDenied, "suspended").WithReason(apperr.ReasonSellerSuspended)
	}
	return seller.Store{StoreID: callerStoreID, AccountID: callerAccount}, nil
}

func (f *fakeStores) StoreCards(context.Context, []ids.StoreID) ([]seller.StoreCard, error) {
	f.cardsCalls++
	if f.events != nil {
		*f.events = append(*f.events, "StoreCards")
	}
	return f.cards, f.cardsErr
}

type fakeSpending struct {
	stores []ids.StoreID
	asked  []ids.BuyerID
}

func (f *fakeSpending) StoresWithSpending(_ context.Context, buyerID ids.BuyerID) ([]ids.StoreID, error) {
	f.asked = append(f.asked, buyerID)
	return f.stores, nil
}

type rig struct {
	app    *App
	public *Public
	module *fakeModule
	buyers *fakeBuyers
	custs  *fakeCustomers
	stores *fakeStores
	spent  *fakeSpending
}

func newRig(t *testing.T) *rig {
	t.Helper()
	im, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{module: &fakeModule{}, buyers: &fakeBuyers{}, custs: &fakeCustomers{customers: map[ids.BuyerID]bool{idfixture.Buyer(9): true, idfixture.Buyer(10): true}}, stores: &fakeStores{cards: []seller.StoreCard{{StoreID: callerStoreID, Status: seller.CardOpen}}}, spent: &fakeSpending{stores: []ids.StoreID{idfixture.Store(11)}}}
	r.app, err = NewApp(r.module, r.caller(), r.buyers, r.custs, r.stores, r.spent, im, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	r.public, err = NewPublic(r.module, r.caller(), r.stores, r.spent, im, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *rig) caller() rpc.Caller { return rpc.NewCaller(r.buyers, r.stores) }

func (f *fakeStores) CurrentStore(context.Context, ids.AccountID) (seller.Store, error) {
	return seller.Store{}, errors.New("賣家方法要以能力取店家")
}

var testAccess = map[string]rpc.Access{
	couponv1connect.CouponAppServiceClaimCouponProcedure:               {Identities: rpc.CallerBuyer},
	couponv1connect.CouponAppServiceListMyVouchersProcedure:            {Identities: rpc.CallerBuyer},
	couponv1connect.CouponAppServiceCreateCampaignProcedure:            {Identities: rpc.CallerBuyer | rpc.CallerStore, Seller: rpc.AtResolver(seller.CapMarketing)},
	couponv1connect.CouponAppServiceListCampaignsProcedure:             {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapContentContract)},
	couponv1connect.CouponAppServiceGetCampaignProcedure:               {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapContentContract)},
	couponv1connect.CouponAppServiceEndCampaignProcedure:               {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapContentContract)},
	couponv1connect.CouponPublicServiceListClaimableCampaignsProcedure: {Identities: rpc.CallerBuyer, ViewerReadable: true},
}

func init() {
	for procedure, declared := range SellerDeclarations() {
		if access, ok := testAccess[procedure]; ok {
			access.Seller = declared
			testAccess[procedure] = access
		}
	}
}

func declared(ctx context.Context, method string) context.Context {
	procedure := "/hawkr.coupon.v1.CouponAppService/" + method
	return rpc.WithAccess(ctx, procedure, testAccess[procedure])
}

func tableAccess(ctx context.Context, procedure string) context.Context {
	return rpc.WithAccess(ctx, procedure, rpc.Access{Identities: rpc.CallerStore, Seller: SellerDeclarations()[procedure]})
}

func declaredPublic(ctx context.Context) context.Context {
	procedure := couponv1connect.CouponPublicServiceListClaimableCampaignsProcedure
	return rpc.WithAccess(ctx, procedure, testAccess[procedure])
}

func signedIn() context.Context {
	return rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: callerAccount})
}

func codeOf(err error) connect.Code {
	return connect.CodeOf(rpc.ConnectError(context.Background(), err))
}

func reasonAndFields(err error) (reason string, fields []string) {
	for _, d := range rpc.ConnectError(context.Background(), err).Details() {
		v, e := d.Value()
		if e != nil {
			continue
		}
		switch x := v.(type) {
		case *errdetails.ErrorInfo:
			reason = x.GetReason()
		case *errdetails.BadRequest:
			for _, f := range x.GetFieldViolations() {
				fields = append(fields, f.GetField())
			}
		}
	}
	return reason, fields
}

func cashInput() *pb.CampaignInput {
	return &pb.CampaignInput{
		Title: "春季券", Discount: &pb.CampaignInput_Cash{Cash: &pb.CashDiscount{Amount: twd(50)}}, ThresholdAmount: twd(200),
		TargetType: pb.TargetType_TARGET_TYPE_ALL, StartTime: timestamppb.New(now), EndTime: timestamppb.New(now.Add(24 * time.Hour)),
	}
}

func campaign() coupon.Campaign {
	store := callerStoreID
	return coupon.Campaign{
		ID: campID, Title: "春季券", DiscountType: coupon.DiscountCash, DiscountAmount: 50, ThresholdAmount: 200, Currency: "TWD", TargetType: coupon.TargetAll,
		StoreID: &store, IssuerStoreID: &store, StartAt: now, EndAt: now.Add(24 * time.Hour), Status: coupon.StatusActive, CreatedAt: now,
	}
}

func TestDeclarationsMatchTheServiceAndDriveTheCapabilityCheck(t *testing.T) {
	r := newRig(t)
	for _, p := range []string{couponv1connect.CouponAppServiceCreateCampaignProcedure, couponv1connect.CouponAppServiceEndCampaignProcedure} {
		if _, err := r.app.caller.Store(tableAccess(signedIn(), p)); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(r.stores.asked, []seller.Capability{seller.CapMarketing, seller.CapContentContract}) {
		t.Fatalf("向 seller 要的能力 = %v，預期 CAP_MARKETING 與 CAP_CONTENT_CONTRACT", r.stores.asked)
	}
	if _, err := r.app.caller.Store(declared(signedIn(), "ClaimCoupon")); err == nil {
		t.Fatal("買家方法沒有宣告能力，不能取店家")
	}
	missing := map[string]rpc.SellerAccess{}
	for k, v := range declarations {
		missing[k] = v
	}
	delete(missing, couponv1connect.CouponAppServiceGetCampaignProcedure)
	if _, err := newApp(missing, r.module, r.caller(), r.buyers, r.custs, r.stores, r.spent, r.app.images, r.app.log); err == nil {
		t.Fatal("缺宣告要不能啟動")
	}
}

func TestCreateCampaignDistinguishesNoLimitFromZero(t *testing.T) {
	r := newRig(t)
	r.module.created = campaign()
	in := cashInput()
	res, err := r.app.CreateCampaign(declared(signedIn(), "CreateCampaign"), connect.NewRequest(&pb.CreateCampaignRequest{Campaign: in}))
	if err != nil {
		t.Fatal(err)
	}
	if res.Msg.GetCampaign().GetCampaign().GetStore().GetId() != idfixture.Store(11).String() || r.stores.cardsCalls != 1 {
		t.Fatalf("建立成功後需容錯讀取展示卡片：store=%+v calls=%d", res.Msg.GetCampaign().GetCampaign().GetStore(), r.stores.cardsCalls)
	}
	if r.module.createIn.TotalLimit != 0 {
		t.Fatalf("不設上限應傳給模組 0（無上限），得到 %d", r.module.createIn.TotalLimit)
	}
	zero := int32(0)
	in.TotalIssueLimit = &zero
	r.module.calls = nil
	_, err = r.app.CreateCampaign(declared(signedIn(), "CreateCampaign"), connect.NewRequest(&pb.CreateCampaignRequest{Campaign: in}))
	_, fields := reasonAndFields(err)
	if codeOf(err) != connect.CodeInvalidArgument || !slices.Equal(fields, []string{"campaign.total_issue_limit"}) || len(r.module.calls) != 0 {
		t.Fatalf("上限 0 要擋在入口且不呼叫模組：code=%v fields=%v calls=%v", codeOf(err), fields, r.module.calls)
	}
	five := int32(5)
	in.TotalIssueLimit = &five
	if _, err := r.app.CreateCampaign(declared(signedIn(), "CreateCampaign"), connect.NewRequest(&pb.CreateCampaignRequest{Campaign: in})); err != nil || r.module.createIn.TotalLimit != 5 {
		t.Fatalf("上限 5：err=%v limit=%d", err, r.module.createIn.TotalLimit)
	}
}

func TestCreateCampaignKeepsStoreScopeWhenAdmissionCardIsMissing(t *testing.T) {
	r := newRig(t)
	r.module.created = campaign()
	r.stores.cards = nil
	var warnings int
	r.app.log = slog.New(&countLogHandler{count: &warnings})
	res, err := r.app.CreateCampaign(declared(signedIn(), "CreateCampaign"), connect.NewRequest(&pb.CreateCampaignRequest{Campaign: cashInput()}))
	if err != nil || res.Msg.GetCampaign().GetCampaign().GetStoreId() != callerStoreID.String() || res.Msg.GetCampaign().GetCampaign().GetStore() != nil {
		t.Fatalf("建立成功後缺卡不能改變結果，且須保留 store_id：res=%v err=%v", res, err)
	}
	if warnings != 1 || r.stores.cardsCalls != 1 {
		t.Fatalf("缺少展示卡片應記錄一次，仍建立活動：warnings=%d reads=%d", warnings, r.stores.cardsCalls)
	}
}

func TestCreateCampaignCardReadFailureDoesNotFailResponse(t *testing.T) {
	r := newRig(t)
	r.module.created = campaign()
	var events []string
	r.module.events = &events
	r.stores.events = &events
	r.stores.cardsErr = errors.New("seller read failed")
	var warnings int
	r.app.log = slog.New(&countLogHandler{count: &warnings})
	res, err := r.app.CreateCampaign(declared(signedIn(), "CreateCampaign"), connect.NewRequest(&pb.CreateCampaignRequest{Campaign: cashInput()}))
	if err != nil || res.Msg.GetCampaign().GetCampaign().GetStoreId() != callerStoreID.String() || res.Msg.GetCampaign().GetCampaign().GetStore() != nil {
		t.Fatalf("名片讀取失敗仍須建立並保留店家範圍：res=%v err=%v", res, err)
	}
	if warnings != 1 || r.stores.cardsCalls != 1 || !slices.Equal(events, []string{"CreateCampaign", "StoreCards"}) {
		t.Fatalf("模組寫入成功後容錯讀卡：warnings=%d reads=%d events=%v", warnings, r.stores.cardsCalls, events)
	}
}

func TestClaimCouponReadsStoreCardAfterWrite(t *testing.T) {
	r := newRig(t)
	r.module.view.Campaign = campaign()
	var events []string
	r.module.events = &events
	r.stores.events = &events
	res, err := r.app.ClaimCoupon(declared(signedIn(), "ClaimCoupon"), connect.NewRequest(&pb.ClaimCouponRequest{CampaignId: campID.String()}))
	if err != nil {
		t.Fatal(err)
	}
	if res.Msg.GetVoucher().GetCampaign().GetStore().GetId() != idfixture.Store(11).String() || r.stores.cardsCalls != 1 || !slices.Equal(events, []string{"Claim", "GetVoucher", "StoreCards"}) {
		t.Fatalf("領券後讀取展示卡片：store=%+v calls=%v", res.Msg.GetVoucher().GetCampaign().GetStore(), events)
	}
}

func TestClaimCouponKeepsStoreScopeWhenAdmissionCardIsMissing(t *testing.T) {
	r := newRig(t)
	r.module.view.Campaign = campaign()
	r.stores.cards = nil
	var warnings int
	r.app.log = slog.New(&countLogHandler{count: &warnings})
	res, err := r.app.ClaimCoupon(declared(signedIn(), "ClaimCoupon"), connect.NewRequest(&pb.ClaimCouponRequest{CampaignId: campID.String()}))
	if err != nil || res.Msg.GetVoucher().GetCampaign().GetStoreId() != callerStoreID.String() || res.Msg.GetVoucher().GetCampaign().GetStore() != nil {
		t.Fatalf("領券成功後缺卡不能改變結果，且須保留 store_id：res=%v err=%v", res, err)
	}
	if warnings != 1 || r.stores.cardsCalls != 1 {
		t.Fatalf("缺少展示卡片應記錄一次，仍完成領券：warnings=%d reads=%d", warnings, r.stores.cardsCalls)
	}
}

func TestSellerCampaignWireKeepsNoLimitUnset(t *testing.T) {
	c := campaign()
	got, err := toSellerCampaign(c, false, nil)
	if err != nil || got.TotalIssueLimit != nil {
		t.Fatalf("無上限的活動 total_issue_limit 應不設，得到 %d（%v）", got.GetTotalIssueLimit(), err)
	}
	limit := int32(1)
	c.TotalLimit = &limit
	got, err = toSellerCampaign(c, false, nil)
	if err != nil || got.TotalIssueLimit == nil || got.GetTotalIssueLimit() != 1 {
		t.Fatalf("上限 1 的活動 total_issue_limit = %v（%v）", got.TotalIssueLimit, err)
	}
}

func TestSuspendedSellerIsRejectedBeforeAnyModuleCall(t *testing.T) {
	r := newRig(t)
	r.stores.suspended = true
	_, err := r.app.CreateCampaign(declared(signedIn(), "CreateCampaign"), connect.NewRequest(&pb.CreateCampaignRequest{Campaign: cashInput()}))
	reason, _ := reasonAndFields(err)
	if codeOf(err) != connect.CodePermissionDenied || reason != "SELLER_SUSPENDED" || len(r.module.calls) != 0 {
		t.Fatalf("停權：code=%v reason=%q calls=%v", codeOf(err), reason, r.module.calls)
	}
}

func TestCreateCampaignRejectsSelfDesignation(t *testing.T) {
	r := newRig(t)
	in := cashInput()
	in.TargetType = pb.TargetType_TARGET_TYPE_DESIGNATED
	in.DesignatedBuyerIds = []string{idfixture.Buyer(9).String(), idfixture.Buyer(501).String()}
	_, err := r.app.CreateCampaign(declared(signedIn(), "CreateCampaign"), connect.NewRequest(&pb.CreateCampaignRequest{Campaign: in}))
	_, fields := reasonAndFields(err)
	if codeOf(err) != connect.CodeInvalidArgument || !slices.Equal(fields, []string{"campaign.designated_buyer_ids"}) || len(r.module.calls) != 0 {
		t.Fatalf("自己指定自己：code=%v fields=%v calls=%v", codeOf(err), fields, r.module.calls)
	}
	in.DesignatedBuyerIds = []string{idfixture.Buyer(9).String(), "x"}
	if _, err := r.app.CreateCampaign(declared(signedIn(), "CreateCampaign"), connect.NewRequest(&pb.CreateCampaignRequest{Campaign: in})); codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("買家 ID 格式錯誤：%v", err)
	}
}

func TestEndCampaignIsScopedToTheActingStore(t *testing.T) {
	r := newRig(t)
	r.module.detail = coupon.CampaignDetail{SellerCampaign: coupon.SellerCampaign{Campaign: campaign()}}
	res, err := r.app.EndCampaign(declared(signedIn(), "EndCampaign"), connect.NewRequest(&pb.EndCampaignRequest{CampaignId: campID.String()}))
	if err != nil || r.module.endIn.StoreID != callerStoreID || r.module.endIn.CampaignID != campID || res.Msg.GetVoidedVouchers() != 3 {
		t.Fatalf("err=%v in=%+v voided=%d", err, r.module.endIn, res.Msg.GetVoidedVouchers())
	}
	if !slices.Equal(r.stores.asked, []seller.Capability{seller.CapContentContract}) {
		t.Fatalf("結束活動要的能力 = %v", r.stores.asked)
	}
}

func TestOptionalStoreCardFailureDoesNotBlockRequestButBuyerDisplayFailureDoes(t *testing.T) {
	r := newRig(t)
	r.module.vouchers = coupon.VoucherPage{Vouchers: []coupon.VoucherView{{Voucher: coupon.Voucher{ID: voucherA, CreatedAt: now}, Campaign: campaign()}}}
	r.stores.cardsErr = errors.New("seller down")
	res, err := r.app.ListMyVouchers(declared(signedIn(), "ListMyVouchers"), connect.NewRequest(&pb.ListMyVouchersRequest{}))
	if err != nil || len(res.Msg.GetVouchers()) != 1 || res.Msg.GetVouchers()[0].GetCampaign().GetStoreId() != callerStoreID.String() || res.Msg.GetVouchers()[0].GetCampaign().GetStore() != nil {
		t.Fatalf("店家卡片讀取失敗只省略卡片：res=%v err=%v", res, err)
	}
	r.stores.cardsErr = nil
	r.module.detail = coupon.CampaignDetail{SellerCampaign: coupon.SellerCampaign{Campaign: campaign()}, TargetBuyers: []ids.BuyerID{idfixture.Buyer(9)}}
	r.buyers.err = errors.New("buyer down")
	if _, err := r.app.GetCampaign(declared(signedIn(), "GetCampaign"), connect.NewRequest(&pb.GetCampaignRequest{CampaignId: campID.String()})); codeOf(err) != connect.CodeUnavailable {
		t.Fatalf("買家顯示資料讀取失敗應整個請求失敗（unavailable，與店家卡片同一種分類），得到 %v", err)
	}
}

func TestDesignatedBuyersDeletedAreOmittedAndMissingFailsTheRequest(t *testing.T) {
	r := newRig(t)
	name := "小明"
	r.module.detail = coupon.CampaignDetail{SellerCampaign: coupon.SellerCampaign{Campaign: campaign()}, TargetBuyers: []ids.BuyerID{idfixture.Buyer(9), idfixture.Buyer(10)}}
	r.buyers.displays = []buyer.Display{{BuyerID: idfixture.Buyer(9), DisplayName: &name}, {BuyerID: idfixture.Buyer(10), Deleted: true}}
	res, err := r.app.GetCampaign(declared(signedIn(), "GetCampaign"), connect.NewRequest(&pb.GetCampaignRequest{CampaignId: campID.String()}))
	if err != nil || len(res.Msg.GetDesignatedBuyers()) != 1 {
		t.Fatalf("已刪除的買家不在名單上：err=%v %v", err, res.Msg.GetDesignatedBuyers())
	}
	if b := res.Msg.GetDesignatedBuyers()[0]; b.GetBuyerId() != idfixture.Buyer(9).String() || b.GetName() != "小明" {
		t.Fatalf("名單 = %v，預期只剩 9 小明", b)
	}
	r.buyers.displays = []buyer.Display{{BuyerID: idfixture.Buyer(9), DisplayName: &name}}
	_, err = r.app.GetCampaign(declared(signedIn(), "GetCampaign"), connect.NewRequest(&pb.GetCampaignRequest{CampaignId: campID.String()}))
	if err == nil || codeOf(err) != connect.CodeInternal {
		t.Fatalf("buyer 沒有回名單裡的買家要整個請求失敗（internal）：%v", err)
	}
}

func TestSellerCampaignExpiredComesFromTheModule(t *testing.T) {
	r := newRig(t)
	r.module.list = coupon.SellerCampaignPage{Campaigns: []coupon.SellerCampaign{{Campaign: campaign(), Expired: true}}}
	r.module.detail = coupon.CampaignDetail{SellerCampaign: coupon.SellerCampaign{Campaign: campaign(), Expired: true}}
	list, err := r.app.ListCampaigns(declared(signedIn(), "ListCampaigns"), connect.NewRequest(&pb.ListCampaignsRequest{}))
	if err != nil || !list.Msg.GetCampaigns()[0].GetExpired() {
		t.Fatalf("列表：err=%v %v", err, list.Msg.GetCampaigns())
	}
	got, err := r.app.GetCampaign(declared(signedIn(), "GetCampaign"), connect.NewRequest(&pb.GetCampaignRequest{CampaignId: campID.String()}))
	if err != nil || !got.Msg.GetCampaign().GetExpired() {
		t.Fatalf("明細：err=%v %v", err, got.Msg.GetCampaign())
	}
	r.module.list = coupon.SellerCampaignPage{Campaigns: []coupon.SellerCampaign{{Campaign: campaign()}}}
	list, err = r.app.ListCampaigns(declared(signedIn(), "ListCampaigns"), connect.NewRequest(&pb.ListCampaignsRequest{}))
	if err != nil || list.Msg.GetCampaigns()[0].GetExpired() {
		t.Fatalf("模組說沒到期就不到期：err=%v %v", err, list.Msg.GetCampaigns())
	}
}

func TestCreateCampaignAcceptsMemberTargetType(t *testing.T) {
	r := newRig(t)
	r.module.created = campaign()
	in := cashInput()
	in.TargetType = pb.TargetType_TARGET_TYPE_MEMBER
	if _, err := r.app.CreateCampaign(declared(signedIn(), "CreateCampaign"), connect.NewRequest(&pb.CreateCampaignRequest{Campaign: in})); err != nil {
		t.Fatal(err)
	}
	if r.module.createIn.TargetType != coupon.TargetMember || !slices.Equal(r.module.calls, []string{"CreateCampaign"}) {
		t.Fatalf("target=%q calls=%v", r.module.createIn.TargetType, r.module.calls)
	}
}

func TestCreateCampaignPublicCardRejectionDoesNotReadCardOrWarn(t *testing.T) {
	r := newRig(t)
	r.module.err = apperr.DeveloperOnly(apperr.KindFailedPrecondition, "store not public").WithReason(apperr.ReasonCouponStoreNotPublic)
	var warnings int
	r.app.log = slog.New(&countLogHandler{count: &warnings})
	_, err := r.app.CreateCampaign(declared(signedIn(), "CreateCampaign"), connect.NewRequest(&pb.CreateCampaignRequest{Campaign: cashInput()}))
	if codeOf(err) != connect.CodeFailedPrecondition || r.stores.cardsCalls != 0 || warnings != 0 || !slices.Equal(r.module.calls, []string{"CreateCampaign"}) {
		t.Fatalf("err=%v、StoreCards calls=%d、warnings=%d、module calls=%v，遭拒的寫入不得讀卡或警告", err, r.stores.cardsCalls, warnings, r.module.calls)
	}
}

func TestCreateCampaignDesignatedListMustBeStoreCustomers(t *testing.T) {
	r := newRig(t)
	r.module.created = campaign()
	in := cashInput()
	in.TargetType = pb.TargetType_TARGET_TYPE_DESIGNATED
	in.DesignatedBuyerIds = []string{idfixture.Buyer(9).String(), idfixture.Buyer(77).String()}
	_, err := r.app.CreateCampaign(declared(signedIn(), "CreateCampaign"), connect.NewRequest(&pb.CreateCampaignRequest{Campaign: in}))
	_, fields := reasonAndFields(err)
	if codeOf(err) != connect.CodeInvalidArgument || !slices.Equal(fields, []string{"campaign.designated_buyer_ids[1]"}) || len(r.module.calls) != 0 {
		t.Fatalf("非客戶：code=%v fields=%v calls=%v", codeOf(err), fields, r.module.calls)
	}
	in.DesignatedBuyerIds = []string{idfixture.Buyer(9).String(), idfixture.Buyer(10).String()}
	if _, err := r.app.CreateCampaign(declared(signedIn(), "CreateCampaign"), connect.NewRequest(&pb.CreateCampaignRequest{Campaign: in})); err != nil || !slices.Equal(r.module.createIn.TargetBuyers, []ids.BuyerID{idfixture.Buyer(9), idfixture.Buyer(10)}) {
		t.Fatalf("全是客戶：err=%v in=%+v", err, r.module.createIn)
	}
	r.module.calls = nil
	r.custs.err = errors.New("crm down")
	if _, err := r.app.CreateCampaign(declared(signedIn(), "CreateCampaign"), connect.NewRequest(&pb.CreateCampaignRequest{Campaign: in})); err == nil || codeOf(err) == connect.CodeInvalidArgument || len(r.module.calls) != 0 {
		t.Fatalf("crm 讀取失敗要整個請求失敗（不是 invalid_argument）：%v calls=%v", err, r.module.calls)
	}
}

func TestCreateCampaignDesignatedListAboveTheCapMakesNoCalls(t *testing.T) {
	r := newRig(t)
	in := cashInput()
	in.TargetType = pb.TargetType_TARGET_TYPE_DESIGNATED
	for i := 0; i <= coupon.MaxTargetBuyers; i++ {
		in.DesignatedBuyerIds = append(in.DesignatedBuyerIds, idfixture.Buyer(int64(1000+i)).String())
	}
	_, err := r.app.CreateCampaign(declared(signedIn(), "CreateCampaign"), connect.NewRequest(&pb.CreateCampaignRequest{Campaign: in}))
	_, fields := reasonAndFields(err)
	if codeOf(err) != connect.CodeInvalidArgument || !slices.Equal(fields, []string{"campaign.designated_buyer_ids"}) || r.custs.calls != 0 || len(r.custs.asked) != 0 || len(r.module.calls) != 0 {
		t.Fatalf("超過上限：code=%v fields=%v crm=%d module=%v", codeOf(err), fields, r.custs.calls, r.module.calls)
	}
	in.DesignatedBuyerIds = in.DesignatedBuyerIds[:coupon.MaxTargetBuyers]
	_, _ = r.app.CreateCampaign(declared(signedIn(), "CreateCampaign"), connect.NewRequest(&pb.CreateCampaignRequest{Campaign: in}))
	if r.custs.calls != 1 {
		t.Fatalf("上限內的名單要一次 crm 查詢，實際 %d 次", r.custs.calls)
	}
}

func TestListMyVouchersRejectsOrderAmountAboveTheMaximum(t *testing.T) {
	for name, wallet := range map[string]coupon.VoucherPage{
		"empty wallet": {},
		"has vouchers": {Vouchers: []coupon.VoucherView{{Voucher: coupon.Voucher{ID: voucherA, CreatedAt: now}, Campaign: campaign()}}},
	} {
		r := newRig(t)
		r.module.vouchers = wallet
		co := oneStore(idfixture.Store(11).String(), twd(coupon.MaxOrderAmount+1))
		_, err := r.app.ListMyVouchers(declared(signedIn(), "ListMyVouchers"), connect.NewRequest(&pb.ListMyVouchersRequest{Checkout: co}))
		_, fields := reasonAndFields(err)
		if codeOf(err) != connect.CodeInvalidArgument || !slices.Equal(fields, []string{"checkout.stores[0].order_amount"}) || len(r.module.calls) != 0 {
			t.Errorf("%s：code=%v fields=%v calls=%v", name, codeOf(err), fields, r.module.calls)
		}
		co.Stores[0].OrderAmount = twd(coupon.MaxOrderAmount)
		if _, err := r.app.ListMyVouchers(declared(signedIn(), "ListMyVouchers"), connect.NewRequest(&pb.ListMyVouchersRequest{Checkout: co})); err != nil {
			t.Errorf("%s：上限本身要接受：%v", name, err)
		}
	}
}

func TestSellerReadsDeclareTheContractionCapability(t *testing.T) {
	r := newRig(t)
	for _, p := range []string{couponv1connect.CouponAppServiceListCampaignsProcedure, couponv1connect.CouponAppServiceGetCampaignProcedure, couponv1connect.CouponAppServiceEndCampaignProcedure} {
		if _, err := r.app.caller.Store(tableAccess(signedIn(), p)); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(r.stores.asked, []seller.Capability{seller.CapContentContract, seller.CapContentContract, seller.CapContentContract}) {
		t.Fatalf("向 seller 要的能力 = %v，預期三個都是 CAP_CONTENT_CONTRACT", r.stores.asked)
	}
}

func TestListMyVouchersValidatesStatusesAndCheckout(t *testing.T) {
	r := newRig(t)
	_, err := r.app.ListMyVouchers(declared(signedIn(), "ListMyVouchers"), connect.NewRequest(&pb.ListMyVouchersRequest{Statuses: []pb.VoucherStatus{pb.VoucherStatus_VOUCHER_STATUS_UNSPECIFIED}}))
	if codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("UNSPECIFIED 的 status：%v", err)
	}
	_, err = r.app.ListMyVouchers(declared(signedIn(), "ListMyVouchers"), connect.NewRequest(&pb.ListMyVouchersRequest{PageSize: -1}))
	if codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("負的 page_size：%v", err)
	}
	co := oneStore(idfixture.Store(11).String(), twd(300))
	_, err = r.app.ListMyVouchers(declared(signedIn(), "ListMyVouchers"), connect.NewRequest(&pb.ListMyVouchersRequest{Checkout: co, Statuses: []pb.VoucherStatus{pb.VoucherStatus_VOUCHER_STATUS_REDEEMED}}))
	if codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("checkout 加上非 AVAILABLE 的 status：%v", err)
	}
	if len(r.module.calls) != 0 {
		t.Fatalf("不合法的請求不能呼叫模組：%v", r.module.calls)
	}
	r.module.vouchers = coupon.VoucherPage{Vouchers: []coupon.VoucherView{{Voucher: coupon.Voucher{ID: voucherA, Status: coupon.VoucherAvailable, CreatedAt: now}, Campaign: campaign(), EstimatedDiscount: 50}}}
	res, err := r.app.ListMyVouchers(declared(signedIn(), "ListMyVouchers"), connect.NewRequest(&pb.ListMyVouchersRequest{Checkout: co}))
	if err != nil || r.module.voucherIn.Checkout == nil || r.module.voucherIn.Checkout.Stores[0].Amount != 300 || r.module.voucherIn.BuyerID != callerBuyerID {
		t.Fatalf("err=%v in=%+v", err, r.module.voucherIn)
	}
	if v := res.Msg.GetVouchers()[0]; v.EstimatedDiscount == nil || v.GetEstimatedDiscount().GetUnits() != 50 || v.GetEstimatedDiscount().GetCurrencyCode() != "TWD" || v.GetStatus() != pb.VoucherStatus_VOUCHER_STATUS_AVAILABLE {
		t.Fatalf("voucher = %v", v)
	}
}

func TestBuyerListsKeepStoreScopedRowsWithoutPublicCards(t *testing.T) {
	r := newRig(t)
	r.stores.cards = nil
	storeScoped := campaign()
	next := &coupon.CampaignCursor{At: now, ID: ids.From[ids.CampaignID](uuid.UUID{9})}
	r.module.claimable = coupon.CampaignPage{Campaigns: []coupon.Campaign{storeScoped}, Next: next}
	claimable, err := r.public.ListClaimableCampaigns(declaredPublic(signedIn()), connect.NewRequest(&pb.ListClaimableCampaignsRequest{PageSize: 1}))
	if err != nil {
		t.Fatal(err)
	}
	if got := claimable.Msg.GetCampaigns(); len(got) != 1 || got[0].GetStoreId() != callerStoreID.String() || got[0].GetStore() != nil || claimable.Msg.GetNextPageToken() == "" {
		t.Fatalf("可領活動應保留缺卡列並傳回下一頁 token：campaigns=%v token=%q", got, claimable.Msg.GetNextPageToken())
	}

	r.module.vouchers = coupon.VoucherPage{Vouchers: []coupon.VoucherView{{Voucher: coupon.Voucher{ID: voucherA, Status: coupon.VoucherAvailable, CreatedAt: now}, Campaign: storeScoped}}, Next: &coupon.VoucherCursor{At: now, ID: ids.From[ids.VoucherID](uuid.UUID{9})}}
	vouchers, err := r.app.ListMyVouchers(declared(signedIn(), "ListMyVouchers"), connect.NewRequest(&pb.ListMyVouchersRequest{PageSize: 1}))
	if err != nil {
		t.Fatal(err)
	}
	if got := vouchers.Msg.GetVouchers(); len(got) != 1 || got[0].GetCampaign().GetStoreId() != callerStoreID.String() || got[0].GetCampaign().GetStore() != nil || vouchers.Msg.GetNextPageToken() == "" {
		t.Fatalf("買家券應保留缺卡列並傳回下一頁 token：vouchers=%v token=%q", got, vouchers.Msg.GetNextPageToken())
	}
}

func TestBuyerListsKeepRowsWhenStoreCardReadFails(t *testing.T) {
	r := newRig(t)
	r.stores.cardsErr = errors.New("seller unavailable")
	c := campaign()
	r.module.claimable = coupon.CampaignPage{Campaigns: []coupon.Campaign{c}}
	claimable, err := r.public.ListClaimableCampaigns(declaredPublic(signedIn()), connect.NewRequest(&pb.ListClaimableCampaignsRequest{}))
	if err != nil || len(claimable.Msg.GetCampaigns()) != 1 || claimable.Msg.GetCampaigns()[0].GetStoreId() != callerStoreID.String() || claimable.Msg.GetCampaigns()[0].GetStore() != nil {
		t.Fatalf("買家可領活動不能因卡片讀取失敗丟列：res=%v err=%v", claimable, err)
	}
	r.module.vouchers = coupon.VoucherPage{Vouchers: []coupon.VoucherView{{Voucher: coupon.Voucher{ID: voucherA}, Campaign: c}}}
	vouchers, err := r.app.ListMyVouchers(declared(signedIn(), "ListMyVouchers"), connect.NewRequest(&pb.ListMyVouchersRequest{}))
	if err != nil || len(vouchers.Msg.GetVouchers()) != 1 || vouchers.Msg.GetVouchers()[0].GetCampaign().GetStoreId() != callerStoreID.String() || vouchers.Msg.GetVouchers()[0].GetCampaign().GetStore() != nil {
		t.Fatalf("買家券列表不能因卡片讀取失敗丟列：res=%v err=%v", vouchers, err)
	}
}

func TestToCampaignDoesNotInventMissingStoreCard(t *testing.T) {
	c := campaign()
	out, err := toCampaign(c, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.GetStoreId() != callerStoreID.String() || out.GetStore() != nil {
		t.Fatalf("缺少真實店家卡片時仍須回傳 store_id 並省略 store：%v", out)
	}
	name := "真實店家"
	realCard := &commonpb.StoreCard{Id: callerStoreID.String(), Name: &name}
	out, err = toCampaign(c, map[ids.StoreID]*commonpb.StoreCard{callerStoreID: realCard})
	if err != nil {
		t.Fatal(err)
	}
	if out.GetStoreId() != callerStoreID.String() || out.GetStore() == nil || out.GetStore().GetName() != name {
		t.Fatalf("限店活動應分別回傳 scope ID 與真實店卡：%v", out)
	}
}

func TestSellerCampaignReadsKeepRowsWhenStoreCardReadFails(t *testing.T) {
	r := newRig(t)
	r.stores.cardsErr = errors.New("seller unavailable")
	r.module.list = coupon.SellerCampaignPage{Campaigns: []coupon.SellerCampaign{{Campaign: campaign()}}}
	r.module.detail = coupon.CampaignDetail{Campaign: campaign()}
	var warnings int
	r.app.log = slog.New(&countLogHandler{count: &warnings})
	list, err := r.app.ListCampaigns(declared(signedIn(), "ListCampaigns"), connect.NewRequest(&pb.ListCampaignsRequest{}))
	if err != nil || len(list.Msg.GetCampaigns()) != 1 {
		t.Fatalf("賣家活動列表不能因卡片讀取失敗丟列：res=%v err=%v", list, err)
	}
	if got := list.Msg.GetCampaigns()[0].GetCampaign(); got.GetStoreId() != callerStoreID.String() || got.GetStore() != nil {
		t.Fatalf("列表列須保留 store_id 並省略卡片：%v", got)
	}
	get, err := r.app.GetCampaign(declared(signedIn(), "GetCampaign"), connect.NewRequest(&pb.GetCampaignRequest{CampaignId: campID.String()}))
	if err != nil || get.Msg.GetCampaign().GetCampaign().GetStoreId() != callerStoreID.String() || get.Msg.GetCampaign().GetCampaign().GetStore() != nil {
		t.Fatalf("賣家活動明細須保留活動並省略卡片：res=%v err=%v", get, err)
	}
	if warnings != 2 {
		t.Fatalf("每個卡片批次應記錄一次 warning，得到 %d", warnings)
	}
}

func TestSellerCampaignReadsAllowMissingOwnStoreCard(t *testing.T) {
	r := newRig(t)
	r.stores.cards = nil
	c := campaign()
	c.IssuedCount = 6
	r.module.list = coupon.SellerCampaignPage{Campaigns: []coupon.SellerCampaign{{Campaign: c}}, MaxActive: 9, CurrentActive: 2}
	r.module.detail = coupon.CampaignDetail{Campaign: campaign()}
	list, err := r.app.ListCampaigns(declared(signedIn(), "ListCampaigns"), connect.NewRequest(&pb.ListCampaignsRequest{}))
	if err != nil || len(list.Msg.GetCampaigns()) != 1 || list.Msg.GetCampaigns()[0].GetIssuedCount() != 6 || list.Msg.GetCampaigns()[0].GetCampaign().GetStoreId() != callerStoreID.String() || list.Msg.GetCampaigns()[0].GetCampaign().GetStore() != nil || list.Msg.GetMaxActiveCampaigns() != 9 || list.Msg.GetActiveCampaigns() != 2 {
		t.Fatalf("賣家活動列表應保留配額數與缺卡活動：res=%v err=%v", list, err)
	}
	get, err := r.app.GetCampaign(declared(signedIn(), "GetCampaign"), connect.NewRequest(&pb.GetCampaignRequest{CampaignId: campID.String()}))
	if err != nil || get.Msg.GetCampaign().GetCampaign().GetStoreId() != callerStoreID.String() || get.Msg.GetCampaign().GetCampaign().GetStore() != nil {
		t.Fatalf("賣家活動明細應允許缺卡：res=%v err=%v", get, err)
	}
	end, err := r.app.EndCampaign(declared(signedIn(), "EndCampaign"), connect.NewRequest(&pb.EndCampaignRequest{CampaignId: campID.String()}))
	if err != nil || end.Msg.GetCampaign().GetCampaign().GetStoreId() != callerStoreID.String() || end.Msg.GetCampaign().GetCampaign().GetStore() != nil {
		t.Fatalf("賣家結束活動應允許缺卡：res=%v err=%v", end, err)
	}
}

func TestSellerEndWritesBeforeStoreCardRead(t *testing.T) {
	r := newRig(t)
	r.stores.cardsErr = errors.New("seller unavailable")
	events := []string{}
	r.module.events, r.stores.events = &events, &events
	r.module.detail = coupon.CampaignDetail{Campaign: campaign()}
	res, err := r.app.EndCampaign(declared(signedIn(), "EndCampaign"), connect.NewRequest(&pb.EndCampaignRequest{CampaignId: campID.String()}))
	if err != nil || res == nil || res.Msg.GetCampaign().GetCampaign().GetStoreId() != callerStoreID.String() {
		t.Fatalf("卡片讀取失敗不得改變已提交的結束回應：res=%v err=%v", res, err)
	}
	if !slices.Equal(events, []string{"EndCampaign", "GetSellerCampaign", "StoreCards"}) {
		t.Fatalf("賣家結束必須先寫入再讀顯示資料：%v", events)
	}
}

type countLogHandler struct {
	count *int
}

func (h *countLogHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h *countLogHandler) Handle(context.Context, slog.Record) error {
	*h.count++
	return nil
}
func (h *countLogHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *countLogHandler) WithGroup(string) slog.Handler      { return h }

func TestPageTokenIsBoundToTheFilter(t *testing.T) {
	r := newRig(t)
	next := &coupon.CampaignCursor{At: now, ID: campID}
	r.module.claimable = coupon.CampaignPage{Campaigns: []coupon.Campaign{campaign()}, Next: next}
	first, err := r.public.ListClaimableCampaigns(declaredPublic(signedIn()), connect.NewRequest(&pb.ListClaimableCampaignsRequest{PageSize: 1}))
	if err != nil || first.Msg.GetNextPageToken() == "" {
		t.Fatalf("err=%v token=%q", err, first.Msg.GetNextPageToken())
	}
	store := idfixture.Store(11).String()
	_, err = r.public.ListClaimableCampaigns(declaredPublic(signedIn()), connect.NewRequest(&pb.ListClaimableCampaignsRequest{PageToken: first.Msg.GetNextPageToken(), StoreId: &store}))
	if codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("換了 store_id 還用舊 token 要回 invalid_argument：%v", err)
	}
	if _, err = r.public.ListClaimableCampaigns(declaredPublic(signedIn()), connect.NewRequest(&pb.ListClaimableCampaignsRequest{PageToken: first.Msg.GetNextPageToken()})); err != nil {
		t.Fatal(err)
	}
	if r.module.claimableIn.After == nil || r.module.claimableIn.After.ID != campID {
		t.Fatalf("After = %+v", r.module.claimableIn.After)
	}
}

func TestClaimFailureCarriesTheContractReason(t *testing.T) {
	cases := map[coupon.Reason]string{
		coupon.ReasonIssueLimitReached: "COUPON_ISSUE_LIMIT_REACHED",
		coupon.ReasonStoreSuspended:    "COUPON_STORE_SUSPENDED",
		coupon.ReasonNotEligible:       "COUPON_NOT_ELIGIBLE",
		coupon.ReasonVoucherNotFound:   "",
	}
	for reason, want := range cases {
		r := newRig(t)
		r.app.reasonOf = func(error) coupon.Reason { return reason }
		r.module.err = apperr.DeveloperOnly(apperr.KindFailedPrecondition, "x")
		_, err := r.app.ClaimCoupon(declared(signedIn(), "ClaimCoupon"), connect.NewRequest(&pb.ClaimCouponRequest{CampaignId: campID.String()}))
		got, _ := reasonAndFields(err)
		if codeOf(err) != connect.CodeFailedPrecondition || got != want {
			t.Errorf("%s：code=%v reason=%q，預期 %q", reason, codeOf(err), got, want)
		}
	}
	r := newRig(t)
	if _, err := r.app.ClaimCoupon(declared(signedIn(), "ClaimCoupon"), connect.NewRequest(&pb.ClaimCouponRequest{CampaignId: "nope"})); codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("campaign_id 不是 UUID：%v", err)
	}
}

func TestModuleFieldNamesMapToRequestPaths(t *testing.T) {
	desc := (&pb.CreateCampaignRequest{}).ProtoReflect().Descriptor()
	if missing := rpc.CheckFieldPaths(desc, createPaths); len(missing) != 0 {
		t.Fatalf("對應表的路徑在請求裡不存在：%v", missing)
	}
}

func TestErrorLocaleFollowsTheRequestLocale(t *testing.T) {
	r := newRig(t)
	r.module.err = nil
	failing := &localizedModule{fakeModule: r.module}
	app, err := NewApp(failing, r.caller(), r.buyers, r.custs, r.stores, r.spent, r.app.images, r.app.log)
	if err != nil {
		t.Fatal(err)
	}
	opts := connect.WithInterceptors(rpc.NewInterceptor(slog.New(slog.DiscardHandler)), rpc.NewAccessInterceptor(testAccess))
	path, h := couponv1connect.NewCouponAppServiceHandler(app, opts)
	mux := http.NewServeMux()
	mux.Handle(path, h)
	srv := httptest.NewServer(withAccount(mux))
	defer srv.Close()
	client := couponv1connect.NewCouponAppServiceClient(srv.Client(), srv.URL)
	for lang, want := range map[string]string{"en": "en", "": "zh-TW", "zh-TW": "zh-TW"} {
		req := connect.NewRequest(&pb.ClaimCouponRequest{CampaignId: campID.String()})
		if lang != "" {
			req.Header().Set("Accept-Language", lang)
		}
		_, err := client.ClaimCoupon(context.Background(), req)
		var ce *connect.Error
		if !errors.As(err, &ce) {
			t.Fatalf("%q：預期 connect 錯誤：%v", lang, err)
		}
		var locale, message string
		for _, d := range ce.Details() {
			if v, e := d.Value(); e == nil {
				if m, ok := v.(*errdetails.LocalizedMessage); ok {
					locale, message = m.GetLocale(), m.GetMessage()
				}
			}
		}
		if locale != want || (want == "en") != strings.HasPrefix(message, "EN:") {
			t.Errorf("Accept-Language %q：locale=%q message=%q，預期 locale %q", lang, locale, message, want)
		}
	}
}

type localizedModule struct{ *fakeModule }

func (m *localizedModule) Claim(ctx context.Context, _ ids.CampaignID, _ ids.BuyerID, _ coupon.MemberStores) (coupon.ClaimResult, error) {
	loc := uitext.LocaleFrom(ctx)
	text := "活動已結束"
	if loc == uitext.EN {
		text = "EN: campaign ended"
	}
	return coupon.ClaimResult{}, apperr.ForUser(apperr.KindFailedPrecondition, uitext.TestMessage(loc, text))
}

func withAccount(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(rpc.WithPrincipal(r.Context(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: callerAccount})))
	})
}

func TestGuestsAndAdminsListClaimableAsNobody(t *testing.T) {
	admin := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(1)})
	for name, ctx := range map[string]context.Context{"未登入": context.Background(), "管理員": admin} {
		r := newRig(t)
		if _, err := r.public.ListClaimableCampaigns(declaredPublic(ctx), connect.NewRequest(&pb.ListClaimableCampaignsRequest{})); err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		if !r.module.claimableIn.BuyerID.IsZero() {
			t.Fatalf("%s：BuyerID = %s，要以訪客查詢", name, r.module.claimableIn.BuyerID)
		}
	}
}

func TestClaimablePageTokenDoesNotCrossTheSignedInBoundary(t *testing.T) {
	r := newRig(t)
	r.module.claimable = coupon.CampaignPage{Campaigns: []coupon.Campaign{campaign()}, Next: &coupon.CampaignCursor{At: now, ID: campID}}
	for name, pair := range map[string][2]context.Context{"訪客到登入": {context.Background(), signedIn()}, "登入到訪客": {signedIn(), context.Background()}} {
		first, err := r.public.ListClaimableCampaigns(declaredPublic(pair[0]), connect.NewRequest(&pb.ListClaimableCampaignsRequest{PageSize: 1}))
		if err != nil || first.Msg.GetNextPageToken() == "" {
			t.Fatalf("%s：err=%v", name, err)
		}
		_, err = r.public.ListClaimableCampaigns(declaredPublic(pair[1]), connect.NewRequest(&pb.ListClaimableCampaignsRequest{PageToken: first.Msg.GetNextPageToken()}))
		if codeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("%s：舊 token 要回 invalid_argument：%v", name, err)
		}
	}
}

func TestMalformedIDsAreRejectedNotSwallowed(t *testing.T) {
	r := newRig(t)
	bad := "x"
	_, err := r.public.ListClaimableCampaigns(declaredPublic(signedIn()), connect.NewRequest(&pb.ListClaimableCampaignsRequest{StoreId: &bad}))
	_, fields := reasonAndFields(err)
	if codeOf(err) != connect.CodeInvalidArgument || !slices.Equal(fields, []string{"store_id"}) {
		t.Fatalf("store_id：code=%v fields=%v", codeOf(err), fields)
	}
	_, err = r.app.ListMyVouchers(declared(signedIn(), "ListMyVouchers"), connect.NewRequest(&pb.ListMyVouchersRequest{Checkout: oneStore(bad, twd(100))}))
	if codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("checkout.store_id：%v", err)
	}
	if len(r.module.calls) != 0 {
		t.Fatalf("不能呼叫模組：%v", r.module.calls)
	}
}

func TestCreateCampaignRefusalAnswersInEnglish(t *testing.T) {
	r := newRig(t)
	path, h := couponv1connect.NewCouponAppServiceHandler(r.app, connect.WithInterceptors(rpc.NewInterceptor(slog.New(slog.DiscardHandler)), rpc.NewAccessInterceptor(testAccess)))
	mux := http.NewServeMux()
	mux.Handle(path, h)
	srv := httptest.NewServer(withAccount(mux))
	defer srv.Close()
	in := cashInput()
	zero := int32(0)
	in.TotalIssueLimit = &zero
	req := connect.NewRequest(&pb.CreateCampaignRequest{Campaign: in})
	req.Header().Set("Accept-Language", "en")
	_, err := couponv1connect.NewCouponAppServiceClient(srv.Client(), srv.URL).CreateCampaign(context.Background(), req)
	var ce *connect.Error
	if !errors.As(err, &ce) || ce.Code() != connect.CodeInvalidArgument {
		t.Fatalf("err = %v", err)
	}
	var got []string
	for _, d := range ce.Details() {
		v, e := d.Value()
		if e != nil {
			t.Fatal(e)
		}
		if m, ok := v.(*errdetails.LocalizedMessage); ok {
			got = append(got, m.GetLocale()+"|"+m.GetMessage())
		}
	}
	want := "en|" + httptext.CouponTotalLimitMin(uitext.EN).String()
	if len(got) != 1 || got[0] != want || strings.ContainsFunc(got[0], func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		t.Fatalf("localized = %q，預期 %q", got, want)
	}
}

func TestBuyerEligibilityFactsAreReadForTheCallerAndHandedToTheModule(t *testing.T) {
	spent := func(t *testing.T, facts coupon.MemberStores) {
		t.Helper()
		if ok, err := facts.Spent(callerBuyerID, idfixture.Store(11)); err != nil || !ok {
			t.Fatalf("交給模組的事實 = %v, %v", ok, err)
		}
	}
	r := newRig(t)
	if _, err := r.app.ListMyVouchers(declared(signedIn(), "ListMyVouchers"), connect.NewRequest(&pb.ListMyVouchersRequest{})); err != nil {
		t.Fatal(err)
	}
	if _, err := r.public.ListClaimableCampaigns(declaredPublic(context.Background()), connect.NewRequest(&pb.ListClaimableCampaignsRequest{})); err != nil {
		t.Fatal(err)
	}
	if len(r.spent.asked) != 0 {
		t.Fatalf("不在結帳的券夾與訪客不需要讀消費紀錄：%v", r.spent.asked)
	}
	if _, err := r.app.ListMyVouchers(declared(signedIn(), "ListMyVouchers"), connect.NewRequest(&pb.ListMyVouchersRequest{Checkout: storesCheckout(storeAmount(idfixture.Store(11).String(), twd(300)))})); err != nil {
		t.Fatal(err)
	}
	spent(t, r.module.voucherIn.Checkout.Members)
	if _, err := r.public.ListClaimableCampaigns(declaredPublic(signedIn()), connect.NewRequest(&pb.ListClaimableCampaignsRequest{})); err != nil {
		t.Fatal(err)
	}
	spent(t, r.module.claimableIn.Members)
	r.module.view = coupon.VoucherView{Voucher: coupon.Voucher{ID: voucherA}, Campaign: campaign()}
	_, _ = r.app.ClaimCoupon(declared(signedIn(), "ClaimCoupon"), connect.NewRequest(&pb.ClaimCouponRequest{CampaignId: campID.String()}))
	spent(t, r.module.claimedWith)
	if !slices.Equal(r.spent.asked, []ids.BuyerID{callerBuyerID, callerBuyerID, callerBuyerID}) {
		t.Fatalf("查詢的買家 = %v", r.spent.asked)
	}
}
