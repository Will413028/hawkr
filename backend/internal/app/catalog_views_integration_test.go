//go:build integration

package app

import (
	"context"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

func TestASignedInBuyerWhoAlsoRecordsHistoryCountsOnce(t *testing.T) {
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	bus := events.NewBus()
	now := time.Date(2026, 10, 7, 12, 0, 0, 0, twtime.Taipei)
	clock := func() time.Time { return now }
	r := clockedResources(t, d, bus, clock)
	r.Payment = paymenttest.Provider(paymenttest.NewFake())
	m := assembly.New(r)

	sellerAccount, err := sellerfixture.NewAccount(ctx, d, now)
	if err != nil {
		t.Fatal(err)
	}
	storeID, err := sellerfixture.ExposableStore(ctx, d, sellerAccount, now, shippingfixture.DefaultProfile(d, func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	buyerAccount, err := sellerfixture.NewAccount(ctx, d, now)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := m.Buyer.Profile(ctx, buyerAccount)
	if err != nil {
		t.Fatal(err)
	}
	productID := ids.New[ids.ProductID](uuid.NewV7)
	if _, err := d.Pool().Exec(ctx, `INSERT INTO catalog.products (id, store_id, category_id, title, status, first_published_at, min_price, max_price, currency, created_at, updated_at)
		SELECT $1, $2, id, '瀏覽商品', 'ACTIVE', $3, 100, 100, 'TWD', $3, $3 FROM catalog.categories WHERE parent_id IS NOT NULL ORDER BY id LIMIT 1`, productID, storeID, now); err != nil {
		t.Fatal(err)
	}

	viewer := catalog.ProductViewer{AccountID: buyerAccount, IP: "203.0.113.7", UserAgent: "Mozilla/5.0"}
	for range 2 {
		if err := m.Catalog.RecordProductView(ctx, productID, viewer); err != nil {
			t.Fatal(err)
		}
		if err := m.Buyer.RecordVisit(ctx, profile.BuyerID, productID); err != nil {
			t.Fatal(err)
		}
	}
	first, last := time.Date(2026, 10, 1, 0, 0, 0, 0, twtime.Taipei), time.Date(2026, 10, 8, 0, 0, 0, 0, twtime.Taipei)
	views, err := m.Catalog.ProductViewsBetween(ctx, storeID, first, last)
	if err != nil || views != 1 {
		t.Fatalf("views=%d err=%v, want 1", views, err)
	}
}

func TestCountingProductViewsUsesThePrimaryKey(t *testing.T) {
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	today := time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC)
	for _, seed := range []struct {
		firstStore, stores, rows int
	}{{1, 1, 100000}, {2, 40, 400000}} {
		if _, err := d.Pool().Exec(ctx, `INSERT INTO catalog.product_views (store_id, view_day, product_id, viewer_key)
			SELECT ('00000000-0000-7000-800c-' || lpad(to_hex($1::int + i % $2::int), 12, '0'))::uuid, $3::date - (i % 14), uuidv7(), sha256(convert_to(i::text, 'UTF8')) FROM generate_series(1, $4::int) i`,
			seed.firstStore, seed.stores, today, seed.rows); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Pool().Exec(ctx, `VACUUM (ANALYZE) catalog.product_views`); err != nil {
		t.Fatal(err)
	}
	sql, values := catalogStatement(t, "views.sql", "CountProductViews", map[string]any{"store_id": idfixture.Store(1), "first_day": today.AddDate(0, 0, -6), "end_day": today.AddDate(0, 0, 1)})
	rows, err := d.Pool().Query(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+sql, values...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(line + "\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	t.Log(plan.String())
	if !strings.Contains(plan.String(), "product_views_pkey") || strings.Contains(plan.String(), "Seq Scan") {
		t.Fatalf("counting must use the primary key:\n%s", plan.String())
	}
}
