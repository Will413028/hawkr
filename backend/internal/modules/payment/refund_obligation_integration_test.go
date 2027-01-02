//go:build integration

package payment_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *chargeFixture) refusedRefund(t *testing.T, orderNo, key string, amount int64) ids.RefundID {
	t.Helper()
	r := f.createRefund(t, orderNo, key, amount, false)
	f.fake.FailRefund(ErrChargePermanent)
	must(t, f.runRefund(r.ID, false))
	return r.ID
}

func (f *chargeFixture) resolvedAsNotExecuted(t *testing.T, orderNo, key string, amount int64) (ids.RefundID, string) {
	t.Helper()
	r := f.createRefund(t, orderNo, key, amount, false)
	f.fake.FailRefundAfterCreate(errors.New("回應逾時"))
	if err := f.runRefund(r.ID, false); err == nil {
		t.Fatal("回應遺失沒有回錯誤")
	}
	ids := f.fake.RefundIDs()
	f.setRefundStatus(t, r.ID, "ANOMALY")
	must(t, f.module.ResolveAnomaly(context.Background(), f.admin(), AnomalyRefund, f.refundAttemptID(t, r.ID).UUID(), AnomalyFailed, ResolutionProviderNotExecuted, "後台查無", ""))
	return r.ID, ids[len(ids)-1]
}

func (f *chargeFixture) lateRefundEvent(t *testing.T, eventID, external string) {
	t.Helper()
	f.clearJobs()
	f.receive(t, eventID, external+"|succeeded")
	f.jobs.mu.Lock()
	queued := slices.ContainsFunc(f.jobs.args, func(a river.JobArgs) bool { return a.Kind() == "payment.refund_adopt" })
	f.jobs.mu.Unlock()
	if !queued {
		t.Fatal("沒有外部編號的嘗試收到事件，沒有排對回的 job")
	}
	must(t, f.module.AdoptPaymentRefund(context.Background(), external))
}

func (f *chargeFixture) duplicates(t *testing.T, refundID ids.RefundID) int64 {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM payment.refund_duplicates WHERE refund_id = $1", refundID)
}

func TestARefusedRefundHoldsTheMoneyAndTheSellerIsOnlyPaidTheRest(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "O-1", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	r := f.refusedRefund(t, "O-1", "k", 30)
	f.release(t, "O-1")
	f.settle(t)
	wantShape(t, f.movements(t, "O-1"), "TRANSFER:SUCCEEDED:70")
	if f.refundText(t, "status", r) != "NEEDS_ACTION" {
		t.Fatalf("狀態=%s", f.refundText(t, "status", r))
	}
	f.refusedRefund(t, "O-1", "k2", 20)
	f.settle(t)
	wantShape(t, f.movements(t, "O-1"), "TRANSFER:SUCCEEDED:70", "REVERSAL:SUCCEEDED:20")
}

func TestARefundTheProviderFailsOnCreationIsReversedFromWhatWasAlreadyTransferred(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.ready(t, "O-11", 100)
	f.settle(t)
	r := f.createRefund(t, "O-11", "k", 30, false).ID
	f.settle(t)
	wantShape(t, f.movements(t, "O-11"), "TRANSFER:SUCCEEDED:100")
	f.fake.NextRefundState(ChargeRefundFailed)
	must(t, f.runRefund(r, false))
	f.settle(t)
	wantShape(t, f.movements(t, "O-11"), "TRANSFER:SUCCEEDED:100", "REVERSAL:SUCCEEDED:30")
}

func TestARetryAfterARefusalSendsANewAttemptAndAudits(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "O-2", 100)
	r := f.refusedRefund(t, "O-2", "k", 30)
	key := f.refundKey(t, r)
	audits := f.auditCount(t)
	f.clearJobs()
	must(t, f.module.RetryRefund(ctx, f.admin(), r, false, "餘額補足"))
	if f.refundText(t, "status", r) != "PENDING" || f.refundKey(t, r) == key || f.auditCount(t) != audits+1 || len(f.jobIDs(t, kindRefundCreate, "refund_id")) != 1 {
		t.Fatalf("重退之後：%s，稽核 %d", f.refundText(t, "status", r), f.auditCount(t)-audits)
	}
	must(t, f.runRefund(r, false))
	if f.refundText(t, "status", r) != "SUCCEEDED" || f.duplicates(t, r) != 0 {
		t.Fatalf("狀態=%s", f.refundText(t, "status", r))
	}
	wantKind(t, f.module.RetryRefund(ctx, f.admin(), r, false, "再一次"), apperr.KindFailedPrecondition, "已了結的不能重退")
}

func TestARetryAfterAnInferredFailureRequiresTheDashboardConfirmation(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "O-3", 100)
	r, _ := f.resolvedAsNotExecuted(t, "O-3", "k", 30)
	wantKind(t, f.module.RetryRefund(ctx, f.admin(), r, false, "重試"), apperr.KindFailedPrecondition, "沒有確認不能重退")
	must(t, f.module.RetryRefund(ctx, f.admin(), r, true, "已核對後台"))
}

func TestAnOpenDisputeRejectsARetryAndAnExternalRefund(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	ctx := context.Background()
	f.paidPayment(t, "O-4", 100)
	r := f.refusedRefund(t, "O-4", "k", 30)
	f.openOn(t, "O-4", ChargeDisputeNeedsResponse)
	wantKind(t, f.module.RetryRefund(ctx, f.admin(), r, false, "重試"), apperr.KindFailedPrecondition, "爭議中不能重退")
	wantKind(t, f.module.RecordExternalRefund(ctx, f.admin(), r, f.now, "TX-1"), apperr.KindFailedPrecondition, "爭議中不能登記")
}

func TestAnExternallyPaidRefundKeepsTheMoneyHeldAndCountsAsClosed(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "O-5", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	r := f.refusedRefund(t, "O-5", "k", 30)
	f.release(t, "O-5")
	f.settle(t)
	must(t, f.module.RecordExternalRefund(ctx, f.admin(), r, f.now, "TX-1"))
	f.settle(t)
	wantShape(t, f.movements(t, "O-5"), "TRANSFER:SUCCEEDED:70")
	c := f.refundClosures(t, "O-5")["O-5"]
	if f.refundText(t, "status", r) != "REFUNDED_EXTERNALLY" || c.HasOpen || c.LastClosedAt == nil || !c.LastClosedAt.Equal(f.now) {
		t.Fatalf("狀態=%s %+v", f.refundText(t, "status", r), c)
	}
}

func TestADisputeRecoveryNeedsALostDisputeAndIsVoidedWhenTheRulingChanges(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	ctx := context.Background()
	f.paidPayment(t, "O-6", 100)
	r := f.refusedRefund(t, "O-6", "k", 30)
	id := f.openOn(t, "O-6", ChargeDisputeNeedsResponse)
	wantKind(t, f.module.RecordDisputeRecovery(ctx, f.admin(), r, id), apperr.KindFailedPrecondition, "還沒勝出不能登記")
	f.now = f.now.Add(time.Hour)
	f.setDispute(t, id, ChargeDisputeLost)
	f.syncDispute(t, id)
	must(t, f.module.RecordDisputeRecovery(ctx, f.admin(), r, id))
	if f.refundText(t, "status", r) != "RECOVERED_BY_DISPUTE" {
		t.Fatalf("狀態=%s", f.refundText(t, "status", r))
	}
	f.now = f.now.Add(time.Hour)
	f.setDispute(t, id, ChargeDisputeAppealNeedsResponse)
	f.syncDispute(t, id)
	if f.refundText(t, "status", r) != "NEEDS_ACTION" {
		t.Fatalf("改判之後狀態=%s", f.refundText(t, "status", r))
	}
}

func TestAWaivedRefundThatLaterSucceedsIsDeductedAgainAndAnnounced(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.twoOrderPayment(t, "O-7", "O-7b")
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	r, ext := f.resolvedAsNotExecuted(t, "O-7", "k", 30)
	f.waive(t, r)
	f.release(t, "O-7")
	f.settle(t)
	wantShape(t, f.movements(t, "O-7"), "TRANSFER:SUCCEEDED:333")
	f.lateRefundEvent(t, "evt-waived", ext)
	f.settle(t)
	wantShape(t, f.movements(t, "O-7"), "TRANSFER:SUCCEEDED:333", "REVERSAL:SUCCEEDED:30")
	if f.refundText(t, "status", r) != "SUCCEEDED" || len(f.waiverVoided) != 1 || f.waiverVoided[0].RefundID != r || f.duplicates(t, r) != 0 || slices.Contains(f.refundEventInTx, false) {
		t.Fatalf("狀態=%s 事件=%+v", f.refundText(t, "status", r), f.waiverVoided)
	}
}

func TestAnOldAttemptSucceedingAfterARetrySucceededIsRecordedAsADuplicate(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.twoOrderPayment(t, "O-8", "O-8b")
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	r, ext := f.resolvedAsNotExecuted(t, "O-8", "k", 30)
	must(t, f.module.RetryRefund(ctx, f.admin(), r, true, "已核對"))
	must(t, f.runRefund(r, false))
	f.release(t, "O-8")
	f.settle(t)
	wantShape(t, f.movements(t, "O-8"), "TRANSFER:SUCCEEDED:303")
	f.lateRefundEvent(t, "evt-dup", ext)
	f.settle(t)
	wantShape(t, f.movements(t, "O-8"), "TRANSFER:SUCCEEDED:303")
	if f.refundText(t, "status", r) != "SUCCEEDED" || f.duplicates(t, r) != 1 || f.refundClosures(t, "O-8")["O-8"].HasOpen {
		t.Fatalf("狀態=%s 重複=%d", f.refundText(t, "status", r), f.duplicates(t, r))
	}
	var duplicate ids.RefundDuplicateID
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT id FROM payment.refund_duplicates WHERE refund_id = $1", r).Scan(&duplicate))
	must(t, f.module.ResolveDuplicateRefund(ctx, f.admin(), duplicate, DuplicateAbsorbed, "由平台承擔"))
	wantKind(t, f.module.ResolveDuplicateRefund(ctx, f.admin(), duplicate, DuplicateRecovered, "再一次"), apperr.KindFailedPrecondition, "處理過的不能再處理")
}

func TestAnOldAttemptSucceedingFirstStopsTheUnsentRetry(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "O-9", 100)
	r, ext := f.resolvedAsNotExecuted(t, "O-9", "k", 30)
	must(t, f.module.RetryRefund(ctx, f.admin(), r, true, "已核對"))
	calls := f.fake.RefundCalls()
	f.lateRefundEvent(t, "evt-first", ext)
	must(t, f.runRefund(r, false))
	if f.refundText(t, "status", r) != "SUCCEEDED" || f.fake.RefundCalls() != calls || f.duplicates(t, r) != 0 {
		t.Fatalf("狀態=%s 呼叫=%d", f.refundText(t, "status", r), f.fake.RefundCalls()-calls)
	}
	if n := f.count(t, "SELECT count(*) FROM payment.refund_attempts WHERE refund_id = $1 AND closed_at IS NULL", r); n != 0 {
		t.Fatalf("還有 %d 個開著的嘗試", n)
	}
}

func TestACrossCurrencyRefusedRefundIsEstimatedAndReplacedByTheRealAmount(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.crossCurrency(138)
	f.twoOrderPayment(t, "O-10", "O-10b")
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	r := f.createRefund(t, "O-10b", "k", 111, false).ID
	f.release(t, "O-10")
	f.release(t, "O-10b")
	f.settle(t)
	if f.blockedReason(t, "O-10") != "FACTS_PENDING" {
		t.Fatalf("原因=%q", f.blockedReason(t, "O-10"))
	}
	f.fake.NextRefundState(ChargeRefundFailed)
	must(t, f.runRefund(r, false))
	f.settle(t)
	if f.blockedReason(t, "O-10") != "" || f.moved(t, "O-10") != 936 || f.moved(t, "O-10b") != 601 {
		t.Fatalf("原因=%q，已移動 %d／%d", f.blockedReason(t, "O-10"), f.moved(t, "O-10"), f.moved(t, "O-10b"))
	}
	if f.refundText(t, "settlement_amount", r) != "" {
		t.Fatalf("估計值寫進了列：%s", f.refundText(t, "settlement_amount", r))
	}
	f.fake.NextRefundState(ChargeRefundSucceeded)
	f.fake.SetRefundRate("3.003003")
	must(t, f.module.RetryRefund(ctx, f.admin(), r, false, "重退"))
	must(t, f.runRefund(r, false))
	f.settle(t)
	if f.refundText(t, "settlement_amount", r) != "333" || f.moved(t, "O-10b") != 603 {
		t.Fatalf("入帳金額=%s，已移動 %d", f.refundText(t, "settlement_amount", r), f.moved(t, "O-10b"))
	}
}

func TestAStaleDisputeReadDoesNotVoidARecoveryRecordedAfterwards(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	ctx := context.Background()
	f.paidPayment(t, "O-20", 100)
	r := f.refusedRefund(t, "O-20", "k", 30)
	id := f.openOn(t, "O-20", ChargeDisputeNeedsResponse)
	f.now = f.now.Add(time.Hour)
	f.setDispute(t, id, ChargeDisputeLost)
	f.syncDispute(t, id)
	must(t, f.module.RecordDisputeRecovery(ctx, f.admin(), r, id))
	f.now = f.now.Add(-30 * time.Minute)
	f.setDispute(t, id, ChargeDisputeNeedsResponse)
	f.syncDispute(t, id)
	if got := f.refundText(t, "status", r); got != "RECOVERED_BY_DISPUTE" {
		t.Fatalf("過期的爭議讀取作廢了結案，狀態=%s", got)
	}
}

func TestADisputeSyncWaitsForTheTransactionThatHoldsThePayment(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.paidPayment(t, "O-21", 100)
	id := f.openOn(t, "O-21", ChargeDisputeNeedsResponse)
	f.now = f.now.Add(time.Hour)
	f.setDispute(t, id, ChargeDisputeLost)
	locked, release, holder := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		holder <- f.db.InTx(context.Background(), func(ctx context.Context) error {
			if _, err := f.db.Conn(ctx).Exec(ctx, "SELECT 1 FROM payment.payments p JOIN payment.payment_orders o ON o.payment_id = p.id WHERE o.order_no = 'O-21' FOR NO KEY UPDATE OF p"); err != nil {
				return err
			}
			close(locked)
			<-release
			return nil
		})
	}()
	select {
	case <-locked:
	case err := <-holder:
		t.Fatalf("鎖付款列失敗：%v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := f.module.SyncPaymentDispute(context.Background(), id)
		done <- err
	}()
	for f.count(t, "SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND datname = current_database()") == 0 {
		select {
		case err := <-done:
			close(release)
			t.Fatalf("爭議同步沒有等付款列的鎖就完成：%v", err)
		case <-time.After(5 * time.Millisecond):
		}
	}
	close(release)
	must(t, <-holder)
	must(t, <-done)
}

func TestARetriedCrossCurrencyRefundWaitsAFullDayForItsSettlement(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.crossCurrency(feeOfExample)
	f.paidPayment(t, "O-22", 333)
	f.fake.HoldRefundSettlement(true)
	r := f.refusedRefund(t, "O-22", "k", 111)
	f.now = f.now.Add(72 * time.Hour)
	must(t, f.module.RetryRefund(ctx, f.admin(), r, false, "重退"))
	f.now = f.now.Add(25 * time.Hour)
	must(t, f.runRefund(r, false))
	wait, err := f.module.RefundSettlementWait(ctx, r)
	must(t, err)
	if wait != time.Minute || strings.Contains(f.logs.String(), "payment.refund_amount_overdue") {
		t.Fatalf("重退後的重讀間隔=%v", wait)
	}
}

func TestADuplicateIsWithdrawnWhenTheDisputeIsOverturned(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	ctx := context.Background()
	f.paidPayment(t, "O-23", 100)
	r, ext := f.resolvedAsNotExecuted(t, "O-23", "k", 30)
	id := f.openOn(t, "O-23", ChargeDisputeLost)
	must(t, f.module.RecordDisputeRecovery(ctx, f.admin(), r, id))
	f.lateRefundEvent(t, "evt-overturned", ext)
	if f.refundText(t, "status", r) != "RECOVERED_BY_DISPUTE" || f.duplicates(t, r) != 1 {
		t.Fatalf("狀態=%s 重複=%d", f.refundText(t, "status", r), f.duplicates(t, r))
	}
	f.now = f.now.Add(time.Hour)
	f.setDispute(t, id, ChargeDisputeAppealNeedsResponse)
	f.syncDispute(t, id)
	if f.refundText(t, "status", r) != "SUCCEEDED" || f.duplicates(t, r) != 0 {
		t.Fatalf("改判之後狀態=%s 重複=%d", f.refundText(t, "status", r), f.duplicates(t, r))
	}
}

func TestADuplicateRefundDoesNotMoveTheTimeTheRefundClosed(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "O-24", 100)
	r, ext := f.resolvedAsNotExecuted(t, "O-24", "k", 30)
	must(t, f.module.RetryRefund(context.Background(), f.admin(), r, true, "已核對"))
	must(t, f.runRefund(r, false))
	before := f.refundClosures(t, "O-24")["O-24"].LastClosedAt
	f.now = f.now.Add(170 * 24 * time.Hour)
	f.lateRefundEvent(t, "evt-late-dup", ext)
	after := f.refundClosures(t, "O-24")["O-24"].LastClosedAt
	if f.duplicates(t, r) != 1 || before == nil || after == nil || !after.Equal(*before) {
		t.Fatalf("重複=%d 結案時間 %v → %v", f.duplicates(t, r), before, after)
	}
}

func TestADuplicateRefundCapsTheTransferAtWhatTheChargeStillHolds(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "O-25", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	r, ext := f.resolvedAsNotExecuted(t, "O-25", "k", 30)
	must(t, f.module.RetryRefund(context.Background(), f.admin(), r, true, "已核對"))
	must(t, f.runRefund(r, false))
	f.lateRefundEvent(t, "evt-dup-first", ext)
	f.release(t, "O-25")
	f.settle(t)
	wantShape(t, f.movements(t, "O-25"), "TRANSFER:SUCCEEDED:40")
	if got := f.blockedReason(t, "O-25"); got != "SOURCE_CAPACITY" {
		t.Fatalf("原因=%q", got)
	}
}
