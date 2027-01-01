//go:build integration

package cart_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *fixture) holdBuyer(buyerID ids.BuyerID) (release func()) {
	f.t.Helper()
	ctx := context.Background()
	account, err := f.buyers.AccountIDByBuyerID(ctx, buyerID)
	if err != nil {
		f.t.Fatal(err)
	}
	registry := preservation.New(preservation.Deps{DB: f.db, Now: time.Now})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, preservation.Account(account), holder, preservation.Indefinite())
	}); err != nil {
		f.t.Fatal(err)
	}
	return func() {
		if err := f.db.InTx(ctx, func(ctx context.Context) error { return registry.Release(ctx, preservation.OwnerIdentity, holder) }); err != nil {
			f.t.Fatal(err)
		}
	}
}

func (f *fixture) erasableBuyer(buyerID ids.BuyerID) {
	f.t.Helper()
	if _, err := f.db.Pool().Exec(context.Background(), `INSERT INTO buyer.buyers (buyer_id, account_id, status, display_name, created_at, updated_at, deleted_at, erasable_at)
		VALUES ($1, $2, 'CLOSED', 'x', now(), now(), now(), now())`, buyerID, idfixture.Account(idfixture.Number(idfixture.Offset(buyerID.UUID(), int64(5000))))); err != nil {
		f.t.Fatal(err)
	}
}

func TestErasableBuyersCartIsQueuedThenClearedOnlyWhenNotHeld(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.sku(storeX, 10, 50)
	f.add(ownerA, id, 1)
	f.add(cart.Owner{BuyerID: buyerB, AccountID: idfixture.Account(9002)}, id, 1)
	if err := f.m.OnBuyerErasable(ctx, buyer.BuyerErasable{BuyerID: buyerA, AccountID: accountA}); err != nil {
		t.Fatal(err)
	}
	if len(f.jobs.args) != 1 || f.jobs.args[0].Kind() != "cart.purge_buyer" || !f.hasCart(buyerA) {
		t.Fatalf("可清除事件只排清除工作：%v", f.jobs.args)
	}
	release := f.holdBuyer(buyerA)
	if err := f.m.Purge(ctx, buyerA); err != nil {
		t.Fatal(err)
	}
	if !f.hasCart(buyerA) {
		t.Fatal("被保留買家的購物車被清掉了")
	}
	release()
	for range 2 {
		if err := f.m.Purge(ctx, buyerA); err != nil {
			t.Fatal(err)
		}
		if f.hasCart(buyerA) || len(f.lines(buyerA)) != 0 || !f.hasCart(buyerB) {
			t.Fatalf("解除後只清這位買家：A=%v B=%v", f.hasCart(buyerA), f.hasCart(buyerB))
		}
	}
}

func TestPurgeSweepQueuesOnlyErasableBuyersThatStillHaveACart(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.sku(storeX, 10, 50)
	f.add(ownerA, id, 1)
	f.add(cart.Owner{BuyerID: buyerB, AccountID: idfixture.Account(9002)}, id, 1)
	f.erasableBuyer(buyerA)
	f.erasableBuyer(ids.From[ids.BuyerID](idfixture.Offset(buyerA.UUID(), int64(100))))
	n, err := f.m.SweepPurge(ctx)
	if err != nil || n != 1 || len(f.jobs.args) != 1 || f.jobs.args[0].Kind() != "cart.purge_buyer" {
		t.Fatalf("SweepPurge = %d %v %v", n, err, f.jobs.args)
	}
}

func TestAClosedBuyerCannotWriteTheCart(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.sku(storeX, 10, 50)
	f.add(ownerA, id, 1)
	f.buyers.closed[buyerA.UUID()] = true
	writes := map[string]func() error{
		"add": func() error { _, err := f.m.AddItem(ctx, ownerA, id, 1); return err },
		"set": func() error { _, err := f.m.SetItemQuantity(ctx, ownerA, id, 3); return err },
		"remove": func() error {
			_, err := f.m.RemoveItems(ctx, buyerA, []ids.SkuID{id})
			return err
		},
		"shipping": func() error {
			_, err := f.m.SetShippingSelection(ctx, buyerA, storeX, handleOf(4), nil)
			return err
		},
	}
	for name, write := range writes {
		err := write()
		wantErr(t, err, apperr.KindNotFound, apperr.Reason{})
		if got := f.lines(buyerA); len(got) != 1 || got[id] != 1 {
			t.Fatalf("%s 改動了已關閉買家的購物車：%v", name, got)
		}
	}
}

func TestExpiryKeepsHeldBuyersCartsAndStillReachesTheOnesBehindThem(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	old := f.now().Add(-cart.ExpireAfter - time.Hour)
	var held, batch = idfixture.Buyer(1000), int64(500)
	for i := range batch {
		f.buyers.accounts[idfixture.Offset(held.UUID(), int64(i))] = idfixture.Account(idfixture.Number(idfixture.Offset(held.UUID(), int64(5000))))
		if _, err := f.db.Pool().Exec(ctx, "INSERT INTO cart.carts (buyer_id, created_at, updated_at) VALUES ($1, $2, $2)", idfixture.Offset(held.UUID(), int64(i)), old); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.db.Pool().Exec(ctx, "INSERT INTO cart.carts (buyer_id, created_at, updated_at) VALUES ($1, $2, $2)", buyerB, old.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	release := f.holdBuyer(held)
	n, err := f.m.Expire(ctx)
	if err != nil || n != 1 || f.hasCart(buyerB) || !f.hasCart(held) || !f.hasCart(ids.From[ids.BuyerID](idfixture.Offset(idfixture.Offset(held.UUID(), int64(batch)), -int64(1)))) {
		t.Fatalf("Expire = %d, %v：保留的要留著、後面的要刪掉", n, err)
	}
	release()
	if n, err := f.m.Expire(ctx); err != nil || n != int(batch) || f.hasCart(held) {
		t.Fatalf("解除後 Expire = %d, %v", n, err)
	}
}

func TestExpiryCountsNothingWhenTheRerunFindsTheCartsGone(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.add(ownerA, f.sku(storeX, 10, 50), 1)
	f.clock = f.clock.Add(cart.ExpireAfter + time.Hour)
	testdb.BetweenAttempts(t, f.db, "cart.carts", "40001", func() {
		if _, err := f.db.Conn(context.Background()).Exec(context.Background(), "DELETE FROM cart.carts"); err != nil {
			t.Error(err)
		}
	})

	n, err := f.m.Expire(context.Background())

	if err != nil || n != 0 {
		t.Fatalf("Expire = %d, %v：沒有 commit 的那次不得算進筆數", n, err)
	}
}

func TestPurgingABuyerWaitsForAHoldBeingPlaced(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.add(ownerA, f.sku(storeX, 10, 50), 1)
	f.erasableBuyer(buyerA)
	account, err := f.buyers.AccountIDByBuyerID(context.Background(), buyerA)
	if err != nil {
		t.Fatal(err)
	}
	registry := preservation.New(preservation.Deps{DB: f.db, Now: time.Now})
	waited := testdb.WaitsBehind(t, f.db, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, preservation.Account(account), preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}, preservation.Indefinite())
	}, func(ctx context.Context) error { return f.m.Purge(ctx, buyerA) })
	if !waited || !f.hasCart(buyerA) {
		t.Fatalf("清除要等正在登記的保留並留住購物車：waited=%v cart=%v", waited, f.hasCart(buyerA))
	}
}
