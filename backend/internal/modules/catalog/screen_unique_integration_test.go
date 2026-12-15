//go:build integration

package catalog

import (
	"context"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/screen"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func TestScreenJobsAreUniqueByProductAndVersion(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	jc, err := jobs.NewInsertOnly(f.d)
	if err != nil {
		t.Fatal(err)
	}
	e := screen.NewEnqueuer(jc)
	id := uuid.NewV7()
	other := uuid.NewV7()
	count := func() int {
		var n int
		if err := f.d.Pool().QueryRow(context.Background(), `SELECT count(*) FROM river.river_job WHERE kind = 'catalog.screen_product'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	enqueue := func(product uuid.UUID, version int64) {
		t.Helper()
		if err := f.d.InTx(context.Background(), func(ctx context.Context) error { return e.Enqueue(ctx, product, version) }); err != nil {
			t.Fatal(err)
		}
	}
	enqueue(id, 3)
	enqueue(id, 3)
	if n := count(); n != 1 {
		t.Fatalf("同一商品同一版本排兩次 = %d 個 job，預期 1", n)
	}
	enqueue(id, 4)
	if n := count(); n != 2 {
		t.Fatalf("已有 job 時新版本再排 = %d 個 job，預期 2", n)
	}
	enqueue(other, 3)
	if n := count(); n != 3 {
		t.Fatalf("另一商品同版本 = %d 個 job，預期 3", n)
	}

	if _, err := f.d.Pool().Exec(context.Background(), `UPDATE river.river_job SET state = 'running', attempt = 1, attempted_at = now(), attempted_by = ARRAY['test'] WHERE kind = 'catalog.screen_product' AND args->>'product_id' = $1 AND (args->>'version')::bigint = 3`, id.String()); err != nil {
		t.Fatal(err)
	}
	enqueue(id, 3)
	if n := count(); n != 3 {
		t.Fatalf("同版本的 job 執行中時，寫入觸發的重複 = %d 個 job，預期仍被去重（3）", n)
	}
	rescreen := func(product uuid.UUID, version int64, trigger uuid.UUID) {
		t.Helper()
		if err := f.d.InTx(context.Background(), func(ctx context.Context) error { return e.Rescreen(ctx, product, version, trigger) }); err != nil {
			t.Fatal(err)
		}
	}
	review := uuid.NewV7()
	rescreen(id, 3, review)
	if n := count(); n != 4 {
		t.Fatalf("同版本的 job 執行中時，結案觸發的重篩 = %d 個 job，預期 4", n)
	}
	rescreen(id, 3, review)
	if n := count(); n != 4 {
		t.Fatalf("同一結案觸發的重篩重複排入 = %d 個 job，預期去重（4）", n)
	}
}
