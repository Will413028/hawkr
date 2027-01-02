package purge

import (
	"slices"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestDistinctProductIDsDedupesAndSorts(t *testing.T) {
	t.Parallel()
	got := distinctProductIDs([]ids.ProductID{ids.From[ids.ProductID](uuid.UUID{15: 9}), ids.From[ids.ProductID](uuid.UUID{15: 5}), ids.From[ids.ProductID](uuid.UUID{15: 9}), ids.From[ids.ProductID](uuid.UUID{15: 6}), ids.From[ids.ProductID](uuid.UUID{15: 8})})
	want := []ids.ProductID{ids.From[ids.ProductID](uuid.UUID{15: 5}), ids.From[ids.ProductID](uuid.UUID{15: 6}), ids.From[ids.ProductID](uuid.UUID{15: 8}), ids.From[ids.ProductID](uuid.UUID{15: 9})}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
