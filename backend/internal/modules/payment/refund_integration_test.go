//go:build integration

package payment_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/riverqueue/river"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const (
	kindRefundCreate = "payment.refund_create"
	kindRefundSync   = "payment.refund_sync"
)

func (f *chargeFixture) createRefund(t *testing.T, orderNo, key string, amount int64, auto bool) PaymentRefund {
	t.Helper()
	r, err := f.module.CreatePaymentRefund(context.Background(), RefundRequest{OrderNo: orderNo, Amount: amount, RequestKey: key, Auto: auto})
	must(t, err)
	return r
}

func (f *chargeFixture) runRefund(id ids.RefundID, final bool) error {
	return f.module.RefundPayment(context.Background(), id, final)
}

func (f *chargeFixture) syncRefund(t *testing.T, ctx context.Context, id ids.RefundID) bool {
	t.Helper()
	again, err := f.module.SyncPaymentRefund(ctx, id)
	must(t, err)
	return again
}

func (f *chargeFixture) refundCount(t *testing.T, orderNo string) int64 {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM payment.refunds r JOIN payment.payment_orders p ON p.id = r.payment_order_id WHERE p.order_no = $1", orderNo)
}

func wantKind(t *testing.T, err error, kind apperr.Kind, what string) {
	t.Helper()
	if apperr.KindOf(err) != kind {
		t.Fatalf("%s：%v", what, err)
	}
}

func TestCreateRefundWritesThePendingRowAndTheJobEnforcesTheCapAndIsIdempotentByKey(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RF-1", 100)
	f.clearJobs()
	r := f.createRefund(t, "RF-1", "case-1", 40, false)
	if r.Status != RefundPending || r.Amount != 40 || r.OrderNo != "RF-1" || r.Auto {
		t.Fatalf("退款=%+v", r)
	}
	if ids := f.jobIDs(t, kindRefundCreate, "refund_id"); len(ids) != 1 || ids[0] != r.ID.UUID() {
		t.Fatalf("job=%v", ids)
	}
	f.jobs.mu.Lock()
	for _, out := range f.jobs.out {
		if out {
			f.jobs.mu.Unlock()
			t.Fatal("退款 job 不是在 transaction 內排入的")
		}
	}
	f.jobs.mu.Unlock()
	if f.fake.RefundCalls() != 0 {
		t.Fatal("請求內就呼叫了 provider")
	}
	again := f.createRefund(t, "RF-1", "case-1", 40, false)
	if again.ID != r.ID || f.refundCount(t, "RF-1") != 1 || len(f.jobIDs(t, kindRefundCreate, "refund_id")) != 1 {
		t.Fatalf("同一把鍵沒有回同一筆：%+v，筆數 %d", again, f.refundCount(t, "RF-1"))
	}
	ctx := context.Background()
	_, err := f.module.CreatePaymentRefund(ctx, RefundRequest{OrderNo: "RF-1", Amount: 41, RequestKey: "case-1"})
	wantKind(t, err, apperr.KindFailedPrecondition, "同一把鍵、不同金額")
	_, err = f.module.CreatePaymentRefund(ctx, RefundRequest{OrderNo: "RF-1", Amount: 40, RequestKey: "case-1", Auto: true})
	wantKind(t, err, apperr.KindFailedPrecondition, "同一把鍵、不同的自動退款標記")
	f.createRefund(t, "RF-1", "case-2", 60, false)
	_, err = f.module.CreatePaymentRefund(ctx, RefundRequest{OrderNo: "RF-1", Amount: 1, RequestKey: "case-3"})
	wantKind(t, err, apperr.KindFailedPrecondition, "累計超過付款金額")
	if f.refundCount(t, "RF-1") != 2 {
		t.Fatalf("筆數=%d", f.refundCount(t, "RF-1"))
	}
	f.noViolations(t)
}

func TestARefundRefusedWhileTheQuotaIsTakenSucceedsOnceItIsReleased(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	refused := func(t *testing.T, f *chargeFixture, order string) {
		t.Helper()
		_, err := f.module.CreatePaymentRefund(ctx, RefundRequest{OrderNo: order, Amount: 40, RequestKey: "second"})
		wantKind(t, err, apperr.KindFailedPrecondition, "額度被佔住")
		if f.refundCount(t, order) != 1 {
			t.Fatalf("筆數=%d", f.refundCount(t, order))
		}
	}
	accepted := func(t *testing.T, f *chargeFixture, order string) {
		t.Helper()
		if second := f.createRefund(t, order, "second", 40, false); second.Status != RefundPending || f.refundCount(t, order) != 2 {
			t.Fatalf("額度空出來後的同鍵重送：%+v", second)
		}
		f.noViolations(t)
	}
	t.Run("pending then failed", func(t *testing.T) {
		t.Parallel()
		f := setupCharge(t)
		f.paidPayment(t, "RQ-1", 100)
		first := f.createRefund(t, "RQ-1", "first", 100, false)
		refused(t, f, "RQ-1")
		f.setRefundStatus(t, first.ID, "NEEDS_ACTION")
		refused(t, f, "RQ-1")
		f.waive(t, first.ID)
		accepted(t, f, "RQ-1")
	})
	t.Run("succeeded then reported failed", func(t *testing.T) {
		t.Parallel()
		f := setupCharge(t)
		f.paidPayment(t, "RQ-2", 100)
		first := f.createRefund(t, "RQ-2", "first", 100, false)
		must(t, f.runRefund(first.ID, false))
		if got := f.refundText(t, "status", first.ID); got != "SUCCEEDED" {
			t.Fatalf("第一筆要成功：%s", got)
		}
		refused(t, f, "RQ-2")
		must(t, f.fake.SetRefundState(f.refundText(t, "external_refund_id", first.ID), ChargeRefundFailed, "expired_or_canceled_card"))
		f.now = f.now.Add(time.Minute)
		f.syncRefund(t, ctx, first.ID)
		if got := f.refundText(t, "status", first.ID); got != "NEEDS_ACTION" {
			t.Fatalf("改判失敗：%s", got)
		}
		refused(t, f, "RQ-2")
		f.waive(t, first.ID)
		accepted(t, f, "RQ-2")
	})
}

func TestCreateRefundRefusesWhatCannotBeRefunded(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	_, err := f.module.CreatePaymentRefund(ctx, RefundRequest{OrderNo: "RF-none", Amount: 10, RequestKey: "k"})
	wantKind(t, err, apperr.KindNotFound, "付款不存在")
	f.order("RF-2", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.create(t, idfixture.Buyer(11), "RF-2")
	_, err = f.module.CreatePaymentRefund(ctx, RefundRequest{OrderNo: "RF-2", Amount: 10, RequestKey: "k"})
	wantKind(t, err, apperr.KindFailedPrecondition, "付款未入帳")
	if !strings.Contains(err.Error(), "has not been captured") {
		t.Fatalf("未入帳的付款要由入帳檢查拒絕（不是額度或可退款檢查）：%v", err)
	}
	if f.refundCount(t, "RF-2") != 0 {
		t.Fatal("未入帳的付款被寫了退款列")
	}
	f.paidPayment(t, "RF-3", 100)
	for name, in := range map[string]RefundRequest{
		"零元":   {OrderNo: "RF-3", Amount: 0, RequestKey: "k"},
		"負數":   {OrderNo: "RF-3", Amount: -1, RequestKey: "k"},
		"沒有鍵":  {OrderNo: "RF-3", Amount: 1, RequestKey: "  "},
		"鍵過長":  {OrderNo: "RF-3", Amount: 1, RequestKey: string(make([]byte, 129))},
		"沒有訂單": {OrderNo: " ", Amount: 1, RequestKey: "k"},
	} {
		if _, err := f.module.CreatePaymentRefund(ctx, in); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("%s：%v", name, err)
		}
	}
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		_, err := f.module.CreatePaymentRefund(ctx, RefundRequest{OrderNo: "RF-3", Amount: 1, RequestKey: "k"})
		return err
	}); err == nil {
		t.Fatal("在 transaction 內建立退款沒有被拒絕")
	}
	if f.refundCount(t, "RF-3") != 0 {
		t.Fatal("被拒絕的請求寫了列")
	}
}

func TestTwoConcurrentRefundsThatTogetherExceedThePaymentCreateExactlyOne(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RC-1", 100)
	reached, release := make(chan struct{}), make(chan struct{})
	unblock := func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}
	defer unblock()
	var first atomic.Bool
	f.jobs.mu.Lock()
	f.jobs.before = func(a river.JobArgs) {
		if a.Kind() == kindRefundCreate && first.CompareAndSwap(false, true) {
			close(reached)
			<-release
		}
	}
	f.jobs.mu.Unlock()
	type result struct {
		r   PaymentRefund
		err error
	}
	ctx := context.Background()
	run := func(key string) chan result {
		out := make(chan result, 1)
		go func() {
			r, err := f.module.CreatePaymentRefund(ctx, RefundRequest{OrderNo: "RC-1", Amount: 60, RequestKey: key})
			out <- result{r, err}
		}()
		return out
	}
	a := run("a")
	select {
	case <-reached:
	case <-time.After(30 * time.Second):
		t.Fatal("第一筆沒有走到排入 job")
	}
	b := run("b")
	deadline := time.After(30 * time.Second)
	for blocked := false; !blocked; {
		select {
		case rb := <-b:
			t.Fatalf("第二筆在第一筆持有付款列鎖時就結束了：%+v %v", rb.r, rb.err)
		case <-deadline:
			t.Fatal("第二筆一直沒有等在付款列的鎖上")
		case <-time.After(10 * time.Millisecond):
			blocked = f.count(t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%FOR UPDATE%'") > 0
		}
	}
	unblock()
	ra, rb := <-a, <-b
	if ra.err != nil || ra.r.Amount != 60 {
		t.Fatalf("第一筆：%+v %v", ra.r, ra.err)
	}
	wantKind(t, rb.err, apperr.KindFailedPrecondition, "第二筆")
	if f.refundCount(t, "RC-1") != 1 {
		t.Fatalf("成立了 %d 筆", f.refundCount(t, "RC-1"))
	}
}

func TestTheRefundJobCallsTheProviderAndPublishesTheResultAndAutoRefundCompleted(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	p := f.paidPayment(t, "RJ-1", 100)
	manual := f.createRefund(t, "RJ-1", "manual", 20, false)
	auto := f.createRefund(t, "RJ-1", "auto", 80, true)
	must(t, f.runRefund(manual.ID, false))
	must(t, f.runRefund(auto.ID, false))
	must(t, f.runRefund(auto.ID, false))
	if f.fake.RefundCalls() != 2 || f.refundText(t, "status", manual.ID) != "SUCCEEDED" || f.refundText(t, "status", auto.ID) != "SUCCEEDED" {
		t.Fatalf("呼叫 %d 次", f.fake.RefundCalls())
	}
	if len(f.refundChanges) != 2 || len(f.autoDone) != 1 {
		t.Fatalf("事件：%d 個 RefundChanged，%d 個 AutoRefundCompleted", len(f.refundChanges), len(f.autoDone))
	}
	if got := f.autoDone[0]; got.RefundID != auto.ID || got.PaymentID != p.ID || got.OrderNo != "RJ-1" || got.StoreID != idfixture.Store(7) || got.BuyerID != idfixture.Buyer(11) || got.Amount != 80 {
		t.Fatalf("AutoRefundCompleted=%+v", got)
	}
	for _, c := range f.refundChanges {
		if c.RequestKey == "" || c.OrderNo != "RJ-1" || c.Status != RefundSucceeded || c.Previous != RefundPending {
			t.Fatalf("RefundChanged=%+v", c)
		}
	}
	for i, in := range f.refundEventInTx {
		if !in {
			t.Fatalf("第 %d 個退款事件不在 transaction 內", i)
		}
	}
	f.noViolations(t)
}

func TestAPermanentRefundRefusalNeedsActionKeepsTheQuotaAndPublishesOnlyRefundChanged(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RP-1", 100)
	r := f.createRefund(t, "RP-1", "auto-1", 100, true)
	f.fake.FailRefund(fmt.Errorf("%w：不能退款", ErrChargePermanent))
	must(t, f.runRefund(r.ID, false))
	if f.refundText(t, "status", r.ID) != "NEEDS_ACTION" || f.refundText(t, "failure_reason", r.ID) != "provider_refused" {
		t.Fatalf("永久拒絕之後：%s", f.refundText(t, "status", r.ID))
	}
	if len(f.refundChanges) != 1 || f.refundChanges[0].Status != RefundNeedsAction || f.refundChanges[0].Previous != RefundPending || len(f.autoDone) != 0 {
		t.Fatalf("事件=%+v，自動退款事件 %d", f.refundChanges, len(f.autoDone))
	}
	_, err := f.module.CreatePaymentRefund(context.Background(), RefundRequest{OrderNo: "RP-1", Amount: 100, RequestKey: "auto-2", Auto: true})
	wantKind(t, err, apperr.KindFailedPrecondition, "待處理仍佔額度")
}

func TestACachedRefundRefusalClosesTheAttemptAndOpensANewOneOnlyOnTheFirstCallOfAKey(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RR-1", 100)
	r := f.createRefund(t, "RR-1", "k", 50, false)
	key0 := f.refundKey(t, r.ID)
	f.fake.FailRefund(fmt.Errorf("%w：balance_insufficient", ErrChargeRetryableRefusal))
	if err := f.runRefund(r.ID, false); err == nil || !errors.Is(err, ErrChargeRetryableRefusal) {
		t.Fatalf("可重試拒絕：%v", err)
	}
	key1 := f.refundKey(t, r.ID)
	if key1 == key0 || f.refundAttemptText(t, "called_at", r.ID) != "" || f.refundText(t, "status", r.ID) != "PENDING" {
		t.Fatalf("換鍵之後：%s→%s，called_at=%q，%s", key0, key1, f.refundAttemptText(t, "called_at", r.ID), f.refundText(t, "status", r.ID))
	}
	if f.refundAttempts(t, r.ID, false) != 2 || f.refundAttempts(t, r.ID, true) != 1 || f.count(t, "SELECT count(*) FROM payment.refund_attempts WHERE id::text = $1 AND closed_at IS NOT NULL", key0) != 1 {
		t.Fatalf("換鍵要關閉舊嘗試、另寫一列：共 %d 列，已關閉 %d 列", f.refundAttempts(t, r.ID, false), f.refundAttempts(t, r.ID, true))
	}
	f.now = f.now.Add(PaymentResendWindow + time.Hour)
	must(t, f.runRefund(r.ID, false))
	if f.refundText(t, "status", r.ID) != "SUCCEEDED" || f.fake.Refunds() != 1 || f.refundKey(t, r.ID) != key1 {
		t.Fatalf("以新鍵重試之後：%s，provider %d 筆", f.refundText(t, "status", r.ID), f.fake.Refunds())
	}
	if keys := f.fake.RefundKeys(); len(keys) != 2 || keys[0] != key0 || keys[1] != key1 {
		t.Fatalf("冪等鍵=%v", keys)
	}
	resend := f.createRefund(t, "RR-1", "k2", 50, false)
	f.fake.FailRefundAfterCreate(errors.New("回應逾時"))
	if err := f.runRefund(resend.ID, false); err == nil {
		t.Fatal("回應遺失沒有回錯誤")
	}
	keyR := f.refundKey(t, resend.ID)
	f.fake.FailRefund(fmt.Errorf("%w：balance_insufficient", ErrChargeRetryableRefusal))
	if err := f.runRefund(resend.ID, false); err == nil {
		t.Fatal("重送被拒絕沒有回錯誤")
	}
	if f.refundKey(t, resend.ID) != keyR || f.refundAttemptText(t, "called_at", resend.ID) == "" || f.refundAttempts(t, resend.ID, false) != 1 {
		t.Fatal("重送被拒絕卻換了鍵")
	}
}

func TestAnUnknownRefundIsReplayedInTheWindowAndFoundByLookupAfterItWithoutASecondRefund(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RU-1", 100)
	inWindow := f.createRefund(t, "RU-1", "in", 30, false)
	key := f.refundKey(t, inWindow.ID)
	f.fake.FailRefundAfterCreate(errors.New("回應逾時"))
	if err := f.runRefund(inWindow.ID, false); err == nil || f.refundText(t, "status", inWindow.ID) != "PENDING" || f.refundAttemptText(t, "called_at", inWindow.ID) == "" {
		t.Fatalf("回應遺失之後：%v，%s", err, f.refundText(t, "status", inWindow.ID))
	}
	f.now = f.now.Add(PaymentResendWindow - time.Minute)
	must(t, f.runRefund(inWindow.ID, false))
	if f.refundText(t, "status", inWindow.ID) != "SUCCEEDED" || f.fake.Refunds() != 1 || f.refundKey(t, inWindow.ID) != key || f.fake.LookupCalls() != 0 {
		t.Fatalf("視窗內重送：%s，provider %d 筆，查回 %d 次", f.refundText(t, "status", inWindow.ID), f.fake.Refunds(), f.fake.LookupCalls())
	}

	past := f.createRefund(t, "RU-1", "past", 30, false)
	f.fake.FailRefundAfterCreate(errors.New("回應逾時"))
	if err := f.runRefund(past.ID, false); err == nil {
		t.Fatal("回應遺失沒有回錯誤")
	}
	calls := f.fake.RefundCalls()
	f.now = f.now.Add(PaymentResendWindow + time.Minute)
	must(t, f.runRefund(past.ID, false))
	if f.refundText(t, "status", past.ID) != "SUCCEEDED" || f.fake.Refunds() != 2 || f.fake.RefundCalls() != calls || f.fake.LookupCalls() != 1 {
		t.Fatalf("過視窗查回：%s，provider %d 筆，呼叫 %d→%d 次，查回 %d 次", f.refundText(t, "status", past.ID), f.fake.Refunds(), calls, f.fake.RefundCalls(), f.fake.LookupCalls())
	}
	f.noViolations(t)
}

func TestAnUnknownRefundNotFoundIsFailedOnlyAfterTheNotFoundWait(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RN-1", 100)
	r := f.createRefund(t, "RN-1", "k", 100, false)
	f.fake.FailRefund(errors.New("連線逾時"))
	if err := f.runRefund(r.ID, false); err == nil {
		t.Fatal("沒有到達 provider 卻沒有回錯誤")
	}
	f.now = f.now.Add(PaymentResendWindow + time.Minute)
	if err := f.runRefund(r.ID, false); err == nil || f.refundText(t, "status", r.ID) != "PENDING" {
		t.Fatalf("還沒滿等待：%v，%s", err, f.refundText(t, "status", r.ID))
	}
	f.now = f.now.Add(PaymentNotFoundAfter)
	must(t, f.runRefund(r.ID, false))
	if f.refundText(t, "status", r.ID) != "NEEDS_ACTION" || f.refundText(t, "failure_reason", r.ID) != "provider_not_found" || f.fake.RefundCalls() != 1 {
		t.Fatalf("滿了之後：%s，呼叫 %d 次", f.refundText(t, "status", r.ID), f.fake.RefundCalls())
	}
	_, err := f.module.CreatePaymentRefund(context.Background(), RefundRequest{OrderNo: "RN-1", Amount: 100, RequestKey: "k2"})
	wantKind(t, err, apperr.KindFailedPrecondition, "待處理仍佔額度")
}

func TestRepeatedRefundLookupFailuresPutTheRefundInAnomalyWhichHoldsTheQuotaAndStopsTheSweep(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RL-1", 100)
	r := f.createRefund(t, "RL-1", "k", 100, false)
	f.fake.FailRefundAfterCreate(errors.New("回應逾時"))
	if err := f.runRefund(r.ID, false); err == nil {
		t.Fatal("回應遺失沒有回錯誤")
	}
	f.now = f.now.Add(PaymentResendWindow + time.Minute)
	for i := 0; i < PaymentLookupFailureLimit-1; i++ {
		f.fake.FailLookup(errors.New("查回逾時"))
		if err := f.runRefund(r.ID, false); err == nil || f.refundText(t, "status", r.ID) != "PENDING" {
			t.Fatalf("第 %d 次查回失敗：%v，%s", i+1, err, f.refundText(t, "status", r.ID))
		}
	}
	f.fake.FailLookup(errors.New("查回逾時"))
	must(t, f.runRefund(r.ID, false))
	if f.refundText(t, "status", r.ID) != "ANOMALY" || f.refundText(t, "failure_reason", r.ID) != "lookup_failed" || !strings.Contains(f.logs.String(), "payment.refund_anomaly") {
		t.Fatalf("上限之後：%s", f.refundText(t, "status", r.ID))
	}
	_, err := f.module.CreatePaymentRefund(context.Background(), RefundRequest{OrderNo: "RL-1", Amount: 1, RequestKey: "more"})
	wantKind(t, err, apperr.KindFailedPrecondition, "ANOMALY 仍佔額度")
	f.clearJobs()
	f.now = f.now.Add(48 * time.Hour)
	_, _, err = f.module.SweepPayments(context.Background())
	must(t, err)
	if len(f.jobIDs(t, kindRefundCreate, "refund_id")) != 0 || len(f.jobIDs(t, kindRefundSync, "refund_id")) != 0 {
		t.Fatal("ANOMALY 的退款被補掃重排")
	}
}

func TestARefundReplyThatDoesNotMatchTheRowGoesToAnomaly(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RM-1", 100)
	r := f.createRefund(t, "RM-1", "k", 50, false)
	f.fake.FailRefundAfterCreate(errors.New("回應逾時"))
	if err := f.runRefund(r.ID, false); err == nil {
		t.Fatal("回應遺失沒有回錯誤")
	}
	must(t, f.fake.SetRefundAmount(f.fake.RefundIDs()[0], 5))
	must(t, f.runRefund(r.ID, false))
	if f.refundText(t, "status", r.ID) != "ANOMALY" || f.refundText(t, "failure_reason", r.ID) != "reply_mismatch" || f.refundText(t, "external_refund_id", r.ID) != "" {
		t.Fatalf("金額不符：%s", f.refundText(t, "status", r.ID))
	}
}

func TestARefundEventOnlyQueuesASyncThatRereadsTheProviderAndMarksTheEventProcessed(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RE-1", 100)
	f.fake.NextRefundState(ChargeRefundPending)
	r := f.createRefund(t, "RE-1", "k", 100, true)
	must(t, f.runRefund(r.ID, false))
	ext := f.refundText(t, "external_refund_id", r.ID)
	if f.refundText(t, "status", r.ID) != "REFUNDING" || ext == "" || len(f.refundChanges) != 0 {
		t.Fatalf("處理中：%s", f.refundText(t, "status", r.ID))
	}
	must(t, f.fake.SetRefundState(ext, ChargeRefundSucceeded, ""))
	f.clearJobs()
	f.receive(t, "evt-re-1", ext+"|failed")
	if ids := f.jobIDs(t, kindRefundSync, "refund_id"); len(ids) != 1 || ids[0] != r.ID.UUID() {
		t.Fatalf("同步 job=%v", ids)
	}
	if f.refundText(t, "status", r.ID) != "REFUNDING" {
		t.Fatal("handler 直接改了狀態")
	}
	pending, err := f.inbox.RoutePending(context.Background(), ChargeFakeName, "refund/"+ext)
	must(t, err)
	if !pending {
		t.Fatal("handler 標記了事件已處理")
	}
	must(t, f.fake.SetRefundState(ext, ChargeRefundUnknown, ""))
	if _, err := f.module.SyncPaymentRefund(context.Background(), r.ID); err == nil || f.refundText(t, "status", r.ID) != "REFUNDING" {
		t.Fatalf("不認得的狀態：%v，%s", err, f.refundText(t, "status", r.ID))
	}
	must(t, f.fake.SetRefundState(ext, ChargeRefundSucceeded, ""))
	f.syncRefund(t, context.Background(), r.ID)
	if f.refundText(t, "status", r.ID) != "SUCCEEDED" || len(f.refundChanges) != 1 || f.refundChanges[0].Previous != RefundRefunding || len(f.autoDone) != 1 {
		t.Fatalf("同步之後：%s，事件 %+v", f.refundText(t, "status", r.ID), f.refundChanges)
	}
	pending, err = f.inbox.RoutePending(context.Background(), ChargeFakeName, "refund/"+ext)
	must(t, err)
	if pending {
		t.Fatal("同步之後事件仍未處理")
	}
	f.syncRefund(t, context.Background(), r.ID)
	if len(f.refundChanges) != 1 {
		t.Fatal("重複同步又發了事件")
	}
	f.clearJobs()
	f.receive(t, "evt-re-2", "fake_re_999")
	if len(f.jobIDs(t, kindRefundSync, "refund_id")) != 0 {
		t.Fatal("對不到本地退款的事件排了 job")
	}
	f.noViolations(t)
}

func TestARefundThatFailsAtTheProviderAfterBeingAcceptedKeepsTheQuota(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RG-1", 100)
	f.fake.NextRefundState(ChargeRefundPending)
	r := f.createRefund(t, "RG-1", "k", 100, true)
	must(t, f.runRefund(r.ID, false))
	ext := f.refundText(t, "external_refund_id", r.ID)
	must(t, f.fake.SetRefundState(ext, ChargeRefundFailed, "declined"))
	f.syncRefund(t, context.Background(), r.ID)
	if f.refundText(t, "status", r.ID) != "NEEDS_ACTION" || f.refundText(t, "failure_reason", r.ID) != "provider_failed:declined" || len(f.autoDone) != 0 {
		t.Fatalf("失敗之後：%s %s", f.refundText(t, "status", r.ID), f.refundText(t, "failure_reason", r.ID))
	}
	must(t, f.fake.SetRefundState(ext, ChargeRefundPending, ""))
	f.syncRefund(t, context.Background(), r.ID)
	if f.refundText(t, "status", r.ID) != "NEEDS_ACTION" || len(f.refundChanges) != 1 {
		t.Fatalf("過期的讀取倒退了終局：%s，事件 %d", f.refundText(t, "status", r.ID), len(f.refundChanges))
	}
	_, err := f.module.CreatePaymentRefund(context.Background(), RefundRequest{OrderNo: "RG-1", Amount: 100, RequestKey: "again"})
	wantKind(t, err, apperr.KindFailedPrecondition, "待處理仍佔額度")
}

func TestTheSweepRequeuesIdleCallableAndRefundingRefundsButNotAnomalyOrFinalOnes(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RS-1", 1000)
	ctx := context.Background()
	pending := f.refundRow(t, "RS-1", 10, "PENDING")
	f.refundRow(t, "RS-1", 10, "ANOMALY")
	done := f.refundRow(t, "RS-1", 10, "PENDING")
	f.setRefundStatus(t, done, "SUCCEEDED")
	f.refundRow(t, "RS-1", 10, "NEEDS_ACTION")
	f.clearJobs()
	_, _, err := f.module.SweepPayments(ctx)
	must(t, err)
	if len(f.jobIDs(t, kindRefundCreate, "refund_id")) != 0 {
		t.Fatal("剛寫入的退款被補排")
	}
	f.now = f.now.Add(time.Hour)
	_, _, err = f.module.SweepPayments(ctx)
	must(t, err)
	got := map[ids.RefundID]bool{}
	for _, id := range f.jobIDs(t, kindRefundCreate, "refund_id") {
		got[ids.From[ids.RefundID](id)] = true
	}
	if len(got) != 1 || !got[pending] {
		t.Fatalf("補排的退款 job=%v", got)
	}
	if len(f.jobIDs(t, kindRefundSync, "refund_id")) != 0 {
		t.Fatal("沒有 REFUNDING 卻排了同步")
	}
	f.fake.NextRefundState(ChargeRefundPending)
	f.paidPayment(t, "RS-2", 100)
	r := f.createRefund(t, "RS-2", "k", 100, false)
	must(t, f.runRefund(r.ID, false))
	f.clearJobs()
	f.now = f.now.Add(time.Hour)
	_, _, err = f.module.SweepPayments(ctx)
	must(t, err)
	if ids := f.jobIDs(t, kindRefundSync, "refund_id"); len(ids) != 1 || ids[0] != r.ID.UUID() {
		t.Fatalf("閒置的 REFUNDING 沒有補排同步：%v", ids)
	}
	ext := f.refundText(t, "external_refund_id", r.ID)
	f.exec(t, "UPDATE payment.refunds SET updated_at = $2 WHERE id = $1", r.ID, f.now)
	f.receive(t, "evt-rs-1", ext)
	f.clearJobs()
	f.exec(t, "UPDATE inbox.events SET received_at = $1 WHERE event_id = 'evt-rs-1'", f.now.Add(-time.Hour))
	f.now = f.now.Add(5 * time.Minute)
	_, _, err = f.module.SweepPayments(ctx)
	must(t, err)
	if ids := f.jobIDs(t, kindRefundSync, "refund_id"); len(ids) != 1 || ids[0] != r.ID.UUID() {
		t.Fatalf("有舊的未處理退款事件的退款沒有補排同步：%v", ids)
	}
}

func TestResolvingARefundStageAnomalyChecksTheProviderEvidenceAndHandsBackToTheSync(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "RZ-1", 100)
	r := f.createRefund(t, "RZ-1", "k", 100, false)
	f.fake.FailRefundAfterCreate(errors.New("回應逾時"))
	if err := f.runRefund(r.ID, false); err == nil {
		t.Fatal("回應遺失沒有回錯誤")
	}
	must(t, f.fake.SetRefundAmount(f.fake.RefundIDs()[0], 1))
	must(t, f.runRefund(r.ID, false))
	if f.refundText(t, "status", r.ID) != "ANOMALY" {
		t.Fatalf("前置：%s", f.refundText(t, "status", r.ID))
	}
	ext := f.fake.RefundIDs()[0]
	err := f.module.ResolveAnomaly(ctx, f.admin(), AnomalyRefund, f.refundAttemptID(t, r.ID).UUID(), AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "核對 provider 之後確認已執行", "re_typo")
	wantKind(t, err, apperr.KindFailedPrecondition, "亂貼的 ID")
	err = f.module.ResolveAnomaly(ctx, f.admin(), AnomalyRefund, f.refundAttemptID(t, r.ID).UUID(), AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "核對 provider 之後確認已執行", ext)
	wantKind(t, err, apperr.KindFailedPrecondition, "金額不符")
	if f.refundText(t, "status", r.ID) != "ANOMALY" || f.auditCount(t) != 0 {
		t.Fatalf("被擋下的結案改動了列：%s", f.refundText(t, "status", r.ID))
	}
	must(t, f.fake.SetRefundAmount(ext, 100))
	f.release(t, "RZ-1")
	f.clearJobs()
	f.exec(t, "DELETE FROM payment.settle_queue")
	must(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyRefund, f.refundAttemptID(t, r.ID).UUID(), AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "核對 provider 之後確認已執行", ext))
	if n := f.count(t, "SELECT count(*) FROM payment.settle_queue"); n != 1 {
		t.Fatalf("人工結案成已接受之後對平佇列 %d 筆，預期同一個 transaction 排進 1 筆", n)
	}
	if f.refundText(t, "status", r.ID) != "REFUNDING" || f.refundText(t, "external_refund_id", r.ID) != ext || f.auditCount(t) != 1 {
		t.Fatalf("相符之後：%s", f.refundText(t, "status", r.ID))
	}
	if ids := f.jobIDs(t, kindRefundSync, "refund_id"); len(ids) != 1 || ids[0] != r.ID.UUID() {
		t.Fatalf("同步 job=%v", ids)
	}
	f.syncRefund(t, ctx, r.ID)
	if f.refundText(t, "status", r.ID) != "SUCCEEDED" {
		t.Fatalf("同步之後：%s", f.refundText(t, "status", r.ID))
	}

	f.paidPayment(t, "RZ-2", 100)
	bad := f.createRefund(t, "RZ-2", "k", 100, false)
	f.setRefundStatus(t, bad.ID, "ANOMALY")
	must(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyRefund, f.refundAttemptID(t, bad.ID).UUID(), AnomalyFailed, ResolutionProviderNotExecuted, "核對 provider 之後確認沒有執行", ""))
	if f.refundText(t, "status", bad.ID) != "NEEDS_ACTION" || f.refundText(t, "failure_reason", bad.ID) != "admin_resolved" {
		t.Fatalf("結案成失敗：%s", f.refundText(t, "status", bad.ID))
	}
	_, err = f.module.CreatePaymentRefund(ctx, RefundRequest{OrderNo: "RZ-2", Amount: 100, RequestKey: "again"})
	wantKind(t, err, apperr.KindFailedPrecondition, "待處理仍佔額度")
}

func TestARefundOfMaxInt64AfterAnExistingRefundIsRefusedByTheCap(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RX-1", 100)
	f.createRefund(t, "RX-1", "a", 40, false)
	_, err := f.module.CreatePaymentRefund(context.Background(), RefundRequest{OrderNo: "RX-1", Amount: math.MaxInt64, RequestKey: "b"})
	wantKind(t, err, apperr.KindFailedPrecondition, "巨額退款")
	if f.refundCount(t, "RX-1") != 1 {
		t.Fatal("巨額退款寫了列")
	}
}

func TestARefundEventArrivingWhileTheSyncReadsTheProviderAsksForAnotherRound(t *testing.T) {
	t.Parallel()
	var f *chargeFixture
	var ext string
	var fired bool
	f = setupChargeWith(t, func(fake *paymenttest.ChargeFake) ChargePort {
		return &afterGetRefund{ChargePort: fake, after: func() {
			if fired || ext == "" {
				return
			}
			fired = true
			f.now = f.now.Add(time.Minute)
			f.receive(t, "evt-during", ext)
		}}
	})
	f.paidPayment(t, "RX-2", 100)
	f.fake.NextRefundState(ChargeRefundPending)
	r := f.createRefund(t, "RX-2", "k", 100, false)
	must(t, f.runRefund(r.ID, false))
	ext = f.refundText(t, "external_refund_id", r.ID)
	must(t, f.fake.SetRefundState(ext, ChargeRefundSucceeded, ""))
	f.now = f.now.Add(time.Minute)
	if again := f.syncRefund(t, context.Background(), r.ID); !again {
		t.Fatal("讀取期間收到的事件沒有要求再跑一輪")
	}
	f.now = f.now.Add(time.Minute)
	if again := f.syncRefund(t, context.Background(), r.ID); again {
		t.Fatal("事件已涵蓋卻仍要求再跑")
	}
}

type afterGetRefund struct {
	ChargePort
	after func()
}

func (a *afterGetRefund) GetRefund(ctx context.Context, externalID string) (ChargeRefundSnapshot, error) {
	snap, err := a.ChargePort.GetRefund(ctx, externalID)
	a.after()
	return snap, err
}

func TestARefundForAPaymentOfAnotherProviderIsRefusedBeforeAnyReversal(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.ready(t, "RX-3", 100)
	f.settle(t)
	p := f.idOf(t, "RX-3")
	f.exec(t, "UPDATE payment.payments SET provider = 'old_provider' WHERE id = $1", p)
	f.clearJobs()
	_, err := f.module.CreatePaymentRefund(context.Background(), RefundRequest{OrderNo: "RX-3", Amount: 40, RequestKey: "k"})
	wantKind(t, err, apperr.KindFailedPrecondition, "別的 provider 的付款")
	if f.refundCount(t, "RX-3") != 0 || len(f.movements(t, "RX-3")) != 1 || len(f.jobIDs(t, kindRefundCreate, "refund_id")) != 0 {
		t.Fatal("被拒絕的退款留下了列或 job")
	}
}

func TestARefundOfAPaymentOfAnotherProviderIsNeitherRoutedNorSynced(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	p := f.paidPayment(t, "RX-4", 100)
	f.fake.NextRefundState(ChargeRefundPending)
	r := f.createRefund(t, "RX-4", "k", 100, false)
	must(t, f.runRefund(r.ID, false))
	ext := f.refundText(t, "external_refund_id", r.ID)
	f.exec(t, "UPDATE payment.payments SET provider = 'old_provider' WHERE id = $1", p.ID)
	must(t, f.fake.SetRefundState(ext, ChargeRefundSucceeded, ""))
	f.clearJobs()
	f.receive(t, "evt-old", ext)
	if ids := f.jobIDs(t, kindRefundSync, "refund_id"); len(ids) != 0 {
		t.Fatalf("別的 provider 的退款事件排了同步：%v", ids)
	}
	must(t, f.module.AdoptPaymentRefund(context.Background(), ext))
	if !f.processed(t, "evt-old") || f.refundText(t, "status", r.ID) != "REFUNDING" {
		t.Fatalf("對回之後沒標已處理或動了別的 provider 的退款：%s", f.refundText(t, "status", r.ID))
	}
	f.syncRefund(t, context.Background(), r.ID)
	if f.refundText(t, "status", r.ID) != "REFUNDING" || len(f.refundChanges) != 0 {
		t.Fatalf("同步動了別的 provider 的退款：%s", f.refundText(t, "status", r.ID))
	}
}

func TestResolvingARefundStageAnomalyFailsWhenThePaymentExternalIDChangedAfterTheEvidence(t *testing.T) {
	t.Parallel()
	var f *chargeFixture
	var paymentID ids.PaymentID
	f = setupChargeWith(t, func(fake *paymenttest.ChargeFake) ChargePort {
		return &afterFindRefund{ChargePort: fake, after: func() {
			f.exec(t, "UPDATE payment.payments SET external_payment_id = 'pi_changed' WHERE id = $1", paymentID)
		}}
	})
	p := f.paidPayment(t, "RX-5", 100)
	paymentID = p.ID
	r := f.createRefund(t, "RX-5", "k", 100, false)
	f.fake.FailRefundAfterCreate(errors.New("回應逾時"))
	if err := f.runRefund(r.ID, false); err == nil {
		t.Fatal("回應遺失沒有回錯誤")
	}
	must(t, f.fake.SetRefundAmount(f.fake.RefundIDs()[0], 1))
	must(t, f.runRefund(r.ID, false))
	ext := f.fake.RefundIDs()[0]
	must(t, f.fake.SetRefundAmount(ext, 100))
	err := f.module.ResolveAnomaly(context.Background(), f.admin(), AnomalyRefund, f.refundAttemptID(t, r.ID).UUID(), AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "核對 provider 之後確認已執行", ext)
	wantKind(t, err, apperr.KindFailedPrecondition, "付款外部 ID 變了")
	if f.refundText(t, "status", r.ID) != "ANOMALY" || f.auditCount(t) != 0 {
		t.Fatalf("結案改動了列：%s", f.refundText(t, "status", r.ID))
	}
}

type afterFindRefund struct {
	ChargePort
	after func()
}

func (a *afterFindRefund) FindRefund(ctx context.Context, externalPaymentID, attemptID string, createdAfter time.Time) (ChargeRefundSnapshot, bool, error) {
	snap, found, err := a.ChargePort.FindRefund(ctx, externalPaymentID, attemptID, createdAfter)
	a.after()
	return snap, found, err
}

func TestAFailedSnapshotForARefundAlreadyFailedLocallyOnlyRecordsTheExternalID(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RZ-3", 100)
	r := f.createRefund(t, "RZ-3", "k", 100, false)
	f.fake.FailRefundAfterCreate(errors.New("回應逾時"))
	if err := f.runRefund(r.ID, false); err == nil {
		t.Fatal("回應遺失沒有回錯誤")
	}
	ext := f.fake.RefundIDs()[0]
	must(t, f.fake.SetRefundState(ext, ChargeRefundFailed, "declined"))
	f.now = f.now.Add(PaymentResendWindow + time.Minute)
	f.fake.AfterNextFindRefund(func() {
		f.exec(t, "UPDATE payment.refund_attempts SET state = 'FAILED', failure_reason = 'admin_resolved', closed_at = $2, external_refund_id = NULL WHERE refund_id = $1", r.ID, f.now)
		f.exec(t, "UPDATE payment.refunds SET status = 'NEEDS_ACTION' WHERE id = $1", r.ID)
	})
	must(t, f.runRefund(r.ID, false))
	if f.refundText(t, "status", r.ID) != "NEEDS_ACTION" || f.refundText(t, "failure_reason", r.ID) != "admin_resolved" || f.refundText(t, "external_refund_id", r.ID) != ext {
		t.Fatalf("狀態 %s，原因 %s，外部 ID %s", f.refundText(t, "status", r.ID), f.refundText(t, "failure_reason", r.ID), f.refundText(t, "external_refund_id", r.ID))
	}
	if len(f.refundChanges) != 0 {
		t.Fatalf("已經失敗的退款又發了 %d 個 RefundChanged：%+v", len(f.refundChanges), f.refundChanges)
	}
}

func TestAThrottledRefundKeepsTheKeyAndTheAttemptAndIsRetriedWithThem(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RT-1", 100)
	r := f.createRefund(t, "RT-1", "k", 50, false)
	key := f.refundKey(t, r.ID)
	f.fake.FailRefund(errThrottled)
	if err := f.runRefund(r.ID, false); err == nil || !errors.Is(err, ErrChargeThrottled) {
		t.Fatalf("被限流：%v", err)
	}
	if f.refundKey(t, r.ID) != key || f.refundAttempts(t, r.ID, false) != 1 || f.refundText(t, "status", r.ID) != "PENDING" {
		t.Fatal("被限流卻換了鍵或寫了新嘗試")
	}
	must(t, f.runRefund(r.ID, false))
	if keys := f.fake.RefundKeys(); len(keys) != 2 || keys[0] != key || keys[1] != key || f.refundText(t, "status", r.ID) != "SUCCEEDED" || f.fake.Refunds() != 1 {
		t.Fatalf("限流之後用同一把鍵重試：%v，%s", f.fake.RefundKeys(), f.refundText(t, "status", r.ID))
	}
	if f.refundAttemptText(t, "external_refund_id", r.ID) == "" || f.refundAttemptText(t, "external_refund_id", r.ID) != f.refundText(t, "external_refund_id", r.ID) || f.refundAttemptText(t, "state", r.ID) != "SUCCEEDED" || f.refundAttemptText(t, "called_at", r.ID) == "" {
		t.Fatalf("嘗試列沒有記外部退款 ID 與結果：%q %q", f.refundAttemptText(t, "external_refund_id", r.ID), f.refundAttemptText(t, "state", r.ID))
	}
}

func TestARepeatedlyThrottledFirstRefundKeepsItsCallTimeAndKeyAndIsNeverLookedUpOrFailed(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RT-3", 100)
	r := f.createRefund(t, "RT-3", "k", 50, false)
	key := f.refundKey(t, r.ID)
	f.fake.FailRefund(errThrottled)
	if err := f.runRefund(r.ID, false); !errors.Is(err, ErrChargeThrottled) {
		t.Fatalf("被限流：%v", err)
	}
	called := f.refundAttemptText(t, "called_at", r.ID)
	if called == "" {
		t.Fatal("第一次呼叫被限流之後 called_at 仍要保留")
	}
	for range 2 {
		f.now = f.now.Add(time.Hour)
		f.fake.FailRefund(errThrottled)
		if err := f.runRefund(r.ID, false); !errors.Is(err, ErrChargeThrottled) {
			t.Fatalf("持續限流：%v", err)
		}
		if f.refundText(t, "status", r.ID) != "PENDING" || f.refundKey(t, r.ID) != key || f.fake.LookupCalls() != 0 || f.refundAttemptText(t, "called_at", r.ID) != called {
			t.Fatalf("持續限流之後：%s，查回 %d 次", f.refundText(t, "status", r.ID), f.fake.LookupCalls())
		}
		if !strings.Contains(f.logs.String(), "payment.refund_throttled") {
			t.Fatalf("限流沒有寫出限流 WARN log：%s", f.logs.String())
		}
	}
	f.now = f.now.Add(time.Hour)
	must(t, f.runRefund(r.ID, false))
	keys := f.fake.RefundKeys()
	if f.refundText(t, "status", r.ID) != "SUCCEEDED" || f.fake.Refunds() != 1 || f.fake.LookupCalls() != 0 || len(keys) != 4 || keys[0] != key || keys[3] != key || f.refundAttempts(t, r.ID, false) != 1 || f.refundAttemptText(t, "called_at", r.ID) != called {
		t.Fatalf("限流結束之後：%s，鍵 %v", f.refundText(t, "status", r.ID), keys)
	}
}

func TestAThrottledFirstRefundPastTheResendWindowIsLookedUpAndNotFailedBeforeTheNotFoundWait(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RT-6", 100)
	r := f.createRefund(t, "RT-6", "k", 50, false)
	key := f.refundKey(t, r.ID)
	f.fake.FailRefund(errThrottled)
	if err := f.runRefund(r.ID, false); !errors.Is(err, ErrChargeThrottled) {
		t.Fatalf("被限流：%v", err)
	}
	f.pastResendWindow()
	if err := f.runRefund(r.ID, false); err == nil {
		t.Fatal("查無但還沒滿等待時間應回錯誤")
	}
	if f.refundText(t, "status", r.ID) != "PENDING" || f.refundKey(t, r.ID) != key || f.refundAttempts(t, r.ID, false) != 1 || f.fake.RefundCalls() != 1 {
		t.Fatalf("過視窗之後：%s，呼叫 %d 次", f.refundText(t, "status", r.ID), f.fake.RefundCalls())
	}
}

func TestAThrottledResendOfAnUnknownRefundKeepsItsCallTime(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RT-4", 100)
	r := f.createRefund(t, "RT-4", "k", 50, false)
	f.fake.FailRefundAfterCreate(errors.New("回應逾時"))
	if err := f.runRefund(r.ID, false); err == nil {
		t.Fatal("回應遺失沒有回錯誤")
	}
	called := f.refundAttemptText(t, "called_at", r.ID)
	f.fake.FailRefund(errThrottled)
	if err := f.runRefund(r.ID, false); !errors.Is(err, ErrChargeThrottled) {
		t.Fatalf("重送被限流：%v", err)
	}
	if f.refundAttemptText(t, "called_at", r.ID) != called || called == "" {
		t.Fatal("重送被限流不應動第一次呼叫的時刻")
	}
	f.pastResendWindow()
	must(t, f.runRefund(r.ID, false))
	if f.refundText(t, "status", r.ID) != "SUCCEEDED" || f.fake.Refunds() != 1 || f.fake.LookupCalls() != 1 {
		t.Fatalf("過視窗之後：%s，查回 %d 次", f.refundText(t, "status", r.ID), f.fake.LookupCalls())
	}
}

func TestARefundLookupFailureIsNotPickedUpAgainByTheSweepWithinTheIdleTime(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RT-5", 100)
	r := f.createRefund(t, "RT-5", "k", 50, false)
	f.fake.FailRefundAfterCreate(errors.New("回應逾時"))
	if err := f.runRefund(r.ID, false); err == nil {
		t.Fatal("回應遺失沒有回錯誤")
	}
	f.pastResendWindow()
	f.fake.FailLookup(errors.New("查回逾時"))
	if err := f.runRefund(r.ID, false); err == nil {
		t.Fatal("查回失敗沒有回錯誤")
	}
	f.clearJobs()
	_, _, err := f.module.SweepPayments(context.Background())
	must(t, err)
	if len(f.jobIDs(t, kindRefundCreate, "refund_id")) != 0 {
		t.Fatal("剛查回失敗的退款又被補掃挑中，失敗次數會在幾輪掃描內到上限")
	}
	f.now = f.now.Add(time.Hour)
	_, _, err = f.module.SweepPayments(context.Background())
	must(t, err)
	if ids := f.jobIDs(t, kindRefundCreate, "refund_id"); len(ids) != 1 || ids[0] != r.ID.UUID() {
		t.Fatalf("閒置之後沒有補排：%v", ids)
	}
}

func TestALostRefundAfterACachedRefusalIsLookedUpWithTheCurrentAttemptKey(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RT-2", 100)
	r := f.createRefund(t, "RT-2", "k", 50, false)
	f.fake.FailRefund(fmt.Errorf("%w：balance_insufficient", ErrChargeRetryableRefusal))
	if err := f.runRefund(r.ID, false); err == nil {
		t.Fatal("被拒絕沒有回錯誤")
	}
	key1 := f.refundKey(t, r.ID)
	f.fake.FailRefundAfterCreate(errors.New("回應逾時"))
	if err := f.runRefund(r.ID, false); err == nil {
		t.Fatal("回應遺失沒有回錯誤")
	}
	f.pastResendWindow()
	must(t, f.runRefund(r.ID, false))
	if f.refundText(t, "status", r.ID) != "SUCCEEDED" || f.fake.Refunds() != 1 || f.fake.LookupCalls() != 1 || f.refundKey(t, r.ID) != key1 {
		t.Fatalf("查回：%s，provider %d 筆，查回 %d 次", f.refundText(t, "status", r.ID), f.fake.Refunds(), f.fake.LookupCalls())
	}
}

func (f *chargeFixture) refundClosures(t *testing.T, orderNos ...string) map[string]OrderRefundClosure {
	t.Helper()
	rows, err := f.module.RefundClosureByOrderNos(context.Background(), orderNos)
	must(t, err)
	out := map[string]OrderRefundClosure{}
	for _, r := range rows {
		out[r.OrderNo] = r
	}
	if len(out) != len(rows) {
		t.Fatalf("同一張訂單回了多列：%+v", rows)
	}
	return out
}

func TestRefundClosureStaysOpenUntilEveryRefundOfTheOrderSucceeded(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RC-1", 100)
	f.paidPayment(t, "RC-2", 100)
	if got := f.refundClosures(t, "RC-1", "RC-2", "RC-無"); len(got) != 0 {
		t.Fatalf("沒有退款列的訂單不回傳：%+v", got)
	}
	first := f.createRefund(t, "RC-1", "rc-first", 10, false)
	second := f.createRefund(t, "RC-1", "rc-second", 10, false)
	succeed := func(id ids.RefundID, at time.Time) {
		f.setRefundStatus(t, id, "SUCCEEDED")
		f.exec(t, "UPDATE payment.refunds SET status_changed_at = $2 WHERE id = $1", id, at)
	}
	early, late := f.now.Add(time.Hour), f.now.Add(2*time.Hour)
	succeed(first.ID, late)
	for _, status := range []string{"PENDING", "REFUNDING", "NEEDS_ACTION", "ANOMALY"} {
		f.setRefundStatus(t, second.ID, status)
		f.exec(t, "UPDATE payment.refunds SET status_changed_at = $2 WHERE id = $1", second.ID, late.Add(time.Hour))
		got := f.refundClosures(t, "RC-1", "RC-2")
		c, ok := got["RC-1"]
		if len(got) != 1 || !ok || !c.HasOpen || c.LastClosedAt == nil || !c.LastClosedAt.Equal(late) {
			t.Fatalf("%s：%+v", status, got)
		}
	}
	succeed(second.ID, early)
	c := f.refundClosures(t, "RC-1")["RC-1"]
	if c.HasOpen || c.LastClosedAt == nil || !c.LastClosedAt.Equal(late) {
		t.Fatalf("全部成功後：%+v", c)
	}
}
