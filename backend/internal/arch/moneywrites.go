package arch

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

type MoneyWrites struct {
	StorePath string
	Receiver  string
	Methods   []string
	Entry     string
}

type MoneyWritesResult struct {
	Violations []string
	Writes     int
}

var PaymentMoneyWrites = MoneyWrites{
	StorePath: ModulePath + "/internal/modules/payment/internal/store",
	Receiver:  "Queries",
	Methods: []string{
		"RecordPaymentSettlement", "SetPaymentOrderSettlement", "RecordRefundSettlement",
		"InsertRefund", "SetRefundStatus", "SetRefundAttemptResult",
		"InsertRefundClosure", "VoidRefundClosure", "InsertRefundDuplicate", "DeleteOpenRefundDuplicate",
		"UpsertDispute", "PutDisputeOrder", "DeleteDisputeOrders", "SetDisputeAllocation", "SetDisputeAbsorbed",
		"InsertEarningsEntry",
	},
	Entry: "moneyChanged",
}

type moneyNode struct {
	writes  []token.Pos
	names   []string
	entry   bool
	callers []*moneyNode
}

func (r MoneyWrites) restricted(obj types.Object) bool {
	fn, ok := obj.(*types.Func)
	if !ok || !slices.Contains(r.Methods, fn.Name()) || fn.Pkg() == nil || fn.Pkg().Path() != r.StorePath {
		return false
	}
	recv := fn.Signature().Recv()
	if recv == nil {
		return false
	}
	t := recv.Type()
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := t.(*types.Named)
	return ok && named.Obj().Name() == r.Receiver
}

func CheckMoneyWrites(fset *token.FileSet, files []*ast.File, info *types.Info, rule MoneyWrites) MoneyWritesResult {
	declared := map[types.Object]*moneyNode{}
	for _, f := range files {
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok {
				node := &moneyNode{}
				if fn.Name.Name == rule.Entry {
					node.entry = true
				}
				declared[info.Defs[fn.Name]] = node
			}
		}
	}
	var nodes []*moneyNode
	var walk func(n ast.Node, node *moneyNode)
	walk = func(root ast.Node, node *moneyNode) {
		ast.Inspect(root, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				callee := declared[calleeObject(info, x.Fun)]
				if callee == nil {
					return true
				}
				walk(x.Fun, node)
				for _, arg := range x.Args {
					lit, ok := arg.(*ast.FuncLit)
					if !ok {
						walk(arg, node)
						continue
					}
					inner := &moneyNode{callers: []*moneyNode{callee}}
					nodes = append(nodes, inner)
					walk(lit.Body, inner)
				}
				return false
			case *ast.Ident:
				obj := info.Uses[x]
				if rule.restricted(obj) {
					node.writes = append(node.writes, x.Pos())
					node.names = append(node.names, x.Name)
					return true
				}
				if target := declared[originOf(obj)]; target != nil {
					if target.entry {
						node.entry = true
					}
					target.callers = append(target.callers, node)
				}
			}
			return true
		})
	}
	var res MoneyWritesResult
	for _, f := range files {
		for _, d := range f.Decls {
			node := &moneyNode{}
			if fn, ok := d.(*ast.FuncDecl); ok {
				node = declared[info.Defs[fn.Name]]
				nodes = append(nodes, node)
				if fn.Body != nil {
					walk(fn.Body, node)
				}
				continue
			}
			nodes = append(nodes, node)
			walk(d, node)
		}
	}
	memo := map[*moneyNode]bool{}
	var covered func(n *moneyNode) bool
	covered = func(n *moneyNode) bool {
		if v, ok := memo[n]; ok {
			return v
		}
		memo[n] = false
		ok := n.entry
		if !ok && len(n.callers) > 0 {
			ok = !slices.ContainsFunc(n.callers, func(c *moneyNode) bool { return !covered(c) })
		}
		memo[n] = ok
		return ok
	}
	for _, n := range nodes {
		res.Writes += len(n.writes)
		if len(n.writes) == 0 || covered(n) {
			continue
		}
		for i, pos := range n.writes {
			res.Violations = append(res.Violations, fmt.Sprintf("%s：%s 改了金額事實，這個函式與它的呼叫者沒有都走 %s", fset.Position(pos), n.names[i], rule.Entry))
		}
	}
	return res
}

func calleeObject(info *types.Info, fun ast.Expr) types.Object {
	switch x := ast.Unparen(fun).(type) {
	case *ast.Ident:
		return originOf(info.Uses[x])
	case *ast.SelectorExpr:
		return originOf(info.Uses[x.Sel])
	}
	return nil
}

func originOf(obj types.Object) types.Object {
	if fn, ok := obj.(*types.Func); ok {
		return fn.Origin()
	}
	return obj
}
