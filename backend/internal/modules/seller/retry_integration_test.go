//go:build integration

package seller_test

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

func TestStampFirstExposedCountsAStoreOnceWhenTheTransactionIsRerun(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s := f.exposable(t)
	testdb.FailFirstCommit(t, f.db, "seller.stores", "40001")

	n := f.stampFirstExposed(t)

	if n != 1 || f.firstExposedAt(t, s.StoreID) == nil {
		t.Fatalf("stamped = %d, want 1", n)
	}
}
