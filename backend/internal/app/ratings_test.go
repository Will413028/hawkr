package app

import (
	"context"
	"errors"
	"testing"

	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeRatings struct {
	calls int
	out   map[ids.StoreID]review.StoreRating
	err   error
}

func (f *fakeRatings) StoreRatingStats(_ context.Context, ids []ids.StoreID) (map[ids.StoreID]review.StoreRating, error) {
	f.calls++
	return f.out, f.err
}

func TestRatingStatsConvertsToTheConsumersOwnType(t *testing.T) {
	src := &fakeRatings{out: map[ids.StoreID]review.StoreRating{idfixture.Store(7): {Count: 3, Average: 4.5}}}
	got, err := ratingStats[discovery.RatingStats](t.Context(), src, []ids.StoreID{idfixture.Store(7), idfixture.Store(8)})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[idfixture.Store(7)] != (discovery.RatingStats{Count: 3, Average: 4.5}) {
		t.Fatalf("轉換結果 %v", got)
	}
	seller, err := ratingStats[httpseller.RatingStats](t.Context(), src, []ids.StoreID{idfixture.Store(7)})
	if err != nil || seller[idfixture.Store(7)] != (httpseller.RatingStats{Count: 3, Average: 4.5}) {
		t.Fatalf("店面頁的轉換 %v %v", seller, err)
	}
}

func TestRatingStatsSkipsTheSourceForAnEmptyList(t *testing.T) {
	src := &fakeRatings{err: errors.New("不該被呼叫")}
	got, err := ratingStats[discovery.RatingStats](t.Context(), src, nil)
	if err != nil || len(got) != 0 || src.calls != 0 {
		t.Fatalf("got=%v err=%v calls=%d", got, err, src.calls)
	}
}

func TestRatingStatsPropagatesSourceErrors(t *testing.T) {
	boom := errors.New("讀取失敗")
	if _, err := ratingStats[discovery.RatingStats](t.Context(), &fakeRatings{err: boom}, []ids.StoreID{idfixture.Store(1)}); !errors.Is(err, boom) {
		t.Fatalf("錯誤要原樣回傳，不推定為沒有評價：%v", err)
	}
}
