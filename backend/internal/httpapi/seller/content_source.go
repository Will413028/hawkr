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
	EvidenceExcerpts(ctx context.Context, source string, sourceIDs []uuid.UUID, excerptRunes int32) ([]social.EvidenceExcerpt, error)
}

type IMEvidence interface {
	EvidenceSnapshots(ctx context.Context, source string, sourceIDs []uuid.UUID) ([]im.EvidenceSnapshot, error)
	EvidenceExcerpts(ctx context.Context, source string, sourceIDs []uuid.UUID, excerptRunes int32) ([]im.EvidenceExcerpt, error)
}

type ReviewEvidence interface {
	EvidenceSnapshots(ctx context.Context, source string, sourceIDs []uuid.UUID) ([]review.EvidenceSnapshot, error)
	EvidenceExcerpts(ctx context.Context, source string, sourceIDs []uuid.UUID, excerptRunes int32) ([]review.EvidenceExcerpt, error)
}

type CaseSnapshots interface {
	CaseSnapshotViews(ctx context.Context, ids []uuid.UUID) ([]moderation.CaseSnapshotView, error)
	CaseSnapshotExcerpts(ctx context.Context, ids []uuid.UUID, excerptRunes int32) ([]moderation.CaseSnapshotView, error)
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

func (o *OwnerContents) MeasureEvidence(ctx context.Context, ms []model.Measure, full bool) (map[EvidenceKey]Evidence, error) {
	out := make(map[EvidenceKey]Evidence)
	var socialIDs, imIDs, reviewIDs, caseIDs []uuid.UUID
	caseOf := make(map[uuid.UUID][]EvidenceKey)
	for _, m := range ms {
		for _, c := range m.Contents {
			key := EvidenceKey{MeasureID: m.ID, Kind: c.Kind, ID: c.ID}
			switch {
			case c.Kind == contentkind.Product:
				out[key] = Evidence{State: model.SnapshotOwnerHeld}
			case c.CaseSnapshotID != nil:
				caseIDs = append(caseIDs, *c.CaseSnapshotID)
				caseOf[*c.CaseSnapshotID] = append(caseOf[*c.CaseSnapshotID], key)
			case c.Kind.Social():
				socialIDs = append(socialIDs, m.ID)
			case c.Kind == contentkind.ChatMessage:
				imIDs = append(imIDs, m.ID)
			case c.Kind == contentkind.ReviewReply:
				reviewIDs = append(reviewIDs, m.ID)
			}
		}
	}
	var views []moderation.CaseSnapshotView
	var err error
	if len(caseIDs) > 0 && full {
		views, err = o.cases.CaseSnapshotViews(ctx, caseIDs)
	} else if len(caseIDs) > 0 {
		views, err = o.cases.CaseSnapshotExcerpts(ctx, caseIDs, int32(model.ExcerptRunes)+1)
	}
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
	if full {
		var socialRows []social.EvidenceSnapshot
		if len(socialIDs) > 0 {
			socialRows, err = o.social.EvidenceSnapshots(ctx, social.EvidenceSourceMeasure, socialIDs)
		}
		if err != nil {
			return nil, err
		}
		for _, r := range socialRows {
			e := Evidence{State: model.SnapshotCaptured, Body: r.Content.Body, AuthoredAt: r.Content.AuthoredAt, ImageCount: int32(len(r.Content.Images))} //nolint:gosec
			if r.Kind == contentkind.ForumEntry {
				e.Link = EvidenceLink{StoreID: r.StoreID, ThreadID: r.Content.ThreadID}
			} else {
				e.Link = EvidenceLink{PostID: r.Content.PostID}
			}
			out[EvidenceKey{MeasureID: r.SourceID, Kind: model.ContentKind(r.Kind), ID: r.ContentID}] = e
		}
		var imRows []im.EvidenceSnapshot
		if len(imIDs) > 0 {
			imRows, err = o.im.EvidenceSnapshots(ctx, im.EvidenceSourceMeasure, imIDs)
		}
		if err != nil {
			return nil, err
		}
		for _, r := range imRows {
			out[EvidenceKey{MeasureID: r.SourceID, Kind: model.ContentKind(r.Kind), ID: r.ContentID}] = Evidence{State: model.SnapshotCaptured, Body: r.Content.Body, AuthoredAt: r.Content.AuthoredAt, ImageCount: int32(len(r.Content.Images))} //nolint:gosec
		}
		var reviewRows []review.EvidenceSnapshot
		if len(reviewIDs) > 0 {
			reviewRows, err = o.review.EvidenceSnapshots(ctx, review.EvidenceSourceMeasure, reviewIDs)
		}
		if err != nil {
			return nil, err
		}
		for _, r := range reviewRows {
			out[EvidenceKey{MeasureID: r.SourceID, Kind: model.ContentKind(r.Kind), ID: r.ContentID}] = Evidence{State: model.SnapshotCaptured, Body: r.Content.Body, AuthoredAt: r.Content.AuthoredAt}
		}
	} else {
		var socialRows []social.EvidenceExcerpt
		if len(socialIDs) > 0 {
			socialRows, err = o.social.EvidenceExcerpts(ctx, social.EvidenceSourceMeasure, socialIDs, int32(model.ExcerptRunes)+1)
		}
		if err != nil {
			return nil, err
		}
		for _, r := range socialRows {
			e := Evidence{State: model.SnapshotCaptured, Body: r.Excerpt, AuthoredAt: r.AuthoredAt, ImageCount: r.ImageCount}
			if r.Kind == contentkind.ForumEntry {
				e.Link = EvidenceLink{StoreID: r.StoreID, ThreadID: r.ThreadID}
			} else {
				e.Link = EvidenceLink{PostID: r.PostID}
			}
			out[EvidenceKey{MeasureID: r.SourceID, Kind: model.ContentKind(r.Kind), ID: r.ContentID}] = e
		}
		var imRows []im.EvidenceExcerpt
		if len(imIDs) > 0 {
			imRows, err = o.im.EvidenceExcerpts(ctx, im.EvidenceSourceMeasure, imIDs, int32(model.ExcerptRunes)+1)
		}
		if err != nil {
			return nil, err
		}
		for _, r := range imRows {
			out[EvidenceKey{MeasureID: r.SourceID, Kind: model.ContentKind(r.Kind), ID: r.ContentID}] = Evidence{State: model.SnapshotCaptured, Body: r.Excerpt, AuthoredAt: r.AuthoredAt, ImageCount: r.ImageCount}
		}
		var reviewRows []review.EvidenceExcerpt
		if len(reviewIDs) > 0 {
			reviewRows, err = o.review.EvidenceExcerpts(ctx, review.EvidenceSourceMeasure, reviewIDs, int32(model.ExcerptRunes)+1)
		}
		if err != nil {
			return nil, err
		}
		for _, r := range reviewRows {
			out[EvidenceKey{MeasureID: r.SourceID, Kind: model.ContentKind(r.Kind), ID: r.ContentID}] = Evidence{State: model.SnapshotCaptured, Body: r.Excerpt, AuthoredAt: r.AuthoredAt}
		}
	}
	return out, nil
}
