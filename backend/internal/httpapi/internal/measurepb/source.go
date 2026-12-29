package measurepb

import (
	"context"
	"fmt"
	"uuid"

	catalogpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/catalog/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/evidencepb"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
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

type CatalogEvidence interface {
	EvidenceSnapshotsByIDs(ctx context.Context, ids []uuid.UUID) ([]catalog.EvidenceSnapshot, error)
}

type OwnerContents struct {
	social  SocialEvidence
	im      IMEvidence
	review  ReviewEvidence
	catalog CatalogEvidence
}

func NewContentSource(s SocialEvidence, i IMEvidence, r ReviewEvidence, c CatalogEvidence) *OwnerContents {
	return &OwnerContents{social: s, im: i, review: r, catalog: c}
}

func (o *OwnerContents) AvailableLinks(ctx context.Context, postIDs []uuid.UUID, threads []social.ForumThread) (social.LinkAvailability, error) {
	return o.social.AvailableLinks(ctx, postIDs, threads)
}

func (o *OwnerContents) MeasureEvidence(ctx context.Context, ms []moderation.Measure, full bool) (map[EvidenceKey]Evidence, error) {
	var refs []contentkind.EvidenceSnapshotRef
	for _, m := range ms {
		for _, c := range m.Contents {
			if c.EvidenceRef != nil {
				refs = append(refs, *c.EvidenceRef)
			}
		}
	}
	snapshots, err := o.SnapshotEvidence(ctx, refs)
	if err != nil {
		return nil, err
	}
	out := make(map[EvidenceKey]Evidence)
	for _, m := range ms {
		for _, c := range m.Contents {
			if c.EvidenceRef == nil {
				continue
			}
			e, ok := snapshots[c.EvidenceRef.SnapshotID]
			if !ok {
				continue
			}
			if !full {
				e.Body = moderation.Excerpt(e.Body)
			}
			out[EvidenceKey{MeasureID: m.ID, Kind: c.Kind, ID: c.ID}] = e
		}
	}
	return out, nil
}

func (o *OwnerContents) SnapshotEvidence(ctx context.Context, refs []contentkind.EvidenceSnapshotRef) (map[uuid.UUID]Evidence, error) {
	ids := make(map[contentkind.EvidenceOwnerKind][]uuid.UUID)
	for _, ref := range refs {
		switch ref.OwnerKind {
		case contentkind.EvidenceOwnerSocial, contentkind.EvidenceOwnerIM, contentkind.EvidenceOwnerReview, contentkind.EvidenceOwnerCatalog:
			ids[ref.OwnerKind] = append(ids[ref.OwnerKind], ref.SnapshotID)
		default:
			return nil, fmt.Errorf("httpapi/measurepb: unknown evidence owner kind %q", ref.OwnerKind)
		}
	}
	out := make(map[uuid.UUID]Evidence)
	if refs := ids[contentkind.EvidenceOwnerSocial]; len(refs) > 0 {
		rows, err := o.social.EvidenceSnapshotsByIDs(ctx, refs)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			e := Evidence{State: moderation.SnapshotCaptured, Body: r.Content.Body, AuthoredAt: r.Content.AuthoredAt}
			for _, image := range r.Content.Images {
				e.Images = append(e.Images, evidencepb.Image(r.ID, image.OriginalAssetID, image.SecureAssetID, "", image.RepostDetectable()))
			}
			if r.Kind == contentkind.ForumEntry {
				e.Link = EvidenceLink{StoreID: r.StoreID, ThreadID: r.Content.ThreadID}
			} else {
				e.Link = EvidenceLink{PostID: r.Content.PostID}
			}
			out[r.ID] = e
		}
	}
	if refs := ids[contentkind.EvidenceOwnerIM]; len(refs) > 0 {
		rows, err := o.im.EvidenceSnapshotsByIDs(ctx, refs)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			e := Evidence{State: moderation.SnapshotCaptured, Body: r.Content.Body, AuthoredAt: r.Content.AuthoredAt}
			for _, image := range r.Content.Images {
				e.Images = append(e.Images, evidencepb.Image(r.ID, image.OriginalAssetID, image.SecureAssetID, "", false))
			}
			out[r.ID] = e
		}
	}
	if refs := ids[contentkind.EvidenceOwnerReview]; len(refs) > 0 {
		rows, err := o.review.EvidenceSnapshotsByIDs(ctx, refs)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			e := Evidence{State: moderation.SnapshotCaptured, Body: r.Content.Body, AuthoredAt: r.Content.AuthoredAt}
			if r.Kind != contentkind.ReviewReply {
				for _, image := range r.Content.Images {
					e.Images = append(e.Images, evidencepb.Image(r.ID, image.OriginalAssetID, image.SecureAssetID, "", false))
				}
			}
			out[r.ID] = e
		}
	}
	if refs := ids[contentkind.EvidenceOwnerCatalog]; len(refs) > 0 {
		rows, err := o.catalog.EvidenceSnapshotsByIDs(ctx, refs)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[r.ID] = Evidence{State: moderation.SnapshotCaptured, Body: r.Content.Title, Images: productImages(r)}
		}
	}
	return out, nil
}

func productImages(s catalog.EvidenceSnapshot) []*catalogpb.EvidenceImage {
	var all []catalog.EvidenceSnapshotImage
	all = append(all, s.Content.Gallery...)
	for _, block := range s.Content.Description {
		if block.Image != nil {
			all = append(all, *block.Image)
		}
	}
	var out []*catalogpb.EvidenceImage
	seen := make(map[uuid.UUID]bool, len(all))
	for _, image := range all {
		if !seen[image.SecureAssetID] {
			seen[image.SecureAssetID] = true
			out = append(out, evidencepb.Image(s.ID, image.OriginalAssetID, image.SecureAssetID, image.Alt, image.RepostDetectable()))
		}
	}
	return out
}
