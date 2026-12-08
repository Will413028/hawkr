package router

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestProxyRoutesDeclareFailureStatusByConsumer(t *testing.T) {
	t.Run("router 套件：路由宣告", func(t *testing.T) {
		expected := map[string]string{
			"routes_invoice.go:CreateProxy:ServiceInvoice": "proxy.FailClientFacing",
		}
		got := scan(t, ".", func(fn string, call *ast.CallExpr, file, enclosing string) (string, string, bool) {
			switch fn {
			case "proxy.CreateProxy":
			default:
				return "", "", false
			}
			if len(call.Args) < 2 {
				t.Errorf("%s: %s 沒有傳失敗模式參數", file, fn)
				return "", "", false
			}
			short := strings.TrimPrefix(fn, "proxy.")
			return file + ":" + short + ":" + exprString(call.Args[0]),
				exprString(call.Args[len(call.Args)-1]), true
		}, nil)
		compare(t, "router 路由", got, expected)
	})

	t.Run("proxy 套件：writeUpstreamFailureEnvelope 的呼叫點", func(t *testing.T) {
		expected := map[string]string{
			"reverse_proxy.go:CreateProxy": "onUpstreamFailure",
		}
		got := scan(t, filepath.Join("..", "proxy"), func(fn string, call *ast.CallExpr, file, enclosing string) (string, string, bool) {
			if fn != "writeUpstreamFailureEnvelope" {
				return "", "", false
			}
			if len(call.Args) < 4 {
				t.Errorf("%s: writeUpstreamFailureEnvelope 參數數量異常（%d）", file, len(call.Args))
				return "", "", false
			}
			return file + ":" + enclosing, exprString(call.Args[2]), true
		}, nil)
		compare(t, "proxy 寫入點", got, expected)
	})
}

func scan(
	t *testing.T,
	dir string,
	pick func(fn string, call *ast.CallExpr, file, enclosing string) (string, string, bool),
	skipFuncs map[string]bool,
) map[string]map[string]int {
	t.Helper()
	got := map[string]map[string]int{}
	fset := token.NewFileSet()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("讀取 %s 失敗：%v", dir, err)
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, perr := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if perr != nil {
			t.Fatalf("解析 %s 失敗：%v", name, perr)
		}
		for _, decl := range f.Decls {
			fd, isFunc := decl.(*ast.FuncDecl)
			if !isFunc {
				continue
			}
			if skipFuncs[fd.Name.Name] {
				continue
			}
			ast.Inspect(fd, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				key, val, take := pick(calleeName(call.Fun), call, name, fd.Name.Name)
				if !take {
					return true
				}
				if got[key] == nil {
					got[key] = map[string]int{}
				}
				got[key][val]++
				return true
			})
		}
	}
	return got
}

func compare(t *testing.T, label string, got map[string]map[string]int, expected map[string]string) {
	t.Helper()
	for key, modes := range got {
		want, listed := expected[key]
		if !listed {
			t.Errorf("[%s] 新增了未登記的項目 %q（模式 %v）——請加進 expected 表，"+
				"並回答「這條的消費者是我們自己的前端還是第三方送信端」", label, key, sortedModes(modes))
			continue
		}
		if len(modes) != 1 || modes[want] == 0 {
			t.Errorf("[%s] %q 的失敗模式 = %v，want 全部都是 %s。"+
				"改動這個值之前先讀 proxy.UpstreamFailureStatus 的說明：判準是消費者是誰，"+
				"不是錯誤的技術性質", label, key, sortedModes(modes), want)
		}
	}
	for key := range expected {
		if _, present := got[key]; !present {
			t.Errorf("[%s] expected 表列了 %q 但原始碼裡找不到——被刪或被改名時請同步這張表", label, key)
		}
	}
}

func calleeName(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		if pkg, ok := v.X.(*ast.Ident); ok {
			return pkg.Name + "." + v.Sel.Name
		}
	}
	return ""
}

func exprString(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		return calleeName(v)
	case *ast.BasicLit:
		return v.Value
	}
	return "<expr>"
}

func sortedModes(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
