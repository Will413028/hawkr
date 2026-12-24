//go:build integration

package offboarding

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	processrequest "github.com/Will413028/hawkr/backend/internal/modules/offboarding/internal/request"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func TestReconcileClosesAClosingStoreOnlyOnceItsOrdersAreSettled(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id, _ := f.account(t)
	s := f.store(t, id)
	if _, err := f.seller.CloseCurrent(ctx, id); err != nil {
		t.Fatal(err)
	}
	f.orders.storeOpen = true
	if err := f.sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if got := f.storeStatus(t, s.StoreID); got != seller.Closing {
		t.Fatalf("還有未了結的訂單就關閉了：%s", got)
	}
	f.orders.storeOpen = false
	if err := f.sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if got := f.storeStatus(t, s.StoreID); got != seller.Closed {
		t.Fatalf("了結後的下一次推進沒有關閉：%s", got)
	}
	if len(f.orders.cancelled) != 0 {
		t.Fatalf("自行關店不取消訂單：%v", f.orders.cancelled)
	}
}

func TestReconcileRechecksTheOrdersAfterLockingTheStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id, _ := f.account(t)
	s := f.store(t, id)
	if _, err := f.seller.CloseCurrent(ctx, id); err != nil {
		t.Fatal(err)
	}
	f.orders.onQuery = func(queryCtx context.Context, storeID int64) {
		if _, inTx := db.TxFrom(queryCtx); !inTx {
			t.Errorf("店家 %d 的了結條件要在鎖住店家的交易內查", storeID)
		}
	}
	if err := f.sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if got := f.storeStatus(t, s.StoreID); got != seller.Closed {
		t.Fatalf("store=%s", got)
	}
}

func TestOneFailingStoreDoesNotStopTheOthers(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	var stores []seller.Store
	for range 2 {
		id, _ := f.account(t)
		s := f.store(t, id)
		if _, err := f.seller.CloseCurrent(ctx, id); err != nil {
			t.Fatal(err)
		}
		stores = append(stores, s)
	}
	boom := errors.New("boom")
	f.orders.failStore = map[int64]error{stores[0].StoreID: boom}
	if err := f.sweep(ctx); !errors.Is(err, boom) {
		t.Fatalf("err=%v", err)
	}
	got := []seller.Status{f.storeStatus(t, stores[0].StoreID), f.storeStatus(t, stores[1].StoreID)}
	if !slices.Equal(got, []seller.Status{seller.Closing, seller.Closed}) {
		t.Fatalf("stores=%v", got)
	}
}

func (f *fixture) sweep(ctx context.Context) error {
	stores, err := f.seller.ListClosingStores(ctx, 0, 100)
	if err != nil {
		return err
	}
	var errs []error
	for _, st := range stores {
		errs = append(errs, f.module.AdvanceClosingStore(ctx, st.StoreID))
	}
	errs = append(errs, f.module.CompletePendingAccounts(ctx))
	return errors.Join(errs...)
}

type terminating struct {
	*seller.Module
	wanted func() bool
}

func (s terminating) CancelsUnshippedOrders(context.Context, int64) (bool, error) {
	return s.wanted(), nil
}

func (f *fixture) terminatingService(wanted func() bool) *processrequest.Service {
	return processrequest.New(processrequest.Deps{
		DB: f.db, Identity: f.identity, Buyer: f.buyer, Seller: terminating{Module: f.seller, wanted: wanted},
		HasUnsettledOrders: f.orders.HasUnsettledOrders, Ordering: f.orders, Events: f.bus, Jobs: f.queue, Now: time.Now, NewID: uuid.NewV7,
	})
}

func (f *fixture) closingStore(t *testing.T) seller.Store {
	t.Helper()
	id, _ := f.account(t)
	s := f.store(t, id)
	if _, err := f.seller.CloseCurrent(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	return s
}

func paidOrders(n int) []uuid.UUID {
	out := make([]uuid.UUID, n)
	for i := range out {
		out[i] = uuid.NewV7()
	}
	slices.SortFunc(out, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	return out
}

func TestAFailingCancellationDoesNotStopTheLaterOrders(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.closingStore(t)
	ids := paidOrders(3)
	boom := errors.New("boom")
	f.orders.paid = map[int64][]uuid.UUID{s.StoreID: slices.Clone(ids)}
	f.orders.failOrder = map[uuid.UUID]error{ids[0]: boom}
	err := f.terminatingService(func() bool { return true }).AdvanceClosingStore(context.Background(), s.StoreID)
	if !errors.Is(err, boom) || !slices.Equal(f.orders.cancelled, ids[1:]) {
		t.Fatalf("err=%v cancelled=%v", err, f.orders.cancelled)
	}
}

func TestAWithdrawnCancellationStopsAtOnce(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.closingStore(t)
	f.orders.storeOpen = true
	f.orders.paid = map[int64][]uuid.UUID{s.StoreID: paidOrders(3)}
	calls := 0
	err := f.terminatingService(func() bool { calls++; return calls < 3 }).AdvanceClosingStore(context.Background(), s.StoreID)
	if err != nil || len(f.orders.cancelled) != 1 {
		t.Fatalf("err=%v cancelled=%v", err, f.orders.cancelled)
	}
}

func TestEnteringClosingAndEndingOrdersEnqueueTheAdvance(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	events.Subscribe(f.bus, f.module.OnStoreClosing)
	const kind = "offboarding.advance_closing_store"
	id, _ := f.account(t)
	s := f.store(t, id)
	if err := f.module.OnOrderCompleted(ctx, ordering.OrderCompleted{StoreID: s.StoreID}); err != nil || f.queue.count(kind) != 0 {
		t.Fatalf("營業中不入列：err=%v count=%d", err, f.queue.count(kind))
	}
	if _, err := f.seller.CloseCurrent(ctx, id); err != nil {
		t.Fatal(err)
	}
	if f.queue.count(kind) != 1 {
		t.Fatalf("進入關閉中要入列：%d", f.queue.count(kind))
	}
	for i, end := range []func() error{
		func() error { return f.module.OnOrderCompleted(ctx, ordering.OrderCompleted{StoreID: s.StoreID}) },
		func() error { return f.module.OnOrderCancelled(ctx, ordering.OrderCancelled{StoreID: s.StoreID}) },
		func() error {
			return f.module.OnReturnRequestRejected(ctx, ordering.ReturnRequestRejected{AfterSaleFacts: ordering.AfterSaleFacts{StoreID: s.StoreID}})
		},
	} {
		if err := end(); err != nil || f.queue.count(kind) != i+2 {
			t.Fatalf("case %d：err=%v count=%d", i, err, f.queue.count(kind))
		}
	}
}

func TestAPaymentAfterTheTerminationEnqueuesTheAdvance(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	s := f.closingStore(t)
	const kind = "offboarding.advance_closing_store"
	for _, c := range []struct {
		wanted bool
		count  int
	}{{false, 0}, {true, 1}} {
		if err := f.terminatingService(func() bool { return c.wanted }).OrderPaid(ctx, s.StoreID); err != nil || f.queue.count(kind) != c.count {
			t.Fatalf("wanted=%t err=%v count=%d", c.wanted, err, f.queue.count(kind))
		}
	}
}

func TestOneStoreFailingLeavesTheOtherStoresAndDeletionsAlone(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	failing, healthy := f.closingStore(t), f.closingStore(t)
	boom := errors.New("boom")
	f.orders.failStore = map[int64]error{failing.StoreID: boom}
	buyerOnly, _ := f.account(t)
	f.orders.open = true
	if _, err := f.module.Request(ctx, RequestInput{AccountID: buyerOnly, Requester: AccountOwner}); err != nil {
		t.Fatal(err)
	}
	f.orders.open = false
	if err := f.module.EnqueueClosingStores(ctx); err != nil || f.queue.count("offboarding.advance_closing_store") != 2 || len(f.orders.cancelled) != 0 {
		t.Fatalf("掃描只入列：err=%v count=%d", err, f.queue.count("offboarding.advance_closing_store"))
	}
	if err := f.module.AdvanceClosingStore(ctx, failing.StoreID); !errors.Is(err, boom) {
		t.Fatalf("err=%v", err)
	}
	if err := f.module.AdvanceClosingStore(ctx, healthy.StoreID); err != nil {
		t.Fatal(err)
	}
	if err := f.module.CompletePendingAccounts(ctx); err != nil {
		t.Fatal(err)
	}
	if f.storeStatus(t, healthy.StoreID) != seller.Closed || f.storeStatus(t, failing.StoreID) != seller.Closing {
		t.Fatal("一間失敗影響了另一間")
	}
	if a, err := f.identity.Account(ctx, buyerOnly); err != nil || !a.Deleted {
		t.Fatalf("account=%+v err=%v", a, err)
	}
}

func TestAccountDeletionAnnouncesTheStoreOnceEvenWhenItIsAlreadyClosing(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	var told []int64
	events.Subscribe(f.bus, func(_ context.Context, e StoreDeletionPending) error {
		told = append(told, e.StoreID)
		return nil
	})
	id, _ := f.account(t)
	s := f.store(t, id)
	if _, err := f.seller.CloseCurrent(ctx, id); err != nil {
		t.Fatal(err)
	}
	f.orders.storeOpen = true
	for range 2 {
		if _, err := f.module.Request(ctx, RequestInput{AccountID: id, Requester: AccountOwner}); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(told, []int64{s.StoreID}) {
		t.Fatalf("told=%v", told)
	}
}
