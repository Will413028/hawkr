//go:build integration

package seller_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

func (f *fixture) erasableBuyers(_ context.Context, ids []int64) ([]int64, error) {
	var out []int64
	for _, id := range ids {
		if f.erasable[id] {
			out = append(out, id)
		}
	}
	return out, nil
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
	registry := preservation.New(f.db, func() time.Time { return f.now })
	storeHolder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	ownerHolder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		if err := registry.PlaceSubject(ctx, preservation.Store(byStore.StoreID), storeHolder, preservation.Indefinite()); err != nil {
			return err
		}
		return registry.PlaceSubject(ctx, preservation.Account(byOwner.AccountID), ownerHolder, preservation.Indefinite())
	}))
	erasable := f.erasable

	must(t, f.module.SweepBuyerBlocks(ctx))
	rows := func(buyerID int64) int64 {
		return f.count(t, "SELECT count(*) FROM seller.store_blocks WHERE buyer_id = $1", buyerID)
	}
	if rows(91) != 3 {
		t.Fatalf("還不可清除的買家不能被補清刪掉：%d", rows(91))
	}
	erasable[91] = true
	must(t, f.module.SweepBuyerBlocks(ctx))
	if rows(91) != 2 || rows(92) != 3 {
		t.Fatalf("只刪沒有保留的店、只刪可清除的買家：%d %d", rows(91), rows(92))
	}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		if err := registry.Release(ctx, preservation.OwnerSeller, storeHolder); err != nil {
			return err
		}
		return registry.Release(ctx, preservation.OwnerIdentity, ownerHolder)
	}))
	must(t, f.module.SweepBuyerBlocks(ctx))
	if rows(91) != 0 || rows(92) != 3 {
		t.Fatalf("解除後補清要刪完：%d %d", rows(91), rows(92))
	}
}
