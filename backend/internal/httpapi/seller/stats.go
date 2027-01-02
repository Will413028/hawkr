package seller

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"sync"
	"time"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const statsBudget = 300 * time.Millisecond

const maxRatingBatch = 100

type StatsSource struct {
	followers FollowerCounts
	ratings   Ratings
	log       *slog.Logger
}

var ErrStatsSourceRequired = errors.New("httpapi/seller：需要由 NewStatsSource 建立的 StatsSource")

var ErrWebOriginRequired = errors.New("httpapi/seller：需要由 rpc.NewWebOrigin 建立的網站網域")

func NewStatsSource(followers FollowerCounts, ratings Ratings, log *slog.Logger) (*StatsSource, error) {
	switch {
	case followers == nil:
		return nil, errors.New("httpapi/seller：StatsSource 需要粉絲數的來源")
	case ratings == nil:
		return nil, errors.New("httpapi/seller：StatsSource 需要評價統計的來源")
	case log == nil:
		return nil, errors.New("httpapi/seller：StatsSource 需要 logger")
	}
	return &StatsSource{followers: followers, ratings: ratings, log: log}, nil
}

func count32(n int64) *int32 {
	if n < 0 || n > math.MaxInt32 {
		return nil
	}
	v := int32(n)
	return &v
}

func (s *StatsSource) Store(ctx context.Context, storeID ids.StoreID) *pb.StoreStats {
	out := &pb.StoreStats{}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		ctx, cancel := context.WithTimeout(ctx, statsBudget)
		defer cancel()
		out.FollowerCount = s.followerCount(ctx, storeID)
	}()
	go func() {
		defer wg.Done()
		ctx, cancel := context.WithTimeout(ctx, statsBudget)
		defer cancel()
		out.ReviewCount, out.RatingAverage = s.reviewStats(ctx, storeID)
	}()
	wg.Wait()
	return out
}

func (s *StatsSource) followerCount(ctx context.Context, storeID ids.StoreID) *int32 {
	counts, err := s.followers.SubscriberCounts(ctx, []ids.StoreID{storeID})
	if err != nil {
		s.log.WarnContext(ctx, "seller.follower_count_unavailable", "store_id", storeID, "error", err)
		return nil
	}
	n, ok := counts[storeID]
	if !ok {
		s.log.ErrorContext(ctx, "seller.follower_count_missing", "store_id", storeID)
		return nil
	}
	return count32(n)
}

func (s *StatsSource) reviewStats(ctx context.Context, storeID ids.StoreID) (count *int32, average *float32) {
	ratings, err := s.ratings.StoreRatingStats(ctx, []ids.StoreID{storeID})
	if err != nil {
		s.log.WarnContext(ctx, "seller.review_stats_unavailable", "store_id", storeID, "error", err)
		return nil, nil
	}
	return ratingFields(ratings, storeID)
}

func ratingFields(ratings map[ids.StoreID]RatingStats, storeID ids.StoreID) (count *int32, average *float32) {
	r, reviewed := ratings[storeID]
	if !reviewed {
		return count32(0), nil
	}
	if count = count32(r.Count); count == nil {
		return nil, nil
	}
	a := float32(r.Average)
	return count, &a
}

func (s *StatsSource) RateCards(ctx context.Context, storeIDs []ids.StoreID, cards []*commonpb.StoreCard) {
	if len(storeIDs) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, statsBudget)
	defer cancel()
	for start := 0; start < len(storeIDs); start += maxRatingBatch {
		end := min(start+maxRatingBatch, len(storeIDs))
		ratings, err := s.ratings.StoreRatingStats(ctx, storeIDs[start:end])
		if err != nil {
			s.log.WarnContext(ctx, "seller.card_review_stats_unavailable", "store_count", end-start, "error", err)
			continue
		}
		for i := start; i < end; i++ {
			if cards[i] != nil {
				cards[i].ReviewCount, cards[i].RatingAverage = ratingFields(ratings, storeIDs[i])
			}
		}
	}
}
