//go:build integration && !race

package cart_test

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"

	"github.com/Will413028/hawkr/backend/internal/modules/cart"
)

func TestReportsTheTimeOfAFullBatchClearingTransaction(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	old := f.now().Add(-cart.ExpireAfter - time.Hour)
	const first, batch = int64(1000), 500
	for i := range int64(batch) {
		f.buyers.accounts[idfixture.Buyer(first+i).UUID()] = idfixture.Account(first + 5000)
		if _, err := f.db.Pool().Exec(ctx, "INSERT INTO cart.carts (buyer_id, created_at, updated_at) VALUES ($1, $2, $2)", idfixture.Buyer(first+i), old); err != nil {
			t.Fatal(err)
		}
	}
	started := time.Now()
	n, err := f.m.Expire(ctx)
	elapsed := time.Since(started)
	if err != nil || n != batch {
		t.Fatalf("Expire = %d, %v", n, err)
	}
	t.Logf("hold-registry-lock: cart.expire cleared %d empty carts in one batch in %s", batch, elapsed)
	if elapsed > 5*time.Second {
		t.Fatalf("清除超過 5 秒：%s（docs/adr/2026-12-30-hold-registry-lock.md 的重新評估門檻）", elapsed)
	}
}
