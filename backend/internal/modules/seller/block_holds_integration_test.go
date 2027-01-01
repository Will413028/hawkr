//go:build integration

package seller_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *fixture) markErasable(t *testing.T, buyerIDs ...ids.BuyerID) {
	t.Helper()
	for _, buyerID := range buyerIDs {
		_, err := f.db.Conn(context.Background()).Exec(context.Background(), `INSERT INTO buyer.buyers (buyer_id, account_id, status, display_name, created_at, updated_at, deleted_at, erasable_at)
			VALUES ($1, $2, 'CLOSED', 'x', now(), now(), now(), now())`, buyerID, idfixture.Account(idfixture.Number(idfixture.Offset(buyerID.UUID(), int64(5000)))))
		must(t, err)
	}
}

func TestClearingBuyerBlocksSkipsHeldStoresAndSweepRetries(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	_, byStore := f.open(t)
	_, byOwner := f.open(t)
	_, free := f.open(t)
	for _, s := range []Store{byStore, byOwner, free} {
		for _, buyerID := range []ids.BuyerID{idfixture.Buyer(91), idfixture.Buyer(92)} {
			_, err := f.module.BlockBuyer(ctx, s.StoreID, buyerID)
			must(t, err)
		}
	}
	registry := preservation.New(preservation.Deps{DB: f.db, Now: func() time.Time { return f.now }})
	storeHolder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	ownerHolder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		if err := registry.PlaceSubject(ctx, preservation.Store(byStore.StoreID), storeHolder, preservation.Indefinite()); err != nil {
			return err
		}
		return registry.PlaceSubject(ctx, preservation.Account(byOwner.AccountID), ownerHolder, preservation.Indefinite())
	}))
	must(t, f.module.SweepBuyerBlocks(ctx))
	rows := func(buyerID ids.BuyerID) int64 {
		return f.count(t, "SELECT count(*) FROM seller.store_blocks WHERE buyer_id = $1", buyerID)
	}
	if rows(idfixture.Buyer(91)) != 3 {
		t.Fatalf("還不可清除的買家不能被補清刪掉：%d", rows(idfixture.Buyer(91)))
	}
	f.markErasable(t, idfixture.Buyer(91))
	must(t, f.module.SweepBuyerBlocks(ctx))
	if rows(idfixture.Buyer(91)) != 2 || rows(idfixture.Buyer(92)) != 3 {
		t.Fatalf("只刪沒有保留的店、只刪可清除的買家：%d %d", rows(idfixture.Buyer(91)), rows(idfixture.Buyer(92)))
	}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		if err := registry.Release(ctx, preservation.OwnerSeller, storeHolder); err != nil {
			return err
		}
		return registry.Release(ctx, preservation.OwnerIdentity, ownerHolder)
	}))
	must(t, f.module.SweepBuyerBlocks(ctx))
	if rows(idfixture.Buyer(91)) != 0 || rows(idfixture.Buyer(92)) != 3 {
		t.Fatalf("解除後補清要刪完：%d %d", rows(idfixture.Buyer(91)), rows(idfixture.Buyer(92)))
	}
}

func TestSweepClearsOnlyErasableBuyersAcrossBatches(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	_, s := f.open(t)
	const total = 250
	var first = idfixture.Buyer(1001)
	for n := idfixture.Number(first.UUID()); n < idfixture.Number(first.UUID())+total; n++ {
		buyerID := idfixture.Buyer(n)
		_, err := f.module.BlockBuyer(ctx, s.StoreID, buyerID)
		must(t, err)
		if n%2 == 1 {
			f.markErasable(t, buyerID)
		}
	}
	must(t, f.module.SweepBuyerBlocks(ctx))
	if n := f.count(t, "SELECT count(*) FROM seller.store_blocks WHERE right(buyer_id::text, 1) IN ('1', '3', '5', '7', '9', 'b', 'd', 'f')"); n != 0 {
		t.Fatalf("可清除買家的封鎖還剩 %d 筆", n)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.store_blocks WHERE right(buyer_id::text, 1) IN ('0', '2', '4', '6', '8', 'a', 'c', 'e')"); n != total/2 {
		t.Fatalf("不可清除買家的封鎖剩 %d 筆，要 %d", n, total/2)
	}
}
