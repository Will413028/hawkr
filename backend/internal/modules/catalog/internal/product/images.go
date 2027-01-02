package product

import (
	"context"
	"errors"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
)

func (s *Service) CurrentImages(ctx context.Context, productID uuid.UUID) (contentaction.CurrentContent, bool, error) {
	p, err := s.GetAdmin(ctx, productID)
	if errors.Is(err, model.ErrProductNotFound) {
		return contentaction.CurrentContent{}, false, nil
	}
	if err != nil {
		return contentaction.CurrentContent{}, false, err
	}
	images := append([]model.Image(nil), p.Gallery...)
	for _, block := range p.Description {
		if block.Image != nil {
			images = append(images, *block.Image)
		}
	}
	fingerprints, err := s.d.Fingerprints.ImageFingerprints(ctx, s.d.DB.Conn(ctx), model.ImageAssetIDs(p))
	if err != nil {
		return contentaction.CurrentContent{}, false, err
	}
	out := contentaction.CurrentContent{StoreID: p.StoreID, Identity: model.ProductIdentity(p)}
	seen := make(map[ids.AssetID]bool, len(images))
	for _, image := range images {
		if image.AssetID.IsZero() || seen[image.AssetID] {
			continue
		}
		seen[image.AssetID] = true
		fp, ok := fingerprints[image.AssetID]
		out.Images = append(out.Images, contentaction.ContentImage{AssetID: image.AssetID, ObjectKey: image.ObjectKey, Alt: image.Alt, RepostDetectable: ok && fp.Quality >= pdq.MinUsableQuality, Fingerprint: fp.Hash})
	}
	return out, true, nil
}
