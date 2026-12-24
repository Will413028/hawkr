//go:build integration

package offboarding

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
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
	if err := f.module.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if got := f.storeStatus(t, s.StoreID); got != seller.Closing {
		t.Fatalf("還有未了結的訂單就關閉了：%s", got)
	}
	f.orders.storeOpen = false
	if err := f.module.Reconcile(ctx); err != nil {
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
	if err := f.module.Reconcile(ctx); err != nil {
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
	if err := f.module.Reconcile(ctx); !errors.Is(err, boom) {
		t.Fatalf("err=%v", err)
	}
	got := []seller.Status{f.storeStatus(t, stores[0].StoreID), f.storeStatus(t, stores[1].StoreID)}
	if !slices.Equal(got, []seller.Status{seller.Closing, seller.Closed}) {
		t.Fatalf("stores=%v", got)
	}
}
