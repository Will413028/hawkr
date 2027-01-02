package model

import (
	"fmt"
	"math"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const (
	FormulaVersion = 1

	DemandWeight  = 0.5
	QualityWeight = 0.3
	NewnessWeight = 0.2
	PenaltyWeight = 0.5

	StatsWindowDays = 30

	RatingPriorWeight = 10.0

	RatingFallbackMean = 4.0

	RatingMin = 1.0
	RatingMax = 5.0

	PenaltyPrior = 10.0

	NewnessDays = 30
)

type Input struct {
	StoreID ids.StoreID

	PublishedAt time.Time

	DistinctBuyers        int64
	QualifyingOrders      int64
	SellerCancelledOrders int64

	RatingCount   int64
	RatingAverage float64
}

type Score struct {
	Input
	Score              float64
	Demand             float64
	Quality            float64
	ReliabilityPenalty float64
	Newness            float64
	FormulaVersion     int
	ComputedAt         time.Time
}

func (in Input) Validate() error {
	switch {
	case in.StoreID.IsZero():
		return fmt.Errorf("store_id 不可為空：%s", in.StoreID)
	case in.DistinctBuyers < 0 || in.QualifyingOrders < 0 || in.SellerCancelledOrders < 0 || in.RatingCount < 0:
		return fmt.Errorf("店家 %s 的統計不可為負數", in.StoreID)
	case in.DistinctBuyers > in.QualifyingOrders:
		return fmt.Errorf("店家 %s 的買家數 %d 大於成立訂單數 %d", in.StoreID, in.DistinctBuyers, in.QualifyingOrders)
	case math.IsNaN(in.RatingAverage) || in.RatingAverage < 0 || in.RatingAverage > RatingMax:
		return fmt.Errorf("店家 %s 的平均評分不合法：%v", in.StoreID, in.RatingAverage)
	case in.RatingCount == 0 && in.RatingAverage != 0:
		return fmt.Errorf("店家 %s 沒有評價卻有平均評分 %v", in.StoreID, in.RatingAverage)
	}
	return nil
}

func Compute(inputs []Input, now time.Time) ([]Score, error) {
	seen := make(map[ids.StoreID]bool, len(inputs))
	var maxLogBuyers, ratingSum, ratingN float64
	for _, in := range inputs {
		if err := in.Validate(); err != nil {
			return nil, err
		}
		if seen[in.StoreID] {
			return nil, fmt.Errorf("店家 %s 重複", in.StoreID)
		}
		seen[in.StoreID] = true
		maxLogBuyers = max(maxLogBuyers, math.Log1p(float64(in.DistinctBuyers)))
		ratingSum += float64(in.RatingCount) * in.RatingAverage
		ratingN += float64(in.RatingCount)
	}
	mean := RatingFallbackMean
	if ratingN > 0 {
		mean = ratingSum / ratingN
	}
	out := make([]Score, len(inputs))
	for i, in := range inputs {
		s := Score{Input: in, FormulaVersion: FormulaVersion, ComputedAt: now.UTC()}
		s.Demand = demand(in.DistinctBuyers, maxLogBuyers)
		s.Quality = quality(in.RatingCount, in.RatingAverage, mean)
		s.ReliabilityPenalty = penalty(in.QualifyingOrders, in.SellerCancelledOrders)
		s.Newness = newness(in.PublishedAt, now)
		s.Score = clamp(DemandWeight*s.Demand+QualityWeight*s.Quality+NewnessWeight*s.Newness-PenaltyWeight*s.ReliabilityPenalty, -PenaltyWeight, 1)
		out[i] = s
	}
	return out, nil
}

func demand(buyers int64, maxLog float64) float64 {
	if maxLog == 0 {
		return 0
	}
	return clamp(math.Log1p(float64(buyers))/maxLog, 0, 1)
}

func quality(n int64, avg, mean float64) float64 {
	bayes := (RatingPriorWeight*mean + float64(n)*avg) / (RatingPriorWeight + float64(n))
	return clamp((bayes-RatingMin)/(RatingMax-RatingMin), 0, 1)
}

func penalty(qualifying, cancelled int64) float64 {
	return float64(cancelled) / (float64(qualifying) + float64(cancelled) + PenaltyPrior)
}

func newness(publishedAt, now time.Time) float64 {
	age := now.Sub(publishedAt)
	return clamp(1-float64(age)/float64(NewnessDays*24*time.Hour), 0, 1)
}

func clamp(v, lo, hi float64) float64 { return min(max(v, lo), hi) }

type OrderStats struct {
	StoreID               ids.StoreID
	DistinctBuyers        int64
	QualifyingOrders      int64
	SellerCancelledOrders int64
}

type RatingStats struct {
	Count   int64
	Average float64
}
