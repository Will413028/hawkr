package arch

import (
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

func evalConst(e ast.Expr) (constant.Value, bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind != token.INT && x.Kind != token.FLOAT {
			return nil, false
		}
		v := constant.MakeFromLiteral(x.Value, x.Kind, 0)
		return v, v.Kind() != constant.Unknown
	case *ast.ParenExpr:
		return evalConst(x.X)
	case *ast.BinaryExpr:
		l, lok := evalConst(x.X)
		r, rok := evalConst(x.Y)
		if !lok || !rok || (x.Op != token.ADD && x.Op != token.SUB && x.Op != token.MUL && x.Op != token.QUO) {
			return nil, false
		}
		v := constant.BinaryOp(l, x.Op, r)
		if v.Kind() == constant.Unknown {
			return nil, false
		}
		if x.Op == token.QUO && l.Kind() == constant.Int && r.Kind() == constant.Int {
			v = constant.ToInt(v)
			if v.Kind() == constant.Unknown || constant.Compare(constant.BinaryOp(v, token.MUL, r), token.EQL, l) == false {
				return nil, false
			}
		}
		return v, true
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok && id.Name == "time" {
			n := map[string]int64{"Nanosecond": 1, "Microsecond": 1e3, "Millisecond": 1e6, "Second": 1e9, "Minute": 60e9, "Hour": 3600e9}[x.Sel.Name]
			if n != 0 {
				return constant.MakeInt64(n), true
			}
		}
	case *ast.CallExpr:
		if s, ok := x.Fun.(*ast.SelectorExpr); ok {
			if id, ok := s.X.(*ast.Ident); ok && id.Name == "time" && s.Sel.Name == "Duration" && len(x.Args) == 1 {
				return evalConst(x.Args[0])
			}
		}
	}
	return nil, false
}

func retentionShape(e ast.Expr) (unit, multiply bool) {
	ast.Inspect(e, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && id.Name == "time" && x.Sel.Name != "Duration" {
				unit = true
			}
		case *ast.BinaryExpr:
			if x.Op == token.MUL {
				multiply = true
			}
		}
		return true
	})
	return
}

func retentionPeriodValue(v constant.Value, e ast.Expr) bool {
	unit, multiply := retentionShape(e)
	for _, row := range retention.Rows() {
		ns := int64(row.Period)
		hours := int64(row.Period / time.Hour)
		days := hours / 24
		if v.Kind() != constant.Int {
			continue
		}
		if constant.Compare(v, token.EQL, constant.MakeInt64(ns)) || constant.Compare(v, token.EQL, constant.MakeInt64(hours)) && !unit || constant.Compare(v, token.EQL, constant.MakeInt64(days)) && (unit || multiply) {
			return true
		}
	}
	return false
}

func retentionViolations(path string, src []byte) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		return nil, err
	}
	var out []string
	ast.Inspect(file, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && len(call.Args) == 3 {
			if selector, ok := call.Fun.(*ast.SelectorExpr); ok && selector.Sel.Name == "AddDate" {
				if value, ok := evalConst(call.Args[2]); ok && value.Kind() == constant.Int {
					for _, row := range retention.Rows() {
						days := int64(row.Period / (24 * time.Hour))
						if constant.Compare(value, token.EQL, constant.MakeInt64(days)) {
							out = append(out, fset.Position(call.Args[2].Pos()).String()+": 保存期限只在 platform/retention 的理由表")
							break
						}
					}
				}
			}
		}
		e, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		v, ok := evalConst(e)
		if !ok {
			return true
		}
		if retentionPeriodValue(v, e) {
			out = append(out, fset.Position(e.Pos()).String()+": 保存期限只在 platform/retention 的理由表")
		}
		switch e.(type) {
		case *ast.BinaryExpr, *ast.ParenExpr:
			return false
		}
		return true
	})
	return out, nil
}

func TestRetentionViolationsCatchesEquivalentExpressions(t *testing.T) {
	tests := []struct {
		name string
		expr string
		want bool
	}{
		{"days before hours", "const a = 184 * 24 * time.Hour", true},
		{"hours before days", "const b = 24 * 184 * time.Hour", true},
		{"parenthesized multiplication", "const c = (6 * 736) * time.Hour", true},
		{"bare retention hours", "const d = 4416", true},
		{"duration conversion of retention hours", "var a = time.Duration(4416)", true},
		{"duration conversion of retention days", "var b = time.Duration(184 * 24)", true},
		{"add date retention days", "var c = t.AddDate(0, 0, 1826)", true},
		{"add date unrelated days", "var d = t.AddDate(0, 0, 7)", false},
		{"duration conversion", "const e = time.Duration(4416) * time.Hour", true},
		{"unrelated small integer", "const f = 184", false},
		{"ordinary duration", "const g = 10 * time.Minute", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := []byte("package x\nimport \"time\"\n" + tt.expr)
			got, err := retentionViolations("x.go", src)
			if err != nil {
				t.Fatal(err)
			}
			if (len(got) > 0) != tt.want {
				t.Fatalf("violations = %v, want flagged %v", got, tt.want)
			}
		})
	}
}

func TestNoRetentionPeriodOutsideTheReasonTable(t *testing.T) {
	root := moduleRoot(t)
	table := filepath.Join(root, "internal", "platform", "retention")
	scanned := 0
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if path == table || d.Name() == "gen" || d.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if generatedFile(src) {
				return nil
			}
			scanned++
			got, err := retentionViolations(path, src)
			if err != nil {
				return err
			}
			for _, v := range got {
				t.Error(v)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if scanned < 500 {
		t.Fatalf("只掃到 %d 個檔：檢查範圍不對", scanned)
	}
}

func TestRetentionGuardFlagsTheReasonTableNumbers(t *testing.T) {
	src := []byte(`package x
import "time"
const (
	SnapshotRetention = 4416 * time.Hour
	FiveYears = 43824 * time.Hour
	Fine = 5 * time.Minute
)
var days = 184 * 24
`)
	got, err := retentionViolations("x.go", src)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d violations: %v", len(got), got)
	}
}
