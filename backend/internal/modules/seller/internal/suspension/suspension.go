package suspension

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type Deps struct {
	DB     *db.DB
	Events *events.Bus
	Jobs   jobs.Enqueuer
	Now    func() time.Time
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

func WriteRestriction(ctx context.Context, q *store.Queries, measureID uuid.UUID) error {
	if err := q.WriteMeasureRestriction(ctx, store.WriteMeasureRestrictionParams{ID: uuid.NewV7(), MeasureID: measureID}); err != nil {
		return fmt.Errorf("seller：寫入限制：%w", err)
	}
	return nil
}

func RecordIdentities(ctx context.Context, q *store.Queries, measureID uuid.UUID, accountID int64) error {
	return q.SnapshotMeasureIdentities(ctx, store.SnapshotMeasureIdentitiesParams{MeasureID: measureID, AccountID: accountID})
}

func Recompute(ctx context.Context, q *store.Queries, bus *events.Bus, enqueuer jobs.Enqueuer, accountID int64, now time.Time) error {
	stores, err := q.LockAccountStores(ctx, accountID)
	if err != nil {
		return err
	}
	if len(stores) == 0 {
		return nil
	}
	if err := recomputeSuspension(ctx, q, bus, enqueuer, stores, accountID, now); err != nil {
		return err
	}
	return stint.StampFirstExposedByAccount(ctx, q, accountID, now)
}

func recomputeSuspension(ctx context.Context, q *store.Queries, bus *events.Bus, enqueuer jobs.Enqueuer, stores []store.SellerStore, accountID int64, now time.Time) error {
	sanctions, err := stint.PruneIdentities(ctx, q, accountID, now)
	if err != nil {
		return err
	}
	suspended := sanctions.Suspended()
	var current, marked *store.SellerStore
	for i, row := range stores {
		if row.Status != string(model.Closed) {
			current = &stores[i]
		}
		if row.SuspensionID != nil && marked == nil {
			marked = &stores[i]
		}
	}
	holder := current
	if holder == nil {
		holder = marked
	}
	held := false
	for _, row := range stores {
		if row.SuspensionID == nil {
			continue
		}
		if suspended && holder != nil && row.StoreID == holder.StoreID {
			held = true
			continue
		}
		if err := endSuspension(ctx, q, bus, enqueuer, row, *row.SuspensionID, now); err != nil {
			return err
		}
	}
	if !suspended || holder == nil || held {
		return nil
	}
	suspensionID := uuid.NewV7()
	if err := q.SetStoreSuspension(ctx, store.SetStoreSuspensionParams{StoreID: holder.StoreID, SuspensionID: &suspensionID, Now: now}); err != nil {
		return fmt.Errorf("seller：記錄停權：%w", err)
	}
	err = events.Publish(ctx, bus, model.StoreSuspended{
		EventID: uuid.NewV7(), OccurredAt: now, StoreID: holder.StoreID, AccountID: holder.AccountID, SuspensionID: suspensionID,
	})
	if err != nil {
		return err
	}
	return stint.Invalidate(ctx, enqueuer, *holder)
}

func endSuspension(ctx context.Context, q *store.Queries, bus *events.Bus, enqueuer jobs.Enqueuer, row store.SellerStore, suspensionID uuid.UUID, now time.Time) error {
	if err := q.SetStoreSuspension(ctx, store.SetStoreSuspensionParams{StoreID: row.StoreID, Now: now}); err != nil {
		return fmt.Errorf("seller：清除停權紀錄：%w", err)
	}
	err := events.Publish(ctx, bus, model.StoreUnsuspended{
		EventID: uuid.NewV7(), OccurredAt: now, StoreID: row.StoreID, AccountID: row.AccountID, SuspensionID: suspensionID,
	})
	if err != nil {
		return err
	}
	return stint.Invalidate(ctx, enqueuer, row)
}
