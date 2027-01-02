//go:build integration

package payment_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const (
	rateGross    = "3.018018"
	rateGrossAlt = "3.027027"
	feeOfExample = 69
)

func (f *chargeFixture) crossCurrency(fee int64) {
	f.fake.SetSettlement("USD", rateGross)
	f.fake.SetFee(fee)
}

func (f *chargeFixture) refundAt(t *testing.T, orderNo, key string, amount int64, rate string) {
	t.Helper()
	f.fake.SetRefundRate(rate)
	f.acceptedRefund(t, orderNo, key, amount)
	f.settle(t)
}

func amountsOf(rows []movementRow, kind string) []int64 {
	var out []int64
	for _, r := range rows {
		if r.Kind == kind && r.Status == "SUCCEEDED" {
			out = append(out, r.Amount)
		}
	}
	slices.Sort(out)
	return out
}

func TestSettlementExample1ARefundAfterTheTransferTakesBackItsSettlementAmount(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(feeOfExample)
	f.ready(t, "X-1", 333)
	f.settle(t)
	wantShape(t, f.movements(t, "X-1"), "TRANSFER:SUCCEEDED:936")
	f.refundAt(t, "X-1", "a", 111, rateGross)
	wantShape(t, f.movements(t, "X-1"), "TRANSFER:SUCCEEDED:936", "REVERSAL:SUCCEEDED:335")
	if got := f.moved(t, "X-1"); got != 601 {
		t.Fatalf("賣家手上 %d，預期 601", got)
	}
}

func TestSettlementExample2ThreeRefundsThatEmptyTheOrderRecoverOnlyWhatWasTransferred(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(feeOfExample)
	f.ready(t, "X-2", 333)
	f.settle(t)
	f.refundAt(t, "X-2", "a", 111, rateGross)
	f.refundAt(t, "X-2", "b", 111, rateGross)
	f.refundAt(t, "X-2", "c", 111, rateGrossAlt)
	wantShape(t, f.movements(t, "X-2"), "TRANSFER:SUCCEEDED:936", "REVERSAL:SUCCEEDED:335", "REVERSAL:SUCCEEDED:335", "REVERSAL:SUCCEEDED:266")
	if got := f.moved(t, "X-2"); got != 0 {
		t.Fatalf("賣家手上 %d，預期 0", got)
	}
}

func TestSettlementExample3ARefundBeforeTheTransferLowersTheTransferAndALaterOneEmptiesIt(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(feeOfExample)
	f.paidPayment(t, "X-3", 333)
	f.fake.SetRefundRate(rateGross)
	f.acceptedRefund(t, "X-3", "a", 111)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, "X-3")
	f.settle(t)
	wantShape(t, f.movements(t, "X-3"), "TRANSFER:SUCCEEDED:601")
	f.refundAt(t, "X-3", "b", 222, "3.009009")
	wantShape(t, f.movements(t, "X-3"), "TRANSFER:SUCCEEDED:601", "REVERSAL:SUCCEEDED:601")
	if got := f.moved(t, "X-3"); got != 0 {
		t.Fatalf("賣家手上 %d，預期 0", got)
	}
}

func (f *chargeFixture) exampleFourSetup(t *testing.T, orderNo string) {
	t.Helper()
	f.crossCurrency(feeOfExample)
	f.paidPayment(t, orderNo, 333)
	f.fake.SetRefundRate(rateGross)
	f.acceptedRefund(t, orderNo, "a", 111)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, orderNo)
	f.settle(t)
	wantShape(t, f.movements(t, orderNo), "TRANSFER:SUCCEEDED:601")
}

func (f *chargeFixture) declineByKey(t *testing.T, orderNo, key string) {
	t.Helper()
	ctx := context.Background()
	var id ids.RefundID
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT r.id FROM payment.refunds r JOIN payment.payment_orders o ON o.id = r.payment_order_id WHERE o.order_no = $1 AND r.request_key = $2", orderNo, key).Scan(&id))
	f.finishRefund(t, id, ChargeRefundFailed, "declined")
	f.waive(t, id)
}

func TestSettlementExample4AFullRefundWaitsForTheTopUpInFlightThenRecoversBoth(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.exampleFourSetup(t, "X-4")
	f.fake.FailTransferAfterCreate(errLost)
	f.declineByKey(t, "X-4", "a")
	f.settle(t)
	rows := f.movements(t, "X-4")
	if len(rows) != 2 || rows[1].Status != "CALLING" || rows[1].Amount != 335 {
		t.Fatalf("補轉的移動=%+v", rows)
	}
	f.fake.SetRefundRate("2.972973")
	f.acceptedRefund(t, "X-4", "b", 333)
	f.settle(t)
	if len(f.movements(t, "X-4")) != 2 {
		t.Fatalf("補轉還沒有結果就送了撤回：%v", shape(f.movements(t, "X-4")))
	}
	f.pastResendWindow()
	must(t, f.sendMovement(rows[1].ID, false))
	f.settle(t)
	final := f.movements(t, "X-4")
	if !slices.Equal(amountsOf(final, "TRANSFER"), []int64{335, 601}) || !slices.Equal(amountsOf(final, "REVERSAL"), []int64{335, 601}) {
		t.Fatalf("移動=%v", shape(final))
	}
	if got := f.moved(t, "X-4"); got != 0 {
		t.Fatalf("賣家手上 %d，預期 0", got)
	}
}

func TestSettlementExample5AFullRefundBeforeTheTransferTransfersNothingUntilItFails(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(feeOfExample)
	f.paidPayment(t, "X-5", 333)
	f.fake.SetRefundRate("2.972973")
	f.acceptedRefund(t, "X-5", "a", 333)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, "X-5")
	f.settle(t)
	if len(f.movements(t, "X-5")) != 0 {
		t.Fatalf("應得為 0 卻有移動：%v", shape(f.movements(t, "X-5")))
	}
	f.declineByKey(t, "X-5", "a")
	f.settle(t)
	wantShape(t, f.movements(t, "X-5"), "TRANSFER:SUCCEEDED:936")
	f.refundAt(t, "X-5", "b", 333, "3.003003")
	wantShape(t, f.movements(t, "X-5"), "TRANSFER:SUCCEEDED:936", "REVERSAL:SUCCEEDED:936")
	if got := f.moved(t, "X-5"); got != 0 {
		t.Fatalf("賣家手上 %d，預期 0", got)
	}
}

func TestSettlementExample6ARefusedTopUpStopsAndTheFullRefundStillRecoversWhatWasTransferred(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.exampleFourSetup(t, "X-6")
	f.fake.FailTransfer(refused("declined"))
	f.declineByKey(t, "X-6", "a")
	f.settle(t)
	rows := f.movements(t, "X-6")
	if len(rows) != 2 || rows[1].Status != "FAILED" || rows[1].Reason != "PROVIDER_REFUSED" {
		t.Fatalf("補轉被拒絕之後的移動=%+v", rows)
	}
	f.refundAt(t, "X-6", "b", 333, "2.972973")
	final := f.movements(t, "X-6")
	if !slices.Equal(amountsOf(final, "REVERSAL"), []int64{601}) {
		t.Fatalf("移動=%v", shape(final))
	}
	if got := f.moved(t, "X-6"); got != 0 {
		t.Fatalf("賣家手上 %d，預期 0", got)
	}
}

func (f *chargeFixture) twoOrderPayment(t *testing.T, a, b string) {
	t.Helper()
	f.order(a, idfixture.Buyer(11), idfixture.Store(7), 333)
	f.order(b, idfixture.Buyer(11), idfixture.Store(7), 333)
	p, err := f.pay(context.Background(), idfixture.Buyer(11), a, b)
	must(t, err)
	must(t, f.fake.Settle(f.externalOf(t, a), PaymentStateSucceeded, f.now))
	f.sync(t, p.ID)
	if f.statusOf(t, a) != PaymentSucceeded {
		t.Fatalf("付款沒有入帳：%s", f.statusOf(t, a))
	}
}

func (f *chargeFixture) capacityShort(t *testing.T) {
	t.Helper()
	f.crossCurrency(138)
	f.twoOrderPayment(t, "X-7", "X-7b")
	f.fake.SetRefundRate(rateGross)
	f.acceptedRefund(t, "X-7", "a1", 111)
	f.fake.SetRefundRate("3.24024024")
	f.acceptedRefund(t, "X-7b", "b1", 333)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, "X-7")
	f.settle(t)
}

func TestSettlementExample7TheTransferIsCappedBySourceCapacityAndALaterRefundRecoversTheRest(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.capacityShort(t)
	wantShape(t, f.movements(t, "X-7"), "TRANSFER:SUCCEEDED:596")
	if got := f.blockedReason(t, "X-7"); got != "SOURCE_CAPACITY" {
		t.Fatalf("原因=%q", got)
	}
	if n := strings.Count(f.logs.String(), "payment.settlement_source_short"); n != 1 {
		t.Fatalf("來源額度的錯誤紀錄 %d 次，預期 1", n)
	}
	f.refundAt(t, "X-7", "a2", 111, rateGross)
	wantShape(t, f.movements(t, "X-7"), "TRANSFER:SUCCEEDED:596", "REVERSAL:SUCCEEDED:330")
	if got := f.moved(t, "X-7"); got != 266 {
		t.Fatalf("賣家手上 %d，預期 266", got)
	}
}

func TestACapacityShortfallIsToppedUpWhenAnotherOrdersRefundFails(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.capacityShort(t)
	f.declineByKey(t, "X-7b", "b1")
	f.settle(t)
	wantShape(t, f.movements(t, "X-7"), "TRANSFER:SUCCEEDED:596", "TRANSFER:SUCCEEDED:5")
	if got := f.blockedReason(t, "X-7"); got != "" {
		t.Fatalf("補滿之後原因=%q", got)
	}
}

func TestACapacityBlockedOrderIsToppedUpWhenAnotherOrdersReversalSucceeds(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(138)
	f.twoOrderPayment(t, "X-8", "X-8b")
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, "X-8b")
	f.settle(t)
	wantShape(t, f.movements(t, "X-8b"), "TRANSFER:SUCCEEDED:936")
	f.fake.SetRefundRate("3.24024024")
	f.acceptedRefund(t, "X-8b", "b1", 333)
	f.release(t, "X-8")
	must(t, f.module.RunSettle(context.Background()))
	if got := f.blockedReason(t, "X-8"); got != "SOURCE_CAPACITY" {
		t.Fatalf("額度為負時原因=%q", got)
	}
	f.settle(t)
	wantShape(t, f.movements(t, "X-8b"), "TRANSFER:SUCCEEDED:936", "REVERSAL:SUCCEEDED:936")
	wantShape(t, f.movements(t, "X-8"), "TRANSFER:SUCCEEDED:931")
}

func TestARefundWithoutASettlementAmountMakesTheWholeOrderWaitUntilItArrives(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(feeOfExample)
	f.paidPayment(t, "X-9", 333)
	f.fake.HoldRefundSettlement(true)
	r := f.acceptedRefund(t, "X-9", "a", 111)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, "X-9")
	f.settle(t)
	if len(f.movements(t, "X-9")) != 0 || f.blockedReason(t, "X-9") != "FACTS_PENDING" {
		t.Fatalf("移動=%v，原因=%q", shape(f.movements(t, "X-9")), f.blockedReason(t, "X-9"))
	}
	f.fake.HoldRefundSettlement(false)
	must(t, f.fake.ReleaseRefundSettlement(f.refundText(t, "external_refund_id", r)))
	f.syncRefund(t, context.Background(), r)
	f.settle(t)
	wantShape(t, f.movements(t, "X-9"), "TRANSFER:SUCCEEDED:601")
}

func TestARefundWithoutASettlementAmountAlsoStopsTheOtherOrdersOfThePayment(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(138)
	f.twoOrderPayment(t, "X-10", "X-10b")
	f.fake.HoldRefundSettlement(true)
	f.acceptedRefund(t, "X-10b", "b1", 111)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, "X-10")
	f.settle(t)
	if len(f.movements(t, "X-10")) != 0 || f.blockedReason(t, "X-10") != "FACTS_PENDING" {
		t.Fatalf("移動=%v，原因=%q", shape(f.movements(t, "X-10")), f.blockedReason(t, "X-10"))
	}
}

func TestTheTransferHappensRightAfterTheSettlementFactIsWrittenWithoutPolling(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(feeOfExample)
	f.fake.HoldSettlement(true)
	f.paidPayment(t, "X-11", 333)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, "X-11")
	f.settle(t)
	if len(f.movements(t, "X-11")) != 0 || f.blockedReason(t, "X-11") != "FACTS_PENDING" {
		t.Fatalf("入帳事實還沒有就轉了：%v，原因=%q", shape(f.movements(t, "X-11")), f.blockedReason(t, "X-11"))
	}
	f.fake.HoldSettlement(false)
	must(t, f.fake.ReleaseSettlement(f.externalOf(t, "X-11")))
	f.sync(t, f.idOf(t, "X-11"))
	if n := f.count(t, "SELECT count(*) FROM payment.settle_queue"); n != 1 {
		t.Fatalf("入帳事實寫入之後佇列裡有 %d 筆，預期 1", n)
	}
	must(t, f.module.RunSettle(context.Background()))
	for _, id := range f.jobIDs(t, kindMovementSend, "movement_id") {
		must(t, f.sendMovement(ids.From[ids.MovementID](id), false))
	}
	wantShape(t, f.movements(t, "X-11"), "TRANSFER:SUCCEEDED:936")
}

func TestAPaymentWithoutSettlementFactsIsReadAgainAfter24HoursAndTheAlertIsWrittenOnce(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(feeOfExample)
	f.fake.HoldSettlement(true)
	p := f.paidPayment(t, "X-12", 333)
	ctx := context.Background()
	wait, err := f.module.PaymentSettlementWait(ctx, p.ID)
	must(t, err)
	if wait != time.Minute {
		t.Fatalf("未滿 24 小時的重讀間隔=%v", wait)
	}
	f.now = f.now.Add(25 * time.Hour)
	for round := 0; round < 3; round++ {
		before := len(f.paymentIDs(t, kindChargeSync))
		_, synced, err := f.module.SweepPayments(ctx)
		must(t, err)
		if synced == 0 || len(f.paymentIDs(t, kindChargeSync)) == before {
			t.Fatalf("第 %d 輪：超過 24 小時之後沒有再排重讀", round)
		}
		f.sync(t, p.ID)
		wait, err = f.module.PaymentSettlementWait(ctx, p.ID)
		must(t, err)
		if wait != time.Hour {
			t.Fatalf("第 %d 輪：逾期之後的重讀間隔=%v", round, wait)
		}
		f.now = f.now.Add(2 * time.Hour)
	}
	if n := strings.Count(f.logs.String(), "payment.settlement_facts_overdue"); n != 1 {
		t.Fatalf("告警 %d 次，預期 1", n)
	}
	if f.text(t, "SELECT settlement_overdue_at::text FROM payment.payments WHERE id = $1", p.ID) == "" {
		t.Fatal("沒有記下逾期時間")
	}
	f.fake.HoldSettlement(false)
	must(t, f.fake.ReleaseSettlement(f.externalOf(t, "X-12")))
	f.sync(t, p.ID)
	if f.text(t, "SELECT settlement_currency FROM payment.payments WHERE id = $1", p.ID) != "USD" {
		t.Fatal("逾期之後讀到入帳事實沒有寫入")
	}
	wait, err = f.module.PaymentSettlementWait(ctx, p.ID)
	must(t, err)
	if wait != 0 {
		t.Fatalf("入帳事實有了之後仍要重讀：%v", wait)
	}
}

func TestARefundRefusedByTheProviderLetsTheOtherOrdersOfThePaymentContinue(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(138)
	f.twoOrderPayment(t, "X-14", "X-14b")
	r := f.createRefund(t, "X-14b", "b1", 111, false)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, "X-14")
	f.settle(t)
	if len(f.movements(t, "X-14")) != 0 || f.blockedReason(t, "X-14") != "FACTS_PENDING" {
		t.Fatalf("移動=%v，原因=%q", shape(f.movements(t, "X-14")), f.blockedReason(t, "X-14"))
	}
	f.fake.FailRefund(refused("declined"))
	must(t, f.runRefund(r.ID, false))
	if f.refundText(t, "status", r.ID) != "NEEDS_ACTION" {
		t.Fatalf("退款狀態=%s", f.refundText(t, "status", r.ID))
	}
	f.settle(t)
	wantShape(t, f.movements(t, "X-14"), "TRANSFER:SUCCEEDED:936")
}

func TestAnAmountBelowTheProviderMinimumFailsThePaymentWithItsOwnReason(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(0)
	f.fake.SetMinimumSettlement(2000)
	f.order("X-15", idfixture.Buyer(11), idfixture.Store(7), 333)
	_, err := f.pay(context.Background(), idfixture.Buyer(11), "X-15")
	var app *apperr.Error
	if !errors.As(err, &app) || app.Reason != apperr.ReasonPaymentAmountTooSmall || apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("err = %v", err)
	}
	if got := f.text(t, "SELECT failure_reason FROM payment.payments WHERE id = (SELECT payment_id FROM payment.payment_orders WHERE order_no = 'X-15')"); got != "amount_too_small" {
		t.Fatalf("失敗原因=%q", got)
	}
}

func (f *chargeFixture) scheduledOf(kind string) []time.Time {
	f.jobs.mu.Lock()
	defer f.jobs.mu.Unlock()
	var out []time.Time
	for i, a := range f.jobs.args {
		if a.Kind() == kind {
			out = append(out, f.jobs.opts[i].ScheduledAt)
		}
	}
	return out
}

func TestAWebhookSyncIsNotBlockedByTheScheduledSettlementReadAndWritesTheFactsAtOnce(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(feeOfExample)
	f.fake.HoldSettlement(true)
	p := f.paidPayment(t, "X-20", 333)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, "X-20")
	f.settle(t)
	f.now = f.now.Add(25 * time.Hour)
	f.clearJobs()
	ctx := context.Background()
	snooze, err := f.module.SyncPaymentJob(ctx, p.ID)
	must(t, err)
	if snooze != 0 {
		t.Fatalf("同步 job 自己被延後 %v，會佔住唯一鍵讓 webhook 排不進去", snooze)
	}
	reads := f.scheduledOf("payment.charge_settlement_read")
	if len(reads) != 1 || !reads[0].Equal(f.now.Add(time.Hour)) {
		t.Fatalf("重讀 job 的排程時間 %v，預期一筆在 %v", reads, f.now.Add(time.Hour))
	}
	f.fake.HoldSettlement(false)
	must(t, f.fake.ReleaseSettlement(f.externalOf(t, "X-20")))
	f.clearJobs()
	f.receive(t, "evt_charge_updated", f.externalOf(t, "X-20"))
	syncs := f.scheduledOf(kindChargeSync)
	if len(syncs) != 1 || !syncs[0].IsZero() {
		t.Fatalf("webhook 排的同步 job 要立刻執行：%v", syncs)
	}
	snooze, err = f.module.SyncPaymentJob(ctx, p.ID)
	must(t, err)
	if snooze != 0 || f.text(t, "SELECT settlement_currency FROM payment.payments WHERE id = $1", p.ID) != "USD" {
		t.Fatalf("webhook 之後入帳事實沒有立刻寫入，snooze=%v", snooze)
	}
	f.settle(t)
	wantShape(t, f.movements(t, "X-20"), "TRANSFER:SUCCEEDED:936")
}

func TestAnUnparseableSettlementFactStillLetsThePaymentSucceedAndIsLogged(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(feeOfExample)
	f.order("X-21", idfixture.Buyer(11), idfixture.Store(7), 333)
	p := f.create(t, idfixture.Buyer(11), "X-21")
	must(t, f.fake.Settle(f.externalOf(t, "X-21"), PaymentStateSucceeded, f.now))
	must(t, f.fake.CorruptSettlement(f.externalOf(t, "X-21"), errors.New("currency not in table")))
	f.sync(t, p.ID)
	if f.statusOf(t, "X-21") != PaymentSucceeded {
		t.Fatalf("付款狀態=%s", f.statusOf(t, "X-21"))
	}
	if f.text(t, "SELECT COALESCE(settlement_currency, '') FROM payment.payments WHERE id = $1", p.ID) != "" {
		t.Fatal("解析不了的入帳事實不該寫入")
	}
	if !strings.Contains(f.logs.String(), "payment.settlement_facts_unparseable") {
		t.Fatalf("沒有錯誤紀錄：%s", f.logs.String())
	}
}

func TestAFailedTransferWakesTheOtherOrdersOfThePaymentThatWereCappedBySourceCapacity(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(207)
	for _, no := range []string{"X-22a", "X-22b", "X-22c"} {
		f.order(no, idfixture.Buyer(11), idfixture.Store(7), 333)
	}
	p, err := f.pay(context.Background(), idfixture.Buyer(11), "X-22a", "X-22b", "X-22c")
	must(t, err)
	must(t, f.fake.Settle(f.externalOf(t, "X-22a"), PaymentStateSucceeded, f.now))
	f.sync(t, p.ID)
	f.fake.SetRefundRate("4.5")
	f.acceptedRefund(t, "X-22c", "c1", 333)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, "X-22a")
	f.release(t, "X-22b")
	must(t, f.module.RunSettle(context.Background()))
	jobIDs := f.jobIDs(t, kindMovementSend, "movement_id")
	if len(jobIDs) != 2 {
		t.Fatalf("預期兩筆轉帳在途，實際 %d", len(jobIDs))
	}
	if got := f.blockedReason(t, "X-22b"); got != "SOURCE_CAPACITY" {
		t.Fatalf("被額度壓低的訂單原因=%q", got)
	}
	f.clearJobs()
	f.fake.FailTransfer(refused("declined"))
	full, err := ids.Parse[ids.MovementID](f.text(t, "SELECT m.id::text FROM payment.movements m JOIN payment.payment_orders o ON o.id = m.payment_order_id WHERE o.order_no = 'X-22a'"))
	must(t, err)
	must(t, f.sendMovement(full, false))
	if n := f.count(t, "SELECT count(*) FROM payment.settle_queue q JOIN payment.payment_orders o ON o.id = q.payment_order_id WHERE o.order_no = 'X-22b'"); n != 1 {
		t.Fatalf("同一筆付款的另一張被額度壓低的訂單沒有被叫醒：佇列 %d 筆", n)
	}
}

func TestTheBlockedListOwesFromTheSettlementNetAndStaysEmptyWhileFactsAreIncomplete(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.capacityShort(t)
	ctx := context.Background()
	page, err := f.module.ListBlockedSettlements(ctx, BlockedSettlementFilter{Reason: "SOURCE_CAPACITY"}, nil, 20)
	must(t, err)
	var got *int64
	for _, s := range page.Settlements {
		if s.OrderNo == "X-7" {
			got = s.Outstanding
		}
	}
	want := f.count(t, "SELECT o.settlement_net - COALESCE((SELECT sum(r.settlement_amount) FROM payment.refund_deductions r WHERE r.payment_order_id = o.id AND r.status <> 'WAIVED'), 0) - 596 FROM payment.payment_orders o WHERE o.order_no = 'X-7'")
	if got == nil || *got != want {
		t.Fatalf("待補金額 %v，預期以入帳淨額算出 %d", got, want)
	}

	g := setupCharge(t)
	g.crossCurrency(feeOfExample)
	g.paidPayment(t, "X-23", 333)
	g.fake.HoldRefundSettlement(true)
	g.acceptedRefund(t, "X-23", "a", 111)
	g.enableAccount(t, idfixture.Store(7), "acct_7", true)
	g.release(t, "X-23")
	g.settle(t)
	g.now = g.now.Add(48 * time.Hour)
	page, err = g.module.ListBlockedSettlements(ctx, BlockedSettlementFilter{Reason: "FACTS_PENDING"}, nil, 20)
	must(t, err)
	if len(page.Settlements) != 1 || page.Settlements[0].Outstanding != nil {
		t.Fatalf("入帳事實不全時待補金額要留空：%+v", page.Settlements)
	}
}

func TestAPermanentlyRefusedTransferStaysStoppedWhenASiblingLowersTheCapacityBelowItsAmount(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(138)
	f.twoOrderPayment(t, "X-40", "X-40b")
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, "X-40")
	f.fake.FailTransfer(refused("account_closed"))
	f.settle(t)
	wantShape(t, f.movements(t, "X-40"), "TRANSFER:FAILED:936")
	if f.blockedReason(t, "X-40") != "PROVIDER_REFUSED" {
		t.Fatalf("原因=%q", f.blockedReason(t, "X-40"))
	}
	calls := f.fake.TransferCalls()
	f.fake.SetRefundRate("3.24024024")
	f.acceptedRefund(t, "X-40b", "b1", 333)
	f.settle(t)
	if got := f.fake.TransferCalls(); got != calls {
		t.Fatalf("額度被壓低之後又送了 %d 次轉帳，被永久拒絕的轉帳要等後台核准", got-calls)
	}
	wantShape(t, f.movements(t, "X-40"), "TRANSFER:FAILED:936")
	if f.blockedReason(t, "X-40") != "PROVIDER_REFUSED" {
		t.Fatalf("原因=%q", f.blockedReason(t, "X-40"))
	}
}

func TestARefundWithoutASettlementAmountIsReadAgainAfter24HoursAndTheAlertIsWrittenOnce(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(feeOfExample)
	f.paidPayment(t, "X-41", 333)
	f.fake.HoldRefundSettlement(true)
	r := f.acceptedRefund(t, "X-41", "a", 111)
	ctx := context.Background()
	wait, err := f.module.RefundSettlementWait(ctx, r)
	must(t, err)
	if wait != time.Minute {
		t.Fatalf("未滿 24 小時的重讀間隔=%v", wait)
	}
	if strings.Contains(f.logs.String(), "payment.refund_amount_overdue") {
		t.Fatal("未滿 24 小時就告警了")
	}
	f.now = f.now.Add(25 * time.Hour)
	for round := 0; round < 3; round++ {
		wait, err = f.module.RefundSettlementWait(ctx, r)
		must(t, err)
		if wait != time.Hour {
			t.Fatalf("第 %d 輪：逾期之後的重讀間隔=%v", round, wait)
		}
		f.now = f.now.Add(2 * time.Hour)
	}
	if n := strings.Count(f.logs.String(), "payment.refund_amount_overdue"); n != 1 {
		t.Fatalf("告警 %d 次，預期 1", n)
	}
	if f.refundText(t, "settlement_overdue_at::text", r) == "" {
		t.Fatal("沒有記下逾期時間")
	}
	f.fake.HoldRefundSettlement(false)
	must(t, f.fake.ReleaseRefundSettlement(f.refundText(t, "external_refund_id", r)))
	f.syncRefund(t, ctx, r)
	wait, err = f.module.RefundSettlementWait(ctx, r)
	must(t, err)
	if wait != 0 {
		t.Fatalf("入帳金額有了之後仍要重讀：%v", wait)
	}
}

func TestASameCurrencyRefundCarriesItsSettlementAmountFromCreationAndIsNeverReadOrAlerted(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "X-42", 333)
	f.fake.HoldRefundSettlement(true)
	r := f.acceptedRefund(t, "X-42", "a", 111)
	if got := f.refundText(t, "settlement_amount || ':' || exchange_rate::text", r); got != "111:1" {
		t.Fatalf("建立後的入帳事實=%q，預期 111:1", got)
	}
	f.now = f.now.Add(25 * time.Hour)
	wait, err := f.module.RefundSettlementWait(ctx, r)
	must(t, err)
	if wait != 0 {
		t.Fatalf("同幣別退款不該重讀：%v", wait)
	}
	if strings.Contains(f.logs.String(), "payment.refund_amount_overdue") || f.refundText(t, "COALESCE(settlement_overdue_at::text, '')", r) != "" {
		t.Fatal("同幣別退款不該告警")
	}
	if n := f.count(t, "SELECT count(*) FROM payment.refund_attempts WHERE settlement_amount IS NULL"); n != 0 {
		t.Fatalf("缺入帳金額的退款 %d 筆", n)
	}
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, "X-42")
	f.settle(t)
	wantShape(t, f.movements(t, "X-42"), "TRANSFER:SUCCEEDED:222")
	if f.blockedReason(t, "X-42") != "" {
		t.Fatalf("原因 %q", f.blockedReason(t, "X-42"))
	}
}

func TestAnUnparseableSettlementFactIsWarnedOnEverySyncAndErroredOnceAfter24Hours(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.crossCurrency(feeOfExample)
	f.order("X-43", idfixture.Buyer(11), idfixture.Store(7), 333)
	p := f.create(t, idfixture.Buyer(11), "X-43")
	must(t, f.fake.Settle(f.externalOf(t, "X-43"), PaymentStateSucceeded, f.now))
	must(t, f.fake.CorruptSettlement(f.externalOf(t, "X-43"), errors.New("currency not in table")))
	for range 3 {
		f.sync(t, p.ID)
		_, err := f.module.PaymentSettlementWait(ctx, p.ID)
		must(t, err)
	}
	if n := strings.Count(f.logs.String(), "level=ERROR"); n != 0 {
		t.Fatalf("未滿 24 小時有 %d 條 ERROR：%s", n, f.logs.String())
	}
	if n := strings.Count(f.logs.String(), "payment.settlement_facts_unparseable"); n != 3 {
		t.Fatalf("WARN 次數 %d，預期每次同步一條共 3 條", n)
	}
	f.now = f.now.Add(25 * time.Hour)
	for range 3 {
		f.sync(t, p.ID)
		_, err := f.module.PaymentSettlementWait(ctx, p.ID)
		must(t, err)
		f.now = f.now.Add(2 * time.Hour)
	}
	if n := strings.Count(f.logs.String(), "level=ERROR"); n != 1 || !strings.Contains(f.logs.String(), "payment.settlement_facts_overdue") {
		t.Fatalf("滿 24 小時後 ERROR %d 條，預期恰好 1 條逾期告警：%s", n, f.logs.String())
	}
}

func TestARefundSettlementInTheWrongCurrencyIsWarnedOnEverySyncAndErroredOnceAfter24Hours(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.crossCurrency(feeOfExample)
	f.paidPayment(t, "X-44", 333)
	f.fake.SetRefundSettlementCurrency("EUR")
	r := f.acceptedRefund(t, "X-44", "a", 111)
	const warning = "payment.refund_currency_mismatch"
	before := strings.Count(f.logs.String(), warning)
	if before == 0 {
		t.Fatal("建立退款時應該已經讀過一次並警告")
	}
	for range 3 {
		f.syncRefund(t, ctx, r)
		_, err := f.module.RefundSettlementWait(ctx, r)
		must(t, err)
	}
	if n := strings.Count(f.logs.String(), warning); n != before+3 {
		t.Fatalf("WARN %d 條，預期 %d", n, before+3)
	}
	if n := strings.Count(f.logs.String(), "level=ERROR"); n != 0 {
		t.Fatalf("未滿 24 小時有 %d 條 ERROR：%s", n, f.logs.String())
	}
	f.now = f.now.Add(25 * time.Hour)
	for range 3 {
		f.syncRefund(t, ctx, r)
		_, err := f.module.RefundSettlementWait(ctx, r)
		must(t, err)
		f.now = f.now.Add(2 * time.Hour)
	}
	if n := strings.Count(f.logs.String(), "level=ERROR"); n != 1 || !strings.Contains(f.logs.String(), "payment.refund_amount_overdue") {
		t.Fatalf("滿 24 小時後 ERROR %d 條，預期恰好 1 條逾期告警：%s", n, f.logs.String())
	}
}
