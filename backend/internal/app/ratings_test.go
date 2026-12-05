package app

import (
	"context"
	"errors"
	"testing"

	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/legacy/sellerserver"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
)

type fakeRatings struct {
	calls int
	out   map[int64]review.StoreRating
	err   error
}

func (f *fakeRatings) StoreRatingStats(_ context.Context, ids []int64) (map[int64]review.StoreRating, error) {
	f.calls++
	return f.out, f.err
}

func TestRatingStatsConvertsToTheConsumersOwnType(t *testing.T) {
	src := &fakeRatings{out: map[int64]review.StoreRating{7: {Count: 3, Average: 4.5}}}
	got, err := ratingStats[discovery.RatingStats](t.Context(), src, []int64{7, 8})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[7] != (discovery.RatingStats{Count: 3, Average: 4.5}) {
		t.Fatalf("轉換結果 %v", got)
	}
	seller, err := ratingStats[httpseller.RatingStats](t.Context(), src, []int64{7})
	if err != nil || seller[7] != (httpseller.RatingStats{Count: 3, Average: 4.5}) {
		t.Fatalf("店面頁的轉換 %v %v", seller, err)
	}
}

// review 不接受空清單（InvalidInput），舊 client 回空 map；呼叫端（空頁的店家卡片）依賴後者，所以空清單不呼叫來源。
func TestRatingStatsSkipsTheSourceForAnEmptyList(t *testing.T) {
	src := &fakeRatings{err: errors.New("不該被呼叫")}
	got, err := ratingStats[discovery.RatingStats](t.Context(), src, nil)
	if err != nil || len(got) != 0 || src.calls != 0 {
		t.Fatalf("got=%v err=%v calls=%d", got, err, src.calls)
	}
}

func TestRatingStatsPropagatesSourceErrors(t *testing.T) {
	boom := errors.New("讀取失敗")
	if _, err := ratingStats[discovery.RatingStats](t.Context(), &fakeRatings{err: boom}, []int64{1}); !errors.Is(err, boom) {
		t.Fatalf("錯誤要原樣回傳，不推定為沒有評價：%v", err)
	}
}

func TestRatingPortsShareTheReviewSource(t *testing.T) {
	src := &fakeRatings{out: map[int64]review.StoreRating{7: {Count: 3, Average: 4.5}}}
	ports := newAppRatingPorts(src)
	discoveryStats, err := ports.discovery.StoreRatingStats(t.Context(), []int64{7})
	if err != nil || discoveryStats[7] != (discovery.RatingStats{Count: 3, Average: 4.5}) {
		t.Fatalf("discovery rating stats = %v %v", discoveryStats, err)
	}
	sellerStats, err := ports.seller.StoreRatingStats(t.Context(), []int64{7})
	if err != nil || sellerStats[7] != (httpseller.RatingStats{Count: 3, Average: 4.5}) {
		t.Fatalf("seller rating stats = %v %v", sellerStats, err)
	}
	legacyStats, err := ports.legacy.StoreRatingStats(t.Context(), []int64{7})
	if err != nil || legacyStats[7] != (sellerserver.RatingStats{Count: 3, Average: 4.5}) {
		t.Fatalf("legacy rating stats = %v %v", legacyStats, err)
	}
	if src.calls != 3 {
		t.Fatalf("review rating source calls = %d, want 3", src.calls)
	}
}
