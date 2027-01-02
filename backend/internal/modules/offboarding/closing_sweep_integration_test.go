//go:build integration

package offboarding

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	processrequest "github.com/Will413028/hawkr/backend/internal/modules/offboarding/internal/request"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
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
	f.orders.onQuery = func(queryCtx context.Context, storeID ids.StoreID) {
		if _, inTx := db.TxFrom(queryCtx); !inTx {
			t.Errorf("店家 %s 的了結條件要在鎖住店家的交易內查", storeID)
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
	f.orders.failStore = map[ids.StoreID]error{stores[0].StoreID: boom}
	if err := f.sweep(ctx); !errors.Is(err, boom) {
		t.Fatalf("err=%v", err)
	}
	got := []seller.Status{f.storeStatus(t, stores[0].StoreID), f.storeStatus(t, stores[1].StoreID)}
	if !slices.Equal(got, []seller.Status{seller.Closing, seller.Closed}) {
		t.Fatalf("stores=%v", got)
	}
}

func (f *fixture) sweep(ctx context.Context) error {
	stores, err := f.seller.ListClosingStores(ctx, ids.StoreID{}, 100)
	if err != nil {
		return err
	}
	var errs []error
	for _, st := range stores {
		errs = append(errs, f.module.AdvanceClosingStore(ctx, st.StoreID))
	}
	errs = append(errs, f.completePending(ctx))
	return errors.Join(errs...)
}

func (f *fixture) completePending(ctx context.Context) error {
	rows, err := f.db.Conn(ctx).Query(ctx, "SELECT account_id FROM offboarding.deletion_requests WHERE status = 'PENDING_ORDERS' ORDER BY account_id")
	if err != nil {
		return err
	}
	accounts, err := pgx.CollectRows(rows, pgx.RowTo[ids.AccountID])
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range accounts {
		errs = append(errs, f.module.CompletePendingAccount(ctx, id))
	}
	return errors.Join(errs...)
}

type terminating struct {
	*seller.Module
	wanted func() bool
}

func (s terminating) CancelsUnshippedOrders(context.Context, ids.StoreID) (bool, error) {
	return s.wanted(), nil
}

func (f *fixture) terminatingService(wanted func() bool) *processrequest.Service {
	return processrequest.New(processrequest.Deps{
		Logger: slog.New(slog.DiscardHandler),
		DB:     f.db, Identity: f.identity, Buyer: f.buyer, Seller: terminating{Module: f.seller, wanted: wanted},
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

func paidOrders(n int) []ids.OrderID {
	out := make([]ids.OrderID, n)
	for i := range out {
		out[i] = ids.New[ids.OrderID](uuid.NewV7)
	}
	slices.SortFunc(out, func(a, b ids.OrderID) int { return a.Compare(b) })
	return out
}

func TestAFailingCancellationDoesNotStopTheLaterOrders(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.closingStore(t)
	idList := paidOrders(3)
	boom := errors.New("boom")
	f.orders.paid = map[ids.StoreID][]ids.OrderID{s.StoreID: slices.Clone(idList)}
	f.orders.failOrder = map[ids.OrderID]error{idList[0]: boom}
	err := f.terminatingService(func() bool { return true }).AdvanceClosingStore(context.Background(), s.StoreID)
	if !errors.Is(err, boom) || !slices.Equal(f.orders.cancelled, idList[1:]) {
		t.Fatalf("err=%v cancelled=%v", err, f.orders.cancelled)
	}
}

func TestAWithdrawnCancellationStopsAtOnce(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.closingStore(t)
	f.orders.storeOpen = true
	f.orders.paid = map[ids.StoreID][]ids.OrderID{s.StoreID: paidOrders(3)}
	calls := 0
	err := f.terminatingService(func() bool { calls++; return calls != 3 }).AdvanceClosingStore(context.Background(), s.StoreID)
	if err != nil || len(f.orders.cancelled) != 1 {
		t.Fatalf("err=%v cancelled=%v", err, f.orders.cancelled)
	}
}

func TestEnteringClosingAndEndingOrdersEnqueueTheAdvance(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	events.Subscribe(f.bus, f.module.OnStoreClosingReasonAdded)
	const kind = "offboarding.advance_closing_store"
	id, buyerID := f.account(t)
	s := f.store(t, id)
	if err := f.module.OnOrderCompleted(ctx, ordering.OrderCompleted{StoreID: s.StoreID, BuyerID: buyerID}); err != nil || f.queue.count(kind) != 0 {
		t.Fatalf("營業中不入列：err=%v count=%d", err, f.queue.count(kind))
	}
	if _, err := f.seller.CloseCurrent(ctx, id); err != nil {
		t.Fatal(err)
	}
	if f.queue.count(kind) != 1 {
		t.Fatalf("進入關閉中要入列：%d", f.queue.count(kind))
	}
	for i, end := range []func() error{
		func() error {
			return f.module.OnOrderCompleted(ctx, ordering.OrderCompleted{StoreID: s.StoreID, BuyerID: buyerID})
		},
		func() error {
			return f.module.OnOrderCancelled(ctx, ordering.OrderCancelled{StoreID: s.StoreID, BuyerID: buyerID})
		},
		func() error {
			return f.module.OnReturnRequestRejected(ctx, ordering.ReturnRequestRejected{AfterSaleFacts: ordering.AfterSaleFacts{StoreID: s.StoreID, BuyerID: buyerID}})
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
	f.orders.failStore = map[ids.StoreID]error{failing.StoreID: boom}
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
	if err := f.completePending(ctx); err != nil {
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
	var told []ids.StoreID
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
	if !slices.Equal(told, []ids.StoreID{s.StoreID}) {
		t.Fatalf("told=%v", told)
	}
}

func TestANewReasonOnAStoreAlreadyClosingEnqueuesTheAdvance(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id, _ := f.account(t)
	s := f.store(t, id)
	if _, err := f.seller.CloseCurrent(ctx, id); err != nil {
		t.Fatal(err)
	}
	events.Subscribe(f.bus, f.module.OnStoreClosingReasonAdded)
	var added []seller.ClosedBy
	events.Subscribe(f.bus, func(_ context.Context, e seller.StoreClosingReasonAdded) error {
		added = append(added, e.Reason)
		return nil
	})
	const kind = "offboarding.advance_closing_store"
	for range 2 {
		if err := f.db.InTx(ctx, func(ctx context.Context) error { return f.seller.BeginDeletion(ctx, s.StoreID) }); err != nil {
			t.Fatal(err)
		}
	}
	if f.queue.count(kind) != 1 || !slices.Equal(added, []seller.ClosedBy{seller.ClosedByDeletion}) {
		t.Fatalf("新增原因要入列一次、重複的來源不發：count=%d added=%v", f.queue.count(kind), added)
	}
}

func TestABuyersLastOrderEndingEnqueuesTheirDeletionOnly(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	const kind = "offboarding.complete_account"
	_, idleBuyer := f.account(t)
	leaving, leavingBuyer := f.account(t)
	f.orders.open = true
	if _, err := f.module.Request(ctx, RequestInput{AccountID: leaving, Requester: AccountOwner}); err != nil {
		t.Fatal(err)
	}
	if err := f.module.OnOrderCompleted(ctx, ordering.OrderCompleted{StoreID: idfixture.Store(999999), BuyerID: idleBuyer}); err != nil || f.queue.count(kind) != 0 {
		t.Fatalf("沒有等待中的申請不入列：err=%v count=%d", err, f.queue.count(kind))
	}
	if err := f.module.OnOrderCompleted(ctx, ordering.OrderCompleted{StoreID: idfixture.Store(999999), BuyerID: leavingBuyer}); err != nil || f.queue.count(kind) != 1 {
		t.Fatalf("等待中的買家要入列：err=%v count=%d", err, f.queue.count(kind))
	}
}

func TestOneFailingAccountLeavesTheOtherDeletionsAlone(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	broken, _ := f.account(t)
	healthy, _ := f.account(t)
	f.orders.open = true
	for _, id := range []ids.AccountID{broken, healthy} {
		if _, err := f.module.Request(ctx, RequestInput{AccountID: id, Requester: AccountOwner}); err != nil {
			t.Fatal(err)
		}
	}
	f.orders.open = false
	if _, err := f.db.Conn(ctx).Exec(ctx, "INSERT INTO identity.account_roles (account_id, role) VALUES ($1, 'SELLER')", broken); err != nil {
		t.Fatal(err)
	}
	if err := f.module.EnqueuePendingAccounts(ctx); err != nil || f.queue.count("offboarding.complete_account") != 2 {
		t.Fatalf("掃描只入列：err=%v count=%d", err, f.queue.count("offboarding.complete_account"))
	}
	if err := f.module.CompletePendingAccount(ctx, broken); err == nil {
		t.Fatal("broken account not reported")
	}
	if err := f.module.CompletePendingAccount(ctx, healthy); err != nil {
		t.Fatal(err)
	}
	if a, err := f.identity.Account(ctx, healthy); err != nil || !a.Deleted {
		t.Fatalf("account=%+v err=%v", a, err)
	}
}
