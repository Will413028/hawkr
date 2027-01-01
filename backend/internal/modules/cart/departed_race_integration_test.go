//go:build integration

package cart_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func closeBuyerOutside(d *db.DB, buyerID uuid.UUID) error {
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

func TestACartWriteCommittedAfterTheBuyerClosedIsPurgedByTheSweep(t *testing.T) {
	t.Parallel()
	for name, write := range map[string]func(f *fixture, sku ids.SkuID) error{
		"add": func(f *fixture, sku ids.SkuID) error {
			_, err := f.m.AddItem(context.Background(), ownerA, sku, 1)
			return err
		},
		"set": func(f *fixture, sku ids.SkuID) error {
			_, err := f.m.SetItemQuantity(context.Background(), ownerA, sku, 3)
			return err
		},
		"remove": func(f *fixture, sku ids.SkuID) error {
			_, err := f.m.RemoveItems(context.Background(), buyerA, []ids.SkuID{sku})
			return err
		},
		"shipping": func(f *fixture, _ ids.SkuID) error {
			_, err := f.m.SetShippingSelection(context.Background(), buyerA, storeX, handleOf(4), nil)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			ctx := context.Background()
			if _, err := f.db.Pool().Exec(ctx, `INSERT INTO buyer.buyers (buyer_id, account_id, display_name, created_at, updated_at)
				VALUES ($1, $2, 'x', now(), now())`, buyerA, accountA); err != nil {
				t.Fatal(err)
			}
			sku := f.sku(storeX, 10, 50)
			f.add(ownerA, sku, 1)
			var closed error
			f.buyers.after = func() { closed = closeBuyerOutside(f.db, buyerA) }

			if err := write(f, sku); err != nil || closed != nil {
				t.Fatalf("關閉不等購物車寫入：write=%v close=%v", err, closed)
			}
			if !f.hasCart(buyerA) {
				t.Fatal("寫入已提交，購物車要在")
			}
			if _, err := f.db.Pool().Exec(ctx, "UPDATE buyer.buyers SET erasable_at = now() WHERE buyer_id = $1", buyerA); err != nil {
				t.Fatal(err)
			}
			if n, err := f.m.SweepPurge(ctx); err != nil || n != 1 {
				t.Fatalf("補掃要排清除：n=%d err=%v", n, err)
			}
			if err := f.m.Purge(ctx, buyerA); err != nil {
				t.Fatal(err)
			}
			if f.hasCart(buyerA) || len(f.lines(buyerA)) != 0 {
				t.Fatal("清除後購物車還在")
			}
		})
	}
}
