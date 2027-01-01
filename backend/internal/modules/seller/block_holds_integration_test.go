//go:build integration

package seller_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *fixture) markErasable(t *testing.T, buyerIDs ...int64) {
	t.Helper()
	for _, buyerID := range buyerIDs {
		_, err := f.db.Conn(context.Background()).Exec(context.Background(), `INSERT INTO buyer.buyers (buyer_id, account_id, status, display_name, created_at, updated_at, deleted_at, erasable_at)
			OVERRIDING SYSTEM VALUE VALUES ($1, $2, 'CLOSED', 'x', now(), now(), now(), now())`, buyerID, idfixture.Account(buyerID+5000))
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
		for _, buyerID := range []int64{91, 92} {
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
	rows := func(buyerID int64) int64 {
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
	const first = int64(1001)
	for buyerID := first; buyerID < first+total; buyerID++ {
		_, err := f.module.BlockBuyer(ctx, s.StoreID, buyerID)
		must(t, err)
		if buyerID%idfixture.Buyer(2) == 1 {
			f.markErasable(t, buyerID)
		}
	}
	must(t, f.module.SweepBuyerBlocks(ctx))
	if n := f.count(t, "SELECT count(*) FROM seller.store_blocks WHERE buyer_id % 2 = 1"); n != 0 {
		t.Fatalf("可清除買家的封鎖還剩 %d 筆", n)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.store_blocks WHERE buyer_id % 2 = 0"); n != total/2 {
		t.Fatalf("不可清除買家的封鎖剩 %d 筆，要 %d", n, total/2)
	}
}
