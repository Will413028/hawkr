package ranking

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/discovery/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

type Result struct {
	Candidates int
	Written    bool
}

func (s *Service) Recompute(ctx context.Context) (Result, error) {
	started := s.d.Now().UTC().Truncate(time.Microsecond)
	if err := store.New(s.d.DB.Conn(ctx)).RecordRecomputeAttempt(ctx, store.RecordRecomputeAttemptParams{Job: scoresJob, StartedAt: started}); err != nil {
		return Result{}, s.fail(ctx, started, "state", err)
	}

	withProducts, err := s.d.Products.StoresWithPublicProducts(ctx, started)
	if err != nil {
		return Result{}, s.fail(ctx, started, "product", err)
	}
	publishedAt, err := s.exposable(ctx, withProducts)
	if err != nil {
		return Result{}, s.fail(ctx, started, "seller", err)
	}
	ids := make([]uuid.UUID, 0, len(publishedAt))
	for id := range publishedAt {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, uuid.UUID.Compare)

	orderStats, err := s.d.Orders.StoreOrderStats(ctx, model.StatsWindowDays)
	if err != nil {
		return Result{}, s.fail(ctx, started, "order", err)
	}
	statsByStore := make(map[uuid.UUID]model.OrderStats, len(orderStats))
	for _, o := range orderStats {
		statsByStore[o.StoreID] = o
	}

	ratings, err := s.ratings(ctx, ids)
	if err != nil {
		return Result{}, s.fail(ctx, started, "review", err)
	}

	inputs := make([]model.Input, len(ids))
	for i, id := range ids {
		o := statsByStore[id]
		inputs[i] = model.Input{
			StoreID: id, PublishedAt: publishedAt[id],
			DistinctBuyers: o.DistinctBuyers, QualifyingOrders: o.QualifyingOrders, SellerCancelledOrders: o.SellerCancelledOrders,
			RatingCount: ratings[i].Count, RatingAverage: ratings[i].Average,
		}
	}
	scores, err := model.Compute(inputs, started)
	if err != nil {
		return Result{}, s.fail(ctx, started, "compute", err)
	}
	written, err := s.replace(ctx, scores, started)
	if err != nil {
		return Result{}, s.fail(ctx, started, "store", err)
	}
	if !written {
		s.d.Logger.InfoContext(ctx, "discovery.recompute_superseded", "started_at", started)
	}
	return Result{Candidates: len(scores), Written: written}, nil
}

const failureRecordTimeout = 5 * time.Second

const maxErrorLen = 500

func (s *Service) fail(ctx context.Context, started time.Time, upstream string, err error) error {
	wrapped := fmt.Errorf("discovery：重算（%s）：%w", upstream, err)
	failedAt := s.d.Now().UTC().Truncate(time.Microsecond)
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), failureRecordTimeout)
	defer cancel()
	if recErr := store.New(s.d.DB.Conn(rctx)).RecordRecomputeFailure(rctx, store.RecordRecomputeFailureParams{
		Job: scoresJob, StartedAt: started, FailedAt: &failedAt, Error: truncate(wrapped.Error(), maxErrorLen),
	}); recErr != nil {
		s.d.Logger.ErrorContext(ctx, "discovery.recompute_failure_unrecorded", "upstream", upstream, "error", recErr)
	}
	return wrapped
}

func truncate(text string, n int) string {
	if utf8.RuneCountInString(text) <= n {
		return text
	}
	return string([]rune(text)[:n-1]) + "…"
}

func (s *Service) exposable(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]time.Time, error) {
	ids = slices.Clone(ids)
	slices.SortFunc(ids, uuid.UUID.Compare)
	ids = slices.Compact(ids)
	asked := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		asked[id] = true
	}
	out := make(map[uuid.UUID]time.Time, len(ids))
	for batch := range slices.Chunk(ids, seller.MaxBatchSize) {
		got, err := s.d.Stores.ExposableStores(ctx, batch)
		if err != nil {
			return nil, err
		}
		for _, e := range got {
			if !asked[e.StoreID] {
				return nil, fmt.Errorf("seller 回傳了沒有詢問的店家 %s", e.StoreID)
			}
			out[e.StoreID] = e.PublishedAt
		}
	}
	return out, nil
}

func (s *Service) ratings(ctx context.Context, ids []uuid.UUID) ([]model.RatingStats, error) {
	out := make([]model.RatingStats, len(ids))
	position := make(map[uuid.UUID]int, len(ids))
	for i, id := range ids {
		position[id] = i
	}
	for batch := range slices.Chunk(ids, MaxRatingBatch) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		got, err := s.d.Reviews.StoreRatingStats(ctx, batch)
		if err != nil {
			return nil, err
		}
		inBatch := make(map[uuid.UUID]bool, len(batch))
		for _, id := range batch {
			inBatch[id] = true
		}
		for id, r := range got {
			if !inBatch[id] {
				return nil, fmt.Errorf("review 回傳了沒有詢問的店家 %s", id)
			}
			out[position[id]] = r
		}
	}
	return out, nil
}

type scoreJSON struct {
	StoreID               uuid.UUID `json:"store_id"`
	Score                 float64   `json:"score"`
	Demand                float64   `json:"demand"`
	Quality               float64   `json:"quality"`
	ReliabilityPenalty    float64   `json:"reliability_penalty"`
	Newness               float64   `json:"newness"`
	DistinctBuyers        int64     `json:"distinct_buyers"`
	QualifyingOrders      int64     `json:"qualifying_orders"`
	SellerCancelledOrders int64     `json:"seller_cancelled_orders"`
	RatingCount           int64     `json:"rating_count"`
	RatingAverage         *float64  `json:"rating_average"`
	PublishedAt           time.Time `json:"published_at"`
	FormulaVersion        int       `json:"formula_version"`
	ComputedAt            time.Time `json:"computed_at"`
}

func (s *Service) replace(ctx context.Context, scores []model.Score, started time.Time) (bool, error) {
	rows := make([]scoreJSON, len(scores))
	for i, sc := range scores {
		var avg *float64
		if sc.RatingCount > 0 {
			avg = &sc.RatingAverage
		}
		rows[i] = scoreJSON{
			StoreID: sc.StoreID, Score: sc.Score, Demand: sc.Demand, Quality: sc.Quality,
			ReliabilityPenalty: sc.ReliabilityPenalty, Newness: sc.Newness, DistinctBuyers: sc.DistinctBuyers,
			QualifyingOrders: sc.QualifyingOrders, SellerCancelledOrders: sc.SellerCancelledOrders, RatingCount: sc.RatingCount,
			RatingAverage: avg, PublishedAt: sc.PublishedAt.UTC(), FormulaVersion: sc.FormulaVersion, ComputedAt: sc.ComputedAt,
		}
	}
	payload, err := json.Marshal(rows)
	if err != nil {
		return false, err
	}
	written := false
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		written = false
		q := store.New(s.d.DB.Conn(ctx))
		state, err := q.LockRecomputeState(ctx, scoresJob)
		if err != nil {
			return err
		}
		if last := state.LastSucceededStartedAt; last != nil && !started.After(*last) {
			return nil
		}
		if err := q.DeleteSellerScores(ctx); err != nil {
			return err
		}
		if err := q.InsertSellerScores(ctx, payload); err != nil {
			return err
		}
		finished := s.finishedAt(started)
		if err := q.MarkRecomputeSucceeded(ctx, store.MarkRecomputeSucceededParams{Job: scoresJob, StartedAt: &started, FinishedAt: &finished}); err != nil {
			return err
		}
		written = true
		return nil
	})
	return written, err
}

func (s *Service) finishedAt(started time.Time) time.Time {
	return later(s.d.Now().UTC().Truncate(time.Microsecond), started)
}

func later(a, b time.Time) time.Time {
	if a.Before(b) {
		return b
	}
	return a
}
