package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"uuid"
)

func ImageAssetIDs(p Product) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(p.Gallery)+len(p.Description))
	for _, image := range p.Gallery {
		ids = append(ids, image.AssetID)
	}
	for _, block := range p.Description {
		if block.Image != nil {
			ids = append(ids, block.Image.AssetID)
		}
	}
	return distinctAssets(ids)
}

func distinctAssets(ids []uuid.UUID) []uuid.UUID {
	out := slices.DeleteFunc(slices.Clone(ids), func(id uuid.UUID) bool { return id == uuid.Nil() })
	slices.SortFunc(out, func(a, b uuid.UUID) int { return a.Compare(b) })
	return slices.Compact(out)
}

func ContentIdentity(title string, assetIDs []uuid.UUID) string {
	encoded, err := json.Marshal(struct {
		Title  string
		Assets []uuid.UUID
	}{title, distinctAssets(assetIDs)})
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func ProductIdentity(p Product) string { return ContentIdentity(p.Title, ImageAssetIDs(p)) }
