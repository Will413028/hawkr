//go:build integration

package crm_test

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func closeBuyerOutside(d *db.DB, buyerID ids.BuyerID) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tx, err := d.Pool().Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, "SELECT 1 FROM buyer.buyers WHERE buyer_id = $1 FOR UPDATE", buyerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE buyer.buyers SET status = 'CLOSED', deleted_at = now(), updated_at = now(), version = version + 1 WHERE buyer_id = $1", buyerID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func retireStoreOutside(d *db.DB, storeID ids.StoreID) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tx, err := d.Pool().Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, "SELECT 1 FROM seller.stores WHERE store_id = $1 FOR UPDATE", storeID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE seller.stores SET status = 'CLOSED', current_closed_at = now(), retired_at = now(), description = NULL, prize = NULL,
		website_url = NULL, logo_key = NULL, logo_asset_id = NULL, cover_key = NULL, cover_asset_id = NULL WHERE store_id = $1`, storeID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO seller.store_closures (store_id, closed_at) VALUES ($1, now())", storeID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func TestACustomerWriteCommittedAfterTheBuyerClosedIsHiddenThenErased(t *testing.T) {
	t.Parallel()
	for name, write := range map[string]func(f *fixture) error{
		"SetCustomerType": func(f *fixture) error {
			return errOnly(f.m.SetCustomerType(context.Background(), f.storeA, buyer1, crm.TypeVIP))
		},
		"AddCustomerTags": func(f *fixture) error {
			return errOnly(f.m.AddCustomerTags(context.Background(), f.storeA, buyer1, []string{"晚到"}))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			ctx := context.Background()
			f.mustOrder(f.storeA, buyer1, 100)
			var closed error
			hook := func() { closed = closeBuyerOutside(f.db, buyer1) }
			f.onNow.Store(&hook)

			if err := write(f); err != nil || closed != nil {
				t.Fatalf("關閉不等顧客寫入：write=%v close=%v", err, closed)
			}
			if f.rowsOfBuyer(buyer1) == 0 {
				t.Fatal("晚寫入的列已提交")
			}
			_, err := f.m.GetCustomer(ctx, f.storeA, buyer1)
			wantKind(t, err, apperr.KindNotFound, crm.ReasonCustomerNotFound)

			f.exec("UPDATE buyer.buyers SET erasable_at = now() WHERE buyer_id = $1", buyer1)
			if _, err := f.m.SweepErase(ctx); err != nil || f.q.count("crm.erase_party") != 1 {
				t.Fatalf("補掃要排清除：jobs=%d err=%v", f.q.count("crm.erase_party"), err)
			}
			if err := f.m.ErasePartyData(ctx, "BUYER", buyer1.UUID()); err != nil {
				t.Fatal(err)
			}
			if n := f.rowsOfBuyer(buyer1); n != 0 {
				t.Fatalf("清除後還有 %d 列", n)
			}
		})
	}
}

func TestATagCommittedAfterTheStoreRetiredIsHiddenThenErased(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	var retired error
	hook := func() { retired = retireStoreOutside(f.db, f.storeB) }
	f.onNow.Store(&hook)

	if _, err := f.m.CreateTag(ctx, f.storeB, "晚到"); err != nil || retired != nil {
		t.Fatalf("退場不等標籤寫入：write=%v retire=%v", err, retired)
	}
	if n := f.scalar("SELECT count(*) FROM crm.tags WHERE store_id = $1", f.storeB); n != 1 {
		t.Fatalf("晚寫入的標籤已提交：%d", n)
	}
	if tags, err := f.m.ListTags(ctx, f.storeB); err == nil && len(tags) != 0 {
		t.Fatalf("讀取看不到退場店家的標籤：%+v", tags)
	}

	if _, err := f.m.SweepErase(ctx); err != nil || f.q.count("crm.erase_party") != 1 {
		t.Fatalf("補掃要排清除：jobs=%d err=%v", f.q.count("crm.erase_party"), err)
	}
	if err := f.m.ErasePartyData(ctx, "STORE", f.storeB.UUID()); err != nil {
		t.Fatal(err)
	}
	if n := f.scalar("SELECT count(*) FROM crm.tags WHERE store_id = $1", f.storeB); n != 0 {
		t.Fatalf("清除後還有 %d 個標籤", n)
	}
}
