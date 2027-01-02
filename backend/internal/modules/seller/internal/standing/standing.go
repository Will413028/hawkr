package standing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/closing"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/suspension"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type Deps struct {
	DB          *db.DB
	Jobs        jobs.Enqueuer
	Closing     *closing.Service
	Suspensions *suspension.Service
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) queries(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func standingOf(row store.SellerStore) model.StoreStanding {
	out := model.StoreStanding{
		StoreID: row.StoreID, AccountID: row.AccountID, StoreCode: row.StoreCode,
		Closed: row.Status == string(model.Closed), RetiredAt: row.RetiredAt, PurgedAt: row.PiiPurgedAt,
	}
	if row.StoreName != nil {
		out.Name = *row.StoreName
	}
	return out
}

func found(row store.SellerStore, err error) (model.StoreStanding, error) {
	if err != nil {
		return model.StoreStanding{}, err
	}
	return standingOf(row), nil
}

func (s *Service) Store(ctx context.Context, storeID ids.StoreID) (model.StoreStanding, error) {
	return found(s.queries(ctx).StoreByID(ctx, storeID))
}

func (s *Service) Stores(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]model.StoreStanding, error) {
	rows, err := s.queries(ctx).StoresByIDs(ctx, ids.UUIDs(storeIDs))
	if err != nil {
		return nil, err
	}
	out := make(map[ids.StoreID]model.StoreStanding, len(rows))
	for _, row := range rows {
		out[row.StoreID] = standingOf(row)
	}
	return out, nil
}

func (s *Service) CurrentStore(ctx context.Context, accountID ids.AccountID) (model.StoreStanding, error) {
	return found(s.queries(ctx).CurrentStore(ctx, accountID))
}

func (s *Service) LatestStore(ctx context.Context, accountID ids.AccountID) (model.StoreStanding, error) {
	return found(s.queries(ctx).LatestStoreOfAccount(ctx, accountID))
}

func (s *Service) StoreView(ctx context.Context, storeID ids.StoreID, now time.Time) (model.Store, error) {
	q := s.queries(ctx)
	row, err := q.StoreByID(ctx, storeID)
	if err != nil {
		return model.Store{}, model.Error(ctx, err)
	}
	return stint.Load(ctx, q, row, now)
}

func (s *Service) LockStoreAccount(ctx context.Context, storeID ids.StoreID) (model.StoreStanding, error) {
	return found(stint.LockAccountOf(ctx, s.queries(ctx), storeID))
}

func (s *Service) LockAccountStores(ctx context.Context, accountIDs []ids.AccountID) error {
	return stint.LockAccounts(ctx, s.queries(ctx), accountIDs)
}

func (s *Service) Impose(ctx context.Context, r model.Restriction) error {
	return suspension.WriteRestriction(ctx, s.queries(ctx), r)
}

func (s *Service) RecordIdentities(ctx context.Context, restrictionID ids.MeasureID, accountID ids.AccountID) error {
	return suspension.RecordIdentities(ctx, s.queries(ctx), restrictionID, accountID)
}

func (s *Service) ScheduleExpiry(ctx context.Context, restrictionID ids.MeasureID, endsAt time.Time) error {
	return suspension.ScheduleExpiry(ctx, s.d.Jobs, restrictionID, endsAt)
}

func (s *Service) Recompute(ctx context.Context, accountID ids.AccountID, now time.Time) error {
	return s.d.Suspensions.Recompute(ctx, accountID, now)
}

func (s *Service) RestrictionInForce(ctx context.Context, restrictionID ids.MeasureID, at time.Time) (bool, error) {
	return s.queries(ctx).MeasureRestrictionInForce(ctx, store.MeasureRestrictionInForceParams{MeasureID: restrictionID.UUID(), Now: at})
}

func (s *Service) EffectiveSanctions(ctx context.Context, now time.Time) (map[ids.AccountID]*model.Sanctions, error) {
	return stint.EffectiveAll(ctx, s.queries(ctx), now)
}

func (s *Service) EnterTermination(ctx context.Context, accountID ids.AccountID, restrictionID ids.MeasureID, cancelUnshippedOrders bool) (bool, error) {
	q := s.queries(ctx)
	stores, err := q.LockAccountStores(ctx, accountID)
	if err != nil {
		return false, err
	}
	for _, current := range stores {
		if current.Status != string(model.Closed) {
			return s.d.Closing.EnterTermination(ctx, q, current, restrictionID, cancelUnshippedOrders)
		}
	}
	return false, nil
}

func (s *Service) ReleaseTermination(ctx context.Context, accountID ids.AccountID, restrictionID ids.MeasureID) error {
	return s.d.Closing.ReleaseTermination(ctx, s.queries(ctx), accountID, restrictionID)
}

func (s *Service) LockReopenPlan(ctx context.Context, accountID ids.AccountID, revoking []ids.MeasureID, now time.Time) (ids.StoreID, error) {
	return s.d.Closing.LockReopenPlan(ctx, s.queries(ctx), accountID, revoking, now)
}

func (s *Service) Reopen(ctx context.Context, storeID ids.StoreID, now time.Time) error {
	return s.d.Closing.Reopen(ctx, s.queries(ctx), storeID, now)
}

func (s *Service) ClosedByTermination(ctx context.Context, storeID ids.StoreID, restrictionID ids.MeasureID) (bool, error) {
	reasons, err := s.queries(ctx).CurrentStoreClosureReasons(ctx, ids.UUIDs([]ids.StoreID{storeID}))
	if err != nil {
		return false, err
	}
	for _, r := range reasons {
		if r.Kind == string(model.ClosedByTermination) && r.SourceID == restrictionID {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) TerminationClosedStores(ctx context.Context, accountID ids.AccountID, now time.Time) ([]model.TerminationClosedStore, error) {
	rows, err := s.queries(ctx).TerminationClosedStores(ctx, store.TerminationClosedStoresParams{AccountID: accountID, Now: now})
	if err != nil {
		return nil, err
	}
	out := make([]model.TerminationClosedStore, len(rows))
	for i, row := range rows {
		restrictionID, err := ids.Parse[ids.MeasureID](row.SourceID)
		if err != nil {
			return nil, fmt.Errorf("seller/standing: restriction source %q: %w", row.SourceID, err)
		}
		out[i] = model.TerminationClosedStore{StoreID: row.StoreID, RestrictionID: restrictionID, StartsAt: row.StartsAt}
	}
	return out, nil
}

func (s *Service) UnpurgedStoreIDs(ctx context.Context, accountIDs []ids.AccountID) ([]ids.StoreID, error) {
	return s.queries(ctx).UnpurgedStoresOfAccounts(ctx, ids.UUIDs(accountIDs))
}

func (s *Service) HasOpenStore(ctx context.Context, accountID ids.AccountID) (bool, error) {
	_, err := s.queries(ctx).CurrentStore(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}
