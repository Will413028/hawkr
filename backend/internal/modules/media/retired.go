package media

import (
	"slices"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func RetiredAssets(before, after []ids.AssetID) []ids.AssetID {
	var out []ids.AssetID
	for _, b := range before {
		if !slices.Contains(after, b) && !slices.Contains(out, b) {
			out = append(out, b)
		}
	}
	return out
}

func AssetIDs(positions ...*ids.AssetID) []ids.AssetID {
	out := make([]ids.AssetID, 0, len(positions))
	for _, p := range positions {
		if p != nil {
			out = append(out, *p)
		}
	}
	return out
}
