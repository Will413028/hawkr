//go:build integration

package seller_test

import (
	"context"
	"testing"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

func TestEffectTerminationForgetsTheStoreOfTheRolledBackAttempt(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	_, s := f.open(t)
	m := f.terminate(t, s.StoreID, GroundCeasedBusiness)
	f.orders.calls = nil
	exec := func(sql string) {
		if _, err := f.db.Conn(ctx).Exec(ctx, sql, s.StoreID); err != nil {
			t.Error(err)
		}
	}
	exec("DELETE FROM seller.suspension_periods WHERE store_id = $1")
	testdb.BetweenAttempts(t, f.db, "seller.suspension_periods", "40001", func() {
		exec("UPDATE seller.stores SET status = 'PENDING_DELETION' WHERE store_id = $1")
	})

	must(t, f.module.EffectTermination(ctx, m.ID))

	if len(f.orders.calls) != 0 {
		t.Fatalf("重跑時店家已在刪除中，不得再往下處理：%v", f.orders.calls)
	}
}
