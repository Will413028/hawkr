package retain

import (
	"context"
	"time"
	"uuid"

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
