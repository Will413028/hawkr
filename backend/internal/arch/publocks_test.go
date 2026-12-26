package arch

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

var (
	sqlFunctionStart = regexp.MustCompile(`(?m)^CREATE (?:OR REPLACE )?(?:FUNCTION|VIEW|TYPE|TRIGGER) +([a-z_]+\.[a-z_0-9]+)?`)
	sqlRowLock       = regexp.MustCompile(`(?i)\bFOR\s+(NO\s+KEY\s+UPDATE|UPDATE|KEY\s+SHARE|SHARE)\b|\bpg_(try_)?advisory`)
	sqlCall          = regexp.MustCompile(`\b([a-z_]+\.[a-z_0-9]+)\s*\(`)
)

func lockingPubFunctions(sql string) []string {
	starts := sqlFunctionStart.FindAllStringSubmatchIndex(sql, -1)
	bodies := map[string]string{}
	for i, m := range starts {
		if m[2] < 0 {
			continue
		}
		end := len(sql)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		bodies[sql[m[2]:m[3]]] = sql[m[0]:end]
	}
	var locks func(name string, seen map[string]bool) bool
	locks = func(name string, seen map[string]bool) bool {
		body, ok := bodies[name]
		if !ok || seen[name] {
			return false
		}
		seen[name] = true
		if sqlRowLock.MatchString(body) {
			return true
		}
		for _, call := range sqlCall.FindAllStringSubmatch(body, -1) {
			if locks(call[1], seen) {
				return true
			}
		}
		return false
	}
	pub := regexp.MustCompile(`^[a-z_]+\.pub_`)
	var out []string
	for name := range bodies {
		if pub.MatchString(name) && locks(name, map[string]bool{}) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

func TestPublishedSQLTakesNoLock(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(moduleRoot(t), "internal", "modules", "*", "db", "objects.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 5 {
		t.Fatalf("只找到 %d 份 objects.sql，檢查範圍不對", len(files))
	}
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if names := lockingPubFunctions(string(raw)); len(names) > 0 {
			t.Errorf("%s：pub_* 是跨模組唯讀發布，不得上鎖：%v", path, names)
		}
	}
}

func TestPublishedSQLLockDetectionFollowsHelpers(t *testing.T) {
	sql := `CREATE FUNCTION a.helper() RETURNS SETOF a.t
BEGIN ATOMIC
    SELECT * FROM a.t FOR UPDATE;
END;

CREATE FUNCTION a.pub_direct() RETURNS SETOF a.t
BEGIN ATOMIC
    SELECT * FROM a.t FOR NO KEY UPDATE;
END;

CREATE FUNCTION a.pub_indirect() RETURNS SETOF a.t
BEGIN ATOMIC
    SELECT * FROM a.helper();
END;

CREATE FUNCTION a.pub_clean() RETURNS SETOF a.t
BEGIN ATOMIC
    SELECT * FROM a.t;
END;
`
	if got := lockingPubFunctions(sql); !slices.Equal(got, []string{"a.pub_direct", "a.pub_indirect"}) {
		t.Fatalf("got %v", got)
	}
}
