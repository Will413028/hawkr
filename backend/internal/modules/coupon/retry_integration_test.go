//go:build integration

package coupon_test

import (
	"context"
	"errors"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var errBoom = errors.New("boom")

func TestExpiryReminderRetriesEachVoucherOnceAfterTheBatchWasRerun(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign(endAt(base.Add(30 * time.Hour)))
	bad := f.claim(c, buyer1)
	good := f.claim(c, buyer2)
	var mu sync.Mutex
	calls := map[uuid.UUID]int{}
	bus := events.NewBus()
	events.SubscribeNamed(bus, coupon.ExpiringHandler, func(_ context.Context, e coupon.VoucherExpiring) error {
		mu.Lock()
		defer mu.Unlock()
		calls[e.VoucherID]++
		if e.VoucherID == bad.ID && calls[bad.ID] > 1 {
			return errBoom
		}
		return nil
	})
	m := coupon.New(coupon.Deps{Parties: partyfixture.DB(f.db), DB: f.db, StoreFacts: fakeCouponStoreFacts{stores: f.stores, dir: f.dir}, Spending: f.spent, Buyers: f.buyers, Events: bus, NewID: uuid.NewV7, Now: f.now})
	f.clock.Store(base.Add(7 * time.Hour).UnixNano())
	testdb.FailFirstCommit(t, f.db, "coupon.voucher_expiry_reminders", "40001")

	n, err := m.RunExpiryReminder(context.Background())

	if err == nil {
		t.Fatal("the failing voucher must be reported")
	}
	mu.Lock()
	defer mu.Unlock()
	if calls[bad.ID] != 3 {
		t.Fatalf("handler calls for the failing voucher = %d, want 3 (failed commit, rerun, single retry)", calls[bad.ID])
	}
	if n != 1 || f.scalar("SELECT count(*) FROM coupon.voucher_expiry_reminders WHERE voucher_id = $1", good.ID) != 1 {
		t.Fatalf("emitted = %d, want only the healthy voucher", n)
	}
}

func TestClaimGivesTheSameResultWhenTheTransactionIsRerun(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign()
	testdb.FailFirstCommit(t, f.db, "coupon.coupon_vouchers", "40001")

	r, err := f.m.Claim(context.Background(), c.ID, buyer1)

	if err != nil || !r.Created || r.Voucher.BuyerID != buyer1 {
		t.Fatalf("Claim = %+v, %v", r, err)
	}
	if n := f.scalar("SELECT issued_count FROM coupon.coupon_campaigns WHERE id = $1", c.ID); n != 1 {
		t.Fatalf("issued_count = %d, want 1", n)
	}
}

type spendingUntil struct{ gone func() bool }

func (s spendingUntil) HasStoreSpending(context.Context, int64, int64) (bool, error) {
	return !s.gone(), nil
}

func TestClaimReadsTheQualificationAgainWhenTheTransactionIsRerun(t *testing.T) {
	t.Parallel()
	f := setup(t)
	member := f.sellerCampaign(storeA, func(in *coupon.CreateCampaignInput) { in.TargetType = coupon.TargetMember })
	failed := testdb.FailFirstCommit(t, f.db, "coupon.coupon_vouchers", "40001")
	m := coupon.New(coupon.Deps{Parties: partyfixture.DB(f.db), DB: f.db, StoreFacts: fakeCouponStoreFacts{stores: f.stores, dir: f.dir}, Spending: spendingUntil{gone: failed}, Buyers: f.buyers, NewID: uuid.NewV7, Now: f.now})

	_, err := m.Claim(context.Background(), member.ID, buyer1)

	wantReason(t, err, coupon.ReasonNotEligible)
}

func TestClaimIsNotReportedAsCreatedWhenTheRerunFindsTheVoucherAlreadyClaimed(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign()
	var first coupon.ClaimResult
	testdb.BetweenAttempts(t, f.db, "coupon.coupon_vouchers", "40001", func() {
		r, err := f.m.Claim(context.Background(), c.ID, buyer1)
		if err != nil || !r.Created {
			t.Errorf("concurrent claim = %+v, %v", r, err)
		}
		first = r
	})

	r, err := f.m.Claim(context.Background(), c.ID, buyer1)

	if err != nil || r.Created || r.Voucher.ID != first.Voucher.ID {
		t.Fatalf("Claim = %+v, %v; want the existing voucher %s with Created false", r, err, first.Voucher.ID)
	}
}

func TestEndCampaignReportsNoVoidedVouchersWhenTheRerunFindsItAlreadyEnded(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign()
	f.claim(c, buyer1)
	in := coupon.EndCampaignInput{CampaignID: c.ID}
	testdb.BetweenAttempts(t, f.db, "coupon.coupon_campaigns", "40001", func() {
		r, err := f.m.EndCampaign(context.Background(), in)
		if err != nil || r.Voided != 1 {
			t.Errorf("concurrent end = %+v, %v", r, err)
		}
	})

	r, err := f.m.EndCampaign(context.Background(), in)

	if err != nil || r.Voided != 0 {
		t.Fatalf("EndCampaign = %+v, %v; want 0 voided", r, err)
	}
}

func TestReleaseReportsNothingReleasedWhenTheRerunFindsTheOrderAlreadyReleased(t *testing.T) {
	t.Parallel()
	f := setup(t)
	v := f.claim(f.campaign(), buyer1)
	f.mustLock(v, "O-RERUN")
	testdb.BetweenAttempts(t, f.db, "coupon.voucher_orders", "40001", func() {
		r, err := f.m.Release(context.Background(), "O-RERUN")
		if err != nil || !r.Released {
			t.Errorf("concurrent release = %+v, %v", r, err)
		}
	})

	r, err := f.m.Release(context.Background(), "O-RERUN")

	if err != nil || r.Released || r.Voided {
		t.Fatalf("Release = %+v, %v; want nothing released by this call", r, err)
	}
}
