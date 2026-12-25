package retain

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

type Retainer struct {
	db   *db.DB
	pres *preservation.Registry
	now  func() time.Time
}

func New(database *db.DB, now func() time.Time) *Retainer {
	return &Retainer{db: database, pres: preservation.New(database, now), now: now}
}

type OrderTarget struct {
	AccountID int64
	StoreID   *int64
}

func (r *Retainer) OrderRegistered(ctx context.Context, orderID uuid.UUID, targets []OrderTarget, until time.Time) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: orderID}
		for _, t := range targets {
			subject := preservation.Account(t.AccountID)
			if t.StoreID != nil {
				subject = preservation.Store(*t.StoreID)
			}
			if err := r.pres.PlaceSubject(ctx, subject, holder, preservation.Until(until)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Retainer) OrderExtended(ctx context.Context, orderID uuid.UUID, until time.Time) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: orderID}
		if err := r.pres.SetUntil(ctx, preservation.OwnerSeller, holder, until); err != nil {
			return err
		}
		return r.pres.SetUntil(ctx, preservation.OwnerIdentity, holder, until)
	})
}

func (r *Retainer) OrderRevoked(ctx context.Context, orderID uuid.UUID) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: orderID}
		if err := r.pres.Release(ctx, preservation.OwnerSeller, holder); err != nil {
			return err
		}
		return r.pres.Release(ctx, preservation.OwnerIdentity, holder)
	})
}

func (r *Retainer) TerminationClosedStores(ctx context.Context, accountID int64) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		rows, err := store.New(r.db.Conn(ctx)).TerminationClosedStores(ctx, store.TerminationClosedStoresParams{AccountID: accountID, Now: r.now().UTC()})
		if err != nil {
			return err
		}
		for _, row := range rows {
			measureID, err := uuid.Parse(row.SourceID)
			if err != nil {
				return fmt.Errorf("seller/retain: restriction source %q: %w", row.SourceID, err)
			}
			until := row.StartsAt.Add(time.Duration(model.AppealWindowHours) * time.Hour)
			if err := r.pres.PlaceSubject(ctx, preservation.Store(row.StoreID), preservation.Holder{Kind: preservation.HolderMeasure, ID: measureID}, preservation.Until(until)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Retainer) MeasureEnded(ctx context.Context, measureID uuid.UUID) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		return r.pres.Release(ctx, preservation.OwnerSeller, preservation.Holder{Kind: preservation.HolderMeasure, ID: measureID})
	})
}

func (r *Retainer) TerminationRevoked(ctx context.Context, measureID uuid.UUID, accountID int64) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		if err := r.pres.Release(ctx, preservation.OwnerSeller, preservation.Holder{Kind: preservation.HolderMeasure, ID: measureID}); err != nil {
			return err
		}
		q := store.New(r.db.Conn(ctx))
		stores, err := q.UnpurgedStoresOfAccounts(ctx, []int64{accountID})
		if err != nil {
			return err
		}
		covering, err := q.PendingAppealsCoveringAccount(ctx, accountID)
		if err != nil {
			return err
		}
		for _, id := range stores {
			if err := r.pres.ReleaseSubjectExcept(ctx, preservation.Store(id), preservation.HolderAppeal, covering); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Retainer) AppealSubmitted(ctx context.Context, measureID uuid.UUID, accountID int64, requestID uuid.UUID) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		linked, err := store.New(r.db.Conn(ctx)).LinkedMeasureAccounts(ctx, []uuid.UUID{measureID})
		if err != nil {
			return err
		}
		return r.holdForAppeals(ctx, append(linked, accountID), []uuid.UUID{requestID})
	})
}

func (r *Retainer) LinkedTerminationCreated(ctx context.Context, sourceMeasureID uuid.UUID, accountID int64) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		requests, err := store.New(r.db.Conn(ctx)).PendingAppealsOfMeasure(ctx, sourceMeasureID)
		if err != nil {
			return err
		}
		return r.holdForAppeals(ctx, []int64{accountID}, requests)
	})
}

func (r *Retainer) StoreOpened(ctx context.Context, accountID int64) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		requests, err := store.New(r.db.Conn(ctx)).PendingAppealsCoveringAccount(ctx, accountID)
		if err != nil {
			return err
		}
		return r.holdForAppeals(ctx, []int64{accountID}, requests)
	})
}

func (r *Retainer) holdForAppeals(ctx context.Context, accounts []int64, requests []uuid.UUID) error {
	if len(requests) == 0 {
		return nil
	}
	stores, err := store.New(r.db.Conn(ctx)).UnpurgedStoresOfAccounts(ctx, accounts)
	if err != nil {
		return err
	}
	for _, storeID := range stores {
		for _, id := range requests {
			if err := r.pres.PlaceSubject(ctx, preservation.Store(storeID), preservation.Holder{Kind: preservation.HolderAppeal, ID: id}, preservation.Indefinite()); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *Retainer) AppealClosed(ctx context.Context, requestID uuid.UUID) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		return r.pres.Release(ctx, preservation.OwnerSeller, preservation.Holder{Kind: preservation.HolderAppeal, ID: requestID})
	})
}
