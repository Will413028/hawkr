//go:build integration

package app

import (
	"context"
	"math"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestFilterOptionQueriesOverOneHundredThousandProductsInEveryLeaf(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	ctx := context.Background()
	var storeIDs []ids.StoreID
	for range 200 {
		id, _ := f.store()
		storeIDs = append(storeIDs, id)
	}
	for _, id := range storeIDs[:20] {
		f.suspend(id)
	}
	var leaves []uuid.UUID
	rows, err := f.d.Pool().Query(ctx, `SELECT id FROM catalog.categories WHERE parent_id IS NOT NULL ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		leaves = append(leaves, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(leaves) == 0 {
		t.Fatalf("葉節點：%d %v", len(leaves), err)
	}
	var top uuid.UUID
	if err := f.d.Pool().QueryRow(ctx, `SELECT parent_id FROM catalog.categories WHERE id = $1`, leaves[0]).Scan(&top); err != nil {
		t.Fatal(err)
	}
	f.exec(`INSERT INTO catalog.products (id, store_id, category_id, title, status, first_published_at, min_price, max_price, currency, searchable_text, created_at, updated_at)
		SELECT uuidv7(), ($1::uuid[])[1 + (i % 200)], ($2::uuid[])[1 + (i % $3::int)], 'p' || i,
		       CASE WHEN i % 10 = 0 THEN 'DRAFT' ELSE 'ACTIVE' END,
		       CASE WHEN i % 10 = 0 THEN NULL ELSE $4::timestamptz - (i || ' minutes')::interval END,
		       50 + (i * 37) % 20000, 50 + (i * 37) % 20000 + (i % 7) * 100, 'TWD',
		       'p' || i || CASE WHEN i % 3 = 0 THEN ' 茶葉' ELSE '' END || CASE WHEN i % 4999 = 1 THEN ' 稀有' ELSE '' END,
		       $4, $4
		FROM generate_series(1, 100000) i`, storeIDs, leaves, len(leaves), f.now)
	f.exec(`INSERT INTO catalog.product_skus (id, product_id, price, compare_at_price, currency, stock_qty, created_at, updated_at)
		SELECT uuidv7(), id, min_price, CASE WHEN hashtext(id::text) % 4 = 0 THEN min_price + 100 END, currency, 10, $1, $1 FROM catalog.products`, f.now)
	f.exec(`INSERT INTO catalog.product_hashtags (product_id, name, display_name, position)
		SELECT id, 'tea', 'tea', 0 FROM catalog.products WHERE min_price % 3 = 0`)
	f.exec(`ANALYZE`)

	type scenario struct {
		name       string
		categories []uuid.UUID
		priceMin   *int64
		priceMax   *int64
		hashtags   []string
		stores     []ids.StoreID
		onSale     bool
		pattern    string
	}
	low, high := int64(100), int64(10000)
	scenarios := []scenario{
		{name: "unfiltered", categories: []uuid.UUID{}, hashtags: []string{}, stores: []ids.StoreID{}},
		{name: "one top category", categories: []uuid.UUID{top}, hashtags: []string{}, stores: []ids.StoreID{}},
		{name: "loose keyword", categories: []uuid.UUID{}, hashtags: []string{}, stores: []ids.StoreID{}, pattern: "%茶葉%"},
		{name: "all conditions", categories: []uuid.UUID{top}, priceMin: &low, priceMax: &high, hashtags: []string{"tea"}, stores: storeIDs[20:80], onSale: true, pattern: "%茶葉%"},
		{name: "few matches", categories: []uuid.UUID{}, hashtags: []string{}, stores: []ids.StoreID{}, pattern: "%稀有%"},
	}
	for _, s := range scenarios {
		var currency any
		if s.priceMin != nil {
			currency = "TWD"
		}
		args := map[string]any{
			"at": f.now, "category_ids": s.categories, "price_min": s.priceMin, "price_max": s.priceMax, "price_currency": currency, "hashtags": s.hashtags, "hashtag_all": false,
			"store_ids": s.stores, "on_sale": s.onSale, "query_pattern": s.pattern, "buyer_currency": "TWD", "count_limit": int32(math.MaxInt32), "after_key": nil, "after_id": nil, "row_limit": int32(20),
		}
		for _, q := range []string{"ListPublicFilterOptionRows", "CountPublicProducts", "ListPublicProductsLatest"} {
			sql, values := catalogStatement(t, "products.sql", q, args)
			explained, err := f.d.Pool().Query(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+sql, values...)
			if err != nil {
				t.Fatalf("%s/%s：%v", s.name, q, err)
			}
			var plan string
			for explained.Next() {
				var line string
				if err := explained.Scan(&line); err != nil {
					t.Fatal(err)
				}
				plan += line + "\n"
			}
			explained.Close()
			if err := explained.Err(); err != nil {
				t.Fatalf("%s/%s：%v", s.name, q, err)
			}
			t.Logf("=== %s / %s\n%s", s.name, q, plan)
		}

		optionsSQL, optionsValues := catalogStatement(t, "products.sql", "ListPublicFilterOptionRows", args)
		var raw []byte
		if err := f.d.Pool().QueryRow(ctx, "EXPLAIN (FORMAT JSON) "+optionsSQL, optionsValues...).Scan(&raw); err != nil {
			t.Fatalf("%s：%v", s.name, err)
		}
		skuScans := 0
		for _, n := range planNodes(t, raw) {
			if n.Relation == "product_skus" {
				skuScans++
				if n.Parent == "SubPlan" {
					t.Errorf("%s：特價清單是子計畫，資料量大時會逐列比對\n%s", s.name, raw)
				}
			}
		}
		if skuScans != 1 {
			t.Errorf("%s：特價清單在計畫裡出現 %d 次，預期 1\n%s", s.name, skuScans, raw)
		}

		countSQL, countValues := catalogStatement(t, "products.sql", "CountPublicProducts", args)
		var exact int32
		if err := f.d.Pool().QueryRow(ctx, countSQL, countValues...).Scan(&exact); err != nil {
			t.Fatal(err)
		}
		optionRows, err := f.d.Pool().Query(ctx, optionsSQL, optionsValues...)
		if err != nil {
			t.Fatal(err)
		}
		var total int32
		listed := 0
		for optionRows.Next() {
			var id uuid.UUID
			var categoryCount, onSaleCount, totalCount, priceCount int32
			var minPrice, maxPrice int64
			if err := optionRows.Scan(&id, &categoryCount, &onSaleCount, &totalCount, &priceCount, &minPrice, &maxPrice); err != nil {
				t.Fatal(err)
			}
			total += totalCount
			if categoryCount > 0 {
				listed++
			}
		}
		optionRows.Close()
		if err := optionRows.Err(); err != nil {
			t.Fatal(err)
		}
		if exact == 0 || total != exact {
			t.Errorf("%s：選項的總數 %d，計數 %d", s.name, total, exact)
		}
		if s.name == "unfiltered" && listed != len(leaves) {
			t.Errorf("unfiltered：%d 個分類有商品，預期 %d", listed, len(leaves))
		}
	}
	var visible, total int32
	if err := f.d.Pool().QueryRow(ctx, `SELECT count(*) FILTER (WHERE store_id = ANY($1))::int, count(*)::int FROM catalog.products WHERE status = 'ACTIVE'`, storeIDs[20:]).Scan(&visible, &total); err != nil {
		t.Fatal(err)
	}
	sql, values := catalogStatement(t, "products.sql", "CountPublicProducts", map[string]any{
		"at": f.now, "category_ids": []uuid.UUID{}, "price_min": nil, "price_max": nil, "price_currency": nil, "hashtags": []string{}, "hashtag_all": false,
		"store_ids": []uuid.UUID{}, "on_sale": false, "query_pattern": "", "count_limit": int32(math.MaxInt32),
	})
	var got int32
	if err := f.d.Pool().QueryRow(ctx, sql, values...).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != visible || visible >= total {
		t.Fatalf("可見 %d，預期 %d（全部上架 %d）", got, visible, total)
	}
}
