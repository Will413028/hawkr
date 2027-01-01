//go:build integration && !race

package procurement

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestReportsTheTimeOfAFullBatchClearingTransaction(t *testing.T) {
	ctx := context.Background()
	f := newErasureFixture(t)
	const requests, turnsPerRequest = 100, 50
	q := store.New(f.d.Pool())
	for range requests {
		seed(ctx, t, q, idfixture.Buyer(41), true)
		exec(ctx, t, f.d, "DELETE FROM procurement.usage")
	}
	exec(ctx, t, f.d, `INSERT INTO procurement.turns
		SELECT (jsonb_populate_record(t, jsonb_build_object('id', gen_random_uuid(), 'client_request_id', gen_random_uuid()))).*
		FROM procurement.turns t CROSS JOIN generate_series(2, $1::int)`, turnsPerRequest)
	f.want("清除前", "turns", "buyer_id = '00000000-0000-7000-800b-000000000029'", requests*turnsPerRequest)

	started := time.Now()
	f.erase(idfixture.Buyer(41))
	elapsed := time.Since(started)

	f.want("清除後", "requests", "buyer_id = '00000000-0000-7000-800b-000000000029'", 0)
	f.want("清除後", "turns", "buyer_id = '00000000-0000-7000-800b-000000000029'", 0)
	t.Logf("hold-registry-lock: procurement.purge_buyer cleared %d published requests with %d turns each in one batch in %s", requests, turnsPerRequest, elapsed)
	if elapsed > 5*time.Second {
		t.Fatalf("清除超過 5 秒：%s（docs/adr/2026-12-30-hold-registry-lock.md 的重新評估門檻）", elapsed)
	}
}
