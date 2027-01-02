//go:build integration

package buyer_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestDeletionOfClosedBuyerIsNoOp(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	old := profile(t, fixture, idfixture.Account(1))
	other := profile(t, fixture, idfixture.Account(2))
	must(t, fixture.module.CloseForDeletion(ctx, old.BuyerID))
	for range 2 {
		must(t, fixture.module.CloseForDeletion(ctx, old.BuyerID))
	}
	must(t, fixture.module.BeginDeletion(ctx, old.BuyerID))
	if n := count(t, fixture, "SELECT count(*) FROM buyer.buyers WHERE buyer_id=$1 AND status='CLOSED'", old.BuyerID); n != 1 {
		t.Fatal("closed buyer reopened")
	}
	actual, err := fixture.module.Profile(ctx, idfixture.Account(2))
	must(t, err)
	if actual.BuyerID != other.BuyerID || actual.Status != Active {
		t.Fatalf("repeated deletion affected another buyer: %+v", actual)
	}
}

func TestDeletionRejectsCloseWhileWaiting(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	current := profile(t, fixture, idfixture.Account(1))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	completed := make(chan error, 1)
	err := fixture.database.InTx(ctx, func(transaction context.Context) error {
		if err := fixture.module.CloseForDeletion(transaction, current.BuyerID); err != nil {
			return err
		}
		go func() {
			err := fixture.module.BeginDeletion(ctx, current.BuyerID)
			completed <- err
		}()
		return waitForBuyerLock(ctx, fixture)
	})
	must(t, err)
	select {
	case err := <-completed:
		if err != nil {
			t.Fatalf("concurrent close failed: %v", err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func TestSubscriberStatsCountsEachWindowHalfOpenForTheStore(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	start := time.Date(2026, 9, 27, 0, 0, 0, 0, twtime.Taipei)
	end := start.AddDate(0, 0, 7)
	previous := TimeWindow{Start: start.AddDate(0, 0, -7), End: start}
	current := TimeWindow{Start: start, End: end}
	var buyerIDs []ids.BuyerID
	for index, follow := range []struct {
		at    time.Time
		store ids.StoreID
	}{
		{previous.Start.Add(-time.Second), idfixture.Store(20)},
		{previous.Start, idfixture.Store(20)},
		{start.Add(-time.Second), idfixture.Store(20)},
		{start, idfixture.Store(20)},
		{end.Add(-time.Second), idfixture.Store(20)},
		{end, idfixture.Store(20)},
		{start.Add(time.Hour), idfixture.Store(21)},
	} {
		fixture.now = follow.at
		buyer := profile(t, fixture, idfixture.Account(int64(index+1)))
		must(t, fixture.module.Follow(ctx, buyer.BuyerID, follow.store))
		buyerIDs = append(buyerIDs, buyer.BuyerID)
	}
	got, err := fixture.module.SubscriberStats(ctx, idfixture.Store(20), []TimeWindow{current, previous})
	must(t, err)
	if got.Total != 6 || len(got.New) != 2 || got.New[0] != 2 || got.New[1] != 2 {
		t.Fatalf("stats=%+v, want total 6 and new [2 2] in request order", got)
	}
	got, err = fixture.module.SubscriberStats(ctx, idfixture.Store(20), []TimeWindow{previous, current, {Start: previous.Start, End: end}, previous})
	must(t, err)
	if got.Total != 6 || len(got.New) != 4 || got.New[0] != 2 || got.New[1] != 2 || got.New[2] != 4 || got.New[3] != 2 {
		t.Fatalf("overlapping windows: %+v", got)
	}
	got, err = fixture.module.SubscriberStats(ctx, idfixture.Store(20), []TimeWindow{{Start: end.AddDate(0, 0, 7), End: end.AddDate(0, 0, 14)}})
	must(t, err)
	if got.Total != 6 || len(got.New) != 1 || got.New[0] != 0 {
		t.Fatalf("empty window: %+v", got)
	}
	if got, err = fixture.module.SubscriberStats(ctx, idfixture.Store(22), []TimeWindow{current}); err != nil || got.Total != 0 || len(got.New) != 1 || got.New[0] != 0 {
		t.Fatalf("store without followers: %+v %v", got, err)
	}
	if got, err = fixture.module.SubscriberStats(ctx, idfixture.Store(21), []TimeWindow{current}); err != nil || got.Total != 1 || got.New[0] != 1 {
		t.Fatalf("other store: %+v %v", got, err)
	}
	must(t, fixture.module.Unfollow(ctx, buyerIDs[3], idfixture.Store(20)))
	if got, err = fixture.module.SubscriberStats(ctx, idfixture.Store(20), []TimeWindow{current}); err != nil || got.Total != 5 || got.New[0] != 1 {
		t.Fatalf("after unfollow: %+v %v", got, err)
	}
}

func TestReadErrorsReturnNilCollections(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	buyer := profile(t, fixture, idfixture.Account(1))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	assertNil := func(value any, err error) {
		t.Helper()
		if err == nil || !reflect.ValueOf(value).IsNil() {
			t.Fatalf("failed read returned defaults: %#v, %v", value, err)
		}
	}
	displays, err := fixture.module.BatchDisplay(ctx, []ids.BuyerID{buyer.BuyerID})
	assertNil(displays, err)
	profiles, err := fixture.module.BatchMeta(ctx, []ids.BuyerID{buyer.BuyerID})
	assertNil(profiles, err)
	principals, err := fixture.module.ResolvePrincipals(ctx, []ids.BuyerID{buyer.BuyerID})
	assertNil(principals, err)
	addresses, err := fixture.module.ListAddresses(ctx, buyer.BuyerID)
	assertNil(addresses, err)
	favorites, err := fixture.module.BatchCheckFavorites(ctx, buyer.BuyerID, []ids.ProductID{pid(10)})
	assertNil(favorites, err)
	counts, err := fixture.module.SubscriberCounts(ctx, []ids.StoreID{idfixture.Store(20)})
	assertNil(counts, err)
	if stats, err := fixture.module.SubscriberStats(ctx, idfixture.Store(20), []TimeWindow{{Start: time.Unix(1, 0), End: time.Unix(2, 0)}}); err == nil || stats.New != nil || stats.Total != 0 {
		t.Fatalf("failed read returned stats: %+v, %v", stats, err)
	}
}

func TestMissingAddressNamesCorrectEntity(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	buyer := profile(t, fixture, idfixture.Account(1))
	input := addressInput(buyer.BuyerID)
	input.AddressID = uuid.NewV7()
	input.ExpectedVersion = 1
	checks := []func() error{
		func() error { _, err := fixture.module.GetAddress(ctx, buyer.BuyerID, input.AddressID); return err },
		func() error { _, err := fixture.module.UpdateAddress(ctx, input); return err },
		func() error { return fixture.module.DeleteAddress(ctx, buyer.BuyerID, input.AddressID, 0) },
	}
	for _, check := range checks {
		err := check()
		if apperr.KindOf(err) != apperr.KindNotFound || !strings.Contains(errsentence.Of(err), text.BuyerAddressNotFound(uitext.ZhTW).String()) {
			t.Fatal(err)
		}
	}
}

func waitForBuyerLock(ctx context.Context, fixture *fixture) error {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		var waiting bool
		err := fixture.database.Conn(ctx).QueryRow(ctx, `
SELECT EXISTS (
    SELECT 1 FROM pg_stat_activity
    WHERE datname = current_database() AND wait_event_type = 'Lock'
      AND query LIKE '%-- name: LockBuyerForTransition :one%'
)`).Scan(&waiting)
		if err != nil {
			return err
		}
		if waiting {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
