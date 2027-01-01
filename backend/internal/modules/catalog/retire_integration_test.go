//go:build integration

package catalog

import (
	"context"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func TestRetiredStoreProductsSoftDeletedAndTheirImagesMarkedDeleted(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	retired, retiredAcct := f.store()
	other, otherAcct := f.store()
	in := f.input("退場")
	in.Gallery = []Image{{Token: "r1"}}
	in.Description = []Block{{Kind: BlockImage, Image: &Image{Token: "r2"}}}
	gone := f.create(retired, retiredAcct, in)
	gone2 := f.create(retired, retiredAcct, f.input("退場二"))
	kept := f.create(other, otherAcct, f.input("留下"))

	n, err := f.m.PurgeRetiredStore(f.ct, retired)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("purged %d products, want 2", n)
	}
	for _, id := range []any{gone.ID, gone2.ID} {
		if c := f.count(`SELECT count(*) FROM catalog.products WHERE id = $1 AND deleted_at IS NOT NULL`, id); c != 1 {
			t.Fatalf("product %v is not soft-deleted", id)
		}
		if c := f.count(`SELECT count(*) FROM catalog.product_skus WHERE product_id = $1 AND deleted_at IS NULL`, id); c != 0 {
			t.Fatalf("product %v keeps %d live SKUs", id, c)
		}
	}
	for _, a := range []string{"r1", "r2"} {
		if !f.media.IsDeleted(mediatest.AssetFor(a)) {
			t.Fatalf("image %s of a retired store's product is not marked deleted", a)
		}
	}
	if c := f.count(`SELECT count(*) FROM catalog.products WHERE id = $1 AND deleted_at IS NULL`, kept.ID); c != 1 {
		t.Fatal("another store's product was deleted")
	}
	for _, img := range kept.Gallery {
		if f.media.IsDeleted(img.AssetID) {
			t.Fatal("another store's image was marked deleted")
		}
	}

	again, err := f.m.PurgeRetiredStore(f.ct, retired)
	if err != nil || again != 0 {
		t.Fatalf("rerun purged %d, err %v; want 0", again, err)
	}
}

func TestRetiredStoreSweepQueuesOnlyRetiredStoresThatStillHaveProducts(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	retired, retiredAcct := f.store()
	live, liveAcct := f.store()
	f.create(retired, retiredAcct, f.input("退場"))
	f.create(live, liveAcct, f.input("營業中"))
	f.exec(`WITH closure AS (INSERT INTO seller.store_closures (store_id, closed_at) VALUES ($1::bigint, $2::timestamptz) RETURNING store_id, closed_at),
		reason AS (INSERT INTO seller.store_closure_reasons (store_id, closed_at, kind, source_id, requested_at, cancel_unshipped_orders)
			SELECT store_id, closed_at, 'ACCOUNT_OWNER', '00000000-0000-0000-0000-000000000000', closed_at, FALSE FROM closure)
		UPDATE seller.stores SET status = 'CLOSED', current_closed_at = $2, description = NULL, prize = NULL, website_url = NULL, logo_key = NULL, logo_asset_id = NULL, cover_key = NULL, cover_asset_id = NULL, retired_at = $2 WHERE store_id = $1`, retired, f.clock())
	jc, err := jobs.NewInsertOnly(f.d, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	deps := f.deps(f.d, f.media)
	deps.Jobs = jc
	m := newModule(deps)

	queued := func() int {
		return f.count(`SELECT count(*) FROM river.river_job WHERE kind = 'catalog.purge_retired_store' AND (args->>'store_id')::bigint = $1`, retired)
	}
	n, err := m.SweepRetiredStores(f.ct)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 || queued() != 1 || f.count(`SELECT count(*) FROM river.river_job WHERE kind = 'catalog.purge_retired_store'`) != 1 {
		t.Fatalf("swept %d, queued %d; want only the retired store", n, queued())
	}
	if _, err := m.PurgeRetiredStore(f.ct, retired); err != nil {
		t.Fatal(err)
	}
	if again, err := m.SweepRetiredStores(f.ct); err != nil || again != 0 {
		t.Fatalf("after the purge the sweep queued %d, err %v; want 0", again, err)
	}
}

func TestAHeldRetiredStoreKeepsItsProductsUntilTheHoldIsLifted(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	retired, account := f.store()
	f.create(retired, account, f.input("退場"))
	registry := preservation.New(preservation.Deps{DB: f.d, Now: time.Now})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	if err := f.d.InTx(f.ct, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, preservation.Store(retired), holder, preservation.Indefinite())
	}); err != nil {
		t.Fatal(err)
	}

	n, err := f.m.PurgeRetiredStore(f.ct, retired)
	if err != nil || n != 0 || f.count(`SELECT count(*) FROM catalog.products WHERE store_id = $1 AND deleted_at IS NULL`, retired) != 1 {
		t.Fatalf("held store purged %d, err %v", n, err)
	}
	if err := f.d.InTx(f.ct, func(ctx context.Context) error { return registry.Release(ctx, preservation.OwnerSeller, holder) }); err != nil {
		t.Fatal(err)
	}
	n, err = f.m.PurgeRetiredStore(f.ct, retired)
	if err != nil || n != 1 {
		t.Fatalf("released store purged %d, err %v; want 1", n, err)
	}
}
