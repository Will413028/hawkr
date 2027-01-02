package media_test

import (
	"slices"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestRetiredAssetsIsADeduplicatedSetDifference(t *testing.T) {
	a, b, c := ids.New[ids.AssetID](uuid.New), ids.New[ids.AssetID](uuid.New), ids.New[ids.AssetID](uuid.New)
	for name, tc := range map[string]struct {
		before, after, want []ids.AssetID
	}{
		"same asset at two positions, one replaced": {[]ids.AssetID{a, a}, []ids.AssetID{b, a}, nil},
		"both positions replaced retire it once":    {[]ids.AssetID{a, a}, []ids.AssetID{b, c}, []ids.AssetID{a}},
		"unchanged":                                 {[]ids.AssetID{a, b}, []ids.AssetID{a, b}, nil},
		"removed":                                   {[]ids.AssetID{a, b}, nil, []ids.AssetID{a, b}},
		"nothing before":                            {nil, []ids.AssetID{a}, nil},
	} {
		if got := media.RetiredAssets(tc.before, tc.after); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}

func TestAssetIDsSkipsEmptyPositions(t *testing.T) {
	a := ids.New[ids.AssetID](uuid.New)
	if got := media.AssetIDs(nil, &a, nil); !slices.Equal(got, []ids.AssetID{a}) {
		t.Fatalf("got %v", got)
	}
	if got := media.AssetIDs(); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}
