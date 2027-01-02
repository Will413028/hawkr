//go:build integration

package seller_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (f *fixture) makeSeededStoresExposable(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		c := f.db.Conn(ctx)
		for _, stmt := range []string{
			`UPDATE seller.stores SET logo_key = 'logo/' || store_id, logo_asset_id = uuidv7(), region_code = 'TW', postal_code = '100', administrative_area = '63000', locality = '63000010'
				WHERE store_code > 2900000000`,
			`INSERT INTO seller.kyc_applications (application_id, store_id, status, seller_type, submitted_at, submission_seq, decided_at, created_at, updated_at)
				SELECT md5('kyc' || store_id)::uuid, store_id, 'APPROVED', 'INDIVIDUAL', $1, 1, $1, $1, $1
				FROM seller.stores WHERE store_code > 2900000000`,
			`INSERT INTO seller.payout_capabilities (store_id, provider, transfers_active, updated_at)
				SELECT store_id, 'fake', true, $1
				FROM seller.stores WHERE store_code > 2900000000`,
		} {
			var args []any
			if strings.Contains(stmt, "$1") {
				args = []any{f.now}
			}
			if _, err := c.Exec(ctx, stmt, args...); err != nil {
				return err
			}
		}
		return nil
	}))
	for _, table := range []string{"stores", "kyc_applications"} {
		_, err := f.db.Conn(ctx).Exec(ctx, "ANALYZE seller."+table)
		must(t, err)
	}
}

func restrictionScans(t *testing.T, plan []byte) []map[string]any {
	t.Helper()
	var doc []struct {
		Plan map[string]any `json:"Plan"`
	}
	must(t, json.Unmarshal(plan, &doc))
	if len(doc) != 1 {
		t.Fatalf("EXPLAIN 回傳 %d 個計畫", len(doc))
	}
	var out []map[string]any
	var walk func(n map[string]any)
	walk = func(n map[string]any) {
		if n["Relation Name"] == "restrictions" {
			out = append(out, n)
		}
		children, _ := n["Plans"].([]any)
		for _, c := range children {
			if m, ok := c.(map[string]any); ok {
				walk(m)
			}
		}
	}
	walk(doc[0].Plan)
	return out
}

func TestExposableStoresJoinProbesRestrictionsByAccount(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.seedHistory(t, 3000, 60000, 1000, 500, 30, 30)
	f.makeSeededStoresExposable(t)
	conn := f.db.Conn(ctx)
	for _, n := range []int{49, 2000} {
		table := fmt.Sprintf("public.plan_products_%d", n)
		_, err := conn.Exec(ctx, fmt.Sprintf(`CREATE TABLE %s AS
			SELECT g AS product_id, s.store_id FROM generate_series(1, %d) g
			JOIN (SELECT store_id, row_number() OVER (ORDER BY store_id) AS rn FROM seller.stores WHERE store_code > 2900000000) s
			  ON s.rn = (g * 7) %% 3000 + 1`, table, n))
		must(t, err)
		_, err = conn.Exec(ctx, "CREATE INDEX ON "+table+" (store_id)")
		must(t, err)
		_, err = conn.Exec(ctx, "ANALYZE "+table)
		must(t, err)
	}

	var sample []ids.StoreID
	rows, err := conn.Query(ctx, "SELECT store_id FROM seller.stores WHERE store_code > 2900000000 ORDER BY store_id LIMIT 100")
	must(t, err)
	for rows.Next() {
		var id ids.StoreID
		must(t, rows.Scan(&id))
		sample = append(sample, id)
	}
	must(t, rows.Err())
	rec := &recorder{inner: conn}
	exposable, err := store.New(rec).ExposableStoreIDs(ctx, store.ExposableStoreIDsParams{StoreIds: ids.UUIDs(sample), At: f.now})
	must(t, err)
	if len(exposable) == 0 || len(exposable) == len(sample) {
		t.Fatalf("種子要同時有可曝光與停權中的店：%d／%d 可曝光", len(exposable), len(sample))
	}

	queries := map[string]struct {
		sql  string
		args []any
	}{
		"exposure.Classify（ExposableStoreIDs）": {rec.sql, rec.args},
	}
	for _, n := range []int{49, 2000} {
		queries[fmt.Sprintf("上層模組的 EXISTS join（%d 筆商品）", n)] = struct {
			sql  string
			args []any
		}{fmt.Sprintf(`SELECT p.product_id FROM public.plan_products_%d p
			WHERE EXISTS (SELECT 1 FROM seller.pub_exposable_stores($1::timestamptz) e WHERE e.store_id = p.store_id)`, n), []any{f.now}}
	}
	for name, q := range queries {
		var plan []byte
		must(t, conn.QueryRow(ctx, "EXPLAIN (ANALYZE, FORMAT JSON) "+q.sql, q.args...).Scan(&plan))
		scans := restrictionScans(t, plan)
		if len(scans) == 0 {
			t.Errorf("%s：計畫沒有讀 restrictions：\n%s", name, plan)
			continue
		}
		for _, s := range scans {
			cond := strings.Join(indexConds(s), " ")
			probed := strings.Contains(cond, "account_id = ")
			loops, _ := s["Actual Loops"].(float64)
			if !probed && loops > 1 {
				t.Errorf("%s：讀 restrictions 沒有以外層的 account_id 為 Index Cond，卻執行了 %v 次（%v，Index Cond %q）：\n%s",
					name, loops, s["Node Type"], cond, plan)
			}
			if !strings.Contains(name, "2000") && (!probed || !strings.Contains(cond, "restrictions_account")) {
				t.Errorf("%s：讀 restrictions 要是 restrictions_account 上以外層的 account_id 為 Index Cond 的探測，實際是 %v（%q）：\n%s",
					name, s["Node Type"], cond, plan)
			}
		}
	}
}

func indexConds(n map[string]any) []string {
	var out []string
	if c, ok := n["Index Cond"].(string); ok {
		idx, _ := n["Index Name"].(string)
		out = append(out, idx+": "+c)
	}
	children, _ := n["Plans"].([]any)
	for _, c := range children {
		if m, ok := c.(map[string]any); ok && m["Relation Name"] == nil {
			out = append(out, indexConds(m)...)
		}
	}
	return out
}
