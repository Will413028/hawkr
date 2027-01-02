//go:build integration

package sellerfixture

import (
	"context"
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

const terminationNotice = 720 * time.Hour

type Sanction struct {
	ID          ids.MeasureID
	AccountID   ids.AccountID
	StoreID     ids.StoreID
	StartsAt    time.Time
	EndsAt      *time.Time
	RevokedAt   *time.Time
	restriction seller.Restriction

	CancelUnshippedOrders bool
}

func Suspend(ctx context.Context, d *db.DB, m *seller.Module, storeID ids.StoreID, at time.Time) error {
	_, err := SuspendUntil(ctx, d, m, storeID, at, nil, "RISK")
	return err
}

func SuspendUntil(ctx context.Context, d *db.DB, m *seller.Module, storeID ids.StoreID, now time.Time, endsAt *time.Time, basis string) (Sanction, error) {
	r := seller.Restriction{Kind: seller.RestrictionSuspended, AffectsIdentity: true, StartsAt: now, EndsAt: endsAt, Basis: &basis}
	if basis == "RISK" {
		ground := string(seller.RiskFraud)
		r.RiskGround = &ground
	}
	return impose(ctx, d, m, storeID, now, r, true)
}

func Terminate(ctx context.Context, d *db.DB, m *seller.Module, storeID ids.StoreID, now time.Time, ground seller.TerminationGround) (Sanction, error) {
	basis, code := "CONTRACT", string(ground)
	r := seller.Restriction{Kind: seller.RestrictionTerminated, AffectsIdentity: ground != seller.GroundNotice, StartsAt: now, Basis: &basis, TerminationGround: &code}
	if ground == seller.GroundNotice {
		r.StartsAt = now.Add(terminationNotice)
	}
	return impose(ctx, d, m, storeID, now, r, ground != seller.GroundNotice)
}

func impose(ctx context.Context, d *db.DB, m *seller.Module, storeID ids.StoreID, now time.Time, r seller.Restriction, immediate bool) (Sanction, error) {
	s := Sanction{ID: ids.New[ids.MeasureID](uuid.NewV7), StoreID: storeID, StartsAt: r.StartsAt, EndsAt: r.EndsAt}
	err := d.InTx(ctx, func(ctx context.Context) error {
		locked, err := m.LockStoreAccount(ctx, storeID)
		if err != nil {
			return err
		}
		s.AccountID = locked.AccountID
		r.AccountID, r.SourceKind, r.SourceID = locked.AccountID, seller.RestrictionFromMeasure, s.ID.String()
		s.restriction = r
		if err := m.ImposeRestriction(ctx, r); err != nil {
			return err
		}
		if err := m.RecordRestrictionIdentities(ctx, s.ID, locked.AccountID); err != nil {
			return err
		}
		if r.Kind == seller.RestrictionSuspended && r.EndsAt != nil {
			if err := m.ScheduleRestrictionExpiry(ctx, s.ID, *r.EndsAt); err != nil {
				return err
			}
		}
		if r.Kind == seller.RestrictionTerminated {
			if err := db.BeforeCommit(ctx, func(ctx context.Context) error {
				return holdTerminationClosed(ctx, d, m, locked.AccountID, now)
			}); err != nil {
				return err
			}
		}
		if immediate {
			return m.RecomputeSuspension(ctx, locked.AccountID, now)
		}
		return nil
	})
	return s, err
}

func EnterTermination(ctx context.Context, d *db.DB, m *seller.Module, s Sanction, now time.Time) error {
	return d.InTx(ctx, func(ctx context.Context) error {
		if _, err := m.LockStoreAccount(ctx, s.StoreID); err != nil {
			return err
		}
		at := now
		if s.StartsAt.After(at) {
			at = s.StartsAt
		}
		active, err := m.RestrictionInForce(ctx, s.ID, at)
		if err != nil || !active {
			return err
		}
		if err := m.LockAccountStores(ctx, []ids.AccountID{s.AccountID}); err != nil {
			return err
		}
		if err := m.RecomputeSuspension(ctx, s.AccountID, at); err != nil {
			return err
		}
		_, err = m.EnterTerminationClosing(ctx, s.AccountID, s.ID, s.CancelUnshippedOrders)
		return err
	})
}

func EffectTermination(ctx context.Context, d *db.DB, m *seller.Module, s Sanction, now time.Time) error {
	if err := EnterTermination(ctx, d, m, s, now); err != nil {
		return err
	}
	if err := Finish(ctx, d, m, s.StoreID); err != nil {
		return err
	}
	return d.InTx(ctx, func(ctx context.Context) error {
		return holdTerminationClosed(ctx, d, m, s.AccountID, now)
	})
}

func holdTerminationClosed(ctx context.Context, d *db.DB, m *seller.Module, accountID ids.AccountID, now time.Time) error {
	rows, err := m.TerminationClosedStores(ctx, accountID, now.UTC())
	if err != nil {
		return err
	}
	registry := preservation.New(preservation.Deps{DB: d, Now: func() time.Time { return now }})
	for _, row := range rows {
		holder := preservation.Holder{Kind: preservation.HolderMeasure, ID: row.RestrictionID.UUID()}
		if err := registry.PlaceSubject(ctx, preservation.Store(row.StoreID), holder, preservation.Until(row.StartsAt.Add(retention.AppealPeriod))); err != nil {
			return err
		}
	}
	return nil
}

func EndSanction(ctx context.Context, d *db.DB, m *seller.Module, s Sanction, now time.Time) (Sanction, error) {
	s.EndsAt, s.restriction.EndsAt = &now, &now
	err := d.InTx(ctx, func(ctx context.Context) error {
		if _, err := m.LockStoreAccount(ctx, s.StoreID); err != nil {
			return err
		}
		if err := m.ImposeRestriction(ctx, s.restriction); err != nil {
			return err
		}
		return m.RecomputeSuspension(ctx, s.AccountID, now)
	})
	return s, err
}

func RevokeSanction(ctx context.Context, d *db.DB, m *seller.Module, s Sanction, now time.Time) (Sanction, error) {
	s.RevokedAt, s.restriction.LiftedAt = &now, &now
	err := d.InTx(ctx, func(ctx context.Context) error {
		if s.restriction.Kind == seller.RestrictionTerminated {
			if err := lockReopenOwners(ctx, d, m, s.AccountID, now); err != nil {
				return err
			}
		}
		if _, err := m.LockStoreAccount(ctx, s.StoreID); err != nil {
			return err
		}
		reopen, err := m.LockReopenPlan(ctx, s.AccountID, []ids.MeasureID{s.ID}, now)
		if err != nil {
			return err
		}
		if err := m.ImposeRestriction(ctx, s.restriction); err != nil {
			return err
		}
		if s.restriction.Kind == seller.RestrictionTerminated {
			if err := m.ReleaseTerminationClosing(ctx, s.AccountID, s.ID); err != nil {
				return err
			}
			if err := db.BeforeCommit(ctx, func(ctx context.Context) error {
				registry := preservation.New(preservation.Deps{DB: d, Now: func() time.Time { return now }})
				holder := preservation.Holder{Kind: preservation.HolderMeasure, ID: s.ID.UUID()}
				if err := registry.Release(ctx, preservation.OwnerSeller, holder); err != nil {
					return err
				}
				stores, err := m.UnpurgedStoreIDs(ctx, []ids.AccountID{s.AccountID})
				if err != nil {
					return err
				}
				for _, id := range slices.SortedFunc(slices.Values(stores), ids.StoreID.Compare) {
					if err := registry.ReleaseSubjectExcept(ctx, preservation.Store(id), preservation.HolderAppeal, nil); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				return err
			}
		}
		if !reopen.IsZero() {
			if err := m.ReopenStore(ctx, reopen, now); err != nil {
				return err
			}
		}
		return m.RecomputeSuspension(ctx, s.AccountID, now)
	})
	return s, err
}

func lockReopenOwners(ctx context.Context, d *db.DB, m *seller.Module, accountID ids.AccountID, now time.Time) error {
	clock := func() time.Time { return now }
	bus := events.NewBus()
	if _, err := NewIdentity(d, bus, jobs.NewDiscard(), clock, discardLogger()).LockAccount(ctx, accountID); err != nil {
		return err
	}
	latest, err := m.LatestStoreStanding(ctx, accountID)
	if err != nil {
		return err
	}
	return NewPayment(d, bus, jobs.NewDiscard(), clock, discardLogger()).LockStoreClosures(ctx, []ids.StoreID{latest.StoreID})
}
