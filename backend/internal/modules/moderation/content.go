package moderation

import (
	"context"
	"fmt"
	"maps"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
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
	MatchContent(context.Context, contentkind.ContentRef, ids.MeasureID, ...ids.BankEntryID) (contentmatch.ContentHit, error)
	FreezeMatched(context.Context, contentkind.ContentRef, string) (contentkind.EvidenceSnapshotRef, bool, error)
	SnapshotPrints(context.Context, contentkind.EvidenceSnapshotRef, contentkind.ContentRef, ids.StoreID) ([]contentaction.ImagePrint, error)
}

type reviewOwner interface {
	OpenMatchReview(context.Context, contentaction.ReviewOpening) error
	CloseMatchReview(context.Context, contentaction.ReviewClosing) error
}

func (o contentOwners) takedownOwners() []takedownOwner {
	return []takedownOwner{o.catalog, o.review, o.im, o.social}
}

func (o contentOwners) sampled(kind contentkind.Kind) (sampleOwner, error) {
	switch kind {
	case contentkind.Product:
		return o.catalog, nil
	case contentkind.Post:
		return o.social, nil
	case contentkind.Comment, contentkind.ForumEntry, contentkind.ChatMessage, contentkind.Review, contentkind.ReviewReply, contentkind.Buyer, contentkind.Store:
		return nil, fmt.Errorf("moderation: %s content has no sampled images", kind)
	default:
		return nil, fmt.Errorf("moderation: %s content has no sampled images", kind)
	}
}

func (o contentOwners) RegisterViolatingImages(ctx context.Context, in contentaction.SampleRegistration) (int, error) {
	owner, err := o.sampled(in.Content.Kind)
	if err != nil {
		return 0, err
	}
	return owner.RegisterViolatingImages(ctx, in)
}

func (o contentOwners) MatchContent(ctx context.Context, ref contentkind.ContentRef, excluded []ids.BankEntryID) (contentmatch.ContentHit, error) {
	owner, err := o.sampled(ref.Kind)
	if err != nil {
		return contentmatch.ContentHit{}, err
	}
	return owner.MatchContent(ctx, ref, ids.MeasureID{}, excluded...)
}

func (o contentOwners) FreezeMatched(ctx context.Context, ref contentkind.ContentRef, identity string) (contentkind.EvidenceSnapshotRef, bool, error) {
	owner, err := o.sampled(ref.Kind)
	if err != nil {
		return contentkind.EvidenceSnapshotRef{}, false, err
	}
	return owner.FreezeMatched(ctx, ref, identity)
}

func (o contentOwners) SnapshotPrints(ctx context.Context, snapshot contentkind.EvidenceSnapshotRef, ref contentkind.ContentRef, storeID ids.StoreID) ([]contentaction.ImagePrint, error) {
	owner, err := o.sampled(ref.Kind)
	if err != nil {
		return nil, err
	}
	return owner.SnapshotPrints(ctx, snapshot, ref, storeID)
}

func (o contentOwners) CurrentImages(ctx context.Context, ref contentkind.ContentRef) (contentaction.CurrentContent, bool, error) {
	switch ref.Kind {
	case contentkind.Product:
		productID, _ := ref.Product()
		return o.catalog.CurrentImages(ctx, productID)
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

func (o orderEvidence) ExtendOrderEvidence(ctx context.Context, hold contentaction.OrderHold) ([]ids.ProductID, error) {
	return o.catalog.ExtendOrderEvidence(ctx, hold)
}

func (o orderEvidence) ReleaseOrderEvidence(ctx context.Context, authorityOrderID ids.AuthorityOrderID) error {
	return o.catalog.ReleaseOrderEvidence(ctx, authorityOrderID)
}

type snapshotImages struct {
	social  *social.Module
	review  *review.Module
	im      *im.Module
	catalog *catalog.Module
	buyer   *buyer.Module
	seller  *seller.Module
}

func (o snapshotImages) SnapshotImageIDs(ctx context.Context, ownerKind string, snapshotID uuid.UUID) ([]ids.AssetID, error) {
	snapshotIDs := []uuid.UUID{snapshotID}
	switch contentkind.EvidenceOwnerKind(ownerKind) {
	case contentkind.EvidenceOwnerSocial:
		return imagesOfFirst(o.social.EvidenceSnapshotsByIDs(ctx, snapshotIDs))
	case contentkind.EvidenceOwnerReview:
		return imagesOfFirst(o.review.EvidenceSnapshotsByIDs(ctx, snapshotIDs))
	case contentkind.EvidenceOwnerIM:
		return imagesOfFirst(o.im.EvidenceSnapshotsByIDs(ctx, snapshotIDs))
	case contentkind.EvidenceOwnerCatalog:
		return imagesOfFirst(o.catalog.EvidenceSnapshotsByIDs(ctx, snapshotIDs))
	case "BUYER":
		return imagesOfFirst(o.buyer.EvidenceSnapshotsByIDs(ctx, snapshotIDs))
	case "SELLER":
		return imagesOfFirst(o.seller.EvidenceSnapshotsByIDs(ctx, snapshotIDs))
	}
	return nil, fmt.Errorf("moderation: unknown evidence owner kind %q", ownerKind)
}

func imagesOfFirst[T interface{ SecureImageIDs() []ids.AssetID }](snapshots []T, err error) ([]ids.AssetID, error) {
	if err != nil || len(snapshots) == 0 {
		return nil, err
	}
	return snapshots[0].SecureImageIDs(), nil
}
