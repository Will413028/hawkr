package measurepb

import (
	"context"
	"math"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
)

type SocialEvidence interface {
	AvailableLinks(ctx context.Context, postIDs []uuid.UUID, threads []social.ForumThread) (social.LinkAvailability, error)
	EvidenceSnapshotsByIDs(ctx context.Context, ids []uuid.UUID) ([]social.EvidenceSnapshot, error)
}

type IMEvidence interface {
	EvidenceSnapshotsByIDs(ctx context.Context, ids []uuid.UUID) ([]im.EvidenceSnapshot, error)
}

type ReviewEvidence interface {
	EvidenceSnapshotsByIDs(ctx context.Context, ids []uuid.UUID) ([]review.EvidenceSnapshot, error)
}

type OwnerContents struct {
	social SocialEvidence
	im     IMEvidence
	review ReviewEvidence
}

func NewContentSource(s SocialEvidence, i IMEvidence, r ReviewEvidence) *OwnerContents {
	return &OwnerContents{social: s, im: i, review: r}
}

func (o *OwnerContents) AvailableLinks(ctx context.Context, postIDs []uuid.UUID, threads []social.ForumThread) (social.LinkAvailability, error) {
	return o.social.AvailableLinks(ctx, postIDs, threads)
}

func imageCount(count int) int32 {
	if count < 0 {
		return 0
	}
	if count > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(count)
}

func (o *OwnerContents) MeasureEvidence(ctx context.Context, ms []moderation.Measure, full bool) (map[EvidenceKey]Evidence, error) {
	out := make(map[EvidenceKey]Evidence)
	var socialRefs, imRefs, reviewRefs []uuid.UUID
	refKeys := make(map[uuid.UUID][]EvidenceKey)
	for _, m := range ms {
		for _, c := range m.Contents {
			key := EvidenceKey{MeasureID: m.ID, Kind: c.Kind, ID: c.ID}
			if c.Kind == contentkind.Product {
				out[key] = Evidence{State: moderation.SnapshotOwnerHeld}
				continue
			}
			if c.EvidenceRef != nil {
				refKeys[c.EvidenceRef.SnapshotID] = append(refKeys[c.EvidenceRef.SnapshotID], key)
				switch c.EvidenceRef.OwnerKind {
				case contentkind.EvidenceOwnerSocial:
					socialRefs = append(socialRefs, c.EvidenceRef.SnapshotID)
				case contentkind.EvidenceOwnerIM:
					imRefs = append(imRefs, c.EvidenceRef.SnapshotID)
				case contentkind.EvidenceOwnerReview:
					reviewRefs = append(reviewRefs, c.EvidenceRef.SnapshotID)
				case contentkind.EvidenceOwnerCatalog:
				}
			}
		}
	}
	if len(socialRefs) > 0 {
		rows, err := o.social.EvidenceSnapshotsByIDs(ctx, socialRefs)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			body := r.Content.Body
			if !full {
				body = moderation.Excerpt(body)
			}
			e := Evidence{State: moderation.SnapshotCaptured, Body: body, AuthoredAt: r.Content.AuthoredAt, ImageCount: imageCount(len(r.Content.Images))}
			if r.Kind == contentkind.ForumEntry {
				e.Link = EvidenceLink{StoreID: r.StoreID, ThreadID: r.Content.ThreadID}
			} else {
				e.Link = EvidenceLink{PostID: r.Content.PostID}
			}
			for _, key := range refKeys[r.ID] {
				out[key] = e
			}
		}
	}
	if len(imRefs) > 0 {
		rows, err := o.im.EvidenceSnapshotsByIDs(ctx, imRefs)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			body := r.Content.Body
			if !full {
				body = moderation.Excerpt(body)
			}
			e := Evidence{State: moderation.SnapshotCaptured, Body: body, AuthoredAt: r.Content.AuthoredAt, ImageCount: imageCount(len(r.Content.Images))}
			for _, key := range refKeys[r.ID] {
				out[key] = e
			}
		}
	}
	if len(reviewRefs) > 0 {
		rows, err := o.review.EvidenceSnapshotsByIDs(ctx, reviewRefs)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			body := r.Content.Body
			if !full {
				body = moderation.Excerpt(body)
			}
			e := Evidence{State: moderation.SnapshotCaptured, Body: body, AuthoredAt: r.Content.AuthoredAt, ImageCount: imageCount(len(r.Content.Images))}
			for _, key := range refKeys[r.ID] {
				out[key] = e
			}
		}
	}
	return out, nil
}
