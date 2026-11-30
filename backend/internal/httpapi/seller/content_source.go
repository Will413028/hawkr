package seller

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
)

type SocialEvidence interface {
	AvailableLinks(ctx context.Context, postIDs []uuid.UUID, threads []social.ForumThread) (social.LinkAvailability, error)
	EvidenceSnapshots(ctx context.Context, source string, sourceIDs []uuid.UUID) ([]social.EvidenceSnapshot, error)
}

type IMEvidence interface {
	EvidenceSnapshots(ctx context.Context, source string, sourceIDs []uuid.UUID) ([]im.EvidenceSnapshot, error)
}

type ReviewEvidence interface {
	EvidenceSnapshots(ctx context.Context, source string, sourceIDs []uuid.UUID) ([]review.EvidenceSnapshot, error)
}

type CaseSnapshots interface {
	CaseSnapshotViews(ctx context.Context, ids []uuid.UUID) ([]moderation.CaseSnapshotView, error)
}

type OwnerContents struct {
	social SocialEvidence
	im     IMEvidence
	review ReviewEvidence
	cases  CaseSnapshots
}

func NewContentSource(s SocialEvidence, i IMEvidence, r ReviewEvidence, c CaseSnapshots) *OwnerContents {
	return &OwnerContents{social: s, im: i, review: r, cases: c}
}

func (o *OwnerContents) AvailableLinks(ctx context.Context, postIDs []uuid.UUID, threads []social.ForumThread) (social.LinkAvailability, error) {
	return o.social.AvailableLinks(ctx, postIDs, threads)
}

func (o *OwnerContents) MeasureEvidence(ctx context.Context, ms []model.Measure) (map[EvidenceKey]Evidence, error) {
	out := make(map[EvidenceKey]Evidence)
	var measureIDs, caseIDs []uuid.UUID
	caseOf := make(map[uuid.UUID][]EvidenceKey)
	for _, m := range ms {
		if len(m.Contents) > 0 {
			measureIDs = append(measureIDs, m.ID)
		}
		for _, c := range m.Contents {
			key := EvidenceKey{MeasureID: m.ID, Kind: c.Kind, ID: c.ID}
			switch {
			case c.Kind == contentkind.Product:
				out[key] = Evidence{State: model.SnapshotOwnerHeld}
			case c.CaseSnapshotID != nil:
				caseIDs = append(caseIDs, *c.CaseSnapshotID)
				caseOf[*c.CaseSnapshotID] = append(caseOf[*c.CaseSnapshotID], key)
			}
		}
	}
	if len(measureIDs) == 0 {
		return out, nil
	}
	views, err := o.cases.CaseSnapshotViews(ctx, caseIDs)
	if err != nil {
		return nil, err
	}
	for _, v := range views {
		for _, key := range caseOf[v.ID] {
			out[key] = Evidence{
				State: model.SnapshotCaptured, Body: v.Body, AuthoredAt: v.AuthoredAt, ImageCount: v.ImageCount,
				Link: EvidenceLink{PostID: v.PostID, StoreID: v.StoreID, ThreadID: v.ThreadID},
			}
		}
	}
	socialRows, err := o.social.EvidenceSnapshots(ctx, social.EvidenceSourceMeasure, measureIDs)
	if err != nil {
		return nil, err
	}
	for _, r := range socialRows {
		e := Evidence{State: model.SnapshotCaptured, Body: r.Content.Body, AuthoredAt: r.Content.AuthoredAt, ImageCount: int32(len(r.Content.Images))} //nolint:gosec // 一則內容的圖片張數遠小於 int32
		if r.Kind == contentkind.ForumEntry {
			e.Link = EvidenceLink{StoreID: r.StoreID, ThreadID: r.Content.ThreadID}
		} else {
			e.Link = EvidenceLink{PostID: r.Content.PostID}
		}
		out[EvidenceKey{MeasureID: r.SourceID, Kind: model.ContentKind(r.Kind), ID: r.ContentID}] = e
	}
	imRows, err := o.im.EvidenceSnapshots(ctx, im.EvidenceSourceMeasure, measureIDs)
	if err != nil {
		return nil, err
	}
	for _, r := range imRows {
		out[EvidenceKey{MeasureID: r.SourceID, Kind: model.ContentKind(r.Kind), ID: r.ContentID}] = Evidence{
			State: model.SnapshotCaptured, Body: r.Content.Body, AuthoredAt: r.Content.AuthoredAt, ImageCount: int32(len(r.Content.Images)), //nolint:gosec // 一則訊息最多一張圖
		}
	}
	reviewRows, err := o.review.EvidenceSnapshots(ctx, review.EvidenceSourceMeasure, measureIDs)
	if err != nil {
		return nil, err
	}
	for _, r := range reviewRows {
		out[EvidenceKey{MeasureID: r.SourceID, Kind: model.ContentKind(r.Kind), ID: r.ContentID}] = Evidence{
			State: model.SnapshotCaptured, Body: r.Content.Body, AuthoredAt: r.Content.AuthoredAt,
		}
	}
	return out, nil
}
