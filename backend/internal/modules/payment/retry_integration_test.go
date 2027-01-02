//go:build integration

package payment_test

import (
	"context"
	"strings"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/charge"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type hookedCharge struct {
	*paymenttest.ChargeFake
	afterCreate   func()
	afterTransfer func(externalID string)
}

func (h *hookedCharge) CreatePayment(ctx context.Context, in charge.CreateInput) (charge.Snapshot, error) {
	snap, err := h.ChargeFake.CreatePayment(ctx, in)
	if h.afterCreate != nil {
		h.afterCreate()
	}
	return snap, err
}

func (h *hookedCharge) CreateTransfer(ctx context.Context, in charge.TransferInput) (charge.TransferSnapshot, error) {
	snap, err := h.ChargeFake.CreateTransfer(ctx, in)
	if h.afterTransfer != nil {
		h.afterTransfer(snap.ExternalID)
	}
	return snap, err
}

func setupHookedCharge(t *testing.T) (*chargeFixture, *hookedCharge) {
	t.Helper()
	h := &hookedCharge{}
	f := setupChargeWith(t, func(fake *paymenttest.ChargeFake) ChargePort {
		h.ChargeFake = fake
		return h
	})
	return f, h
}

func (f *chargeFixture) readyMovement(t *testing.T, orderNo string) movementRow {
	t.Helper()
	f.ready(t, orderNo, 1000)
	must(t, f.module.RunSettle(context.Background()))
	mv := f.movements(t, orderNo)
	if len(mv) != 1 || mv[0].Status != "CALLING" {
		t.Fatalf("移動：%+v", mv)
	}
	return mv[0]
}

func TestAMovementClaimedByTheFailedAttemptOnlyIsNotSentToTheProvider(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	mv := f.readyMovement(t, "RR-1")
	calls := f.fake.TransferCalls()
	testdb.BetweenAttempts(t, f.db, "payment.movements", "40001", func() {
		f.exec(t, "UPDATE payment.movements SET status = 'FAILED', failure_reason = 'NOT_FOUND' WHERE id = $1", mv.ID)
	})

	must(t, f.sendMovement(mv.ID, false))

	if n := f.fake.TransferCalls(); n != calls {
		t.Fatalf("認領沒有成立卻呼叫了金流商 %d 次", n-calls)
	}
}

func TestAMovementThatTurnsOutAlreadySucceededOnRerunIsNotReportedAsLate(t *testing.T) {
	t.Parallel()
	f, h := setupHookedCharge(t)
	mv := f.readyMovement(t, "RR-2")
	h.afterTransfer = func(external string) {
		f.exec(t, "UPDATE payment.movements SET status = 'FAILED', failure_reason = 'NOT_FOUND' WHERE id = $1", mv.ID)
		testdb.BetweenAttempts(t, f.db, "payment.movements", "40001", func() {
			f.exec(t, "UPDATE payment.movements SET status = 'SUCCEEDED', failure_reason = NULL, external_id = $2 WHERE id = $1", mv.ID, external)
		})
	}

	must(t, f.sendMovement(mv.ID, false))

	if strings.Contains(f.logs.String(), "payment.movement_executed_after_failure") {
		t.Fatalf("回滾那次的遲到成功被記下：%s", f.logs.String())
	}
}

func TestARefundClaimedByTheFailedAttemptOnlyIsNotSentToTheProvider(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RR-3", 100)
	r := f.createRefund(t, "RR-3", "k", 100, false)
	calls := f.fake.RefundCalls()
	testdb.BetweenAttempts(t, f.db, "payment.refund_attempts", "40001", func() {
		f.exec(t, "UPDATE payment.refunds SET status = 'ANOMALY' WHERE id = $1", r.ID)
	})

	must(t, f.runRefund(r.ID, false))

	if n := f.fake.RefundCalls(); n != calls {
		t.Fatalf("認領沒有成立卻呼叫了金流商 %d 次", n-calls)
	}
}

func TestARefundFoundAlreadyFailedOnRerunIsNotReportedAsReversedByThisRead(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "RR-4", 100)
	r := f.createRefund(t, "RR-4", "k", 100, false)
	must(t, f.runRefund(r.ID, false))
	if got := f.refundText(t, "status", r.ID); got != "SUCCEEDED" {
		t.Fatalf("前置的退款狀態=%s", got)
	}
	must(t, f.fake.SetRefundState(f.refundText(t, "external_refund_id", r.ID), ChargeRefundFailed, "declined"))
	testdb.BetweenAttempts(t, f.db, "payment.refunds", "40001", func() {
		f.exec(t, "UPDATE payment.refund_attempts SET state = 'FAILED', failure_reason = 'x' WHERE refund_id = $1", r.ID)
		f.exec(t, "UPDATE payment.refunds SET status = 'NEEDS_ACTION' WHERE id = $1", r.ID)
	})

	f.syncRefund(t, context.Background(), r.ID)

	if strings.Contains(f.logs.String(), "payment.refund_failed_after_success") {
		t.Fatalf("回滾那次的改記失敗被記下：%s", f.logs.String())
	}
}

func TestClosingAnOrderPaymentReportsNothingQueuedWhenTheRerunFindsItPaid(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("RR-5", idfixture.Buyer(11), idfixture.Store(7), 100)
	p := f.create(t, idfixture.Buyer(11), "RR-5")
	f.exec(t, "CREATE TABLE public.enqueue_probe (n int)")
	f.jobs.onTx = func(ctx context.Context) {
		if _, err := f.db.Conn(ctx).Exec(ctx, "INSERT INTO public.enqueue_probe VALUES (1)"); err != nil {
			t.Error(err)
		}
	}
	testdb.BetweenAttempts(t, f.db, "public.enqueue_probe", "40001", func() {
		must(t, f.fake.Settle(f.externalOf(t, "RR-5"), PaymentStateSucceeded, f.now))
		f.sync(t, p.ID)
	})

	queued, err := f.module.CloseOrderPayment(context.Background(), "RR-5")

	if err != nil || queued {
		t.Fatalf("CloseOrderPayment = %v, %v；付款已入帳，沒有排入任何關閉", queued, err)
	}
}

func TestAPaymentSnapshotNotWrittenOnRerunReturnsNoClientSecret(t *testing.T) {
	t.Parallel()
	f, h := setupHookedCharge(t)
	f.order("RR-6", idfixture.Buyer(11), idfixture.Store(7), 100)
	h.afterCreate = func() {
		testdb.BetweenAttempts(t, f.db, "payment.payments", "40001", func() {
			f.exec(t, "UPDATE payment.payment_attempts SET fetched_at = now() + interval '100 years'")
		})
	}

	p := f.create(t, idfixture.Buyer(11), "RR-6")

	if p.ClientSecret != "" || f.statusOf(t, "RR-6") != PaymentStatus("CREATING") {
		t.Fatalf("client secret=%q，狀態=%s", p.ClientSecret, f.statusOf(t, "RR-6"))
	}
}

func TestAnOverdueSettlementMarkedByAnotherRunIsNotAlertedAgain(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(feeOfExample)
	f.fake.HoldSettlement(true)
	p := f.paidPayment(t, "RR-7", 333)
	f.now = f.now.Add(25 * time.Hour)
	testdb.BetweenAttempts(t, f.db, "payment.payments", "40001", func() {
		f.exec(t, "UPDATE payment.payments SET settlement_overdue_at = $2 WHERE id = $1", p.ID, f.now)
	})

	wait, err := f.module.PaymentSettlementWait(context.Background(), p.ID)

	must(t, err)
	if wait != time.Hour || strings.Contains(f.logs.String(), "payment.settlement_facts_overdue") {
		t.Fatalf("wait=%v log=%s", wait, f.logs.String())
	}
}

func TestAnOverdueRefundSettlementMarkedByAnotherRunIsNotAlertedAgain(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(feeOfExample)
	f.paidPayment(t, "RR-8", 333)
	f.fake.HoldRefundSettlement(true)
	id := f.acceptedRefund(t, "RR-8", "k", 111)
	f.now = f.now.Add(25 * time.Hour)
	testdb.BetweenAttempts(t, f.db, "payment.refund_attempts", "40001", func() {
		f.exec(t, "UPDATE payment.refund_attempts SET settlement_overdue_at = $2 WHERE refund_id = $1", id, f.now)
	})

	wait, err := f.module.RefundSettlementWait(context.Background(), id)

	must(t, err)
	if wait != time.Hour || strings.Contains(f.logs.String(), "payment.refund_amount_overdue") {
		t.Fatalf("wait=%v log=%s", wait, f.logs.String())
	}
}

func TestAnAccountCreationClaimedByTheFailedAttemptOnlyDoesNotCallTheProvider(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.newStore(t)
	testdb.BetweenAttempts(t, f.db, "payment.accounts", "40001", func() {
		f.purgePending(t, s)
	})

	must(t, f.module.EnsureAccount(context.Background(), s, false))

	if keys := f.fake.AcquireKeys(); len(keys) != 0 {
		t.Fatalf("認領沒有成立卻向金流商建立帳戶：%v", keys)
	}
}

func TestAnExternalAccountNotStoredOnRerunIsNotConfigured(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.newStore(t)
	f.fake.OnAcquire = func() {
		testdb.BetweenAttempts(t, f.db, "payment.accounts", "40001", func() {
			f.purgePending(t, s)
		})
	}

	must(t, f.module.EnsureAccount(context.Background(), s, false))

	if emails := f.fake.ConfigureEmails(); len(emails) != 0 {
		t.Fatalf("沒有寫入外部帳戶卻繼續設定：%v", emails)
	}
}

func (f *fixture) purgePending(t *testing.T, storeID ids.StoreID) {
	t.Helper()
	ctx := context.Background()
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE payment.accounts SET purge_pending_at = $2 WHERE store_id = $1", storeID, f.now)
	must(t, err)
}

func TestAnAccountSyncDoesNotAskForAnotherRoundWhenTheRerunSkipsTheRow(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.newStore(t)
	external := f.ensure(t, s)
	f.fake.Set(external, enabledSnapshot)
	f.receive(t, "evt_early", external)
	f.fake.OnFetch = func() {
		f.now = f.now.Add(time.Second)
		f.receive(t, "evt_late", external)
		testdb.BetweenAttempts(t, f.db, "payment.accounts", "40001", func() {
			ctx := context.Background()
			_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE payment.accounts SET external_account_id = 'acct_other' WHERE store_id = $1", s)
			must(t, err)
		})
	}

	again, err := f.module.SyncAccount(context.Background(), s)

	if err != nil || again {
		t.Fatalf("SyncAccount = %v, %v；重跑沒有套用任何快照", again, err)
	}
}
