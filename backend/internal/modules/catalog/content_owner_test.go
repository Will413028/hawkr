package catalog

import (
	"context"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestContentOwnerRefusesContentThatIsNotAProduct(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	m := &Module{}
	ref := contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}
	_, matchErr := m.MatchContent(ctx, ref, ids.MeasureID{})
	_, printsErr := m.SnapshotPrints(ctx, contentkind.EvidenceSnapshotRef{}, ref, ids.StoreID{})
	_, _, freezeErr := m.FreezeMatched(ctx, ref, "identity")
	for name, err := range map[string]error{
		"MatchContent": matchErr, "SnapshotPrints": printsErr, "ReleaseHold": m.ReleaseHold(ctx, ref, "identity"), "FreezeMatched": freezeErr,
	} {
		if apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s: err = %v, want invalid input", name, err)
		}
	}
}
