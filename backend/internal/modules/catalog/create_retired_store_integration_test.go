//go:build integration

package catalog

import (
	"context"
	"log/slog"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *productFixture) closeStore(accountID ids.AccountID) {
	f.t.Helper()
	sellers, err := sellerfixture.NewModule(f.d, f.clock)
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := sellerfixture.Close(f.ct, f.d, sellers, accountID); err != nil {
		f.t.Fatal(err)
	}
}

func TestCreateProductIsRejectedForARetiredStore(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, accountID := f.store()
	f.closeStore(accountID)
	f.exec(`UPDATE seller.stores SET description = NULL, prize = NULL, website_url = NULL, logo_key = NULL, logo_asset_id = NULL, cover_key = NULL, cover_asset_id = NULL, retired_at = $2 WHERE store_id = $1`, storeID, f.clock())

	_, err := createP(f.m, f.ct, storeID, media.Uploader{AccountID: accountID}, f.input("退場後"))
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("create under a retired store: %v, want NotFound", err)
	}
	if n := f.count(`SELECT count(*) FROM catalog.products WHERE store_id = $1`, storeID); n != 0 {
		t.Fatalf("retired store holds %d products", n)
	}
}

func TestAProductCreatedAsItsStoreRetiresIsSweptAway(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, accountID := f.store()
	f.closeStore(accountID)

	jc, err := jobs.NewInsertOnly(f.d, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	deps := f.deps(f.d, f.media)
	deps.Jobs = jc
	require := deps.RequireStoreNotRetired
	deps.RequireStoreNotRetired = func(ctx context.Context, id uuid.UUID) error {
		if err := require(ctx, id); err != nil {
			return err
		}
		f.retireWithoutWaiting(id)
		return nil
	}
	m := newModule(deps)

	if _, err := createP(m, f.ct, storeID, media.Uploader{AccountID: accountID}, f.input("競爭")); err != nil {
		t.Fatalf("檢查通過後才退場，建立要照常提交：%v", err)
	}
	live := `SELECT count(*) FROM catalog.products WHERE store_id = $1 AND deleted_at IS NULL`
	if n := f.count(live, storeID); n != 1 {
		t.Fatalf("提交後要有 1 件商品，實際 %d", n)
	}
	if n, err := m.SweepRetiredStores(f.ct); err != nil || n != 1 {
		t.Fatalf("補掃要排入這間店：n=%d err=%v", n, err)
	}
	if _, err := m.PurgeRetiredStore(f.ct, storeID); err != nil {
		t.Fatal(err)
	}
	if n := f.count(live, storeID); n != 0 {
		t.Fatalf("補掃後退場店家還有 %d 件商品", n)
	}
}

func (f *productFixture) retireWithoutWaiting(storeID uuid.UUID) {
	f.t.Helper()
	ctx := context.Background()
	tx, err := f.d.Pool().Begin(ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '2s'`); err != nil {
		f.t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT store_id FROM seller.stores WHERE store_id = $1 FOR UPDATE`, storeID); err != nil {
		f.t.Fatalf("退場不該等建立商品的交易：%v", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE seller.stores SET description = NULL, prize = NULL, website_url = NULL, logo_key = NULL, logo_asset_id = NULL, cover_key = NULL, cover_asset_id = NULL, retired_at = $2 WHERE store_id = $1`, storeID, f.clock()); err != nil {
		f.t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		f.t.Fatal(err)
	}
}
