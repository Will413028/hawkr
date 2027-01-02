package arch

import (
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/lockorder"
)

func TestLockOrderIsBottomUpOverTheDependencyTable(t *testing.T) {
	t.Parallel()
	root := moduleRoot(t)
	lockLast := map[string][]string{}
	for _, module := range moduleNames(t, root) {
		files := map[string][]byte{}
		moduleSources(t, root, module, func(path string, src []byte) { files[path] = src })
		problems, err := LockLastProblems(module, Dependencies, files)
		if err != nil {
			t.Fatal(err)
		}
		lockLast[module] = problems
	}
	for _, problem := range lockOrderProblems(Dependencies, lockorder.Modules, lockLast) {
		t.Error(problem)
	}
}

func TestLockOrderProblemsFlagsMissingExtraAndTopDownEntries(t *testing.T) {
	t.Parallel()
	deps := map[string][]string{"identity": {}, "buyer": {"identity"}, "social": {"buyer"}}
	got := lockOrderProblems(deps, []string{"buyer", "identity", "ghost"}, nil)
	want := []string{
		"lockorder.Modules 有依賴表沒有的模組 ghost",
		"lockorder.Modules 缺少模組 social",
		"lockorder.Modules 把 buyer 排在它依賴的 identity 之前",
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("problems = %q，預期 %q", got, want)
	}
}

func TestAModuleMayLockLastOnlyWhenItWritesItsOwnHoldsAndDependsOnNothing(t *testing.T) {
	t.Parallel()
	const insert = "-- name: Place :exec\nINSERT INTO holds_mod.holds (id) VALUES (sqlc.arg(id)) ON CONFLICT DO NOTHING;\n"
	source := func(imports, body string) []byte {
		return []byte("package holds\n\nimport (\n" + imports + ")\n\nfunc f() {\n" + body + "}\n")
	}
	clean := map[string][]byte{
		"m/db/queries/holds.sql": []byte(insert),
		"m/holds.go":             source("\t_ \""+platformPath+"db\"\n", ""),
		"m/internal/store/db.go": source("", "\tconn.Exec()\n"),
	}
	for name, c := range map[string]struct {
		deps []string
		file string
		src  []byte
		want string
	}{
		"符合條件":         {},
		"有依賴":          {deps: []string{"buyer"}, want: "依賴了 buyer"},
		"寫別人的表":        {file: "m/db/queries/other.sql", src: []byte("-- name: Drop :exec\nDELETE FROM buyer.buyers;\n"), want: "寫 buyer.buyers"},
		"寫自己的其他表":      {file: "m/db/queries/other.sql", src: []byte("-- name: Touch :exec\nUPDATE holds_mod.audit SET at = now();\n"), want: "寫 holds_mod.audit"},
		"在 CTE 裡寫別人的表": {file: "m/db/queries/other.sql", src: []byte("-- name: Cte :one\nWITH d AS (DELETE FROM buyer.buyers RETURNING 1) SELECT count(*) FROM d;\n"), want: "寫 buyer.buyers"},
		"鎖別人的列":        {file: "m/db/queries/other.sql", src: []byte("-- name: Lock :many\nSELECT id FROM buyer.buyers FOR UPDATE;\n"), want: "鎖 buyer.buyers"},
		"函式寫別人的表":      {file: "m/db/objects.sql", src: []byte("CREATE FUNCTION holds_mod.f() RETURNS void LANGUAGE sql BEGIN ATOMIC DELETE FROM buyer.buyers; END;\n"), want: "寫 buyer.buyers"},
		"排工作":          {file: "m/jobs.go", src: source("\t_ \""+platformPath+"jobs\"\n", ""), want: "可能寫別人的資料"},
		"Go 裡直接下 SQL":  {file: "m/raw.go", src: source("", "\tconn.Exec()\n"), want: "直接呼叫 Exec"},
		"import 別的模組":  {file: "m/peer.go", src: source("\t_ \""+modulesPath+"buyer\"\n", ""), want: "可能寫別人的資料"},
	} {
		files := maps.Clone(clean)
		if c.file != "" {
			files[c.file] = c.src
		}
		got, err := LockLastProblems("holds_mod", map[string][]string{"holds_mod": c.deps}, files)
		if err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		if c.want == "" && len(got) != 0 {
			t.Errorf("%s：%v", name, got)
		}
		if c.want != "" && !anyContains(got, c.want) {
			t.Errorf("%s：缺少「%s」：%v", name, c.want, got)
		}
	}
	deps := map[string][]string{"user": {"holds_mod"}, "holds_mod": {}}
	order := []string{"user", "holds_mod"}
	if got := lockOrderProblems(deps, order, map[string][]string{"holds_mod": nil}); len(got) != 0 {
		t.Errorf("符合條件的模組排在最後被判違規：%v", got)
	}
	if got := lockOrderProblems(deps, order, map[string][]string{"holds_mod": {"holds_mod：寫 buyer.buyers"}}); !anyContains(got, "寫 buyer.buyers") {
		t.Errorf("條件不成立卻沒有違規：%v", got)
	}
}

func TestIDsImportsNoProjectPackage(t *testing.T) {
	t.Parallel()
	paths, err := filepath.Glob(filepath.Join(moduleRoot(t), "internal", "platform", "ids", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	scanned := 0
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		scanned++
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, i := range f.Imports {
			if strings.HasPrefix(strings.Trim(i.Path.Value, `"`), ModulePath+"/") {
				t.Errorf("%s import %s：ids 在可最後上鎖模組的允許清單裡，不得依賴專案內的套件", path, i.Path.Value)
			}
		}
	}
	if scanned == 0 {
		t.Fatal("沒有掃到任何檔")
	}
}

func lockOrderProblems(deps map[string][]string, order []string, lockLast map[string][]string) []string {
	var out []string
	pos := map[string]int{}
	for i, m := range order {
		if _, dup := pos[m]; dup {
			out = append(out, "lockorder.Modules 重複列出 "+m)
		}
		pos[m] = i
		if _, ok := deps[m]; !ok {
			out = append(out, "lockorder.Modules 有依賴表沒有的模組 "+m)
		}
	}
	for m, ds := range deps {
		p, ok := pos[m]
		if !ok {
			out = append(out, "lockorder.Modules 缺少模組 "+m)
			continue
		}
		for _, d := range ds {
			if q, ok := pos[d]; ok && q > p {
				why, checked := lockLast[d]
				if checked && len(why) == 0 {
					continue
				}
				problem := "lockorder.Modules 把 " + m + " 排在它依賴的 " + d + " 之前"
				if checked {
					problem += "（不能最後上鎖：" + strings.Join(why, "；") + "）"
				}
				out = append(out, problem)
			}
		}
	}
	return out
}

func TestDeclaredTableOrderCoversExactlyTheTablesOfEachSchema(t *testing.T) {
	t.Parallel()
	for schema, groups := range lockorder.Tables {
		raw, err := os.ReadFile("../modules/" + schema + "/db/schema.sql")
		if err != nil {
			t.Fatal(err)
		}
		var existing []string
		for _, m := range regexp.MustCompile(`(?m)^CREATE TABLE `+schema+`\.(\w+)`).FindAllStringSubmatch(string(raw), -1) {
			existing = append(existing, m[1])
		}
		declared := slices.Concat(groups...)
		slices.Sort(existing)
		slices.Sort(declared)
		if !slices.Equal(existing, declared) {
			t.Errorf("lockorder.Tables[%q] = %q，schema.sql 的表 = %q", schema, declared, existing)
		}
	}
}
