//go:build integration

package ordering

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/fulfillment"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

type fulfillmentCapture struct {
	shipped   []OrderShipped
	confirmed []OrderReceiptConfirmed
	completed []OrderCompleted
}

type fulfillmentOrder struct {
	No      string
	ID      ids.OrderID
	StoreID ids.StoreID
	SkuID   ids.SkuID
	Owner   Owner
	Amount  int64
}

func (f *lifecycleFixture) captureFulfillmentEvents() *fulfillmentCapture {
	c := &fulfillmentCapture{}
	events.Subscribe(f.bus, func(_ context.Context, e OrderShipped) error {
		f.mu.Lock()
		c.shipped = append(c.shipped, e)
		f.mu.Unlock()
		return nil
	})
	events.Subscribe(f.bus, func(_ context.Context, e OrderReceiptConfirmed) error {
		f.mu.Lock()
		c.confirmed = append(c.confirmed, e)
		f.mu.Unlock()
		return nil
	})
	events.Subscribe(f.bus, func(_ context.Context, e OrderCompleted) error {
		f.mu.Lock()
		c.completed = append(c.completed, e)
		f.mu.Unlock()
		return nil
	})
	return c
}

func (f *lifecycleFixture) paidOrder(t *testing.T, key string, voucher *ids.VoucherID, qty int32) fulfillmentOrder {
	t.Helper()
	ctx := context.Background()
	storeID, sku, opt := f.createStoreAndProduct(t, key+"-seller", "店-"+key, "商品-"+key, 500, 20)
	buyerOwner := f.newBuyer(t, key+"-buyer")
	if voucher != nil {
		*voucher = f.claimStoreVoucher(t, storeID, buyerOwner.BuyerID, 50, 100)
	}
	res, err := f.ordering.ConfirmCheckout(ctx, ConfirmCheckoutInput{
		Owner:          buyerOwner,
		IdempotencyKey: key,
		Items:          []CheckoutItemInput{{SkuID: sku, Quantity: qty, ExpectedUnitPrice: 500, ExpectedCurrency: "TWD"}},
		VoucherID:      voucher,
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{
			{StoreID: storeID, ShippingOptionHandle: opt, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	o := res.Orders[0]
	if err := publishInTx(ctx, f.d, f.bus, payment.PaymentChanged{
		PaymentID: ids.New[ids.PaymentID](uuid.NewV7),
		Status:    payment.PaymentSucceeded, PaidAt: new(f.now),
		Orders: []payment.PaymentOrderReceivable{{OrderNo: o.OrderNo, Amount: o.PayableAmount, Currency: "TWD"}},
	}); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, o.OrderNo) != string(StatusPaid) {
		t.Fatalf("order %s not PAID", o.OrderNo)
	}
	return fulfillmentOrder{No: o.OrderNo, ID: o.OrderID, StoreID: storeID, SkuID: sku, Owner: buyerOwner, Amount: o.PayableAmount}
}

func (f *lifecycleFixture) timeColumn(t *testing.T, orderNo, column string) *time.Time {
	t.Helper()
	var v *time.Time
	if err := f.d.Pool().QueryRow(context.Background(), `SELECT `+column+` FROM ordering.orders WHERE order_no = $1`, orderNo).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func (f *lifecycleFixture) salesCount(t *testing.T, sku ids.SkuID) int32 {
	t.Helper()
	var n int32
	if err := f.d.Pool().QueryRow(context.Background(), `SELECT p.sales_count FROM catalog.products p JOIN catalog.product_skus s ON s.product_id = p.id WHERE s.id = $1`, sku).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *lifecycleFixture) skuStock(t *testing.T, sku ids.SkuID) int32 {
	t.Helper()
	var n int32
	if err := f.d.Pool().QueryRow(context.Background(), `SELECT stock_qty FROM catalog.product_skus WHERE id = $1`, sku).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *lifecycleFixture) jobCount(t *testing.T, kind string) int {
	t.Helper()
	return len(f.jobArgsByKind(t, kind))
}

func reasonOfErr(err error) string { return checkoutReasonOf(err).String() }

func (f *lifecycleFixture) ship(t *testing.T, o fulfillmentOrder) ShipOrderResult {
	t.Helper()
	res, err := f.ordering.ShipOrder(context.Background(), ShipOrderInput{StoreID: o.StoreID, OrderNo: o.No, Carrier: CarrierBlackCat, TrackingNo: "TRK-" + o.No})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestStep5aShipOrderRecordsShipmentDeadlineAndRejectsWrongStoreAndStatus(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	captured := f.captureFulfillmentEvents()
	o := f.paidOrder(t, "s5a-ship", nil, 1)

	if _, err := f.ordering.ShipOrder(ctx, ShipOrderInput{StoreID: ids.New[ids.StoreID](uuid.NewV7), OrderNo: o.No, Carrier: CarrierBlackCat, TrackingNo: "T"}); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("non-owner store must get not_found, got %v", err)
	}
	if _, err := f.ordering.ShipOrder(ctx, ShipOrderInput{StoreID: o.StoreID, OrderNo: o.No, Carrier: "", TrackingNo: "T"}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("empty carrier must be invalid input, got %v", err)
	}
	if f.orderStatus(t, o.No) != string(StatusPaid) {
		t.Fatal("rejected calls must not change the order")
	}

	if _, err := f.d.Pool().Exec(ctx, `UPDATE ordering.order_shipping_profiles SET transit_days_min = 2, transit_days_max = 20 WHERE order_id = $1`, o.ID); err != nil {
		t.Fatal(err)
	}
	f.setNow(f.now.Add(time.Hour))
	shippedAt := f.now
	res := f.ship(t, o)
	cal, err := f.calendar.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	transitEnd, ok := cal.AddBusinessDays(shippedAt, 20)
	if !ok {
		t.Fatal("calendar must cover 20 business days after shipping")
	}
	wantDue := time.Date(transitEnd.Year(), transitEnd.Month(), transitEnd.Day()+1, 0, 0, 0, 0, twtime.Taipei).Add(14 * 24 * time.Hour)
	if res.Status != StatusShipped || !res.ShippedAt.Equal(shippedAt) || !res.CompletionDueAt.Equal(wantDue) {
		t.Fatalf("ship result = %+v, want due %v (transit_days_max 20 business days + 14 calendar days)", res, wantDue)
	}
	if calendarDays := shippedAt.Add(34 * 24 * time.Hour); res.CompletionDueAt.Equal(calendarDays) {
		t.Fatal("transit_days_max must be counted in business days, not calendar days")
	}
	if f.orderStatus(t, o.No) != string(StatusShipped) {
		t.Fatal("order must be SHIPPED")
	}
	var carrier, tracking string
	var n int
	if err := f.d.Pool().QueryRow(ctx, `SELECT count(*), max(carrier_code), max(tracking_no) FROM ordering.shipments WHERE order_id = $1`, o.ID).Scan(&n, &carrier, &tracking); err != nil || n != 1 || carrier != "BLACK_CAT" || tracking != "TRK-"+o.No {
		t.Fatalf("shipments n=%d carrier=%q tracking=%q err=%v", n, carrier, tracking, err)
	}
	if len(captured.shipped) != 1 || captured.shipped[0].OrderNo != o.No || captured.shipped[0].BuyerID != o.Owner.BuyerID {
		t.Fatalf("OrderShipped events = %+v", captured.shipped)
	}

	_, err = f.ordering.ShipOrder(ctx, ShipOrderInput{StoreID: o.StoreID, OrderNo: o.No, Carrier: CarrierBlackCat, TrackingNo: "T2"})
	if reasonOfErr(err) != "ORDER_STATUS_INVALID" {
		t.Fatalf("second ship must be ORDER_STATUS_INVALID, got %v", err)
	}

	pending := f.pendingOrder(t, "s5a-ship-pending")
	_, err = f.ordering.ShipOrder(ctx, ShipOrderInput{StoreID: pending.StoreID, OrderNo: pending.No, Carrier: CarrierBlackCat, TrackingNo: "T"})
	if reasonOfErr(err) != "ORDER_STATUS_INVALID" {
		t.Fatalf("shipping PENDING_PAYMENT must be ORDER_STATUS_INVALID, got %v", err)
	}
	f.assertLockOrderClean(t)
}

func TestStep5aShipOrderWithShortTransitUsesTwentyOneDays(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	o := f.paidOrder(t, "s5a-fourteen", nil, 1)
	if _, err := f.d.Pool().Exec(context.Background(), `UPDATE ordering.order_shipping_profiles SET transit_days_min = 1, transit_days_max = 3 WHERE order_id = $1`, o.ID); err != nil {
		t.Fatal(err)
	}
	res := f.ship(t, o)
	if !res.CompletionDueAt.Equal(res.ShippedAt.Add(21 * 24 * time.Hour)) {
		t.Fatalf("due = %v, shipped = %v, want +21d when transit_days_max + 14 < 21", res.CompletionDueAt, res.ShippedAt)
	}
}

func (f *lifecycleFixture) pendingOrder(t *testing.T, key string) fulfillmentOrder {
	t.Helper()
	ctx := context.Background()
	storeID, sku, opt := f.createStoreAndProduct(t, key+"-seller", "店-"+key, "商品-"+key, 500, 20)
	buyerOwner := f.newBuyer(t, key+"-buyer")
	res, err := f.ordering.ConfirmCheckout(ctx, ConfirmCheckoutInput{
		Owner:          buyerOwner,
		IdempotencyKey: key,
		Items:          []CheckoutItemInput{{SkuID: sku, Quantity: 1, ExpectedUnitPrice: 500, ExpectedCurrency: "TWD"}},
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{
			{StoreID: storeID, ShippingOptionHandle: opt, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	o := res.Orders[0]
	return fulfillmentOrder{No: o.OrderNo, ID: o.OrderID, StoreID: storeID, SkuID: sku, Owner: buyerOwner, Amount: o.PayableAmount}
}

func TestStep5aConfirmReceiptOnlyMovesCompletionDeadlineAndNeverCompletes(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	captured := f.captureFulfillmentEvents()
	o := f.paidOrder(t, "s5a-receipt", nil, 1)

	if _, err := f.ordering.ConfirmReceipt(ctx, o.Owner.BuyerID, o.No); reasonOfErr(err) != "ORDER_STATUS_INVALID" {
		t.Fatalf("confirm on PAID must be ORDER_STATUS_INVALID, got %v", err)
	}
	shipped := f.ship(t, o)
	if _, err := f.ordering.ConfirmReceipt(ctx, ids.From[ids.BuyerID](uuid.NewV7()), o.No); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("non-owner buyer must get not_found, got %v", err)
	}

	f.setNow(shipped.ShippedAt.Add(24 * time.Hour))
	confirmedAt := f.now
	res, err := f.ordering.ConfirmReceipt(ctx, o.Owner.BuyerID, o.No)
	if err != nil {
		t.Fatal(err)
	}
	wantDue := confirmedAt.Add(7 * 24 * time.Hour)
	if res.Status != StatusShipped || !res.ReceiptConfirmedAt.Equal(confirmedAt) || !res.CompletionDueAt.Equal(wantDue) {
		t.Fatalf("confirm result = %+v, want due %v", res, wantDue)
	}
	if f.orderStatus(t, o.No) != string(StatusShipped) {
		t.Fatal("confirming receipt must not complete the order")
	}
	if got := f.timeColumn(t, o.No, "completion_due_at"); got == nil || !got.Equal(wantDue) {
		t.Fatalf("completion_due_at = %v, want %v", got, wantDue)
	}

	f.setNow(confirmedAt.Add(3 * 24 * time.Hour))
	again, err := f.ordering.ConfirmReceipt(ctx, o.Owner.BuyerID, o.No)
	if err != nil || !again.CompletionDueAt.Equal(wantDue) || !again.ReceiptConfirmedAt.Equal(confirmedAt) {
		t.Fatalf("second confirm must replay unchanged: %+v err=%v", again, err)
	}
	if len(captured.confirmed) != 1 || captured.confirmed[0].OrderNo != o.No {
		t.Fatalf("OrderReceiptConfirmed events = %+v", captured.confirmed)
	}
	if f.jobCount(t, "ordering.submit_transfer") != 0 {
		t.Fatal("confirming receipt must not enqueue a transfer")
	}
	f.assertLockOrderClean(t)
}

func TestStep5aCancelOverdueUnshippedBoundaryRestoresStockAndVoucherAndEnqueuesFullRefund(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	var voucher ids.VoucherID
	o := f.paidOrder(t, "s5a-overdue", &voucher, 2)
	shippedOther := f.paidOrder(t, "s5a-overdue-shipped", nil, 1)
	f.ship(t, shippedOther)
	due := f.timeColumn(t, o.No, "handling_due_at")
	if due == nil {
		t.Fatal("paid order must carry handling_due_at")
	}
	if h, m, sec := due.In(twtime.Taipei).Clock(); h != 0 || m != 0 || sec != 0 {
		t.Fatalf("handling_due_at = %v, want the end of a Taipei business day (next 00:00 Taipei)", due.In(twtime.Taipei))
	}
	if f.skuStock(t, o.SkuID) != 18 {
		t.Fatalf("stock after checkout = %d, want 18", f.skuStock(t, o.SkuID))
	}
	var payable int64
	if err := f.d.Pool().QueryRow(ctx, `SELECT payable_amount FROM ordering.orders WHERE id = $1`, o.ID).Scan(&payable); err != nil {
		t.Fatal(err)
	}

	f.setNow(due.Add(-time.Minute))
	if err := f.ordering.CancelOverdueUnshipped(ctx); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, o.No) != string(StatusPaid) {
		t.Fatal("at 23:59 Taipei of the last handling business day the order must stay PAID")
	}

	f.setNow(*due)
	if err := f.ordering.CancelOverdueUnshipped(ctx); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, o.No) != string(StatusCancelled) {
		t.Fatal("at 00:00 Taipei of the next day the order must be cancelled")
	}
	if f.orderStatus(t, shippedOther.No) != string(StatusShipped) {
		t.Fatal("a shipped order must never be cancelled by the overdue sweep")
	}
	if got := f.cancellationReason(t, o.ID); got != "HANDLING_OVERDUE" {
		t.Fatalf("reason = %q", got)
	}
	var role string
	if err := f.d.Pool().QueryRow(ctx, `SELECT role FROM ordering.cancellations WHERE order_id = $1`, o.ID).Scan(&role); err != nil || role != "SYSTEM" {
		t.Fatalf("role = %q err=%v", role, err)
	}
	if f.skuStock(t, o.SkuID) != 20 {
		t.Fatalf("stock after overdue cancel = %d, want 20 restored", f.skuStock(t, o.SkuID))
	}
	if st := f.voucherStatus(t, voucher); st != "AVAILABLE" {
		t.Fatalf("voucher status = %s, want AVAILABLE", st)
	}
	refunds := f.jobArgsByKind(t, "ordering.submit_refund")
	if len(refunds) != 1 {
		t.Fatalf("refund jobs = %d, want 1", len(refunds))
	}
	var args struct {
		OrderNo    string `json:"order_no"`
		Amount     int64  `json:"amount"`
		RequestKey string `json:"request_key"`
		Auto       bool   `json:"auto"`
	}
	if err := json.Unmarshal(refunds[0], &args); err != nil {
		t.Fatal(err)
	}
	var cancellationID ids.CancellationID
	if err := f.d.Pool().QueryRow(ctx, `SELECT id FROM ordering.cancellations WHERE order_id = $1`, o.ID).Scan(&cancellationID); err != nil {
		t.Fatal(err)
	}
	if args.OrderNo != o.No || args.Amount != payable || args.RequestKey != "cancel:"+cancellationID.String() || args.Auto {
		t.Fatalf("refund args = %+v, payable %d", args, payable)
	}
	f.mu.Lock()
	var cancelledEvent *OrderCancelled
	for i := range f.cancels {
		if f.cancels[i].OrderNo == o.No {
			cancelledEvent = &f.cancels[i]
		}
	}
	f.mu.Unlock()
	if cancelledEvent == nil || cancelledEvent.ReasonCode != CancelReasonHandlingOverdue || cancelledEvent.Role != RoleSystem {
		t.Fatalf("OrderCancelled event = %+v", cancelledEvent)
	}
	if f.salesCount(t, o.SkuID) != 0 {
		t.Fatal("a cancelled order must not count sales")
	}

	if err := f.ordering.CancelOverdueUnshipped(ctx); err != nil {
		t.Fatal(err)
	}
	if f.jobCount(t, "ordering.submit_refund") != 1 {
		t.Fatal("re-running the sweep must not enqueue another refund")
	}
	f.assertLockOrderClean(t)
}

func TestStep5aCompleteDueOrdersBoundaryTransfersOnceAndCountsSalesAndRedeems(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	captured := f.captureFulfillmentEvents()
	var voucher ids.VoucherID
	o := f.paidOrder(t, "s5a-complete", &voucher, 3)
	shipped := f.ship(t, o)

	f.setNow(shipped.CompletionDueAt.Add(-time.Nanosecond))
	if err := f.ordering.CompleteDueOrders(ctx); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, o.No) != string(StatusShipped) || f.jobCount(t, "ordering.submit_transfer") != 0 || f.salesCount(t, o.SkuID) != 0 {
		t.Fatal("one instant before completion_due_at nothing may happen")
	}

	f.setNow(shipped.CompletionDueAt)
	if err := f.ordering.CompleteDueOrders(ctx); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, o.No) != string(StatusCompleted) {
		t.Fatal("at completion_due_at the order must complete")
	}
	if got := f.timeColumn(t, o.No, "completed_at"); got == nil || !got.Equal(shipped.CompletionDueAt) {
		t.Fatalf("completed_at = %v", got)
	}
	transfers := f.jobArgsByKind(t, "ordering.submit_transfer")
	if len(transfers) != 1 {
		t.Fatalf("transfer jobs = %d, want 1", len(transfers))
	}
	var targs struct {
		OrderNo string `json:"order_no"`
	}
	if err := json.Unmarshal(transfers[0], &targs); err != nil || targs.OrderNo != o.No {
		t.Fatalf("transfer args = %s err=%v", transfers[0], err)
	}
	if f.salesCount(t, o.SkuID) != 3 {
		t.Fatalf("sales_count = %d, want 3", f.salesCount(t, o.SkuID))
	}
	if st := f.voucherStatus(t, voucher); st != "REDEEMED" {
		t.Fatalf("voucher status = %s, want REDEEMED", st)
	}
	if len(captured.completed) != 1 || captured.completed[0].OrderNo != o.No || captured.completed[0].FullyRefunded {
		t.Fatalf("OrderCompleted events = %+v", captured.completed)
	}

	f.setNow(shipped.CompletionDueAt.Add(time.Hour))
	if err := f.ordering.CompleteDueOrders(ctx); err != nil {
		t.Fatal(err)
	}
	if f.jobCount(t, "ordering.submit_transfer") != 1 || f.salesCount(t, o.SkuID) != 3 || len(captured.completed) != 1 {
		t.Fatal("completing again must be a no-op: one transfer, one sales count, one event")
	}
	f.assertLockOrderClean(t)
}

func TestStep5aCompleteDueOrdersWaitsForOpenAfterSaleThenCompletes(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()

	cases := []struct {
		name  string
		table string
		open  string
		done  string
	}{
		{"return", "ordering.return_requests", "REQUESTED", "WITHDRAWN"},
		{"not_received", "ordering.not_received_reports", "REPORTED", "WITHDRAWN"},
	}
	for _, tc := range cases {
		o := f.paidOrder(t, "s5a-open-"+tc.name, nil, 1)
		shipped := f.ship(t, o)
		if tc.table == "ordering.return_requests" {
			if _, err := f.d.Pool().Exec(ctx, `INSERT INTO ordering.return_requests (id, order_id, request_id, status, reason_code, requested_at, respond_due_at) VALUES ($1, $2, gen_random_uuid(), $3, 'OTHER', $4, $4)`, uuid.NewV7(), o.ID, tc.open, shipped.ShippedAt); err != nil {
				t.Fatal(err)
			}
		} else {
			if _, err := f.d.Pool().Exec(ctx, `INSERT INTO ordering.not_received_reports (id, order_id, request_id, status, reported_at, respond_due_at) VALUES ($1, $2, gen_random_uuid(), $3, $4, $4)`, uuid.NewV7(), o.ID, tc.open, shipped.ShippedAt); err != nil {
				t.Fatal(err)
			}
		}
		f.setNow(shipped.CompletionDueAt.Add(time.Hour))
		if err := f.ordering.CompleteDueOrders(ctx); err != nil {
			t.Fatal(err)
		}
		if f.orderStatus(t, o.No) != string(StatusShipped) {
			t.Fatalf("%s: an open after-sale must block completion", tc.name)
		}
		if _, err := f.d.Pool().Exec(ctx, `UPDATE `+tc.table+` SET status = $1, closed_at = $2 WHERE order_id = $3`, tc.done, f.now, o.ID); err != nil {
			t.Fatal(err)
		}
		if err := f.ordering.CompleteDueOrders(ctx); err != nil {
			t.Fatal(err)
		}
		if f.orderStatus(t, o.No) != string(StatusCompleted) {
			t.Fatalf("%s: once the after-sale is closed the order must complete", tc.name)
		}
	}
	f.assertLockOrderClean(t)
}

func TestStep5aCompleteDueOrdersFullyRefundedSkipsTransferSalesAndReleasesVoucher(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	captured := f.captureFulfillmentEvents()
	var voucher ids.VoucherID
	o := f.paidOrder(t, "s5a-refunded", &voucher, 2)
	shipped := f.ship(t, o)
	var payable int64
	if err := f.d.Pool().QueryRow(ctx, `SELECT payable_amount FROM ordering.orders WHERE id = $1`, o.ID).Scan(&payable); err != nil {
		t.Fatal(err)
	}
	if _, err := f.d.Pool().Exec(ctx, `INSERT INTO ordering.return_requests (id, order_id, request_id, status, reason_code, requested_at, respond_due_at, received_at, refund_amount, closed_at) VALUES ($1, $2, gen_random_uuid(), 'RECEIVED', 'DEFECTIVE', $3, $3, $3, $4, $3)`, uuid.NewV7(), o.ID, shipped.ShippedAt, payable); err != nil {
		t.Fatal(err)
	}
	f.setNow(shipped.CompletionDueAt)
	if err := f.ordering.CompleteDueOrders(ctx); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, o.No) != string(StatusCompleted) {
		t.Fatal("a fully refunded shipped order still completes at its deadline")
	}
	if f.jobCount(t, "ordering.submit_transfer") != 0 {
		t.Fatal("a fully refunded order must not enqueue a transfer")
	}
	if f.salesCount(t, o.SkuID) != 0 {
		t.Fatal("a fully refunded order must not count sales")
	}
	if st := f.voucherStatus(t, voucher); st != "AVAILABLE" {
		t.Fatalf("voucher status = %s, want AVAILABLE (released, not redeemed)", st)
	}
	if len(captured.completed) != 1 || !captured.completed[0].FullyRefunded {
		t.Fatalf("OrderCompleted = %+v", captured.completed)
	}

	partial := f.paidOrder(t, "s5a-partial", nil, 1)
	shippedPartial := f.ship(t, partial)
	if _, err := f.d.Pool().Exec(ctx, `INSERT INTO ordering.return_requests (id, order_id, request_id, status, reason_code, requested_at, respond_due_at, received_at, refund_amount, short_refund_reason, closed_at) VALUES ($1, $2, gen_random_uuid(), 'RECEIVED', 'DEFECTIVE', $3, $3, $3, 1, 'x', $3)`, uuid.NewV7(), partial.ID, shippedPartial.ShippedAt); err != nil {
		t.Fatal(err)
	}
	f.setNow(shippedPartial.CompletionDueAt)
	if err := f.ordering.CompleteDueOrders(ctx); err != nil {
		t.Fatal(err)
	}
	if f.jobCount(t, "ordering.submit_transfer") != 1 || f.salesCount(t, partial.SkuID) != 1 {
		t.Fatal("a partially refunded order still transfers and counts sales")
	}
	f.assertLockOrderClean(t)
}

func TestStep5aReceiptConfirmationBringsCompletionForwardAndEarlierDeadlineIsNotUsed(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	o := f.paidOrder(t, "s5a-early", nil, 1)
	shipped := f.ship(t, o)
	f.setNow(shipped.ShippedAt.Add(24 * time.Hour))
	res, err := f.ordering.ConfirmReceipt(ctx, o.Owner.BuyerID, o.No)
	if err != nil {
		t.Fatal(err)
	}
	f.setNow(res.CompletionDueAt.Add(-time.Nanosecond))
	if err := f.ordering.CompleteDueOrders(ctx); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, o.No) != string(StatusShipped) {
		t.Fatal("one instant before confirm+7d the order must stay SHIPPED")
	}
	f.setNow(res.CompletionDueAt)
	if err := f.ordering.CompleteDueOrders(ctx); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, o.No) != string(StatusCompleted) || f.jobCount(t, "ordering.submit_transfer") != 1 {
		t.Fatal("at confirm+7d the order must complete with exactly one transfer")
	}
}

func TestStep5aSubmitTransferJobsAreUniqueByOrderNo(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026)
	ctx := context.Background()
	queue, err := jobs.NewInsertOnly(f.d, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		args := fulfillment.SubmitTransferArgs{OrderNo: "O-UNIQUE"}
		opts := args.InsertOpts()
		if err := queue.Enqueue(ctx, args, &opts); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.jobCount(t, "ordering.submit_transfer"); got != 1 {
		t.Fatalf("submit_transfer jobs = %d, want 1 (unique by args)", got)
	}
}

func (f *lifecycleFixture) fulfillmentService(t *testing.T) *fulfillment.Service {
	t.Helper()
	return f.fulfillmentServiceWith(t, f.payments)
}

type releaseTrackingPayments struct {
	*payment.Module
	released map[string]bool
}

func (p *releaseTrackingPayments) PaymentsByOrderNos(_ context.Context, orderNos []string) ([]payment.OrderPayment, error) {
	out := make([]payment.OrderPayment, 0, len(orderNos))
	for _, no := range orderNos {
		var at *time.Time
		if p.released[no] {
			released := time.Now()
			at = &released
		}
		out = append(out, payment.OrderPayment{Order: payment.PaymentOrderReceivable{OrderNo: no, ReleasedAt: at}})
	}
	return out, nil
}

func (f *lifecycleFixture) fulfillmentServiceWith(t *testing.T, payments fulfillment.Payments) *fulfillment.Service {
	t.Helper()
	return fulfillment.New(f.fulfillmentDeps(t, payments))
}

func (f *lifecycleFixture) fulfillmentDeps(t *testing.T, payments fulfillment.Payments) fulfillment.Deps {
	t.Helper()
	queue, err := jobs.NewInsertOnly(f.d, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return fulfillment.Deps{
		Logger:   slog.New(slog.DiscardHandler),
		DB:       f.d,
		Calendar: f.calendar,
		Events:   f.bus,
		Jobs:     queue,
		Catalog:  f.catalog,
		Coupon:   f.coupon,
		Payments: payments,
		Pending:  f.ordering.lifecycle,
		NewID:    uuid.NewV7,
		Now: func() time.Time {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.now
		},
	}
}

func TestStep5aCompleteOrderRechecksDeadlineAndOpenAfterSaleUnderLockAndRollsBack(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	svc := f.fulfillmentService(t)
	var voucher ids.VoucherID
	o := f.paidOrder(t, "s5a-lockcheck", &voucher, 2)
	shipped := f.ship(t, o)

	f.setNow(shipped.CompletionDueAt.Add(-time.Nanosecond))
	if err := svc.CompleteOrder(ctx, o.ID); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, o.No) != string(StatusShipped) || f.salesCount(t, o.SkuID) != 0 || f.voucherStatus(t, voucher) != "LOCKED" {
		t.Fatal("an order whose deadline has not passed must not complete or leave side effects")
	}

	f.setNow(shipped.CompletionDueAt)
	if _, err := f.d.Pool().Exec(ctx, `INSERT INTO ordering.return_requests (id, order_id, request_id, status, reason_code, requested_at, respond_due_at) VALUES ($1, $2, gen_random_uuid(), 'REQUESTED', 'OTHER', $3, $3)`, uuid.NewV7(), o.ID, f.now); err != nil {
		t.Fatal(err)
	}
	if err := svc.CompleteOrder(ctx, o.ID); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, o.No) != string(StatusShipped) {
		t.Fatal("an open after-sale found under the order lock must block completion")
	}
	if f.salesCount(t, o.SkuID) != 0 || f.voucherStatus(t, voucher) != "LOCKED" || f.jobCount(t, "ordering.submit_transfer") != 0 {
		t.Fatal("a blocked completion must roll back sales, voucher redemption and the transfer job")
	}
	f.assertLockOrderClean(t)
}

func TestStep5aCompletionDueListExcludesNotDueAndOpenAfterSale(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	o := f.paidOrder(t, "s5a-list", nil, 1)
	blocked := f.paidOrder(t, "s5a-list-blocked", nil, 1)
	returning := f.paidOrder(t, "s5a-list-returning", nil, 1)
	shipped := f.ship(t, o)
	f.ship(t, blocked)
	f.ship(t, returning)
	if _, err := f.d.Pool().Exec(ctx, `INSERT INTO ordering.return_requests (id, order_id, request_id, status, reason_code, requested_at, respond_due_at) VALUES ($1, $2, gen_random_uuid(), 'REQUESTED', 'OTHER', $3, $3)`, uuid.NewV7(), returning.ID, f.now); err != nil {
		t.Fatal(err)
	}
	if _, err := f.d.Pool().Exec(ctx, `INSERT INTO ordering.not_received_reports (id, order_id, request_id, status, reported_at, respond_due_at) VALUES ($1, $2, gen_random_uuid(), 'REPORTED', $3, $3)`, uuid.NewV7(), blocked.ID, f.now); err != nil {
		t.Fatal(err)
	}
	q := store.New(f.d.Pool())
	before := shipped.CompletionDueAt.Add(-time.Nanosecond)
	ids, err := q.ListCompletionDueOrderIDs(ctx, store.ListCompletionDueOrderIDsParams{Now: &before, BatchSize: 100})
	if err != nil || len(ids) != 0 {
		t.Fatalf("before the deadline ids = %v err=%v", ids, err)
	}
	at := shipped.CompletionDueAt
	ids, err = q.ListCompletionDueOrderIDs(ctx, store.ListCompletionDueOrderIDsParams{Now: &at, BatchSize: 100})
	if err != nil || len(ids) != 1 || ids[0] != o.ID {
		t.Fatalf("at the deadline ids = %v err=%v, want only %s", ids, err, o.ID)
	}
}

func TestStep5aCancelOverdueOrderDoesNotCancelBeforeHandlingDue(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	svc := f.fulfillmentService(t)
	o := f.paidOrder(t, "s5a-early-cancel", nil, 1)
	if err := svc.CancelOverdueOrder(ctx, o.ID); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, o.No) != string(StatusPaid) || f.skuStock(t, o.SkuID) != 19 || f.jobCount(t, "ordering.submit_refund") != 0 {
		t.Fatal("an order before handling_due_at must stay PAID with stock and no refund")
	}
}

func TestStep5aShipOrderCarrierRules(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	o := f.paidOrder(t, "s5a-carrier", nil, 1)
	other := "  順豐速運  "
	cases := []struct {
		name string
		in   ShipOrderInput
	}{
		{"unspecified carrier", ShipOrderInput{Carrier: "", TrackingNo: "T"}},
		{"unknown carrier code", ShipOrderInput{Carrier: "FEDEX", TrackingNo: "T"}},
		{"other without name", ShipOrderInput{Carrier: CarrierOther, TrackingNo: "T"}},
		{"other with blank name", ShipOrderInput{Carrier: CarrierOther, CarrierName: "   ", TrackingNo: "T"}},
		{"other with name over 50 runes", ShipOrderInput{Carrier: CarrierOther, CarrierName: strings.Repeat("字", 51), TrackingNo: "T"}},
		{"name given for a listed carrier", ShipOrderInput{Carrier: CarrierBlackCat, CarrierName: "x", TrackingNo: "T"}},
		{"empty tracking number", ShipOrderInput{Carrier: CarrierBlackCat}},
	}
	for _, tc := range cases {
		in := tc.in
		in.StoreID, in.OrderNo = o.StoreID, o.No
		if _, err := f.ordering.ShipOrder(ctx, in); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s: err = %v, want invalid input", tc.name, err)
		}
	}
	if f.orderStatus(t, o.No) != string(StatusPaid) {
		t.Fatal("rejected carrier input must not ship the order")
	}
	if _, err := f.ordering.ShipOrder(ctx, ShipOrderInput{StoreID: o.StoreID, OrderNo: o.No, Carrier: CarrierOther, CarrierName: other, TrackingNo: "  TRK9  "}); err != nil {
		t.Fatal(err)
	}
	var code string
	var name *string
	var tracking string
	if err := f.d.Pool().QueryRow(ctx, `SELECT carrier_code, carrier_name, tracking_no FROM ordering.shipments WHERE order_id = $1`, o.ID).Scan(&code, &name, &tracking); err != nil {
		t.Fatal(err)
	}
	if code != "OTHER" || name == nil || *name != "順豐速運" || tracking != "TRK9" {
		t.Fatalf("stored code=%q name=%v tracking=%q", code, name, tracking)
	}
}

func TestStep5aShipOrderFailsWhenCalendarDoesNotCoverCompletionDeadline(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026)
	f.setNow(time.Date(2026, 11, 2, 8, 0, 0, 0, time.UTC))
	ctx := context.Background()
	o := f.paidOrder(t, "s5a-nocal", nil, 1)
	if _, err := f.d.Pool().Exec(ctx, `UPDATE ordering.order_shipping_profiles SET transit_days_min = 1, transit_days_max = 90 WHERE order_id = $1`, o.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.ordering.ShipOrder(ctx, ShipOrderInput{StoreID: o.StoreID, OrderNo: o.No, Carrier: CarrierBlackCat, TrackingNo: "T"}); err == nil {
		t.Fatal("shipping must fail when the calendar cannot compute the completion deadline")
	}
	if f.orderStatus(t, o.No) != string(StatusPaid) {
		t.Fatal("a failed ship must leave the order PAID")
	}
	var n int
	if err := f.d.Pool().QueryRow(ctx, `SELECT count(*) FROM ordering.shipments WHERE order_id = $1`, o.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("shipments = %d err=%v", n, err)
	}
}

func TestStep5aTwoPartialRefundsSummingToPayableCountAsFullyRefunded(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	captured := f.captureFulfillmentEvents()
	var voucher ids.VoucherID
	o := f.paidOrder(t, "s5a-two-partials", &voucher, 2)
	shipped := f.ship(t, o)
	var payable int64
	if err := f.d.Pool().QueryRow(ctx, `SELECT payable_amount FROM ordering.orders WHERE id = $1`, o.ID).Scan(&payable); err != nil {
		t.Fatal(err)
	}
	if payable < 2 {
		t.Fatalf("fixture payable = %d, need at least 2 to split", payable)
	}
	first := payable / 2
	for i, amount := range []int64{first, payable - first} {
		if _, err := f.d.Pool().Exec(ctx, `INSERT INTO ordering.return_requests (id, order_id, request_id, status, reason_code, requested_at, respond_due_at, received_at, refund_amount, short_refund_reason, closed_at) VALUES ($1, $2, gen_random_uuid(), 'RECEIVED', 'DEFECTIVE', $3, $3, $3, $4, 'partial', $3)`, uuid.NewV7(), o.ID, shipped.ShippedAt.Add(time.Duration(i)*time.Minute), amount); err != nil {
			t.Fatal(err)
		}
	}
	f.setNow(shipped.CompletionDueAt)
	if err := f.ordering.CompleteDueOrders(ctx); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, o.No) != string(StatusCompleted) {
		t.Fatal("order must complete")
	}
	if f.jobCount(t, "ordering.submit_transfer") != 0 {
		t.Fatal("refunds adding up to the payable amount must not enqueue a transfer")
	}
	if f.salesCount(t, o.SkuID) != 0 {
		t.Fatal("refunds adding up to the payable amount must not count sales")
	}
	if st := f.voucherStatus(t, voucher); st != "AVAILABLE" {
		t.Fatalf("voucher status = %s, want AVAILABLE", st)
	}
	if len(captured.completed) != 1 || !captured.completed[0].FullyRefunded {
		t.Fatalf("OrderCompleted = %+v", captured.completed)
	}
}

func TestStep5aResubmitSweepRequeuesCompletedUnreleasedTransfersAfterDiscard(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	tracker := &releaseTrackingPayments{Module: f.payments, released: map[string]bool{}}
	svc := f.fulfillmentServiceWith(t, tracker)

	plain := f.paidOrder(t, "s5a-resubmit-plain", nil, 1)
	released := f.paidOrder(t, "s5a-resubmit-released", nil, 1)
	refunded := f.paidOrder(t, "s5a-resubmit-refunded", nil, 1)
	notCompleted := f.paidOrder(t, "s5a-resubmit-shipped", nil, 1)
	shippedPlain, _, shippedRefunded, _ := f.ship(t, plain), f.ship(t, released), f.ship(t, refunded), f.ship(t, notCompleted)
	var payable int64
	if err := f.d.Pool().QueryRow(ctx, `SELECT payable_amount FROM ordering.orders WHERE id = $1`, refunded.ID).Scan(&payable); err != nil {
		t.Fatal(err)
	}
	if _, err := f.d.Pool().Exec(ctx, `INSERT INTO ordering.return_requests (id, order_id, request_id, status, reason_code, requested_at, respond_due_at, received_at, refund_amount, closed_at) VALUES ($1, $2, gen_random_uuid(), 'RECEIVED', 'DEFECTIVE', $3, $3, $3, $4, $3)`, uuid.NewV7(), refunded.ID, shippedRefunded.ShippedAt, payable); err != nil {
		t.Fatal(err)
	}
	if _, err := f.d.Pool().Exec(ctx, `UPDATE ordering.orders SET completion_due_at = $2 WHERE id = $1`, notCompleted.ID, shippedPlain.CompletionDueAt.Add(1000*24*time.Hour)); err != nil {
		t.Fatal(err)
	}

	f.setNow(shippedPlain.CompletionDueAt)
	if err := svc.CompleteDueOrders(ctx); err != nil {
		t.Fatal(err)
	}
	for _, o := range []fulfillmentOrder{plain, released, refunded} {
		if f.orderStatus(t, o.No) != string(StatusCompleted) {
			t.Fatalf("order %s must be completed", o.No)
		}
	}
	if got := f.jobCount(t, "ordering.submit_transfer"); got != 2 {
		t.Fatalf("transfer jobs after completion = %d, want 2 (refunded order has none)", got)
	}
	if _, err := f.d.Pool().Exec(ctx, `DELETE FROM river.river_job WHERE kind = 'ordering.submit_transfer'`); err != nil {
		t.Fatal(err)
	}
	tracker.released[released.No] = true

	if _, err := svc.ResubmitUnreleasedTransfers(ctx, uuid.Nil()); err != nil {
		t.Fatal(err)
	}
	if got := f.jobCount(t, "ordering.submit_transfer"); got != 0 {
		t.Fatalf("within the grace period nothing may be requeued, got %d jobs", got)
	}

	f.setNow(f.now.Add(fulfillment.TransferResubmitGrace + time.Minute))
	for range 2 {
		if _, err := svc.ResubmitUnreleasedTransfers(ctx, uuid.Nil()); err != nil {
			t.Fatal(err)
		}
	}
	args := f.jobArgsByKind(t, "ordering.submit_transfer")
	if len(args) != 1 || !strings.Contains(string(args[0]), plain.No) {
		t.Fatalf("requeued transfer jobs = %q, want exactly one for %s (not released, not refunded, not still shipped)", args, plain.No)
	}

	if _, err := f.d.Pool().Exec(ctx, `DELETE FROM river.river_job WHERE kind = 'ordering.submit_transfer'`); err != nil {
		t.Fatal(err)
	}
	f.setNow(f.now.Add(100 * 24 * time.Hour))
	if _, err := svc.ResubmitUnreleasedTransfers(ctx, uuid.Nil()); err != nil {
		t.Fatal(err)
	}
	args = f.jobArgsByKind(t, "ordering.submit_transfer")
	if len(args) != 1 || !strings.Contains(string(args[0]), plain.No) {
		t.Fatalf("an order completed over 90 days ago and still unreleased must be requeued, got %q", args)
	}
}
