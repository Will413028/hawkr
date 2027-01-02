//go:build integration

package payment_test

import (
	"context"
	"errors"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *chargeFixture) paidGroup(t *testing.T) Payment {
	t.Helper()
	f.order("PO-A", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.order("PO-B", idfixture.Buyer(11), idfixture.Store(8), 250)
	p, err := f.pay(context.Background(), idfixture.Buyer(11), "PO-A", "PO-B")
	must(t, err)
	must(t, f.fake.Settle(f.externalOf(t, "PO-A"), PaymentStateSucceeded, f.now))
	f.sync(t, p.ID)
	if f.statusOf(t, "PO-A") != PaymentSucceeded {
		t.Fatalf("付款沒有入帳：%s", f.statusOf(t, "PO-A"))
	}
	return p
}

func (f *chargeFixture) paymentOrderID(t *testing.T, orderNo string) ids.PaymentOrderID {
	t.Helper()
	return ids.MustParse[ids.PaymentOrderID](f.text(t, "SELECT id::text FROM payment.payment_orders WHERE order_no = $1", orderNo))
}

func TestAPaymentOfTwoOrdersChargesTheTotalOnceAndKeepsOneReceivablePerOrder(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	p := f.paidGroup(t)
	if p.Amount != 350 || len(p.Orders) != 2 || f.fake.Intents() != 1 {
		t.Fatalf("付款=%+v，PaymentIntent %d 個", p, f.fake.Intents())
	}
	if f.count(t, "SELECT count(*) FROM payment.payment_orders WHERE payment_id = $1", p.ID) != 2 || f.count(t, "SELECT count(*) FROM payment.payments") != 1 {
		t.Fatal("一次結帳應該是一筆付款、兩張訂單應收")
	}
	if f.count(t, "SELECT amount FROM payment.payment_orders WHERE order_no = 'PO-B'") != 250 || f.count(t, "SELECT count(*) FROM payment.payment_orders WHERE order_no = 'PO-B' AND store_id = $1", idfixture.Store(8)) != 1 {
		t.Fatal("PO-B 的應收不是自己的店與金額")
	}
	last := f.changes[len(f.changes)-1]
	if last.Status != PaymentSucceeded || last.Amount != 350 || len(last.Orders) != 2 {
		t.Fatalf("入帳事件=%+v", last)
	}
	f.noViolations(t)
}

func TestTheSameOrdersReuseThePaymentAndADifferentSetIsRefused(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	p := f.paidGroup(t)
	again, err := f.pay(ctx, idfixture.Buyer(11), "PO-B", "PO-A")
	must(t, err)
	if again.ID != p.ID || f.fake.Intents() != 1 {
		t.Fatalf("同一批訂單應該回同一筆付款：%v 與 %v，PaymentIntent %d 個", again.ID, p.ID, f.fake.Intents())
	}
	f.order("PO-C", idfixture.Buyer(11), idfixture.Store(7), 10)
	for name, nos := range map[string][]string{"少一張": {"PO-A"}, "混進別筆付款的訂單": {"PO-A", "PO-C"}, "多一張新訂單": {"PO-A", "PO-B", "PO-C"}} {
		if _, err := f.pay(ctx, idfixture.Buyer(11), nos...); apperr.KindOf(err) != apperr.KindFailedPrecondition {
			t.Errorf("%s：err=%v，預期 FailedPrecondition", name, err)
		}
	}
	if f.fake.Intents() != 1 || f.count(t, "SELECT count(*) FROM payment.payment_orders") != 2 {
		t.Fatal("被拒絕的呼叫不能留下 PaymentIntent 或訂單應收")
	}
	if _, err := f.pay(ctx, idfixture.Buyer(11), "PO-C", "PO-C"); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("重複的訂單編號：%v", err)
	}
}

func TestTwoOrderReceivablesUnderOnePaymentGetIndependentRefundCaps(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidGroup(t)
	f.createRefund(t, "PO-A", "a1", 100, false)
	_, err := f.module.CreatePaymentRefund(context.Background(), RefundRequest{OrderNo: "PO-A", Amount: 1, RequestKey: "a2"})
	wantKind(t, err, apperr.KindFailedPrecondition, "A 的應收已退滿，再退 1 元")
	f.createRefund(t, "PO-B", "b1", 250, false)
	_, err = f.module.CreatePaymentRefund(context.Background(), RefundRequest{OrderNo: "PO-B", Amount: 1, RequestKey: "b2"})
	wantKind(t, err, apperr.KindFailedPrecondition, "B 的應收已退滿，再退 1 元")
	if f.refundCount(t, "PO-A") != 1 || f.refundCount(t, "PO-B") != 1 {
		t.Fatalf("退款列：A %d、B %d", f.refundCount(t, "PO-A"), f.refundCount(t, "PO-B"))
	}
}

func TestTheSingleOrderPathStillResolvesByOrderNo(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	p := f.paidPayment(t, "L-1", 100)
	got, err := f.module.PaymentByOrderNo(context.Background(), "L-1")
	must(t, err)
	if got.ID != p.ID || got.Order.OrderNo != "L-1" || got.Order.Amount != 100 || got.Amount != 100 || len(got.Orders) != 1 || got.Order.StoreID != idfixture.Store(7) {
		t.Fatalf("PaymentByOrderNo=%+v", got)
	}
	if ids := f.fake.IntentFor(TransferGroupOf(p.ID)); len(ids) != 1 {
		t.Fatalf("transfer_group 應該是付款 ID：%v", ids)
	}
	f.enableAccount(t, idfixture.Store(7), "acct_seller_7", true)
	if rel := f.release(t, "L-1"); rel.Amount != 100 {
		t.Fatalf("放行=%+v", rel)
	}
	f.settle(t)
	if mv := f.movements(t, "L-1"); len(mv) != 1 || mv[0].Amount != 100 || mv[0].Status != "SUCCEEDED" || f.paymentOrderID(t, "L-1") != p.Orders[0].ID {
		t.Fatalf("移動=%+v", mv)
	}
	f.createRefund(t, "L-1", "k", 70, false)
	_, err = f.module.CreatePaymentRefund(context.Background(), RefundRequest{OrderNo: "L-1", Amount: 31, RequestKey: "k2"})
	wantKind(t, err, apperr.KindFailedPrecondition, "N=1 的退款上限是訂單金額")
}

func TestAfterTheResendWindowAnUnknownCreateIsNeverReplayedWithoutProvenAbsence(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("DE-1", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.FailCreate(errors.New("回應沒有到達"))
	p := f.create(t, idfixture.Buyer(11), "DE-1")
	if p.Status != PaymentCreating {
		t.Fatalf("狀態=%s", p.Status)
	}
	firstCallAt := f.now
	key := f.keyOf(t, "DE-1")
	creates, _, _ := f.fake.Calls()
	f.pastResendWindow()
	ctx := context.Background()
	unchanged := func(what string) {
		t.Helper()
		if after, _, _ := f.fake.Calls(); after != creates || f.keyOf(t, "DE-1") != key || f.fake.Intents() != 0 {
			t.Fatalf("%s：建立呼叫 %d → %d 次，鍵 %s → %s，PaymentIntent %d 個", what, creates, after, key, f.keyOf(t, "DE-1"), f.fake.Intents())
		}
	}

	f.fake.FailLookup(errors.New("查回逾時"))
	if err := f.module.CreatePaymentIntent(ctx, p.ID, false); err == nil || f.statusOf(t, "DE-1") != PaymentCreating {
		t.Fatalf("查回失敗不能當成查無：err=%v 狀態=%s", err, f.statusOf(t, "DE-1"))
	}
	unchanged("查回失敗")

	if err := f.module.CreatePaymentIntent(ctx, p.ID, false); err == nil || f.statusOf(t, "DE-1") != PaymentCreating {
		t.Fatalf("查無但還沒滿 NotFoundAfter：err=%v 狀態=%s", err, f.statusOf(t, "DE-1"))
	}
	unchanged("查無但還沒滿等待時間")
	want := firstCallAt.Add(-PaymentListClockSkew)
	bounds := f.fake.CreatedAfterSeen()
	if len(bounds) != 2 || !bounds[0].Equal(want) || !bounds[1].Equal(want) {
		t.Fatalf("查回的 created 下限 %v，預期都是第一次呼叫 %v 減 %v", bounds, firstCallAt, PaymentListClockSkew)
	}

	f.now = firstCallAt.Add(PaymentNotFoundAfter + time.Minute)
	must(t, f.module.CreatePaymentIntent(ctx, p.ID, false))
	if f.statusOf(t, "DE-1") != PaymentCreateFailed {
		t.Fatalf("證明不存在之後應該是 CREATE_FAILED：%s", f.statusOf(t, "DE-1"))
	}
	unchanged("證明不存在")
}

func TestRepeatedLookupFailuresPastTheResendWindowParkTheCreateInAnomalyWithoutReplaying(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("DE-2", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.FailCreate(errors.New("回應沒有到達"))
	p := f.create(t, idfixture.Buyer(11), "DE-2")
	creates, _, _ := f.fake.Calls()
	f.pastResendWindow()
	ctx := context.Background()
	for range PaymentLookupFailureLimit {
		f.fake.FailLookup(errors.New("查回逾時"))
		_ = f.module.CreatePaymentIntent(ctx, p.ID, false)
	}
	if f.statusOf(t, "DE-2") != PaymentAnomaly {
		t.Fatalf("連續 %d 次查回失敗之後應該是 ANOMALY：%s", PaymentLookupFailureLimit, f.statusOf(t, "DE-2"))
	}
	if after, _, _ := f.fake.Calls(); after != creates {
		t.Fatalf("查回期間重送了建立呼叫：%d → %d", creates, after)
	}
}

func TestResolvingAnAnomalyRecordsTheReasonAndNoteInTheAuditRowAndRejectsBadOnes(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	tr := f.anomalousMovement(t, "RA-1", 100)
	ctx := context.Background()
	long := make([]rune, AnomalyResolutionNoteMaxRunes+1)
	for i := range long {
		long[i] = '字'
	}
	for name, c := range map[string]struct {
		outcome AnomalyOutcome
		reason  AnomalyResolutionReason
		note    string
	}{
		"沒有原因":       {AnomalyFailed, "", "備註"},
		"不認得的原因":     {AnomalyFailed, "WHATEVER", "備註"},
		"成功搭配沒執行的原因": {AnomalyFailed, ResolutionProviderExecutedNotRecorded, "備註"},
		"空白備註":       {AnomalyFailed, ResolutionProviderNotExecuted, " \t "},
		"過長的備註":      {AnomalyFailed, ResolutionProviderNotExecuted, string(long)},
	} {
		err := f.module.ResolveAnomaly(ctx, f.admin(), AnomalyMovement, tr.UUID(), c.outcome, c.reason, c.note, "")
		wantKind(t, err, apperr.KindInvalidInput, name)
	}
	if f.auditCount(t) != 0 || f.movementText(t, "status", tr) != "ANOMALY" {
		t.Fatal("被拒絕的結案改動了列或寫了紀錄")
	}
	must(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyMovement, tr.UUID(), AnomalyFailed, ResolutionProviderNotExecuted, "  Stripe dashboard 查無這筆轉帳  ", ""))
	if f.auditCount(t) != 1 {
		t.Fatalf("後台紀錄 %d 筆，預期 1 筆", f.auditCount(t))
	}
	if got := f.text(t, "SELECT detail->>'resolution_reason' FROM adminaudit.records"); got != string(ResolutionProviderNotExecuted) {
		t.Fatalf("紀錄的原因代碼=%q", got)
	}
	if got := f.text(t, "SELECT detail->>'note' FROM adminaudit.records"); got != "Stripe dashboard 查無這筆轉帳" {
		t.Fatalf("紀錄的備註=%q（要去頭尾空白）", got)
	}
}
