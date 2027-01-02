//go:build integration

package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/idcolumns"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

func parsedColumns(t *testing.T, name string) []idcolumns.Column {
	t.Helper()
	files, err := filepath.Glob("../*/*/db/" + name)
	if err != nil || len(files) == 0 {
		t.Fatalf("%s：%v，找到 %d 個檔", name, err, len(files))
	}
	var out []idcolumns.Column
	for _, file := range files {
		raw, err := os.ReadFile(file) //nolint:gosec // the repository's own schema files
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, idcolumns.ParseColumns(string(raw))...)
	}
	return out
}

func TestEveryUUIDColumnInTheDatabaseIsClassified(t *testing.T) {
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	rows, err := d.Pool().Query(ctx, `
SELECT n.nspname || '.' || c.relname || '.' || a.attname, a.attnotnull, a.atttypid = 'uuid[]'::regtype, c.relkind::text
FROM pg_attribute a
JOIN pg_class c ON c.oid = a.attrelid
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE a.attnum > 0 AND NOT a.attisdropped AND NOT c.relispartition
  AND c.relkind IN ('r', 'p', 'v', 'm')
  AND a.atttypid IN ('uuid'::regtype, 'uuid[]'::regtype)
  AND n.nspname <> 'information_schema' AND n.nspname NOT LIKE 'pg\_%'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var found []string
	tables := map[string]idcolumns.Column{}
	for rows.Next() {
		var c idcolumns.Column
		var kind string
		if err := rows.Scan(&c.Name, &c.NotNull, &c.Array, &kind); err != nil {
			t.Fatal(err)
		}
		found = append(found, c.Name)
		if kind == "r" || kind == "p" {
			tables[c.Name] = c
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, c := range parsedColumns(t, "pub.sql") {
		found = append(found, c.Name)
	}
	slices.Sort(found)
	for _, problem := range idcolumns.Problems(slices.Compact(found), idcolumns.Columns, idcolumns.Exceptions, idcolumns.ViewColumns, idcolumns.UnionViewColumns) {
		t.Error(problem)
	}
	for _, declared := range parsedColumns(t, "schema.sql") {
		if actual, ok := tables[declared.Name]; !ok || actual != declared {
			t.Errorf("%s：schema.sql 讀出 %+v，資料庫是 %+v（存在 %v）；sqlc 的 override 依 schema.sql 決定指標與切片", declared.Name, declared, actual, ok)
		}
	}
}
