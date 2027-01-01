//go:build integration

package buyer_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestErasureKeepsBlocksOfAHeldBlockerUntilReleased(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	leaving, held, free := profile(t, f, idfixture.Account(7001)), profile(t, f, idfixture.Account(7002)), profile(t, f, idfixture.Account(7003))
	for _, blocker := range []Profile{held, free} {
		_, err := f.module.BlockBuyer(ctx, blocker.BuyerID, leaving.BuyerID)
		must(t, err)
	}
	registry := preservation.New(preservation.Deps{DB: f.database, Now: func() time.Time { return f.now }})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	must(t, f.database.InTx(ctx, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, preservation.Account(held.AccountID), holder, preservation.Indefinite())
	}))
	must(t, f.module.BeginDeletion(ctx, leaving.BuyerID))
	must(t, f.module.CloseForDeletion(ctx, leaving.BuyerID))
	erase(t, f, leaving)

	const rows = "SELECT count(*) FROM buyer.blocked_buyers WHERE blocker_buyer_id = $1 AND blocked_buyer_id = $2"
	if n := count(t, f, rows, free.BuyerID, leaving.BuyerID); n != 0 {
		t.Fatalf("沒有保留的封鎖者那一列要刪：%d", n)
	}
	if n := count(t, f, rows, held.BuyerID, leaving.BuyerID); n != 1 {
		t.Fatalf("封鎖者帳號被保留時那一列要留著：%d", n)
	}
	must(t, f.module.CleanupPII(ctx))
	if n := count(t, f, rows, held.BuyerID, leaving.BuyerID); n != 1 {
		t.Fatalf("保留未解除時補清不能刪：%d", n)
	}
	must(t, f.database.InTx(ctx, func(ctx context.Context) error {
		return registry.Release(ctx, preservation.OwnerIdentity, holder)
	}))
	must(t, f.module.CleanupPII(ctx))
	if n := count(t, f, rows, held.BuyerID, leaving.BuyerID); n != 0 {
		t.Fatalf("解除後補清要刪：%d", n)
	}
}
