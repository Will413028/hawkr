//go:build integration

package payment_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func shape(rows []movementRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Kind + ":" + r.Status + ":" + strconv.FormatInt(r.Amount, 10)
	}
	return out
}

func wantShape(t *testing.T, got []movementRow, want ...string) {
	t.Helper()
	if g := shape(got); !slices.Equal(g, want) {
		t.Fatalf("移動=%v，預期 %v", g, want)
	}
}

func TestReleaseTransfersTheWholeEntitlementOnceAndIsIdempotent(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "S-1", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	first := f.release(t, "S-1")
	f.now = f.now.Add(time.Minute)
	second := f.release(t, "S-1")
	if first.Amount != 100 || !first.ReleasedAt.Equal(second.ReleasedAt) {
		t.Fatalf("放行=%+v / %+v", first, second)
	}
	f.settle(t)
	f.requeue(t, "S-1")
	f.settle(t)
	wantShape(t, f.movements(t, "S-1"), "TRANSFER:SUCCEEDED:100")
	if f.fake.Transfers() != 1 || f.moved(t, "S-1") != 100 || f.blockedReason(t, "S-1") != "" {
		t.Fatalf("provider 轉帳 %d 筆，已移動 %d，原因 %q", f.fake.Transfers(), f.moved(t, "S-1"), f.blockedReason(t, "S-1"))
	}
	f.noViolations(t)
}

func TestReleaseBeforePaymentIsRefused(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("S-1b", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.create(t, idfixture.Buyer(11), "S-1b")
	_, err := f.module.ReleaseOrderSettlement(context.Background(), "S-1b")
	wantKind(t, err, apperr.KindFailedPrecondition, "付款尚未入帳")
}

func TestAPendingRefundIsDeductedFromTheTransferAndNeedsNoReversalOnceAccepted(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "S-2", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.fake.NextRefundState(ChargeRefundPending)
	r := f.createRefund(t, "S-2", "k", 30, false)
	f.release(t, "S-2")
	f.settle(t)
	wantShape(t, f.movements(t, "S-2"), "TRANSFER:SUCCEEDED:70")
	if f.blockedReason(t, "S-2") != "FACTS_PENDING" {
		t.Fatalf("還沒被接受的退款：原因 %q", f.blockedReason(t, "S-2"))
	}
	must(t, f.runRefund(r.ID, false))
	f.settle(t)
	wantShape(t, f.movements(t, "S-2"), "TRANSFER:SUCCEEDED:70")
	if f.blockedReason(t, "S-2") != "" || f.fake.ReversalCalls() != 0 {
		t.Fatalf("接受之後：原因 %q，撤回 %d 次", f.blockedReason(t, "S-2"), f.fake.ReversalCalls())
	}
}

func TestARefundAfterTheFullTransferIsOnlyReversedOnceTheProviderAcceptsIt(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.ready(t, "S-3", 100)
	f.settle(t)
	f.fake.NextRefundState(ChargeRefundPending)
	r := f.createRefund(t, "S-3", "k", 30, false)
	f.settle(t)
	wantShape(t, f.movements(t, "S-3"), "TRANSFER:SUCCEEDED:100")
	if f.blockedReason(t, "S-3") != "FACTS_PENDING" || f.fake.ReversalCalls() != 0 {
		t.Fatalf("還沒被接受：原因 %q，撤回 %d 次", f.blockedReason(t, "S-3"), f.fake.ReversalCalls())
	}
	must(t, f.runRefund(r.ID, false))
	f.settle(t)
	wantShape(t, f.movements(t, "S-3"), "TRANSFER:SUCCEEDED:100", "REVERSAL:SUCCEEDED:30")
	if f.moved(t, "S-3") != 70 || f.blockedReason(t, "S-3") != "" {
		t.Fatalf("已移動 %d，原因 %q", f.moved(t, "S-3"), f.blockedReason(t, "S-3"))
	}
	f.noViolations(t)
}

func TestARefundAcceptedAndThenFailedWhileRefundingIsToppedUpAutomatically(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.ready(t, "S-4", 100)
	f.settle(t)
	r := f.acceptedRefund(t, "S-4", "k", 30)
	f.settle(t)
	wantShape(t, f.movements(t, "S-4"), "TRANSFER:SUCCEEDED:100", "REVERSAL:SUCCEEDED:30")
	f.finishRefund(t, r, ChargeRefundFailed, "declined")
	f.settle(t)
	wantShape(t, f.movements(t, "S-4"), "TRANSFER:SUCCEEDED:100", "REVERSAL:SUCCEEDED:30")
	f.waive(t, r)
	f.settle(t)
	wantShape(t, f.movements(t, "S-4"), "TRANSFER:SUCCEEDED:100", "REVERSAL:SUCCEEDED:30", "TRANSFER:SUCCEEDED:30")
	if f.moved(t, "S-4") != 100 || f.blockedReason(t, "S-4") != "" {
		t.Fatalf("已移動 %d，原因 %q", f.moved(t, "S-4"), f.blockedReason(t, "S-4"))
	}
}

func TestARefundThatSucceededAndThenFailsIsToppedUpAutomaticallyAndPublishesTheTransitionOnce(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.ready(t, "S-4b", 100)
	f.settle(t)
	r := f.acceptedRefund(t, "S-4b", "k", 30)
	f.finishRefund(t, r, ChargeRefundSucceeded, "")
	f.settle(t)
	wantShape(t, f.movements(t, "S-4b"), "TRANSFER:SUCCEEDED:100", "REVERSAL:SUCCEEDED:30")
	before := len(f.refundChanges)
	ext := f.refundText(t, "external_refund_id", r)
	must(t, f.fake.SetRefundState(ext, ChargeRefundFailed, "declined"))
	f.clearJobs()
	f.receive(t, "evt-s4b", ext+"|failed")
	if ids := f.jobIDs(t, kindRefundSync, "refund_id"); len(ids) != 1 || ids[0] != r.UUID() {
		t.Fatalf("同步 job=%v", ids)
	}
	f.syncRefund(t, context.Background(), r)
	if f.refundText(t, "status", r) != "NEEDS_ACTION" || f.refundText(t, "external_refund_id", r) != ext || !f.processed(t, "evt-s4b") {
		t.Fatalf("狀態 %s，外部 ID %s，事件已處理 %v", f.refundText(t, "status", r), f.refundText(t, "external_refund_id", r), f.processed(t, "evt-s4b"))
	}
	got := f.refundChanges[before:]
	if len(got) != 1 || got[0].Status != RefundNeedsAction || got[0].Previous != RefundSucceeded || got[0].FailureReason != "provider_failed:declined" {
		t.Fatalf("RefundChanged=%+v", got)
	}
	f.syncRefund(t, context.Background(), r)
	if len(f.refundChanges) != before+1 {
		t.Fatalf("重複同步又發了事件：%+v", f.refundChanges[before:])
	}
	f.settle(t)
	wantShape(t, f.movements(t, "S-4b"), "TRANSFER:SUCCEEDED:100", "REVERSAL:SUCCEEDED:30")
	f.waive(t, r)
	f.settle(t)
	wantShape(t, f.movements(t, "S-4b"), "TRANSFER:SUCCEEDED:100", "REVERSAL:SUCCEEDED:30", "TRANSFER:SUCCEEDED:30")
	if f.moved(t, "S-4b") != 100 || f.blockedReason(t, "S-4b") != "" {
		t.Fatalf("已移動 %d，原因 %q", f.moved(t, "S-4b"), f.blockedReason(t, "S-4b"))
	}
	f.noViolations(t)
}

func TestARefundThatFailsAfterSucceedingWhileItsReversalIsStillCallingIsToppedUpOnceTheReversalHasAnOutcome(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.ready(t, "S-4c", 100)
	f.settle(t)
	r := f.acceptedRefund(t, "S-4c", "k", 30)
	f.finishRefund(t, r, ChargeRefundSucceeded, "")
	f.fake.FailReversalAfterCreate(errLost)
	f.settle(t)
	rows := f.movements(t, "S-4c")
	wantShape(t, rows, "TRANSFER:SUCCEEDED:100", "REVERSAL:CALLING:30")
	f.finishRefund(t, r, ChargeRefundFailed, "declined")
	if f.refundText(t, "status", r) != "NEEDS_ACTION" {
		t.Fatalf("退款狀態=%s", f.refundText(t, "status", r))
	}
	f.waive(t, r)
	f.settle(t)
	wantShape(t, f.movements(t, "S-4c"), "TRANSFER:SUCCEEDED:100", "REVERSAL:CALLING:30")
	if n := f.count(t, "SELECT count(*) FROM payment.settle_queue WHERE last_error IS NOT NULL OR failed_at IS NOT NULL"); n != 0 {
		t.Fatalf("未定的移動還在時對平要安靜地等，佇列卻有 %d 筆出錯", n)
	}
	must(t, f.sendMovement(rows[1].ID, false))
	f.settle(t)
	wantShape(t, f.movements(t, "S-4c"), "TRANSFER:SUCCEEDED:100", "REVERSAL:SUCCEEDED:30", "TRANSFER:SUCCEEDED:30")
	if f.moved(t, "S-4c") != 100 || f.blockedReason(t, "S-4c") != "" {
		t.Fatalf("已移動 %d，原因 %q", f.moved(t, "S-4c"), f.blockedReason(t, "S-4c"))
	}
	f.noViolations(t)
}

func TestTwoRefundsAtOnceAreReversedOneMovementAtATime(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.ready(t, "S-5", 100)
	f.settle(t)
	f.acceptedRefund(t, "S-5", "k1", 30)
	f.fake.FailReversalAfterCreate(errLost)
	f.settle(t)
	rows := f.movements(t, "S-5")
	wantShape(t, rows, "TRANSFER:SUCCEEDED:100", "REVERSAL:CALLING:30")
	f.acceptedRefund(t, "S-5", "k2", 20)
	f.settle(t)
	wantShape(t, f.movements(t, "S-5"), "TRANSFER:SUCCEEDED:100", "REVERSAL:CALLING:30")
	if n := f.count(t, "SELECT count(*) FROM payment.settle_queue WHERE last_error IS NOT NULL OR failed_at IS NOT NULL"); n != 0 {
		t.Fatalf("未定的移動還在時對平要安靜地等，佇列卻有 %d 筆出錯", n)
	}
	must(t, f.sendMovement(rows[1].ID, false))
	f.settle(t)
	wantShape(t, f.movements(t, "S-5"), "TRANSFER:SUCCEEDED:100", "REVERSAL:SUCCEEDED:30", "REVERSAL:SUCCEEDED:20")
	if f.moved(t, "S-5") != 50 || f.fake.ReversalCalls() != 3 {
		t.Fatalf("已移動 %d，撤回呼叫 %d 次", f.moved(t, "S-5"), f.fake.ReversalCalls())
	}
	f.noViolations(t)
}

func TestResolvingAMovementAnomalyContinuesTheSettlementAutomatically(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	id := f.anomalousMovement(t, "S-6", 100)
	f.acceptedRefund(t, "S-6", "k", 20)
	f.settle(t)
	wantShape(t, f.movements(t, "S-6"), "TRANSFER:ANOMALY:100")
	ext := f.fake.TransferIDs()
	if len(ext) != 1 {
		t.Fatalf("provider 轉帳=%v", ext)
	}
	must(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyMovement, id.UUID(), AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "核對 provider 之後確認已執行", ext[0]))
	f.settle(t)
	wantShape(t, f.movements(t, "S-6"), "TRANSFER:SUCCEEDED:100", "REVERSAL:SUCCEEDED:20")
	if f.moved(t, "S-6") != 80 || f.auditCount(t) != 1 || f.text(t, "SELECT target_type FROM adminaudit.records") != "payment_movement" {
		t.Fatalf("已移動 %d，稽核 %d 筆", f.moved(t, "S-6"), f.auditCount(t))
	}
}

func TestResolvingAMovementAnomalyAsFailedLetsTheSettlementSendItAgain(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	id := f.anomalousMovementExecuted(t, "S-6b", 100, false)
	must(t, f.module.ResolveAnomaly(context.Background(), f.admin(), AnomalyMovement, id.UUID(), AnomalyFailed, ResolutionProviderNotExecuted, "核對 provider 之後確認沒有執行", ""))
	f.settle(t)
	rows := f.movements(t, "S-6b")
	if len(rows) != 2 || rows[0].Status != "FAILED" || rows[0].Reason != "RESOLVED_FAILED" || rows[1].Status != "SUCCEEDED" {
		t.Fatalf("移動=%+v", rows)
	}
}

func TestResolvingATransferAnomalyAddsTheReversalsMadeAtTheProvider(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	id := f.anomalousMovement(t, "S-7", 100)
	ext := f.fake.TransferIDs()[0]
	rev, err := f.fake.ReverseOutOfBand(ext, 20)
	must(t, err)
	f.acceptedRefund(t, "S-7", "k", 20)
	must(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyMovement, id.UUID(), AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "核對 provider 之後確認已執行", ext))
	f.settle(t)
	rows := f.movements(t, "S-7")
	wantShape(t, rows, "TRANSFER:SUCCEEDED:100", "REVERSAL:SUCCEEDED:20")
	if rows[1].SendCount != 0 || f.text(t, "SELECT external_id FROM payment.movements WHERE id = $1", rows[1].ID) != rev || f.text(t, "SELECT target_movement_id::text FROM payment.movements WHERE id = $1", rows[1].ID) != id.String() {
		t.Fatalf("補上的撤回列=%+v", rows[1])
	}
	if f.moved(t, "S-7") != 80 || f.blockedReason(t, "S-7") != "" || f.fake.ReversalCalls() != 0 {
		t.Fatalf("已移動 %d，原因 %q，撤回呼叫 %d 次", f.moved(t, "S-7"), f.blockedReason(t, "S-7"), f.fake.ReversalCalls())
	}
	wantKind(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyMovement, id.UUID(), AnomalyFailed, ResolutionProviderNotExecuted, "再結案一次", ""), apperr.KindFailedPrecondition, "已結案的移動")
}

func TestARefundInAnomalyDoesNotStopTheRestFromBeingTransferred(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "S-8", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.refundRow(t, "S-8", 30, "ANOMALY")
	f.release(t, "S-8")
	f.settle(t)
	wantShape(t, f.movements(t, "S-8"), "TRANSFER:SUCCEEDED:70")
	if f.blockedReason(t, "S-8") != "FACTS_PENDING" || f.fake.ReversalCalls() != 0 {
		t.Fatalf("原因 %q", f.blockedReason(t, "S-8"))
	}
}

func TestAPermanentRefusalStopsTheSettlementAndShowsInTheBlockedListUntilRetried(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "S-9", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.fake.FailTransfer(refused("account_closed"))
	f.release(t, "S-9")
	f.settle(t)
	rows := f.movements(t, "S-9")
	wantShape(t, rows, "TRANSFER:FAILED:100")
	if rows[0].Reason != "PROVIDER_REFUSED" || rows[0].Code != "account_closed" || rows[0].SendCount != 1 || f.blockedReason(t, "S-9") != "PROVIDER_REFUSED" {
		t.Fatalf("被拒的列=%+v 原因 %q", rows[0], f.blockedReason(t, "S-9"))
	}
	f.requeue(t, "S-9")
	f.settle(t)
	if f.fake.TransferCalls() != 1 {
		t.Fatalf("被永久拒絕之後又送了：%d 次", f.fake.TransferCalls())
	}
	page, err := f.module.ListBlockedSettlements(ctx, BlockedSettlementFilter{}, nil, 20)
	must(t, err)
	if len(page.Settlements) != 1 {
		t.Fatalf("清單=%+v", page.Settlements)
	}
	b := page.Settlements[0]
	if b.OrderNo != "S-9" || b.Reason != SettleProviderRefused || b.Outstanding == nil || *b.Outstanding != 100 || b.LastRefused == nil || b.LastRefused.ProviderErrorCode != "account_closed" || b.LastRefused.ID != rows[0].ID {
		t.Fatalf("清單的列=%+v", b)
	}
	paymentOrderID := f.paymentOrderID(t, "S-9")
	wantKind(t, f.module.RetryOrderSettlement(ctx, f.admin(), paymentOrderID, " "), apperr.KindInvalidInput, "空備註")
	must(t, f.module.RetryOrderSettlement(ctx, f.admin(), paymentOrderID, "已確認原因排除"))
	if f.auditCount(t) != 1 || f.text(t, "SELECT target_type FROM adminaudit.records") != "payment_order" {
		t.Fatalf("稽核 %d 筆", f.auditCount(t))
	}
	if !f.movements(t, "S-9")[0].Approved {
		t.Fatal("核准沒有寫在被拒的那一列")
	}
	f.settle(t)
	wantShape(t, f.movements(t, "S-9"), "TRANSFER:FAILED:100", "TRANSFER:SUCCEEDED:100")
	if f.blockedReason(t, "S-9") != "" {
		t.Fatalf("重新嘗試之後原因 %q", f.blockedReason(t, "S-9"))
	}
	wantKind(t, f.module.RetryOrderSettlement(ctx, f.admin(), paymentOrderID, "沒有卡住"), apperr.KindFailedPrecondition, "沒有卡住的訂單")
	page, err = f.module.ListBlockedSettlements(ctx, BlockedSettlementFilter{}, nil, 20)
	must(t, err)
	if len(page.Settlements) != 0 {
		t.Fatalf("成功之後還在清單：%+v", page.Settlements)
	}
}

func TestAPlatformBalanceRefusalIsRetriedAutomaticallyAfterTheInterval(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "S-10", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.fake.FailTransfer(errPlatformBalance)
	f.release(t, "S-10")
	f.settle(t)
	wantShape(t, f.movements(t, "S-10"), "TRANSFER:FAILED:100")
	if f.movements(t, "S-10")[0].Reason != "PLATFORM_BALANCE" || f.blockedReason(t, "S-10") != "PLATFORM_BALANCE" || f.retryAt(t, "S-10") == "" {
		t.Fatalf("原因 %q，重送時間 %q", f.blockedReason(t, "S-10"), f.retryAt(t, "S-10"))
	}
	retryAt := f.retryAt(t, "S-10")
	f.now = f.now.Add(30 * time.Second)
	f.requeue(t, "S-10")
	f.settle(t)
	if f.fake.TransferCalls() != 1 || f.retryAt(t, "S-10") != retryAt || f.blockedReason(t, "S-10") != "PLATFORM_BALANCE" {
		t.Fatalf("新事實讓延後重送提早了：呼叫 %d 次，重送時間 %q → %q", f.fake.TransferCalls(), retryAt, f.retryAt(t, "S-10"))
	}
	f.now = f.now.Add(SettleRetryBase)
	must(t, f.module.RunSettle(ctx))
	f.settle(t)
	wantShape(t, f.movements(t, "S-10"), "TRANSFER:FAILED:100", "TRANSFER:SUCCEEDED:100")
	if f.blockedReason(t, "S-10") != "" || f.retryAt(t, "S-10") != "" || f.moved(t, "S-10") != 100 {
		t.Fatalf("成功之後：原因 %q，重送時間 %q", f.blockedReason(t, "S-10"), f.retryAt(t, "S-10"))
	}
}

func TestThrottlingBeyondEightRefusalsKeepsRetryingAndNeverStops(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "S-11", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, "S-11")
	for i := 1; i <= 12; i++ {
		f.fake.FailTransfer(errThrottled)
		f.now = f.now.Add(2 * time.Hour)
		f.requeue(t, "S-11")
		f.settle(t)
		if got := len(f.movements(t, "S-11")); got != i {
			t.Fatalf("第 %d 次：移動 %d 列", i, got)
		}
		if f.blockedReason(t, "S-11") != "PROVIDER_THROTTLED" || f.retryAt(t, "S-11") == "" {
			t.Fatalf("第 %d 次：原因 %q，重送時間 %q", i, f.blockedReason(t, "S-11"), f.retryAt(t, "S-11"))
		}
	}
	f.now = f.now.Add(2 * time.Hour)
	f.requeue(t, "S-11")
	f.settle(t)
	if rows := f.movements(t, "S-11"); len(rows) != 13 || rows[12].Status != "SUCCEEDED" || f.blockedReason(t, "S-11") != "" {
		t.Fatalf("移動=%v 原因 %q", shape(rows), f.blockedReason(t, "S-11"))
	}
}

func TestATransientRefusalIsListedOnlyAfter24HoursOfRefusalsAndTheEarlierSuccessDoesNotCount(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "S-12", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.fake.NextRefundState(ChargeRefundPending)
	r := f.createRefund(t, "S-12", "k", 30, false)
	f.release(t, "S-12")
	f.settle(t)
	wantShape(t, f.movements(t, "S-12"), "TRANSFER:SUCCEEDED:70")
	f.setRefundStatus(t, r.ID, "NEEDS_ACTION")
	f.waive(t, r.ID)
	f.now = f.now.Add(10 * time.Hour)
	listed := func() []BlockedSettlement {
		page, err := f.module.ListBlockedSettlements(ctx, BlockedSettlementFilter{}, nil, 20)
		must(t, err)
		return page.Settlements
	}
	for hour := 0; hour < 27; hour++ {
		if hour%2 == 0 {
			f.fake.FailTransfer(errPlatformBalance)
		} else {
			f.fake.FailTransfer(errThrottled)
		}
		f.requeue(t, "S-12")
		f.settle(t)
		n := len(listed())
		switch {
		case hour*1 < 24 && n != 0:
			t.Fatalf("第 %d 小時就列出來了", hour)
		case hour >= 25 && n != 1:
			t.Fatalf("第 %d 小時還沒列出來", hour)
		}
		f.now = f.now.Add(time.Hour + time.Minute)
	}
	got := listed()
	if len(got) != 1 || got[0].Reason != SettlePlatformBalance {
		t.Fatalf("清單=%+v", got)
	}
	f.settle(t)
	f.requeue(t, "S-12")
	f.settle(t)
	if len(listed()) != 0 || f.moved(t, "S-12") != 100 {
		t.Fatalf("成功之後：清單 %d 列，已移動 %d", len(listed()), f.moved(t, "S-12"))
	}
}

func TestAReversalIsSentEvenWhileTransfersAreBeingThrottled(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "S-13", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.fake.NextRefundState(ChargeRefundPending)
	r1 := f.createRefund(t, "S-13", "k1", 30, false)
	f.release(t, "S-13")
	f.settle(t)
	f.setRefundStatus(t, r1.ID, "NEEDS_ACTION")
	f.waive(t, r1.ID)
	f.fake.FailTransfer(errThrottled)
	f.now = f.now.Add(time.Minute)
	f.requeue(t, "S-13")
	f.settle(t)
	wantShape(t, f.movements(t, "S-13"), "TRANSFER:SUCCEEDED:70", "TRANSFER:FAILED:30")
	if f.blockedReason(t, "S-13") != "PROVIDER_THROTTLED" {
		t.Fatalf("原因 %q", f.blockedReason(t, "S-13"))
	}
	f.acceptedRefund(t, "S-13", "k2", 50)
	f.settle(t)
	wantShape(t, f.movements(t, "S-13"), "TRANSFER:SUCCEEDED:70", "TRANSFER:FAILED:30", "REVERSAL:SUCCEEDED:20")
	if f.moved(t, "S-13") != 50 || f.blockedReason(t, "S-13") != "" {
		t.Fatalf("已移動 %d，原因 %q", f.moved(t, "S-13"), f.blockedReason(t, "S-13"))
	}
}

func TestAnAccountActivatedWhileTheSettlementWaitsGetsItsOrdersTransferred(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "S-14", 100)
	f.release(t, "S-14")
	f.settle(t)
	if f.blockedReason(t, "S-14") != "ACCOUNT_INACTIVE" || len(f.movements(t, "S-14")) != 0 {
		t.Fatalf("原因 %q", f.blockedReason(t, "S-14"))
	}
	if n, err := f.module.OrdersWaitingForAccount(ctx, idfixture.Store(7)); err != nil || n != 1 {
		t.Fatalf("等帳戶開通的訂單 %d 張：%v", n, err)
	}
	f.owners.setEmail(idfixture.Store(7), "seller@example.com")
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		return f.module.RequestAccount(ctx, idfixture.Store(7), ownerAccountOf(idfixture.Store(7)), f.now)
	}))
	must(t, f.module.EnsureAccount(ctx, idfixture.Store(7), false))
	a, err := f.module.Account(ctx, idfixture.Store(7))
	must(t, err)
	f.accountFake.Set(*a.ExternalAccountID, Snapshot{Transfers: CapabilityActive, PayoutsActive: true})
	if _, err := f.module.SyncAccount(ctx, idfixture.Store(7)); err != nil {
		t.Fatal(err)
	}
	f.settle(t)
	wantShape(t, f.movements(t, "S-14"), "TRANSFER:SUCCEEDED:100")
	if n, _ := f.module.OrdersWaitingForAccount(ctx, idfixture.Store(7)); n != 0 || f.blockedReason(t, "S-14") != "" {
		t.Fatalf("開通之後等帳戶的訂單 %d 張，原因 %q", n, f.blockedReason(t, "S-14"))
	}
	if got := f.fake.TransferIDs(); len(got) != 1 {
		t.Fatalf("provider 轉帳=%v", got)
	}
}

func TestAFullRefundAfterAPermanentRefusalThatThenFailsIsNotSentAgain(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "S-15", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.fake.FailTransfer(refused("account_closed"))
	f.release(t, "S-15")
	f.settle(t)
	r := f.acceptedRefund(t, "S-15", "k", 100)
	f.settle(t)
	f.finishRefund(t, r, ChargeRefundFailed, "declined")
	f.waive(t, r)
	f.settle(t)
	wantShape(t, f.movements(t, "S-15"), "TRANSFER:FAILED:100")
	if f.fake.TransferCalls() != 1 || f.blockedReason(t, "S-15") != "PROVIDER_REFUSED" {
		t.Fatalf("轉帳呼叫 %d 次，原因 %q", f.fake.TransferCalls(), f.blockedReason(t, "S-15"))
	}
}

func TestASmallerMovementAfterAPermanentRefusalIsNotBlockedByIt(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "S-16", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.fake.FailTransfer(refused("account_closed"))
	f.release(t, "S-16")
	f.settle(t)
	r := f.acceptedRefund(t, "S-16", "k", 30)
	f.settle(t)
	wantShape(t, f.movements(t, "S-16"), "TRANSFER:FAILED:100", "TRANSFER:SUCCEEDED:70")
	f.finishRefund(t, r, ChargeRefundFailed, "declined")
	f.waive(t, r)
	f.settle(t)
	wantShape(t, f.movements(t, "S-16"), "TRANSFER:FAILED:100", "TRANSFER:SUCCEEDED:70", "TRANSFER:SUCCEEDED:30")
	if f.blockedReason(t, "S-16") != "" || f.moved(t, "S-16") != 100 {
		t.Fatalf("原因 %q，已移動 %d", f.blockedReason(t, "S-16"), f.moved(t, "S-16"))
	}
}

func TestARefusalOnAResendOfAnUnknownMovementIsNotConcludedAndTheKeyIsLookedUp(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "S-17", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.fake.FailTransferAfterCreate(errLost)
	f.release(t, "S-17")
	f.settle(t)
	rows := f.movements(t, "S-17")
	wantShape(t, rows, "TRANSFER:CALLING:100")
	f.fake.FailTransfer(errThrottled)
	f.now = f.now.Add(time.Minute)
	must(t, f.sendMovement(rows[0].ID, false))
	wantShape(t, f.movements(t, "S-17"), "TRANSFER:SUCCEEDED:100")
	if f.fake.Transfers() != 1 || f.movements(t, "S-17")[0].SendCount != 2 {
		t.Fatalf("provider 轉帳 %d 筆", f.fake.Transfers())
	}
	f.noViolations(t)
}

func TestAnUnknownMovementIsFoundByLookupPastTheResendWindowWithoutASecondTransfer(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "S-18", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.fake.FailTransferAfterCreate(errLost)
	f.release(t, "S-18")
	f.settle(t)
	rows := f.movements(t, "S-18")
	f.pastResendWindow()
	calls := f.fake.TransferCalls()
	must(t, f.sendMovement(rows[0].ID, false))
	wantShape(t, f.movements(t, "S-18"), "TRANSFER:SUCCEEDED:100")
	if f.fake.Transfers() != 1 || f.fake.TransferCalls() != calls {
		t.Fatalf("查回之後又呼叫了建立：%d → %d", calls, f.fake.TransferCalls())
	}
}

func TestAnUnknownMovementNotFoundIsFailedOnlyAfterTheWaitAndThenSentAsANewRow(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "S-19", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.fake.FailTransfer(errors.New("連線被重設"))
	f.release(t, "S-19")
	f.settle(t)
	rows := f.movements(t, "S-19")
	wantShape(t, rows, "TRANSFER:CALLING:100")
	f.pastResendWindow()
	_ = f.sendMovement(rows[0].ID, false)
	if f.movementText(t, "status", rows[0].ID) != "CALLING" {
		t.Fatalf("過了重送期就判定失敗：%s", f.movementText(t, "status", rows[0].ID))
	}
	f.now = f.now.Add(PaymentNotFoundAfter + time.Minute)
	must(t, f.sendMovement(rows[0].ID, false))
	if f.movementText(t, "status", rows[0].ID) != "FAILED" || f.movementText(t, "failure_reason", rows[0].ID) != "NOT_FOUND" {
		t.Fatalf("查無之後：%s/%s", f.movementText(t, "status", rows[0].ID), f.movementText(t, "failure_reason", rows[0].ID))
	}
	f.settle(t)
	wantShape(t, f.movements(t, "S-19"), "TRANSFER:FAILED:100", "TRANSFER:SUCCEEDED:100")
}

func TestAMismatchedProviderTransferIsAnAnomalyNotASuccess(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "S-20", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.fake.FailTransferAfterCreate(errLost)
	f.release(t, "S-20")
	f.settle(t)
	rows := f.movements(t, "S-20")
	must(t, f.fake.SetTransferAmount(f.fake.TransferIDs()[0], 99))
	f.pastResendWindow()
	must(t, f.sendMovement(rows[0].ID, false))
	if f.movementText(t, "status", rows[0].ID) != "ANOMALY" || f.movementText(t, "failure_reason", rows[0].ID) != "REPLY_MISMATCH" || f.moved(t, "S-20") != 0 {
		t.Fatalf("狀態 %s/%s", f.movementText(t, "status", rows[0].ID), f.movementText(t, "failure_reason", rows[0].ID))
	}
	if !strings.Contains(f.logs.String(), "payment.movement_anomaly") {
		t.Fatal("沒有 error log")
	}
}

func TestMovementJobMethodsAreIdempotentOnAFinishedRow(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.ready(t, "S-21", 100)
	f.settle(t)
	rows := f.movements(t, "S-21")
	calls := f.fake.TransferCalls()
	must(t, f.sendMovement(rows[0].ID, false))
	if f.fake.TransferCalls() != calls {
		t.Fatal("已成功的列又被送了一次")
	}
}

func TestALaterTransferLargerThanAnEarlierSuccessfulOneIsNotStopped(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "S-22", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.fake.NextRefundState(ChargeRefundPending)
	r := f.createRefund(t, "S-22", "k", 60, false)
	f.release(t, "S-22")
	f.settle(t)
	wantShape(t, f.movements(t, "S-22"), "TRANSFER:SUCCEEDED:40")
	f.setRefundStatus(t, r.ID, "NEEDS_ACTION")
	f.waive(t, r.ID)
	f.requeue(t, "S-22")
	f.settle(t)
	wantShape(t, f.movements(t, "S-22"), "TRANSFER:SUCCEEDED:40", "TRANSFER:SUCCEEDED:60")
	if f.blockedReason(t, "S-22") != "" || f.moved(t, "S-22") != 100 {
		t.Fatalf("原因 %q，已移動 %d", f.blockedReason(t, "S-22"), f.moved(t, "S-22"))
	}
}

func TestAReversalIsNotStoppedByAnEarlierRefusedTransferOfASmallerAmount(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "S-23", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.fake.NextRefundState(ChargeRefundPending)
	r := f.createRefund(t, "S-23", "k1", 10, false)
	f.release(t, "S-23")
	f.settle(t)
	wantShape(t, f.movements(t, "S-23"), "TRANSFER:SUCCEEDED:90")
	f.fake.FailTransfer(refused("account_closed"))
	f.setRefundStatus(t, r.ID, "NEEDS_ACTION")
	f.waive(t, r.ID)
	f.requeue(t, "S-23")
	f.settle(t)
	wantShape(t, f.movements(t, "S-23"), "TRANSFER:SUCCEEDED:90", "TRANSFER:FAILED:10")
	f.acceptedRefund(t, "S-23", "k2", 50)
	f.settle(t)
	wantShape(t, f.movements(t, "S-23"), "TRANSFER:SUCCEEDED:90", "TRANSFER:FAILED:10", "REVERSAL:SUCCEEDED:40")
	if f.moved(t, "S-23") != 50 {
		t.Fatalf("已移動 %d", f.moved(t, "S-23"))
	}
}

func TestAnAccountActivatedWhileTheSettlementIsAtTheInactiveStepStillGetsTheTransfer(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "S-25", 100)
	f.release(t, "S-25")
	f.owners.setEmail(idfixture.Store(7), "seller@example.com")
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		return f.module.RequestAccount(ctx, idfixture.Store(7), ownerAccountOf(idfixture.Store(7)), f.now)
	}))
	must(t, f.module.EnsureAccount(ctx, idfixture.Store(7), false))
	a, err := f.module.Account(ctx, idfixture.Store(7))
	must(t, err)
	for _, stmt := range []string{
		`CREATE FUNCTION payment.wait_gate() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.settle_blocked_reason = 'ACCOUNT_INACTIVE' AND OLD.settle_blocked_reason IS DISTINCT FROM 'ACCOUNT_INACTIVE' THEN PERFORM pg_advisory_lock(7001); PERFORM pg_advisory_unlock(7001); END IF; RETURN NEW; END $$`,
		`CREATE TRIGGER wait_gate BEFORE UPDATE ON payment.payment_orders FOR EACH ROW EXECUTE FUNCTION payment.wait_gate()`,
	} {
		if _, err := f.db.Conn(ctx).Exec(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	gate, err := f.db.Pool().Acquire(ctx)
	must(t, err)
	defer gate.Release()
	if _, err := gate.Exec(ctx, "SELECT pg_advisory_lock(7001)"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- f.module.RunSettle(ctx) }()
	f.awaitAdvisoryWaiter(t)
	f.accountFake.Set(*a.ExternalAccountID, Snapshot{Transfers: CapabilityActive, PayoutsActive: true})
	if _, err := f.module.SyncAccount(ctx, idfixture.Store(7)); err != nil {
		t.Fatal(err)
	}
	if _, err := gate.Exec(ctx, "SELECT pg_advisory_unlock(7001)"); err != nil {
		t.Fatal(err)
	}
	must(t, <-done)
	if _, err := f.db.Conn(ctx).Exec(ctx, "DROP TRIGGER wait_gate ON payment.payment_orders"); err != nil {
		t.Fatal(err)
	}
	f.settle(t)
	wantShape(t, f.movements(t, "S-25"), "TRANSFER:SUCCEEDED:100")
	if f.blockedReason(t, "S-25") != "" {
		t.Fatalf("原因 %q", f.blockedReason(t, "S-25"))
	}
}

func TestRetryingAnOrderWaitingOutATransientRefusalSendsItAtOnce(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "S-30", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.fake.FailTransfer(errPlatformBalance)
	f.release(t, "S-30")
	f.settle(t)
	wantShape(t, f.movements(t, "S-30"), "TRANSFER:FAILED:100")
	if f.retryAt(t, "S-30") == "" || f.blockedReason(t, "S-30") != "PLATFORM_BALANCE" {
		t.Fatalf("原因 %q，重送時間 %q", f.blockedReason(t, "S-30"), f.retryAt(t, "S-30"))
	}
	must(t, f.module.RetryOrderSettlement(ctx, f.admin(), f.paymentOrderID(t, "S-30"), "平台餘額已補"))
	if !f.movements(t, "S-30")[0].Approved {
		t.Fatal("核准沒有寫在被拒的那一列")
	}
	f.settle(t)
	wantShape(t, f.movements(t, "S-30"), "TRANSFER:FAILED:100", "TRANSFER:SUCCEEDED:100")
	if f.blockedReason(t, "S-30") != "" || f.retryAt(t, "S-30") != "" || f.moved(t, "S-30") != 100 {
		t.Fatalf("重新嘗試之後：原因 %q，重送時間 %q", f.blockedReason(t, "S-30"), f.retryAt(t, "S-30"))
	}
}

func TestADelayedResendThatIsStillUnknownKeepsTheOrderInTheBlockedList(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "S-31", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.fake.FailTransfer(errPlatformBalance)
	f.release(t, "S-31")
	f.settle(t)
	f.now = f.now.Add(SettleWaitingListAfter + time.Hour)
	f.fake.FailTransfer(errors.New("連線被重設"))
	must(t, f.module.RunSettle(ctx))
	wantShape(t, f.movements(t, "S-31"), "TRANSFER:FAILED:100", "TRANSFER:CALLING:100")
	page, err := f.module.ListBlockedSettlements(ctx, BlockedSettlementFilter{}, nil, 20)
	must(t, err)
	if len(page.Settlements) != 1 || page.Settlements[0].OrderNo != "S-31" || page.Settlements[0].Reason != SettlePlatformBalance {
		t.Fatalf("重送結果不明時清單=%+v", page.Settlements)
	}
}

func TestAReconcileThatKeepsFailingIsListedAsASystemErrorAndCanBeRetried(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "S-32", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	for _, stmt := range []string{
		`CREATE FUNCTION payment.boom() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'boom'; END $$`,
		`CREATE TRIGGER boom BEFORE INSERT ON payment.movements FOR EACH ROW EXECUTE FUNCTION payment.boom()`,
	} {
		f.exec(t, stmt)
	}
	f.release(t, "S-32")
	for i := 0; i < 6; i++ {
		f.now = f.now.Add(3 * time.Hour)
		_ = f.module.RunSettle(ctx)
	}
	if f.blockedReason(t, "S-32") != "RECONCILE_ERROR" || f.count(t, "SELECT count(*) FROM payment.settle_queue WHERE failed_at IS NOT NULL") != 1 {
		t.Fatalf("原因 %q", f.blockedReason(t, "S-32"))
	}
	page, err := f.module.ListBlockedSettlements(ctx, BlockedSettlementFilter{}, nil, 20)
	must(t, err)
	if len(page.Settlements) != 1 || page.Settlements[0].Reason != SettleReconcileError {
		t.Fatalf("清單=%+v", page.Settlements)
	}
	f.exec(t, "DROP TRIGGER boom ON payment.movements")
	must(t, f.module.RetryOrderSettlement(ctx, f.admin(), f.paymentOrderID(t, "S-32"), "已修好"))
	f.settle(t)
	wantShape(t, f.movements(t, "S-32"), "TRANSFER:SUCCEEDED:100")
	if f.blockedReason(t, "S-32") != "" || f.count(t, "SELECT count(*) FROM payment.settle_queue") != 0 {
		t.Fatalf("重新嘗試之後原因 %q", f.blockedReason(t, "S-32"))
	}
}

func TestAReversalLargerThanWhatIsLeftOfTheTransferIsFailedWithoutCallingTheProvider(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.ready(t, "S-33", 100)
	f.settle(t)
	f.fake.FailReversalAfterCreate(errLost)
	f.acceptedRefund(t, "S-33", "k", 30)
	f.settle(t)
	rows := f.movements(t, "S-33")
	wantShape(t, rows, "TRANSFER:SUCCEEDED:100", "REVERSAL:CALLING:30")
	f.exec(t, `INSERT INTO payment.movements (id, payment_order_id, kind, target_movement_id, amount, status, external_id, send_count, called_at, created_at, updated_at, currency)
SELECT $1, payment_order_id, 'REVERSAL', id, 80, 'SUCCEEDED', 'trr_late', 1, now(), now(), now(), 'TWD' FROM payment.movements WHERE id = $2`, uuid.NewV7(), rows[0].ID)
	calls := f.fake.ReversalCalls()
	must(t, f.sendMovement(rows[1].ID, false))
	if f.movementText(t, "status", rows[1].ID) != "FAILED" || f.movementText(t, "failure_reason", rows[1].ID) != "EXCEEDS_REMAINING" || f.fake.ReversalCalls() != calls {
		t.Fatalf("狀態 %s/%s，撤回呼叫 %d → %d", f.movementText(t, "status", rows[1].ID), f.movementText(t, "failure_reason", rows[1].ID), calls, f.fake.ReversalCalls())
	}
}

func TestResolvingATransferAnomalyAsSucceededIsRefusedWhenTheProviderReversalsDoNotAddUp(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	id := f.anomalousMovement(t, "S-34", 100)
	ext := f.fake.TransferIDs()[0]
	must(t, f.fake.SetTransferReversedAmount(ext, 20))
	wantKind(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyMovement, id.UUID(), AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "核對 provider 之後確認已執行", ext), apperr.KindFailedPrecondition, "撤回合計不符")
	if f.movementText(t, "status", id) != "ANOMALY" || f.auditCount(t) != 0 {
		t.Fatalf("被擋下的結案改動了列：%s", f.movementText(t, "status", id))
	}
}

func TestThePeriodicSweepRequeuesAMovementThatIsStillCalling(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "S-35", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.fake.FailTransfer(errors.New("連線被重設"))
	f.release(t, "S-35")
	f.settle(t)
	rows := f.movements(t, "S-35")
	wantShape(t, rows, "TRANSFER:CALLING:100")
	f.clearJobs()
	f.now = f.now.Add(time.Hour)
	_, _, err := f.module.SweepPayments(context.Background())
	must(t, err)
	if ids := f.jobIDs(t, kindMovementSend, "movement_id"); len(ids) != 1 || ids[0] != rows[0].ID.UUID() {
		t.Fatalf("掃描補排的移動 job=%v", ids)
	}
}

func TestAnAccountReactivatedPicksAnOrderThatAlreadyHadATransferAndOwesAnotherAfterAFailedRefund(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ext := f.openAccount(t, idfixture.Store(7))
	f.setTransfers(t, idfixture.Store(7), ext, true)
	f.paidPayment(t, "S-36", 100)
	r := f.acceptedRefund(t, "S-36", "k", 30)
	f.release(t, "S-36")
	f.settle(t)
	wantShape(t, f.movements(t, "S-36"), "TRANSFER:SUCCEEDED:70")
	f.setTransfers(t, idfixture.Store(7), ext, false)
	f.finishRefund(t, r, ChargeRefundFailed, "declined")
	f.waive(t, r)
	f.settle(t)
	if f.blockedReason(t, "S-36") != "ACCOUNT_INACTIVE" || f.moved(t, "S-36") != 70 {
		t.Fatalf("原因 %q，已移動 %d", f.blockedReason(t, "S-36"), f.moved(t, "S-36"))
	}
	f.setTransfers(t, idfixture.Store(7), ext, true)
	f.settle(t)
	wantShape(t, f.movements(t, "S-36"), "TRANSFER:SUCCEEDED:70", "TRANSFER:SUCCEEDED:30")
	if f.blockedReason(t, "S-36") != "" {
		t.Fatalf("原因 %q", f.blockedReason(t, "S-36"))
	}
}

func TestResolvingATransferAnomalyAsSucceededRequiresTheProviderToConfirmTheEvidenceAndTheAmount(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	id := f.anomalousMovement(t, "S-37", 100)
	ext := f.fake.TransferIDs()[0]
	wantKind(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyMovement, id.UUID(), AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "貼了別筆轉帳的 ID", "tr_not_this_one"), apperr.KindFailedPrecondition, "證據對不上")
	must(t, f.fake.SetTransferAmount(ext, 90))
	wantKind(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyMovement, id.UUID(), AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "金額對不上", ext), apperr.KindFailedPrecondition, "金額對不上")
	if f.movementText(t, "status", id) != "ANOMALY" || f.auditCount(t) != 0 {
		t.Fatalf("被擋下的結案改動了列：%s，稽核 %d 筆", f.movementText(t, "status", id), f.auditCount(t))
	}
	must(t, f.fake.SetTransferAmount(ext, 100))
	must(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyMovement, id.UUID(), AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "核對 provider 之後確認已執行", ext))
	if f.movementText(t, "status", id) != "SUCCEEDED" || f.movementText(t, "external_id", id) != ext {
		t.Fatalf("移動狀態=%s", f.movementText(t, "status", id))
	}
}

func TestResolvingAReversalAnomalyAsSucceededRequiresTheProviderToConfirmTheEvidenceAndTheAmount(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	id := f.anomalousReversal(t, "S-38", 100, 30)
	rev := f.fake.ReversalIDs()[0]
	wantKind(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyMovement, id.UUID(), AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "貼了別筆撤回的 ID", "trr_not_this_one"), apperr.KindFailedPrecondition, "證據對不上")
	must(t, f.fake.SetReversalAmount(rev, 20))
	wantKind(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyMovement, id.UUID(), AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "金額對不上", rev), apperr.KindFailedPrecondition, "金額對不上")
	if f.movementText(t, "status", id) != "ANOMALY" || f.auditCount(t) != 0 {
		t.Fatalf("被擋下的結案改動了列：%s，稽核 %d 筆", f.movementText(t, "status", id), f.auditCount(t))
	}
	must(t, f.fake.SetReversalAmount(rev, 30))
	must(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyMovement, id.UUID(), AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "核對 provider 之後確認已執行", rev))
	f.settle(t)
	if f.movementText(t, "status", id) != "SUCCEEDED" || f.moved(t, "S-38") != 70 {
		t.Fatalf("移動狀態=%s，已移動 %d", f.movementText(t, "status", id), f.moved(t, "S-38"))
	}
}

func TestAResendSentByARetryThatIsRefusedAgainWaitsOutTheNextBackoffAsUsual(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "S-39", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.fake.FailTransfer(errPlatformBalance, errPlatformBalance)
	f.release(t, "S-39")
	f.settle(t)
	must(t, f.module.RetryOrderSettlement(ctx, f.admin(), f.paymentOrderID(t, "S-39"), "平台餘額已補"))
	f.settle(t)
	wantShape(t, f.movements(t, "S-39"), "TRANSFER:FAILED:100", "TRANSFER:FAILED:100")
	if f.retryAt(t, "S-39") == "" || f.blockedReason(t, "S-39") != "PLATFORM_BALANCE" {
		t.Fatalf("原因 %q，重送時間 %q", f.blockedReason(t, "S-39"), f.retryAt(t, "S-39"))
	}
	f.now = f.now.Add(time.Minute + time.Second)
	f.requeue(t, "S-39")
	f.settle(t)
	wantShape(t, f.movements(t, "S-39"), "TRANSFER:FAILED:100", "TRANSFER:FAILED:100")
	f.now = f.now.Add(time.Minute)
	f.requeue(t, "S-39")
	f.settle(t)
	wantShape(t, f.movements(t, "S-39"), "TRANSFER:FAILED:100", "TRANSFER:FAILED:100", "TRANSFER:SUCCEEDED:100")
}

func TestTheWakeUpOfADueResendDoesNotPullForwardTheBackoffOfAReconcileThatKeepsFailing(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "S-40", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.fake.FailTransfer(errPlatformBalance)
	f.release(t, "S-40")
	f.settle(t)
	if f.retryAt(t, "S-40") == "" {
		t.Fatal("前置：沒有排定延後重送")
	}
	for _, stmt := range []string{
		`CREATE FUNCTION payment.boom() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'boom'; END $$`,
		`CREATE TRIGGER boom BEFORE INSERT ON payment.movements FOR EACH ROW EXECUTE FUNCTION payment.boom()`,
	} {
		f.exec(t, stmt)
	}
	f.now = f.now.Add(time.Minute + time.Second)
	for i := 0; i < 8; i++ {
		_ = f.module.RunSettle(ctx)
		f.now = f.now.Add(30 * time.Second)
	}
	if n := f.count(t, "SELECT attempts FROM payment.settle_queue"); n < 1 || n > 3 {
		t.Fatalf("4 分鐘內對平嘗試了 %d 次，退避被喚醒拉前了", n)
	}
	if f.blockedReason(t, "S-40") != "PLATFORM_BALANCE" || f.count(t, "SELECT count(*) FROM payment.settle_queue WHERE failed_at IS NOT NULL") != 0 {
		t.Fatalf("原因 %q", f.blockedReason(t, "S-40"))
	}
	f.exec(t, "DROP TRIGGER boom ON payment.movements")
	f.now = f.now.Add(time.Hour)
	f.settle(t)
	wantShape(t, f.movements(t, "S-40"), "TRANSFER:FAILED:100", "TRANSFER:SUCCEEDED:100")
}

func TestAnAcceptedTransferPublishesTransferSucceededOnceInTheSameTransactionAndAReversalDoesNot(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.ready(t, "N-1", 100)
	f.settle(t)
	if len(f.transfers) != 1 {
		t.Fatalf("TransferSucceeded 事件 %d 個，預期 1", len(f.transfers))
	}
	e := f.transfers[0]
	if e.OrderNo != "N-1" || e.StoreID != idfixture.Store(7) || e.Amount != 100 || e.TransferID.IsZero() || !f.transferInTx[0] {
		t.Fatalf("事件 %+v，同交易 %v", e, f.transferInTx)
	}
	f.requeue(t, "N-1")
	f.settle(t)
	if len(f.transfers) != 1 {
		t.Fatalf("重跑結算不該再發事件，現在 %d 個", len(f.transfers))
	}
	r := f.createRefund(t, "N-1", "k", 30, false)
	must(t, f.runRefund(r.ID, false))
	f.settle(t)
	wantShape(t, f.movements(t, "N-1"), "TRANSFER:SUCCEEDED:100", "REVERSAL:SUCCEEDED:30")
	if len(f.transfers) != 1 {
		t.Fatalf("撤回不是賣家收到錢，不該發事件，現在 %d 個", len(f.transfers))
	}
}

func TestAFullRefundBeforeTheTransferPublishesNoTransferSucceeded(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "N-2", 100)
	f.acceptedRefund(t, "N-2", "a", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, "N-2")
	f.settle(t)
	if len(f.movements(t, "N-2")) != 0 || len(f.transfers) != 0 {
		t.Fatalf("全額退款後應得為 0：移動 %v，事件 %d 個", shape(f.movements(t, "N-2")), len(f.transfers))
	}
}

func TestResolvingATransferAnomalyAsSucceededPublishesTransferSucceededOnceWithTheMovementID(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	id := f.anomalousMovement(t, "N-3", 100)
	if len(f.transfers) != 0 {
		t.Fatalf("異常的轉帳還沒結案，不該有事件：%d 個", len(f.transfers))
	}
	ext := f.fake.TransferIDs()[0]
	must(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyMovement, id.UUID(), AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "核對 provider 之後確認已執行", ext))
	f.settle(t)
	if len(f.transfers) != 1 || f.transfers[0].TransferID != id || f.transfers[0].OrderNo != "N-3" || f.transfers[0].Amount != 100 || !f.transferInTx[0] {
		t.Fatalf("結案為成功後的事件 %+v，同交易 %v", f.transfers, f.transferInTx)
	}
}

func TestResolvingATransferAnomalyAsFailedPublishesNoTransferSucceeded(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	id := f.anomalousMovementExecuted(t, "N-4", 100, false)
	must(t, f.module.ResolveAnomaly(context.Background(), f.admin(), AnomalyMovement, id.UUID(), AnomalyFailed, ResolutionProviderNotExecuted, "核對 provider 之後確認沒有執行", ""))
	if len(f.transfers) != 0 {
		t.Fatalf("結案為失敗不該發 TransferSucceeded：%d 個", len(f.transfers))
	}
}
