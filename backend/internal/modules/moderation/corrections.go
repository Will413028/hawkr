package moderation

import (
	"context"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type CorrectionInput = sanction.CorrectionInput

type CorrectionReason = sanction.CorrectionReason

type CorrectionEntry = sanction.CorrectionEntry

type SameImageSubject = sanction.SameImageSubject

type SameImageSample = sanction.SameImageSample

type SampleCorrection = sanction.SampleCorrection

type ReactivateSamplesInput = sanction.ReactivateSamplesInput

type CorrectionStats = sanction.CorrectionStats

type ContentRematchArgs = sanction.ContentRematchArgs

type ContentReassessArgs = sanction.ContentReassessArgs

const (
	CorrectionNoViolation    = sanction.CorrectionNoViolation
	CorrectionWrongSample    = sanction.CorrectionWrongSample
	CorrectionReviewRelease  = sanction.CorrectionReviewRelease
	CorrectionAppealAccepted = sanction.CorrectionAppealAccepted
	CorrectionRevoke         = sanction.CorrectionRevoke
)

func (m *Module) SameImageSamples(ctx context.Context, subject SameImageSubject) ([]SameImageSample, error) {
	return m.measure.SameImageSamples(ctx, subject)
}

func (m *Module) ReviewSampleCorrections(ctx context.Context, reviewID ids.MatchReviewID) ([]SampleCorrection, error) {
	return m.measure.ReviewCorrections(ctx, reviewID)
}

func (m *Module) SampleCorrections(ctx context.Context, measureID ids.MeasureID) ([]SampleCorrection, error) {
	return m.measure.Corrections(ctx, measureID)
}

func (m *Module) ViolatingImagesCleared(ctx context.Context, measureID ids.MeasureID) (bool, error) {
	return m.measure.ViolatingImagesCleared(ctx, measureID)
}

func (m *Module) ReactivateSamples(ctx context.Context, in ReactivateSamplesInput) (SampleCorrection, error) {
	return m.measure.ReactivateSamples(ctx, in)
}

func (m *Module) CorrectionStats(ctx context.Context, from, to time.Time) (CorrectionStats, error) {
	return m.measure.CorrectionStats(ctx, from, to)
}

func (m *Module) PriorClearanceTimes(ctx context.Context, storeID ids.StoreID, prints []contentaction.ImagePrint) (map[ids.AssetID]time.Time, error) {
	return m.measure.PriorClearanceTimes(ctx, storeID, prints)
}

func (m *Module) ClearedSnapshotImages(ctx context.Context, snapshot contentkind.EvidenceSnapshotRef, content contentkind.ContentRef, storeID ids.StoreID) (map[ids.AssetID]time.Time, error) {
	return m.measure.ClearedSnapshotImages(ctx, snapshot, content, storeID)
}

func refuseBuyerCorrection(in CorrectionInput) error {
	if in.Reason != "" || len(in.SeenSampleIDs) > 0 {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "buyer measures do not take a lift reason").On("Correction")
	}
	return nil
}
