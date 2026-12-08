//go:build !integration

package mq

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func TestHandlerLeaseOnlyHasToCoverWorkBeforeMarkProcessed(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "order_paid_consumer.go", nil, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	body := methodBody(f, "OrderPaidConsumer", "Handle")
	if body == nil {
		t.Fatal("找不到 OrderPaidConsumer.Handle —— 本測試的錨已經漂掉，先修錨不要刪測試")
	}

	markAt, reclaimAt := -1, -1
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch sel.Sel.Name {
		case "markInboxProcessed":
			if markAt < 0 {
				markAt = int(sel.Pos())
			}
		case "reclaimDeferred":
			if reclaimAt < 0 {
				reclaimAt = int(sel.Pos())
			}
		}
		return true
	})

	if markAt < 0 || reclaimAt < 0 {
		t.Fatalf("Handle 內找不到 markInboxProcessed(%d) 或 reclaimDeferred(%d) 的呼叫 —— "+
			"本測試已失去鑑別力，不要因為它是綠的就相信它", markAt, reclaimAt)
	}
	if markAt > reclaimAt {
		t.Fatalf("Handle 先 reclaimDeferred 才 markInboxProcessed：那段 O(N) 的反向認領"+
			"（ListDeferredByAggregateRef 無 LIMIT）會發生在該列**仍在兜底候選集合內**的時候，"+
			"handlerLease=%v 的下界推導（只涵蓋 ~6.6s 的 prepareFromPayload）當場失效", handlerLease)
	}
}

func methodBody(f *ast.File, recv, name string) *ast.BlockStmt {
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != name || fn.Recv == nil || len(fn.Recv.List) != 1 {
			continue
		}
		star, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		if id, ok := star.X.(*ast.Ident); ok && id.Name == recv {
			return fn.Body
		}
	}
	return nil
}
