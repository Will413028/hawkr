package arch

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEveryMoneyFactWriteGoesThroughTheSingleEntry(t *testing.T) {
	sources := listSources(t)
	fset := token.NewFileSet()
	imp := exportImporter(fset, sources)
	root := ModulePath + "/internal/modules/payment"
	packages, writes := 0, 0
	for _, p := range sources {
		if p.DepOnly || (p.ImportPath != root && !strings.HasPrefix(p.ImportPath, root+"/")) || p.ImportPath == PaymentMoneyWrites.StorePath {
			continue
		}
		var files []*ast.File
		for _, name := range p.GoFiles {
			f, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, f)
		}
		info, err := checkTypes(fset, imp, p.ImportPath, files, false)
		if err != nil {
			t.Fatalf("%s 型別檢查失敗：%v", p.ImportPath, err)
		}
		res := CheckMoneyWrites(fset, files, info, PaymentMoneyWrites)
		packages++
		writes += res.Writes
		for _, v := range res.Violations {
			t.Error(v)
		}
	}
	if packages < 4 || writes < len(PaymentMoneyWrites.Methods) {
		t.Fatalf("只掃到 %d 個套件、%d 處寫入：檢查範圍不對", packages, writes)
	}
}

const moneyFixtureHead = `package x

type Queries struct{}

func (*Queries) Write() {}

func (*Queries) Read() {}

type service struct{ q *Queries }

func (s *service) moneyChanged() {}

func run(fn func()) { fn() }
`

func TestCheckMoneyWritesFlagsAWriteThatSkipsTheEntry(t *testing.T) {
	rule := MoneyWrites{StorePath: "x", Receiver: "Queries", Methods: []string{"Write"}, Entry: "moneyChanged"}
	cases := []struct {
		name, body string
		want       int
	}{
		{"寫了沒走入口", `func (s *service) f() { s.q.Write() }`, 1},
		{"寫了也走入口", `func (s *service) f() { s.q.Write(); s.moneyChanged() }`, 0},
		{"只讀不算", `func (s *service) f() { s.q.Read() }`, 0},
		{"取方法值", `func (s *service) f() { w := s.q.Write; w() }`, 1},
		{"輔助函式的呼叫者都走入口", `func (s *service) h() { s.q.Write() }
func (s *service) f() { s.h(); s.moneyChanged() }`, 0},
		{"輔助函式有一個呼叫者沒走", `func (s *service) h() { s.q.Write() }
func (s *service) f() { s.h(); s.moneyChanged() }
func (s *service) g() { s.h() }`, 1},
		{"沒有人呼叫的輔助函式", `func (s *service) h() { s.q.Write() }`, 1},
		{"互相呼叫沒有入口", `func (s *service) h() { s.q.Write(); s.g() }
func (s *service) g() { s.h() }`, 1},
		{"閉包交給走入口的函式", `func (s *service) change(fn func()) { fn(); s.moneyChanged() }
func (s *service) f() { s.change(func() { s.q.Write() }) }`, 0},
		{"閉包交給不走入口的函式", `func (s *service) change(fn func()) { fn() }
func (s *service) f() { s.change(func() { s.q.Write() }) }`, 1},
		{"同一個函式裡的閉包跟著外層", `func (s *service) f() { w := func() { s.q.Write() }; w(); s.moneyChanged() }`, 0},
		{"套件層級的方法值", `var w = (&Queries{}).Write`, 1},
	}
	sources := listSources(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, "x.go", moneyFixtureHead+c.body+"\n", 0)
			if err != nil {
				t.Fatal(err)
			}
			info, err := checkTypes(fset, exportImporter(fset, sources), "x", []*ast.File{file}, false)
			if err != nil {
				t.Fatal(err)
			}
			res := CheckMoneyWrites(fset, []*ast.File{file}, info, rule)
			if len(res.Violations) != c.want {
				t.Fatalf("違規 %d 處，預期 %d：%v", len(res.Violations), c.want, res.Violations)
			}
		})
	}
}

func TestEveryPaymentQueryThatWritesAFactTableIsClassified(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join(moduleRoot(t), "internal", "modules", "payment", "db", "queries", "*.sql"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("找不到查詢檔：%v", err)
	}
	var sources []string
	for _, path := range paths {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sources = append(sources, string(src))
	}
	for _, v := range CheckMoneyQueries(sources, PaymentMoneyWrites) {
		t.Error(v)
	}
}

func TestCheckMoneyQueriesRejectsAnUnclassifiedWrite(t *testing.T) {
	rule := MoneyWrites{
		Methods:       []string{"Listed"},
		NonFactTables: []string{"queue"},
		Exempt:        map[string]string{"Excused": "理由"},
	}
	base := "-- name: Listed :exec\nUPDATE payment.refunds SET a = 1;\n-- name: Excused :exec\nDELETE FROM payment.disputes;\n"
	cases := []struct {
		name, sql string
		want      int
	}{
		{"只有分類過的寫入", "", 0},
		{"新的寫入沒分類", "-- name: Fresh :exec\nUPDATE payment.payment_attempts SET superseded_at = now();\n", 1},
		{"新的表預設算金額事實", "-- name: Fresh :exec\nINSERT INTO payment.adjustments (id) VALUES (1);\n", 1},
		{"CTE 裡的寫入", "-- name: Fresh :exec\nWITH x AS (\n  UPDATE payment.refunds AS r SET a = 1 RETURNING r.id\n)\nSELECT id FROM x;\n", 1},
		{"非金額事實的表不必分類", "-- name: Fresh :exec\nINSERT INTO payment.queue (id) VALUES (1);\n", 0},
		{"只讀不算", "-- name: Fresh :one\nSELECT * FROM payment.refunds FOR UPDATE;\n", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := CheckMoneyQueries([]string{base + c.sql}, rule)
			if len(got) != c.want {
				t.Fatalf("違規 %d 處，預期 %d：%v", len(got), c.want, got)
			}
		})
	}
	stale := rule
	stale.Exempt = map[string]string{"Excused": "理由", "Gone": "理由"}
	if got := CheckMoneyQueries([]string{base}, stale); len(got) != 1 {
		t.Errorf("名單裡沒有對應的寫入查詢：違規 %v，預期 1", got)
	}
	blank := rule
	blank.Exempt = map[string]string{"Excused": ""}
	if got := CheckMoneyQueries([]string{base}, blank); len(got) != 1 {
		t.Errorf("豁免沒有理由：違規 %v，預期 1", got)
	}
}
