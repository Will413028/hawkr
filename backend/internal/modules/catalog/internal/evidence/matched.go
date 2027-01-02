package evidence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (s *Service) FreezeMatched(ctx context.Context, productID ids.ProductID, identity string) (contentkind.EvidenceSnapshotRef, bool, error) {
	var none contentkind.EvidenceSnapshotRef
	if _, ok := db.TxFrom(ctx); !ok {
		return none, false, errors.New("catalog: matched evidence must be frozen in a transaction")
	}
	p, err := s.products.LockForEvidence(ctx, productID)
	if errors.Is(err, model.ErrProductNotFound) {
		return none, false, nil
	}
	if err != nil {
		return none, false, err
	}
	if p.Status == model.StatusDraft || model.ProductIdentity(p) != identity {
		return none, false, nil
	}
	prints, err := s.fingerprints.ImageFingerprints(ctx, s.db.Conn(ctx), model.ImageAssetIDs(p))
	if err != nil {
		return none, false, err
	}
	accountID, err := s.storeAccount(ctx, p.StoreID)
	if err != nil {
		return none, false, err
	}
	ref, err := s.freezeScreened(ctx, p, prints, accountID)
	if err != nil {
		return none, false, err
	}
	return ref, true, nil
}

func (s *Service) ChangedSince(ctx context.Context, productID ids.ProductID, ref *contentkind.EvidenceSnapshotRef) (bool, error) {
	p, err := s.products.LockForEvidence(ctx, productID)
	if errors.Is(err, model.ErrProductNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if p.Status == model.StatusDraft {
		return false, nil
	}
	if ref == nil {
		return true, nil
	}
	frozen, found, err := s.frozenIdentity(ctx, *ref)
	if err != nil {
		return false, err
	}
	return !found || frozen != model.ProductIdentity(p), nil
}

func (s *Service) frozenIdentity(ctx context.Context, ref contentkind.EvidenceSnapshotRef) (string, bool, error) {
	if ref.OwnerKind != contentkind.EvidenceOwnerCatalog {
		return "", false, nil
	}
	row, err := s.q(ctx).GetEvidenceSnapshot(ctx, ref.SnapshotID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	var frozen SnapshotContent
	if err := json.Unmarshal(row.Content, &frozen); err != nil {
		return "", false, fmt.Errorf("catalog: decode evidence snapshot: %w", err)
	}
	assets := make([]ids.AssetID, 0, len(frozen.Gallery)+len(frozen.Description))
	for _, image := range frozen.Gallery {
		assets = append(assets, image.OriginalAssetID)
	}
	for _, block := range frozen.Description {
		if block.Image != nil {
			assets = append(assets, block.Image.OriginalAssetID)
		}
	}
	return model.ContentIdentity(frozen.Title, assets), true, nil
}
