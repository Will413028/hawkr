//go:build integration

package coupon_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
)

func TestConcurrentClaimNeverOverIssues(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign(func(in *coupon.CreateCampaignInput) { in.TotalLimit = 5 })
	errs := parallel(20, func(i int) error {
		_, err := f.m.Claim(context.Background(), c.ID, 2000+int64(i))
		return err
	})
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
			continue
		}
		wantReason(t, err, coupon.ReasonIssueLimitReached)
	}
	if ok != 5 {
		t.Fatalf("成功 %d 張，要 5", ok)
	}
	if got := f.issued(c.ID); got != 5 {
		t.Fatalf("issued_count = %d，要 5", got)
	}
	if got := f.scalar("SELECT count(*) FROM coupon.coupon_vouchers WHERE campaign_id = $1", c.ID); got != 5 {
		t.Fatalf("券 %d 張，要 5", got)
	}
}

func TestClaimIsIdempotent(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign(func(in *coupon.CreateCampaignInput) { in.TotalLimit = 3 })
	first, err := f.m.Claim(context.Background(), c.ID, buyer1)
	if err != nil || !first.Created {
		t.Fatalf("第一次領券 = %+v, %v", first, err)
	}
	again, err := f.m.Claim(context.Background(), c.ID, buyer1)
	if err != nil || again.Created || again.Voucher.ID != first.Voucher.ID {
		t.Fatalf("重送 = %+v, %v", again, err)
	}
	for _, err := range parallel(8, func(int) error { _, err := f.m.Claim(context.Background(), c.ID, buyer2); return err }) {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := f.issued(c.ID); got != 2 {
		t.Fatalf("issued_count = %d，要 2（每位買家一張）", got)
	}
}

func TestClaimChecksTargetEligibility(t *testing.T) {
	t.Parallel()
	f := setup(t)

	all := f.campaign()
	f.claim(all, buyer1)
	f.claim(all, buyer2)

	member := f.sellerCampaign(storeA, func(in *coupon.CreateCampaignInput) { in.TargetType = coupon.TargetMember })
	_, err := f.m.Claim(context.Background(), member.ID, buyer1)
	wantReason(t, err, coupon.ReasonNotEligible)
	f.member(buyer1, storeB)
	_, err = f.m.Claim(context.Background(), member.ID, buyer1)
	wantReason(t, err, coupon.ReasonNotEligible)
	f.member(buyer2, storeA)
	_, err = f.m.Claim(context.Background(), member.ID, buyer1)
	wantReason(t, err, coupon.ReasonNotEligible)
	f.member(buyer1, storeA)
	f.claim(member, buyer1)

	des := f.campaign(func(in *coupon.CreateCampaignInput) {
		in.TargetType, in.TargetBuyers = coupon.TargetDesignated, []int64{buyer1}
	})
	f.claim(des, buyer1)
	_, err = f.m.Claim(context.Background(), des.ID, buyer3)
	wantReason(t, err, coupon.ReasonNotEligible)
}

func TestClaimRejectsInactiveAndOutOfWindowCampaigns(t *testing.T) {
	t.Parallel()
	f := setup(t)
	draft, err := f.m.CreateCampaign(context.Background(), coupon.CreateCampaignInput{Currency: "TWD",
		CampaignSpec: coupon.CampaignSpec{Title: "草稿", DiscountType: coupon.DiscountCash, DiscountAmount: 50, StartAt: base, EndAt: base.Add(windowLen)},
		TargetType:   coupon.TargetAll, Issuer: coupon.Issuer{AdminID: adminID},
	})
	if err != nil || draft.Status != coupon.StatusDraft {
		t.Fatalf("admin 建立的活動要是 DRAFT：%+v, %v", draft, err)
	}
	_, err = f.m.Claim(context.Background(), draft.ID, buyer1)
	wantReason(t, err, coupon.ReasonCampaignNotActive)

	c := f.campaign()
	f.advance(2 * windowLen)
	_, err = f.m.Claim(context.Background(), c.ID, buyer1)
	wantReason(t, err, coupon.ReasonOutsideWindow)

	_, err = f.m.Claim(context.Background(), draft.ID, 0)
	if err == nil {
		t.Fatal("買家 0 要被擋下")
	}
}

func TestConcurrentLockSucceedsOnce(t *testing.T) {
	t.Parallel()
	f := setup(t)
	v := f.claim(f.campaign(), buyer1)
	var winner atomic.Value
	errs := parallel(10, func(i int) error {
		order := fmt.Sprintf("O-%d", i)
		_, err := f.lock(v, order)
		if err == nil {
			winner.Store(order)
		}
		return err
	})
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
			continue
		}
		wantReason(t, err, coupon.ReasonVoucherLockedByOtherOrder)
	}
	if ok != 1 {
		t.Fatalf("成功 %d 筆，要 1", ok)
	}
	var order string
	if err := f.db.Pool().QueryRow(context.Background(), "SELECT lock_key FROM coupon.coupon_vouchers WHERE id = $1", v.ID).Scan(&order); err != nil {
		t.Fatal(err)
	}
	if order != winner.Load() {
		t.Fatalf("券由 %q 持有，成功的是 %v", order, winner.Load())
	}
}

func TestLockIsIdempotentForTheSameOrder(t *testing.T) {
	t.Parallel()
	f := setup(t)
	v := f.claim(f.campaign(), buyer1)
	first := f.mustLock(v, "O1")
	if first.Replayed || first.Discount != 100 || first.Voucher.Status != coupon.VoucherLocked || first.Voucher.LockKey != "O1" || !slices.Equal(first.Voucher.OrderNos, []string{"O1"}) {
		t.Fatalf("第一次鎖 = %+v", first)
	}
	for _, err := range parallel(6, func(int) error { _, err := f.lock(v, "O1"); return err }) {
		if err != nil {
			t.Fatalf("同一筆訂單重送要冪等成功：%v", err)
		}
	}
	again := f.mustLock(v, "O1")
	if !again.Replayed {
		t.Fatalf("重送要標記 Replayed：%+v", again)
	}
	if got := f.scalar("SELECT count(*) FROM coupon.coupon_redemption_logs WHERE voucher_id = $1 AND action = 'LOCK'", v.ID); got != 1 {
		t.Fatalf("LOCK 稽核 %d 筆，要 1", got)
	}
	_, err := f.lock(v, "O2")
	wantReason(t, err, coupon.ReasonVoucherLockedByOtherOrder)
}

func TestLockRejectsSecondVoucherForTheSameOrderAndForeignVouchers(t *testing.T) {
	t.Parallel()
	f := setup(t)
	a, b := f.claim(f.campaign(), buyer1), f.claim(f.campaign(), buyer1)
	f.mustLock(a, "O1")
	_, err := f.lock(b, "O1")
	wantReason(t, err, coupon.ReasonOrderHoldsAnotherVoucher)

	in := f.lockInput(b, "O9")
	in.BuyerID = buyer2
	_, err = f.m.Lock(context.Background(), in)
	wantReason(t, err, coupon.ReasonVoucherNotFound)
}

func TestLockRechecksEligibility(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign(func(in *coupon.CreateCampaignInput) {
		in.TargetType, in.TargetBuyers = coupon.TargetDesignated, []int64{buyer1}
	})
	v := f.claim(c, buyer1)
	if _, err := f.m.Quote(context.Background(), f.lockInput(v, "O1")); err != nil {
		t.Fatalf("名單內的買家驗券要通過：%v", err)
	}
	if err := f.exec("DELETE FROM coupon.coupon_target_accounts WHERE campaign_id = $1 AND buyer_id = $2", c.ID, buyer1); err != nil {
		t.Fatal(err)
	}
	_, err := f.m.Quote(context.Background(), f.lockInput(v, "O1"))
	wantReason(t, err, coupon.ReasonNotEligible)
	_, err = f.lock(v, "O1")
	wantReason(t, err, coupon.ReasonNotEligible)
	if got := f.voucherStatus(v.ID); got != "AVAILABLE" {
		t.Fatalf("被擋下的券狀態 = %s，要維持 AVAILABLE", got)
	}
}

func TestLockChecksWindowScopeThresholdAndComputesDiscount(t *testing.T) {
	t.Parallel()
	f := setup(t)
	cash := f.sellerCampaign(storeA, func(in *coupon.CreateCampaignInput) {
		in.ThresholdAmount, in.DiscountAmount = 300, 200
	})
	v := f.claim(cash, buyer1)

	in := f.lockInput(v, "O1")
	in.Orders[0].StoreID = storeB
	_, err := f.m.Lock(context.Background(), in)
	wantReason(t, err, coupon.ReasonNotApplicableToStore)
	in = f.lockInput(v, "O1")
	in.Orders[0].Amount = 299
	_, err = f.m.Lock(context.Background(), in)
	wantReason(t, err, coupon.ReasonBelowThreshold)
	in.Orders[0].Amount = 0
	_, err = f.m.Lock(context.Background(), in)
	if err == nil {
		t.Fatal("訂單金額 0 要被擋下")
	}
	in.Orders[0].Amount = 300
	if r, err := f.m.Quote(context.Background(), in); err != nil || r.Discount != 200 {
		t.Fatalf("Quote = %+v, %v", r, err)
	}
	if got := f.voucherStatus(v.ID); got != "AVAILABLE" {
		t.Fatalf("Quote 不能鎖券：%s", got)
	}
	if r, err := f.m.Lock(context.Background(), in); err != nil || r.Discount != 200 {
		t.Fatalf("Lock = %+v, %v", r, err)
	}

	pct := f.campaign(func(in *coupon.CreateCampaignInput) {
		in.DiscountType, in.DiscountAmount, in.DiscountPercent, in.MaxDiscountAmount = coupon.DiscountPercent, 0, 20, 150
	})
	pv := f.claim(pct, buyer1)
	if r := f.mustLock(pv, "O2"); r.Discount != 150 {
		t.Fatalf("百分比折抵 = %d，1000 的 20%% 是 200，上限 150", r.Discount)
	}

	f.advance(2 * windowLen)
	late := f.campaign(func(in *coupon.CreateCampaignInput) {
		in.StartAt, in.EndAt = base.Add(-time.Hour), f.now().Add(time.Hour)
	})
	lv := f.claim(late, buyer2)
	f.advance(2 * time.Hour)
	_, err = f.lock(lv, "O3")
	wantReason(t, err, coupon.ReasonOutsideWindow)
}

func TestRedeemAndReleaseReplayAreIdempotent(t *testing.T) {
	t.Parallel()
	f := setup(t)
	v := f.claim(f.campaign(), buyer1)
	f.mustLock(v, "O1")

	r1, err := f.m.Redeem(context.Background(), "O1")
	if err != nil || r1.Replayed || r1.VoucherID != v.ID {
		t.Fatalf("第一次核銷 = %+v, %v", r1, err)
	}
	r2, err := f.m.Redeem(context.Background(), "O1")
	if err != nil || !r2.Replayed {
		t.Fatalf("重送核銷 = %+v, %v", r2, err)
	}
	if got := f.scalar("SELECT count(*) FROM coupon.coupon_redemption_logs WHERE voucher_id = $1 AND action = 'REDEEM'", v.ID); got != 1 {
		t.Fatalf("REDEEM 稽核 %d 筆，要 1", got)
	}
	_, err = f.m.Redeem(context.Background(), "NO-SUCH-ORDER")
	wantReason(t, err, coupon.ReasonNoVoucherForOrder)

	rel, err := f.m.Release(context.Background(), "O1")
	if err != nil || !rel.Released || rel.Voided {
		t.Fatalf("釋放已核銷的券 = %+v, %v", rel, err)
	}
	rel, err = f.m.Release(context.Background(), "O1")
	if err != nil || rel.Released {
		t.Fatalf("重送釋放 = %+v, %v", rel, err)
	}
	if got := f.voucherStatus(v.ID); got != "AVAILABLE" {
		t.Fatalf("釋放後狀態 = %s", got)
	}
	f.mustLock(v, "O2")
	if _, err := f.m.Release(context.Background(), "O2"); err != nil {
		t.Fatal(err)
	}
	if got := f.voucherStatus(v.ID); got != "AVAILABLE" {
		t.Fatalf("釋放鎖定中的券後狀態 = %s", got)
	}
	if _, err := f.m.Release(context.Background(), "NEVER-LOCKED"); err != nil {
		t.Fatalf("沒用券的訂單釋放要是無害的成功：%v", err)
	}
}

func TestConcurrentRedeemAndReleaseSettleOnOneOutcome(t *testing.T) {
	t.Parallel()
	f := setup(t)
	v := f.claim(f.campaign(), buyer1)
	f.mustLock(v, "O1")
	errs := parallel(8, func(i int) error {
		if i%2 == 0 {
			_, err := f.m.Redeem(context.Background(), "O1")
			return err
		}
		_, err := f.m.Release(context.Background(), "O1")
		return err
	})
	for _, err := range errs {
		if err != nil && coupon.ReasonOf(err) != coupon.ReasonNoVoucherForOrder {
			t.Fatal(err)
		}
	}
	if got := f.voucherStatus(v.ID); got != "REDEEMED" && got != "AVAILABLE" {
		t.Fatalf("最終狀態 = %s", got)
	}
}

func TestWritesJoinTheCallersTransaction(t *testing.T) {
	t.Parallel()
	f := setup(t)
	v := f.claim(f.campaign(), buyer1)
	rollback := errors.New("回滾")
	err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		if _, err := f.m.Lock(ctx, f.lockInput(v, "O1")); err != nil {
			return err
		}
		if _, err := f.m.Redeem(ctx, "O1"); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("err = %v", err)
	}
	if got := f.voucherStatus(v.ID); got != "AVAILABLE" {
		t.Fatalf("外層 rollback 之後狀態 = %s，要 AVAILABLE", got)
	}
	if err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		if _, err := f.m.Lock(ctx, f.lockInput(v, "O1")); err != nil {
			return err
		}
		_, err := f.m.Redeem(ctx, "O1")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got := f.voucherStatus(v.ID); got != "REDEEMED" {
		t.Fatalf("外層 commit 之後狀態 = %s", got)
	}
}

func TestCompensationResendCreatesOneVoucher(t *testing.T) {
	t.Parallel()
	f := setup(t)
	in := coupon.CompensationInput{
		SourceType: coupon.SourceAftersalesCase, SourceID: "AS-1", BuyerID: buyer1, StoreID: storeA,
		Amount: 100, MinOrderAmount: 500, EndAt: base.Add(30 * windowLen), Title: "售後補償券",
		Issuer: coupon.Issuer{StoreID: storeA},
	}
	var created atomic.Int32
	errs := parallel(6, func(int) error {
		r, err := f.m.IssueCompensation(context.Background(), in)
		if err == nil && r.Created {
			created.Add(1)
		}
		return err
	})
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	again, err := f.m.IssueCompensation(context.Background(), in)
	if err != nil || again.Created {
		t.Fatalf("重送 = %+v, %v", again, err)
	}
	if created.Load() != 1 {
		t.Fatalf("Created = %d 次，要 1", created.Load())
	}
	if got := f.scalar("SELECT count(*) FROM coupon.coupon_vouchers WHERE source_id = 'AS-1'"); got != 1 {
		t.Fatalf("券 %d 張，要 1", got)
	}
	if got := f.scalar("SELECT count(*) FROM coupon.coupon_campaigns WHERE source_id = 'AS-1'"); got != 1 {
		t.Fatalf("活動 %d 個，要 1", got)
	}
	if again.Voucher.Origin != coupon.OriginCompensation || again.Campaign.TargetType != coupon.TargetCompensation {
		t.Fatalf("補償券 = %+v", again)
	}

	li := f.lockInput(again.Voucher, "O1")
	li.Orders[0].Amount = 500
	if r, err := f.m.Lock(context.Background(), li); err != nil || r.Discount != 100 {
		t.Fatalf("鎖補償券 = %+v, %v", r, err)
	}

	other := in
	other.BuyerID = buyer2
	if _, err := f.m.IssueCompensation(context.Background(), other); err == nil {
		t.Fatal("同一個來源給另一位買家要被擋下")
	}
}

func TestIssueCompensationRequiresFirstExposure(t *testing.T) {
	f := setup(t)
	in := coupon.CompensationInput{
		SourceType: coupon.SourceAftersalesCase, SourceID: "AS-private-store", BuyerID: buyer1, StoreID: storeA,
		Amount: 100, MinOrderAmount: 600, EndAt: base.Add(30 * windowLen), Title: "售後補償券", Issuer: coupon.Issuer{StoreID: storeA},
	}
	f.dir.firstExposed[storeA] = true
	_, err := f.m.IssueCompensation(context.Background(), in)
	wantReason(t, err, coupon.ReasonStoreNotPublic)
	if n := f.scalar("SELECT count(*) FROM coupon.coupon_vouchers WHERE source_id = $1", in.SourceID); n != 0 {
		t.Fatalf("拒絕的補償券仍寫入資料庫：%d", n)
	}
	f.dir.firstExposed[storeA] = false
	res, err := f.m.IssueCompensation(context.Background(), in)
	if err != nil || !res.Created || res.Campaign.StoreID == nil || *res.Campaign.StoreID != storeA {
		t.Fatalf("有公開名片的店家發補償券：result=%+v err=%v", res, err)
	}
}

func TestIssueCompensationPreservesClosedStoreBehavior(t *testing.T) {
	f := setup(t)
	f.dir.closed[storeA] = true
	in := coupon.CompensationInput{
		SourceType: coupon.SourceAftersalesCase, SourceID: "AS-CLOSED-STORE", BuyerID: buyer1, StoreID: storeA,
		Amount: 100, MinOrderAmount: 600, EndAt: base.Add(30 * windowLen), Title: "售後補償券", Issuer: coupon.Issuer{StoreID: storeA},
	}
	res, err := f.m.IssueCompensation(context.Background(), in)
	if err != nil || !res.Created {
		t.Fatalf("補償路徑目前不檢查店家關閉狀態：result=%+v err=%v", res, err)
	}
}

func TestClaimRequiresFirstExposure(t *testing.T) {
	f := setup(t)
	c := f.sellerCampaign(storeA)
	f.dir.firstExposed[storeA] = true
	_, err := f.m.Claim(context.Background(), c.ID, buyer1)
	wantReason(t, err, coupon.ReasonStoreNotPublic)
	if n := f.scalar("SELECT count(*) FROM coupon.coupon_vouchers WHERE campaign_id = $1", c.ID); n != 0 {
		t.Fatalf("拒絕的領券仍建立 voucher：%d", n)
	}
	f.dir.firstExposed[storeA] = false
	r, err := f.m.Claim(context.Background(), c.ID, buyer1)
	if err != nil || !r.Created {
		t.Fatalf("有公開名片時領券要成功：result=%+v err=%v", r, err)
	}
}

func TestCompensationRules(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ok := coupon.CompensationInput{
		SourceType: coupon.SourceAftersalesCase, SourceID: "AS-2", BuyerID: buyer1, StoreID: storeA,
		Amount: 100, MinOrderAmount: 600, EndAt: base.Add(windowLen), Title: "補償", Issuer: coupon.Issuer{StoreID: storeA},
	}
	for name, mod := range map[string]func(*coupon.CompensationInput){
		"門檻不到面額 5 倍":   func(in *coupon.CompensationInput) { in.MinOrderAmount = 499 },
		"門檻與面額差不到 100": func(in *coupon.CompensationInput) { in.Amount, in.MinOrderAmount = 10, 50 },
		"賣家沒有門檻":       func(in *coupon.CompensationInput) { in.MinOrderAmount = 0 },
		"面額 0":         func(in *coupon.CompensationInput) { in.Amount = 0 },
		"店家與發行者不同":     func(in *coupon.CompensationInput) { in.StoreID = storeB },
		"沒有店家":         func(in *coupon.CompensationInput) { in.StoreID = 0 },
		"來源種類未知":       func(in *coupon.CompensationInput) { in.SourceType = "OTHER" },
		"沒有來源 id":      func(in *coupon.CompensationInput) { in.SourceID = "" },
		"已過期":          func(in *coupon.CompensationInput) { in.EndAt = base },
	} {
		in := ok
		mod(&in)
		if _, err := f.m.IssueCompensation(context.Background(), in); err == nil {
			t.Errorf("%s：要被擋下", name)
		}
	}
	if got := f.scalar("SELECT count(*) FROM coupon.coupon_campaigns"); got != 0 {
		t.Fatalf("被擋下的補償不能留下活動：%d", got)
	}
	admin := ok
	admin.SourceType, admin.SourceID, admin.MinOrderAmount, admin.Issuer = coupon.SourceAftersalesCase, "AS-ADMIN-1", 0, coupon.Issuer{AdminID: adminID}
	if _, err := f.m.IssueCompensation(context.Background(), admin); err != nil {
		t.Fatalf("admin 的補償可以沒有門檻：%v", err)
	}
}

func TestIssueIsAllOrNothing(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign(func(in *coupon.CreateCampaignInput) { in.TargetType, in.TotalLimit = coupon.TargetDesignated, 3 })
	r, err := f.m.Issue(context.Background(), coupon.IssueInput{CampaignID: c.ID, BuyerIDs: []int64{buyer1, buyer2, buyer1}, AdminID: adminID})
	if err != nil || r.Issued != 2 || r.AlreadyHeld != 0 {
		t.Fatalf("Issue = %+v, %v", r, err)
	}
	r, err = f.m.Issue(context.Background(), coupon.IssueInput{CampaignID: c.ID, BuyerIDs: []int64{buyer2}, AdminID: adminID})
	if err != nil || r.Issued != 0 || r.AlreadyHeld != 1 {
		t.Fatalf("重送 = %+v, %v", r, err)
	}
	_, err = f.m.Issue(context.Background(), coupon.IssueInput{CampaignID: c.ID, BuyerIDs: []int64{buyer3, 1004}, AdminID: adminID})
	wantReason(t, err, coupon.ReasonIssueLimitReached)
	if got := f.issued(c.ID); got != 2 {
		t.Fatalf("issued_count = %d，要 2", got)
	}
	if got := f.scalar("SELECT count(*) FROM coupon.coupon_vouchers WHERE campaign_id = $1", c.ID); got != 2 {
		t.Fatalf("券 %d 張，要 2", got)
	}
	if got := f.scalar("SELECT count(*) FROM coupon.coupon_target_accounts WHERE campaign_id = $1", c.ID); got != 2 {
		t.Fatalf("名單 %d 人，要 2（失敗的發放不能留下名單）", got)
	}
	v := f.voucherOf(c, buyer1)
	if r := f.mustLock(v, "O1"); r.Discount != 100 {
		t.Fatalf("指定發放的券要能鎖：%+v", r)
	}

	all := f.campaign()
	_, err = f.m.Issue(context.Background(), coupon.IssueInput{CampaignID: all.ID, BuyerIDs: []int64{buyer1}, AdminID: adminID})
	wantReason(t, err, coupon.ReasonNotDesignated)
}

func TestConcurrentIssueAndClaimRespectTheLimit(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign(func(in *coupon.CreateCampaignInput) { in.TargetType, in.TotalLimit = coupon.TargetDesignated, 4 })
	errs := parallel(10, func(i int) error {
		b := 3000 + int64(i)
		if i%2 == 0 {
			_, err := f.m.Issue(context.Background(), coupon.IssueInput{CampaignID: c.ID, BuyerIDs: []int64{b}, AdminID: adminID})
			return err
		}
		if _, err := f.m.Issue(context.Background(), coupon.IssueInput{CampaignID: c.ID, BuyerIDs: []int64{b - 1000}, AdminID: adminID}); err != nil {
			return err
		}
		_, err := f.m.Claim(context.Background(), c.ID, b-1000)
		return err
	})
	for _, err := range errs {
		if err != nil {
			wantReason(t, err, coupon.ReasonIssueLimitReached)
		}
	}
	if got := f.issued(c.ID); got > 4 || got != f.scalar("SELECT count(*) FROM coupon.coupon_vouchers WHERE campaign_id = $1", c.ID) {
		t.Fatalf("issued_count = %d，券數 %d", got, f.scalar("SELECT count(*) FROM coupon.coupon_vouchers WHERE campaign_id = $1", c.ID))
	}
}

func TestVoidVoucherClearsAStuckLock(t *testing.T) {
	t.Parallel()
	f := setup(t)
	v := f.claim(f.campaign(), buyer1)
	f.mustLock(v, "O1")
	if err := f.m.VoidVoucher(context.Background(), coupon.VoidVoucherInput{VoucherID: v.ID, AdminID: adminID, Reason: " 漏送釋放 "}); err != nil {
		t.Fatal(err)
	}
	if got := f.voucherStatus(v.ID); got != "VOIDED" {
		t.Fatalf("狀態 = %s", got)
	}
	_, err := f.m.Redeem(context.Background(), "O1")
	wantReason(t, err, coupon.ReasonNoVoucherForOrder)
	_, err = f.lock(v, "O2")
	wantReason(t, err, coupon.ReasonVoucherUnavailable)
	if err := f.m.VoidVoucher(context.Background(), coupon.VoidVoucherInput{VoucherID: v.ID, AdminID: adminID}); coupon.ReasonOf(err) != coupon.ReasonInvalidStatus {
		t.Fatalf("重複作廢 = %v", err)
	}
	var reason string
	if err := f.db.Pool().QueryRow(context.Background(), "SELECT reason FROM coupon.coupon_redemption_logs WHERE voucher_id = $1 AND action = 'VOID'", v.ID).Scan(&reason); err != nil || reason != "漏送釋放" {
		t.Fatalf("稽核理由 = %q, %v", reason, err)
	}

	w := f.claim(f.campaign(), buyer2)
	f.mustLock(w, "O3")
	if _, err := f.m.Redeem(context.Background(), "O3"); err != nil {
		t.Fatal(err)
	}
	if err := f.m.VoidVoucher(context.Background(), coupon.VoidVoucherInput{VoucherID: w.ID, AdminID: adminID}); coupon.ReasonOf(err) != coupon.ReasonInvalidStatus {
		t.Fatalf("作廢已核銷的券 = %v", err)
	}
}

func TestSuspendedStoreBlocksClaimAndLockButNotRedeem(t *testing.T) {
	t.Parallel()
	f := setup(t)
	seller := f.campaign(func(in *coupon.CreateCampaignInput) { in.Issuer = coupon.Issuer{StoreID: storeA} })
	platform := f.campaign()
	held := f.claim(seller, buyer3)
	locked := f.mustLock(f.claim(seller, buyer2), "O-LOCKED")

	f.stores.set(storeA, true)
	_, err := f.m.Claim(context.Background(), seller.ID, buyer1)
	wantReason(t, err, coupon.ReasonStoreSuspended)
	_, err = f.lock(held, "O1")
	wantReason(t, err, coupon.ReasonStoreSuspended)
	if got := f.voucherStatus(held.ID); got != "AVAILABLE" {
		t.Fatalf("被擋下的券狀態 = %s，要維持 AVAILABLE", got)
	}
	f.claim(platform, buyer1)

	if r, err := f.m.Redeem(context.Background(), "O-LOCKED"); err != nil || r.VoucherID != locked.Voucher.ID {
		t.Fatalf("停權期間已鎖的券要能核銷：%+v, %v", r, err)
	}

	f.stores.set(storeA, false)
	f.claim(seller, buyer1)
	f.mustLock(held, "O1")
}

func TestPendingDeletionStoreBlocksClaimAndLockUntilDeletionIsCancelled(t *testing.T) {
	t.Parallel()
	f := setup(t)
	campaign := f.campaign(func(in *coupon.CreateCampaignInput) { in.Issuer = coupon.Issuer{StoreID: storeA} })
	held := f.claim(campaign, buyer2)
	f.dir.setPendingDeletion(storeA, true)
	if _, err := f.m.Claim(context.Background(), campaign.ID, buyer1); coupon.ReasonOf(err) != coupon.ReasonStoreSuspended {
		t.Fatalf("waiting-deletion store claim = %v, want store-suspended reason", err)
	}
	if _, err := f.lock(held, "O-PENDING-DELETION"); coupon.ReasonOf(err) != coupon.ReasonStoreSuspended {
		t.Fatalf("waiting-deletion store lock = %v, want store-suspended reason", err)
	}
	if got := f.voucherStatus(held.ID); got != "AVAILABLE" {
		t.Fatalf("blocked voucher status = %s, want AVAILABLE", got)
	}
	f.dir.setPendingDeletion(storeA, false)
	f.claim(campaign, buyer1)
	f.mustLock(held, "O-PENDING-DELETION")
}

func TestConcurrentLockOfTwoVouchersForOneOrder(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign()
	v1, v2 := f.claim(c, buyer1), f.claim(c, buyer2)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	const order = "O-SAME"

	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseFirst := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseFirst()

	firstLocked := make(chan error, 1)
	firstDone := make(chan error, 1)
	go func() {
		firstDone <- f.db.InTx(ctx, func(ctx context.Context) error {
			in := f.lockInput(v1, order)
			in.LockKey = "checkout:1"
			_, err := f.m.Lock(ctx, in)
			firstLocked <- err
			if err != nil {
				return err
			}
			<-release
			return nil
		})
	}()
	select {
	case err := <-firstLocked:
		if err != nil {
			t.Fatalf("先到的鎖券：%v", err)
		}
	case <-ctx.Done():
		t.Fatal("先到的 transaction 在 30 秒內沒有鎖到券")
	}

	var secondLockErr error
	secondDone := make(chan error, 1)
	go func() {
		secondDone <- f.db.InTx(ctx, func(ctx context.Context) error {
			in := f.lockInput(v2, order)
			in.LockKey = "checkout:2"
			_, secondLockErr = f.m.Lock(ctx, in)
			_, err := f.db.Conn(ctx).Exec(ctx, "SELECT 1")
			return err
		})
	}()

	const blocked = `SELECT count(*) FROM pg_locks l JOIN pg_stat_activity a USING (pid)
		WHERE NOT l.granted AND l.locktype = 'transactionid' AND a.datname = current_database()`
	for {
		var n int64
		if err := f.db.Pool().QueryRow(ctx, blocked).Scan(&n); err != nil {
			t.Fatalf("查詢 pg_locks：%v", err)
		}
		if n > 0 {
			break
		}
		select {
		case err := <-secondDone:
			t.Fatalf("後到的 transaction 沒有卡在唯一鍵的鎖上就結束了（預先檢查已先擋下？）：%v、鎖定結果 %v", err, secondLockErr)
		case <-ctx.Done():
			t.Fatal("後到的 transaction 沒有在 30 秒內卡在唯一鍵的鎖上")
		case <-time.After(5 * time.Millisecond):
		}
	}
	releaseFirst()

	for _, w := range []struct {
		name string
		ch   chan error
	}{{"先到的 transaction", firstDone}, {"後到的 transaction 在失敗的鎖定之後要仍可使用並 commit", secondDone}} {
		select {
		case err := <-w.ch:
			if err != nil {
				t.Fatalf("%s：%v", w.name, err)
			}
		case <-ctx.Done():
			t.Fatalf("%s：30 秒內沒有結束", w.name)
		}
	}
	wantReason(t, secondLockErr, coupon.ReasonOrderHoldsAnotherVoucher)
	if f.voucherStatus(v1.ID) != "LOCKED" || f.voucherStatus(v2.ID) != "AVAILABLE" {
		t.Fatalf("v1 = %s、v2 = %s，要 LOCKED 與 AVAILABLE", f.voucherStatus(v1.ID), f.voucherStatus(v2.ID))
	}
}

func TestReplayOfHeldVoucherIgnoresZeroDiscount(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign(func(in *coupon.CreateCampaignInput) {
		in.DiscountType, in.DiscountAmount, in.DiscountPercent, in.MaxDiscountAmount = coupon.DiscountPercent, 0, 1, 100
	})
	v := f.claim(c, buyer1)
	if r := f.mustLock(v, "O1"); r.Discount != 10 || r.Replayed {
		t.Fatalf("1000 元的 1%% 首次鎖定 = %+v", r)
	}
	in := f.lockInput(v, "O1")
	in.Orders[0].Amount = 50
	r, err := f.m.Lock(context.Background(), in)
	if err != nil || !r.Replayed || r.Discount != 0 {
		t.Fatalf("重送 Lock = %+v, %v，要 Replayed 且折抵 0", r, err)
	}
	q, err := f.m.Quote(context.Background(), in)
	if err != nil || !q.Replayed || q.Discount != 0 {
		t.Fatalf("Quote = %+v, %v，要 Replayed 且折抵 0", q, err)
	}
	if got := f.voucherStatus(v.ID); got != "LOCKED" {
		t.Fatalf("券狀態 = %s，要維持 LOCKED", got)
	}
	other := f.claim(c, buyer2)
	if _, err := f.m.Quote(context.Background(), coupon.LockInput{OrderCurrency: "TWD", VoucherID: other.ID, BuyerID: buyer2, LockKey: "O2", Orders: []coupon.OrderShare{{OrderNo: "O2", StoreID: storeA, Amount: 50}}}); err == nil {
		t.Fatal("沒有持有的券 Quote 出 0 元折抵要被拒絕")
	} else {
		wantReason(t, err, coupon.ReasonNoDiscount)
	}
}

func TestLockRejectsAPercentDiscountThatRoundsToZero(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign(func(in *coupon.CreateCampaignInput) {
		in.DiscountType, in.DiscountAmount, in.DiscountPercent, in.MaxDiscountAmount = coupon.DiscountPercent, 0, 1, 100
	})
	v := f.claim(c, buyer1)
	in := f.lockInput(v, "O1")
	in.Orders[0].Amount = 50
	_, err := f.m.Lock(context.Background(), in)
	wantReason(t, err, coupon.ReasonNoDiscount)
	if got := f.voucherStatus(v.ID); got != "AVAILABLE" {
		t.Fatalf("券狀態 = %s，要維持 AVAILABLE", got)
	}
	in.Orders[0].Amount = 1000
	if r, err := f.m.Lock(context.Background(), in); err != nil || r.Discount != 10 {
		t.Fatalf("1000 元的 1%% = %+v, %v", r, err)
	}
}

func TestLengthsCountRunesAndIssueFailureReturnsNoResult(t *testing.T) {
	t.Parallel()
	f := setup(t)
	v := f.claim(f.campaign(), buyer1)
	if _, err := f.lock(v, strings.Repeat("單", coupon.MaxOrderNoLen)); err != nil {
		t.Fatalf("128 個字元的單號要成功：%v", err)
	}
	if _, err := f.lock(f.claim(f.campaign(), buyer2), strings.Repeat("單", coupon.MaxOrderNoLen+1)); err == nil {
		t.Fatal("129 個字元的單號要被擋下")
	}

	d := f.campaign(func(in *coupon.CreateCampaignInput) { in.TargetType, in.TotalLimit = coupon.TargetDesignated, 1 })
	r, err := f.m.Issue(context.Background(), coupon.IssueInput{CampaignID: d.ID, BuyerIDs: []int64{buyer1, buyer2}, AdminID: adminID})
	wantReason(t, err, coupon.ReasonIssueLimitReached)
	if r != (coupon.IssueResult{}) {
		t.Fatalf("失敗的 Issue 要回空結果：%+v", r)
	}
}

func TestMultiStorePlatformLockAllocateTieBreakerAndRoundedZero(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign(func(in *coupon.CreateCampaignInput) { in.DiscountAmount = 1 })
	v := f.claim(c, buyer1)
	res, err := f.m.Lock(context.Background(), coupon.LockInput{
		VoucherID:     v.ID,
		BuyerID:       buyer1,
		LockKey:       "checkout:tie",
		OrderCurrency: "TWD",
		Orders: []coupon.OrderShare{
			{OrderNo: "ORD-B", StoreID: storeB, Amount: 500},
			{OrderNo: "ORD-A", StoreID: storeA, Amount: 500},
		},
	})
	if err != nil {
		t.Fatalf("鎖定平台券：%v", err)
	}
	want := []coupon.OrderDiscount{
		{OrderNo: "ORD-A", StoreID: storeA, Discount: 1},
		{OrderNo: "ORD-B", StoreID: storeB, Discount: 0},
	}
	if res.Discount != 1 || !slices.Equal(res.Allocated, want) {
		t.Fatalf("分攤結果 = (%d, %+v)，要 (1, %+v)", res.Discount, res.Allocated, want)
	}
	if !slices.Equal(res.Voucher.OrderNos, []string{"ORD-A", "ORD-B"}) {
		t.Fatalf("OrderNos = %v，要 [ORD-A ORD-B]", res.Voucher.OrderNos)
	}
	page, err := f.m.ListVouchers(context.Background(), coupon.VoucherListInput{BuyerID: buyer1})
	if err != nil || len(page.Vouchers) != 1 || !slices.Equal(page.Vouchers[0].Voucher.OrderNos, []string{"ORD-A", "ORD-B"}) {
		t.Fatalf("ListVouchers OrderNos = %+v, err=%v", page.Vouchers, err)
	}
}

func TestMultiStoreVoucherExcludesUnrelatedStores(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign(func(in *coupon.CreateCampaignInput) {
		in.StoreID = storeA
		in.Issuer = coupon.Issuer{StoreID: storeA}
		in.DiscountAmount = 100
		in.ThresholdAmount = 500
	})
	v := f.claim(c, buyer1)
	res, err := f.m.Lock(context.Background(), coupon.LockInput{
		VoucherID:     v.ID,
		BuyerID:       buyer1,
		LockKey:       "checkout:store-only",
		OrderCurrency: "TWD",
		Orders: []coupon.OrderShare{
			{OrderNo: "ORD-A", StoreID: storeA, Amount: 600},
			{OrderNo: "ORD-B", StoreID: storeB, Amount: 800},
		},
	})
	if err != nil {
		t.Fatalf("鎖定店家券：%v", err)
	}
	want := []coupon.OrderDiscount{{OrderNo: "ORD-A", StoreID: storeA, Discount: 100}}
	if res.Discount != 100 || !slices.Equal(res.Allocated, want) {
		t.Fatalf("分攤結果 = (%d, %+v)，要 (100, %+v)", res.Discount, res.Allocated, want)
	}
	resB, err := f.m.Lock(context.Background(), coupon.LockInput{
		VoucherID:     v.ID,
		BuyerID:       buyer1,
		LockKey:       "checkout:other",
		OrderCurrency: "TWD",
		Orders:        []coupon.OrderShare{{OrderNo: "ORD-B", StoreID: storeB, Amount: 800}},
	})
	if err == nil {
		t.Fatalf("ORD-B 未鎖定同券卻成功：%v", resB)
	}
	wantReason(t, err, coupon.ReasonNotApplicableToStore)
	if _, err := f.m.Lock(context.Background(), coupon.LockInput{
		VoucherID:     v.ID,
		BuyerID:       buyer1,
		LockKey:       "checkout:other",
		OrderCurrency: "TWD",
		Orders:        []coupon.OrderShare{{OrderNo: "ORD-C", StoreID: storeA, Amount: 800}},
	}); err == nil {
		t.Fatal("同券已被另一個結帳鎖住，適用店家的 ORD-C 卻鎖定成功")
	} else {
		wantReason(t, err, coupon.ReasonVoucherLockedByOtherOrder)
	}
	v2 := f.claim(c, buyer2)
	if _, err := f.m.Lock(context.Background(), coupon.LockInput{
		VoucherID:     v2.ID,
		BuyerID:       buyer2,
		LockKey:       "checkout:other-b",
		OrderCurrency: "TWD",
		Orders:        []coupon.OrderShare{{OrderNo: "ORD-B", StoreID: storeB, Amount: 800}},
	}); err == nil {
		t.Fatal("無符合店家時要被擋下")
	} else {
		wantReason(t, err, coupon.ReasonNotApplicableToStore)
	}
}

func TestMultiOrderRedeemAndReleaseSemantics(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign()
	v1 := f.claim(c, buyer1)
	if _, err := f.m.Lock(context.Background(), coupon.LockInput{
		VoucherID:     v1.ID,
		BuyerID:       buyer1,
		LockKey:       "checkout:mix",
		OrderCurrency: "TWD",
		Orders: []coupon.OrderShare{
			{OrderNo: "ORD-1", StoreID: storeA, Amount: 1000},
			{OrderNo: "ORD-2", StoreID: storeB, Amount: 1000},
		},
	}); err != nil {
		t.Fatalf("鎖定 v1：%v", err)
	}
	rr, err := f.m.Redeem(context.Background(), "ORD-1")
	if err != nil || rr.VoucherID != v1.ID || rr.Replayed {
		t.Fatalf("核銷 ORD-1 = %+v, %v", rr, err)
	}
	if f.voucherStatus(v1.ID) != "REDEEMED" {
		t.Fatalf("v1 狀態 = %s，要 REDEEMED", f.voucherStatus(v1.ID))
	}
	rel, err := f.m.Release(context.Background(), "ORD-2")
	if err != nil || rel.Released {
		t.Fatalf("還有已核銷的 ORD-1 時釋放 ORD-2 = %+v, %v，要不歸還", rel, err)
	}
	if f.voucherStatus(v1.ID) != "REDEEMED" {
		t.Fatalf("v1 狀態 = %s，要保持 REDEEMED", f.voucherStatus(v1.ID))
	}

	v2 := f.claim(c, buyer2)
	if _, err := f.m.Lock(context.Background(), coupon.LockInput{
		VoucherID:     v2.ID,
		BuyerID:       buyer2,
		LockKey:       "checkout:c1",
		OrderCurrency: "TWD",
		Orders: []coupon.OrderShare{
			{OrderNo: "C1-A", StoreID: storeA, Amount: 1000},
			{OrderNo: "C1-B", StoreID: storeB, Amount: 1000},
		},
	}); err != nil {
		t.Fatalf("鎖定 v2：%v", err)
	}
	if rel1, err := f.m.Release(context.Background(), "C1-A"); err != nil || rel1.Released {
		t.Fatalf("釋放第一筆 C1-A = %+v, %v，要尚未歸還", rel1, err)
	}
	if f.voucherStatus(v2.ID) != "LOCKED" {
		t.Fatalf("v2 狀態 = %s，要維持 LOCKED", f.voucherStatus(v2.ID))
	}
	if rel2, err := f.m.Release(context.Background(), "C1-B"); err != nil || !rel2.Released || rel2.Voided {
		t.Fatalf("釋放最後一筆 C1-B = %+v, %v，要歸還且未作廢", rel2, err)
	}
	if f.voucherStatus(v2.ID) != "AVAILABLE" {
		t.Fatalf("v2 狀態 = %s，要回到 AVAILABLE", f.voucherStatus(v2.ID))
	}
	if _, err := f.m.Lock(context.Background(), coupon.LockInput{
		VoucherID:     v2.ID,
		BuyerID:       buyer2,
		LockKey:       "checkout:c2",
		OrderCurrency: "TWD",
		Orders:        []coupon.OrderShare{{OrderNo: "C2-A", StoreID: storeA, Amount: 1000}},
	}); err != nil {
		t.Fatalf("第二次結帳鎖定 v2：%v", err)
	}
	if relStale, err := f.m.Release(context.Background(), "C1-A"); err != nil || relStale.Released {
		t.Fatalf("重送過時的 Release(C1-A) = %+v, %v，不得影響第二次結帳", relStale, err)
	}
	if err := f.exec("INSERT INTO coupon.voucher_orders (lock_key, voucher_id, order_no, store_id, discount_amount, status) VALUES ('checkout:c1', $1, 'C1-STALE', $2, 10, 'LOCKED')", v2.ID, storeA); err != nil {
		t.Fatalf("寫入舊鎖殘留列：%v", err)
	}
	if relOrphan, err := f.m.Release(context.Background(), "C1-STALE"); err != nil || relOrphan.Released {
		t.Fatalf("舊 lock_key 的 Release(C1-STALE) = %+v, %v，不得釋放或影響新鎖", relOrphan, err)
	}
	if f.voucherStatus(v2.ID) != "LOCKED" {
		t.Fatalf("v2 狀態 = %s，要維持第二次結帳的 LOCKED", f.voucherStatus(v2.ID))
	}
	if err := f.m.VoidVoucher(context.Background(), coupon.VoidVoucherInput{VoucherID: v2.ID, AdminID: adminID, Reason: "營運作廢"}); err != nil {
		t.Fatalf("作廢多單鎖定中的券：%v", err)
	}
	if f.voucherStatus(v2.ID) != "VOIDED" {
		t.Fatalf("v2 狀態 = %s，要為 VOIDED", f.voucherStatus(v2.ID))
	}
	if _, err := f.m.Redeem(context.Background(), "C2-A"); err == nil {
		t.Fatal("已作廢後不得核銷")
	} else {
		wantReason(t, err, coupon.ReasonNoVoucherForOrder)
	}
}
