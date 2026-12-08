package suspension

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/exposure"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type Deps struct {
	DB       *db.DB
	Events   *events.Bus
	Jobs     jobs.Enqueuer
	Exposure *exposure.Service
	Now      func() time.Time
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) ActingStore(ctx context.Context, accountID int64, c model.Capability) (model.Store, error) {
	if err := model.Positive(accountID); err != nil {
		return model.Store{}, err
	}
	q := store.New(s.d.DB.Conn(ctx))
	row, err := q.CurrentStore(ctx, accountID)
	if err != nil {
		return model.Store{}, model.Error(err)
	}
	current, err := stint.Load(ctx, q, row, s.d.Now().UTC())
	if err != nil {
		return model.Store{}, err
	}
	if err := model.Authorize(current, c); err != nil {
		return model.Store{}, err
	}
	return current, nil
}

func RecordIdentities(ctx context.Context, q *store.Queries, measureID uuid.UUID, accountID int64) error {
	return q.SnapshotMeasureIdentities(ctx, store.SnapshotMeasureIdentitiesParams{MeasureID: measureID, AccountID: accountID})
}

func Recompute(ctx context.Context, q *store.Queries, bus *events.Bus, enqueuer jobs.Enqueuer, ex *exposure.Service, accountID int64, now time.Time) error {
	stores, err := q.LockAccountStores(ctx, accountID)
	if err != nil {
		return err
	}
	if len(stores) == 0 {
		return nil
	}
	if err := recomputePeriods(ctx, q, bus, enqueuer, stores, accountID, now); err != nil {
		return err
	}
	var live []int64
	for _, row := range stores {
		if row.Status != string(model.Closed) {
			live = append(live, row.StoreID)
		}
	}
	return ex.Announce(ctx, q, now, live...)
}

func recomputePeriods(ctx context.Context, q *store.Queries, bus *events.Bus, enqueuer jobs.Enqueuer, stores []store.SellerStore, accountID int64, now time.Time) error {
	sanctions, err := stint.PruneIdentities(ctx, q, accountID, now)
	if err != nil {
		return err
	}
	suspended := sanctions.Suspended()
	open, err := q.OpenSuspensionPeriods(ctx, accountID)
	if err != nil {
		return err
	}
	byID := make(map[int64]store.SellerStore, len(stores))
	var holder *store.SellerStore
	for i, row := range stores {
		byID[row.StoreID] = row
		if row.Status != string(model.Closed) {
			holder = &stores[i]
		}
	}
	if suspended && holder == nil && len(open) > 0 {
		kept := byID[open[0].StoreID]
		holder = &kept
	}
	hasOpen := false
	for _, period := range open {
		if suspended && holder != nil && period.StoreID == holder.StoreID {
			hasOpen = true
			continue
		}
		if err := endPeriod(ctx, q, bus, enqueuer, byID[period.StoreID], period, now); err != nil {
			return err
		}
	}
	if !suspended || holder == nil || hasOpen {
		return nil
	}
	period, err := q.StartSuspensionPeriod(ctx, store.StartSuspensionPeriodParams{StoreID: holder.StoreID, Now: now})
	if err != nil {
		return fmt.Errorf("seller：開始停權期間：%w", err)
	}
	err = events.Publish(ctx, bus, model.StoreSuspended{
		EventID: uuid.NewV7(), OccurredAt: now, StoreID: holder.StoreID, AccountID: holder.AccountID, PeriodID: period.PeriodID,
	})
	if err != nil {
		return err
	}
	return stint.Invalidate(ctx, enqueuer, *holder)
}

func endPeriod(ctx context.Context, q *store.Queries, bus *events.Bus, enqueuer jobs.Enqueuer, row store.SellerStore, period store.SellerSuspensionPeriod, now time.Time) error {
	ended, err := q.EndSuspensionPeriod(ctx, store.EndSuspensionPeriodParams{PeriodID: period.PeriodID, Now: &now})
	if err != nil {
		return fmt.Errorf("seller：結束停權期間：%w", err)
	}
	err = events.Publish(ctx, bus, model.StoreUnsuspended{
		EventID: uuid.NewV7(), OccurredAt: now, StoreID: row.StoreID, AccountID: row.AccountID, PeriodID: ended.PeriodID,
	})
	if err != nil {
		return err
	}
	return stint.Invalidate(ctx, enqueuer, row)
}
