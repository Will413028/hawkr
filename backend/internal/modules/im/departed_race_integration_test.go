//go:build integration

package im_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/im"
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

func TestAMessageCommittedAfterItsSenderLeftReadsAsErasedThenIsErased(t *testing.T) {
	t.Parallel()
	for _, kind := range []im.PartyKind{im.PartyBuyer, im.PartyStore} {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			ctx := context.Background()
			sender, counterpart, reader, id := f.buyerParty(b1), im.StoreRef(f.s1), f.storeParty(t, f.s1), b1
			leave := func() error { return closeBuyerOutside(f.db, b1) }
			if kind == im.PartyStore {
				sender, counterpart, reader, id = f.storeParty(t, f.s1), im.BuyerRef(b1), f.buyerParty(b1), ids.From[ids.BuyerID](f.s1.UUID())
				leave = func() error { return retireStoreOutside(f.db, f.s1) }
			}
			var left error
			f.stores.afterCheck = func() { left = leave() }

			m, err := f.m.Send(ctx, im.SendInput{RequestID: uuid.NewV4(), Sender: sender, Counterpart: counterpart, Type: im.TypeText, Text: "晚到的"})
			if err != nil || left != nil {
				t.Fatalf("關閉或退場不等送出：send=%v leave=%v", err, left)
			}
			f.stores.afterCheck = nil
			page, err := f.m.ListMessages(ctx, m.ConversationID, reader, 0, 10)
			if err != nil || len(page.Items) != 1 || !page.Items[0].Erased {
				t.Fatalf("對方讀到的要是已清除：%+v %v", page.Items, err)
			}

			if kind == im.PartyBuyer {
				f.exec(t, "UPDATE buyer.buyers SET erasable_at = now() WHERE buyer_id = $1", b1)
			}
			if n, err := f.m.SweepErase(ctx); err != nil || n != 1 {
				t.Fatalf("補掃要排清除：n=%d err=%v", n, err)
			}
			if err := f.m.ErasePartyMessages(ctx, kind, id.UUID()); err != nil {
				t.Fatal(err)
			}
			if n := f.scalar(t, "SELECT count(*) FROM im.messages WHERE erased_at IS NULL"); n != 0 {
				t.Fatalf("清除後還有 %d 則原文", n)
			}
		})
	}
}
