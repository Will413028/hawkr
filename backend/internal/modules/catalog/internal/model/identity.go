package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func ImageAssetIDs(p Product) []ids.AssetID {
	assetIDs := make([]ids.AssetID, 0, len(p.Gallery)+len(p.Description))
	for _, image := range p.Gallery {
		assetIDs = append(assetIDs, image.AssetID)
	}
	for _, block := range p.Description {
		if block.Image != nil {
			assetIDs = append(assetIDs, block.Image.AssetID)
		}
	}
	return distinctAssets(assetIDs)
}

func distinctAssets(assetIDs []ids.AssetID) []ids.AssetID {
	out := slices.DeleteFunc(slices.Clone(assetIDs), ids.AssetID.IsZero)
	slices.SortFunc(out, ids.AssetID.Compare)
	return slices.Compact(out)
}

func ContentIdentity(title string, assetIDs []ids.AssetID) string {
	encoded, err := json.Marshal(struct {
		Title  string
		Assets []ids.AssetID
	}{title, distinctAssets(assetIDs)})
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func ProductIdentity(p Product) string { return ContentIdentity(p.Title, ImageAssetIDs(p)) }
