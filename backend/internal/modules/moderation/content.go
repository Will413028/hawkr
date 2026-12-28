package moderation

import (
	"context"
	"fmt"
	"maps"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/buyermeasure"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/measure"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
)

type sanctionContent interface {
	measure.Content
	buyermeasure.Content
}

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

type reviewOwner interface {
	OpenMatchReview(context.Context, contentaction.ReviewOpening) error
	CloseMatchReview(context.Context, contentaction.ReviewClosing) error
}

func (o contentOwners) takedownOwners() []takedownOwner {
	return []takedownOwner{o.catalog, o.review, o.im, o.social}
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

func (o contentOwners) ReleaseBuyerTakedown(ctx context.Context, release contentaction.Release) (bool, error) {
	if err := o.Release(ctx, []contentaction.Release{release}, nil, nil); err != nil {
		return false, err
	}
	for _, ref := range release.Contents {
		visible, err := o.buyerContentVisible(ctx, ref)
		if err != nil || !visible {
			return false, err
		}
	}
	return true, nil
}

func (o contentOwners) buyerContentVisible(ctx context.Context, ref contentkind.ContentRef) (bool, error) {
	switch ref.Kind {
	case contentkind.Comment, contentkind.ForumEntry:
		return o.social.ContentVisible(ctx, ref.ID)
	case contentkind.ChatMessage:
		return o.im.ContentVisible(ctx, ref.ID)
	case contentkind.Review:
		return o.review.ContentVisible(ctx, ref.ID)
	case contentkind.Post, contentkind.ReviewReply, contentkind.Product, contentkind.Buyer, contentkind.Store:
	}
	return false, fmt.Errorf("moderation：買家內容下架不含 %s", ref.Kind)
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
