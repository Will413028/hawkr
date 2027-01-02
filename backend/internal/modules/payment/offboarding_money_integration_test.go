//go:build integration

package payment_test

import (
	"context"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *chargeFixture) closeStore(t *testing.T, storeID ids.StoreID) {
	t.Helper()
	must(t, f.db.InTx(context.Background(), func(ctx context.Context) error { return f.module.StoreClosed(ctx, storeID, f.now) }))
}

func (f *chargeFixture) reopenStore(t *testing.T, storeID ids.StoreID) {
	t.Helper()
	must(t, f.db.InTx(context.Background(), func(ctx context.Context) error { return f.module.StoreReopened(ctx, storeID) }))
}

func (f *chargeFixture) wantPurgeDeferred(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	f.closeStore(t, idfixture.Store(7))
	f.clearJobs()
	must(t, f.module.PurgeAccount(ctx, idfixture.Store(7), false))
	if n := f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = '00000000-0000-7000-800c-000000000007' AND purge_deferred_at IS NOT NULL AND purge_pending_at IS NULL"); n != 1 {
		t.Fatalf("有未了結的款項時帳戶應保留且不標記清除：%d", n)
	}
	if _, _, err := f.module.SweepAccounts(ctx); err != nil {
		t.Fatal(err)
	}
	if f.jobs.count(kindPurge) != 1 {
		t.Fatalf("延後的清除應由週期掃描重新排入：%d", f.jobs.count(kindPurge))
	}
}

func (f *chargeFixture) wantPurged(t *testing.T) {
	t.Helper()
	must(t, f.module.PurgeAccount(context.Background(), idfixture.Store(7), false))
	if n := f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = '00000000-0000-7000-800c-000000000007'"); n != 0 {
		t.Fatalf("款項了結後帳戶應清除：%d", n)
	}
}

func TestAnUnsettledRefundObligationKeepsThePayoutAccount(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "P-1", 100)
	f.openAccount(t, idfixture.Store(7))
	id := f.refusedRefund(t, "P-1", "k1", 100)
	f.wantPurgeDeferred(t)
	must(t, f.module.RecordExternalRefund(context.Background(), f.admin(), id, f.now, "TX-1"))
	f.wantPurged(t)
}

func TestAnUnsettledPayoutKeepsThePayoutAccountUntilItIsTransferred(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "P-2", 100)
	external := f.openAccount(t, idfixture.Store(7))
	f.release(t, "P-2")
	f.settle(t)
	f.wantPurgeDeferred(t)
	f.setTransfers(t, idfixture.Store(7), external, true)
	f.settle(t)
	wantShape(t, f.movements(t, "P-2"), "TRANSFER:SUCCEEDED:100")
	f.wantPurged(t)
}

func TestAnOpenBankDisputeKeepsThePayoutAccountAndEveryClosedStatusReleasesIt(t *testing.T) {
	t.Parallel()
	for name, closed := range map[string]ChargeDisputeStatus{"warning_closed": ChargeDisputeWarningClosed, "prevented": ChargeDisputePrevented, "won": ChargeDisputeWon} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setupDispute(t)
			f.paidPayment(t, "P-3", 100)
			external := f.openAccount(t, idfixture.Store(7))
			f.setTransfers(t, idfixture.Store(7), external, true)
			f.release(t, "P-3")
			f.settle(t)
			id := f.openOn(t, "P-3", ChargeDisputeWarningNeedsResponse)
			f.settle(t)
			f.wantPurgeDeferred(t)
			f.ruled(t, id, closed)
			f.settle(t)
			f.wantPurged(t)
		})
	}
}

func TestRetryPurgeAndDeleteMappingRefuseWhileMoneyIsUnsettled(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setupCharge(t)
	f.paidPayment(t, "P-4", 100)
	f.openAccount(t, idfixture.Store(7))
	f.closeStore(t, idfixture.Store(7))
	f.exec(t, "UPDATE payment.accounts SET purge_pending_at = $1, purge_blocked_at = $1, purge_blocked_reason = 'provider_refused' WHERE store_id = '00000000-0000-7000-800c-000000000007'", f.now)
	if _, err := f.module.RetryAccountPurge(ctx, f.admin(), idfixture.Store(7)); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("有未了結的撥款時重試清除 err=%v", err)
	}
	if err := f.module.DeleteAccountMapping(ctx, f.admin(), idfixture.Store(7)); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("有未了結的撥款時刪除對應 err=%v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = '00000000-0000-7000-800c-000000000007' AND purge_blocked_at IS NOT NULL"); n != 1 {
		t.Fatalf("被拒後帳戶列不該改變：%d", n)
	}
}

func TestAWaivedRefundAfterARecordedPayoutLeavesTheDifferenceRecordable(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setupCharge(t)
	f.paidPayment(t, "P-6", 100)
	r := f.acceptedRefund(t, "P-6", "k1", 40)
	f.release(t, "P-6")
	f.settle(t)
	f.closeStore(t, idfixture.Store(7))
	in := ExternalPayout{ExpectedAmount: 60, Currency: "TWD", TransferredOn: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC), Reference: "TX-10"}
	must(t, f.module.RecordExternalPayout(ctx, f.admin(), f.paymentOrderID(t, "P-6"), in))
	f.finishRefund(t, r, ChargeRefundFailed, "declined")
	f.waive(t, r)
	f.settle(t)
	in.ExpectedAmount, in.Reference = 40, "TX-11"
	must(t, f.module.RecordExternalPayout(ctx, f.admin(), f.paymentOrderID(t, "P-6"), in))
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.requeue(t, "P-6")
	f.settle(t)
	if got := f.movements(t, "P-6"); len(got) != 0 {
		t.Fatalf("兩筆登記已撥清，不再轉帳：%v", shape(got))
	}
}

func TestAPayoutRecordedAsPaidOtherwiseIsNeverTransferredNorReversed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setupCharge(t)
	f.paidPayment(t, "P-5", 100)
	f.release(t, "P-5")
	f.settle(t)
	paymentOrderID := f.paymentOrderID(t, "P-5")
	in := ExternalPayout{ExpectedAmount: 100, Currency: "TWD", TransferredOn: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC), Reference: "TX-9"}
	wantRefused := func(when string, in ExternalPayout) {
		t.Helper()
		if err := f.module.RecordExternalPayout(ctx, f.admin(), paymentOrderID, in); apperr.KindOf(err) != apperr.KindFailedPrecondition {
			t.Fatalf("%s：err=%v，預期 failed_precondition", when, err)
		}
	}
	wantRefused("店家還沒關閉", in)
	listed, err := f.module.ListBlockedSettlements(ctx, BlockedSettlementFilter{}, nil, 20)
	must(t, err)
	if len(listed.Settlements) != 0 {
		t.Fatalf("營業中店家等開通的訂單不列出：%+v", listed.Settlements)
	}
	f.closeStore(t, idfixture.Store(7))
	listed, err = f.module.ListBlockedSettlements(ctx, BlockedSettlementFilter{}, nil, 20)
	must(t, err)
	if len(listed.Settlements) != 1 || !listed.Settlements[0].CanRecordExternalPayout {
		t.Fatalf("已關閉店家的未撥款項應列出且可登記：%+v", listed.Settlements)
	}
	wrong := in
	wrong.ExpectedAmount = 99
	wantRefused("金額不符", wrong)
	must(t, f.module.RecordExternalPayout(ctx, f.admin(), paymentOrderID, in))
	wantRefused("重複登記", in)

	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.requeue(t, "P-5")
	f.settle(t)
	if got := f.movements(t, "P-5"); len(got) != 0 {
		t.Fatalf("登記後不再轉帳：%v", shape(got))
	}
	f.acceptedRefund(t, "P-5", "k1", 40)
	f.settle(t)
	if got := f.movements(t, "P-5"); len(got) != 0 {
		t.Fatalf("登記後的退款不向金流商收回：%v", shape(got))
	}
	earnings, err := f.module.OrderEarnings(ctx, idfixture.Store(7), "P-5")
	must(t, err)
	if earnings.Outstanding != nil || earnings.HoldReason != "" || earnings.NetAmount == nil || *earnings.NetAmount != 100 {
		t.Fatalf("登記後的退款之後這張訂單應收已對平，不能掛著要收回的金額：%+v", earnings)
	}
}

func TestAReopenedStoreCannotHaveAPayoutRecorded(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setupCharge(t)
	f.paidPayment(t, "P-7", 100)
	f.release(t, "P-7")
	f.settle(t)
	in := ExternalPayout{ExpectedAmount: 100, Currency: "TWD", TransferredOn: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC), Reference: "TX-12"}
	f.closeStore(t, idfixture.Store(7))
	f.reopenStore(t, idfixture.Store(7))
	if err := f.module.RecordExternalPayout(ctx, f.admin(), f.paymentOrderID(t, "P-7"), in); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("重開後不能登記：%v", err)
	}
	listed, err := f.module.ListBlockedSettlements(ctx, BlockedSettlementFilter{}, nil, 20)
	must(t, err)
	if len(listed.Settlements) != 0 {
		t.Fatalf("重開後等開通的訂單不列出：%+v", listed.Settlements)
	}
	f.closeStore(t, idfixture.Store(7))
	must(t, f.module.RecordExternalPayout(ctx, f.admin(), f.paymentOrderID(t, "P-7"), in))
}

func TestMoneyToRecoverKeepsTheAccountButIsNotAPayoutOwedToTheSeller(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setupCharge(t)
	f.paidPayment(t, "P-8", 100)
	external := f.openAccount(t, idfixture.Store(7))
	f.setTransfers(t, idfixture.Store(7), external, true)
	f.release(t, "P-8")
	f.settle(t)
	wantShape(t, f.movements(t, "P-8"), "TRANSFER:SUCCEEDED:100")
	f.acceptedRefund(t, "P-8", "k1", 40)
	owed, err := f.module.HasUnsettledPayouts(ctx, idfixture.Store(7))
	must(t, err)
	if owed {
		t.Fatal("只剩要向賣家收回的金額，不算平台欠賣家")
	}
	f.wantPurgeDeferred(t)
}
