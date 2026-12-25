//go:build integration

package catalog

import (
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

func TestRestoreRecomputesTheRemainingQuantityWhenTheTransactionIsRerun(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	sku := f.sku(10)
	f.must(f.m.DeductStock(f.ct, "order:retry", items(sku, 2)))
	var failed func() bool
	interfered := false
	deps := f.products.deps(f.d, f.products.media)
	deps.Now = func() time.Time {
		if failed != nil && !interfered && failed() {
			interfered = true
			f.must(f.m.RestoreStock(f.ct, "restore:concurrent", "order:retry", items(sku, 1)))
		}
		return f.products.clock()
	}
	m := newModule(deps)
	failed = testdb.FailFirstCommit(t, f.d, "catalog.stock_operations", "40001")

	f.must(m.RestoreStock(f.ct, "restore:rest", "order:retry", nil))

	var qty, rest int
	f.must(f.d.Pool().QueryRow(f.ct, "SELECT stock_qty FROM catalog.product_skus WHERE id = $1", sku).Scan(&qty))
	f.must(f.d.Pool().QueryRow(f.ct, "SELECT m.delta FROM catalog.stock_movements m JOIN catalog.stock_operations o ON o.id = m.operation_id WHERE o.idempotency_key = 'restore:rest'").Scan(&rest))
	if qty != 10 || rest != 1 {
		t.Fatalf("stock = %d, restored by rerun = %d; want 10 and the 1 that was still left", qty, rest)
	}
}
