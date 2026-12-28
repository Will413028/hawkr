package product

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type Matcher interface {
	Match(context.Context, contentmatch.Content, uuid.UUID) (contentmatch.MatchHit, bool, error)
}

type FingerprintReader interface {
	ImageFingerprints(context.Context, db.DBTX, []uuid.UUID) (map[uuid.UUID]media.ImageFingerprint, error)
}

func (s *Service) MatchContent(ctx context.Context, productID, onlyMeasureID uuid.UUID) (contentmatch.ContentHit, error) {
	var out contentmatch.ContentHit
	p, err := s.GetAdmin(ctx, productID)
	if errors.Is(err, model.ErrProductNotFound) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	assetIDs := model.ImageAssetIDs(p)
	if p.Status == model.StatusDraft || len(assetIDs) == 0 {
		return out, nil
	}
	out.StoreID, out.Identity = p.StoreID, model.ProductIdentity(p)
	byAsset, err := s.d.Fingerprints.ImageFingerprints(ctx, s.d.DB.Conn(ctx), assetIDs)
	if err != nil {
		return out, err
	}
	fingerprints := make([]contentmatch.ImageFingerprint, 0, len(byAsset))
	for _, id := range assetIDs {
		if fp, ok := byAsset[id]; ok {
			fingerprints = append(fingerprints, contentmatch.ImageFingerprint{Hash: fp.Hash, Quality: fp.Quality})
		}
	}
	accountID, err := s.d.StoreAccount(ctx, p.StoreID)
	if err != nil {
		return out, err
	}
	out.MatchHit, out.Found, err = s.d.Matcher.Match(ctx, contentmatch.Content{
		Kind: contentkind.Product, ID: p.ID, Identity: out.Identity, AccountID: accountID, Title: p.Title, Fingerprints: fingerprints,
	}, onlyMeasureID)
	return out, err
}

func (s *Service) holdIfMatched(ctx context.Context, productID uuid.UUID) error {
	hit, err := s.MatchContent(ctx, productID, uuid.Nil())
	if err != nil {
		return fmt.Errorf("catalog: match content of product %s: %w", productID, err)
	}
	if hit.Found && hit.Confidence == contentmatch.MatchConfidenceHigh {
		if err := s.q(ctx).InsertMatchHold(ctx, store.InsertMatchHoldParams{ProductID: productID, CreatedAt: s.d.Now()}); err != nil {
			return fmt.Errorf("catalog: hold matched product %s: %w", productID, err)
		}
		return nil
	}
	if err := s.q(ctx).DeleteMatchHold(ctx, productID); err != nil {
		return fmt.Errorf("catalog: clear match hold of product %s: %w", productID, err)
	}
	return nil
}

func (s *Service) ReleaseHold(ctx context.Context, productID uuid.UUID, identity string) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		p, err := s.LockForEvidence(ctx, productID)
		if errors.Is(err, model.ErrProductNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if model.ProductIdentity(p) != identity {
			return nil
		}
		if err := s.q(ctx).DeleteMatchHold(ctx, productID); err != nil {
			return fmt.Errorf("catalog: release match hold of product %s: %w", productID, err)
		}
		return nil
	})
}

func (s *Service) ClearStoreHolds(ctx context.Context, storeID int64) error {
	if err := s.q(ctx).DeleteStoreMatchHolds(ctx, storeID); err != nil {
		return fmt.Errorf("catalog: clear match holds of store %d: %w", storeID, err)
	}
	return nil
}

func (s *Service) ListScreenable(ctx context.Context, accountIDs []int64, after uuid.UUID, limit int32) ([]uuid.UUID, error) {
	var storeIDs []int64
	for _, accountID := range accountIDs {
		ids, err := s.d.StoreIDsByAccount(ctx, accountID)
		if err != nil {
			return nil, err
		}
		storeIDs = append(storeIDs, ids...)
	}
	slices.Sort(storeIDs)
	storeIDs = slices.Compact(storeIDs)
	if len(storeIDs) == 0 {
		return nil, nil
	}
	ids, err := s.q(ctx).ListScreenableProducts(ctx, store.ListScreenableProductsParams{StoreIds: storeIDs, AfterID: after, PageSize: limit})
	if err != nil {
		return nil, fmt.Errorf("catalog: list screenable products: %w", err)
	}
	return ids, nil
}
