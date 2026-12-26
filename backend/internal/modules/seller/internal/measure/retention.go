package measure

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

func (s *Service) holdTerminationClosedStores(ctx context.Context, accountID int64) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		rows, err := store.New(s.d.DB.Conn(ctx)).TerminationClosedStores(ctx, store.TerminationClosedStoresParams{AccountID: accountID, Now: s.d.Now().UTC()})
		if err != nil {
			return err
		}
		for _, row := range rows {
			measureID, err := uuid.Parse(row.SourceID)
			if err != nil {
				return fmt.Errorf("seller/measure: restriction source %q: %w", row.SourceID, err)
			}
			until := row.StartsAt.Add(time.Duration(model.AppealWindowHours) * time.Hour)
			if err := s.pres.PlaceSubject(ctx, preservation.Store(row.StoreID), preservation.Holder{Kind: preservation.HolderMeasure, ID: measureID}, preservation.Until(until)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) releaseMeasureHold(ctx context.Context, measureID uuid.UUID) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		return s.pres.Release(ctx, preservation.OwnerSeller, preservation.Holder{Kind: preservation.HolderMeasure, ID: measureID})
	})
}

func (s *Service) releaseRevokedTerminationHolds(ctx context.Context, measureID uuid.UUID, accountID int64) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		if err := s.pres.Release(ctx, preservation.OwnerSeller, preservation.Holder{Kind: preservation.HolderMeasure, ID: measureID}); err != nil {
			return err
		}
		q := store.New(s.d.DB.Conn(ctx))
		stores, err := q.UnpurgedStoresOfAccounts(ctx, []int64{accountID})
		if err != nil {
			return err
		}
		covering, err := q.PendingAppealsCoveringAccount(ctx, accountID)
		if err != nil {
			return err
		}
		for _, id := range stores {
			if err := s.pres.ReleaseSubjectExcept(ctx, preservation.Store(id), preservation.HolderAppeal, covering); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) holdSubmittedAppeal(ctx context.Context, measureID uuid.UUID, accountID int64, requestID uuid.UUID) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		linked, err := store.New(s.d.DB.Conn(ctx)).LinkedMeasureAccounts(ctx, []uuid.UUID{measureID})
		if err != nil {
			return err
		}
		return s.holdForAppeals(ctx, append(linked, accountID), []uuid.UUID{requestID})
	})
}

func (s *Service) holdSourceAppeals(ctx context.Context, sourceMeasureID uuid.UUID, accountID int64) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		requests, err := store.New(s.d.DB.Conn(ctx)).PendingAppealsOfMeasure(ctx, sourceMeasureID)
		if err != nil {
			return err
		}
		return s.holdForAppeals(ctx, []int64{accountID}, requests)
	})
}

func (s *Service) holdAppealsForNewStore(ctx context.Context, accountID int64) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		requests, err := store.New(s.d.DB.Conn(ctx)).PendingAppealsCoveringAccount(ctx, accountID)
		if err != nil {
			return err
		}
		return s.holdForAppeals(ctx, []int64{accountID}, requests)
	})
}

func (s *Service) holdForAppeals(ctx context.Context, accounts []int64, requests []uuid.UUID) error {
	if len(requests) == 0 {
		return nil
	}
	stores, err := store.New(s.d.DB.Conn(ctx)).UnpurgedStoresOfAccounts(ctx, accounts)
	if err != nil {
		return err
	}
	for _, storeID := range stores {
		for _, id := range requests {
			if err := s.pres.PlaceSubject(ctx, preservation.Store(storeID), preservation.Holder{Kind: preservation.HolderAppeal, ID: id}, preservation.Indefinite()); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) releaseClosedAppeal(ctx context.Context, requestID uuid.UUID) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		return s.pres.Release(ctx, preservation.OwnerSeller, preservation.Holder{Kind: preservation.HolderAppeal, ID: requestID})
	})
}
