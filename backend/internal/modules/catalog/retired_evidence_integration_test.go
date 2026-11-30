//go:build integration

package catalog

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

func TestRetiredStoreHeldSnapshotGetsClosureRetention(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	product := f.products.create(f.storeID, f.accountID, f.products.input("證據商品"))
	otherProduct := f.products.create(f.storeID, f.accountID, f.products.input("另一證據商品"))
	sourceID, heldID, retainedID := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	later := epoch.Add(2 * retention.Period(retention.StoreClosure))
	for _, row := range []struct {
		id      uuid.UUID
		product uuid.UUID
		retain  *time.Time
	}{{heldID, product.ID, nil}, {retainedID, otherProduct.ID, &later}} {
		if _, err := f.d.Pool().Exec(ctx, `INSERT INTO catalog.evidence_snapshots (id, source, source_id, product_id, store_id, captured_at, content_version, content, retain_until, created_at)
			VALUES ($1, 'MEASURE', $2, $3, $4, $5, 1, '{}'::jsonb, $6, $5)`, row.id, sourceID, row.product, f.storeID, epoch, row.retain); err != nil {
			t.Fatal(err)
		}
	}
	at := epoch.Add(time.Hour)
	if err := f.d.InTx(ctx, func(ctx context.Context) error {
		return f.m.OnStoreRetired(ctx, seller.StoreRetired{StoreID: f.storeID, OccurredAt: at})
	}); err != nil {
		t.Fatal(err)
	}
	want := at.Add(retention.Period(retention.StoreClosure))
	var got, unchanged time.Time
	if err := f.d.Conn(ctx).QueryRow(ctx, "SELECT retain_until FROM catalog.evidence_snapshots WHERE id = $1", heldID).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if err := f.d.Conn(ctx).QueryRow(ctx, "SELECT retain_until FROM catalog.evidence_snapshots WHERE id = $1", retainedID).Scan(&unchanged); err != nil {
		t.Fatal(err)
	}
	if !got.Equal(want.Truncate(time.Microsecond)) || !unchanged.Equal(later.Truncate(time.Microsecond)) {
		t.Fatalf("退場期限 got=%s want=%s，既有期限=%s want=%s", got, want, unchanged, later)
	}
}
