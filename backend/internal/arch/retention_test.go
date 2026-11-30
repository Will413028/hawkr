package arch

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var retentionLiterals = map[string]bool{"4416": true, "8784": true, "43824": true, "1826": true}

func retentionViolations(path string, src []byte) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		return nil, err
	}
	var out []string
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.BasicLit:
			if x.Kind == token.INT && retentionLiterals[x.Value] {
				out = append(out, fset.Position(x.Pos()).String()+": 保存期限的時數只在 platform/retention 的理由表")
			}
		case *ast.BinaryExpr:
			l, lok := x.X.(*ast.BasicLit)
			r, rok := x.Y.(*ast.BasicLit)
			if x.Op == token.MUL && lok && rok && l.Value == "184" && r.Value == "24" {
				out = append(out, fset.Position(x.Pos()).String()+": 184 天的保存期限只在 platform/retention 的理由表")
			}
		}
		return true
	})
	return out, nil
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
	Year = 8784 * time.Hour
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
