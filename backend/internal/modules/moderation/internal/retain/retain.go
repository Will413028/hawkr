package retain

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Retainer struct {
	db   *db.DB
	pres *preservation.Module
	now  func() time.Time
}

func New(database *db.DB, now func() time.Time, pres *preservation.Module) *Retainer {
	return &Retainer{db: database, pres: pres, now: now}
}

type OrderTarget struct {
	AccountID ids.AccountID
	StoreID   *ids.StoreID
}

func (r *Retainer) OrderRegistered(ctx context.Context, authorityOrderID ids.AuthorityOrderID, targets []OrderTarget, until time.Time) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: authorityOrderID.UUID()}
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

func (r *Retainer) OrderExtended(ctx context.Context, authorityOrderID ids.AuthorityOrderID, until time.Time) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: authorityOrderID.UUID()}
		if err := r.pres.SetUntil(ctx, preservation.OwnerSeller, holder, until); err != nil {
			return err
		}
		return r.pres.SetUntil(ctx, preservation.OwnerIdentity, holder, until)
	})
}

func (r *Retainer) OrderRevoked(ctx context.Context, authorityOrderID ids.AuthorityOrderID) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: authorityOrderID.UUID()}
		if err := r.pres.Release(ctx, preservation.OwnerSeller, holder); err != nil {
			return err
		}
		return r.pres.Release(ctx, preservation.OwnerIdentity, holder)
	})
}

func (r *Retainer) CasesUnderAppeal(ctx context.Context, caseIDs []ids.CaseID) error {
	if len(caseIDs) == 0 {
		return nil
	}
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		for _, id := range caseIDs {
			holder := preservation.Holder{Kind: preservation.HolderReportCase, ID: id.UUID()}
			for _, owner := range preservation.SnapshotOwners() {
				if err := r.pres.SetIndefinite(ctx, owner, holder); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (r *Retainer) CasesSettled(ctx context.Context, caseIDs []ids.CaseID) error {
	if len(caseIDs) == 0 {
		return nil
	}
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		clocks, err := r.CaseClocks(ctx, caseIDs)
		if err != nil {
			return err
		}
		for _, id := range slices.SortedFunc(maps.Keys(clocks), ids.CaseID.Compare) {
			until, ok := ClearableAt(clocks[id])
			if !ok {
				continue
			}
			holder := preservation.Holder{Kind: preservation.HolderReportCase, ID: id.UUID()}
			for _, owner := range preservation.SnapshotOwners() {
				if err := r.pres.SetUntil(ctx, owner, holder, until); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
