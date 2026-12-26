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
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Deps struct {
	DB      *db.DB
	Events  *events.Bus
	Jobs    jobs.Enqueuer
	Parties preservation.PartyAccounts
	Now     func() time.Time
}

type Service struct {
	d    Deps
	gate preservation.Gate
}

func New(d Deps) *Service {
	return &Service{d: d, gate: preservation.NewGate(preservation.New(d.DB, d.Now), d.Parties)}
}

func (s *Service) ActingStore(ctx context.Context, accountID int64, c model.Capability) (model.Store, error) {
	if err := model.Positive(accountID); err != nil {
		return model.Store{}, err
	}
	q := store.New(s.d.DB.Conn(ctx))
	row, err := q.CurrentStore(ctx, accountID)
	if err != nil {
		return model.Store{}, model.Error(ctx, err)
	}
	current, err := stint.Load(ctx, q, row, s.d.Now().UTC())
	if err != nil {
		return model.Store{}, err
	}
	if err := model.Authorize(uitext.LocaleFrom(ctx), current, c); err != nil {
		return model.Store{}, err
	}
	return current, nil
}

type Restriction struct {
	AccountID         int64
	Kind              model.RestrictionKind
	SourceKind        model.RestrictionSource
	SourceID          string
	AffectsIdentity   bool
	StartsAt          time.Time
	EndsAt            *time.Time
	LiftedAt          *time.Time
	Basis             *string
	TerminationGround *string
	RiskGround        *string
}

func WriteRestriction(ctx context.Context, q *store.Queries, r Restriction) error {
	if err := q.WriteRestriction(ctx, store.WriteRestrictionParams{
		ID: uuid.NewV7(), AccountID: r.AccountID, Kind: string(r.Kind), SourceKind: string(r.SourceKind), SourceID: r.SourceID,
		AffectsIdentity: r.AffectsIdentity, StartsAt: r.StartsAt, EndsAt: r.EndsAt, LiftedAt: r.LiftedAt,
		Basis: r.Basis, TerminationGround: r.TerminationGround, RiskGround: r.RiskGround,
	}); err != nil {
		return fmt.Errorf("seller：寫入限制：%w", err)
	}
	return nil
}

func RecordIdentities(ctx context.Context, q *store.Queries, measureID uuid.UUID, accountID int64) error {
	return q.SnapshotMeasureIdentities(ctx, store.SnapshotMeasureIdentitiesParams{MeasureID: measureID, AccountID: accountID})
}

type identitySnapshots struct {
	accountID int64
	storeIDs  []int64
}

func (s *Service) Recompute(ctx context.Context, accountID int64, now time.Time) error {
	return s.recompute(ctx, reconcileIdentityHolds, accountID, now)
}

func (s *Service) recompute(ctx context.Context, holds preservation.Policy[identitySnapshots], accountID int64, now time.Time) error {
	q := store.New(s.d.DB.Conn(ctx))
	stores, err := q.LockAccountStores(ctx, accountID)
	if err != nil {
		return err
	}
	if len(stores) == 0 {
		return nil
	}
	if err := s.pruneIdentities(ctx, q, holds, stores, accountID, now); err != nil {
		return err
	}
	if err := recomputeSuspension(ctx, q, s.d.Events, s.d.Jobs, stores, accountID, now); err != nil {
		return err
	}
	return stint.StampFirstExposedByAccount(ctx, q, accountID, now)
}

func (s *Service) pruneIdentities(ctx context.Context, q *store.Queries, holds preservation.Policy[identitySnapshots], stores []store.SellerStore, accountID int64, now time.Time) error {
	owner := identitySnapshots{accountID: accountID}
	for _, row := range stores {
		owner.storeIDs = append(owner.storeIDs, row.StoreID)
	}
	releasable, err := holds.Releasable(ctx, s.gate, owner)
	if err != nil || !releasable {
		return err
	}
	return q.DeleteIneffectiveIdentities(ctx, store.DeleteIneffectiveIdentitiesParams{AccountID: accountID, Now: now})
}

func recomputeSuspension(ctx context.Context, q *store.Queries, bus *events.Bus, enqueuer jobs.Enqueuer, stores []store.SellerStore, accountID int64, now time.Time) error {
	sanctions, err := stint.Effective(ctx, q, accountID, now)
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
