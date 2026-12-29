package moderation

import (
	"context"
	"fmt"
	"maps"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
)

type contentOwners struct {
	catalog *catalog.Module
	review  *review.Module
	im      *im.Module
	social  *social.Module
}

type takedownOwner interface {
	ApplyTakedown(context.Context, contentaction.Takedown) (map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef, error)
	ReleaseTakedown(context.Context, contentaction.Release) error
}

type sampleOwner interface {
	RegisterViolatingImages(context.Context, contentaction.SampleRegistration) (int, error)
}

type reviewOwner interface {
	OpenMatchReview(context.Context, contentaction.ReviewOpening) error
	CloseMatchReview(context.Context, contentaction.ReviewClosing) error
}

func (o contentOwners) takedownOwners() []takedownOwner {
	return []takedownOwner{o.catalog, o.review, o.im, o.social}
}

func (o contentOwners) RegisterViolatingImages(ctx context.Context, in contentaction.SampleRegistration) (int, error) {
	var owner sampleOwner
	switch in.Content.Kind {
	case contentkind.Product:
		owner = o.catalog
	case contentkind.Post:
		owner = o.social
	case contentkind.Comment, contentkind.ForumEntry, contentkind.ChatMessage, contentkind.Review, contentkind.ReviewReply, contentkind.Buyer, contentkind.Store:
		return 0, fmt.Errorf("moderation: %s content has no sampled images", in.Content.Kind)
	default:
		return 0, fmt.Errorf("moderation: %s content has no sampled images", in.Content.Kind)
	}
	return owner.RegisterViolatingImages(ctx, in)
}

func (o contentOwners) CurrentImages(ctx context.Context, ref contentkind.ContentRef) (contentaction.CurrentContent, bool, error) {
	switch ref.Kind {
	case contentkind.Product:
		return o.catalog.CurrentImages(ctx, ref.ID)
	case contentkind.Post:
		return o.social.CurrentImages(ctx, ref.ID)
	case contentkind.Comment, contentkind.ForumEntry, contentkind.ChatMessage, contentkind.Review, contentkind.ReviewReply, contentkind.Buyer, contentkind.Store:
		return contentaction.CurrentContent{}, false, nil
	default:
		return contentaction.CurrentContent{}, false, nil
	}
}

func (o contentOwners) reviewOwners() []reviewOwner {
	return []reviewOwner{o.catalog, o.social}
}

func (o contentOwners) ApplyTakedown(ctx context.Context, takedown contentaction.Takedown) (map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef, error) {
	refs := make(map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef, len(takedown.EvidenceSnapshots))
	maps.Copy(refs, takedown.EvidenceSnapshots)
	for _, owner := range o.takedownOwners() {
		takedown.EvidenceSnapshots = refs
		frozen, err := owner.ApplyTakedown(ctx, takedown)
		if err != nil {
			return nil, err
		}
		maps.Copy(refs, frozen)
	}
	return refs, nil
}

func (o contentOwners) Release(ctx context.Context, releases []contentaction.Release, closings []contentaction.ReviewClosing, openings []contentaction.ReviewOpening) error {
	for _, owner := range o.takedownOwners() {
		for _, release := range releases {
			if err := owner.ReleaseTakedown(ctx, release); err != nil {
				return err
			}
		}
		reviewer, ok := owner.(reviewOwner)
		if !ok {
			continue
		}
		for _, closing := range closings {
			if err := reviewer.CloseMatchReview(ctx, closing); err != nil {
				return err
			}
		}
		for _, opening := range openings {
			if err := reviewer.OpenMatchReview(ctx, opening); err != nil {
				return err
			}
		}
	}
	return nil
}

func (o contentOwners) OpenMatchReview(ctx context.Context, opening contentaction.ReviewOpening) error {
	for _, owner := range o.reviewOwners() {
		if err := owner.OpenMatchReview(ctx, opening); err != nil {
			return err
		}
	}
	return nil
}

func (o contentOwners) CloseMatchReview(ctx context.Context, closing contentaction.ReviewClosing) error {
	for _, owner := range o.reviewOwners() {
		if err := owner.CloseMatchReview(ctx, closing); err != nil {
			return err
		}
	}
	return nil
}

type orderEvidence struct{ catalog *catalog.Module }

func (o orderEvidence) CaptureOrderEvidence(ctx context.Context, capture contentaction.OrderCapture) error {
	return o.catalog.CaptureOrderEvidence(ctx, capture)
}

func (o orderEvidence) ExtendOrderEvidence(ctx context.Context, hold contentaction.OrderHold) ([]uuid.UUID, error) {
	return o.catalog.ExtendOrderEvidence(ctx, hold)
}

func (o orderEvidence) ReleaseOrderEvidence(ctx context.Context, orderID uuid.UUID) error {
	return o.catalog.ReleaseOrderEvidence(ctx, orderID)
}

type snapshotImages struct {
	social  *social.Module
	review  *review.Module
	im      *im.Module
	catalog *catalog.Module
	buyer   *buyer.Module
	seller  *seller.Module
}

func (o snapshotImages) SnapshotImageIDs(ctx context.Context, ownerKind string, snapshotID uuid.UUID) ([]uuid.UUID, error) {
	ids := []uuid.UUID{snapshotID}
	switch contentkind.EvidenceOwnerKind(ownerKind) {
	case contentkind.EvidenceOwnerSocial:
		return imagesOfFirst(o.social.EvidenceSnapshotsByIDs(ctx, ids))
	case contentkind.EvidenceOwnerReview:
		return imagesOfFirst(o.review.EvidenceSnapshotsByIDs(ctx, ids))
	case contentkind.EvidenceOwnerIM:
		return imagesOfFirst(o.im.EvidenceSnapshotsByIDs(ctx, ids))
	case contentkind.EvidenceOwnerCatalog:
		return imagesOfFirst(o.catalog.EvidenceSnapshotsByIDs(ctx, ids))
	case "BUYER":
		return imagesOfFirst(o.buyer.EvidenceSnapshotsByIDs(ctx, ids))
	case "SELLER":
		return imagesOfFirst(o.seller.EvidenceSnapshotsByIDs(ctx, ids))
	}
	return nil, fmt.Errorf("moderation: unknown evidence owner kind %q", ownerKind)
}

func imagesOfFirst[T interface{ SecureImageIDs() []uuid.UUID }](snapshots []T, err error) ([]uuid.UUID, error) {
	if err != nil || len(snapshots) == 0 {
		return nil, err
	}
	return snapshots[0].SecureImageIDs(), nil
}
