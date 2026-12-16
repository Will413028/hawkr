//go:build integration

package payment_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
)

func (f *chargeFixture) topupDone(t *testing.T, orderNo string) (PaymentTransfer, PaymentRefund) {
	t.Helper()
	tr, r := f.topupSending(t, orderNo)
	must(t, f.module.TopUpPaymentTransfer(context.Background(), r.ID, false))
	if f.topupOf(t, r.ID) != "DONE" {
		t.Fatalf("前置：補差額 %s", f.topupOf(t, r.ID))
	}
	return tr, r
}

type segRow struct {
	Seq    int
	Target string
	Ext    string
	Amount int64
	Status string
}

func (f *chargeFixture) segments(t *testing.T, refundID interface{ String() string }) []segRow {
	t.Helper()
	ctx := context.Background()
	rows, err := f.db.Conn(ctx).Query(ctx, `SELECT seq, COALESCE(target_refund_id::text, ''), target_external_id, amount, status FROM payment.refund_reversals WHERE refund_id = $1::uuid ORDER BY seq`, refundID.String())
	must(t, err)
	defer rows.Close()
	var out []segRow
	for rows.Next() {
		var r segRow
		must(t, rows.Scan(&r.Seq, &r.Target, &r.Ext, &r.Amount, &r.Status))
		out = append(out, r)
	}
	must(t, rows.Err())
	return out
}

func TestAFullRefundAfterATopUpRecoversTheOriginalTransferAndTheTopUpExactly(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	tr, topup := f.topupDone(t, "RT-1")
	topupExt := f.refundText(t, "topup_external_id", topup.ID)
	r := f.createRefund(t, "RT-1", "full", 100, false)
	if r.ReversalAmount != 100 || r.ReversalStatus != ReversalWaiting {
		t.Fatalf("預留沒有含補差額轉帳：%+v", r)
	}
	f.clearJobs()
	must(t, f.runRefund(r.ID, false))
	want := []segRow{
		{Seq: 0, Target: "", Ext: f.transferText(t, "external_transfer_id", tr.ID), Amount: 70, Status: "REVERSING"},
		{Seq: 1, Target: topup.ID.String(), Ext: topupExt, Amount: 30, Status: "REVERSING"},
	}
	if got := f.segments(t, r.ID); !slices.Equal(got, want) {
		t.Fatalf("撤回列=%+v，期望 %+v", got, want)
	}
	if ids := f.jobIDs(t, kindTransferReversal, "refund_id"); len(ids) != 1 || ids[0] != r.ID {
		t.Fatalf("撤回 job=%v", ids)
	}
	must(t, f.module.ReversePaymentTransfer(ctx, r.ID, false))
	if f.reversalOf(t, r.ID) != "REVERSED" || f.refundText(t, "reversal_recovered", r.ID) != "100" || f.reversedOf(t, tr.ID) != 70 || f.refundText(t, "topup_reversed_amount", topup.ID) != "30" || f.fake.ReversalCalls() != 2 {
		t.Fatalf("撤回之後：%s，recovered %s，原轉帳 %d，補差額 %s，呼叫 %d", f.reversalOf(t, r.ID), f.refundText(t, "reversal_recovered", r.ID), f.reversedOf(t, tr.ID), f.refundText(t, "topup_reversed_amount", topup.ID), f.fake.ReversalCalls())
	}
	if got := f.fake.ReversalIDs(); len(got) != 2 {
		t.Fatalf("provider 的撤回=%v", got)
	}
	must(t, f.module.ReversePaymentTransfer(ctx, r.ID, false))
	if f.fake.ReversalCalls() != 2 || len(f.anomalies) != 0 {
		t.Fatalf("重跑之後：呼叫 %d，事件 %+v", f.fake.ReversalCalls(), f.anomalies)
	}
	f.noViolations(t)
}

func TestATopUpThatIsNotDoneIsNotCountedInTheReversalCap(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	_, topup := f.topupSending(t, "RT-2")
	r := f.createRefund(t, "RT-2", "full", 100, false)
	if r.ReversalAmount != 70 || f.topupOf(t, topup.ID) != "SENDING" {
		t.Fatalf("預留=%d，補差額 %s", r.ReversalAmount, f.topupOf(t, topup.ID))
	}
	must(t, f.runRefund(r.ID, false))
	if got := f.segments(t, r.ID); len(got) != 1 || got[0].Seq != 0 || got[0].Amount != 70 || got[0].Target != "" {
		t.Fatalf("撤回列=%+v", got)
	}
}

func TestAnUnknownOutcomeOfOneSegmentConvergesByLookupWithoutBlockingTheOther(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	tr, topup := f.topupDone(t, "RT-3")
	r := f.createRefund(t, "RT-3", "full", 100, false)
	must(t, f.runRefund(r.ID, false))
	f.fake.FailReversalAfterCreate(errLost)
	if err := f.module.ReversePaymentTransfer(ctx, r.ID, false); err == nil {
		t.Fatal("回應遺失沒有回錯誤")
	}
	got := f.segments(t, r.ID)
	if len(got) != 2 || got[0].Status != "REVERSING" || got[1].Status != "REVERSED" || f.fake.ReversalCalls() != 2 || f.reversalOf(t, r.ID) != "REVERSING" {
		t.Fatalf("第一輪之後：%+v，呼叫 %d，彙總 %s", got, f.fake.ReversalCalls(), f.reversalOf(t, r.ID))
	}
	f.now = f.now.Add(PaymentResendWindow + time.Minute)
	must(t, f.module.ReversePaymentTransfer(ctx, r.ID, false))
	if f.reversalOf(t, r.ID) != "REVERSED" || f.fake.ReversalCalls() != 2 || f.reversedOf(t, tr.ID) != 70 || f.refundText(t, "topup_reversed_amount", topup.ID) != "30" || f.fake.LookupCalls() != 1 {
		t.Fatalf("查回之後：%s，呼叫 %d，原轉帳 %d，查回 %d 次", f.reversalOf(t, r.ID), f.fake.ReversalCalls(), f.reversedOf(t, tr.ID), f.fake.LookupCalls())
	}
}

func TestASegmentAnomalyHoldsTheReservationAndIsResolvedPerSegment(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	_, topup := f.topupDone(t, "RT-4")
	r := f.createRefund(t, "RT-4", "full", 100, false)
	must(t, f.runRefund(r.ID, false))
	f.fake.FailReversalAfterCreate(nil, errLost)
	if err := f.module.ReversePaymentTransfer(ctx, r.ID, false); err == nil {
		t.Fatal("回應遺失沒有回錯誤")
	}
	f.now = f.now.Add(PaymentResendWindow + time.Minute)
	boom := errors.New("查回逾時")
	for i := 0; i < PaymentLookupFailureLimit; i++ {
		f.fake.FailLookup(boom)
		_ = f.module.ReversePaymentTransfer(ctx, r.ID, false)
	}
	got := f.segments(t, r.ID)
	if len(got) != 2 || got[0].Status != "REVERSED" || got[1].Status != "ANOMALY" || f.reversalOf(t, r.ID) != "ANOMALY" || f.refundText(t, "reversal_recovered", r.ID) != "70" || len(f.anomalies) == 0 {
		t.Fatalf("ANOMALY 之後：%+v，彙總 %s，recovered %s", got, f.reversalOf(t, r.ID), f.refundText(t, "reversal_recovered", r.ID))
	}
	segID := f.text(t, "SELECT id::text FROM payment.refund_reversals WHERE refund_id = $1 AND seq = 1", r.ID)
	ids := f.fake.ReversalIDs()
	if len(ids) != 2 {
		t.Fatalf("provider 的撤回=%v", ids)
	}
	evidence := ""
	for _, id := range ids {
		if id != f.text(t, "SELECT external_id FROM payment.refund_reversals WHERE refund_id = $1 AND seq = 0", r.ID) {
			evidence = id
		}
	}
	must(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyReversal, uuid.MustParse(segID), AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "核對 provider 之後確認已執行", evidence))
	if f.reversalOf(t, r.ID) != "REVERSED" || f.refundText(t, "reversal_recovered", r.ID) != "100" || f.refundText(t, "topup_reversed_amount", topup.ID) != "30" || f.auditCount(t) != 1 {
		t.Fatalf("結案之後：%s，recovered %s，補差額撤回 %s", f.reversalOf(t, r.ID), f.refundText(t, "reversal_recovered", r.ID), f.refundText(t, "topup_reversed_amount", topup.ID))
	}
}

func TestConcurrentRefundsNeverReverseMoreThanEachTransferOrTheTotal(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	tr, topup := f.topupDone(t, "RT-5")
	a := f.createRefund(t, "RT-5", "a", 60, false)
	b := f.createRefund(t, "RT-5", "b", 40, false)
	if a.ReversalAmount != 60 || b.ReversalAmount != 40 {
		t.Fatalf("預留 %d %d", a.ReversalAmount, b.ReversalAmount)
	}
	run := func(fns ...func() error) {
		t.Helper()
		errs := make(chan error, len(fns))
		var wg sync.WaitGroup
		for _, fn := range fns {
			wg.Add(1)
			go func() {
				defer wg.Done()
				errs <- fn()
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			must(t, err)
		}
	}
	run(
		func() error { return f.runRefund(a.ID, false) },
		func() error { return f.runRefund(b.ID, false) },
	)
	run(
		func() error { return f.module.ReversePaymentTransfer(ctx, a.ID, false) },
		func() error { return f.module.ReversePaymentTransfer(ctx, b.ID, false) },
		func() error { return f.module.ReversePaymentTransfer(ctx, a.ID, false) },
		func() error { return f.module.ReversePaymentTransfer(ctx, b.ID, false) },
	)
	if f.reversedOf(t, tr.ID) != 70 || f.refundText(t, "topup_reversed_amount", topup.ID) != "30" || f.reversalOf(t, a.ID) != "REVERSED" || f.reversalOf(t, b.ID) != "REVERSED" || len(f.fake.ReversalIDs()) != 3 {
		t.Fatalf("併發之後：原轉帳 %d，補差額 %s，彙總 %s %s，provider 撤回 %d", f.reversedOf(t, tr.ID), f.refundText(t, "topup_reversed_amount", topup.ID), f.reversalOf(t, a.ID), f.reversalOf(t, b.ID), len(f.fake.ReversalIDs()))
	}
	if f.count(t, "SELECT COALESCE(SUM(amount), 0) FROM payment.refund_reversals WHERE payment_order_id = $1 AND status = 'REVERSED'", tr.PaymentOrderID) != 100 {
		t.Fatal("撤回列的總額不是 100")
	}
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE payment.refunds SET topup_reversed_amount = amount + 1 WHERE id = $1", topup.ID)
	if err == nil {
		t.Fatal("補差額轉帳的累計撤回額超過額度卻沒被擋下")
	}
	f.noViolations(t)
}

func TestASegmentBeyondTheTopUpRemainingGoesToAnomalyWithoutCallingTheProvider(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	tr, topup := f.topupDone(t, "RT-6")
	r := f.createRefund(t, "RT-6", "full", 100, false)
	must(t, f.runRefund(r.ID, false))
	f.exec(t, "UPDATE payment.refunds SET topup_reversed_amount = 10 WHERE id = $1", topup.ID)
	must(t, f.module.ReversePaymentTransfer(ctx, r.ID, false))
	got := f.segments(t, r.ID)
	if len(got) != 2 || got[0].Status != "REVERSED" || got[1].Status != "ANOMALY" || f.fake.ReversalCalls() != 1 || f.reversedOf(t, tr.ID) != 70 {
		t.Fatalf("超額之後：%+v，呼叫 %d，原轉帳 %d", got, f.fake.ReversalCalls(), f.reversedOf(t, tr.ID))
	}
	if f.reversalOf(t, r.ID) != "ANOMALY" || f.refundText(t, "reversal_reason", r.ID) != "reversal_exceeds_remaining" || f.refundText(t, "topup_reversed_amount", topup.ID) != "10" {
		t.Fatalf("彙總 %s，原因 %s", f.reversalOf(t, r.ID), f.refundText(t, "reversal_reason", r.ID))
	}
}

func TestTheRefundAggregateIsAnomalyWhileAnotherSegmentIsStillReversing(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	tr, topup := f.topupDone(t, "RT-7")
	r := f.createRefund(t, "RT-7", "full", 100, false)
	must(t, f.runRefund(r.ID, false))
	f.exec(t, "UPDATE payment.transfers SET reversed_amount = 50 WHERE id = $1", tr.ID)
	f.fake.FailReversal(errors.New("連線逾時"))
	if err := f.module.ReversePaymentTransfer(ctx, r.ID, false); err == nil {
		t.Fatal("補差額那列暫時性失敗沒有回錯誤")
	}
	got := f.segments(t, r.ID)
	if len(got) != 2 || got[0].Status != "ANOMALY" || got[1].Status != "REVERSING" || f.reversalOf(t, r.ID) != "ANOMALY" || f.refundText(t, "reversal_reason", r.ID) != "reversal_exceeds_remaining" {
		t.Fatalf("第一輪之後：%+v，彙總 %s", got, f.reversalOf(t, r.ID))
	}
	must(t, f.module.ReversePaymentTransfer(ctx, r.ID, false))
	if f.reversalOf(t, r.ID) != "ANOMALY" || f.refundText(t, "reversal_recovered", r.ID) != "30" || f.refundText(t, "topup_reversed_amount", topup.ID) != "30" {
		t.Fatalf("重試之後：%s，recovered %s", f.reversalOf(t, r.ID), f.refundText(t, "reversal_recovered", r.ID))
	}
	must(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyReversal, f.reversalID(t, r.ID), AnomalyFailed, ResolutionProviderNotExecuted, "核對 provider 之後確認沒有執行", ""))
	if f.reversalOf(t, r.ID) != "RELEASED" || f.refundText(t, "reversal_reason", r.ID) != "admin_resolved" || f.refundText(t, "reversal_recovered", r.ID) != "30" || f.reversedOf(t, tr.ID) != 50 {
		t.Fatalf("結案之後：%s %s，recovered %s", f.reversalOf(t, r.ID), f.refundText(t, "reversal_reason", r.ID), f.refundText(t, "reversal_recovered", r.ID))
	}
}
