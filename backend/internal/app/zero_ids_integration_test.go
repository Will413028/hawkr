//go:build integration

package app

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var zeroIDExceptions = map[string]string{
	"seller.store_closure_reasons.source_id": "只有終止合作的原因有來源措施；來源是主鍵的一部分不能是 NULL，其他原因寫全零（store_closure_reasons_source_check）",
	"seller.store_closing_reasons.source_id": "只有終止合作的原因有來源措施；來源是主鍵的一部分不能是 NULL，其他原因寫全零（store_closing_reasons_source_check）",
}

const requiredIDsQuery = `
SELECT n.nspname || '.' || c.relname, a.attname,
    ARRAY(SELECT pg_get_constraintdef(k.oid) FROM pg_constraint k
        WHERE k.conrelid = c.oid AND k.contype = 'c' AND k.convalidated AND a.attnum = ANY(k.conkey))
FROM pg_attribute a
JOIN pg_class c ON c.oid = a.attrelid
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind IN ('r', 'p') AND a.attnum > 0 AND NOT a.attisdropped
    AND a.attnotnull AND a.atttypid = 'uuid'::regtype AND n.nspname = ANY($1)
ORDER BY 1, 2`

func requiredIDs(t *testing.T, d *db.DB, schemas ...string) []requiredID {
	t.Helper()
	rows, err := d.Pool().Query(context.Background(), requiredIDsQuery, schemas)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[requiredID])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRequiredIDsRejectTheZeroUUID(t *testing.T) {
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	var schemas []string
	for _, m := range migrations() {
		schemas = append(schemas, m.Name)
	}
	found := requiredIDs(t, d, schemas...)
	if len(found) < 300 {
		t.Fatalf("只找到 %d 個 NOT NULL 的 uuid 欄位，檢查範圍不對", len(found))
	}
	for _, problem := range zeroIDProblems(found, zeroIDExceptions) {
		t.Errorf("%s（ADR docs/adr/2026-09-25-row-identity-by-data-kind.md）", problem)
	}
}

func TestRequiredIDsAreReadFromTheCatalog(t *testing.T) {
	d := pg.NewDB(t)
	if _, err := d.Pool().Exec(context.Background(), `
CREATE SCHEMA shop;
CREATE TABLE shop.things (
    id UUID PRIMARY KEY,
    owner_id UUID NOT NULL,
    root_id UUID NOT NULL GENERATED ALWAYS AS (id) STORED,
    bare_id UUID NOT NULL,
    optional_id UUID,
    CONSTRAINT things_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, owner_id, root_id]))
);
CREATE TABLE shop.events (
    thing_id UUID NOT NULL,
    at DATE NOT NULL,
    CONSTRAINT events_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[thing_id]))
) PARTITION BY RANGE (at);
CREATE TABLE shop.events_all PARTITION OF shop.events DEFAULT;
`); err != nil {
		t.Fatal(err)
	}
	got := zeroIDProblems(requiredIDs(t, d, "shop"), nil)
	want := []string{"shop.things.bare_id 是 NOT NULL 的 uuid 卻沒擋全零：加進該表的 <table>_ids_present"}
	if !slices.Equal(got, want) {
		t.Fatalf("得到 %q，預期 %q", got, want)
	}
}
