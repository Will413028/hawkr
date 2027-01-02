//go:build integration

package ordering

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/fulfillment"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/lifecycle"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type refundPayments struct {
	*payment.Module
	mu       sync.Mutex
	statuses map[string]payment.PaymentRefundStatus
	amounts  map[string]int64
	paid     []payment.OrderPayment
	asked    [][]string
	created  []payment.RefundRequest
}

func (p *refundPayments) RefundsByRequestKeys(_ context.Context, keys []string) ([]payment.PaymentRefund, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked = append(p.asked, slices.Clone(keys))
	var out []payment.PaymentRefund
	for _, k := range keys {
		if st, ok := p.statuses[k]; ok {
			out = append(out, payment.PaymentRefund{RequestKey: k, Status: st, Amount: p.amounts[k]})
		}
	}
	return out, nil
}

func (p *refundPayments) PaymentsByOrderNos(context.Context, []string) ([]payment.OrderPayment, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.paid), nil
}

func (p *refundPayments) CreatePaymentRefund(_ context.Context, in payment.RefundRequest) (payment.PaymentRefund, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.created = append(p.created, in)
	return payment.PaymentRefund{RequestKey: in.RequestKey}, nil
}

func (f *lifecycleFixture) cancellationRows(t *testing.T, orderID ids.OrderID) (n int, role, reason, remark string) {
	t.Helper()
	if err := f.d.Pool().QueryRow(context.Background(), `SELECT count(*), COALESCE(max(role), ''), COALESCE(max(reason_code), ''), COALESCE(max(remark), '') FROM ordering.cancellations WHERE order_id = $1`, orderID).Scan(&n, &role, &reason, &remark); err != nil {
		t.Fatal(err)
	}
	return n, role, reason, remark
}

func (f *lifecycleFixture) cancelEvents(orderNo string) []OrderCancelled {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []OrderCancelled
	for _, e := range f.cancels {
		if e.OrderNo == orderNo {
			out = append(out, e)
		}
	}
	return out
}

func (f *lifecycleFixture) quoteOrder(t *testing.T, key string) fulfillmentOrder {
	t.Helper()
	ctx := context.Background()
	storeID, _, _ := f.createStoreAndProduct(t, key+"-seller", "店-"+key, "商品-"+key, 500, 20)
	buyerOwner := f.newBuyer(t, key+"-buyer")
	var res AcceptanceOrderResult
	if err := f.d.InTx(ctx, func(ctx context.Context) error {
		var err error
		res, err = f.ordering.CreateFromAcceptance(ctx, AcceptanceOrderInput{
			AcceptanceID: ids.New[ids.QuoteAcceptanceID](uuid.NewV7), BuyerID: buyerOwner.BuyerID, StoreID: storeID, Currency: "TWD",
			GoodsAmount: 900, ShippingAmount: 60, DealPrice: 960,
			Recipient:    ShippingRecipient{ReceiverName: "王小明", ReceiverPhone: "0912345678", Destination: checkoutTWDest()},
			HandlingDays: 3, ProductTitle: "訂製品", Quantity: 1, Unit: "PIECE", AcceptedAt: f.now,
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	f.payOnly(t, CreatedOrder{OrderNo: res.OrderNo, PayableAmount: res.PayableAmount})
	var id ids.OrderID
	if err := f.d.Pool().QueryRow(ctx, `SELECT id FROM ordering.orders WHERE order_no = $1`, res.OrderNo).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return fulfillmentOrder{No: res.OrderNo, ID: id, StoreID: storeID, Owner: buyerOwner, Amount: res.PayableAmount}
}

func TestStep10BuyerCancelsEveryPendingOrderOfTheCheckout(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	res, storeA, storeB := f.twoStoreCheckout(t, "s10-group")
	ordA, ordB := orderByStore(t, res.Orders, storeA), orderByStore(t, res.Orders, storeB)
	owner := f.orderOwner(t, ordA.OrderNo)
	want := []string{ordA.OrderNo, ordB.OrderNo}
	slices.Sort(want)

	first, err := f.ordering.CancelOrder(ctx, owner, ordA.OrderNo)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(first.CancelledOrderNos, want) || first.Status != StatusCancelled {
		t.Fatalf("result = %+v, want both orders", first)
	}
	again, err := f.ordering.CancelOrder(ctx, owner, ordA.OrderNo)
	if err != nil || !slices.Equal(again.CancelledOrderNos, want) || !again.CancelledAt.Equal(first.CancelledAt) {
		t.Fatalf("replay = %+v err=%v, want the first result", again, err)
	}
	for _, o := range []CreatedOrder{ordA, ordB} {
		if n, role, reason, _ := f.cancellationRows(t, o.OrderID); n != 1 || role != "BUYER" || reason != "BUYER_REQUESTED" {
			t.Fatalf("%s cancellation = %d %q %q", o.OrderNo, n, role, reason)
		}
		events := f.cancelEvents(o.OrderNo)
		if len(events) != 1 || events[0].Paid || events[0].ReasonCode != CancelReasonBuyerRequested {
			t.Fatalf("%s events = %+v, want one unpaid cancellation", o.OrderNo, events)
		}
	}
	if got := f.jobCount(t, "ordering.submit_refund"); got != 0 {
		t.Fatalf("refund jobs = %d, want 0", got)
	}
	f.assertLockOrderClean(t)
}

func TestStep10BuyerCancelsAPaidOrderRestoringStockAndVoucherWithOneRefund(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	var voucher ids.VoucherID
	o := f.paidOrder(t, "s10-paid", &voucher, 2)

	first, err := f.ordering.CancelOrder(ctx, o.Owner.BuyerID, o.No)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(first.CancelledOrderNos, []string{o.No}) {
		t.Fatalf("cancelled = %v", first.CancelledOrderNos)
	}
	if got := f.skuStock(t, o.SkuID); got != 20 {
		t.Fatalf("stock = %d, want 20 restored", got)
	}
	if st := f.voucherStatus(t, voucher); st != "AVAILABLE" {
		t.Fatalf("voucher = %s, want AVAILABLE", st)
	}
	if _, role, reason, _ := f.cancellationRows(t, o.ID); role != "BUYER" || reason != "BUYER_REQUESTED" || f.cancelEvents(o.No)[0].ReasonCode != CancelReasonBuyerRequested {
		t.Fatalf("paid cancellation = %q %q", role, reason)
	}
	again, err := f.ordering.CancelOrder(ctx, o.Owner.BuyerID, o.No)
	if err != nil || !again.CancelledAt.Equal(first.CancelledAt) {
		t.Fatalf("replay = %+v err=%v", again, err)
	}
	refunds := f.jobArgsByKind(t, "ordering.submit_refund")
	if len(refunds) != 1 || len(f.cancelEvents(o.No)) != 1 || !f.cancelEvents(o.No)[0].Paid || f.cancelEvents(o.No)[0].RefundAmount != o.Amount {
		t.Fatalf("refund jobs = %d events = %+v, want one of each", len(refunds), f.cancelEvents(o.No))
	}
	var args lifecycle.SubmitRefundArgs
	if err := json.Unmarshal(refunds[0], &args); err != nil {
		t.Fatal(err)
	}
	var cancellationID ids.CancellationID
	if err := f.d.Pool().QueryRow(ctx, `SELECT id FROM ordering.cancellations WHERE order_id = $1`, o.ID).Scan(&cancellationID); err != nil {
		t.Fatal(err)
	}
	if args.OrderNo != o.No || args.Amount != o.Amount || args.RequestKey != "cancel:"+cancellationID.String() {
		t.Fatalf("refund args = %+v", args)
	}
	payments := &refundPayments{Module: f.payments}
	f.ordering.lifecycle = f.lifecycleServiceWith(t, payments)
	for range 2 {
		if err := f.ordering.lifecycle.SubmitRefund(ctx, args); err != nil {
			t.Fatal(err)
		}
	}
	if len(payments.created) != 2 || payments.created[0] != payments.created[1] || payments.created[0].RequestKey != args.RequestKey {
		t.Fatalf("rerun requests = %+v, want the same request key both times", payments.created)
	}
	if _, err := f.ordering.CancelSellerOrder(ctx, CancelSellerOrderInput{StoreID: o.StoreID, OrderNo: o.No, Remark: "缺貨"}); reasonOfErr(err) != "ORDER_STATUS_INVALID" {
		t.Fatalf("seller cancel after buyer cancel = %v", err)
	}
	f.assertLockOrderClean(t)
}

func TestStep10PaidQuoteOrderIsCancelledBySellerOnly(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	o := f.quoteOrder(t, "s10-quote")

	_, err := f.ordering.CancelOrder(ctx, o.Owner.BuyerID, o.No)
	if reasonOfErr(err) != "QUOTE_ORDER_CANCEL_BY_SELLER_ONLY" {
		t.Fatalf("buyer cancel of paid quote order = %v", err)
	}
	if f.orderStatus(t, o.No) != string(StatusPaid) || f.jobCount(t, "ordering.submit_refund") != 0 {
		t.Fatal("a refused cancellation must leave the order PAID without a refund")
	}
	first, err := f.ordering.CancelSellerOrder(ctx, CancelSellerOrderInput{StoreID: o.StoreID, OrderNo: o.No, Remark: "  做不出來  "})
	if err != nil {
		t.Fatal(err)
	}
	if n, role, reason, remark := f.cancellationRows(t, o.ID); n != 1 || role != "SELLER" || reason != "SELLER_CANCELLED" || remark != "做不出來" {
		t.Fatalf("cancellation = %d %q %q %q", n, role, reason, remark)
	}
	again, err := f.ordering.CancelSellerOrder(ctx, CancelSellerOrderInput{StoreID: o.StoreID, OrderNo: o.No, Remark: "另一個理由"})
	if reasonOfErr(err) != "ORDER_STATUS_INVALID" || first.CancelledAt.IsZero() {
		t.Fatalf("second cancellation = %+v err=%v", again, err)
	}
	if _, _, _, remark := f.cancellationRows(t, o.ID); remark != "做不出來" || f.jobCount(t, "ordering.submit_refund") != 1 || len(f.cancelEvents(o.No)) != 1 {
		t.Fatalf("replay changed something: remark=%q", remark)
	}
	if _, err := f.ordering.CancelOrder(ctx, o.Owner.BuyerID, o.No); reasonOfErr(err) != "ORDER_STATUS_INVALID" {
		t.Fatalf("buyer cancel after seller cancel = %v", err)
	}
}

func TestStep10ShippedAndCompletedOrdersCannotBeCancelledAndStrangersSeeNotFound(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	o := f.paidOrder(t, "s10-shipped", nil, 1)
	other := f.paidOrder(t, "s10-other", nil, 1)

	if _, err := f.ordering.CancelOrder(ctx, other.Owner.BuyerID, o.No); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("another buyer = %v", err)
	}
	if _, err := f.ordering.CancelSellerOrder(ctx, CancelSellerOrderInput{StoreID: other.StoreID, OrderNo: o.No, Remark: "缺貨"}); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("another store = %v", err)
	}
	shipped := f.ship(t, o)
	for _, at := range []string{"SHIPPED", "COMPLETED"} {
		if _, err := f.ordering.CancelOrder(ctx, o.Owner.BuyerID, o.No); reasonOfErr(err) != "ORDER_STATUS_INVALID" {
			t.Fatalf("buyer cancel of %s = %v", at, err)
		}
		if _, err := f.ordering.CancelSellerOrder(ctx, CancelSellerOrderInput{StoreID: o.StoreID, OrderNo: o.No, Remark: "缺貨"}); reasonOfErr(err) != "ORDER_STATUS_INVALID" {
			t.Fatalf("seller cancel of %s = %v", at, err)
		}
		if f.orderStatus(t, o.No) != at {
			t.Fatalf("status = %s, want %s", f.orderStatus(t, o.No), at)
		}
		f.setNow(shipped.CompletionDueAt)
		if err := f.ordering.CompleteDueOrders(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if f.jobCount(t, "ordering.submit_refund") != 0 || f.skuStock(t, o.SkuID) != 19 {
		t.Fatal("a refused cancellation must not refund or restore stock")
	}
}

func TestStep10CancellationRacingShipmentLetsExactlyOneWin(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	for i := range 8 {
		o := f.paidOrder(t, "s10-race-"+string(rune('a'+i)), nil, 1)
		var cancelErr, shipErr error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, cancelErr = f.ordering.CancelOrder(ctx, o.Owner.BuyerID, o.No)
		}()
		go func() {
			defer wg.Done()
			_, shipErr = f.ordering.ShipOrder(ctx, ShipOrderInput{StoreID: o.StoreID, OrderNo: o.No, Carrier: CarrierBlackCat, TrackingNo: "T"})
		}()
		wg.Wait()
		if (cancelErr == nil) == (shipErr == nil) {
			t.Fatalf("cancel=%v ship=%v, want exactly one success", cancelErr, shipErr)
		}
		loser := cmp.Or(cancelErr, shipErr)
		if reasonOfErr(loser) != "ORDER_STATUS_INVALID" {
			t.Fatalf("loser = %v", loser)
		}
		status, stock := f.orderStatus(t, o.No), f.skuStock(t, o.SkuID)
		if cancelErr == nil && (status != string(StatusCancelled) || stock != 20) || shipErr == nil && (status != string(StatusShipped) || stock != 19) {
			t.Fatalf("status=%s stock=%d cancel=%v ship=%v", status, stock, cancelErr, shipErr)
		}
	}
}

func TestStep10OrderShippedAfterTheReadIsNotCancelled(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	for _, side := range []string{"buyer", "seller"} {
		o := f.paidOrder(t, "s10-late-"+side, nil, 1)
		deps := f.fulfillmentDeps(t, f.payments)
		now := f.now
		var once sync.Once
		var shipErr error
		deps.Now = func() time.Time {
			once.Do(func() {
				_, shipErr = f.ordering.ShipOrder(ctx, ShipOrderInput{StoreID: o.StoreID, OrderNo: o.No, Carrier: CarrierBlackCat, TrackingNo: "T"})
			})
			return now
		}
		svc := fulfillment.New(deps)
		var err error
		if side == "buyer" {
			_, err = svc.CancelOrder(ctx, o.Owner.BuyerID, o.No)
		} else {
			_, err = svc.CancelSellerOrder(ctx, CancelSellerOrderInput{StoreID: o.StoreID, OrderNo: o.No, Remark: "缺貨"})
		}
		if shipErr != nil {
			t.Fatal(shipErr)
		}
		if reasonOfErr(err) != "ORDER_STATUS_INVALID" {
			t.Errorf("%s cancel after shipment = %v", side, err)
		}
		if status, stock := f.orderStatus(t, o.No), f.skuStock(t, o.SkuID); status != string(StatusShipped) || stock != 19 {
			t.Errorf("%s: status=%s stock=%d", side, status, stock)
		}
	}
	if got := f.jobCount(t, "ordering.submit_refund"); got != 0 {
		t.Errorf("refund jobs = %d, want 0", got)
	}
}

func TestStep10ZeroAmountCancellationEnqueuesNoRefund(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	res, zeroStore, _ := f.zeroYuanWithPendingSibling(t, "s10-zero")
	zero := orderByStore(t, res.Orders, zeroStore)

	if _, err := f.ordering.CancelOrder(ctx, f.orderOwner(t, zero.OrderNo), zero.OrderNo); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, zero.OrderNo) != string(StatusCancelled) || f.jobCount(t, "ordering.submit_refund") != 0 {
		t.Fatal("a zero amount order is cancelled without a refund job")
	}
	if events := f.cancelEvents(zero.OrderNo); len(events) != 1 || events[0].RefundAmount != 0 {
		t.Fatalf("events = %+v, want no refund amount", events)
	}
}

func TestStep10RefundStateIsReadFromPaymentInOneBatch(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	orders := []fulfillmentOrder{f.paidOrder(t, "s10-ref-a", nil, 1), f.paidOrder(t, "s10-ref-b", nil, 1), f.paidOrder(t, "s10-ref-c", nil, 1)}
	open := f.paidOrder(t, "s10-ref-open", nil, 1)
	payments := &refundPayments{Module: f.payments, statuses: map[string]payment.PaymentRefundStatus{}, amounts: map[string]int64{}}
	svc := f.fulfillmentServiceWith(t, payments)
	keys := make([]string, len(orders))
	for i, o := range orders {
		if _, err := svc.CancelOrder(ctx, o.Owner.BuyerID, o.No); err != nil {
			t.Fatal(err)
		}
		var id uuid.UUID
		if err := f.d.Pool().QueryRow(ctx, `SELECT id FROM ordering.cancellations WHERE order_id = $1`, o.ID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		keys[i] = "cancel:" + id.String()
	}
	payments.amounts[keys[1]], payments.amounts[keys[2]] = orders[1].Amount, orders[2].Amount
	payments.statuses[keys[1]] = payment.RefundSucceeded
	payments.statuses[keys[2]] = payment.RefundNeedsAction
	var views []Order
	for _, o := range append(orders, open) {
		d, err := f.ordering.BuyerOrderView(ctx, o.Owner.BuyerID, o.No)
		if err != nil {
			t.Fatal(err)
		}
		views = append(views, d.Order)
	}
	got, err := svc.OrderRefunds(ctx, views)
	if err != nil {
		t.Fatal(err)
	}
	want := []RefundState{RefundStateInProgress, RefundStateRefunded, RefundStateNotCompleted}
	for i, o := range orders {
		if len(got[o.ID]) != 1 || got[o.ID][0].State != want[i] || got[o.ID][0].Amount != o.Amount {
			t.Errorf("order %d refund = %+v, want %s %d", i, got[o.ID], want[i], o.Amount)
		}
	}
	if _, ok := got[open.ID]; ok || len(got) != 3 {
		t.Errorf("refunds = %+v, want only the cancelled orders", got)
	}
	if len(payments.asked) != 1 || len(payments.asked[0]) != 3 {
		t.Errorf("payment reads = %v, want one batch of three", payments.asked)
	}
}

func TestStep10PaymentArrivingAfterTheBuyerCancelledShowsTheRefund(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	res, storeA, _ := f.twoStoreCheckout(t, "s10-late-pay")
	ord := orderByStore(t, res.Orders, storeA)
	owner := f.orderOwner(t, ord.OrderNo)
	if _, err := f.ordering.CancelOrder(ctx, owner, ord.OrderNo); err != nil {
		t.Fatal(err)
	}
	payments := &refundPayments{Module: f.payments, statuses: map[string]payment.PaymentRefundStatus{}, amounts: map[string]int64{}}
	svc := f.fulfillmentServiceWith(t, payments)
	refundOf := func() (OrderRefund, bool) {
		t.Helper()
		d, err := f.ordering.BuyerOrderView(ctx, owner, ord.OrderNo)
		if err != nil {
			t.Fatal(err)
		}
		got, err := svc.OrderRefunds(ctx, []Order{d.Order})
		if err != nil {
			t.Fatal(err)
		}
		if len(got[ord.OrderID]) != 1 {
			return OrderRefund{}, false
		}
		return got[ord.OrderID][0], true
	}
	if r, ok := refundOf(); ok {
		t.Fatalf("refund without a payment = %+v", r)
	}

	paymentID := ids.New[ids.PaymentID](uuid.NewV7)
	if err := publishInTx(ctx, f.d, f.bus, payment.PaymentChanged{
		PaymentID: paymentID, Status: payment.PaymentSucceeded, PaidAt: new(f.now),
		Orders: []payment.PaymentOrderReceivable{{OrderNo: ord.OrderNo, Amount: ord.PayableAmount, Currency: "TWD"}},
	}); err != nil {
		t.Fatal(err)
	}
	payments.paid = []payment.OrderPayment{{
		Payment: payment.Payment{ID: paymentID, Status: payment.PaymentSucceeded},
		Order:   payment.PaymentOrderReceivable{OrderNo: ord.OrderNo, Amount: ord.PayableAmount},
	}}
	jobsQueued := f.jobArgsByKind(t, "ordering.submit_refund")
	if len(jobsQueued) != 1 {
		t.Fatalf("refund jobs = %d, want 1", len(jobsQueued))
	}
	var args lifecycle.SubmitRefundArgs
	if err := json.Unmarshal(jobsQueued[0], &args); err != nil {
		t.Fatal(err)
	}
	if r, ok := refundOf(); !ok || r.State != RefundStateInProgress || r.Amount != ord.PayableAmount {
		t.Fatalf("refund before it exists = %+v %v", r, ok)
	}
	payments.statuses[args.RequestKey], payments.amounts[args.RequestKey] = payment.RefundSucceeded, args.Amount
	if r, ok := refundOf(); !ok || r.State != RefundStateRefunded || r.Amount != ord.PayableAmount {
		t.Fatalf("refund after it succeeded = %+v %v", r, ok)
	}
}

func (f *lifecycleFixture) orderOwner(t *testing.T, orderNo string) ids.BuyerID {
	t.Helper()
	var buyerID ids.BuyerID
	if err := f.d.Pool().QueryRow(context.Background(), `SELECT buyer_id FROM ordering.orders WHERE order_no = $1`, orderNo).Scan(&buyerID); err != nil {
		t.Fatal(err)
	}
	return buyerID
}

func (f *lifecycleFixture) lifecycleServiceWith(t *testing.T, payments lifecycle.Payments) *lifecycle.Service {
	t.Helper()
	queue, err := jobs.NewInsertOnly(f.d, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return lifecycle.New(lifecycle.Deps{
		Logger: slog.New(slog.DiscardHandler),
		DB:     f.d, Events: f.bus, Jobs: queue, Calendar: f.calendar, Catalog: f.catalog, Coupon: f.coupon,
		Payments: payments, NewID: uuid.NewV7, Now: func() time.Time { return f.now },
	})
}
