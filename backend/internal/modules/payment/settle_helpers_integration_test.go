//go:build integration

package payment_test

import (
	"context"
	"encoding/json"
	"errors"

	"fmt"
	"strings"
	"testing"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const kindMovementSend = "payment.movement_send"

var (
	errPlatformBalance = fmt.Errorf("%w：平台餘額不足", ErrChargePlatformBalance)
	errThrottled       = fmt.Errorf("%w：被限流", ErrChargeThrottled)
)

func refused(code string) error {
	return &ChargeRefusalError{Code: code, Err: fmt.Errorf("%w：金流商拒絕 %s", ErrChargePermanent, code)}
}

func (f *chargeFixture) paidPayment(t *testing.T, orderNo string, amount int64) Payment {
	t.Helper()
	f.order(orderNo, idfixture.Buyer(11), idfixture.Store(7), amount)
	p := f.create(t, idfixture.Buyer(11), orderNo)
	must(t, f.fake.Settle(f.externalOf(t, orderNo), PaymentStateSucceeded, f.now))
	f.sync(t, p.ID)
	if f.statusOf(t, orderNo) != PaymentSucceeded {
		t.Fatalf("付款沒有入帳：%s", f.statusOf(t, orderNo))
	}
	return p
}

func (f *chargeFixture) enableAccount(t *testing.T, storeID ids.StoreID, external string, active bool) {
	t.Helper()
	ctx := context.Background()
	status := "ENABLED"
	if !active {
		status = "DISABLED"
	}
	_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO payment.accounts (store_id, owner_account_id, provider, external_account_id, requirement_collection, status, transfers_active, first_activated_at, create_called_at, create_completed_at, created_at, updated_at)
VALUES ($1, $5, 'fake', $2, 'PLATFORM', $3, $4::boolean, CASE WHEN $4::boolean THEN now() END, now(), now(), now(), now())
ON CONFLICT (store_id) DO UPDATE SET external_account_id = EXCLUDED.external_account_id, status = EXCLUDED.status, transfers_active = EXCLUDED.transfers_active,
  first_activated_at = COALESCE(payment.accounts.first_activated_at, EXCLUDED.first_activated_at), updated_at = now()`, storeID, external, status, active, ownerAccountOf(storeID))
	must(t, err)
}

func (f *chargeFixture) jobIDsErr(kind, field string) ([]uuid.UUID, error) {
	f.jobs.mu.Lock()
	defer f.jobs.mu.Unlock()
	var out []uuid.UUID
	for _, a := range f.jobs.args {
		if a.Kind() != kind {
			continue
		}
		raw, err := json.Marshal(a)
		if err != nil {
			return nil, err
		}
		v := map[string]uuid.UUID{}
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		out = append(out, v[field])
	}
	return out, nil
}

func (f *chargeFixture) jobIDs(t *testing.T, kind, field string) []uuid.UUID {
	t.Helper()
	out, err := f.jobIDsErr(kind, field)
	must(t, err)
	return out
}

func (f *chargeFixture) clearJobs() {
	f.jobs.mu.Lock()
	defer f.jobs.mu.Unlock()
	f.jobs.args, f.jobs.opts, f.jobs.out = nil, nil, nil
}

func (f *chargeFixture) idOf(t *testing.T, orderNo string) ids.PaymentID {
	t.Helper()
	ctx := context.Background()
	var id ids.PaymentID
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT id FROM payment.payments WHERE id = (SELECT payment_id FROM payment.payment_orders WHERE order_no = $1)", orderNo).Scan(&id))
	return id
}

func (f *chargeFixture) refundText(t *testing.T, col string, id ids.RefundID) string {
	t.Helper()
	if col == "external_refund_id" || col == "failure_reason" {
		return f.text(t, "SELECT "+col+"::text FROM payment.refund_current_attempts WHERE refund_id = $1", id)
	}
	if strings.Contains(col, "settlement_") {
		return f.refundAttemptText(t, col, id)
	}
	return f.text(t, "SELECT "+col+"::text FROM payment.refunds WHERE id = $1", id)
}

func (f *chargeFixture) refundAttemptText(t *testing.T, col string, id ids.RefundID) string {
	t.Helper()
	return f.text(t, "SELECT "+col+"::text FROM payment.refund_attempts WHERE refund_id = $1 ORDER BY created_at DESC, id DESC LIMIT 1", id)
}

func (f *chargeFixture) refundAttemptID(t *testing.T, id ids.RefundID) ids.RefundAttemptID {
	t.Helper()
	return ids.MustParse[ids.RefundAttemptID](f.refundKey(t, id))
}

func (f *chargeFixture) refundKey(t *testing.T, id ids.RefundID) string {
	t.Helper()
	return f.refundAttemptText(t, "id", id)
}

func (f *chargeFixture) refundAttempts(t *testing.T, id ids.RefundID, closedOnly bool) int64 {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM payment.refund_attempts WHERE refund_id = $1 AND (NOT $2::bool OR closed_at IS NOT NULL)", id, closedOnly)
}

func (f *chargeFixture) release(t *testing.T, orderNo string) SettlementRelease {
	t.Helper()
	r, err := f.module.ReleaseOrderSettlement(context.Background(), orderNo)
	must(t, err)
	return r
}

func (f *chargeFixture) ready(t *testing.T, orderNo string, amount int64) {
	t.Helper()
	f.paidPayment(t, orderNo, amount)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, orderNo)
}

func (f *chargeFixture) sendMovement(id ids.MovementID, final bool) error {
	return f.module.SendMovement(context.Background(), id, final)
}

func (f *chargeFixture) settle(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	for round := 0; round < 40; round++ {
		must(t, f.module.RunSettle(ctx))
		jobIDs := f.jobIDs(t, kindMovementSend, "movement_id")
		f.clearJobs()
		if len(jobIDs) == 0 {
			return
		}
		for _, id := range jobIDs {
			_ = f.sendMovement(ids.From[ids.MovementID](id), false)
		}
	}
	t.Fatal("對平 40 輪還沒有靜止")
}

type movementRow struct {
	ID        ids.MovementID
	Kind      string
	Status    string
	Amount    int64
	Reason    string
	Code      string
	SendCount int32
	Approved  bool
}

func (f *chargeFixture) movements(t *testing.T, orderNo string) []movementRow {
	t.Helper()
	ctx := context.Background()
	rows, err := f.db.Conn(ctx).Query(ctx, `SELECT m.id, m.kind, m.status, m.amount, COALESCE(m.failure_reason, ''), COALESCE(m.provider_error_code, ''), m.send_count, m.retry_approved_at IS NOT NULL
FROM payment.movements m JOIN payment.payment_orders o ON o.id = m.payment_order_id WHERE o.order_no = $1 ORDER BY m.created_at, m.id`, orderNo)
	must(t, err)
	defer rows.Close()
	var out []movementRow
	for rows.Next() {
		var r movementRow
		must(t, rows.Scan(&r.ID, &r.Kind, &r.Status, &r.Amount, &r.Reason, &r.Code, &r.SendCount, &r.Approved))
		out = append(out, r)
	}
	must(t, rows.Err())
	return out
}

func (f *chargeFixture) moved(t *testing.T, orderNo string) int64 {
	t.Helper()
	return f.count(t, `SELECT COALESCE(SUM(CASE m.kind WHEN 'TRANSFER' THEN m.amount ELSE -m.amount END), 0)::bigint FROM payment.movements m
JOIN payment.payment_orders o ON o.id = m.payment_order_id WHERE o.order_no = $1 AND m.status = 'SUCCEEDED'`, orderNo)
}

func (f *chargeFixture) blockedReason(t *testing.T, orderNo string) string {
	t.Helper()
	return f.text(t, "SELECT settle_blocked_reason FROM payment.payment_orders WHERE order_no = $1", orderNo)
}

func (f *chargeFixture) retryAt(t *testing.T, orderNo string) string {
	t.Helper()
	return f.text(t, "SELECT settle_retry_at::text FROM payment.payment_orders WHERE order_no = $1", orderNo)
}

func attemptFactsOf(status string) (state, reason string, called, closed bool) {
	switch status {
	case "REFUNDING":
		return "REFUNDING", "", true, false
	case "SUCCEEDED":
		return "SUCCEEDED", "", true, true
	case "NEEDS_ACTION":
		return "FAILED", "x", true, true
	case "ANOMALY":
		return "ANOMALY", "x", true, false
	}
	return "", "", false, false
}

func (f *chargeFixture) refundRow(t *testing.T, orderNo string, amount int64, status string) ids.RefundID {
	t.Helper()
	ctx := context.Background()
	id := ids.New[ids.RefundID](uuid.NewV7)
	_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO payment.refunds (id, payment_order_id, request_key, amount, status, created_at, updated_at, status_changed_at, currency)
SELECT $1, o.id, $3, $4::bigint, $5::text, $6, $6, $6, 'TWD'
FROM payment.payment_orders o WHERE o.order_no = $2`, id, orderNo, id.String(), amount, status, f.now)
	must(t, err)
	_, err = f.db.Conn(ctx).Exec(ctx, `INSERT INTO payment.refund_attempts (id, refund_id, created_at, settlement_amount, exchange_rate)
SELECT $1, r.id, $3, CASE WHEN o.settlement_currency = 'TWD' THEN r.amount END, CASE WHEN o.settlement_currency = 'TWD' THEN 1 END
FROM payment.refunds r JOIN payment.payment_orders o ON o.id = r.payment_order_id WHERE r.id = $2`, uuid.NewV7(), id, f.now)
	must(t, err)
	f.setRefundStatus(t, id, status)
	return id
}

func (f *chargeFixture) setRefundStatus(t *testing.T, id ids.RefundID, status string) {
	t.Helper()
	ctx := context.Background()
	state, reason, called, closed := attemptFactsOf(status)
	_, err := f.db.Conn(ctx).Exec(ctx, `UPDATE payment.refund_attempts
SET state = NULLIF($2::text, ''), failure_reason = NULLIF($3::text, ''),
    called_at = CASE WHEN $4::bool THEN COALESCE(called_at, $6::timestamptz) END,
    closed_at = CASE WHEN $5::bool THEN COALESCE(closed_at, $6::timestamptz) END,
    external_refund_id = CASE WHEN $2::text IN ('REFUNDING', 'SUCCEEDED') THEN COALESCE(external_refund_id, 'ext_' || id::text) ELSE external_refund_id END
WHERE refund_id = $1`, id, state, reason, called, closed, f.now)
	must(t, err)
	_, err = f.db.Conn(ctx).Exec(ctx, "UPDATE payment.refunds SET status = $2 WHERE id = $1", id, status)
	must(t, err)
}

func (f *chargeFixture) waive(t *testing.T, id ids.RefundID) {
	t.Helper()
	must(t, f.module.WaiveRefund(context.Background(), f.admin(), id, "退款依據已撤銷"))
}

func (f *chargeFixture) acceptedRefund(t *testing.T, orderNo, key string, amount int64) ids.RefundID {
	t.Helper()
	f.fake.NextRefundState(ChargeRefundPending)
	r := f.createRefund(t, orderNo, key, amount, false)
	must(t, f.runRefund(r.ID, false))
	return r.ID
}

func (f *chargeFixture) finishRefund(t *testing.T, id ids.RefundID, state ChargeRefundState, reason string) {
	t.Helper()
	must(t, f.fake.SetRefundState(f.refundText(t, "external_refund_id", id), state, reason))
	f.syncRefund(t, context.Background(), id)
}

func (f *chargeFixture) movementText(t *testing.T, col string, id ids.MovementID) string {
	t.Helper()
	return f.text(t, "SELECT "+col+"::text FROM payment.movements WHERE id = $1", id)
}

func (f *chargeFixture) anomalousMovement(t *testing.T, orderNo string, amount int64) ids.MovementID {
	t.Helper()
	return f.anomalousMovementExecuted(t, orderNo, amount, true)
}

func (f *chargeFixture) anomalousMovementExecuted(t *testing.T, orderNo string, amount int64, executed bool) ids.MovementID {
	t.Helper()
	f.paidPayment(t, orderNo, amount)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	if executed {
		f.fake.FailTransferAfterCreate(errLost)
	} else {
		f.fake.FailTransfer(errLost)
	}
	f.release(t, orderNo)
	f.settle(t)
	mv := f.movements(t, orderNo)
	if len(mv) != 1 || mv[0].Status != "CALLING" {
		t.Fatalf("回應遺失之後的移動：%+v", mv)
	}
	f.pastResendWindow()
	for range PaymentLookupFailureLimit {
		f.fake.FailLookup(errors.New("查回逾時"))
		_ = f.sendMovement(mv[0].ID, false)
	}
	if f.movementText(t, "status", mv[0].ID) != "ANOMALY" {
		t.Fatalf("移動狀態=%s", f.movementText(t, "status", mv[0].ID))
	}
	return mv[0].ID
}

func (f *chargeFixture) anomalousReversal(t *testing.T, orderNo string, amount, refund int64) ids.MovementID {
	t.Helper()
	f.ready(t, orderNo, amount)
	f.settle(t)
	f.acceptedRefund(t, orderNo, "k", refund)
	f.fake.FailReversalAfterCreate(errLost)
	f.settle(t)
	rows := f.movements(t, orderNo)
	if len(rows) != 2 || rows[1].Status != "CALLING" {
		t.Fatalf("回應遺失之後的移動：%+v", rows)
	}
	f.pastResendWindow()
	for range PaymentLookupFailureLimit {
		f.fake.FailLookup(errors.New("查回逾時"))
		_ = f.sendMovement(rows[1].ID, false)
	}
	if f.movementText(t, "status", rows[1].ID) != "ANOMALY" {
		t.Fatalf("移動狀態=%s", f.movementText(t, "status", rows[1].ID))
	}
	return rows[1].ID
}

func (f *chargeFixture) requeue(t *testing.T, orderNo string) {
	t.Helper()
	ctx := context.Background()
	_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO payment.settle_queue (payment_order_id, seq, due_at) SELECT id, 1, $2 FROM payment.payment_orders WHERE order_no = $1
ON CONFLICT (payment_order_id) DO UPDATE SET seq = payment.settle_queue.seq + 1, due_at = $2`, orderNo, f.now)
	must(t, err)
}

func (f *chargeFixture) openAccount(t *testing.T, storeID ids.StoreID) string {
	t.Helper()
	ctx := context.Background()
	f.owners.setEmail(storeID, "seller@example.com")
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		return f.module.RequestAccount(ctx, storeID, ownerAccountOf(storeID), f.now)
	}))
	must(t, f.module.EnsureAccount(ctx, storeID, false))
	a, err := f.module.Account(ctx, storeID)
	must(t, err)
	return *a.ExternalAccountID
}

func (f *chargeFixture) setTransfers(t *testing.T, storeID ids.StoreID, external string, active bool) {
	t.Helper()
	snap := Snapshot{Transfers: CapabilityPending}
	if active {
		snap = Snapshot{Transfers: CapabilityActive, PayoutsActive: true}
	}
	f.accountFake.Set(external, snap)
	if _, err := f.module.SyncAccount(context.Background(), storeID); err != nil {
		t.Fatal(err)
	}
}

func (f *chargeFixture) awaitAdvisoryWaiter(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	_, err := f.db.Conn(ctx).Exec(ctx, `DO $$ BEGIN
PERFORM pg_stat_clear_snapshot();
WHILE NOT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND wait_event = 'advisory') LOOP
  PERFORM pg_sleep(0.005);
  PERFORM pg_stat_clear_snapshot();
END LOOP;
END $$`)
	must(t, err)
}
