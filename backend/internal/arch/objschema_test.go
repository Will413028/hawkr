package arch

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var (
	routineStart     = regexp.MustCompile(`(?i)\bCREATE\s+(?:OR\s+REPLACE\s+)?(?:FUNCTION|PROCEDURE|VIEW|MATERIALIZED\s+VIEW)\b`)
	routineDollarTag = regexp.MustCompile(`\$\w*\$`)
	atomicBody       = regexp.MustCompile(`(?i)\bBEGIN\s+ATOMIC\b`)
	atomicEnd        = regexp.MustCompile(`(?im)^END;`)
	qualified        = regexp.MustCompile(`(?:^|[^\w."])"?(\w+)"?\."?\w`)
)

func routineStatements(sql string) []string {
	var out []string
	for _, start := range routineStart.FindAllStringIndex(sql, -1) {
		rest := sql[start[0]:]
		semicolon := strings.Index(rest, ";")
		tag := routineDollarTag.FindStringIndex(rest)
		atomic := atomicBody.FindStringIndex(rest)
		end := len(rest)
		switch {
		case len(atomic) > 0 && (semicolon < 0 || atomic[0] < semicolon):
			if at := atomicEnd.FindStringIndex(rest); at != nil {
				end = at[1]
			}
		case len(tag) > 0 && (semicolon < 0 || tag[0] < semicolon):
			if at := strings.Index(rest[tag[1]:], rest[tag[0]:tag[1]]); at >= 0 {
				end = tag[1] + at + tag[1] - tag[0]
			}
		case semicolon >= 0:
			end = semicolon + 1
		}
		out = append(out, rest[:end])
	}
	return out
}

func foreignSchemas(sql, module string, modules []string) []string {
	var out []string
	for _, statement := range routineStatements(sql) {
		for _, m := range qualified.FindAllStringSubmatch(statement, -1) {
			if m[1] != module && slices.Contains(modules, m[1]) && !slices.Contains(out, m[1]) {
				out = append(out, m[1])
			}
		}
	}
	return out
}

func TestModuleRoutinesStayInTheirOwnSchema(t *testing.T) {
	root := filepath.Join(moduleRoot(t), "internal", "modules")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var modules []string
	for _, e := range entries {
		if e.IsDir() {
			modules = append(modules, e.Name())
		}
	}
	checked := 0
	for _, module := range modules {
		files, err := filepath.Glob(filepath.Join(root, module, "db", "migrations", "*.sql"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range append(files, filepath.Join(root, module, "db", "objects.sql")) {
			raw, err := os.ReadFile(path)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			checked += len(routineStatements(string(raw)))
			if found := foreignSchemas(string(raw), module, modules); len(found) > 0 {
				t.Errorf("%s：函式與 view 只能參照 %s 自己的 schema，卻參照了 %v", path, module, found)
			}
		}
	}
	if checked < 50 {
		t.Fatalf("只找到 %d 個函式與 view，檢查範圍不對", checked)
	}
}

func TestForeignSchemaDetection(t *testing.T) {
	modules := []string{"alpha", "beta"}
	for name, tc := range map[string]struct {
		sql  string
		want []string
	}{
		"atomic":     {"CREATE FUNCTION alpha.f() RETURNS SETOF alpha.t\nLANGUAGE sql\nBEGIN ATOMIC\n    SELECT * FROM alpha.t JOIN beta.pub_t() b ON true;\nEND;\n", []string{"beta"}},
		"dollar":     {"CREATE OR REPLACE FUNCTION alpha.f() RETURNS void LANGUAGE plpgsql AS $$ BEGIN PERFORM 1; DELETE FROM beta.t; END $$;", []string{"beta"}},
		"view":       {"CREATE VIEW alpha.v AS SELECT * FROM \"beta\".\"t\";", []string{"beta"}},
		"signature":  {"CREATE FUNCTION alpha.f(x beta.kind) RETURNS void LANGUAGE sql AS $$ SELECT 1 $$;", []string{"beta"}},
		"own":        {"CREATE FUNCTION alpha.f() RETURNS SETOF alpha.t LANGUAGE sql AS $$ SELECT * FROM alpha.t beta $$;", nil},
		"not a body": {"CREATE FUNCTION alpha.f() RETURNS int LANGUAGE sql AS $$ SELECT 1 $$;\nALTER TABLE beta.t DROP COLUMN c;", nil},
	} {
		if got := foreignSchemas(tc.sql, "alpha", modules); !slices.Equal(got, tc.want) {
			t.Errorf("%s：%v，預期 %v", name, got, tc.want)
		}
	}
}
