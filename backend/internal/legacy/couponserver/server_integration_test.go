//go:build integration

package couponserver

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	pb "github.com/Will413028/hawkr/backend/internal/legacy/gen/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

var pg *testdb.Server

func requireNoKindPrefix(t *testing.T, msg string) {
	t.Helper()
	for _, k := range []string{"failed_precondition", "not_found", "invalid_input", "already_exists", "internal"} {
		if strings.Contains(msg, k+":") {
			t.Fatalf("訊息帶了分類前綴 %q：%q", k, msg)
		}
	}
}

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

var base = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

const (
	adminID = int64(7)
	storeA  = int64(501)
	buyer1  = int64(1001)
	buyer2  = int64(1002)
)

type noSpending struct{}

func (noSpending) HasStoreSpending(context.Context, int64, int64) (bool, error) { return false, nil }

type allBuyers struct{}

func (allBuyers) Existing(_ context.Context, ids []int64) ([]int64, error) { return ids, nil }

type openFacts struct {
	firstExposed bool
}

func (d openFacts) StoreFacts(_ context.Context, storeID int64) (coupon.StoreFact, error) {
	return coupon.StoreFact{StoreID: storeID, Currency: "TWD", Exists: true, FirstExposed: d.firstExposed}, nil
}

type storeCurrencies struct{ currency map[int64]string }

func (s storeCurrencies) StoreCurrency(_ context.Context, storeID int64) (string, error) {
	if c, ok := s.currency[storeID]; ok {
		return c, nil
	}
	return "TWD", nil
}

type fixture struct {
	t   *testing.T
	db  *db.DB
	m   *coupon.Module
	srv *Server
}

func setup(t *testing.T) *fixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "coupon", Dir: coupon.Migrations()}))
	m := coupon.New(coupon.Deps{DB: d, StoreFacts: openFacts{firstExposed: true}, Spending: noSpending{}, Buyers: allBuyers{}, NewID: uuid.NewV7, Now: func() time.Time { return base }})
	return &fixture{t: t, db: d, m: m, srv: New(m, storeCurrencies{}, slog.New(slog.NewTextHandler(io.Discard, nil)), rpc.ReasonSentence)}
}

func (f *fixture) campaign(threshold int64) coupon.Campaign {
	f.t.Helper()
	c, err := f.m.CreateCampaign(context.Background(), coupon.CreateCampaignInput{
		Currency:     "TWD",
		CampaignSpec: coupon.CampaignSpec{Title: "活動", DiscountType: coupon.DiscountCash, DiscountAmount: 100, ThresholdAmount: threshold, StartAt: base.Add(-time.Hour), EndAt: base.Add(24 * time.Hour)},
		TargetType:   coupon.TargetAll, Issuer: coupon.Issuer{AdminID: adminID},
	})
	if err != nil {
		f.t.Fatal(err)
	}
	if err := f.m.PublishCampaign(context.Background(), c.ID); err != nil {
		f.t.Fatal(err)
	}
	return c
}

func (f *fixture) claim(c coupon.Campaign, buyer int64) coupon.Voucher {
	f.t.Helper()
	r, err := f.m.Claim(context.Background(), c.ID, buyer)
	if err != nil {
		f.t.Fatal(err)
	}
	return r.Voucher
}

func (f *fixture) lock(v coupon.Voucher, order string) {
	f.t.Helper()
	if _, err := f.m.Lock(context.Background(), coupon.LockInput{
		VoucherID:     v.ID,
		BuyerID:       v.BuyerID,
		LockKey:       order,
		OrderCurrency: "TWD",
		Orders:        []coupon.OrderShare{{OrderNo: order, StoreID: storeA, Amount: 1000}},
	}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) status(id uuid.UUID) string {
	f.t.Helper()
	var s string
	if err := f.db.Pool().QueryRow(context.Background(), "SELECT status FROM coupon.coupon_vouchers WHERE id = $1", id).Scan(&s); err != nil {
		f.t.Fatal(err)
	}
	return s
}

func (f *fixture) count(sql string, args ...any) int64 {
	f.t.Helper()
	var n int64
	if err := f.db.Pool().QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *fixture) validate(template string, buyer int64, store, amount string) *pb.ValidateCouponResponse {
	f.t.Helper()
	r, err := f.srv.ValidateCoupon(context.Background(), connect.NewRequest(&pb.ValidateCouponRequest{TemplateId: template, BuyerId: buyer, StoreId: store, OrderAmount: amount}))
	if err != nil {
		f.t.Fatalf("ValidateCoupon：%v", err)
	}
	return r.Msg
}

func (f *fixture) reserveReq(template string, buyer int64, order, store, amount string) (*pb.ReserveCouponResponse, error) {
	f.t.Helper()
	r, err := f.srv.ReserveCoupon(context.Background(), connect.NewRequest(&pb.ReserveCouponRequest{TemplateId: template, BuyerId: buyer, OrderNo: order, StoreId: store, OrderAmount: amount}))
	if err != nil {
		return nil, err
	}
	return r.Msg, nil
}

func (f *fixture) reserve(template string, buyer int64, order, store, amount string) *pb.ReserveCouponResponse {
	f.t.Helper()
	r, err := f.reserveReq(template, buyer, order, store, amount)
	if err != nil {
		f.t.Fatalf("ReserveCoupon：%v", err)
	}
	return r
}

func (f *fixture) release(order, instance string) *pb.ReleaseCouponResponse {
	f.t.Helper()
	r, err := f.srv.ReleaseCoupon(context.Background(), connect.NewRequest(&pb.ReleaseCouponRequest{OrderNo: order, InstanceId: instance}))
	if err != nil {
		f.t.Fatalf("ReleaseCoupon：%v", err)
	}
	return r.Msg
}

func (f *fixture) consume(order, instance string) *pb.ConsumeCouponResponse {
	f.t.Helper()
	r, err := f.srv.ConsumeCoupon(context.Background(), connect.NewRequest(&pb.ConsumeCouponRequest{OrderNo: order, InstanceId: instance, BuyerId: buyer1}))
	if err != nil {
		f.t.Fatalf("ConsumeCoupon：%v", err)
	}
	return r.Msg
}

func TestValidateMapsTemplateToTheBuyersVoucher(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign(0)
	f.claim(c, buyer1)

	got := f.validate(c.ID.String(), buyer1, "501", "1000")
	if got.GetCode() != 0 || !got.GetData().GetValid() || got.GetData().GetDiscountAmount() != "100" || got.GetData().GetTemplateId() != c.ID.String() {
		t.Fatalf("領過的券要通過並折抵 100：%+v", got)
	}

	notClaimed := f.validate(c.ID.String(), buyer2, "501", "1000")
	if notClaimed.GetCode() != 7011 || notClaimed.GetData() != nil {
		t.Fatalf("沒領過要回 7011：%+v", notClaimed)
	}
	if n := f.count("SELECT count(*) FROM coupon.coupon_vouchers WHERE buyer_id = $1", buyer2); n != 0 {
		t.Fatalf("驗券不可以當場發券，買家 2 有 %d 張", n)
	}

	for name, req := range map[string][3]string{
		"template 不是 UUID": {"12345", "501", "1000"},
		"store 空":          {c.ID.String(), "", "1000"},
		"金額 0":             {c.ID.String(), "501", "0"},
	} {
		if r := f.validate(req[0], buyer1, req[1], req[2]); r.GetCode() != 400 {
			t.Fatalf("%s：code = %d，要 400", name, r.GetCode())
		}
	}
	if r := f.validate(uuid.New().String(), buyer1, "501", "1000"); r.GetCode() != 7011 {
		t.Fatalf("不存在的活動 code = %d，要 7011", r.GetCode())
	}
}

func TestReserveLocksTheBuyersVoucherForTheOrder(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign(0)
	v := f.claim(c, buyer1)

	got := f.reserve(c.ID.String(), buyer1, "ORDER-1", "501", "1000")
	if got.GetCode() != 0 || !got.GetSuccess() || got.GetInstanceId() != v.ID.String() {
		t.Fatalf("要鎖成功並回券 id：%+v", got)
	}
	if st := f.status(v.ID); st != "LOCKED" {
		t.Fatalf("券狀態 = %s，要 LOCKED", st)
	}
	if again := f.reserve(c.ID.String(), buyer1, "ORDER-1", "501", "1000"); !again.GetSuccess() || again.GetInstanceId() != v.ID.String() {
		t.Fatalf("同一筆訂單重送要冪等成功：%+v", again)
	}
	other := f.reserve(c.ID.String(), buyer1, "ORDER-2", "501", "1000")
	if other.GetSuccess() || other.GetCode() != 7008 || other.GetMessage() == "" {
		t.Fatalf("別的訂單鎖已鎖住的券要失敗並說明原因：%+v", other)
	}
	requireNoKindPrefix(t, other.GetMessage())
	if n := f.count("SELECT count(*) FROM coupon.voucher_orders WHERE order_no = 'ORDER-2' AND status IN ('LOCKED', 'REDEEMED')"); n != 0 {
		t.Fatalf("別的訂單不可以持有這張券")
	}
}

func TestReserveRechecksStoreScopeAndThreshold(t *testing.T) {
	t.Parallel()
	f := setup(t)
	scoped, err := f.m.CreateCampaign(context.Background(), coupon.CreateCampaignInput{
		Currency:     "TWD",
		CampaignSpec: coupon.CampaignSpec{Title: "店家券", DiscountType: coupon.DiscountCash, DiscountAmount: 100, ThresholdAmount: 500, StartAt: base.Add(-time.Hour), EndAt: base.Add(24 * time.Hour)},
		TargetType:   coupon.TargetAll, Issuer: coupon.Issuer{StoreID: storeA},
	})
	if err != nil {
		t.Fatal(err)
	}
	v := f.claim(scoped, buyer1)

	for name, req := range map[string][2]string{
		"店家不在範圍": {"999", "1000"},
		"低於門檻":   {"501", "499"},
	} {
		r := f.reserve(scoped.ID.String(), buyer1, "ORDER-1", req[0], req[1])
		if r.GetSuccess() || r.GetCode() != 7008 || r.GetMessage() == "" {
			t.Fatalf("%s：要失敗並說明原因：%+v", name, r)
		}
		requireNoKindPrefix(t, r.GetMessage())
		if st := f.status(v.ID); st != "AVAILABLE" {
			t.Fatalf("%s：券狀態 = %s，要維持 AVAILABLE", name, st)
		}
	}
	if r := f.reserve(scoped.ID.String(), buyer1, "ORDER-1", "501", "500"); !r.GetSuccess() {
		t.Fatalf("剛好達門檻、店家在範圍要成功：%+v", r)
	}
}

func TestReserveNotClaimedIsTheSameAsValidate(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign(0)
	f.claim(c, buyer1)

	r := f.reserve(c.ID.String(), buyer2, "ORDER-1", "501", "1000")
	v := f.validate(c.ID.String(), buyer2, "501", "1000")
	if r.GetSuccess() || r.GetCode() != 7011 || r.GetCode() != v.GetCode() || r.GetMessage() != v.GetMessage() {
		t.Fatalf("沒領過要與 Validate 同碼同訊息（7011）：reserve=%+v validate=%+v", r, v)
	}
	if n := f.count("SELECT count(*) FROM coupon.coupon_vouchers WHERE buyer_id = $1", buyer2); n != 0 {
		t.Fatalf("鎖券不可以當場發券，買家 2 有 %d 張", n)
	}
}

func TestReserveRejectsMissingFieldsAsInvalidArgument(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign(0)
	v := f.claim(c, buyer1)

	for name, req := range map[string][4]string{
		"template 不是 UUID": {"12345", "ORDER-1", "501", "1000"},
		"store 空":          {c.ID.String(), "ORDER-1", "", "1000"},
		"store 空白":         {c.ID.String(), "ORDER-1", "  ", "1000"},
		"store 0":          {c.ID.String(), "ORDER-1", "0", "1000"},
		"金額空":              {c.ID.String(), "ORDER-1", "501", ""},
		"金額 0":             {c.ID.String(), "ORDER-1", "501", "0"},
		"金額負":              {c.ID.String(), "ORDER-1", "501", "-5"},
		"order_no 空":       {c.ID.String(), "", "501", "1000"},
	} {
		_, err := f.reserveReq(req[0], buyer1, req[1], req[2], req[3])
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("%s：err = %v，要 InvalidArgument", name, err)
		}
	}
	if st := f.status(v.ID); st != "AVAILABLE" {
		t.Fatalf("被拒的請求不可以鎖券：%s", st)
	}
}

func TestValidateReportsUnusableVouchersAsInvalid(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign(500)
	v := f.claim(c, buyer1)

	if r := f.validate(c.ID.String(), buyer1, "501", "100"); r.GetCode() != 0 || r.GetData().GetValid() || r.GetData().GetDescription() == "" {
		t.Fatalf("低於門檻要 valid=false 並說明原因：%+v", r)
	} else {
		requireNoKindPrefix(t, r.GetData().GetDescription())
	}
	f.lock(v, "ORDER-1")
	if r := f.validate(c.ID.String(), buyer1, "501", "1000"); r.GetCode() != 0 || r.GetData().GetValid() || r.GetData().GetDescription() == "" {
		t.Fatalf("被鎖住的券要 valid=false 並說明原因：%+v", r)
	} else {
		requireNoKindPrefix(t, r.GetData().GetDescription())
	}
	if got := f.status(v.ID); got != "LOCKED" {
		t.Fatalf("驗券不可以改狀態：%s", got)
	}
}

func TestConsumeByOrderNoIsIdempotent(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign(0)
	v := f.claim(c, buyer1)
	f.lock(v, "ORDER-C")

	for range 2 {
		if r := f.consume("ORDER-C", ""); !r.GetSuccess() || r.GetCode() != 0 {
			t.Fatalf("核銷（含重送）要成功：%+v", r)
		}
	}
	if got := f.status(v.ID); got != "REDEEMED" {
		t.Fatalf("狀態 = %s，要 REDEEMED", got)
	}
	if r := f.consume("NO-SUCH-ORDER", ""); r.GetSuccess() || r.GetCode() != 7009 {
		t.Fatalf("沒有持有券的訂單要 7009：%+v", r)
	}
}

func TestReleaseByOrderNoIsIdempotentWithoutInstanceID(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign(0)
	v := f.claim(c, buyer1)
	f.lock(v, "ORDER-R")

	if r := f.release("ORDER-R", uuid.New().String()); !r.GetSuccess() || r.GetCode() != 0 {
		t.Fatalf("以 order_no 釋放（instance_id 是別的值）要成功：%+v", r)
	}
	if got := f.status(v.ID); got != "AVAILABLE" {
		t.Fatalf("釋放後狀態 = %s，要 AVAILABLE", got)
	}
	if r := f.release("ORDER-R", ""); !r.GetSuccess() {
		t.Fatalf("重送要成功：%+v", r)
	}
	f.lock(v, "ORDER-R2")
	if r := f.release("ORDER-R", ""); !r.GetSuccess() {
		t.Fatalf("舊訂單的第三次重送要成功：%+v", r)
	}
	if got := f.status(v.ID); got != "LOCKED" {
		t.Fatalf("舊訂單的重送不可以解開新訂單的鎖：%s", got)
	}
	v2 := f.claim(c, buyer2)
	f.lock(v2, "ORDER-R4")
	if r := f.release("ORDER-R4", ""); !r.GetSuccess() {
		t.Fatalf("沒有 instance_id 的釋放要成功：%+v", r)
	}
	if got := f.status(v2.ID); got != "AVAILABLE" {
		t.Fatalf("沒有 instance_id 的釋放沒有解鎖：%s", got)
	}
	if r := f.release("NEVER-LOCKED", ""); !r.GetSuccess() {
		t.Fatalf("沒有持有券的訂單要成功：%+v", r)
	}
	if r := f.release("", ""); r.GetCode() != 400 {
		t.Fatalf("空的 order_no 要 400：%+v", r)
	}
}

func (f *fixture) grant(source, buyer string) *pb.GrantSellerCompensationCouponResponse {
	f.t.Helper()
	r, err := f.srv.GrantSellerCompensationCoupon(context.Background(), connect.NewRequest(&pb.GrantSellerCompensationCouponRequest{
		StoreId: "501", BuyerId: buyer, Amount: "100", MinOrderAmount: "600", Message: "抱歉", RefCaseNo: "AS-1", SourceId: source,
	}))
	if err != nil {
		f.t.Fatalf("GrantSellerCompensationCoupon：%v", err)
	}
	return r.Msg
}

func TestCompensationDedupesBySourceID(t *testing.T) {
	t.Parallel()
	f := setup(t)

	first := f.grant("CASE-1", "1001")
	if first.GetCode() != 0 || first.GetData().GetTemplateId() == "" || first.GetData().GetAmount() != "100" || first.GetData().GetMinOrderAmount() != "600" {
		t.Fatalf("第一次：%+v", first)
	}
	again := f.grant("CASE-1", "1001")
	if again.GetCode() != 0 || again.GetData().GetTemplateId() != first.GetData().GetTemplateId() {
		t.Fatalf("重送要回同一張：%+v / %+v", first, again)
	}
	if n := f.count("SELECT count(*) FROM coupon.coupon_vouchers WHERE origin = 'COMPENSATION'"); n != 1 {
		t.Fatalf("同一個 source_id 重送後有 %d 張，要 1", n)
	}
	other := f.grant("CASE-2", "1001")
	if other.GetCode() != 0 || other.GetData().GetTemplateId() == first.GetData().GetTemplateId() {
		t.Fatalf("不同 source_id 要另發一張：%+v", other)
	}
	if n := f.count("SELECT count(*) FROM coupon.coupon_vouchers WHERE origin = 'COMPENSATION'"); n != 2 {
		t.Fatalf("兩個售後單後有 %d 張，要 2", n)
	}
	if r := f.grant("", "1001"); r.GetCode() != 400 {
		t.Fatalf("缺 source_id 要 400：%+v", r)
	}
	if r := f.grant("CASE-1", "1002"); r.GetCode() != 400 {
		t.Fatalf("同一個 source_id 給別的買家要 400：%+v", r)
	}
	if n := f.count("SELECT count(*) FROM coupon.coupon_vouchers WHERE origin = 'COMPENSATION'"); n != 2 {
		t.Fatalf("被拒的請求不可以發券：%d 張", n)
	}
}

func TestGrantCompensationMapsNeverPublicStoreToLegacyInvalidParam(t *testing.T) {
	f := setup(t)
	f.m = coupon.New(coupon.Deps{DB: f.db, StoreFacts: openFacts{}, Spending: noSpending{}, Buyers: allBuyers{}, NewID: uuid.NewV7, Now: func() time.Time { return base }})
	f.srv = New(f.m, storeCurrencies{}, slog.New(slog.NewTextHandler(io.Discard, nil)), rpc.ReasonSentence)
	r := f.grant("CASE-PRIVATE", "1001")
	if r.GetCode() != codeInvalidParam || r.GetMessage() == "" {
		t.Fatalf("未公開店家的補償券錯誤要使用 legacy invalid-param envelope：%+v", r)
	}
	if n := f.count("SELECT count(*) FROM coupon.coupon_vouchers WHERE source_id = 'CASE-PRIVATE'"); n != 0 {
		t.Fatalf("拒絕的補償券仍寫入資料庫：%d", n)
	}
}

func TestLegacyFailuresCarryTheReasonSentenceInTheRequestLocale(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		locale uitext.Locale
		want   string
	}{
		{uitext.ZhTW, "這個優惠活動目前沒有進行。"},
		{uitext.EN, "This coupon campaign is not active."},
	} {
		t.Run(string(tc.locale), func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			c := f.campaign(0)
			f.claim(c, buyer1)
			if _, err := f.db.Pool().Exec(context.Background(), "UPDATE coupon.coupon_campaigns SET status = 'ENDED', ended_at = now() WHERE id = $1", c.ID); err != nil {
				t.Fatal(err)
			}
			ctx := uitext.WithLocale(context.Background(), tc.locale)

			v, err := f.srv.ValidateCoupon(ctx, connect.NewRequest(&pb.ValidateCouponRequest{TemplateId: c.ID.String(), BuyerId: buyer1, StoreId: "501", OrderAmount: "1000"}))
			if err != nil || v.Msg.GetData().GetValid() || v.Msg.GetData().GetDescription() != tc.want {
				t.Errorf("ValidateCoupon description = %q err=%v，預期 %q", v.Msg.GetData().GetDescription(), err, tc.want)
			}
			r, err := f.srv.ReserveCoupon(ctx, connect.NewRequest(&pb.ReserveCouponRequest{TemplateId: c.ID.String(), BuyerId: buyer1, OrderNo: "ORDER-1", StoreId: "501", OrderAmount: "1000"}))
			if err != nil || r.Msg.GetSuccess() || r.Msg.GetCode() != codeReserveFailed || r.Msg.GetMessage() != tc.want {
				t.Errorf("ReserveCoupon message = %q err=%v，預期 %q", r.Msg.GetMessage(), err, tc.want)
			}
		})
	}
}

func TestLegacyGrantCompensationNeverPublicStoreCarriesTheReasonSentenceInTheRequestLocale(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		locale uitext.Locale
		want   string
	}{
		{uitext.ZhTW, "這家店還沒有公開，無法建立優惠活動。"},
		{uitext.EN, "This store is not public yet, so a coupon campaign cannot be created."},
	} {
		t.Run(string(tc.locale), func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			f.m = coupon.New(coupon.Deps{DB: f.db, StoreFacts: openFacts{}, Spending: noSpending{}, Buyers: allBuyers{}, NewID: uuid.NewV7, Now: func() time.Time { return base }})
			f.srv = New(f.m, storeCurrencies{}, slog.New(slog.NewTextHandler(io.Discard, nil)), rpc.ReasonSentence)
			r, err := f.srv.GrantSellerCompensationCoupon(uitext.WithLocale(context.Background(), tc.locale), connect.NewRequest(&pb.GrantSellerCompensationCouponRequest{
				StoreId: "501", BuyerId: "1001", Amount: "100", MinOrderAmount: "600", Message: "抱歉", RefCaseNo: "AS-1", SourceId: "CASE-LOCALE",
			}))
			if err != nil || r.Msg.GetCode() != codeInvalidParam || r.Msg.GetMessage() != tc.want {
				t.Errorf("message = %q err=%v，預期 %q", r.Msg.GetMessage(), err, tc.want)
			}
		})
	}
}

func TestValidateAndReserveUseTheOrderStoresCurrency(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign(0)
	v := f.claim(c, buyer1)

	f.srv.stores = storeCurrencies{currency: map[int64]string{storeA: "USD"}}
	validated := f.validate(c.ID.String(), buyer1, "501", "1000")
	if validated.GetCode() != 0 || validated.GetData().GetValid() || validated.GetData().GetDescription() == "" {
		t.Fatalf("店家幣別與活動不同時驗券要回不適用：%+v", validated)
	}
	reserved := f.reserve(c.ID.String(), buyer1, "ORDER-USD", "501", "1000")
	if reserved.GetCode() != codeReserveFailed || reserved.GetSuccess() {
		t.Fatalf("店家幣別與活動不同時鎖券要回 7008：%+v", reserved)
	}
	if st := f.status(v.ID); st != "AVAILABLE" {
		t.Fatalf("鎖券失敗後券狀態 = %s，要維持 AVAILABLE", st)
	}

	f.srv.stores = storeCurrencies{}
	validated = f.validate(c.ID.String(), buyer1, "501", "1000")
	if !validated.GetData().GetValid() || validated.GetData().GetDiscountAmount() != "100" {
		t.Fatalf("店家幣別與活動相同時要通過：%+v", validated)
	}
	if r := f.reserve(c.ID.String(), buyer1, "ORDER-TWD", "501", "1000"); !r.GetSuccess() || f.status(v.ID) != "LOCKED" {
		t.Fatalf("店家幣別與活動相同時要鎖券：%+v", r)
	}
}
