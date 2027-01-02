package idcolumns_test

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
	"github.com/Will413028/hawkr/backend/internal/platform/idcolumns"
)

const root = "../../.."

func schemaColumns(t *testing.T) []string {
	t.Helper()
	var found []string
	for _, pattern := range []string{"internal/*/*/db/schema.sql", "internal/*/*/db/pub.sql", "internal/*/*/db/objects.sql"} {
		files, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil || len(files) == 0 {
			t.Fatalf("%s：%v，找到 %d 個檔", pattern, err, len(files))
		}
		for _, file := range files {
			raw, err := os.ReadFile(file) //nolint:gosec // the repository's own schema files
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range idcolumns.ParseColumns(string(raw)) {
				found = append(found, c.Name)
			}
			for _, name := range idcolumns.ViewColumnNames() {
				if strings.Contains(string(raw), "CREATE VIEW "+name[:strings.LastIndex(name, ".")]+" AS") {
					found = append(found, name)
				}
			}
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

func TestEverySchemaUUIDColumnIsClassified(t *testing.T) {
	t.Parallel()
	for _, problem := range idcolumns.Problems(schemaColumns(t), idcolumns.Columns, idcolumns.Exceptions, idcolumns.ViewColumns, idcolumns.UnionViewColumns) {
		t.Error(problem)
	}
}

func TestProblemsReportsEveryKindOfGap(t *testing.T) {
	t.Parallel()
	found := []string{"a.t.id", "a.t.owner", "a.u.id", "a.v.id"}
	columns := map[string]string{"a.t.id": "SkuID", "a.u.id": "StoreID"}
	exceptions := map[string]string{"a.t.owner": "多型"}
	views := map[string]string{"a.v.id": "a.t.id"}
	unions := map[string][]string{"a.u.id": {"a.t.id"}}
	if got := idcolumns.Problems(found, columns, exceptions, views, unions); len(got) != 0 {
		t.Fatalf("完整的對照表回報 %v", got)
	}
	for name, c := range map[string]struct {
		columns, exceptions, views map[string]string
		unions                     map[string][]string
		want                       string
	}{
		"拿掉一個欄位":      {map[string]string{"a.u.id": "StoreID"}, exceptions, map[string]string{"a.v.id": "a.t.owner"}, unions, "a.t.id 是 uuid 欄位"},
		"列在兩張表":       {columns, map[string]string{"a.t.owner": "多型", "a.t.id": "重複"}, views, unions, "a.t.id 同時列在兩張表"},
		"欄位已不存在":      {map[string]string{"a.t.id": "SkuID", "a.u.id": "StoreID", "a.t.gone": "SkuID"}, exceptions, views, unions, "列了 a.t.gone"},
		"view 來源沒有分類": {columns, exceptions, map[string]string{"a.v.id": "a.t.missing"}, unions, "來源 a.t.missing"},
		"聯集欄位沒有自己的種類": {map[string]string{"a.t.id": "SkuID"}, exceptions, views, unions, "a.u.id 有自己的種類"},
		"聯集沒有來源":      {columns, exceptions, views, map[string][]string{"a.u.id": nil}, "a.u.id 沒有列來源"},
		"聯集來源沒有分類":    {columns, exceptions, views, map[string][]string{"a.u.id": {"a.t.owner"}}, "來源 a.t.owner"},
	} {
		got := idcolumns.Problems(found, c.columns, c.exceptions, c.views, c.unions)
		if !slices.ContainsFunc(got, func(p string) bool { return strings.Contains(p, c.want) }) {
			t.Errorf("%s：%v 沒有提到 %q", name, got, c.want)
		}
	}
}

func TestParseColumnsReadsNullabilityArraysAndTableKeys(t *testing.T) {
	t.Parallel()
	got := idcolumns.ParseColumns(`CREATE TABLE a.t (
    id UUID PRIMARY KEY,
    owner_id UUID NOT NULL,
    parent_id UUID,
    tag_ids UUID[] NOT NULL,
    left_id UUID,
    name TEXT NOT NULL,
    PRIMARY KEY (left_id)
);

CREATE TABLE a.t_2027 PARTITION OF a.t FOR VALUES FROM ('2027-01-01') TO ('2028-01-01');

CREATE UNLOGGED TABLE a.u (
    id UUID PRIMARY KEY
);
`)
	want := []idcolumns.Column{
		{Name: "a.t.id", NotNull: true},
		{Name: "a.t.owner_id", NotNull: true},
		{Name: "a.t.parent_id"},
		{Name: "a.t.tag_ids", NotNull: true, Array: true},
		{Name: "a.t.left_id", NotNull: true},
		{Name: "a.u.id", NotNull: true},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v want %+v", got, want)
	}
}

func TestEveryEntityInTheTableIsDeclared(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../ids/entities.go")
	if err != nil {
		t.Fatal(err)
	}
	declared := map[string]bool{}
	for _, m := range regexp.MustCompile(`(\w+ID)\s*=\s*ID\[`).FindAllSubmatch(raw, -1) {
		declared[string(m[1])] = true
	}
	for column, entity := range idcolumns.Columns {
		if !declared[entity] {
			t.Errorf("%s 對到 %s，ids 沒有這個型別", column, entity)
		}
	}
	for _, entity := range idcolumns.Converted {
		if !declared[entity] {
			t.Errorf("Converted 的 %s，ids 沒有這個型別", entity)
		}
	}
}

func TestModulesStoringEachEntity(t *testing.T) {
	t.Parallel()
	goldentest.Check(t, "entity_modules.golden.json", idcolumns.Modules(idcolumns.Columns))
}

func TestSqlcOverridesMatchTheTable(t *testing.T) {
	t.Parallel()
	dirs, err := idcolumns.ConfigDirs(root)
	if err != nil || len(dirs) == 0 {
		t.Fatalf("%v，找到 %d 份 sqlc.yaml", err, len(dirs))
	}
	for _, dir := range dirs {
		current, want, err := idcolumns.Generate(dir)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(current, want) {
			t.Errorf("%s/sqlc.yaml 的 overrides 與對照表不同，跑 make sqlc", dir)
		}
	}
}

func TestOverrideTakesNullabilityOfAUnionViewColumnFromItsSources(t *testing.T) {
	t.Parallel()
	config := []byte("        overrides:\n")
	found := []idcolumns.Column{{Name: "a.u.id"}}
	columns := map[string]string{"a.u.id": "SkuID"}
	unions := map[string][]string{"a.u.id": {"a.t.id", "a.t.maybe"}}
	for _, c := range []struct {
		maybeNotNull bool
		pointer      bool
	}{{true, false}, {false, true}} {
		sources := map[string]idcolumns.Column{"a.t.id": {NotNull: true}, "a.t.maybe": {NotNull: c.maybeNotNull}}
		got, err := idcolumns.Override(config, found, columns, nil, unions, []string{"SkuID"}, sources)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(got), "pointer: true") != c.pointer {
			t.Errorf("來源 NotNull=%v：\n%s", c.maybeNotNull, got)
		}
	}
	if _, err := idcolumns.Override(config, found, columns, nil, unions, []string{"SkuID"}, nil); err == nil {
		t.Error("找不到來源欄位卻沒有回錯誤")
	}
}

func TestOverrideReplacesOnlyColumnEntries(t *testing.T) {
	t.Parallel()
	config := []byte("    gen:\n      go:\n        overrides:\n          - column: \"a.t.old\"\n            go_type: string\n          - db_type: \"uuid\"\n            go_type: x\n        out: o\n")
	found := []idcolumns.Column{
		{Name: "a.t.id", NotNull: true}, {Name: "a.t.kept", Array: true, NotNull: true}, {Name: "a.t.maybe"},
		{Name: "a.t.refs", Array: true}, {Name: "a.t.other", NotNull: true},
	}
	columns := map[string]string{"a.t.id": "SkuID", "a.t.kept": "SkuID", "a.t.maybe": "SkuID", "a.t.refs": "SkuID", "a.t.other": "StoreID"}
	got, err := idcolumns.Override(config, found, columns, nil, nil, []string{"SkuID"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	const imported = "              import: \"github.com/Will413028/hawkr/backend/internal/platform/ids\"\n              type: \"SkuID\"\n"
	want := "    gen:\n      go:\n        overrides:\n" +
		"          - column: \"a.t.id\"\n            go_type:\n" + imported +
		"          - column: \"a.t.kept\"\n            go_type:\n" + imported + "              slice: true\n" +
		"          - column: \"a.t.maybe\"\n            go_type:\n" + imported + "              pointer: true\n" +
		"          - column: \"a.t.refs\"\n            go_type:\n" + imported + "              slice: true\n" +
		"          - db_type: \"uuid\"\n            go_type: x\n        out: o\n"
	if string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}
