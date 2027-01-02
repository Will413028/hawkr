//go:build integration

package buyer_test

import (
	"context"
	"testing"

	. "github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestReleaseRecordsAndPublishesBuyerErasableOnce(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	p := profile(t, f, idfixture.Account(1))
	other := profile(t, f, idfixture.Account(2))
	var erasable []BuyerErasable
	events.Subscribe(f.bus, func(_ context.Context, e BuyerErasable) error {
		erasable = append(erasable, e)
		return nil
	})
	must(t, f.module.CloseForDeletion(ctx, p.BuyerID))
	pub := func() int64 {
		return count(t, f, "SELECT count(*) FROM buyer.pub_erasable_buyers() b WHERE b.buyer_id = $1", p.BuyerID)
	}
	must(t, f.module.EraseBuyer(ctx, p.BuyerID))
	if pub() != 0 || count(t, f, "SELECT count(*) FROM buyer.buyers WHERE buyer_id = $1 AND pii_cleared_at IS NULL AND display_name IS NOT NULL", p.BuyerID) != 1 {
		t.Fatal("未放行的買家不能清")
	}
	release(t, f, p)
	release(t, f, p)
	if len(erasable) != 1 || erasable[0].BuyerID != p.BuyerID || erasable[0].AccountID != p.AccountID || !erasable[0].OccurredAt.Equal(f.now) {
		t.Fatalf("BuyerErasable = %+v", erasable)
	}
	var queued int
	for _, args := range f.jobs.args {
		if args.Kind() == "buyer.erase" {
			queued++
		}
	}
	if queued != 1 {
		t.Fatalf("清除 job = %d", queued)
	}
	if pub() != 1 || count(t, f, "SELECT count(*) FROM buyer.pub_erasable_buyers() b WHERE b.buyer_id = $1", other.BuyerID) != 0 {
		t.Fatal("pub_erasable_buyers 只列已放行的買家")
	}
}

func TestReleaseRejectsAnOpenBuyer(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	p := profile(t, f, idfixture.Account(1))
	err := f.database.InTx(ctx, func(ctx context.Context) error {
		return f.module.OnAccountErasable(ctx, identity.AccountErasable{AccountID: p.AccountID, ErasableAt: f.now})
	})
	if err == nil {
		t.Fatal("沒有關閉的買家不能放行清除")
	}
}

func TestClosedBuyersStopCountingAsFollowers(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	leaving, staying := profile(t, f, idfixture.Account(1)), profile(t, f, idfixture.Account(2))
	must(t, f.module.Follow(ctx, leaving.BuyerID, idfixture.Store(9)))
	must(t, f.module.Follow(ctx, staying.BuyerID, idfixture.Store(9)))
	must(t, f.module.CloseForDeletion(ctx, leaving.BuyerID))
	counts, err := f.module.SubscriberCounts(ctx, []ids.StoreID{idfixture.Store(9)})
	must(t, err)
	if counts[idfixture.Store(9)] != 1 {
		t.Fatalf("追蹤數 = %d", counts[idfixture.Store(9)])
	}
	page, err := f.module.Subscribers(ctx, SubscribersInput{StoreID: idfixture.Store(9), PageSize: 10})
	must(t, err)
	if len(page.Items) != 1 {
		t.Fatalf("追蹤者清單 = %+v", page.Items)
	}
	stats, err := f.module.SubscriberStats(ctx, idfixture.Store(9), []TimeWindow{{Start: f.now.AddDate(0, 0, -1), End: f.now.AddDate(0, 0, 1)}})
	must(t, err)
	if stats.Total != 1 || len(stats.New) != 1 || stats.New[0] != 1 {
		t.Fatalf("追蹤統計 = %+v", stats)
	}
}
