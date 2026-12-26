//go:build integration

package httpapitest

import (
	"context"
	"strconv"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func SeedBuyer(t testing.TB, d *db.DB, buyers *buyer.Module, accountID, buyerID int64) {
	t.Helper()
	ctx := context.Background()
	if _, err := d.Pool().Exec(ctx, `INSERT INTO identity.accounts (id) OVERRIDING SYSTEM VALUE VALUES ($1)`, accountID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool().Exec(ctx, "ALTER TABLE buyer.buyers ALTER COLUMN buyer_id RESTART WITH "+strconv.FormatInt(buyerID, 10)); err != nil {
		t.Fatal(err)
	}
	if err := buyers.OnAccountCreated(ctx, identity.AccountCreated{AccountID: accountID, Name: "買家"}); err != nil {
		t.Fatal(err)
	}
}

func SeedSKU(t testing.TB, d *db.DB, productID, skuID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if _, err := d.Pool().Exec(ctx, `INSERT INTO catalog.products (id, store_id, category_id, title, status, min_price, max_price, currency, created_at, updated_at)
		SELECT $1, 1, id, '商品', 'DRAFT', 100, 100, 'TWD', $2, $2 FROM catalog.categories WHERE parent_id IS NOT NULL ORDER BY id LIMIT 1
		ON CONFLICT (id) DO NOTHING`, productID, at); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool().Exec(ctx, `INSERT INTO catalog.product_skus (id, product_id, option1_value, price, currency, stock_qty, created_at, updated_at) VALUES ($1, $2, $3, 100, 'TWD', 0, $4, $4)`, skuID, productID, skuID.String(), at); err != nil {
		t.Fatal(err)
	}
}
