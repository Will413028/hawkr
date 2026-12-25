package arch

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
	exempt := []string{
		"InsertRefundAttempt", "CloseRefundAttempt", "MarkRefundCalled", "TouchPendingRefund",
		"BumpRefundLookupFailures", "ClearRefundLookupFailures", "MarkRefundSettlementOverdue", "ResolveRefundDuplicate",
	}
	factWrite := regexp.MustCompile(`(?:INSERT INTO|UPDATE|DELETE FROM)\s+payment\.(?:refunds|refund_attempts|refund_closures|refund_duplicates|disputes|dispute_orders|earnings_entries)\b|\bSET\s+settlement_(?:currency|amount|net|fee)\b`)
	name := regexp.MustCompile(`(?m)^-- name: (\w+)`)
	paths, err := filepath.Glob(filepath.Join(moduleRoot(t), "internal", "modules", "payment", "db", "queries", "*.sql"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("找不到查詢檔：%v", err)
	}
	var found []string
	for _, path := range paths {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		heads := name.FindAllSubmatchIndex(src, -1)
		for i, h := range heads {
			end := len(src)
			if i+1 < len(heads) {
				end = heads[i+1][0]
			}
			query := string(src[h[2]:h[3]])
			if !factWrite.Match(src[h[1]:end]) {
				continue
			}
			found = append(found, query)
			if !slices.Contains(PaymentMoneyWrites.Methods, query) && !slices.Contains(exempt, query) {
				t.Errorf("%s 寫了金額事實的表，卻沒有列進 PaymentMoneyWrites 或豁免名單", query)
			}
		}
	}
	for _, q := range append(slices.Clone(PaymentMoneyWrites.Methods), exempt...) {
		if !slices.Contains(found, q) {
			t.Errorf("名單裡的 %s 不是寫入這些表的查詢", q)
		}
	}
}
