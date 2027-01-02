//go:build integration

package payment_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func setupRecovery(t *testing.T) *chargeFixture {
	t.Helper()
	f := setupDispute(t)
	f.fake.SetFee(3)
	return f
}

func (f *chargeFixture) sold(t *testing.T, orderNo string) {
	t.Helper()
	f.paidPayment(t, orderNo, 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, orderNo)
	f.settle(t)
	wantShape(t, f.movements(t, orderNo), "TRANSFER:SUCCEEDED:97")
}

func (f *chargeFixture) disputeFunds(t *testing.T, id string, amount int64, debit *int64) {
	t.Helper()
	var d *ChargeDisputeDebit
	if debit != nil {
		d = &ChargeDisputeDebit{Amount: *debit, Currency: "TWD"}
	}
	must(t, f.fake.SetDisputeFunds(id, amount, "TWD", d))
}

func amountOf(v int64) *int64 { return &v }

func (f *chargeFixture) disputeAt(t *testing.T, external string, status ChargeDisputeStatus, amount, debit int64) string {
	t.Helper()
	id := f.fake.OpenDispute(external, status)
	f.disputeFunds(t, id, amount, amountOf(debit))
	f.syncDispute(t, id)
	return id
}

func (f *chargeFixture) disputeOf(t *testing.T, orderNo string, status ChargeDisputeStatus, amount, debit int64) string {
	t.Helper()
	return f.disputeAt(t, f.externalOf(t, orderNo), status, amount, debit)
}

func (f *chargeFixture) ruled(t *testing.T, id string, status ChargeDisputeStatus) {
	t.Helper()
	f.setDispute(t, id, status)
	f.syncDispute(t, id)
}

func (f *chargeFixture) disputeUUID(t *testing.T, external string) ids.DisputeID {
	t.Helper()
	return ids.MustParse[ids.DisputeID](f.text(t, "SELECT id::text FROM payment.disputes WHERE external_dispute_id = $1", external))
}

func (f *chargeFixture) wantMoved(t *testing.T, orderNo string, want int64) {
	t.Helper()
	if got := f.moved(t, orderNo); got != want {
		t.Fatalf("訂單 %s 賣家手上 %d，預期 %d：%v", orderNo, got, want, shape(f.movements(t, orderNo)))
	}
}

func (f *chargeFixture) listedDisputes(t *testing.T, filter DisputeFilter) []DisputeRecord {
	t.Helper()
	page, err := f.module.ListDisputes(context.Background(), filter, nil, 20)
	must(t, err)
	return page.Records
}

func (f *chargeFixture) deductions(t *testing.T, external string) map[string]int64 {
	t.Helper()
	for _, r := range f.listedDisputes(t, DisputeFilter{}) {
		if r.ExternalDisputeID != external {
			continue
		}
		out := map[string]int64{}
		for _, o := range r.Orders {
			out[o.OrderNo] = o.Deduction
		}
		return out
	}
	t.Fatalf("清單沒有爭議 %s", external)
	return nil
}

func (f *chargeFixture) blockedNow(t *testing.T) int {
	t.Helper()
	page, err := f.module.ListBlockedSettlements(context.Background(), BlockedSettlementFilter{}, nil, 20)
	must(t, err)
	return len(page.Settlements)
}

func TestAnOpenDisputeWithholdsTheUntransferredMoneyAndAWinReleasesIt(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.paidPayment(t, "R-1", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	id := f.disputeOf(t, "R-1", ChargeDisputeNeedsResponse, 30, 30)
	f.release(t, "R-1")
	f.settle(t)
	wantShape(t, f.movements(t, "R-1"), "TRANSFER:SUCCEEDED:67")
	f.ruled(t, id, ChargeDisputeWon)
	f.settle(t)
	wantShape(t, f.movements(t, "R-1"), "TRANSFER:SUCCEEDED:67", "TRANSFER:SUCCEEDED:30")
	f.noViolations(t)
}

func TestAnOpenDisputeTakesNothingBackUntilItIsLost(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.sold(t, "R-2")
	id := f.disputeOf(t, "R-2", ChargeDisputeNeedsResponse, 30, 30)
	f.settle(t)
	f.wantMoved(t, "R-2", 97)
	f.ruled(t, id, ChargeDisputeLost)
	f.settle(t)
	wantShape(t, f.movements(t, "R-2"), "TRANSFER:SUCCEEDED:97", "REVERSAL:SUCCEEDED:30")
}

func TestAnInquiryMovesNoMoney(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.paidPayment(t, "R-2b", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	id := f.fake.OpenDispute(f.externalOf(t, "R-2b"), ChargeDisputeWarningNeedsResponse)
	f.disputeFunds(t, id, 100, nil)
	f.syncDispute(t, id)
	f.release(t, "R-2b")
	f.settle(t)
	f.wantMoved(t, "R-2b", 97)
	f.ruled(t, id, ChargeDisputeWarningClosed)
	f.settle(t)
	wantShape(t, f.movements(t, "R-2b"), "TRANSFER:SUCCEEDED:97")
}

func TestARefundRecoveredByTheSameDisputeIsNotDeductedTwice(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		refund int64
		kept   int64
	}{
		{"refund equal to the dispute", 30, 67},
		{"refund smaller than the dispute", 20, 67},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := setupRecovery(t)
			f.sold(t, "R-3")
			r := f.refusedRefund(t, "R-3", "k", c.refund)
			f.settle(t)
			f.wantMoved(t, "R-3", 97-c.refund)
			id := f.disputeOf(t, "R-3", ChargeDisputeLost, 30, 30)
			must(t, f.module.RecordDisputeRecovery(context.Background(), f.admin(), r, id))
			f.settle(t)
			f.wantMoved(t, "R-3", c.kept)
			if got := f.deductions(t, id)["R-3"]; got != 30-c.refund {
				t.Fatalf("清單的扣項=%d，預期 %d", got, 30-c.refund)
			}
		})
	}
}

func TestAPartialReinstatementOfALostDisputeIsFoundByTheSweep(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.sold(t, "R-4")
	id := f.disputeOf(t, "R-4", ChargeDisputeLost, 100, 100)
	f.settle(t)
	f.wantMoved(t, "R-4", 0)
	f.disputeFunds(t, id, 100, amountOf(60))
	if got := f.sweepDisputes(t); len(got) != 1 || got[0] != id {
		t.Fatalf("只有扣款金額改變時應排同步：%v", got)
	}
	f.syncDispute(t, id)
	f.settle(t)
	f.wantMoved(t, "R-4", 37)
}

func TestAnAppealedRulingWaitsAndAWinTransfersBackWhileTheVoidedRefundStaysWithheld(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.sold(t, "R-5")
	r := f.refusedRefund(t, "R-5", "k", 30)
	f.settle(t)
	id := f.disputeOf(t, "R-5", ChargeDisputeLost, 100, 100)
	must(t, f.module.RecordDisputeRecovery(context.Background(), f.admin(), r, id))
	f.settle(t)
	f.wantMoved(t, "R-5", 0)
	before := len(f.movements(t, "R-5"))
	f.ruled(t, id, ChargeDisputeAppealNeedsResponse)
	if f.refundText(t, "status", r) != "NEEDS_ACTION" {
		t.Fatalf("改判後退款=%s", f.refundText(t, "status", r))
	}
	f.settle(t)
	if len(f.movements(t, "R-5")) != before || f.blockedReason(t, "R-5") != "" {
		t.Fatalf("上訴中不該動錢也不算卡住：%v %q", shape(f.movements(t, "R-5")), f.blockedReason(t, "R-5"))
	}
	f.ruled(t, id, ChargeDisputeWon)
	f.settle(t)
	f.wantMoved(t, "R-5", 67)
}

func TestAWinWithoutTheReinstatementRecordChargesTheSellerNothing(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.paidPayment(t, "R-6", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.disputeOf(t, "R-6", ChargeDisputeWon, 100, 100)
	f.release(t, "R-6")
	f.settle(t)
	f.wantMoved(t, "R-6", 97)
}

func TestALostDisputeWithoutADebitRecordMovesNoMoneyUntilItAppears(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.sold(t, "R-7")
	id := f.fake.OpenDispute(f.externalOf(t, "R-7"), ChargeDisputeLost)
	f.disputeFunds(t, id, 100, nil)
	f.syncDispute(t, id)
	f.settle(t)
	f.wantMoved(t, "R-7", 97)
	if got := f.blockedReason(t, "R-7"); got != "FACTS_PENDING" {
		t.Fatalf("卡住原因=%q", got)
	}
	f.now = f.now.Add(7 * time.Hour)
	if got := f.sweepDisputes(t); len(got) != 1 || got[0] != id {
		t.Fatalf("已結束但沒有扣款紀錄的爭議應繼續重讀：%v", got)
	}
	f.disputeFunds(t, id, 100, amountOf(100))
	f.syncDispute(t, id)
	f.settle(t)
	f.wantMoved(t, "R-7", 0)
}

func (f *chargeFixture) twoStores(t *testing.T) {
	t.Helper()
	f.paidGroup(t)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.enableAccount(t, idfixture.Store(8), "acct_8", true)
	f.release(t, "PO-A")
	f.release(t, "PO-B")
	f.settle(t)
}

func TestAWholeDisputeOfAMultiStorePaymentIsSplitAcrossTheOrders(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.twoStores(t)
	id := f.disputeOf(t, "PO-A", ChargeDisputeLost, 350, 349)
	got := f.deductions(t, id)
	if got["PO-A"]+got["PO-B"] != 349 || got["PO-A"] != 100 || got["PO-B"] != 249 {
		t.Fatalf("分配=%v", got)
	}
	f.settle(t)
	f.wantMoved(t, "PO-A", 0)
	f.wantMoved(t, "PO-B", 1)
}

func TestAPartialDisputeOfAMultiStorePaymentWaitsForAnAdministratorToAssignIt(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	ctx := context.Background()
	f.twoStores(t)
	ext := f.disputeOf(t, "PO-A", ChargeDisputeLost, 50, 50)
	id := f.disputeUUID(t, ext)
	f.settle(t)
	f.wantMoved(t, "PO-A", 100)
	f.wantMoved(t, "PO-B", 250)
	if rows := f.listedDisputes(t, DisputeFilter{NeedsAssignmentOnly: true}); len(rows) != 1 || rows[0].ID != id {
		t.Fatalf("待指定=%+v", rows)
	}
	wantKind(t, f.module.AssignDispute(ctx, f.admin(), id, f.paymentOrderID(t, "PO-B"), " "), apperr.KindInvalidInput, "空理由")
	must(t, f.module.AssignDispute(ctx, f.admin(), id, f.paymentOrderID(t, "PO-B"), "買家指 B 店商品"))
	f.settle(t)
	f.wantMoved(t, "PO-A", 100)
	f.wantMoved(t, "PO-B", 200)
	if rows := f.listedDisputes(t, DisputeFilter{NeedsAssignmentOnly: true}); len(rows) != 0 {
		t.Fatalf("指定後仍待指定：%+v", rows)
	}
	wantKind(t, f.module.AssignDispute(ctx, f.admin(), id, f.paymentOrderID(t, "PO-B"), "重複"), apperr.KindFailedPrecondition, "同一張")
	f.disputeFunds(t, ext, 50, amountOf(40))
	f.syncDispute(t, ext)
	f.settle(t)
	f.wantMoved(t, "PO-B", 210)
	must(t, f.module.AssignDispute(ctx, f.admin(), id, f.paymentOrderID(t, "PO-A"), "改指 A 店"))
	f.settle(t)
	f.wantMoved(t, "PO-A", 60)
	f.wantMoved(t, "PO-B", 250)
	if f.auditCount(t) != 2 || f.text(t, "SELECT DISTINCT target_type FROM adminaudit.records") != "payment_dispute" {
		t.Fatalf("稽核 %d 筆", f.auditCount(t))
	}
}

func TestAnAutomaticallyAllocatedDisputeCannotBeReassigned(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.twoStores(t)
	ext := f.disputeOf(t, "PO-A", ChargeDisputeLost, 350, 350)
	wantKind(t, f.module.AssignDispute(context.Background(), f.admin(), f.disputeUUID(t, ext), f.paymentOrderID(t, "PO-B"), "改指"), apperr.KindFailedPrecondition, "自動分配")
	if got := f.deductions(t, ext); got["PO-A"] != 100 || got["PO-B"] != 250 {
		t.Fatalf("分配=%v", got)
	}
}

func TestARefundInFlightIsNotCountedAsReturnedWhenADisputeIsAllocated(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.storesOf(t, 600, 400)
	refund := f.acceptedRefund(t, "PO-A", "a", 600)
	ext := f.disputeOf(t, "PO-A", ChargeDisputeNeedsResponse, 400, 400)
	f.finishRefund(t, refund, ChargeRefundFailed, "expired_or_canceled_card")
	f.syncDispute(t, ext)
	if rows := f.listedDisputes(t, DisputeFilter{NeedsAssignmentOnly: true}); len(rows) != 1 || rows[0].Allocation != DisputeAllocationManual {
		t.Fatalf("待指定=%+v", rows)
	}
	if got := f.deductions(t, ext); got["PO-A"] != 0 || got["PO-B"] != 0 {
		t.Fatalf("分配=%v", got)
	}
}

func (f *chargeFixture) storesOf(t *testing.T, a, b int64) {
	t.Helper()
	f.order("PO-A", idfixture.Buyer(11), idfixture.Store(7), a)
	f.order("PO-B", idfixture.Buyer(11), idfixture.Store(8), b)
	p, err := f.pay(context.Background(), idfixture.Buyer(11), "PO-A", "PO-B")
	must(t, err)
	must(t, f.fake.Settle(f.externalOf(t, "PO-A"), PaymentStateSucceeded, f.now))
	f.sync(t, p.ID)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.enableAccount(t, idfixture.Store(8), "acct_8", true)
}

func (f *chargeFixture) releaseBoth(t *testing.T) {
	t.Helper()
	f.release(t, "PO-A")
	f.release(t, "PO-B")
	f.settle(t)
}

func TestAPendingAssignmentIsNotDecidedAgainAfterARefund(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.storesOf(t, 600, 400)
	ext := f.disputeOf(t, "PO-A", ChargeDisputeNeedsResponse, 400, 400)
	f.finishRefund(t, f.acceptedRefund(t, "PO-A", "a", 600), ChargeRefundSucceeded, "")
	f.syncDispute(t, ext)
	f.releaseBoth(t)
	f.wantMoved(t, "PO-B", 400)
	if rows := f.listedDisputes(t, DisputeFilter{NeedsAssignmentOnly: true}); len(rows) != 1 || rows[0].Allocation != DisputeAllocationManual {
		t.Fatalf("待指定=%+v", rows)
	}
}

func TestAnInquiryIsAllocatedOnlyWhenMoneyIsTaken(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.storesOf(t, 600, 400)
	ext := f.fake.OpenDispute(f.externalOf(t, "PO-A"), ChargeDisputeWarningNeedsResponse)
	f.disputeFunds(t, ext, 1000, nil)
	f.syncDispute(t, ext)
	f.finishRefund(t, f.acceptedRefund(t, "PO-A", "a", 600), ChargeRefundSucceeded, "")
	f.disputeFunds(t, ext, 400, amountOf(400))
	f.ruled(t, ext, ChargeDisputeNeedsResponse)
	if got := f.deductions(t, ext); got["PO-A"] != 0 || got["PO-B"] != 400 {
		t.Fatalf("分配=%v", got)
	}
}

func TestAnUnreadableDebitKeepsTheMoneyHeld(t *testing.T) {
	t.Parallel()
	for _, status := range []ChargeDisputeStatus{ChargeDisputeNeedsResponse, ChargeDisputeLost} {
		t.Run(string(status), func(t *testing.T) {
			t.Parallel()
			heldWhileUnreadable(t, status)
		})
	}
}

func heldWhileUnreadable(t *testing.T, status ChargeDisputeStatus) {
	t.Helper()
	f := setupRecovery(t)
	f.paidPayment(t, "U-1", 1100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	ext := f.disputeOf(t, "U-1", status, 1100, 1007)
	must(t, f.fake.SetDisputeDebitError(ext, errors.New("幣別混雜")))
	f.syncDispute(t, ext)
	f.release(t, "U-1")
	f.settle(t)
	f.wantMoved(t, "U-1", 0)
	if got := f.blockedReason(t, "U-1"); got != "FACTS_PENDING" {
		t.Fatalf("卡住原因=%q", got)
	}
	if got := f.count(t, "SELECT settlement_debited FROM payment.disputes"); got != 1007 {
		t.Fatalf("扣款被蓋掉：%d", got)
	}
	f.now = f.now.Add(7 * time.Hour)
	if got := f.sweepDisputes(t); len(got) != 1 || got[0] != ext {
		t.Fatalf("讀不出來的爭議應重讀：%v", got)
	}
	must(t, f.fake.SetDisputeDebitError(ext, nil))
	f.syncDispute(t, ext)
	f.settle(t)
	f.wantMoved(t, "U-1", 90)
}

func TestAnUnreadableAmountLeavesTheSplitAsDecided(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.twoStores(t)
	ext := f.disputeOf(t, "PO-A", ChargeDisputeNeedsResponse, 350, 350)
	f.disputeFunds(t, ext, 0, amountOf(350))
	f.syncDispute(t, ext)
	if got := f.deductions(t, ext); got["PO-A"] != 100 || got["PO-B"] != 250 {
		t.Fatalf("分配=%v", got)
	}
	if got := f.count(t, "SELECT amount FROM payment.disputes"); got != 350 {
		t.Fatalf("金額=%d", got)
	}
}

func TestADisputeAssignedOrRecordedInEitherOrderIsRecoveredOnce(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name        string
		recordFirst bool
	}{
		{"refund closed before the assignment", true},
		{"refund closed after the assignment", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := setupDispute(t)
			ctx := context.Background()
			f.twoStores(t)
			r := f.refusedRefund(t, "PO-B", "k", 50)
			f.settle(t)
			ext := f.disputeOf(t, "PO-A", ChargeDisputeLost, 50, 50)
			record := func() {
				must(t, f.module.RecordDisputeRecovery(ctx, f.admin(), r, ext))
				f.settle(t)
			}
			assign := func() {
				must(t, f.module.AssignDispute(ctx, f.admin(), f.disputeUUID(t, ext), f.paymentOrderID(t, "PO-A"), "A 店"))
				f.settle(t)
			}
			if c.recordFirst {
				record()
				assign()
			} else {
				assign()
				record()
			}
			f.wantMoved(t, "PO-A", 100)
			f.wantMoved(t, "PO-B", 200)
		})
	}
}

func TestEverySucceededRefundAttemptCountsAsMoneyAlreadyReturned(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	ctx := context.Background()
	f.storesOf(t, 600, 400)
	r := f.acceptedRefund(t, "PO-A", "a", 100)
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE payment.refund_attempts SET state = 'SUCCEEDED', closed_at = $2 WHERE refund_id = $1", r, f.now)
	must(t, err)
	_, err = f.db.Conn(ctx).Exec(ctx, `INSERT INTO payment.refund_attempts (id, refund_id, external_refund_id, called_at, state, closed_at, created_at)
VALUES (gen_random_uuid(), $1, 'fake_re_duplicate', $2, 'SUCCEEDED', $2, $2)`, r, f.now)
	must(t, err)
	ext := f.disputeOf(t, "PO-A", ChargeDisputeLost, 800, 800)
	if got := f.deductions(t, ext); got["PO-A"] != 400 || got["PO-B"] != 400 {
		t.Fatalf("分配=%v", got)
	}
}

func TestEachDisputeOfAPaymentIsDeductedSeparately(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.sold(t, "R-9")
	f.disputeOf(t, "R-9", ChargeDisputeLost, 30, 30)
	f.disputeOf(t, "R-9", ChargeDisputeLost, 20, 20)
	f.settle(t)
	f.wantMoved(t, "R-9", 47)
}

func TestADisputeOfASupersededIntentTakesNothingFromTheSeller(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	_, oldExt, newExt := f.repay(t, "R-10")
	must(t, f.fake.Settle(newExt, PaymentStateSucceeded, f.now))
	f.sync(t, ids.MustParse[ids.PaymentID](f.text(t, "SELECT payment_id::text FROM payment.payment_orders WHERE order_no = 'R-10'")))
	amount := f.count(t, "SELECT amount FROM payment.payment_orders WHERE order_no = 'R-10'")
	id := f.disputeAt(t, oldExt, ChargeDisputeLost, amount, amount)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, "R-10")
	f.settle(t)
	f.wantMoved(t, "R-10", amount-3)
	rows := f.listedDisputes(t, DisputeFilter{})
	if len(rows) != 1 || !rows[0].Superseded || rows[0].NeedsAssignment || f.deductions(t, id)["R-10"] != 0 {
		t.Fatalf("清單=%+v", rows)
	}
}

func TestADisputeLostWhileATransferIsInFlightIsTakenBackAfterIt(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.paidPayment(t, "R-11", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, "R-11")
	f.clearJobs()
	must(t, f.module.RunSettle(context.Background()))
	jobIDs := f.jobIDs(t, kindMovementSend, "movement_id")
	if len(jobIDs) != 1 {
		t.Fatalf("job=%v", jobIDs)
	}
	f.clearJobs()
	f.disputeOf(t, "R-11", ChargeDisputeLost, 30, 30)
	f.settle(t)
	wantShape(t, f.movements(t, "R-11"), "TRANSFER:CALLING:97")
	must(t, f.sendMovement(ids.From[ids.MovementID](jobIDs[0]), false))
	f.settle(t)
	wantShape(t, f.movements(t, "R-11"), "TRANSFER:SUCCEEDED:97", "REVERSAL:SUCCEEDED:30")
}

func TestRedeliveredAndStaleDisputeReadsAddNoReversal(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.sold(t, "R-12")
	id := f.disputeOf(t, "R-12", ChargeDisputeLost, 30, 30)
	f.settle(t)
	for n := range 3 {
		f.receive(t, fmt.Sprintf("evt-%d", n), id)
		f.syncDispute(t, id)
		f.settle(t)
	}
	wantShape(t, f.movements(t, "R-12"), "TRANSFER:SUCCEEDED:97", "REVERSAL:SUCCEEDED:30")
	f.fake.AfterNextGetDispute(func() {
		f.disputeFunds(t, id, 30, amountOf(20))
		f.syncDispute(t, id)
		f.settle(t)
		f.disputeFunds(t, id, 30, amountOf(30))
	})
	f.syncDispute(t, id)
	if got := f.count(t, "SELECT settlement_debited FROM payment.disputes"); got != 20 {
		t.Fatalf("較舊的讀取蓋掉了扣款金額：%d", got)
	}
	if n := f.count(t, "SELECT count(*) FROM payment.settle_queue"); n != 0 {
		t.Fatalf("過期讀取排了對平：%d", n)
	}
}

func TestADisputeWriteQueuesTheSettlementOfEveryReleasedOrder(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.sold(t, "R-12b")
	f.disputeOf(t, "R-12b", ChargeDisputeLost, 30, 30)
	if n := f.count(t, "SELECT count(*) FROM payment.settle_queue"); n != 1 {
		t.Fatalf("對平佇列 %d 筆", n)
	}
}

func TestAPermanentlyRefusedDisputeReversalStopsAndCompletesAfterARetry(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.sold(t, "R-13")
	f.fake.FailReversal(refused("account_closed"))
	f.disputeOf(t, "R-13", ChargeDisputeLost, 30, 30)
	f.settle(t)
	if f.blockedReason(t, "R-13") != "PROVIDER_REFUSED" || f.blockedNow(t) != 1 {
		t.Fatalf("原因=%q 清單=%d", f.blockedReason(t, "R-13"), f.blockedNow(t))
	}
	must(t, f.module.RetryOrderSettlement(context.Background(), f.admin(), f.paymentOrderID(t, "R-13"), "已確認原因排除"))
	f.settle(t)
	f.wantMoved(t, "R-13", 67)
}

func TestACrossCurrencyDisputeAboveTheNetLeavesTheOtherOrderAlone(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.crossCurrency(feeOfExample)
	f.twoOrderPayment(t, "R-14a", "R-14b")
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, "R-14a")
	f.release(t, "R-14b")
	f.settle(t)
	kept := f.moved(t, "R-14b")
	ext := f.fake.OpenDispute(f.externalOf(t, "R-14a"), ChargeDisputeLost)
	must(t, f.fake.SetDisputeFunds(ext, 333, "TWD", &ChargeDisputeDebit{Amount: 5000, Currency: "USD"}))
	f.syncDispute(t, ext)
	must(t, f.module.AssignDispute(context.Background(), f.admin(), f.disputeUUID(t, ext), f.paymentOrderID(t, "R-14a"), "A 單"))
	f.settle(t)
	f.wantMoved(t, "R-14a", 0)
	f.wantMoved(t, "R-14b", kept)
}

func TestAnOpenDisputeNeverShowsUpAsAStuckPayout(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.paidPayment(t, "R-15", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.disputeOf(t, "R-15", ChargeDisputeNeedsResponse, 100, 100)
	f.release(t, "R-15")
	for range 3 {
		f.requeue(t, "R-15")
		f.settle(t)
		f.now = f.now.Add(48 * time.Hour)
	}
	if f.blockedReason(t, "R-15") != "" || f.blockedNow(t) != 0 {
		t.Fatalf("原因=%q 清單=%d", f.blockedReason(t, "R-15"), f.blockedNow(t))
	}
}

func TestSellerEarningsTheDisputeListAndTheSettlementAgreeOnTheDeduction(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.paidPayment(t, "R-16", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	id := f.disputeOf(t, "R-16", ChargeDisputeNeedsResponse, 30, 30)
	wantOutstanding := func(want int64) {
		t.Helper()
		got, err := f.module.OrderEarnings(context.Background(), idfixture.Store(7), "R-16")
		must(t, err)
		if got.Outstanding == nil || *got.Outstanding != want {
			t.Fatalf("賣家收入=%+v，預期未動 %d", got, want)
		}
	}
	wantOutstanding(67)
	f.release(t, "R-16")
	f.settle(t)
	f.ruled(t, id, ChargeDisputeLost)
	if got := f.deductions(t, id)["R-16"]; got != 30 {
		t.Fatalf("清單扣項=%d", got)
	}
	f.settle(t)
	f.wantMoved(t, "R-16", 67)
	f.ruled(t, id, ChargeDisputeWon)
	wantOutstanding(30)
}

func TestActivatingAnAccountSkipsOrdersTheDisputeTookWhole(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	external := f.openAccount(t, idfixture.Store(7))
	f.paidPayment(t, "R-16b", 100)
	f.release(t, "R-16b")
	f.disputeOf(t, "R-16b", ChargeDisputeNeedsResponse, 100, 100)
	f.settle(t)
	f.setTransfers(t, idfixture.Store(7), external, true)
	if n := f.count(t, "SELECT count(*) FROM payment.settle_queue"); n != 0 {
		t.Fatalf("整筆被爭議扣住的訂單不該被叫醒：%d", n)
	}
}

func TestAPlatformAbsorbedDisputeReturnsTheRecoveredMoneyAndCanBeChargedAgain(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	ctx := context.Background()
	f.sold(t, "R-17")
	ext := f.disputeOf(t, "R-17", ChargeDisputeLost, 100, 100)
	id := f.disputeUUID(t, ext)
	f.settle(t)
	f.wantMoved(t, "R-17", 0)
	wantKind(t, f.module.SetDisputeAbsorbed(ctx, f.admin(), id, false, "原本就向賣家收"), apperr.KindFailedPrecondition, "沒有改變")
	must(t, f.module.SetDisputeAbsorbed(ctx, f.admin(), id, true, "有送達證明"))
	f.settle(t)
	f.wantMoved(t, "R-17", 97)
	if got := f.deductions(t, ext)["R-17"]; got != 0 {
		t.Fatalf("平台承擔的扣項=%d", got)
	}
	must(t, f.module.SetDisputeAbsorbed(ctx, f.admin(), id, false, "證明不實"))
	f.settle(t)
	f.wantMoved(t, "R-17", 0)
	if f.auditCount(t) != 2 {
		t.Fatalf("稽核 %d 筆", f.auditCount(t))
	}
}
