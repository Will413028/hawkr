//go:build integration

package ordering

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/fulfillment"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/lifecycle"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var waiveActor = adminaudit.Actor{AdminID: idfixture.Admin(1), Action: "waive"}

type stuckRefund struct {
	order    fulfillmentOrder
	basisID  uuid.UUID
	refundID ids.RefundID
	external string
}

func (f *lifecycleFixture) stuckFullSellerRefund(t *testing.T, key string) stuckRefund {
	t.Helper()
	ctx := context.Background()
	o := f.paidOrderWithPayment(t, key)
	f.ship(t, o)
	issued, err := f.ordering.RefundSellerOrder(ctx, RefundSellerOrderInput{StoreID: o.StoreID, OrderNo: o.No, Currency: "TWD", Amount: o.Amount, Reason: "缺貨"})
	if err != nil {
		t.Fatal(err)
	}
	id, external := f.failRefundUnconfirmed(t, o, model.SellerRefundKey(issued.ID))
	return stuckRefund{order: o, basisID: issued.ID.UUID(), refundID: id, external: external}
}

func (f *lifecycleFixture) failRefundUnconfirmed(t *testing.T, o fulfillmentOrder, key string) (ids.RefundID, string) {
	t.Helper()
	ctx := context.Background()
	r, err := f.payments.CreatePaymentRefund(ctx, payment.RefundRequest{OrderNo: o.No, Amount: o.Amount, RequestKey: key})
	if err != nil {
		t.Fatal(err)
	}
	f.charge.FailRefundAfterCreate(errors.New("回應逾時"))
	if err := f.payments.RefundPayment(ctx, r.ID, false); err == nil {
		t.Fatal("回應遺失沒有回錯誤")
	}
	for _, sql := range []string{
		"UPDATE payment.refund_attempts SET state = 'ANOMALY', failure_reason = 'provider_unavailable' WHERE refund_id = $1",
		"UPDATE payment.refunds SET status = 'ANOMALY' WHERE id = $1",
	} {
		if _, err := f.d.Pool().Exec(ctx, sql, r.ID); err != nil {
			t.Fatal(err)
		}
	}
	var attemptID uuid.UUID
	if err := f.d.Pool().QueryRow(ctx, "SELECT id FROM payment.refund_attempts WHERE refund_id = $1 AND state = 'ANOMALY'", r.ID).Scan(&attemptID); err != nil {
		t.Fatal(err)
	}
	if err := f.payments.ResolveAnomaly(ctx, waiveActor, payment.AnomalyRefund, attemptID, payment.AnomalyFailed, payment.ResolutionProviderNotExecuted, "後台查無", ""); err != nil {
		t.Fatal(err)
	}
	ids := f.charge.RefundIDs()
	return r.ID, ids[len(ids)-1]
}

func (f *lifecycleFixture) completeAfterReceipt(t *testing.T, o fulfillmentOrder) {
	t.Helper()
	ctx := context.Background()
	confirmed, err := f.ordering.ConfirmReceipt(ctx, o.Owner.BuyerID, o.No)
	if err != nil {
		t.Fatal(err)
	}
	f.advance(confirmed.CompletionDueAt.Sub(confirmed.ReceiptConfirmedAt))
	if err := f.ordering.CompleteDueOrders(ctx); err != nil {
		t.Fatal(err)
	}
	if got := f.scalar(t, "SELECT status FROM ordering.orders WHERE id = $1", o.ID); got != string(StatusCompleted) {
		t.Fatalf("status = %s", got)
	}
}

func (f *lifecycleFixture) scalar(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var out string
	if err := f.d.Pool().QueryRow(context.Background(), sql, args...).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (f *lifecycleFixture) refundView(t *testing.T, o fulfillmentOrder) (refunded, fully, netSpent string) {
	t.Helper()
	refunded = f.scalar(t, "SELECT COALESCE(refunded_amount, 0)::text FROM ordering.order_refunds WHERE id = $1", o.ID)
	fully = f.scalar(t, "SELECT fully_refunded::text FROM ordering.order_refunds WHERE id = $1", o.ID)
	netSpent = f.scalar(t, "SELECT COALESCE(SUM(net_spent), 0)::text FROM ordering.pub_store_customers($1)", o.StoreID)
	return refunded, fully, netSpent
}

func (f *lifecycleFixture) refundStateShown(t *testing.T, o fulfillmentOrder) []OrderRefund {
	t.Helper()
	shown, err := f.ordering.OrderRefunds(context.Background(), []Order{{ID: o.ID, OrderNo: o.No, Status: StatusCompleted, PayableAmount: o.Amount}})
	if err != nil {
		t.Fatal(err)
	}
	return shown[o.ID]
}

func TestAWaivedRefundStopsCountingPaysTheSellerAndComesBackWhenItSucceedsLate(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	s := f.stuckFullSellerRefund(t, "waive-full")
	f.completeAfterReceipt(t, s.order)
	if f.jobCount(t, "ordering.submit_transfer") != 0 {
		t.Fatal("全額退款的訂單完成時不放行")
	}
	f.advance(3 * time.Hour)
	if _, err := f.ordering.fulfill.ResubmitUnreleasedTransfers(ctx, uuid.Nil()); err != nil {
		t.Fatal(err)
	}
	if got := f.scalar(t, "SELECT (transfer_accepted_at IS NOT NULL)::text FROM ordering.orders WHERE id = $1", s.order.ID); got != "true" || f.jobCount(t, "ordering.submit_transfer") != 0 {
		t.Fatalf("全額退款的完成單要離開掃描集合且不放行，marked = %s", got)
	}

	if err := f.ordering.WaiveRefund(ctx, waiveActor, s.refundID, "退貨原因不成立"); err != nil {
		t.Fatal(err)
	}
	refunded, fully, net := f.refundView(t, s.order)
	if refunded != "0" || fully != "false" || net != strconv.FormatInt(s.order.Amount, 10) {
		t.Fatalf("撤銷後 refunded=%s fully=%s net=%s", refunded, fully, net)
	}
	if shown := f.refundStateShown(t, s.order); len(shown) != 1 || shown[0].State != RefundStateRevoked {
		t.Fatalf("shown = %+v", shown)
	}
	if n := f.scalar(t, "SELECT count(*)::text FROM adminaudit.records WHERE target_type = 'payment_refund' AND target_id = $1 AND detail->>'closure' = 'WAIVED'", s.refundID.String()); n != "1" {
		t.Fatalf("稽核 %s 筆", n)
	}

	f.advance(3 * time.Hour)
	if _, err := f.ordering.fulfill.ResubmitUnreleasedTransfers(ctx, uuid.Nil()); err != nil {
		t.Fatal(err)
	}
	if f.jobCount(t, "ordering.submit_transfer") != 1 {
		t.Fatal("撤銷後撥款補送要放行")
	}

	if err := f.payments.AdoptPaymentRefund(ctx, s.external); err != nil {
		t.Fatal(err)
	}
	refunded, fully, net = f.refundView(t, s.order)
	if refunded != strconv.FormatInt(s.order.Amount, 10) || fully != "true" || net != "0" {
		t.Fatalf("晚到成功後 refunded=%s fully=%s net=%s", refunded, fully, net)
	}
	if shown := f.refundStateShown(t, s.order); len(shown) != 1 || shown[0].State != RefundStateRefunded {
		t.Fatalf("shown = %+v", shown)
	}
	f.assertLockOrderClean(t)
}

func TestAWaivedRefundDoesNotHoldPersonalData(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	s := f.stuckFullSellerRefund(t, "waive-purge")
	f.completeAfterReceipt(t, s.order)
	if err := f.ordering.WaiveRefund(ctx, waiveActor, s.refundID, "退貨原因不成立"); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	at := f.now
	f.mu.Unlock()
	if _, err := f.d.Pool().Exec(ctx, `UPDATE buyer.buyers SET status = 'CLOSED', deleted_at = $2, erasable_at = $2 WHERE buyer_id = $1`, s.order.Owner.BuyerID, at); err != nil {
		t.Fatal(err)
	}
	if _, err := f.ordering.PurgePersonalData(ctx, uuid.Nil()); err != nil {
		t.Fatal(err)
	}
	if got := f.scalar(t, "SELECT (personal_data_cleared_at IS NOT NULL)::text FROM ordering.orders WHERE id = $1", s.order.ID); got != "true" {
		t.Fatal("撤銷的退款不該擋個資清除")
	}
}

func TestWaivingRollsBackWhenTheBasisChangesUnderway(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	s := f.stuckFullSellerRefund(t, "waive-changed")
	for _, sql := range []string{
		`CREATE FUNCTION ordering.change_basis() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN UPDATE ordering.seller_refunds SET amount = amount - 1; RETURN NEW; END $$`,
		`CREATE TRIGGER change_basis AFTER INSERT ON payment.refund_closures FOR EACH ROW EXECUTE FUNCTION ordering.change_basis()`,
	} {
		if _, err := f.d.Pool().Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	err := f.ordering.WaiveRefund(ctx, waiveActor, s.refundID, "退貨原因不成立")
	if apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("err = %v", err)
	}
	if got := f.scalar(t, "SELECT status FROM payment.refunds WHERE id = $1", s.refundID); got != "NEEDS_ACTION" {
		t.Fatalf("status = %s", got)
	}
	if got := f.scalar(t, "SELECT count(*)::text FROM payment.refund_closures WHERE refund_id = $1", s.refundID); got != "0" {
		t.Fatalf("closures = %s", got)
	}
	if refunded, _, _ := f.refundView(t, s.order); refunded != strconv.FormatInt(s.order.Amount, 10) {
		t.Fatalf("refunded = %s", refunded)
	}
}

func TestACancellationRefundCannotBeWaived(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	o := f.paidOrderWithPayment(t, "waive-cancel")
	if _, err := f.ordering.CancelOrder(ctx, o.Owner.BuyerID, o.No); err != nil {
		t.Fatal(err)
	}
	cancellation := f.scalar(t, "SELECT id::text FROM ordering.cancellations WHERE order_id = $1", o.ID)
	id, _ := f.failRefundUnconfirmed(t, o, "cancel:"+cancellation)
	err := f.ordering.WaiveRefund(ctx, waiveActor, id, "退貨原因不成立")
	if apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("err = %v", err)
	}
	if got := f.scalar(t, "SELECT status FROM payment.refunds WHERE id = $1", id); got != "NEEDS_ACTION" {
		t.Fatalf("status = %s", got)
	}
}

func TestTheSweepDoesNotResendARevokedRefund(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	o := f.paidOrderWithPayment(t, "waive-sweep")
	f.ship(t, o)
	for _, amount := range []int64{100, 50} {
		if _, err := f.ordering.RefundSellerOrder(ctx, RefundSellerOrderInput{StoreID: o.StoreID, OrderNo: o.No, Currency: "TWD", Amount: amount, Reason: "缺貨"}); err != nil {
			t.Fatal(err)
		}
	}
	f.dropJobs(t, lifecycle.KindSubmitRefund)
	if _, err := f.d.Pool().Exec(ctx, "UPDATE ordering.seller_refunds SET refund_revoked_at = now() WHERE amount = 100"); err != nil {
		t.Fatal(err)
	}
	f.advance(fulfillment.TransferResubmitGrace + time.Minute)
	resubmit(t, f.ordering.fulfill)
	if got := f.refundCommands(t); len(got) != 1 || got[0].Amount != 50 {
		t.Fatalf("已撤銷的退款又送出 %+v", got)
	}
}

func TestWaivingWhileTheRefundSucceedsLateDoesNotDeadlock(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	s := f.stuckFullSellerRefund(t, "waive-race")
	var wg sync.WaitGroup
	var waiveErr, adoptErr error
	wg.Add(2)
	go func() {
		defer wg.Done()
		waiveErr = f.ordering.WaiveRefund(ctx, waiveActor, s.refundID, "退貨原因不成立")
	}()
	go func() {
		defer wg.Done()
		adoptErr = f.payments.AdoptPaymentRefund(ctx, s.external)
	}()
	wg.Wait()
	if adoptErr != nil || (waiveErr != nil && apperr.KindOf(waiveErr) != apperr.KindFailedPrecondition) {
		t.Fatalf("waive = %v, adopt = %v", waiveErr, adoptErr)
	}
	if refunded, _, _ := f.refundView(t, s.order); refunded != strconv.FormatInt(s.order.Amount, 10) {
		t.Fatalf("refunded = %s", refunded)
	}
	f.assertLockOrderClean(t)
}

func TestReadsSayWhichAfterSaleRefundsWereRevoked(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	o := f.shippedOrder(t, "revoked-read")
	id := f.requestReturn(t, o, ReturnReasonDefective)
	read := func() *ReturnRequest {
		t.Helper()
		view, err := f.ordering.BuyerAfterSale(ctx, o.Owner.BuyerID, ids.CaseOfReturnRequest(id))
		if err != nil {
			t.Fatal(err)
		}
		return view.AfterSale.Return
	}
	if read().RefundRevoked {
		t.Fatal("沒撤銷的退貨")
	}
	if _, err := f.d.Pool().Exec(ctx, "UPDATE ordering.return_requests SET refund_revoked_at = now() WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	if !read().RefundRevoked {
		t.Fatal("撤銷的退貨")
	}

	n := f.shippedOrder(t, "revoked-not-received")
	report := uuid.NewV7()
	if _, err := f.d.Pool().Exec(ctx, `INSERT INTO ordering.not_received_reports (id, order_id, request_id, status, reason_code, reported_at, respond_due_at, closed_at, refund_amount, refund_revoked_at)
VALUES ($1, $2, $3, 'APPROVED', 'NOT_DELIVERED', now(), now(), now(), 1, now())`, report, n.ID, uuid.NewV7()); err != nil {
		t.Fatal(err)
	}
	view, err := f.ordering.BuyerAfterSale(ctx, n.Owner.BuyerID, ids.From[ids.AfterSaleCaseID](report))
	if err != nil || !view.AfterSale.NotReceived.RefundRevoked {
		t.Fatalf("撤銷的未收到 = %+v, %v", view.AfterSale.NotReceived, err)
	}
}
