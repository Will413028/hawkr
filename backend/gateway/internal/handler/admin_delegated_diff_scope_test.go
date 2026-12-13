package handler

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

func TestDelegatedOrchestrateCallSites_AllDeclareSnapshotFields(t *testing.T) {
	all, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("glob 失敗: %v", err)
	}
	files := make([]string, 0, len(all))
	for _, f := range all {
		if !strings.HasSuffix(f, "_test.go") {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		t.Fatal("掃不到任何 .go —— 這支測試的錨點失效了，等於沒有閘門")
	}

	checked := 0
	fset := token.NewFileSet()
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("解析 %s 失敗: %v", path, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (sel.Sel.Name != "Orchestrate") {
				return true
			}
			for _, arg := range call.Args {
				lit, ok := arg.(*ast.CompositeLit)
				if !ok {
					continue
				}
				checked++
				if !compositeLitHasKey(lit, "SnapshotFields") {
					t.Errorf("%s:%d 的 %s 呼叫沒有宣告 SnapshotFields —— 漏填等於選了全表比較，"+
						"而狀態切換／媒體替換類端點在全表比較下會把寫入回應沒帶到的每一欄"+
						"記成「被清空」。要全表請明寫 SnapshotFields: nil。",
						path, fset.Position(lit.Pos()).Line, sel.Sel.Name)
				}
			}
			return true
		})
	}
	if checked < 1 {
		t.Errorf("只掃到 %d 個 Orchestrate 呼叫點，少於已知的 1 個 —— AST 錨點可能失效了", checked)
	}
}

func compositeLitHasKey(lit *ast.CompositeLit, key string) bool {
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if ident, ok := kv.Key.(*ast.Ident); ok && ident.Name == key {
			return true
		}
	}
	return false
}
