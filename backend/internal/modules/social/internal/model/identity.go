package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func ContentIdentity(body string, imageIDs ...ids.AssetID) string {
	assetIDs := slices.Clone(imageIDs)
	slices.SortFunc(assetIDs, ids.AssetID.Compare)
	encoded, err := json.Marshal(struct {
		Body   string
		Images []ids.AssetID
	}{body, append([]ids.AssetID{}, slices.Compact(assetIDs)...)})
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func ImageIDs(id *ids.AssetID) []ids.AssetID {
	if id == nil {
		return nil
	}
	return []ids.AssetID{*id}
}
