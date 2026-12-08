package media

import (
	"slices"
	"uuid"
)

func RetiredAssets(before, after []uuid.UUID) []uuid.UUID {
	var out []uuid.UUID
	for _, b := range before {
		if !slices.Contains(after, b) && !slices.Contains(out, b) {
			out = append(out, b)
		}
	}
	return out
}

func AssetIDs(positions ...*uuid.UUID) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(positions))
	for _, p := range positions {
		if p != nil {
			out = append(out, *p)
		}
	}
	return out
}
