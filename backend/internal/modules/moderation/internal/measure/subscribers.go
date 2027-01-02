package measure

import (
	"context"
	"errors"
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/ledger"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

func (s *Service) OnStoreOpened(ctx context.Context, e seller.StoreOpened) error {
	return s.holdAppealsForNewStore(ctx, e.AccountID)
}

func (s *Service) OnStoreClosed(ctx context.Context, e seller.StoreClosed) error {
	q := store.New(s.d.DB.Conn(ctx))
	notices, err := q.OpenNoticeTerminations(ctx, e.AccountID)
	if err != nil {
		return err
	}
	for _, m := range notices {
		ending := m
		ending.EndsAt = &e.OccurredAt
		if err := s.writeRestriction(ctx, ending); err != nil {
			return err
		}
	}
	if len(notices) > 0 {
		if err := s.d.Stores.RecomputeSuspension(ctx, e.AccountID, e.OccurredAt); err != nil {
			return err
		}
	}
	if err := s.endNotices(ctx, q, notices, e.OccurredAt); err != nil {
		return err
	}
	return s.holdTerminationClosedStores(ctx, e.AccountID)
}

func (s *Service) endNotices(ctx context.Context, q *store.Queries, notices []store.ModerationMeasure, now time.Time) error {
	cause := string(sanction.MeasureSystemCauseStoreClosed)
	for _, m := range notices {
		if err := events.Publish(ctx, s.d.Events, sanction.MeasureEnded{
			EventID: uuid.NewV7(), OccurredAt: now, MeasureID: m.ID, StoreID: *m.StoreID, AccountID: m.AccountID,
		}); err != nil {
			return err
		}
		if _, err := ledger.Revise(ctx, q, store.AdvanceMeasureRevisionParams{
			ID: m.ID, ExpectedVersion: m.Version, Statement: m.Statement, EndsAt: &now, SystemCause: &cause, Now: now,
		}); err != nil {
			return err
		}
		if err := s.releaseMeasureHold(ctx, m.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) OnStoreRetired(ctx context.Context, e seller.StoreRetired) error {
	q := store.New(s.d.DB.Conn(ctx))
	now := e.OccurredAt
	storeIDs := []ids.StoreID{e.StoreID}
	voided, err := q.VoidOpenMatchReviewsByStores(ctx, store.VoidOpenMatchReviewsByStoresParams{StoreIds: ids.UUIDs(storeIDs), Now: &now})
	if err != nil {
		return err
	}
	var reviewHolds []preservationUpdate
	for _, review := range voided {
		hold, ok, err := reviewHold(review)
		if err != nil {
			return err
		}
		if ok {
			reviewHolds = append(reviewHolds, hold)
		}
	}
	refs, err := q.ActiveMeasureEvidenceRefsByStore(ctx, ids.UUIDs(storeIDs))
	if err != nil {
		return err
	}
	until := now.Add(retention.Period(retention.StoreClosure))
	var measureHolds []preservationUpdate
	for _, ref := range refs {
		owner, ok := preservationOwner(contentkind.EvidenceOwnerKind(*ref.EvidenceOwnerKind))
		if !ok {
			return errors.New("seller/measure: unknown evidence owner")
		}
		hold := preservationUpdate{owner: owner, holder: preservation.Holder{Kind: preservation.HolderMeasure, ID: ref.MeasureID.UUID()}, until: until}
		if !slices.Contains(measureHolds, hold) {
			measureHolds = append(measureHolds, hold)
		}
	}
	if len(measureHolds) == 0 && len(reviewHolds) == 0 {
		return nil
	}
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		for _, hold := range measureHolds {
			if err := s.pres.ShortenUntil(ctx, hold.owner, hold.holder, hold.until); err != nil {
				return err
			}
		}
		for _, hold := range reviewHolds {
			if err := s.pres.Release(ctx, hold.owner, hold.holder); err != nil {
				return err
			}
		}
		return nil
	})
}

func closedNotice(review store.ModerationMatchReview, status sanction.MatchReviewStatus) contentaction.ReviewClosing {
	return contentaction.ReviewClosing{
		ReviewID: review.ID, StoreID: review.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Kind(review.ContentKind), ID: review.ContentID},
		ContentAllowed: status == sanction.MatchReviewReleased || status == sanction.MatchReviewVoided,
		EvidenceRef:    sanction.EvidenceRefOf(review.EvidenceOwnerKind, review.EvidenceSnapshotID),
	}
}

func reviewHold(review store.ModerationMatchReview) (preservationUpdate, bool, error) {
	if review.EvidenceOwnerKind == nil {
		return preservationUpdate{}, false, nil
	}
	owner, ok := preservationOwner(contentkind.EvidenceOwnerKind(*review.EvidenceOwnerKind))
	if !ok {
		return preservationUpdate{}, false, errors.New("seller/measure: unknown match review evidence owner")
	}
	return preservationUpdate{owner: owner, holder: preservation.Holder{Kind: preservation.HolderMatchReview, ID: review.ID.UUID()}}, true, nil
}
