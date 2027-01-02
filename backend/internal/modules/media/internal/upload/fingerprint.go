package upload

import (
	"context"
	"errors"

	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
)

type ImageFingerprint struct {
	Hash    pdq.Hash
	Quality int16
}

func (s *Service) ImageFingerprints(ctx context.Context, q db.DBTX, assetIDs []ids.AssetID) (map[ids.AssetID]ImageFingerprint, error) {
	if q == nil {
		return nil, errors.New("media: query interface is required")
	}
	rows, err := store.New(q).ImageFingerprints(ctx, ids.UUIDs(assetIDs))
	if err != nil {
		return nil, err
	}
	out := make(map[ids.AssetID]ImageFingerprint, len(rows))
	for _, row := range rows {
		if len(row.PdqHash) != len(pdq.Hash{}) || row.PdqQuality == nil {
			continue
		}
		var hash pdq.Hash
		copy(hash[:], row.PdqHash)
		out[row.ID] = ImageFingerprint{Hash: hash, Quality: *row.PdqQuality}
	}
	return out, nil
}

func fingerprintColumns(hash *pdq.Hash, quality *int) ([]byte, *int16, error) {
	if hash == nil && quality == nil {
		return nil, nil, nil
	}
	if hash == nil || quality == nil || *quality < 0 || *quality > 100 {
		return nil, nil, errors.New("media: invalid PDQ fingerprint")
	}
	data := append([]byte(nil), hash[:]...)
	value := int16(*quality)
	return data, &value, nil
}
