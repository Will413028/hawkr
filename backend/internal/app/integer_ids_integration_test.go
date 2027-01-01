//go:build integration

package app

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

const integerTypesQuery = `
WITH typed AS (
    SELECT n.nspname AS schema, c.relname AS owner, a.attname AS name, a.atttypid AS type,
        a.attidentity <> '' OR COALESCE(pg_get_expr(d.adbin, d.adrelid), '') LIKE '%nextval(%' AS generated
    FROM pg_attribute a
    JOIN pg_class c ON c.oid = a.attrelid
    JOIN pg_namespace n ON n.oid = c.relnamespace
    LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
    WHERE c.relkind IN ('r', 'p', 'v', 'm', 'c') AND a.attnum > 0 AND NOT a.attisdropped
    UNION ALL
    SELECT n.nspname, p.proname, COALESCE(NULLIF(p.proargnames[arg.position], ''), '$' || arg.position), arg.type, false
    FROM pg_proc p
    JOIN pg_namespace n ON n.oid = p.pronamespace
    CROSS JOIN LATERAL unnest(COALESCE(p.proallargtypes, p.proargtypes::oid[])) WITH ORDINALITY AS arg (type, position)
    UNION ALL
    SELECT n.nspname, p.proname, p.proname, p.prorettype, false
    FROM pg_proc p
    JOIN pg_namespace n ON n.oid = p.pronamespace
)
SELECT schema || '.' || owner AS owner, name, type IN ('int8'::regtype, 'int8[]'::regtype) AS wide,
    type IN ('int2[]'::regtype, 'int4[]'::regtype, 'int8[]'::regtype) AS array, generated
FROM typed
WHERE type IN ('int2'::regtype, 'int4'::regtype, 'int8'::regtype, 'int2[]'::regtype, 'int4[]'::regtype, 'int8[]'::regtype)
    AND schema = ANY($1)
ORDER BY 1, 2`

type integerType struct {
	Owner     string
	Name      string
	Wide      bool
	Array     bool
	Generated bool
}

var (
	integerIDName = regexp.MustCompile(`(?:^|_)ids?$`)

	integerIDExceptions = map[string]string{
		"assistant.events.seq":          "事件的排序欄，不是主鍵，也不對外當識別",
		"procurement.agent_runs.job_id": "River 的 job 編號，型別由 River 決定",
	}

	bigintNames = []string{
		"accepted_deal_price", "additional_item_amount", "amount", "budget_per_unit", "buyer_last_read_seq",
		"comment_count", "compare_at_price", "confirmed", "conservative", "content_version", "declared_size",
		"discount_amount", "distinct_buyers", "estimated_amount", "expected", "fee", "free_shipping_threshold",
		"goods_amount", "gross", "items_subtotal", "last_event_seq", "last_seq", "like_count", "line_total",
		"max_discount_amount", "max_price", "min_available_seq", "min_price", "net", "net_amount", "net_spent",
		"order_count", "payable_amount", "price", "price_max", "price_min", "profile_version", "qualifying_orders",
		"range_lower_amount", "range_upper_amount", "rating_count", "recorded", "refund_amount", "refunded_amount",
		"reply_count", "resource_version_after", "resource_version_before", "seller_cancelled_orders", "seq",
		"settlement_amount", "settlement_debited", "settlement_fee", "settlement_net", "share_count",
		"shipping_amount", "shipping_fee", "size_bytes", "store_code", "store_last_read_seq", "submission_seq",
		"threshold_amount", "total_amount", "unit_price", "version", "view_count", "weight",
	}
)

func (c integerType) problem() string {
	switch {
	case c.Generated:
		return "資料庫發的流水號"
	case c.Array && c.Wide:
		return "BIGINT 陣列"
	case integerIDName.MatchString(c.Name):
		return "整數的 ID"
	case c.Wide && !slices.Contains(bigintNames, c.Name):
		return "不在名單的 BIGINT"
	}
	return ""
}

func integerTypes(t *testing.T, d *db.DB, schemas ...string) []integerType {
	t.Helper()
	rows, err := d.Pool().Query(context.Background(), integerTypesQuery, schemas)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[integerType])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestEntityIDsAreNotIntegers(t *testing.T) {
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	var schemas []string
	for _, m := range migrations() {
		schemas = append(schemas, m.Name)
	}
	found := integerTypes(t, d, schemas...)
	if len(found) < 100 {
		t.Fatalf("只找到 %d 個整數欄位，檢查範圍不對", len(found))
	}
	unusedNames, unusedExceptions := slices.Clone(bigintNames), map[string]bool{}
	for at := range integerIDExceptions {
		unusedExceptions[at] = true
	}
	for _, c := range found {
		at := c.Owner + "." + c.Name
		if _, ok := integerIDExceptions[at]; ok {
			delete(unusedExceptions, at)
			continue
		}
		if c.Wide {
			unusedNames = slices.DeleteFunc(unusedNames, func(name string) bool { return name == c.Name })
		}
		if problem := c.problem(); problem != "" {
			t.Errorf("%s 是%s；實體的 ID 是 uuid（ADR docs/adr/2026-09-25-row-identity-by-data-kind.md），金額、版本、序號、計數才把名稱加進 bigintNames", at, problem)
		}
	}
	for _, name := range unusedNames {
		t.Errorf("bigintNames 的 %s 沒有任何 BIGINT 用到：刪掉這一筆", name)
	}
	for at := range unusedExceptions {
		t.Errorf("例外 %s 沒有欄位用到：刪掉這一筆", at)
	}
}

func TestIntegerIDsAreFoundInEveryKindOfObject(t *testing.T) {
	d := pg.NewDB(t)
	if _, err := d.Pool().Exec(context.Background(), `
CREATE SCHEMA shop;
CREATE TABLE shop.things (
    number INTEGER
        GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    counter BIGSERIAL,
    foo_id BIGINT,
    short_id SMALLINT,
    merged_into BIGINT,
    foo_ids BIGINT[],
    blocked_buyers BIGINT[],
    owner_id UUID,
    amount BIGINT,
    position INTEGER
);
CREATE TYPE shop.pub_thing AS (title TEXT, holder BIGINT);
CREATE VIEW shop.totals AS SELECT CAST(sum(amount) AS BIGINT) AS amount, max(foo_id) AS latest_id FROM shop.things;
CREATE FUNCTION shop.pub_top(p_limit INTEGER) RETURNS TABLE (store_id BIGINT, price BIGINT) LANGUAGE sql AS $$ SELECT 1::bigint, 1::bigint $$;
CREATE FUNCTION shop.owner_of(p_thing UUID) RETURNS BIGINT LANGUAGE sql AS $$ SELECT 1::bigint $$;
`); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range integerTypes(t, d, "shop") {
		if problem := c.problem(); problem != "" {
			got = append(got, strings.TrimPrefix(c.Owner, "shop.")+"."+c.Name+" "+problem)
		}
	}
	slices.Sort(got)
	want := []string{
		"owner_of.owner_of 不在名單的 BIGINT",
		"pub_thing.holder 不在名單的 BIGINT",
		"pub_top.store_id 整數的 ID",
		"things.blocked_buyers BIGINT 陣列",
		"things.counter 資料庫發的流水號",
		"things.foo_id 整數的 ID",
		"things.foo_ids BIGINT 陣列",
		"things.merged_into 不在名單的 BIGINT",
		"things.number 資料庫發的流水號",
		"things.short_id 整數的 ID",
		"totals.latest_id 整數的 ID",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("得到 %q，預期 %q", got, want)
	}
}
