package measure

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (s *Service) SameImageSamples(ctx context.Context, subject sanction.SameImageSubject) ([]sanction.SameImageSample, error) {
	if (subject.MeasureID.IsZero()) == (subject.ReviewID.IsZero()) {
		return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "exactly one of measure and review is required").On("Subject")
	}
	q := store.New(s.d.DB.Conn(ctx))
	var review store.ModerationMatchReview
	var err error
	lifting := subject.MeasureID
	if !subject.MeasureID.IsZero() {
		row, rowErr := q.MeasureByID(ctx, subject.MeasureID)
		if rowErr != nil {
			return nil, measureReadError(ctx, rowErr)
		}
		if !fromContentMatch(row) {
			return nil, correctionNotAllowed()
		}
		review, err = q.MatchReviewOfMeasure(ctx, row.ID.UUID())
	} else {
		review, err = q.MatchReviewByID(ctx, subject.ReviewID.UUID())
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.ForUser(apperr.KindNotFound, text.MeasureReviewItemNotFound())
	}
	if err != nil {
		return nil, err
	}
	if lifting.IsZero() && review.MeasureID != nil {
		lifting = *review.MeasureID
	}
	event, err := s.d.ContentMatch.MatchEventByID(ctx, review.MatchEventID)
	if err != nil {
		return nil, err
	}
	fallback, err := hitFallbackAccounts(ctx, q, event)
	if err != nil {
		return nil, err
	}
	same, err := s.d.ContentMatch.SameImageSamples(ctx, event, fallback)
	if err != nil {
		return nil, err
	}
	revoking, err := s.liftedMeasures(ctx, q, lifting)
	if err != nil {
		return nil, err
	}
	needsReview := map[ids.MeasureID]bool{}
	out := make([]sanction.SameImageSample, 0, len(same.Samples))
	for _, sample := range same.Samples {
		view, err := s.sampleView(ctx, q, sample)
		if err != nil {
			return nil, err
		}
		manual, checked := needsReview[sample.MeasureID]
		if !checked && !slices.Contains(revoking, sample.MeasureID) {
			source, err := q.MeasureByID(ctx, sample.MeasureID)
			if err != nil {
				return nil, measureReadError(ctx, err)
			}
			if manual, err = s.restsOnlyOnDisabledImages(ctx, q, source, same.Samples); err != nil {
				return nil, err
			}
			needsReview[sample.MeasureID] = manual
		}
		view.SourceNeedsManualReview = manual
		out = append(out, view)
	}
	return out, nil
}

func (s *Service) liftedMeasures(ctx context.Context, q *store.Queries, measureID ids.MeasureID) ([]ids.MeasureID, error) {
	if measureID.IsZero() {
		return nil, nil
	}
	target, err := q.MeasureByID(ctx, measureID)
	if err != nil {
		return nil, measureReadError(ctx, err)
	}
	closure, err := s.cascadeClosure(ctx, q, target, false)
	if err != nil {
		return nil, err
	}
	return append(measureIDs(closure.measures), target.ID), nil
}

func (s *Service) ViolatingImagesCleared(ctx context.Context, measureID ids.MeasureID) (bool, error) {
	q := store.New(s.d.DB.Conn(ctx))
	row, err := q.MeasureByID(ctx, measureID)
	if err != nil {
		return false, measureReadError(ctx, err)
	}
	return s.restsOnlyOnDisabledImages(ctx, q, row, nil)
}

func (s *Service) sampleView(ctx context.Context, q *store.Queries, sample contentmatch.Sample) (sanction.SameImageSample, error) {
	out := sanction.SameImageSample{SampleID: sample.ID, SourceMeasureID: sample.MeasureID, OriginalAssetID: sample.AssetID}
	source, err := q.MeasureByID(ctx, sample.MeasureID)
	if err != nil {
		return out, measureReadError(ctx, err)
	}
	out.StoreID = *source.StoreID
	stores, err := s.d.Stores.StoreStandings(ctx, []ids.StoreID{out.StoreID})
	if err != nil {
		return out, err
	}
	out.StoreName = stores[out.StoreID].Name
	kind := contentkind.EvidenceOwnerCatalog
	if sample.ContentKind == contentkind.Post {
		kind = contentkind.EvidenceOwnerSocial
	}
	out.Snapshot = contentkind.EvidenceSnapshotRef{OwnerKind: kind, SnapshotID: sample.SnapshotID}
	prints, err := s.d.Content.SnapshotPrints(ctx, out.Snapshot, contentkind.ContentRef{Kind: sample.ContentKind, ID: sample.ContentID}, out.StoreID)
	if apperr.KindOf(err) == apperr.KindNotFound {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if i := slices.IndexFunc(prints, func(p contentaction.ImagePrint) bool { return p.AssetID == sample.AssetID }); i >= 0 {
		out.SecureAssetID = prints[i].SecureAssetID
	}
	return out, nil
}

func (s *Service) Corrections(ctx context.Context, measureID ids.MeasureID) ([]sanction.SampleCorrection, error) {
	q := store.New(s.d.DB.Conn(ctx))
	rows, err := q.MatchCorrectionsOfMeasure(ctx, measureID.UUID())
	if err != nil {
		return nil, err
	}
	return s.correctionViews(ctx, q, rows)
}

func (s *Service) ReviewCorrections(ctx context.Context, reviewID ids.MatchReviewID) ([]sanction.SampleCorrection, error) {
	q := store.New(s.d.DB.Conn(ctx))
	rows, err := q.MatchCorrectionsOfReview(ctx, reviewID.UUID())
	if err != nil {
		return nil, err
	}
	return s.correctionViews(ctx, q, rows)
}

func (s *Service) correctionViews(ctx context.Context, q *store.Queries, rows []store.ModerationMatchCorrection) ([]sanction.SampleCorrection, error) {
	reactivations, err := reactivationsOf(ctx, q, rows...)
	if err != nil {
		return nil, err
	}
	out := make([]sanction.SampleCorrection, len(rows))
	for i, row := range rows {
		if out[i], err = s.correctionView(ctx, row, reactivations[row.ID]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func reactivationsOf(ctx context.Context, q *store.Queries, rows ...store.ModerationMatchCorrection) (map[ids.MatchCorrectionID]*store.ModerationMatchCorrectionReactivation, error) {
	correctionIDs := make([]ids.MatchCorrectionID, len(rows))
	for i, row := range rows {
		correctionIDs[i] = row.ID
	}
	found, err := q.MatchCorrectionReactivations(ctx, ids.UUIDs(correctionIDs))
	if err != nil {
		return nil, err
	}
	out := make(map[ids.MatchCorrectionID]*store.ModerationMatchCorrectionReactivation, len(found))
	for _, reactivation := range found {
		out[reactivation.CorrectionID] = &reactivation
	}
	return out, nil
}

func (s *Service) correctionView(ctx context.Context, row store.ModerationMatchCorrection, reactivation *store.ModerationMatchCorrectionReactivation) (sanction.SampleCorrection, error) {
	out := toCorrection(row)
	if reactivation != nil {
		out.ReactivatedByAdminID, out.ReactivatedAt = &reactivation.AdminID, &reactivation.CreatedAt
	}
	samples, err := s.d.ContentMatch.SamplesDisabledBy(ctx, row.ID)
	out.ReactivatableSamples = len(samples)
	return out, err
}

func toCorrection(row store.ModerationMatchCorrection) sanction.SampleCorrection {
	return sanction.SampleCorrection{
		ID: row.ID, Entry: sanction.CorrectionEntry(row.Entry), Reason: sanction.CorrectionReason(row.Reason), DisabledSampleIDs: row.DisabledSampleIds,
		AdminID: row.AdminID, CreatedAt: row.CreatedAt,
	}
}

func (s *Service) DisabledSamples(ctx context.Context, correctionID ids.MatchCorrectionID) ([]ids.BankEntryID, error) {
	samples, err := s.d.ContentMatch.SamplesDisabledBy(ctx, correctionID)
	if err != nil {
		return nil, err
	}
	return sampleIDs(samples), nil
}

func (s *Service) ReactivateSamples(ctx context.Context, in sanction.ReactivateSamplesInput) (sanction.SampleCorrection, error) {
	var out sanction.SampleCorrection
	if in.AdminID.IsZero() || in.Action == "" {
		return out, apperr.DeveloperOnly(apperr.KindInvalidInput, "admin and action are required").On("AdminID")
	}
	err := s.retryScope(ctx, func() error {
		return s.d.DB.InTx(ctx, func(ctx context.Context) error {
			q := store.New(s.d.DB.Conn(ctx))
			correction, err := q.MatchCorrectionByID(ctx, in.CorrectionID)
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotReactivatable()
			}
			if err != nil {
				return err
			}
			reactivations, err := reactivationsOf(ctx, q, correction)
			if err != nil {
				return err
			}
			view, err := s.correctionView(ctx, correction, reactivations[correction.ID])
			if err != nil {
				return err
			}
			if !view.CanReactivate() {
				return errNotReactivatable()
			}
			samples, err := s.d.ContentMatch.SamplesDisabledBy(ctx, correction.ID)
			if err != nil {
				return err
			}
			var accounts []ids.AccountID
			for _, sample := range samples {
				accounts = append(accounts, sample.OwnerAccountID)
			}
			if err := s.d.Stores.LockAccountStores(ctx, sortedUniqueAccounts(accounts)); err != nil {
				return err
			}
			now := s.now()
			inserted, err := q.InsertMatchCorrectionReactivation(ctx, store.InsertMatchCorrectionReactivationParams{CorrectionID: correction.ID, AdminID: in.AdminID, CreatedAt: now})
			if err != nil {
				return err
			}
			if inserted != 1 {
				return errNotReactivatable()
			}
			measures, err := s.d.ContentMatch.EnableSamples(ctx, correction.ID)
			if err != nil {
				return err
			}
			if err := s.d.ContentMatch.WithdrawClearance(ctx, *correction.ClearanceID, in.AdminID); err != nil {
				return err
			}
			for _, measureID := range measures {
				if err := s.enqueueBackfill(ctx, measureID); err != nil {
					return err
				}
			}
			out = toCorrection(correction)
			out.ReactivatedByAdminID, out.ReactivatedAt = &in.AdminID, &now
			event, err := s.d.ContentMatch.MatchEventByID(ctx, correction.MatchEventID)
			if err != nil {
				return err
			}
			target := event.EntryMeasureID
			if correction.MeasureID != nil {
				target = *correction.MeasureID
			}
			return s.audit(ctx, in.AdminID, in.Action, target, map[string]any{"correction_id": correction.ID.String()})
		})
	})
	return out, err
}

func errNotReactivatable() error {
	return apperr.ForUser(apperr.KindFailedPrecondition, text.MeasureCorrectionNotReactivatable())
}

func (s *Service) CorrectionStats(ctx context.Context, from, to time.Time) (sanction.CorrectionStats, error) {
	var out sanction.CorrectionStats
	if from.IsZero() || !to.After(from) {
		return out, apperr.DeveloperOnly(apperr.KindInvalidInput, "a period is required").On("Period")
	}
	q := store.New(s.d.DB.Conn(ctx))
	lifted, err := q.CountLiftedContentMatchMeasures(ctx, store.CountLiftedContentMatchMeasuresParams{FromTime: from.UTC(), ToTime: to.UTC()})
	if err != nil {
		return out, err
	}
	choices, err := q.CountImageChoices(ctx, store.CountImageChoicesParams{FromTime: from.UTC(), ToTime: to.UTC()})
	if err != nil {
		return out, err
	}
	return sanction.CorrectionStats{
		LiftedMeasures: lifted.Lifted, WrongSample: lifted.WrongSample,
		ImageChoices: choices.Chosen, WithoutViolatingImages: choices.WithoutViolatingImages,
	}, nil
}

func (s *Service) ClearedSnapshotImages(ctx context.Context, snapshot contentkind.EvidenceSnapshotRef, content contentkind.ContentRef, storeID ids.StoreID) (map[ids.AssetID]time.Time, error) {
	prints, err := s.d.Content.SnapshotPrints(ctx, snapshot, content, storeID)
	if apperr.KindOf(err) == apperr.KindNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.PriorClearanceTimes(ctx, storeID, prints)
}

func (s *Service) PriorClearanceTimes(ctx context.Context, storeID ids.StoreID, prints []contentaction.ImagePrint) (map[ids.AssetID]time.Time, error) {
	if len(prints) == 0 {
		return nil, nil
	}
	standing, err := s.d.Stores.StoreStanding(ctx, storeID)
	if err != nil {
		return nil, err
	}
	clearances, err := s.d.ContentMatch.PriorClearances(ctx, standing.AccountID)
	if err != nil {
		return nil, err
	}
	out := map[ids.AssetID]time.Time{}
	for _, print := range prints {
		if !print.Detectable {
			continue
		}
		if i := slices.IndexFunc(clearances, func(c contentmatch.PriorClearance) bool { return contentmatch.SameImage(c.Basis, print.Fingerprint) }); i >= 0 {
			out[print.AssetID] = clearances[i].CreatedAt
		}
	}
	return out, nil
}
