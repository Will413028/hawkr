package ranking

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/discovery/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

const (
	MaxLimit  = 50
	pageSize  = seller.MaxBatchSize
	scoresJob = "seller_scores"
)

type Deps struct {
	DB       *db.DB
	Orders   Orders
	Products Products
	Reviews  Reviews
	Stores   Stores
	Now      func() time.Time
	Logger   *slog.Logger
}

type Service struct{ d Deps }

func New(d Deps) *Service {
	required.Deps("ranking.New", map[string]bool{"Logger": d.Logger == nil})
	return &Service{d: d}
}

type Ranked struct {
	StoreID      ids.StoreID
	RecentOrders int64
}

type Recommendation struct {
	Sellers []Ranked

	ComputedAt *time.Time
}

func (s *Service) Recommended(ctx context.Context, limit int) (Recommendation, error) {
	if limit < 1 || limit > MaxLimit {
		return Recommendation{}, apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("limit must be between 1 and %d", MaxLimit))
	}
	var rec Recommendation
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		state, err := q.GetRecomputeState(ctx, scoresJob)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if state.LastSucceededStartedAt == nil {
			return nil
		}
		computedAt := state.LastSucceededStartedAt.UTC()
		rec.ComputedAt = &computedAt
		sellers, err := s.read(ctx, q, limit)
		rec.Sellers = sellers
		return err
	})
	if err != nil {
		return Recommendation{}, err
	}
	if rec.Sellers == nil {
		rec.Sellers = []Ranked{}
	}
	return rec, nil
}

func (s *Service) read(ctx context.Context, q *store.Queries, limit int) ([]Ranked, error) {
	out := make([]Ranked, 0, limit)
	var cursor *store.NextSellerScoresParams
	for len(out) < limit {
		page, err := s.page(ctx, q, cursor)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			break
		}
		storeIDs := make([]ids.StoreID, len(page))
		for i, row := range page {
			storeIDs[i] = row.StoreID
		}
		exposable, err := s.d.Stores.ExposableStores(ctx, storeIDs)
		if err != nil {
			return nil, fmt.Errorf("discovery：確認店家的曝光資格：%w", err)
		}
		ok := make(map[ids.StoreID]bool, len(exposable))
		for _, e := range exposable {
			ok[e.StoreID] = true
		}
		for _, row := range page {
			if ok[row.StoreID] && len(out) < limit {
				out = append(out, Ranked{StoreID: row.StoreID, RecentOrders: row.QualifyingOrders})
			}
		}
		last := page[len(page)-1]
		if len(page) < pageSize {
			break
		}
		cursor = &store.NextSellerScoresParams{AfterScore: last.Score, AfterPublishedAt: last.PublishedAt, AfterStoreID: last.StoreID.UUID(), PageSize: pageSize}
	}
	return out, nil
}

type scoreRow struct {
	StoreID          ids.StoreID
	QualifyingOrders int64
	RatingCount      int64
	RatingAverage    *float64
	Score            float64
	PublishedAt      time.Time
}

func (s *Service) page(ctx context.Context, q *store.Queries, cursor *store.NextSellerScoresParams) ([]scoreRow, error) {
	if cursor == nil {
		rows, err := q.FirstSellerScores(ctx, pageSize)
		if err != nil {
			return nil, err
		}
		out := make([]scoreRow, len(rows))
		for i, r := range rows {
			out[i] = scoreRow(r)
		}
		return out, nil
	}
	rows, err := q.NextSellerScores(ctx, *cursor)
	if err != nil {
		return nil, err
	}
	out := make([]scoreRow, len(rows))
	for i, r := range rows {
		out[i] = scoreRow(r)
	}
	return out, nil
}
