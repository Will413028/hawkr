//go:build integration

package payment_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *chargeFixture) ledger(t *testing.T, orderNo string) []string {
	t.Helper()
	ctx := context.Background()
	rows, err := f.db.Conn(ctx).Query(ctx, `SELECT e.source_kind || ':' || e.entry_kind || ':' || e.net FROM payment.earnings_entries e
JOIN payment.payment_orders o ON o.id = e.payment_order_id WHERE o.order_no = $1 ORDER BY e.source_kind, e.source_id, e.seq`, orderNo)
	must(t, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		must(t, rows.Scan(&s))
		out = append(out, s)
	}
	must(t, rows.Err())
	return out
}

func (f *chargeFixture) wantLedger(t *testing.T, orderNo string, want ...string) {
	t.Helper()
	if got := f.ledger(t, orderNo); !slices.Equal(got, want) {
		t.Fatalf("%s 的明細=%v，預期 %v", orderNo, got, want)
	}
}

func (f *chargeFixture) ledgerAgrees(t *testing.T) {
	t.Helper()
	n, err := f.module.CheckEarnings(context.Background())
	must(t, err)
	if n != 0 {
		t.Fatalf("有 %d 張訂單的明細合計與已確定應得不一致：%s", n, f.logs.String())
	}
}

func (f *chargeFixture) balances(t *testing.T, storeID ids.StoreID) model.StoreBalances {
	t.Helper()
	got, err := f.module.StoreBalances(context.Background(), storeID)
	must(t, err)
	return got
}

func (f *chargeFixture) wantBalances(t *testing.T, storeID ids.StoreID, unknown int64, want ...model.CurrencyBalance) {
	t.Helper()
	got := f.balances(t, storeID)
	if got.UnknownOrders != unknown || !slices.EqualFunc(got.Currencies, want, sameBalance) {
		t.Fatalf("店家 %s 的餘額=%+v，預期 %+v、金額未知 %d 筆", storeID, got, want, unknown)
	}
}

func sameBalance(got, want model.CurrencyBalance) bool {
	return got.Currency == want.Currency && got.Processing == want.Processing && got.Pending == want.Pending &&
		got.Held == want.Held && got.OwedBack == want.OwedBack && slices.Equal(got.PendingBy, want.PendingBy)
}

func (f *chargeFixture) balancesAddUp(t *testing.T, storeID ids.StoreID) {
	t.Helper()
	got := f.balances(t, storeID)
	if got.UnknownOrders != 0 {
		return
	}
	var sum int64
	for _, b := range got.Currencies {
		if b.Processing < 0 || b.Pending < 0 || b.Held < 0 || b.OwedBack < 0 {
			t.Fatalf("店家 %s 有負的餘額：%+v", storeID, b)
		}
		sum += b.Processing + b.Pending + b.Held - b.OwedBack
		var parts int64
		for _, part := range b.PendingBy {
			parts += part.Amount
		}
		if parts != b.Pending {
			t.Fatalf("店家 %s 的待轉入原因合計 %d，待轉入 %d", storeID, parts, b.Pending)
		}
	}
	recorded := f.count(t, "SELECT COALESCE(SUM(net), 0)::bigint FROM payment.earnings_entries WHERE store_id = $1", storeID)
	moved := f.count(t, `SELECT COALESCE(SUM(CASE m.kind WHEN 'TRANSFER' THEN m.amount ELSE -m.amount END), 0)::bigint FROM payment.movements m
JOIN payment.payment_orders o ON o.id = m.payment_order_id WHERE o.store_id = $1 AND m.status = 'SUCCEEDED'`, storeID)
	if sum != recorded-moved {
		t.Fatalf("店家 %s 的餘額合計 %d，明細 %d 減已轉入 %d：%+v", storeID, sum, recorded, moved, got)
	}
}

func TestAnUnreleasedOrderIsRecordedAsSoonAsItsAmountIsKnown(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.paidPayment(t, "L-1", 100)

	f.wantLedger(t, "L-1", "CAPTURE:ORIGINAL:97")
	f.wantBalances(t, idfixture.Store(7), 0, model.CurrencyBalance{Currency: "TWD", Processing: 97})
	f.ledgerAgrees(t)
}

func TestARefundThatFailsIsResentAndSucceedsNeverMovesTheRecordedAmountBackAndForth(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	ctx := context.Background()
	f.paidPayment(t, "L-2", 100)
	r := f.acceptedRefund(t, "L-2", "a", 40)
	f.finishRefund(t, r, ChargeRefundFailed, "declined")
	must(t, f.module.RetryRefund(ctx, f.admin(), r, false, "重退"))
	f.wantLedger(t, "L-2", "CAPTURE:ORIGINAL:97", "REFUND:ORIGINAL:-40")
	f.ledgerAgrees(t)
	f.fake.NextRefundState(ChargeRefundSucceeded)
	must(t, f.runRefund(r, false))

	f.wantLedger(t, "L-2", "CAPTURE:ORIGINAL:97", "REFUND:ORIGINAL:-40")
	f.ledgerAgrees(t)
}

func TestAnEstimatedRefundIsCorrectedByOneAdjustmentRow(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.crossCurrency(feeOfExample)
	f.paidPayment(t, "L-3", 333)
	f.fake.FailRefund(fmt.Errorf("%w：拒絕", ErrChargePermanent))
	r := f.createRefund(t, "L-3", "a", 111, false)
	_ = f.runRefund(r.ID, false)
	f.wantLedger(t, "L-3", "CAPTURE:ORIGINAL:936", "REFUND:ORIGINAL:-335")
	f.fake.SetRefundRate(rateGrossAlt)
	must(t, f.module.RetryRefund(ctx, f.admin(), r.ID, false, "重退"))
	f.wantLedger(t, "L-3", "CAPTURE:ORIGINAL:936", "REFUND:ORIGINAL:-335")
	f.ledgerAgrees(t)
	f.fake.NextRefundState(ChargeRefundSucceeded)
	must(t, f.runRefund(r.ID, false))

	f.wantLedger(t, "L-3", "CAPTURE:ORIGINAL:936", "REFUND:ORIGINAL:-335", "REFUND:ADJUSTMENT:-1")
	f.ledgerAgrees(t)
}

func TestAFullRefundLeavesThePlatformBearingTheFee(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.paidPayment(t, "L-4", 100)
	f.acceptedRefund(t, "L-4", "a", 100)

	f.wantLedger(t, "L-4", "CAPTURE:ORIGINAL:97", "PLATFORM:ORIGINAL:3", "REFUND:ORIGINAL:-100")
	f.wantBalances(t, idfixture.Store(7), 0, model.CurrencyBalance{Currency: "TWD"})
	f.ledgerAgrees(t)
}

func TestAnOpenDisputeIsHeldAndOnlyALostOneIsRecorded(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.paidPayment(t, "L-5", 100)
	id := f.disputeOf(t, "L-5", ChargeDisputeNeedsResponse, 30, 30)
	f.wantLedger(t, "L-5", "CAPTURE:ORIGINAL:97")
	f.wantBalances(t, idfixture.Store(7), 0, model.CurrencyBalance{Currency: "TWD", Processing: 67, Held: 30})
	f.ledgerAgrees(t)

	f.ruled(t, id, ChargeDisputeLost)
	f.wantLedger(t, "L-5", "CAPTURE:ORIGINAL:97", "DISPUTE:ORIGINAL:-30")
	f.wantBalances(t, idfixture.Store(7), 0, model.CurrencyBalance{Currency: "TWD", Processing: 67})
	f.ledgerAgrees(t)

	f.ruled(t, id, ChargeDisputeWon)
	f.wantLedger(t, "L-5", "CAPTURE:ORIGINAL:97", "DISPUTE:ORIGINAL:-30", "DISPUTE:REVERSAL:30")
	f.ledgerAgrees(t)
}

func TestOnePaymentOfTwoOrdersIsRecordedPerOrderInTheSettlementCurrency(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(feeOfExample)
	f.twoOrderPayment(t, "L-6a", "L-6b")
	f.wantLedger(t, "L-6a", "CAPTURE:ORIGINAL:971")
	f.wantLedger(t, "L-6b", "CAPTURE:ORIGINAL:970")
	f.fake.SetRefundRate(rateGross)
	f.acceptedRefund(t, "L-6a", "a", 111)
	f.acceptedRefund(t, "L-6b", "b", 333)

	f.wantLedger(t, "L-6a", "CAPTURE:ORIGINAL:971", "REFUND:ORIGINAL:-335")
	f.wantLedger(t, "L-6b", "CAPTURE:ORIGINAL:970", "PLATFORM:ORIGINAL:35", "REFUND:ORIGINAL:-1005")
	f.wantBalances(t, idfixture.Store(7), 0, model.CurrencyBalance{Currency: "USD", Processing: 636})
	f.ledgerAgrees(t)
}

func TestMoneyOwedBackAfterATransferIsShownAsOwed(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.ready(t, "L-7", 100)
	f.settle(t)
	f.wantBalances(t, idfixture.Store(7), 0, model.CurrencyBalance{Currency: "TWD"})
	f.fake.FailReversal(refused("account_closed"))
	f.acceptedRefund(t, "L-7", "a", 30)
	f.settle(t)

	f.wantBalances(t, idfixture.Store(7), 0, model.CurrencyBalance{Currency: "TWD", OwedBack: 30})
	f.balancesAddUp(t, idfixture.Store(7))
}

func TestAnOrderWhoseAmountIsUnknownIsOnlyCounted(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(feeOfExample)
	f.fake.HoldSettlement(true)
	f.paidPayment(t, "L-8", 333)

	f.wantLedger(t, "L-8")
	f.wantBalances(t, idfixture.Store(7), 1)
	f.ledgerAgrees(t)
}

func TestConcurrentReadsOfOneRefundRecordItOnce(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(feeOfExample)
	f.paidPayment(t, "L-9", 333)
	f.fake.SetRefundRate(rateGross)
	f.fake.HoldRefundSettlement(true)
	r := f.acceptedRefund(t, "L-9", "a", 111)
	f.wantLedger(t, "L-9", "CAPTURE:ORIGINAL:936")
	f.fake.HoldRefundSettlement(false)
	must(t, f.fake.ReleaseRefundSettlement(f.refundText(t, "external_refund_id", r)))

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := f.module.SyncPaymentRefund(context.Background(), r); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	f.wantLedger(t, "L-9", "CAPTURE:ORIGINAL:936", "REFUND:ORIGINAL:-335")
	f.ledgerAgrees(t)
}

func TestARerunOfTheTransactionThatRecordsAnEntryDoesNotRecordItTwice(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "L-10", 100)
	r := f.createRefund(t, "L-10", "k", 40, false)
	testdb.BetweenAttempts(t, f.db, "payment.earnings_entries", "40001", func() {})

	f.fake.NextRefundState(ChargeRefundSucceeded)
	must(t, f.runRefund(r.ID, false))

	f.wantLedger(t, "L-10", "CAPTURE:ORIGINAL:100", "REFUND:ORIGINAL:-40")
}

func TestAnUnknownRefundResultLocksThePaymentRowFirst(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "L-11", 100)
	r := f.createRefund(t, "L-11", "k", 100, false)
	f.fake.FailRefundAfterCreate(errors.New("回應逾時"))
	_ = f.runRefund(r.ID, false)
	must(t, f.fake.SetRefundAmount(f.fake.RefundIDs()[0], 1))
	holder, err := f.db.Pool().Begin(ctx)
	must(t, err)
	t.Cleanup(func() { _ = holder.Rollback(ctx) })
	_, err = holder.Exec(ctx, "SELECT id FROM payment.payments FOR UPDATE")
	must(t, err)

	done := make(chan error, 1)
	go func() { done <- f.runRefund(r.ID, false) }()
	deadline := time.After(30 * time.Second)
	for blocked := false; !blocked; {
		select {
		case err := <-done:
			t.Fatalf("付款列被鎖住時結果不明的退款就寫完了：%v", err)
		case <-deadline:
			t.Fatal("沒有等在付款列的鎖上")
		case <-time.After(10 * time.Millisecond):
			blocked = f.count(t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%FOR UPDATE%'") > 0
		}
	}
	must(t, holder.Rollback(ctx))
	must(t, <-done)

	if got := f.refundText(t, "status", r.ID); got != "ANOMALY" {
		t.Fatalf("狀態=%s", got)
	}
	f.wantLedger(t, "L-11", "CAPTURE:ORIGINAL:100")
	f.ledgerAgrees(t)
}

func TestTheDailyCheckKeepsTheAmountRecordedBeforeARefundBecameUnknown(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.paidPayment(t, "L-20", 100)
	r := f.acceptedRefund(t, "L-20", "a", 40)
	must(t, f.fake.SetRefundAmount(f.refundText(t, "external_refund_id", r), 1))
	f.syncRefund(t, context.Background(), r)

	if got := f.refundText(t, "status", r); got != "ANOMALY" {
		t.Fatalf("狀態=%s", got)
	}
	f.wantLedger(t, "L-20", "CAPTURE:ORIGINAL:97", "REFUND:ORIGINAL:-40")
	f.ledgerAgrees(t)
}

func TestEarningsEntriesCannotBeChangedOrDeleted(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "L-12", 100)

	for _, sql := range []string{"UPDATE payment.earnings_entries SET net = net", "DELETE FROM payment.earnings_entries"} {
		if _, err := f.db.Conn(ctx).Exec(ctx, sql); err == nil {
			t.Fatalf("%s 沒有被擋下", sql)
		}
	}
	f.wantLedger(t, "L-12", "CAPTURE:ORIGINAL:100")
}

func TestTheDailyCheckReportsAnOrderWhoseEntriesDoNotAddUp(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "L-13", 100)
	f.ledgerAgrees(t)
	f.exec(t, `INSERT INTO payment.earnings_entries (id, payment_order_id, store_id, source_kind, source_id, seq, entry_kind, currency, gross, fee, net, occurred_at, created_at)
SELECT $1, payment_order_id, store_id, source_kind, source_id, 2, 'ADJUSTMENT', currency, 1, 0, 1, occurred_at, created_at FROM payment.earnings_entries`, uuid.NewV7())

	n, err := f.module.CheckEarnings(context.Background())
	must(t, err)
	if n != 1 {
		t.Fatalf("核對回報 %d 張，預期 1", n)
	}
}

func (f *chargeFixture) addSourceEntry(t *testing.T, orderNo, kind string, seq int, net int64) {
	t.Helper()
	source := map[string]string{
		"REFUND":  "(SELECT r.id FROM payment.refunds r WHERE r.payment_order_id = o.id)",
		"DISPUTE": "(SELECT d.id FROM payment.disputes d WHERE d.payment_id = o.payment_id)",
	}[kind]
	f.exec(t, `INSERT INTO payment.earnings_entries (id, payment_order_id, store_id, source_kind, source_id, seq, entry_kind, currency, gross, fee, net, occurred_at, created_at)
SELECT $1, o.id, o.store_id, $3::text, `+source+`, $4::int, CASE WHEN $4::int = 1 THEN 'ORIGINAL' ELSE 'ADJUSTMENT' END, 'TWD', $5::bigint, 0, $5::bigint, now(), now() FROM payment.payment_orders o WHERE o.order_no = $2`, uuid.NewV7(), orderNo, kind, seq, net)
}

func TestTheDailyCheckRejectsAWithholdingRecordedForARefundThatWasNeverSent(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "L-17", 100)
	f.createRefund(t, "L-17", "a", 40, false)
	f.wantLedger(t, "L-17", "CAPTURE:ORIGINAL:100")
	f.checkEarnings(t, 0)

	f.addSourceEntry(t, "L-17", "REFUND", 1, -40)
	f.checkEarnings(t, 1)
}

func TestTheDailyCheckRejectsAnAmountThatNoSentAttemptOfAnUnsettledRefundHad(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.paidPayment(t, "L-18", 100)
	r := f.acceptedRefund(t, "L-18", "a", 40)
	f.finishRefund(t, r, ChargeRefundFailed, "declined")
	must(t, f.module.RetryRefund(context.Background(), f.admin(), r, false, "重退"))
	f.checkEarnings(t, 0)

	f.addSourceEntry(t, "L-18", "REFUND", 2, -1)
	f.checkEarnings(t, 1)
}

func TestTheDailyCheckRejectsAnyAmountOfADisputeThatNeverClosed(t *testing.T) {
	t.Parallel()
	for name, net := range map[string]int64{"part of the deduction": -1, "the whole deduction": -30} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setupRecovery(t)
			f.paidPayment(t, "L-19", 100)
			f.disputeOf(t, "L-19", ChargeDisputeNeedsResponse, 30, 30)
			f.checkEarnings(t, 0)

			f.addSourceEntry(t, "L-19", "DISPUTE", 1, net)
			f.checkEarnings(t, 1)
		})
	}
}

func TestADisputeReopenedAfterAPartialRecoveryIsNotAMismatch(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.sold(t, "L-24")
	r := f.refusedRefund(t, "L-24", "k", 20)
	id := f.disputeOf(t, "L-24", ChargeDisputeLost, 30, 30)
	must(t, f.module.RecordDisputeRecovery(context.Background(), f.admin(), r, id))
	f.checkEarnings(t, 0)
	if got := f.deductions(t, id)["L-24"]; got != 10 {
		t.Fatalf("登記追回後的扣項=%d，預期 10", got)
	}

	f.now = f.now.Add(time.Hour)
	f.ruled(t, id, ChargeDisputeAppealNeedsResponse)
	if got := f.deductions(t, id)["L-24"]; got != 30 {
		t.Fatalf("重開後的扣項=%d，預期 30", got)
	}
	f.checkEarnings(t, 0)

	f.now = f.now.Add(time.Hour)
	f.ruled(t, id, ChargeDisputeLost)
	f.checkEarnings(t, 0)
}

func TestAReleasedOrderWaitingForItsAccountIsPendingUntilPaidOffPlatform(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "L-14", 100)
	f.release(t, "L-14")
	f.settle(t)

	f.wantBalances(t, idfixture.Store(7), 0, model.CurrencyBalance{Currency: "TWD", Pending: 100, PendingBy: []model.HoldAmount{{Reason: model.HoldPayoutAccountInactive, Amount: 100}}})
	f.wantLedger(t, "L-14", "CAPTURE:ORIGINAL:100")
}

func (f *chargeFixture) addEntry(t *testing.T, orderNo string, seq int, net int64) {
	t.Helper()
	f.exec(t, `INSERT INTO payment.earnings_entries (id, payment_order_id, store_id, source_kind, source_id, seq, entry_kind, currency, gross, fee, net, occurred_at, created_at)
SELECT $1, o.id, o.store_id, 'PLATFORM', o.id, $3::int, CASE WHEN $3::int = 1 THEN 'ORIGINAL' ELSE 'ADJUSTMENT' END, 'TWD', $4::bigint, 0, $4::bigint, now(), now() FROM payment.payment_orders o WHERE o.order_no = $2`, uuid.NewV7(), orderNo, seq, net)
}

func (f *chargeFixture) mismatches(t *testing.T) []string {
	t.Helper()
	ctx := context.Background()
	rows, err := f.db.Conn(ctx).Query(ctx, `SELECT o.order_no || ':' || m.recorded || ':' || m.expected || ':' || extract(epoch FROM m.found_at)::bigint
FROM payment.earnings_mismatches m JOIN payment.payment_orders o ON o.id = m.payment_order_id ORDER BY o.order_no`)
	must(t, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		must(t, rows.Scan(&s))
		out = append(out, s)
	}
	must(t, rows.Err())
	return out
}

func (f *chargeFixture) checkEarnings(t *testing.T, want int) {
	t.Helper()
	n, err := f.module.CheckEarnings(context.Background())
	must(t, err)
	if n != want {
		t.Fatalf("核對回報 %d 張，預期 %d", n, want)
	}
}

func TestAnEarningsMismatchIsKeptOnceAndClosedWhenTheEntriesAgreeAgain(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "L-15", 100)
	f.checkEarnings(t, 0)
	f.addEntry(t, "L-15", 1, 1)

	f.checkEarnings(t, 1)
	found := f.now.Unix()
	want := []string{fmt.Sprintf("L-15:101:100:%d", found)}
	if got := f.mismatches(t); !slices.Equal(got, want) {
		t.Fatalf("不一致=%v，預期 %v", got, want)
	}
	if n := f.count(t, `SELECT count(*) FROM payment.pub_review_items(now()) r JOIN payment.payment_orders o ON o.id::text = r.item_id
WHERE r.kind = 'PAYMENT_EARNINGS_MISMATCH' AND r.order_no = 'L-15' AND r.due_at = r.start_at + INTERVAL '24 hours'`); n != 1 {
		t.Fatalf("待辦 %d 件，預期 1", n)
	}

	f.now = f.now.Add(24 * time.Hour)
	f.addEntry(t, "L-15", 2, 1)
	f.checkEarnings(t, 1)
	want = []string{fmt.Sprintf("L-15:102:100:%d", found)}
	if got := f.mismatches(t); !slices.Equal(got, want) {
		t.Fatalf("重跑後不一致=%v，預期 %v（不重複、發現時間不變）", got, want)
	}

	f.addEntry(t, "L-15", 3, -2)
	f.checkEarnings(t, 0)
	if got := f.mismatches(t); len(got) != 0 {
		t.Fatalf("一致後仍列著：%v", got)
	}
}

func TestMoreMismatchesThanOneReportAreAllKept(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "L-16", 100)
	f.exec(t, `INSERT INTO payment.payment_orders
SELECT (jsonb_populate_record(NULL::payment.payment_orders, to_jsonb(o) || jsonb_build_object('id', gen_random_uuid(), 'order_no', 'M-' || g))).*
FROM payment.payment_orders o CROSS JOIN generate_series(1, 101) g WHERE o.order_no = 'L-16'`)

	f.checkEarnings(t, 101)
	f.checkEarnings(t, 101)
	if got := f.mismatches(t); len(got) != 101 {
		t.Fatalf("存了 %d 張，預期 101", len(got))
	}
}
