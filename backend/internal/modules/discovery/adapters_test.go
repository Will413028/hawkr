package discovery

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery/internal/home"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery/internal/ranking"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var (
	_ ranking.Orders   = discoveryOrders{}
	_ ranking.Reviews  = discoveryReviews{}
	_ home.Collections = discoveryCollections{}
	_ orderStatsReader = (*ordering.Reader)(nil)
	_ collectionGetter = (*catalog.Module)(nil)
	_ storeRatings     = (*review.Module)(nil)
)

type ratingReads struct {
	calls int
	out   map[ids.StoreID]review.StoreRating
	err   error
}

func (f *ratingReads) StoreRatingStats(context.Context, []ids.StoreID) (map[ids.StoreID]review.StoreRating, error) {
	f.calls++
	return f.out, f.err
}

func TestDiscoveryReviewsConvertsTheReviewStats(t *testing.T) {
	src := &ratingReads{out: map[ids.StoreID]review.StoreRating{idfixture.Store(7): {Count: 3, Average: 4.5}}}
	got, err := discoveryReviews{src}.StoreRatingStats(t.Context(), []ids.StoreID{idfixture.Store(7)})
	if err != nil || len(got) != 1 || got[idfixture.Store(7)] != (RatingStats{Count: 3, Average: 4.5}) || src.calls != 1 {
		t.Fatalf("got=%v err=%v calls=%d", got, err, src.calls)
	}
}

func TestDiscoveryReviewsSkipsTheSourceForAnEmptyList(t *testing.T) {
	src := &ratingReads{err: errors.New("不該被呼叫")}
	got, err := discoveryReviews{src}.StoreRatingStats(t.Context(), nil)
	if err != nil || got == nil || len(got) != 0 || src.calls != 0 {
		t.Fatalf("got=%v err=%v calls=%d", got, err, src.calls)
	}
}

func TestDiscoveryReviewsPropagatesSourceErrors(t *testing.T) {
	boom := errors.New("讀取失敗")
	if _, err := (discoveryReviews{&ratingReads{err: boom}}).StoreRatingStats(t.Context(), []ids.StoreID{idfixture.Store(1)}); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
}

type orderReads struct {
	days int
	out  []ordering.StoreOrderStats
	err  error
}

func (f *orderReads) StoreOrderStats(_ context.Context, days int) ([]ordering.StoreOrderStats, error) {
	f.days = days
	return f.out, f.err
}

func TestDiscoveryOrdersMapsTheOrderingStats(t *testing.T) {
	stats := ordering.StoreOrderStats{StoreID: idfixture.Store(7)}
	src := &orderReads{out: []ordering.StoreOrderStats{stats}}
	got, err := discoveryOrders{src}.StoreOrderStats(t.Context(), 30)
	if err != nil || src.days != 30 || len(got) != 1 || got[0] != OrderStats(stats) {
		t.Fatalf("got=%v err=%v days=%d", got, err, src.days)
	}
	boom := errors.New("讀取失敗")
	failing := discoveryOrders{&orderReads{out: []ordering.StoreOrderStats{stats}, err: boom}}
	if got, err := failing.StoreOrderStats(t.Context(), 30); !errors.Is(err, boom) || got != nil {
		t.Fatalf("got=%v err=%v", got, err)
	}
}

type collectionSource struct{ err error }

func (f collectionSource) AdminGetCollection(context.Context, ids.CollectionID) (catalog.Collection, error) {
	return catalog.Collection{}, f.err
}

func TestDiscoveryCollectionsTellsAbsenceFromFailure(t *testing.T) {
	boom := errors.New("讀取失敗")
	for name, c := range map[string]struct {
		err    error
		exists bool
		want   error
	}{
		"存在":   {nil, true, nil},
		"不存在":  {catalog.ErrCollectionNotFound, false, nil},
		"讀取失敗": {boom, false, boom},
	} {
		exists, err := discoveryCollections{collectionSource{c.err}}.CollectionExists(t.Context(), ids.From[ids.CollectionID](uuid.UUID{15: 1}))
		if exists != c.exists || !errors.Is(err, c.want) {
			t.Errorf("%s：exists=%v err=%v", name, exists, err)
		}
	}
}
