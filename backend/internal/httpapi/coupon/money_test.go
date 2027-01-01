package coupon

import (
	"context"
	"slices"
	"testing"

	"connectrpc.com/connect"
	moneypb "google.golang.org/genproto/googleapis/type/money"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/coupon/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/coupon/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func wantMoney(t *testing.T, what string, got *moneypb.Money, currency string, units int64) {
	t.Helper()
	if got == nil || got.GetCurrencyCode() != currency || got.GetUnits() != units || got.GetNanos() != 0 {
		t.Fatalf("%s = %v，預期 %s %d", what, got, currency, units)
	}
}

func TestCampaignOutputCarriesTheCampaignCurrencyOnEveryAmount(t *testing.T) {
	c := campaign()
	cash, err := toCampaign(c, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantMoney(t, "threshold_amount", cash.GetThresholdAmount(), "TWD", 200)
	wantMoney(t, "cash.amount", cash.GetCash().GetAmount(), "TWD", 50)
	c.DiscountType, c.DiscountAmount, c.DiscountPercent, c.MaxDiscountAmount = coupon.DiscountPercent, 0, 10, 80
	percent, err := toCampaign(c, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantMoney(t, "percent.max_amount", percent.GetPercent().GetMaxAmount(), "TWD", 80)
	wantMoney(t, "percent threshold_amount", percent.GetThresholdAmount(), "TWD", 200)
}

func TestCampaignOutputFailsWhenTheStoredCurrencyIsNotInTheTable(t *testing.T) {
	c := campaign()
	c.Currency = "JPY"
	if _, err := toCampaign(c, nil); err == nil {
		t.Fatal("活動幣別不在平台幣別表時輸出要失敗，不能送出沒有幣別的金額")
	}
	if _, err := toVoucher(coupon.VoucherView{Voucher: coupon.Voucher{ID: voucherA}, Campaign: c, EstimatedDiscount: 5}, nil, true); err == nil {
		t.Fatal("預估折抵的幣別不在平台幣別表時輸出要失敗")
	}
}

func TestVoucherEstimatedDiscountCarriesTheCampaignCurrency(t *testing.T) {
	v, err := toVoucher(coupon.VoucherView{Voucher: coupon.Voucher{ID: voucherA}, Campaign: campaign(), EstimatedDiscount: 50}, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	wantMoney(t, "estimated_discount", v.GetEstimatedDiscount(), "TWD", 50)
	plain, err := toVoucher(coupon.VoucherView{Voucher: coupon.Voucher{ID: voucherA}, Campaign: campaign()}, nil, false)
	if err != nil || plain.EstimatedDiscount != nil {
		t.Fatalf("沒帶 checkout 時不設 estimated_discount：%v %v", plain.GetEstimatedDiscount(), err)
	}
}

func TestSellerCreateCampaignReadsMoneyAsCurrencyAndMinorUnits(t *testing.T) {
	r := newRig(t)
	r.module.created = campaign()
	if _, err := r.app.CreateCampaign(declared(signedIn(), "CreateCampaign"), connect.NewRequest(&pb.CreateCampaignRequest{Campaign: cashInput()})); err != nil {
		t.Fatal(err)
	}
	got := r.module.createIn
	if got.Currency != "TWD" || got.DiscountAmount != 50 || got.ThresholdAmount != 200 {
		t.Fatalf("交給模組的輸入 = %+v", got)
	}
	in := cashInput()
	in.Discount = &pb.CampaignInput_Percent{Percent: &pb.PercentDiscount{Percent: 10, MaxAmount: twd(80)}}
	in.ThresholdAmount = twd(0)
	if _, err := r.app.CreateCampaign(declared(signedIn(), "CreateCampaign"), connect.NewRequest(&pb.CreateCampaignRequest{Campaign: in})); err != nil {
		t.Fatal(err)
	}
	got = r.module.createIn
	if got.Currency != "TWD" || got.MaxDiscountAmount != 80 || got.ThresholdAmount != 0 || got.DiscountType != coupon.DiscountPercent {
		t.Fatalf("百分比、無門檻的輸入 = %+v", got)
	}
}

func TestSellerCreateCampaignRejectsBadMoneyWithoutCallingTheModule(t *testing.T) {
	usd := func(units int64) *moneypb.Money { return &moneypb.Money{CurrencyCode: "USD", Units: units} }
	for name, c := range map[string]struct {
		mod    func(*pb.CampaignInput)
		fields []string
	}{
		"門檻幣別表外": {func(in *pb.CampaignInput) { in.ThresholdAmount = usd(200) }, []string{"campaign.threshold_amount"}},
		"折抵幣別表外": {func(in *pb.CampaignInput) {
			in.Discount = &pb.CampaignInput_Cash{Cash: &pb.CashDiscount{Amount: usd(50)}}
		}, []string{"campaign.cash.amount"}},
		"沒有門檻": {func(in *pb.CampaignInput) { in.ThresholdAmount = nil }, []string{"campaign.threshold_amount"}},
		"沒有折抵金額": {func(in *pb.CampaignInput) {
			in.Discount = &pb.CampaignInput_Cash{Cash: &pb.CashDiscount{}}
		}, []string{"campaign.cash.amount"}},
		"門檻小數位過細": {func(in *pb.CampaignInput) {
			in.ThresholdAmount = &moneypb.Money{CurrencyCode: "TWD", Units: 1, Nanos: 5}
		}, []string{"campaign.threshold_amount"}},
		"百分比上限幣別表外": {func(in *pb.CampaignInput) {
			in.Discount = &pb.CampaignInput_Percent{Percent: &pb.PercentDiscount{Percent: 10, MaxAmount: usd(80)}}
		}, []string{"campaign.percent.max_amount"}},
		"百分比的門檻幣別表外": {func(in *pb.CampaignInput) {
			in.Discount = &pb.CampaignInput_Percent{Percent: &pb.PercentDiscount{Percent: 10, MaxAmount: twd(80)}}
			in.ThresholdAmount = usd(200)
		}, []string{"campaign.threshold_amount"}},
	} {
		r := newRig(t)
		in := cashInput()
		c.mod(in)
		_, err := r.app.CreateCampaign(declared(signedIn(), "CreateCampaign"), connect.NewRequest(&pb.CreateCampaignRequest{Campaign: in}))
		_, fields := reasonAndFields(err)
		if codeOf(err) != connect.CodeInvalidArgument || !slices.Equal(fields, c.fields) || len(r.module.calls) != 0 {
			t.Errorf("%s：code=%v fields=%v calls=%v", name, codeOf(err), fields, r.module.calls)
		}
	}
}

func TestListMyVouchersCheckoutReadsTheOrderCurrency(t *testing.T) {
	r := newRig(t)
	co := oneStore(idfixture.Store(11).String(), twd(300))
	if _, err := r.app.ListMyVouchers(declared(signedIn(), "ListMyVouchers"), connect.NewRequest(&pb.ListMyVouchersRequest{Checkout: co})); err != nil {
		t.Fatal(err)
	}
	if in := r.module.voucherIn.Checkout; in == nil || in.OrderCurrency != "TWD" || len(in.Stores) != 1 || in.Stores[0].StoreID != idfixture.Store(11) || in.Stores[0].Amount != 300 {
		t.Fatalf("交給模組的 checkout = %+v", in)
	}
	for name, amount := range map[string]*moneypb.Money{
		"沒有金額":  nil,
		"幣別表外":  {CurrencyCode: "USD", Units: 3},
		"空幣別":   {Units: 3},
		"小數位過細": {CurrencyCode: "TWD", Units: 3, Nanos: 1},
	} {
		r := newRig(t)
		_, err := r.app.ListMyVouchers(declared(signedIn(), "ListMyVouchers"), connect.NewRequest(&pb.ListMyVouchersRequest{Checkout: oneStore(idfixture.Store(11).String(), amount)}))
		_, fields := reasonAndFields(err)
		if codeOf(err) != connect.CodeInvalidArgument || !slices.Equal(fields, []string{"checkout.stores[0].order_amount"}) || len(r.module.calls) != 0 {
			t.Errorf("%s：code=%v fields=%v calls=%v", name, codeOf(err), fields, r.module.calls)
		}
	}
}

func TestListMyVouchersPageTokenIsBoundToTheOrderCurrency(t *testing.T) {
	r := newRig(t)
	r.module.vouchers = coupon.VoucherPage{
		Vouchers: []coupon.VoucherView{{Voucher: coupon.Voucher{ID: voucherA, Status: coupon.VoucherAvailable, CreatedAt: now}, Campaign: campaign(), EstimatedDiscount: 50}},
		Next:     &coupon.Cursor{At: now, ID: voucherA},
	}
	co := oneStore(idfixture.Store(11).String(), twd(300))
	res, err := r.app.ListMyVouchers(declared(signedIn(), "ListMyVouchers"), connect.NewRequest(&pb.ListMyVouchersRequest{Checkout: co}))
	if err != nil || res.Msg.GetNextPageToken() == "" {
		t.Fatalf("err=%v token=%q", err, res.Msg.GetNextPageToken())
	}
	co.Stores[0].OrderAmount = twd(301)
	if _, err := r.app.ListMyVouchers(declared(signedIn(), "ListMyVouchers"), connect.NewRequest(&pb.ListMyVouchersRequest{Checkout: co, PageToken: res.Msg.GetNextPageToken()})); codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("換了訂單金額的 token：%v", err)
	}
}

func TestAdminCreateCampaignReadsMoneyAndAnswersWithTheCampaignCurrency(t *testing.T) {
	r := newAdminRig(t, adminPrincipal())
	r.module.created = platformCampaign()
	res, err := r.client.CreateCampaign(context.Background(), connect.NewRequest(&adminpb.CreateCampaignRequest{Campaign: adminCashInput()}))
	if err != nil {
		t.Fatal(err)
	}
	got := r.module.createIn
	if got.Currency != "TWD" || got.DiscountAmount != 50 || got.ThresholdAmount != 200 {
		t.Fatalf("交給模組的輸入 = %+v", got)
	}
	campaign := res.Msg.GetCampaign().GetCampaign().GetCampaign()
	wantMoney(t, "threshold_amount", campaign.GetThresholdAmount(), "TWD", 200)
	wantMoney(t, "cash.amount", campaign.GetCash().GetAmount(), "TWD", 50)
}

func TestAdminCreateCampaignRejectsBadMoneyWithoutCallingTheModule(t *testing.T) {
	usd := &moneypb.Money{CurrencyCode: "USD", Units: 200}
	for name, mod := range map[string]func(*adminpb.AdminCampaignInput){
		"門檻幣別表外": func(in *adminpb.AdminCampaignInput) { in.ThresholdAmount = usd },
		"折抵幣別表外": func(in *adminpb.AdminCampaignInput) {
			in.Discount = &adminpb.AdminCampaignInput_Cash{Cash: &pb.CashDiscount{Amount: usd}}
			in.ThresholdAmount = usd
		},
		"沒有門檻": func(in *adminpb.AdminCampaignInput) { in.ThresholdAmount = nil },
	} {
		r := newAdminRig(t, adminPrincipal())
		in := adminCashInput()
		mod(in)
		_, err := r.client.CreateCampaign(context.Background(), connect.NewRequest(&adminpb.CreateCampaignRequest{Campaign: in}))
		if connect.CodeOf(err) != connect.CodeInvalidArgument || len(r.module.calls) != 0 {
			t.Errorf("%s：err=%v calls=%v", name, err, r.module.calls)
		}
	}
}

func TestAdminVoucherCarriesTheCampaignCurrency(t *testing.T) {
	v, err := toAdminVoucher(coupon.VoucherView{Voucher: coupon.Voucher{ID: voucherA, BuyerID: idfixture.Buyer(9)}, Campaign: campaign()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantMoney(t, "campaign.threshold_amount", v.GetCampaign().GetThresholdAmount(), "TWD", 200)
	wantMoney(t, "campaign.cash.amount", v.GetCampaign().GetCash().GetAmount(), "TWD", 50)
}

func TestThresholdMustUseTheDiscountCurrency(t *testing.T) {
	err := requireSameCurrency("USD", "TWD")
	_, fields := reasonAndFields(err)
	if codeOf(err) != connect.CodeInvalidArgument || !slices.Equal(fields, []string{"campaign.threshold_amount"}) {
		t.Fatalf("門檻與折抵幣別不同：code=%v fields=%v", codeOf(err), fields)
	}
	if err := requireSameCurrency("TWD", "TWD"); err != nil {
		t.Fatalf("同幣別：%v", err)
	}
}
