package seller

import (
	"context"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type StoreStanding = model.StoreStanding

type Restriction = model.Restriction

type TerminationClosedStore = model.TerminationClosedStore

type Media = model.Media

func (m *Module) StoreStanding(ctx context.Context, storeID ids.StoreID) (StoreStanding, error) {
	standing, err := m.stores.Store(ctx, storeID)
	return standing, model.Error(ctx, err)
}

func (m *Module) StoreStandings(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]StoreStanding, error) {
	return m.stores.Stores(ctx, storeIDs)
}

func (m *Module) CurrentStoreStanding(ctx context.Context, accountID ids.AccountID) (StoreStanding, error) {
	return m.stores.CurrentStore(ctx, accountID)
}

func (m *Module) LatestStoreStanding(ctx context.Context, accountID ids.AccountID) (StoreStanding, error) {
	return m.stores.LatestStore(ctx, accountID)
}

func (m *Module) StoreView(ctx context.Context, storeID ids.StoreID, now time.Time) (Store, error) {
	return m.stores.StoreView(ctx, storeID, now)
}

func (m *Module) LockStoreAccount(ctx context.Context, storeID ids.StoreID) (StoreStanding, error) {
	return m.stores.LockStoreAccount(ctx, storeID)
}

func (m *Module) LockAccountStores(ctx context.Context, accountIDs []ids.AccountID) error {
	return m.stores.LockAccountStores(ctx, accountIDs)
}

func (m *Module) ImposeRestriction(ctx context.Context, r Restriction) error {
	return m.stores.Impose(ctx, r)
}

func (m *Module) RecordRestrictionIdentities(ctx context.Context, restrictionID ids.MeasureID, accountID ids.AccountID) error {
	return m.stores.RecordIdentities(ctx, restrictionID, accountID)
}

func (m *Module) ScheduleRestrictionExpiry(ctx context.Context, restrictionID ids.MeasureID, endsAt time.Time) error {
	return m.stores.ScheduleExpiry(ctx, restrictionID, endsAt)
}

func (m *Module) RecomputeSuspension(ctx context.Context, accountID ids.AccountID, now time.Time) error {
	return m.stores.Recompute(ctx, accountID, now)
}

func (m *Module) RestrictionInForce(ctx context.Context, restrictionID ids.MeasureID, at time.Time) (bool, error) {
	return m.stores.RestrictionInForce(ctx, restrictionID, at)
}

func (m *Module) EffectiveSanctions(ctx context.Context, now time.Time) (map[ids.AccountID]*Sanctions, error) {
	return m.stores.EffectiveSanctions(ctx, now)
}

func (m *Module) EnterTerminationClosing(ctx context.Context, accountID ids.AccountID, restrictionID ids.MeasureID, cancelUnshippedOrders bool) (bool, error) {
	return m.stores.EnterTermination(ctx, accountID, restrictionID, cancelUnshippedOrders)
}

func (m *Module) ReleaseTerminationClosing(ctx context.Context, accountID ids.AccountID, restrictionID ids.MeasureID) error {
	return m.stores.ReleaseTermination(ctx, accountID, restrictionID)
}

func (m *Module) LockReopenPlan(ctx context.Context, accountID ids.AccountID, revoking []ids.MeasureID, now time.Time) (ids.StoreID, error) {
	return m.stores.LockReopenPlan(ctx, accountID, revoking, now)
}

func (m *Module) ReopenStore(ctx context.Context, storeID ids.StoreID, now time.Time) error {
	return m.stores.Reopen(ctx, storeID, now)
}

func (m *Module) ClosedByTermination(ctx context.Context, storeID ids.StoreID, restrictionID ids.MeasureID) (bool, error) {
	return m.stores.ClosedByTermination(ctx, storeID, restrictionID)
}

func (m *Module) TerminationClosedStores(ctx context.Context, accountID ids.AccountID, now time.Time) ([]TerminationClosedStore, error) {
	return m.stores.TerminationClosedStores(ctx, accountID, now)
}

func (m *Module) UnpurgedStoreIDs(ctx context.Context, accountIDs []ids.AccountID) ([]ids.StoreID, error) {
	return m.stores.UnpurgedStoreIDs(ctx, accountIDs)
}

func (m *Module) HasOpenStore(ctx context.Context, accountID ids.AccountID) (bool, error) {
	return m.stores.HasOpenStore(ctx, accountID)
}

func (m *Module) LinkedAccountHits(ctx context.Context, at time.Time, measureID ids.MeasureID, exceptAccountID ids.AccountID, accountID *ids.AccountID) ([]LinkedHit, error) {
	return m.kyc.LinkedAccountHits(ctx, at, measureID, exceptAccountID, accountID)
}

type LinkedHit = model.LinkedHit
