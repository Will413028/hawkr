package measurepb

import (
	"strings"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

var secretAssets = [...]ids.AssetID{
	ids.MustParse[ids.AssetID]("0192a000-0000-7000-8000-0000000000a1"),
	ids.MustParse[ids.AssetID]("0192a000-0000-7000-8000-0000000000a2"),
	ids.MustParse[ids.AssetID]("0192a000-0000-7000-8000-0000000000a3"),
	ids.MustParse[ids.AssetID]("0192a000-0000-7000-8000-0000000000a4"),
}

func leaksSecretAsset(text string) bool {
	for _, id := range secretAssets {
		if strings.Contains(text, id.String()) {
			return true
		}
	}
	return false
}
