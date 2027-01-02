//go:build integration

package ordering

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/fulfillment"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

type groupCapture struct {
	mu      sync.Mutex
	paid    []CheckoutPaid
	dueSoon []OrderHandlingDueSoon
	cancels []OrderCancelled
}

func (c *groupCapture) paidEvents() []CheckoutPaid {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.paid)
}

func (c *groupCapture) dueSoonEvents() []OrderHandlingDueSoon {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.dueSoon)
}

func (f *lifecycleFixture) captureGroupEvents() *groupCapture {
	c := &groupCapture{}
	events.Subscribe(f.bus, func(_ context.Context, e CheckoutPaid) error {
		c.mu.Lock()
		c.paid = append(c.paid, e)
		c.mu.Unlock()
		return nil
	})
	events.Subscribe(f.bus, func(_ context.Context, e OrderHandlingDueSoon) error {
		c.mu.Lock()
		c.dueSoon = append(c.dueSoon, e)
		c.mu.Unlock()
		return nil
	})
	events.Subscribe(f.bus, func(_ context.Context, e OrderCancelled) error {
		c.mu.Lock()
		c.cancels = append(c.cancels, e)
		c.mu.Unlock()
		return nil
	})
	return c
}

func (f *lifecycleFixture) twoStoreCheckout(t *testing.T, key string) (res ConfirmCheckoutResult, storeA, storeB ids.StoreID) {
	t.Helper()
	storeA, skuA, optA := f.createStoreAndProduct(t, key+"-a", "店A-"+key, "品A-"+key, 200, 20)
	storeB, skuB, optB := f.createStoreAndProduct(t, key+"-b", "店B-"+key, "品B-"+key, 400, 20)
	owner := f.newBuyer(t, key+"-buyer")
	res, err := f.ordering.ConfirmCheckout(context.Background(), ConfirmCheckoutInput{
		Owner:          owner,
		IdempotencyKey: key,
		Items: []CheckoutItemInput{
			{SkuID: skuA, Quantity: 1, ExpectedUnitPrice: 200, ExpectedCurrency: "TWD"},
			{SkuID: skuB, Quantity: 1, ExpectedUnitPrice: 400, ExpectedCurrency: "TWD"},
		},
		ReceiverName:  "王小明",
		ReceiverPhone: "0912345678",
		Destination:   checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{
			{StoreID: storeA, ShippingOptionHandle: optA, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"},
			{StoreID: storeB, ShippingOptionHandle: optB, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return res, storeA, storeB
}

func (f *lifecycleFixture) payOnly(t *testing.T, o CreatedOrder) {
	t.Helper()
	if err := publishInTx(context.Background(), f.d, f.bus, payment.PaymentChanged{
		PaymentID: ids.New[ids.PaymentID](uuid.NewV7),
		Status:    payment.PaymentSucceeded, PaidAt: new(f.now),
		Orders: []payment.PaymentOrderReceivable{{OrderNo: o.OrderNo, Amount: o.PayableAmount, Currency: "TWD"}},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestStep5bCheckoutPaidFiresOnlyWhenTheLastOrderOfTheGroupIsPaid(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	c := f.captureGroupEvents()
	res, storeA, storeB := f.twoStoreCheckout(t, "s5b-group")
	ordA, ordB := orderByStore(t, res.Orders, storeA), orderByStore(t, res.Orders, storeB)

	f.payOnly(t, ordA)
	if got := c.paidEvents(); len(got) != 0 {
		t.Fatalf("one order of two paid, CheckoutPaid fired: %+v", got)
	}
	f.payOnly(t, ordB)
	got := c.paidEvents()
	if len(got) != 1 {
		t.Fatalf("CheckoutPaid events = %d, want 1", len(got))
	}
	want := []string{ordA.OrderNo, ordB.OrderNo}
	slices.Sort(want)
	if got[0].CheckoutID != res.CheckoutID || got[0].BuyerID.IsZero() || !slices.Equal(got[0].OrderNos, want) || len(got[0].OrderIDs) != 2 || got[0].PayableTotal != res.PayableTotal || got[0].Currency != "TWD" {
		t.Fatalf("CheckoutPaid = %+v, want the two orders of checkout %s", got[0], res.CheckoutID)
	}
	f.payOnly(t, ordB)
	if n := len(c.paidEvents()); n != 1 {
		t.Fatalf("a replayed payment must not fire CheckoutPaid again, got %d events", n)
	}
	stores := f.workspace.Stores()
	if !slices.Contains(stores, storeA) || !slices.Contains(stores, storeB) {
		t.Fatalf("seller workspace signals = %v, want both stores", stores)
	}
	f.assertLockOrderClean(t)
}

func TestStep5bConcurrentPaymentsOfTheLastTwoOrdersFireCheckoutPaidExactlyOnce(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	c := f.captureGroupEvents()
	for round := range 8 {
		res, _, _ := f.twoStoreCheckout(t, "s5b-race-"+string(rune('a'+round)))
		start := make(chan struct{})
		var wg sync.WaitGroup
		errs := make(chan error, len(res.Orders))
		for _, o := range res.Orders {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				errs <- publishInTx(context.Background(), f.d, f.bus, payment.PaymentChanged{
					PaymentID: ids.New[ids.PaymentID](uuid.NewV7),
					Status:    payment.PaymentSucceeded, PaidAt: new(f.now),
					Orders: []payment.PaymentOrderReceivable{{OrderNo: o.OrderNo, Amount: o.PayableAmount, Currency: "TWD"}},
				})
			}()
		}
		close(start)
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
		n := 0
		for _, e := range c.paidEvents() {
			if e.CheckoutID == res.CheckoutID {
				n++
				if len(e.OrderNos) != 2 {
					t.Fatalf("round %d: CheckoutPaid must list both orders, got %+v", round, e)
				}
			}
		}
		if n != 1 {
			t.Fatalf("round %d: CheckoutPaid fired %d times for one group, want exactly 1", round, n)
		}
	}
	f.assertLockOrderClean(t)
}

func TestStep5bZeroYuanGroupFiresAtConfirmAndAMixedGroupFiresWhenThePayableOrderIsPaid(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	c := f.captureGroupEvents()
	owner := f.newBuyer(t, "s5b-zero-buyer")

	storeZ, skuZ, optZ := f.createStoreAndProduct(t, "s5b-zero", "免運店", "品Z", 300, 5)
	f.setZeroShipping(t, storeZ, optZ)
	voucherZ := f.claimStoreVoucher(t, storeZ, owner.BuyerID, 300, 0)
	only, err := f.ordering.ConfirmCheckout(ctx, ConfirmCheckoutInput{
		Owner: owner, IdempotencyKey: "s5b-zero-only",
		Items:         []CheckoutItemInput{{SkuID: skuZ, Quantity: 1, ExpectedUnitPrice: 300, ExpectedCurrency: "TWD"}},
		VoucherID:     &voucherZ,
		ReceiverName:  "王小明",
		ReceiverPhone: "0912345678",
		Destination:   checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{
			{StoreID: storeZ, ShippingOptionHandle: optZ, ExpectedShippingFee: 0, ExpectedShippingCurrency: "TWD"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := c.paidEvents(); len(got) != 1 || got[0].CheckoutID != only.CheckoutID || !slices.Equal(got[0].OrderNos, []string{only.Orders[0].OrderNo}) {
		t.Fatalf("a group of only zero-yuan orders must fire CheckoutPaid at confirm, got %+v", got)
	}

	storeB, skuB, optB := f.createStoreAndProduct(t, "s5b-zero-b", "店B", "品B", 700, 5)
	voucherZ2 := f.claimStoreVoucher(t, storeZ, owner.BuyerID, 300, 0)
	mixed, err := f.ordering.ConfirmCheckout(ctx, ConfirmCheckoutInput{
		Owner: owner, IdempotencyKey: "s5b-zero-mixed",
		Items: []CheckoutItemInput{
			{SkuID: skuZ, Quantity: 1, ExpectedUnitPrice: 300, ExpectedCurrency: "TWD"},
			{SkuID: skuB, Quantity: 1, ExpectedUnitPrice: 700, ExpectedCurrency: "TWD"},
		},
		VoucherID:     &voucherZ2,
		ReceiverName:  "王小明",
		ReceiverPhone: "0912345678",
		Destination:   checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{
			{StoreID: storeZ, ShippingOptionHandle: optZ, ExpectedShippingFee: 0, ExpectedShippingCurrency: "TWD"},
			{StoreID: storeB, ShippingOptionHandle: optB, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(c.paidEvents()); n != 1 {
		t.Fatalf("a mixed group must not fire at confirm, events = %d", n)
	}
	f.payOnly(t, orderByStore(t, mixed.Orders, storeB))
	got := c.paidEvents()
	if len(got) != 2 || got[1].CheckoutID != mixed.CheckoutID || len(got[1].OrderNos) != 2 {
		t.Fatalf("a mixed group fires once the payable order is paid and lists both orders, got %+v", got)
	}
	f.assertLockOrderClean(t)
}

func TestStep5bCancelledOrdersDoNotCountAndAnAllCancelledGroupNeverFires(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	c := f.captureGroupEvents()
	res, storeA, storeB := f.twoStoreCheckout(t, "s5b-cancelled")
	ordA, ordB := orderByStore(t, res.Orders, storeA), orderByStore(t, res.Orders, storeB)
	if _, err := f.d.Pool().Exec(ctx, `UPDATE ordering.orders SET status = 'CANCELLED', cancelled_at = $1 WHERE order_no = $2`, f.now, ordB.OrderNo); err != nil {
		t.Fatal(err)
	}
	f.payOnly(t, ordA)
	got := c.paidEvents()
	if len(got) != 1 || !slices.Equal(got[0].OrderNos, []string{ordA.OrderNo}) {
		t.Fatalf("a cancelled sibling must not block or appear in CheckoutPaid, got %+v", got)
	}

	res2, storeC, storeD := f.twoStoreCheckout(t, "s5b-allcancelled")
	for _, o := range res2.Orders {
		if _, err := f.d.Pool().Exec(ctx, `UPDATE ordering.orders SET status = 'CANCELLED', cancelled_at = $1 WHERE order_no = $2`, f.now, o.OrderNo); err != nil {
			t.Fatal(err)
		}
	}
	f.payOnly(t, orderByStore(t, res2.Orders, storeC))
	f.payOnly(t, orderByStore(t, res2.Orders, storeD))
	if n := len(c.paidEvents()); n != 1 {
		t.Fatalf("a group with every order cancelled must never fire CheckoutPaid, events = %d", n)
	}
}

func TestStep5bTransitionsThatChangeTheSellerOrderListSignalTheWorkspace(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	f.captureFulfillmentEvents()
	c := f.captureGroupEvents()
	svc := f.fulfillmentService(t)

	paid := f.paidOrder(t, "s5b-ws-paid", nil, 1)
	if !slices.Contains(f.workspace.Stores(), paid.StoreID) {
		t.Fatalf("payment must signal the seller workspace, got %v", f.workspace.Stores())
	}
	shipped := f.paidOrder(t, "s5b-ws-ship", nil, 1)
	before := len(f.workspace.Stores())
	f.ship(t, shipped)
	if len(f.workspace.Stores()) != before+1 {
		t.Fatalf("shipping must signal once, signals %d -> %d", before, len(f.workspace.Stores()))
	}
	before = len(f.workspace.Stores())
	receipt, err := f.ordering.ConfirmReceipt(ctx, shipped.Owner.BuyerID, shipped.No)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.workspace.Stores()) != before+1 {
		t.Fatalf("confirming receipt must signal once, signals %d -> %d", before, len(f.workspace.Stores()))
	}
	before = len(f.workspace.Stores())
	f.setNow(receipt.CompletionDueAt)
	if err := svc.CompleteOrder(ctx, shipped.ID); err != nil {
		t.Fatal(err)
	}
	if len(f.workspace.Stores()) != before+1 {
		t.Fatalf("completion must signal once, signals %d -> %d", before, len(f.workspace.Stores()))
	}

	overdue := f.paidOrder(t, "s5b-ws-overdue", nil, 1)
	due := f.timeColumn(t, overdue.No, "handling_due_at")
	f.setNow(*due)
	before = len(f.workspace.Stores())
	if err := svc.CancelOverdueOrder(ctx, overdue.ID); err != nil {
		t.Fatal(err)
	}
	if len(f.workspace.Stores()) != before+1 {
		t.Fatalf("overdue cancellation must signal once, signals %d -> %d", before, len(f.workspace.Stores()))
	}
	var cancelled *OrderCancelled
	c.mu.Lock()
	for i := range c.cancels {
		if c.cancels[i].OrderNo == overdue.No {
			cancelled = &c.cancels[i]
		}
	}
	c.mu.Unlock()
	if cancelled == nil || !slices.Equal(cancelled.GroupOrderNos, []string{overdue.No}) || cancelled.ReasonCode != CancelReasonHandlingOverdue || cancelled.SuspensionEventID != nil {
		t.Fatalf("overdue cancellation event = %+v", cancelled)
	}
}

func TestStep5bHandlingDueSoonFiresOneBusinessDayBeforeTheDeadlineAndOnlyOnce(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	c := f.captureGroupEvents()
	o := f.paidOrder(t, "s5b-warn", nil, 1)

	var paidAt, dueAt time.Time
	var days int32
	if err := f.d.Pool().QueryRow(ctx, `SELECT paid_at, handling_due_at, handling_days FROM ordering.orders WHERE order_no = $1`, o.No).Scan(&paidAt, &dueAt, &days); err != nil {
		t.Fatal(err)
	}
	cal, err := f.calendar.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	warnAt, ok := model.HandlingWarningAt(cal, paidAt, dueAt)
	if !ok || !warnAt.Before(dueAt) {
		t.Fatalf("warning time %v (ok=%v) must exist and precede handling_due_at %v", warnAt, ok, dueAt)
	}

	f.setNow(warnAt.Add(-time.Nanosecond))
	if err := f.ordering.WarnHandlingDue(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(c.dueSoonEvents()); n != 0 {
		t.Fatalf("warning sent one instant before the mark: %d events", n)
	}

	f.setNow(warnAt)
	if err := f.ordering.WarnHandlingDue(ctx); err != nil {
		t.Fatal(err)
	}
	got := c.dueSoonEvents()
	if len(got) != 1 || got[0].OrderNo != o.No || got[0].StoreID != o.StoreID || !got[0].HandlingDueAt.Equal(dueAt) || !got[0].WarnAt.Equal(warnAt) {
		t.Fatalf("warning at the mark = %+v, want exactly one for %s with WarnAt %v", got, o.No, warnAt)
	}

	if err := f.ordering.WarnHandlingDue(ctx); err != nil {
		t.Fatal(err)
	}
	f.setNow(warnAt.Add(time.Hour))
	if err := f.ordering.WarnHandlingDue(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(c.dueSoonEvents()); n != 1 {
		t.Fatalf("a rerun must not resend the warning, events = %d", n)
	}
}

func TestStep5bHandlingDueSoonSkipsShippedAndCancelledOrders(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	f.captureFulfillmentEvents()
	c := f.captureGroupEvents()
	shipped := f.paidOrder(t, "s5b-warn-shipped", nil, 1)
	f.ship(t, shipped)
	f.setNow(*f.timeColumn(t, shipped.No, "handling_due_at"))
	if err := f.ordering.WarnHandlingDue(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(c.dueSoonEvents()); n != 0 {
		t.Fatalf("shipped orders are never warned, events = %d", n)
	}
}

func TestStep5bSuspensionCancellationCarriesTheSuspensionIdentityAndEveryGroupOrder(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	c := f.captureGroupEvents()
	res, storeA, _ := f.twoStoreCheckout(t, "s5b-susp")
	suspension := uuid.NewV7()
	if err := f.ordering.CancelStorePendingOrders(ctx, storeA, suspension); err != nil {
		t.Fatal(err)
	}
	want := []string{res.Orders[0].OrderNo, res.Orders[1].OrderNo}
	slices.Sort(want)
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.cancels) != 2 {
		t.Fatalf("OrderCancelled events = %d, want 2", len(c.cancels))
	}
	for _, e := range c.cancels {
		if e.SuspensionEventID == nil || *e.SuspensionEventID != suspension || !slices.Equal(e.GroupOrderNos, want) || e.CheckoutID == nil || *e.CheckoutID != res.CheckoutID {
			t.Fatalf("suspension cancellation event = %+v, want suspension %s and orders %v", e, suspension, want)
		}
	}
}

func (f *lifecycleFixture) zeroYuanWithPendingSibling(t *testing.T, key string) (res ConfirmCheckoutResult, zeroStore, pendingStore ids.StoreID) {
	t.Helper()
	ctx := context.Background()
	owner := f.newBuyer(t, key+"-buyer")
	zeroStore, skuZ, optZ := f.createStoreAndProduct(t, key+"-z", "免運店-"+key, "品Z-"+key, 300, 5)
	f.setZeroShipping(t, zeroStore, optZ)
	voucher := f.claimStoreVoucher(t, zeroStore, owner.BuyerID, 300, 0)
	pendingStore, skuB, optB := f.createStoreAndProduct(t, key+"-b", "店B-"+key, "品B-"+key, 700, 5)
	res, err := f.ordering.ConfirmCheckout(ctx, ConfirmCheckoutInput{
		Owner: owner, IdempotencyKey: key,
		Items: []CheckoutItemInput{
			{SkuID: skuZ, Quantity: 1, ExpectedUnitPrice: 300, ExpectedCurrency: "TWD"},
			{SkuID: skuB, Quantity: 1, ExpectedUnitPrice: 700, ExpectedCurrency: "TWD"},
		},
		VoucherID:     &voucher,
		ReceiverName:  "王小明",
		ReceiverPhone: "0912345678",
		Destination:   checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{
			{StoreID: zeroStore, ShippingOptionHandle: optZ, ExpectedShippingFee: 0, ExpectedShippingCurrency: "TWD"},
			{StoreID: pendingStore, ShippingOptionHandle: optB, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if o := orderByStore(t, res.Orders, zeroStore); o.Status != StatusPaid {
		t.Fatalf("zero-yuan order status = %s", o.Status)
	}
	return res, zeroStore, pendingStore
}

func TestStep5bZeroYuanOrderFiresCheckoutPaidWhenItsPendingSiblingTimesOut(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	c := f.captureGroupEvents()
	res, zeroStore, pendingStore := f.zeroYuanWithPendingSibling(t, "s5b-timeout")
	if n := len(c.paidEvents()); n != 0 {
		t.Fatalf("a group with a pending sibling must not fire at confirm, events = %d", n)
	}
	pending := orderByStore(t, res.Orders, pendingStore)
	f.setNow(pending.PaymentDueAt.Add(time.Second))
	if err := f.ordering.CancelExpiredPayments(ctx); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, pending.OrderNo) != string(StatusCancelled) {
		t.Fatal("pending sibling must be cancelled")
	}
	got := c.paidEvents()
	zero := orderByStore(t, res.Orders, zeroStore)
	if len(got) != 1 || got[0].CheckoutID != res.CheckoutID || !slices.Equal(got[0].OrderNos, []string{zero.OrderNo}) {
		t.Fatalf("CheckoutPaid after the sibling timed out = %+v, want one event listing only the zero-yuan order", got)
	}
	if err := f.ordering.CancelExpiredPayments(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(c.paidEvents()); n != 1 {
		t.Fatalf("a rerun must not fire again, events = %d", n)
	}
	f.assertLockOrderClean(t)
}

func TestStep5bZeroYuanOrderFiresCheckoutPaidWhenItsPendingSiblingIsCancelledBySuspension(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	c := f.captureGroupEvents()
	res, zeroStore, pendingStore := f.zeroYuanWithPendingSibling(t, "s5b-susp-zero")
	if err := f.ordering.CancelStorePendingOrders(ctx, pendingStore, uuid.NewV7()); err != nil {
		t.Fatal(err)
	}
	got := c.paidEvents()
	zero := orderByStore(t, res.Orders, zeroStore)
	if len(got) != 1 || got[0].CheckoutID != res.CheckoutID || !slices.Equal(got[0].OrderNos, []string{zero.OrderNo}) {
		t.Fatalf("CheckoutPaid after the sibling store was suspended = %+v, want one event listing only the zero-yuan order", got)
	}
	f.assertLockOrderClean(t)
}

func TestShippingWithoutTheSellerOrdersSubscriberFailsAndLeavesTheOrderPaid(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	o := f.paidOrder(t, "s5b-ws-nosub", nil, 1)
	deps := f.fulfillmentDeps(t, f.payments)
	deps.Events = events.NewBus()
	_, err := fulfillment.New(deps).ShipOrder(context.Background(), ShipOrderInput{StoreID: o.StoreID, OrderNo: o.No, Carrier: CarrierBlackCat, TrackingNo: "T-NOSUB"})
	if !errors.Is(err, events.ErrNoSubscriber) {
		t.Fatalf("err = %v，預期 ErrNoSubscriber", err)
	}
	if got := f.orderStatus(t, o.No); got != string(model.StatusPaid) {
		t.Fatalf("order status = %s，沒有訂閱者時出貨要整筆回滾", got)
	}
}
