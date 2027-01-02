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
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Matcher interface {
	Match(context.Context, contentmatch.Content, ids.MeasureID, ...ids.BankEntryID) (contentmatch.MatchHit, bool, error)
	MatchesHigh(context.Context, contentmatch.Content) (bool, error)
}

type FingerprintReader interface {
	ImageFingerprints(context.Context, db.DBTX, []ids.AssetID) (map[ids.AssetID]media.ImageFingerprint, error)
}

func (s *Service) MatchContent(ctx context.Context, productID ids.ProductID, onlyMeasureID ids.MeasureID, excluded ...ids.BankEntryID) (contentmatch.ContentHit, error) {
	content, storeID, err := s.matchable(ctx, productID)
	out := contentmatch.ContentHit{StoreID: storeID, Identity: content.Identity}
	if err != nil || content.Identity == "" {
		return out, err
	}
	out.MatchHit, out.Found, err = s.d.Matcher.Match(ctx, content, onlyMeasureID, excluded...)
	return out, err
}

func (s *Service) matchable(ctx context.Context, productID ids.ProductID) (contentmatch.Content, ids.StoreID, error) {
	p, err := s.GetAdmin(ctx, productID)
	if errors.Is(err, model.ErrProductNotFound) {
		return contentmatch.Content{}, ids.StoreID{}, nil
	}
	if err != nil {
		return contentmatch.Content{}, ids.StoreID{}, err
	}
	assetIDs := model.ImageAssetIDs(p)
	if p.Status == model.StatusDraft || len(assetIDs) == 0 {
		return contentmatch.Content{}, ids.StoreID{}, nil
	}
	content := contentmatch.Content{Kind: contentkind.Product, ID: p.ID.UUID(), Identity: model.ProductIdentity(p), Title: p.Title}
	byAsset, err := s.d.Fingerprints.ImageFingerprints(ctx, s.d.DB.Conn(ctx), assetIDs)
	if err != nil {
		return content, p.StoreID, err
	}
	for _, id := range assetIDs {
		if fp, ok := byAsset[id]; ok {
			content.Fingerprints = append(content.Fingerprints, contentmatch.ImageFingerprint{AssetID: id, Hash: fp.Hash, Quality: fp.Quality})
		}
	}
	content.AccountID, err = s.d.StoreAccount(ctx, p.StoreID)
	return content, p.StoreID, err
}

func (s *Service) holdIfMatched(ctx context.Context, productID ids.ProductID) error {
	content, _, err := s.matchable(ctx, productID)
	if err != nil {
		return fmt.Errorf("catalog: read product %s to match: %w", productID, err)
	}
	high, err := s.d.Matcher.MatchesHigh(ctx, content)
	if err != nil {
		return fmt.Errorf("catalog: match content of product %s: %w", productID, err)
	}
	if high {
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

func (s *Service) ReleaseHold(ctx context.Context, productID ids.ProductID, identity string) error {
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

func (s *Service) ClearStoreHolds(ctx context.Context, storeID ids.StoreID) error {
	if err := s.q(ctx).DeleteStoreMatchHolds(ctx, storeID); err != nil {
		return fmt.Errorf("catalog: clear match holds of store %s: %w", storeID, err)
	}
	return nil
}

func (s *Service) ListScreenable(ctx context.Context, accountIDs []ids.AccountID, after uuid.UUID, limit int32) ([]uuid.UUID, error) {
	var storeIDs []ids.StoreID
	for _, accountID := range accountIDs {
		list, err := s.d.StoreIDsByAccount(ctx, accountID)
		if err != nil {
			return nil, err
		}
		storeIDs = append(storeIDs, list...)
	}
	slices.SortFunc(storeIDs, ids.StoreID.Compare)
	storeIDs = slices.Compact(storeIDs)
	if len(storeIDs) == 0 {
		return nil, nil
	}
	productIDs, err := s.q(ctx).ListScreenableProducts(ctx, store.ListScreenableProductsParams{StoreIds: ids.UUIDs(storeIDs), AfterID: after, PageSize: limit})
	if err != nil {
		return nil, fmt.Errorf("catalog: list screenable products: %w", err)
	}
	return ids.UUIDs(productIDs), nil
}
