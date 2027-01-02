package measure

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (s *Service) holdTerminationClosedStores(ctx context.Context, accountID ids.AccountID) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		rows, err := s.d.Stores.TerminationClosedStores(ctx, accountID, s.d.Now().UTC())
		if err != nil {
			return err
		}
		for _, row := range rows {
			until := sanction.AppealDeadline(sanction.MeasureTermination, row.StartsAt, row.StartsAt)
			if err := s.pres.PlaceSubject(ctx, preservation.Store(row.StoreID), preservation.Holder{Kind: preservation.HolderMeasure, ID: row.RestrictionID.UUID()}, preservation.Until(until)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) releaseMeasureHold(ctx context.Context, measureID ids.MeasureID) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		return s.pres.Release(ctx, preservation.OwnerSeller, preservation.Holder{Kind: preservation.HolderMeasure, ID: measureID.UUID()})
	})
}

func (s *Service) releaseRevokedTerminationHolds(ctx context.Context, measureID ids.MeasureID, accountID ids.AccountID) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		if err := s.pres.Release(ctx, preservation.OwnerSeller, preservation.Holder{Kind: preservation.HolderMeasure, ID: measureID.UUID()}); err != nil {
			return err
		}
		q := store.New(s.d.DB.Conn(ctx))
		stores, err := s.d.Stores.UnpurgedStoreIDs(ctx, []ids.AccountID{accountID})
		if err != nil {
			return err
		}
		covering, err := q.PendingAppealsCoveringAccount(ctx, accountID)
		if err != nil {
			return err
		}
		for _, id := range stores {
			if err := s.pres.ReleaseSubjectExcept(ctx, preservation.Store(id), preservation.HolderAppeal, ids.UUIDs(covering)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) holdSubmittedAppeal(ctx context.Context, measureID ids.MeasureID, accountID ids.AccountID, requestID ids.MeasureRequestID) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		linked, err := store.New(s.d.DB.Conn(ctx)).LinkedMeasureAccounts(ctx, []uuid.UUID{measureID.UUID()})
		if err != nil {
			return err
		}
		return s.holdForAppeals(ctx, append(linked, accountID), []ids.MeasureRequestID{requestID})
	})
}

func (s *Service) holdSourceAppeals(ctx context.Context, sourceMeasureID ids.MeasureID, accountID ids.AccountID) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		requests, err := store.New(s.d.DB.Conn(ctx)).PendingAppealsOfMeasure(ctx, sourceMeasureID.UUID())
		if err != nil {
			return err
		}
		return s.holdForAppeals(ctx, []ids.AccountID{accountID}, requests)
	})
}

func (s *Service) holdAppealsForNewStore(ctx context.Context, accountID ids.AccountID) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		requests, err := store.New(s.d.DB.Conn(ctx)).PendingAppealsCoveringAccount(ctx, accountID)
		if err != nil {
			return err
		}
		return s.holdForAppeals(ctx, []ids.AccountID{accountID}, requests)
	})
}

func (s *Service) holdForAppeals(ctx context.Context, accounts []ids.AccountID, requests []ids.MeasureRequestID) error {
	if len(requests) == 0 {
		return nil
	}
	stores, err := s.d.Stores.UnpurgedStoreIDs(ctx, accounts)
	if err != nil {
		return err
	}
	for _, storeID := range stores {
		for _, id := range requests {
			if err := s.pres.PlaceSubject(ctx, preservation.Store(storeID), preservation.Holder{Kind: preservation.HolderAppeal, ID: id.UUID()}, preservation.Indefinite()); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) releaseClosedAppeal(ctx context.Context, requestID ids.MeasureRequestID) error {
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		return s.pres.Release(ctx, preservation.OwnerSeller, preservation.Holder{Kind: preservation.HolderAppeal, ID: requestID.UUID()})
	})
}
