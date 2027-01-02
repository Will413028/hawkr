//go:build integration

package coupon_test

import (
	"context"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type recorder struct {
	mu   sync.Mutex
	args []river.JobArgs
}

func (r *recorder) Enqueue(_ context.Context, args river.JobArgs, _ *river.InsertOpts) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.args = append(r.args, args)
	return nil
}

func testParties() retention.PartyAccounts {
	return partyfixture.Each(func(_ context.Context, id ids.BuyerID) (ids.AccountID, error) {
		return idfixture.Account(idfixture.Number(idfixture.Offset(id.UUID(), int64(5000)))), nil
	}, func(_ context.Context, id ids.StoreID) (ids.AccountID, error) {
		return idfixture.Account(idfixture.Number(idfixture.OffsetStore(id, int64(7000)).UUID())), nil
	})
}

func (f *fixture) holdSubject(subject preservation.Subject) (release func()) {
	f.t.Helper()
	ctx := context.Background()
	registry := preservation.New(preservation.Deps{DB: f.db, Now: time.Now})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, subject, holder, preservation.Indefinite())
	}); err != nil {
		f.t.Fatal(err)
	}
	owner := preservation.OwnerIdentity
	if subject.Kind == preservation.SubjectStore {
		owner = preservation.OwnerSeller
	}
	return func() {
		if err := f.db.InTx(ctx, func(ctx context.Context) error { return registry.Release(ctx, owner, holder) }); err != nil {
			f.t.Fatal(err)
		}
	}
}

func (f *fixture) targetsAt(buyerID ids.BuyerID) (platform, store int64) {
	f.t.Helper()
	const q = "SELECT count(*) FROM coupon.coupon_target_accounts t JOIN coupon.coupon_campaigns c ON c.id = t.campaign_id WHERE t.buyer_id = $1 AND "
	return f.scalar(q+"c.store_id IS NULL", buyerID), f.scalar(q+"c.store_id = $2", buyerID, storeA)
}

func TestErasableBuyersTargetListEntriesKeepHeldPartiesUntilReleased(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.campaign(func(in *coupon.CreateCampaignInput) {
		in.TargetType, in.TargetBuyers = coupon.TargetDesignated, []ids.BuyerID{buyer1, buyer2}
	})
	f.sellerCampaign(storeA, func(in *coupon.CreateCampaignInput) {
		in.TargetType, in.TargetBuyers = coupon.TargetDesignated, []ids.BuyerID{buyer1}
	})
	releaseBuyer := f.holdSubject(preservation.Account(idfixture.Account(idfixture.Number(idfixture.Offset(buyer1.UUID(), int64(5000))))))
	releaseStore := f.holdSubject(preservation.Store(storeA))
	purge := func() {
		if err := f.m.Purge(ctx, buyer1); err != nil {
			t.Fatal(err)
		}
	}
	purge()
	if p, s := f.targetsAt(buyer1); p != 1 || s != 1 {
		t.Fatalf("買家帳號被保留時一列都不清：%d %d", p, s)
	}
	releaseBuyer()
	purge()
	if p, s := f.targetsAt(buyer1); p != 0 || s != 1 {
		t.Fatalf("只留保留店家的名單：%d %d", p, s)
	}
	releaseStore()
	releaseOwner := f.holdSubject(preservation.Account(idfixture.Account(idfixture.Number(storeA.UUID()) + 7000)))
	purge()
	if _, s := f.targetsAt(buyer1); s != 1 {
		t.Fatal("店主帳號被保留時店家名單要留著")
	}
	releaseOwner()
	for range 2 {
		purge()
		if p, s := f.targetsAt(buyer1); p != 0 || s != 0 {
			t.Fatalf("解除後清除：%d %d", p, s)
		}
	}
	if p, _ := f.targetsAt(buyer2); p != 1 {
		t.Fatal("別的買家的名單不該被動到")
	}
}

func TestPurgeSweepQueuesOnlyErasableBuyersStillOnATargetList(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.campaign(func(in *coupon.CreateCampaignInput) {
		in.TargetType, in.TargetBuyers = coupon.TargetDesignated, []ids.BuyerID{buyer1, buyer2}
	})
	for _, id := range []ids.BuyerID{buyer1, ids.From[ids.BuyerID](idfixture.Offset(buyer2.UUID(), int64(100)))} {
		if err := f.exec(`INSERT INTO buyer.buyers (buyer_id, account_id, status, display_name, created_at, updated_at, deleted_at, erasable_at)
			VALUES ($1, $2, 'CLOSED', 'x', now(), now(), now(), now())`, id, idfixture.Account(idfixture.Number(idfixture.Offset(id.UUID(), int64(5000))))); err != nil {
			t.Fatal(err)
		}
	}
	n, err := f.m.SweepPurge(ctx)
	if err != nil || n != 1 || len(f.jobs.args) != 1 || f.jobs.args[0].Kind() != "coupon.purge_buyer" {
		t.Fatalf("SweepPurge = %d %v %v", n, err, f.jobs.args)
	}
}

func TestClaimAndIssueLockTheBuyerBeforeTheCampaign(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	c := f.campaign(func(in *coupon.CreateCampaignInput) {
		in.TargetType, in.TargetBuyers = coupon.TargetDesignated, []ids.BuyerID{buyer1, buyer2}
	})
	locks := 0
	f.buyers.onLock = func(context.Context) {
		locks++
		if _, err := f.db.Pool().Exec(ctx, "SELECT 1 FROM coupon.coupon_campaigns WHERE id = $1 FOR UPDATE NOWAIT", c.ID); err != nil {
			t.Errorf("鎖買家時活動列不該已被鎖住：%v", err)
		}
		f.buyers.mu.Lock()
		f.buyers.missing = map[ids.BuyerID]bool{buyer1: true}
		f.buyers.mu.Unlock()
	}
	if _, err := f.m.Claim(ctx, c.ID, buyer1, f.facts(buyer1)); err == nil {
		t.Error("鎖到買家時已關閉，不能領券")
	}
	f.buyers.missing = nil
	if _, err := f.m.Issue(ctx, coupon.IssueInput{CampaignID: c.ID, BuyerIDs: []ids.BuyerID{buyer1}, AdminID: adminID}); err == nil {
		t.Error("鎖到買家時已關閉，不能發券")
	}
	if n := f.scalar("SELECT count(*) FROM coupon.coupon_vouchers WHERE campaign_id = $1", c.ID); n != 0 || locks != 2 {
		t.Fatalf("留下 %d 張券，鎖了 %d 次", n, locks)
	}
}
