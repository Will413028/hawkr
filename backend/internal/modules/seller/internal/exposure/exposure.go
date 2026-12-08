package exposure

import (
	"context"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

type Deps struct {
	Events *events.Bus
}

type Service struct{ d Deps }

func New(d Deps) *Service {
	if d.Events == nil {
		panic("seller/exposure: missing dependency")
	}
	return &Service{d: d}
}

type Verdict struct {
	Store     model.Store
	Exposable bool
}

func (s *Service) Classify(ctx context.Context, q *store.Queries, at time.Time, rows []store.SellerStore) ([]Verdict, error) {
	if len(rows) == 0 {
		return []Verdict{}, nil
	}
	at = at.UTC()
	storeIDs := make([]int64, len(rows))
	accountIDs := make([]int64, len(rows))
	for i, row := range rows {
		storeIDs[i], accountIDs[i] = row.StoreID, row.AccountID
	}
	suspensions, err := stint.EffectiveMany(ctx, q, accountIDs, at)
	if err != nil {
		return nil, err
	}
	stores := make([]model.Store, len(rows))
	for i, row := range rows {
		stores[i] = stint.ToStore(row)
		stores[i].Sanctions = suspensions[row.AccountID]
	}
	if err := stint.WithConditions(ctx, q, stores); err != nil {
		return nil, err
	}
	exposable, err := q.ExposableStoreIDs(ctx, store.ExposableStoreIDsParams{StoreIds: storeIDs, At: at})
	if err != nil {
		return nil, err
	}
	out := make([]Verdict, len(rows))
	for i := range rows {
		out[i] = Verdict{Store: stores[i], Exposable: slices.Contains(exposable, rows[i].StoreID)}
	}
	return out, nil
}

func (s *Service) Announce(ctx context.Context, q *store.Queries, at time.Time, storeIDs ...int64) error {
	return s.announce(ctx, q, at, false, storeIDs)
}

func (s *Service) Reannounce(ctx context.Context, q *store.Queries, at time.Time, storeIDs ...int64) error {
	return s.announce(ctx, q, at, true, storeIDs)
}

func (s *Service) announce(ctx context.Context, q *store.Queries, at time.Time, force bool, storeIDs []int64) error {
	ids := unique(storeIDs)
	if len(ids) == 0 {
		return nil
	}
	announced, err := q.LockStoreExposures(ctx, ids)
	if err != nil {
		return err
	}
	rows, err := q.StoresByIDs(ctx, ids)
	if err != nil {
		return err
	}
	verdicts, err := s.Classify(ctx, q, at, rows)
	if err != nil {
		return err
	}
	slices.SortFunc(verdicts, func(a, b Verdict) int { return int(a.Store.StoreID - b.Store.StoreID) })
	last := make(map[int64]store.SellerStoreExposure, len(announced))
	for _, e := range announced {
		last[e.StoreID] = e
	}
	now := at.UTC()
	var exposable []int64
	for _, v := range verdicts {
		id := v.Store.StoreID
		if v.Exposable {
			exposable = append(exposable, id)
		}
		prev, ok := last[id]
		if !ok {
			return fmt.Errorf("seller：店家 %d 沒有公告列（開店時與店家列一起建立）", id)
		}
		if !force && prev.Exposable == v.Exposable {
			continue
		}
		next, err := q.AnnounceStoreExposure(ctx, store.AnnounceStoreExposureParams{StoreID: id, Exposable: v.Exposable, Now: &now})
		if err != nil {
			return err
		}
		err = events.Publish(ctx, s.d.Events, model.StoreExposureChanged{
			OccurredAt: now, EventID: uuid.NewV7(), StoreID: id, Exposable: next.Exposable, Version: next.Version,
		})
		if err != nil {
			return err
		}
	}
	if len(exposable) == 0 {
		return nil
	}
	_, err = q.StampFirstExposed(ctx, store.StampFirstExposedParams{Now: &now, StoreIds: exposable})
	return err
}

func unique(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
