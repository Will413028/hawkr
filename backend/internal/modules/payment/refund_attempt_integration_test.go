//go:build integration

package payment_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *chargeFixture) attemptSettlements(t *testing.T, refundID ids.RefundID) string {
	t.Helper()
	return f.text(t, "SELECT string_agg(COALESCE(settlement_amount::text, '-'), ',' ORDER BY created_at, id) FROM payment.refund_attempts WHERE refund_id = $1", refundID)
}

func TestACrossCurrencyDuplicateRefundTakesBothRealAmountsFromTheChargeCapacity(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.fake.SetSettlement("USD", "3")
	f.fake.SetFee(0)
	f.paidPayment(t, "RA-1", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.fake.SetRefundRate("2")
	r, ext := f.resolvedAsNotExecuted(t, "RA-1", "k", 30)
	f.fake.SetRefundRate("2.5")
	must(t, f.module.RetryRefund(context.Background(), f.admin(), r, true, "已核對"))
	must(t, f.runRefund(r, false))
	f.lateRefundEvent(t, "evt-ra-dup", ext)
	if got := f.attemptSettlements(t, r); got != "60,75" {
		t.Fatalf("兩次嘗試各自的入帳金額=%s", got)
	}
	f.release(t, "RA-1")
	f.settle(t)
	wantShape(t, f.movements(t, "RA-1"), "TRANSFER:SUCCEEDED:165")
}

func TestARetryKeepsTheSettlementAmountOfTheEarlierAttempt(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.fake.SetSettlement("USD", "3")
	f.fake.SetFee(0)
	f.paidPayment(t, "RA-2", 100)
	f.fake.SetRefundRate("2")
	r := f.acceptedRefund(t, "RA-2", "k", 30)
	must(t, f.fake.SetRefundState(f.refundText(t, "external_refund_id", r), ChargeRefundFailed, "declined"))
	f.syncRefund(t, ctx, r)
	if f.refundText(t, "status", r) != "NEEDS_ACTION" {
		t.Fatalf("前置：%s", f.refundText(t, "status", r))
	}
	f.fake.SetRefundRate("2.5")
	must(t, f.module.RetryRefund(ctx, f.admin(), r, false, "重退"))
	f.fake.NextRefundState(ChargeRefundPending)
	must(t, f.runRefund(r, false))
	if got := f.attemptSettlements(t, r); got != "60,75" {
		t.Fatalf("兩次嘗試各自的入帳金額=%s", got)
	}
}

func TestAChangedRulingOnlyVoidsTheRecoveryOfThatDisputeRow(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	ctx := context.Background()
	f.paidPayment(t, "RA-3", 100)
	r := f.refusedRefund(t, "RA-3", "k", 30)
	id := f.openOn(t, "RA-3", ChargeDisputeLost)
	must(t, f.module.RecordDisputeRecovery(ctx, f.admin(), r, id))
	other := uuid.NewV7()
	f.exec(t, `INSERT INTO payment.disputes (id, provider, external_dispute_id, payment_id, external_payment_id, status, opened_at, fetched_at)
SELECT $1, 'other_provider', external_dispute_id, payment_id, external_payment_id, 'lost', opened_at, fetched_at FROM payment.disputes WHERE external_dispute_id = $2`, other, id)
	f.exec(t, "UPDATE payment.refund_closures SET dispute_id = $2 WHERE refund_id = $1", r, other)
	f.now = f.now.Add(time.Hour)
	f.setDispute(t, id, ChargeDisputeAppealNeedsResponse)
	f.syncDispute(t, id)
	if got := f.refundText(t, "status", r); got != "RECOVERED_BY_DISPUTE" {
		t.Fatalf("另一個金流商的同編號爭議改判影響了結案，狀態=%s", got)
	}
}

func TestAnEventForAnUnknownPaymentEndsTheSameWhetherHandledOrSwept(t *testing.T) {
	t.Parallel()
	for name, deliver := range map[string]func(t *testing.T, f *chargeFixture){
		"handler": func(t *testing.T, f *chargeFixture) { f.receive(t, "evt-unknown", "pi_unknown|succeeded") },
		"sweep": func(t *testing.T, f *chargeFixture) {
			h := http.Header{}
			h.Set(ChargeFakeEventHeader, "evt-unknown")
			must(t, f.module.ReceivePaymentEvent(context.Background(), h, []byte("pi_unknown|succeeded")))
			f.now = f.now.Add(time.Hour)
			_, _, err := f.module.SweepPayments(context.Background())
			must(t, err)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setupCharge(t)
			deliver(t, f)
			if !f.processed(t, "evt-unknown") {
				t.Fatal("事件沒有標記已處理")
			}
			if n := f.jobs.count("payment.refund_adopt"); n != 0 {
				t.Fatalf("對不回付款的付款事件排了 %d 個退款對回", n)
			}
		})
	}
}

func TestWritingASettlementDoesNotMoveTheTimeTheRefundEnteredItsStatus(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.crossCurrency(0)
	f.paidPayment(t, "RA-4", 100)
	f.fake.HoldRefundSettlement(true)
	r := f.acceptedRefund(t, "RA-4", "k", 30)
	entered := f.refundText(t, "status_changed_at", r)
	f.now = f.now.Add(time.Hour)
	f.fake.HoldRefundSettlement(false)
	must(t, f.fake.ReleaseRefundSettlement(f.refundText(t, "external_refund_id", r)))
	f.syncRefund(t, ctx, r)
	if f.refundText(t, "status", r) != "REFUNDING" || f.attemptSettlements(t, r) == "-" {
		t.Fatalf("前置：%s，入帳=%s", f.refundText(t, "status", r), f.attemptSettlements(t, r))
	}
	if got := f.refundText(t, "status_changed_at", r); got != entered {
		t.Fatalf("進入狀態時間從 %s 變成 %s", entered, got)
	}
}
