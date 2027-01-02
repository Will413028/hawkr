//go:build integration

package httpapitest

import (
	"context"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func SeedBuyer(t testing.TB, d *db.DB, accountID ids.AccountID, buyerID ids.BuyerID) {
	t.Helper()
	ctx := context.Background()
	if _, err := d.Pool().Exec(ctx, `INSERT INTO identity.accounts (id) VALUES ($1)`, accountID); err != nil {
		t.Fatal(err)
	}
	enrollment := buyer.NewEnrollment(buyer.EnrollmentDeps{DB: d, Now: time.Now, NewID: func() uuid.UUID { return buyerID.UUID() }, Logger: slog.New(slog.DiscardHandler)})
	if err := enrollment.OnAccountCreated(ctx, identity.AccountCreated{AccountID: accountID, Name: "買家"}); err != nil {
		t.Fatal(err)
	}
}

func SeedSKU(t testing.TB, d *db.DB, productID ids.ProductID, skuID ids.SkuID) {
	t.Helper()
	ctx := context.Background()
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if _, err := d.Pool().Exec(ctx, `INSERT INTO catalog.products (id, store_id, category_id, title, status, min_price, max_price, currency, created_at, updated_at)
		SELECT $1, $3, id, '商品', 'DRAFT', 100, 100, 'TWD', $2, $2 FROM catalog.categories WHERE parent_id IS NOT NULL ORDER BY id LIMIT 1
		ON CONFLICT (id) DO NOTHING`, productID, at, idfixture.Store(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool().Exec(ctx, `INSERT INTO catalog.product_skus (id, product_id, option1_value, price, currency, stock_qty, created_at, updated_at) VALUES ($1, $2, $3, 100, 'TWD', 0, $4, $4)`, skuID, productID, skuID.String(), at); err != nil {
		t.Fatal(err)
	}
}
