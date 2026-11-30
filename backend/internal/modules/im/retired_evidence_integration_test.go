//go:build integration

package im_test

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
	f := setup(t)
	ctx := context.Background()
	sourceID, heldID, retainedID := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	later := f.clock().Add(2 * retention.Period(retention.StoreClosure))
	for _, row := range []struct {
		id     uuid.UUID
		retain *time.Time
	}{{heldID, nil}, {retainedID, &later}} {
		f.exec(t, `INSERT INTO im.evidence_snapshots (id, source, source_id, content_kind, content_id, store_id, author_kind, author_id, captured_at, content, retain_until, created_at)
			VALUES ($1, 'MEASURE', $2, 'CHAT_MESSAGE', $3, $4, 'STORE', $4, $5, '{}'::jsonb, $6, $5)`, row.id, sourceID, uuid.NewV7(), f.s1, f.clock(), row.retain)
	}
	at := f.clock()
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		return f.m.OnStoreRetired(ctx, seller.StoreRetired{StoreID: f.s1, OccurredAt: at})
	}); err != nil {
		t.Fatal(err)
	}
	want := at.Add(retention.Period(retention.StoreClosure))
	var got, unchanged time.Time
	if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT retain_until FROM im.evidence_snapshots WHERE id = $1", heldID).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT retain_until FROM im.evidence_snapshots WHERE id = $1", retainedID).Scan(&unchanged); err != nil {
		t.Fatal(err)
	}
	if !got.Equal(want.Truncate(time.Microsecond)) || !unchanged.Equal(later.Truncate(time.Microsecond)) {
		t.Fatalf("退場期限 got=%s want=%s，既有期限=%s want=%s", got, want, unchanged, later)
	}
}
