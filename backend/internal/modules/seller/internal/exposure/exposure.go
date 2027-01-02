package exposure

import (
	"context"
	"slices"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Service struct{}

func New() *Service {
	return &Service{}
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
	storeIDs := make([]ids.StoreID, len(rows))
	accountIDs := make([]ids.AccountID, len(rows))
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
	exposable, err := q.ExposableStoreIDs(ctx, store.ExposableStoreIDsParams{StoreIds: ids.UUIDs(storeIDs), At: at})
	if err != nil {
		return nil, err
	}
	out := make([]Verdict, len(rows))
	for i := range rows {
		out[i] = Verdict{Store: stores[i], Exposable: slices.Contains(exposable, rows[i].StoreID)}
	}
	return out, nil
}
