package app

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"testing"
)

func calledInOrder(t *testing.T, function string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "module_events.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != function {
			continue
		}
		var out []string
		for _, stmt := range fn.Body.List {
			if expr, ok := stmt.(*ast.ExprStmt); ok {
				if call, ok := expr.X.(*ast.CallExpr); ok {
					if name, ok := call.Fun.(*ast.Ident); ok {
						out = append(out, name.Name)
					}
				}
			}
		}
		return out
	}
	t.Fatalf("module_events.go 沒有 %s", function)
	return nil
}

func TestSanctionSubscribersRunAfterDelegationAndTheContentModules(t *testing.T) {
	calls := calledInOrder(t, "subscribeModuleEvents")
	sanctions := slices.Index(calls, "subscribeSanctions")
	if sanctions < 0 {
		t.Fatalf("沒有接上處分的訂閱：%v", calls)
	}
	for _, earlier := range []string{"subscribeReview", "subscribeIM", "subscribeSocial", "subscribeDelegation", "subscribeModeration"} {
		if i := slices.Index(calls, earlier); i < 0 || i > sanctions {
			t.Errorf("%s 要排在處分的訂閱之前：%v", earlier, calls)
		}
	}
	app := calledInOrder(t, "subscribeAppEvents")
	if len(app) == 0 || app[len(app)-1] != "subscribeModuleEvents" {
		t.Errorf("內容模組的開店、關店訂閱要先接上，處分的才在後面：%v", app)
	}
}
