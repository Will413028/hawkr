//go:build integration

package payment_test

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

const kindTransferTopup = "payment.transfer_topup"

var errRefundDeclined = fmt.Errorf("%w：卡片已失效", ErrChargePermanent)

func (f *chargeFixture) topupOf(t *testing.T, refundID interface{ String() string }) string {
	t.Helper()
	return f.text(t, "SELECT topup_status FROM payment.refunds WHERE id = $1::uuid", refundID.String())
}

func (f *chargeFixture) topupSending(t *testing.T, orderNo string) (PaymentTransfer, PaymentRefund) {
	t.Helper()
	f.paidPayment(t, orderNo, 100)
	f.enableAccount(t, 7, "acct_seller_7", true)
	tr := f.requestTransfer(t, orderNo)
	r := f.createRefund(t, orderNo, "k", 30, false)
	must(t, f.runTransfer(tr.ID, false))
	f.fake.FailRefund(errRefundDeclined)
	f.clearJobs()
	must(t, f.runRefund(r.ID, false))
	if f.refundText(t, "status", r.ID) != "FAILED" || f.topupOf(t, r.ID) != "SENDING" {
		t.Fatalf("前置：退款 %s，補差額 %s", f.refundText(t, "status", r.ID), f.topupOf(t, r.ID))
	}
	return tr, r
}

func TestADeductedRefundThatFailsGetsExactlyOneTopUpTransferToTheSeller(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	tr, r := f.topupSending(t, "TU-1")
	if f.refundText(t, "transfer_deducted", r.ID) != "true" {
		t.Fatalf("退款沒有標成已算進轉帳金額：%s", f.refundText(t, "transfer_deducted", r.ID))
	}
	if ids := f.jobIDs(t, kindTransferTopup, "refund_id"); len(ids) != 1 || ids[0] != r.ID {
		t.Fatalf("補差額 job=%v", ids)
	}
	must(t, f.module.TopUpPaymentTransfer(ctx, r.ID, false))
	if got := f.fake.TransferAmounts(); len(got) != 2 || got[0] != 70 || got[1] != 30 {
		t.Fatalf("provider 收到的轉帳金額=%v", got)
	}
	if keys := f.fake.TransferKeys(); len(keys) != 2 || keys[0] == keys[1] {
		t.Fatalf("補差額沒有用新的冪等鍵：%v", keys)
	}
	ext := f.refundText(t, "topup_external_id", r.ID)
	if f.topupOf(t, r.ID) != "DONE" || ext == "" || ext == f.transferText(t, "external_transfer_id", tr.ID) || !slices.Contains(f.fake.TransferIDs(), ext) || f.fake.Transfers() != 2 {
		t.Fatalf("補差額之後：%s，外部 ID %q，provider 的轉帳 %v", f.topupOf(t, r.ID), ext, f.fake.TransferIDs())
	}
	if f.count(t, "SELECT count(*) FROM payment.transfers WHERE payment_order_id = $1", tr.PaymentOrderID) != 1 || f.transferText(t, "amount", tr.ID) != "70" || f.transferText(t, "status", tr.ID) != "SUCCEEDED" || f.reversedOf(t, tr.ID) != 0 {
		t.Fatalf("轉帳列被補差額改動：%s 金額 %s", f.transferText(t, "status", tr.ID), f.transferText(t, "amount", tr.ID))
	}
	must(t, f.module.TopUpPaymentTransfer(ctx, r.ID, false))
	must(t, f.runRefund(r.ID, false))
	if f.fake.TransferCalls() != 2 || len(f.jobIDs(t, kindTransferTopup, "refund_id")) != 1 || len(f.anomalies) != 0 {
		t.Fatalf("重跑之後：provider 呼叫 %d 次，job %d 個，事件 %+v", f.fake.TransferCalls(), len(f.jobIDs(t, kindTransferTopup, "refund_id")), f.anomalies)
	}
	f.noViolations(t)
}

func TestARefundThatWasNotDeductedFromTheTransferNeedsNoTopUpWhenItFails(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	_, tr := f.transferred(t, "TU-2")
	r := f.createRefund(t, "TU-2", "k", 40, false)
	if f.refundText(t, "transfer_deducted", r.ID) != "false" {
		t.Fatalf("轉帳成立之後的退款被標成已算進轉帳金額")
	}
	f.fake.FailRefund(errRefundDeclined)
	f.clearJobs()
	must(t, f.runRefund(r.ID, false))
	if f.refundText(t, "status", r.ID) != "FAILED" || f.topupOf(t, r.ID) != "NONE" || len(f.jobIDs(t, kindTransferTopup, "refund_id")) != 0 {
		t.Fatalf("退款 %s，補差額 %s", f.refundText(t, "status", r.ID), f.topupOf(t, r.ID))
	}
	must(t, f.module.TopUpPaymentTransfer(ctx, r.ID, false))
	if f.fake.TransferCalls() != 1 || f.transferText(t, "amount", tr.ID) != "100" || len(f.anomalies) != 0 {
		t.Fatalf("不該補差額：provider 呼叫 %d 次，事件 %+v", f.fake.TransferCalls(), f.anomalies)
	}
	f.noViolations(t)
}

func TestATopUpWaitsForTheTransferToSucceedBeforeItStarts(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "TU-3", 100)
	f.enableAccount(t, 7, "acct_seller_7", true)
	tr := f.requestTransfer(t, "TU-3")
	r := f.createRefund(t, "TU-3", "k", 20, false)
	f.fake.FailTransferAfterCreate(errLost)
	if err := f.runTransfer(tr.ID, false); err == nil || f.transferText(t, "status", tr.ID) != "PENDING" {
		t.Fatalf("前置：%v，轉帳 %s", err, f.transferText(t, "status", tr.ID))
	}
	f.fake.FailRefund(errRefundDeclined)
	f.clearJobs()
	must(t, f.runRefund(r.ID, false))
	if f.topupOf(t, r.ID) != "WAITING" || len(f.jobIDs(t, kindTransferTopup, "refund_id")) != 0 {
		t.Fatalf("轉帳還沒成立就開始補差額：%s", f.topupOf(t, r.ID))
	}
	if err := f.module.TopUpPaymentTransfer(ctx, r.ID, false); err != nil || f.fake.TransferCalls() != 1 {
		t.Fatalf("WAITING 的補差額被執行：%v，provider 呼叫 %d 次", err, f.fake.TransferCalls())
	}
	must(t, f.runTransfer(tr.ID, false))
	if f.transferText(t, "status", tr.ID) != "SUCCEEDED" || f.topupOf(t, r.ID) != "SENDING" {
		t.Fatalf("轉帳成立之後：%s %s", f.transferText(t, "status", tr.ID), f.topupOf(t, r.ID))
	}
	if ids := f.jobIDs(t, kindTransferTopup, "refund_id"); len(ids) != 1 || ids[0] != r.ID {
		t.Fatalf("轉帳成立的 transaction 沒有排補差額 job：%v", ids)
	}
	must(t, f.module.TopUpPaymentTransfer(ctx, r.ID, false))
	if got := f.fake.TransferAmounts(); len(got) != 3 || got[0] != 80 || got[1] != 80 || got[2] != 20 || f.fake.Transfers() != 2 || f.topupOf(t, r.ID) != "DONE" {
		t.Fatalf("補差額之後：金額 %v，provider 的轉帳 %d 筆，狀態 %s", got, f.fake.Transfers(), f.topupOf(t, r.ID))
	}
	f.noViolations(t)
}

func TestAKeyRotationReleasesTheTopUpOfARefundTheNewAmountNoLongerCounts(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "TU-4", 100)
	f.enableAccount(t, 7, "acct_seller_7", true)
	tr := f.requestTransfer(t, "TU-4")
	r := f.createRefund(t, "TU-4", "k", 30, false)
	f.fake.FailTransfer(errInsufficientFunds)
	if err := f.runTransfer(tr.ID, false); err == nil || f.transferText(t, "called_at", tr.ID) != "" {
		t.Fatalf("前置：%v", err)
	}
	f.fake.FailRefund(errRefundDeclined)
	must(t, f.runRefund(r.ID, false))
	if f.topupOf(t, r.ID) != "WAITING" {
		t.Fatalf("換鍵之後退款失敗：%s", f.topupOf(t, r.ID))
	}
	f.clearJobs()
	must(t, f.runTransfer(tr.ID, false))
	if got := f.fake.TransferAmounts(); len(got) != 2 || got[0] != 70 || got[1] != 100 {
		t.Fatalf("provider 收到的金額=%v", got)
	}
	if f.topupOf(t, r.ID) != "RELEASED" || f.refundText(t, "topup_reason", r.ID) != "counted_in_new_amount" || f.refundText(t, "transfer_deducted", r.ID) != "false" || len(f.jobIDs(t, kindTransferTopup, "refund_id")) != 0 {
		t.Fatalf("補差額沒有釋出：%s %s deducted=%s", f.topupOf(t, r.ID), f.refundText(t, "topup_reason", r.ID), f.refundText(t, "transfer_deducted", r.ID))
	}
	must(t, f.module.TopUpPaymentTransfer(ctx, r.ID, false))
	if f.fake.Transfers() != 1 || f.transferText(t, "amount", tr.ID) != "100" {
		t.Fatalf("賣家多收：provider 的轉帳 %d 筆", f.fake.Transfers())
	}
	f.noViolations(t)
}

func TestAPermanentlyFailedTransferReleasesTheWaitingTopUp(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "TU-5", 100)
	f.enableAccount(t, 7, "acct_seller_7", true)
	tr := f.requestTransfer(t, "TU-5")
	r := f.createRefund(t, "TU-5", "k", 30, false)
	f.fake.FailTransferAfterCreate(errLost)
	if err := f.runTransfer(tr.ID, false); err == nil {
		t.Fatal("回應遺失沒有回錯誤")
	}
	f.fake.FailRefund(errRefundDeclined)
	must(t, f.runRefund(r.ID, false))
	if f.topupOf(t, r.ID) != "WAITING" {
		t.Fatalf("前置：%s", f.topupOf(t, r.ID))
	}
	f.fake.FailTransfer(fmt.Errorf("%w：目的帳戶不能收款", ErrChargePermanent))
	must(t, f.runTransfer(tr.ID, false))
	if f.transferText(t, "status", tr.ID) != "FAILED" || f.topupOf(t, r.ID) != "RELEASED" || f.refundText(t, "topup_reason", r.ID) != "transfer_failed" || f.refundText(t, "transfer_deducted", r.ID) != "false" {
		t.Fatalf("轉帳失敗之後：%s %s %s", f.transferText(t, "status", tr.ID), f.topupOf(t, r.ID), f.refundText(t, "topup_reason", r.ID))
	}
	f.noViolations(t)
}

func TestARetryableRefusalOfTheTopUpRotatesItsIdempotencyKey(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	_, r := f.topupSending(t, "TU-6")
	before := f.refundText(t, "topup_idempotency_key", r.ID)
	f.fake.FailTransfer(errInsufficientFunds)
	if err := f.module.TopUpPaymentTransfer(ctx, r.ID, false); err == nil {
		t.Fatal("平台餘額不足沒有回錯誤")
	}
	if after := f.refundText(t, "topup_idempotency_key", r.ID); after == before || f.refundText(t, "topup_called_at", r.ID) != "" || f.topupOf(t, r.ID) != "SENDING" {
		t.Fatalf("換鍵之後：鍵 %s → %s，called_at=%q，狀態 %s", before, after, f.refundText(t, "topup_called_at", r.ID), f.topupOf(t, r.ID))
	}
	must(t, f.module.TopUpPaymentTransfer(ctx, r.ID, false))
	keys := f.fake.TransferKeys()
	if len(keys) != 3 || keys[1] == keys[2] || keys[0] == keys[2] || f.topupOf(t, r.ID) != "DONE" || f.fake.Transfers() != 2 {
		t.Fatalf("補差額的鍵=%v，狀態 %s", keys, f.topupOf(t, r.ID))
	}
	f.noViolations(t)
}

func TestAnUnknownTopUpFoundByLookupCreatesNoSecondTransfer(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	_, r := f.topupSending(t, "TU-7")
	f.fake.FailTransferAfterCreate(errLost)
	if err := f.module.TopUpPaymentTransfer(ctx, r.ID, false); err == nil || f.topupOf(t, r.ID) != "SENDING" || f.refundText(t, "topup_called_at", r.ID) == "" {
		t.Fatalf("前置：%v", err)
	}
	key, calls, lookups := f.refundText(t, "topup_idempotency_key", r.ID), f.fake.TransferCalls(), f.fake.LookupCalls()
	f.pastResendWindow()
	must(t, f.module.TopUpPaymentTransfer(ctx, r.ID, false))
	if f.topupOf(t, r.ID) != "DONE" || f.fake.TransferCalls() != calls || f.fake.Transfers() != 2 || f.fake.LookupCalls() != lookups+1 || f.refundText(t, "topup_idempotency_key", r.ID) != key {
		t.Fatalf("查回之後：%s，呼叫 %d → %d，轉帳 %d 筆，查回 %d 次（之前 %d）", f.topupOf(t, r.ID), calls, f.fake.TransferCalls(), f.fake.Transfers(), f.fake.LookupCalls(), lookups)
	}
	f.noViolations(t)
}

func TestAnUnknownTopUpThatLookupProvesAbsentIsResentWithANewKeyOnlyAfterTheWait(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	_, r := f.topupSending(t, "TU-8")
	f.fake.FailTransfer(errLost)
	if err := f.module.TopUpPaymentTransfer(ctx, r.ID, false); err == nil {
		t.Fatal("呼叫沒有到達 provider 卻沒有回錯誤")
	}
	lost := f.refundText(t, "topup_idempotency_key", r.ID)
	f.pastResendWindow()
	if err := f.module.TopUpPaymentTransfer(ctx, r.ID, false); err == nil || f.refundText(t, "topup_idempotency_key", r.ID) != lost {
		t.Fatalf("未滿 NotFoundAfter 就換鍵或沒有回錯誤：%v", err)
	}
	f.now = f.now.Add(PaymentNotFoundAfter)
	if err := f.module.TopUpPaymentTransfer(ctx, r.ID, false); err == nil || f.refundText(t, "topup_idempotency_key", r.ID) == lost || f.refundText(t, "topup_called_at", r.ID) != "" {
		t.Fatalf("查無滿 NotFoundAfter 之後：%v", err)
	}
	must(t, f.module.TopUpPaymentTransfer(ctx, r.ID, false))
	keys := f.fake.TransferKeys()
	if len(keys) != 3 || keys[1] != lost || keys[2] == lost || f.topupOf(t, r.ID) != "DONE" || f.fake.Transfers() != 2 {
		t.Fatalf("補差額的鍵=%v，狀態 %s，轉帳 %d 筆", keys, f.topupOf(t, r.ID), f.fake.Transfers())
	}
	f.noViolations(t)
}

func TestAPermanentRefusalOfTheTopUpReleasesItAndAlertsTheMoneyAnomaly(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	_, r := f.topupSending(t, "TU-9")
	f.fake.FailTransfer(fmt.Errorf("%w：目的帳戶不能收款", ErrChargePermanent))
	must(t, f.module.TopUpPaymentTransfer(context.Background(), r.ID, false))
	if f.topupOf(t, r.ID) != "RELEASED" || f.refundText(t, "topup_reason", r.ID) != "provider_refused" || len(f.anomalies) != 1 || f.anomalies[0].Kind != AnomalyTopup || f.anomalies[0].ObjectID != r.ID {
		t.Fatalf("永久拒絕之後：%s %s，事件 %+v", f.topupOf(t, r.ID), f.refundText(t, "topup_reason", r.ID), f.anomalies)
	}
	must(t, f.module.TopUpPaymentTransfer(context.Background(), r.ID, false))
	if f.fake.TransferCalls() != 2 {
		t.Fatalf("RELEASED 之後又呼叫了 provider：%d 次", f.fake.TransferCalls())
	}
	f.noViolations(t)
}

func TestATopUpAnomalyIsResolvedOnlyAgainstTheProvidersEvidence(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	tr, r := f.topupSending(t, "TU-10")
	f.fake.FailTransferAfterCreate(errLost)
	if err := f.module.TopUpPaymentTransfer(ctx, r.ID, false); err == nil {
		t.Fatal("回應遺失沒有回錯誤")
	}
	f.pastResendWindow()
	for i := 0; i < PaymentLookupFailureLimit; i++ {
		f.fake.FailLookup(errLost)
		_ = f.module.TopUpPaymentTransfer(ctx, r.ID, false)
	}
	if f.topupOf(t, r.ID) != "ANOMALY" || f.refundText(t, "topup_reason", r.ID) != "lookup_failed" || len(f.anomalies) != 1 || f.anomalies[0].Kind != AnomalyTopup {
		t.Fatalf("查回連續失敗之後：%s，事件 %+v", f.topupOf(t, r.ID), f.anomalies)
	}
	calls := f.fake.TransferCalls()
	must(t, f.module.TopUpPaymentTransfer(ctx, r.ID, false))
	if f.fake.TransferCalls() != calls {
		t.Fatal("ANOMALY 的補差額被重送")
	}
	wantKind(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyTopup, r.ID, AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "核對 provider 之後確認已執行", f.transferText(t, "external_transfer_id", tr.ID)), apperr.KindFailedPrecondition, "證據是轉帳而不是補差額")
	var ext string
	for _, id := range f.fake.TransferIDs() {
		if id != f.transferText(t, "external_transfer_id", tr.ID) {
			ext = id
		}
	}
	audits := f.auditCount(t)
	must(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyTopup, r.ID, AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "核對 provider 之後確認已執行", ext))
	if f.topupOf(t, r.ID) != "DONE" || f.refundText(t, "topup_external_id", r.ID) != ext || f.auditCount(t) != audits+1 {
		t.Fatalf("結案成功之後：%s %s", f.topupOf(t, r.ID), f.refundText(t, "topup_external_id", r.ID))
	}

	f2 := setupCharge(t)
	_, r2 := f2.topupSending(t, "TU-10b")
	f2.fake.FailTransferAfterCreate(errLost)
	_ = f2.module.TopUpPaymentTransfer(ctx, r2.ID, false)
	f2.pastResendWindow()
	for i := 0; i < PaymentLookupFailureLimit; i++ {
		f2.fake.FailLookup(errLost)
		_ = f2.module.TopUpPaymentTransfer(ctx, r2.ID, false)
	}
	must(t, f2.module.ResolveAnomaly(ctx, f2.admin(), AnomalyTopup, r2.ID, AnomalyFailed, ResolutionProviderNotExecuted, "核對 provider 之後確認沒有執行", ""))
	if f2.topupOf(t, r2.ID) != "RELEASED" || f2.refundText(t, "topup_reason", r2.ID) != "admin_resolved" {
		t.Fatalf("結案成失敗之後：%s", f2.topupOf(t, r2.ID))
	}
	f.noViolations(t)
	f2.noViolations(t)
}

func TestConcurrentRefundFailuresAndTransferSuccessNeverTopUpTwice(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "TU-11", 100)
	f.enableAccount(t, 7, "acct_seller_7", true)
	tr := f.requestTransfer(t, "TU-11")
	a := f.createRefund(t, "TU-11", "a", 20, false)
	b := f.createRefund(t, "TU-11", "b", 10, false)
	f.fake.FailTransferAfterCreate(errLost)
	if err := f.runTransfer(tr.ID, false); err == nil {
		t.Fatal("回應遺失沒有回錯誤")
	}
	f.fake.FailRefund(errRefundDeclined, errRefundDeclined)
	f.clearJobs()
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
		func() error { return f.runTransfer(tr.ID, false) },
	)
	if f.transferText(t, "status", tr.ID) != "SUCCEEDED" || f.topupOf(t, a.ID) != "SENDING" || f.topupOf(t, b.ID) != "SENDING" {
		t.Fatalf("併發之後：轉帳 %s，補差額 %s %s", f.transferText(t, "status", tr.ID), f.topupOf(t, a.ID), f.topupOf(t, b.ID))
	}
	ids := f.jobIDs(t, kindTransferTopup, "refund_id")
	want := []string{a.ID.String(), b.ID.String()}
	got := []string{}
	for _, id := range ids {
		got = append(got, id.String())
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("補差額 job=%v，期望每筆退款一個 %v", got, want)
	}
	run(
		func() error { return f.module.TopUpPaymentTransfer(ctx, a.ID, false) },
		func() error { return f.module.TopUpPaymentTransfer(ctx, a.ID, false) },
		func() error { return f.module.TopUpPaymentTransfer(ctx, b.ID, false) },
		func() error { return f.module.TopUpPaymentTransfer(ctx, b.ID, false) },
	)
	extA, extB := f.refundText(t, "topup_external_id", a.ID), f.refundText(t, "topup_external_id", b.ID)
	if f.topupOf(t, a.ID) != "DONE" || f.topupOf(t, b.ID) != "DONE" || extA == "" || extB == "" || extA == extB || f.fake.Transfers() != 3 || len(f.anomalies) != 0 {
		t.Fatalf("補差額之後：%s %s，轉帳 %d 筆，事件 %+v", f.topupOf(t, a.ID), f.topupOf(t, b.ID), f.fake.Transfers(), f.anomalies)
	}
	f.noViolations(t)
}
