//go:build integration

package catalog

import (
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *productFixture) closeStore(accountID int64) {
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

	_, err := createP(f.m, f.ct, storeID, media.Uploader{ID: accountID}, f.input("退場後"))
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("create under a retired store: %v, want NotFound", err)
	}
	if n := f.count(`SELECT count(*) FROM catalog.products WHERE store_id = $1`, storeID); n != 0 {
		t.Fatalf("retired store holds %d products", n)
	}
}

func TestCreateProductRacingStoreRetirementLeavesNothingBehind(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, accountID := f.store()

	f.closeStore(accountID)
	blocker, err := f.d.Pool().Begin(f.ct)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Rollback(f.ct) //nolint:errcheck
	if _, err := blocker.Exec(f.ct, `SELECT store_id FROM seller.stores WHERE store_id = $1 FOR UPDATE`, storeID); err != nil {
		t.Fatal(err)
	}

	created := make(chan error, 1)
	go func() {
		_, err := createP(f.m, f.ct, storeID, media.Uploader{ID: accountID}, f.input("競爭"))
		created <- err
	}()

	deadline := time.Now().Add(10 * time.Second)
	for f.count(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) < 1 {
		select {
		case err := <-created:
			t.Fatalf("create finished while the store row was locked: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("create is not waiting on the store row lock")
		}
		time.Sleep(5 * time.Millisecond)
	}

	if _, err := blocker.Exec(f.ct, `UPDATE seller.stores SET description = NULL, prize = NULL, website_url = NULL, logo_key = NULL, logo_asset_id = NULL, cover_key = NULL, cover_asset_id = NULL, retired_at = $2 WHERE store_id = $1`, storeID, f.clock()); err != nil {
		t.Fatal(err)
	}
	if err := blocker.Commit(f.ct); err != nil {
		t.Fatal(err)
	}
	if err := <-created; apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("create after retirement committed: %v, want NotFound", err)
	}
	if n := f.count(`SELECT count(*) FROM catalog.products WHERE store_id = $1 AND deleted_at IS NULL`, storeID); n != 0 {
		t.Fatalf("retired store holds %d live products", n)
	}
}
