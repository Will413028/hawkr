//go:build integration

package seller_test

import (
	"context"
	"slices"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func TestExposableStoreIDsByCountyFollowsTheLiveRule(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	accountID, exposable := f.exposable(t)
	_, notExposable := f.open(t)
	list := func() []int64 {
		got, err := f.module.ExposableStoreIDsByCounty(ctx, []string{"63000"})
		must(t, err)
		return got["63000"]
	}
	got := list()
	if !slices.Contains(got, exposable.StoreID) || slices.Contains(got, notExposable.StoreID) {
		t.Fatalf("got=%v, want the exposable store %d and not %d", got, exposable.StoreID, notExposable.StoreID)
	}
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	if got := list(); slices.Contains(got, exposable.StoreID) {
		t.Fatalf("got=%v after closing %d", got, exposable.StoreID)
	}
	if _, err := f.module.ExposableStoreIDsByCounty(ctx, []string{"00000"}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("unknown county: %v", err)
	}
}
