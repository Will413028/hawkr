package arch

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"regexp"
	"slices"
)

type MoneyWrites struct {
	StorePath string
	Receiver  string
	Methods   []string
	Entry     string

	NonFactTables []string
	Exempt        map[string]string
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

	NonFactTables: []string{"accounts", "settle_queue", "closed_stores", "earnings_mismatches"},
	Exempt: exemptBecause(map[string][]string{
		"還沒有入帳事實：建立、重建或換綁付款時寫的，明細沒有可記的列；入帳事實由 RecordPaymentSettlement 寫且走入口": {
			"InsertPayment", "InsertPaymentOrder", "UpdatePaymentOrderTerms", "ResetPayment", "RebindCreatingPayment",
			"EnsureEffectiveAttempt", "LinkEffectiveAttempt", "MarkAttemptCalled", "FailPaymentCreate",
			"AnomalyPayment", "ResolvePaymentLinked", "ResolvePaymentFailed",
		},
		"改綁只在付款列不是 SUCCEEDED 時發生，爭議的有效與否要到有入帳事實才影響金額，寫入帳事實時走入口": {
			"SupersedeEffectiveAttempt", "ReviveAttempt",
		},
		"只改付款或嘗試的狀態與查詢紀錄，扣項檢視與明細不讀；金額由入帳事實決定": {
			"ApplyPaymentIntentSnapshot", "ApplyAttemptSnapshot", "BumpAttemptLookupFailures", "ClearAttemptLookupFailures",
			"MarkAttemptExcessPaid", "MarkSettlementOverdue",
		},
		"只改放行與對平的卡住狀態，不改應得金額；放行的呼叫端自己排對平": {
			"ReleasePaymentOrder", "SetSettleState", "ClearSettleRetry", "MarkSettleErrored",
		},
		"還沒有結果的退款嘗試與查詢紀錄：退款狀態由 SetRefundStatus 改且走入口": {
			"InsertRefundAttempt", "CloseRefundAttempt", "MarkRefundCalled", "TouchPendingRefund",
			"BumpRefundLookupFailures", "ClearRefundLookupFailures", "MarkRefundSettlementOverdue", "ResolveRefundDuplicate",
		},
		"轉帳與收回是依應得算出的結果，明細不抄（ADR E6），對平自己處理後續": {
			"InsertMovement", "InsertAdoptedReversal", "MarkMovementCalled", "SucceedMovement", "SucceedLateMovement",
			"FailMovement", "AnomalyMovement", "BumpMovementLookupFailures", "ClearMovementLookupFailures",
			"ResolveMovementSucceeded", "ResolveMovementFailed", "ApproveMovementRetry",
		},
		"站外撥付是已付出的結果，明細不抄（ADR E6）；只在欠款大於零時可記": {
			"InsertExternalPayout",
		},
	}),
}

func exemptBecause(groups map[string][]string) map[string]string {
	out := map[string]string{}
	for reason, queries := range groups {
		for _, q := range queries {
			out[q] = reason
		}
	}
	return out
}

var (
	queryHead  = regexp.MustCompile(`(?m)^-- name: (\w+)`)
	tableWrite = regexp.MustCompile(`(?i)\b(?:INSERT\s+INTO|UPDATE|DELETE\s+FROM|MERGE\s+INTO|TRUNCATE(?:\s+TABLE)?)\s+(?:ONLY\s+)?payment\.(\w+)`)
)

func CheckMoneyQueries(sources []string, rule MoneyWrites) []string {
	var violations, writers []string
	for _, src := range sources {
		heads := queryHead.FindAllStringSubmatchIndex(src, -1)
		for i, h := range heads {
			end := len(src)
			if i+1 < len(heads) {
				end = heads[i+1][0]
			}
			query := src[h[2]:h[3]]
			writesFact := slices.ContainsFunc(tableWrite.FindAllStringSubmatch(src[h[1]:end], -1), func(m []string) bool {
				return !slices.Contains(rule.NonFactTables, m[1])
			})
			if !writesFact {
				continue
			}
			writers = append(writers, query)
			listed, exempt := slices.Contains(rule.Methods, query), rule.Exempt[query] != ""
			switch {
			case !listed && !exempt:
				violations = append(violations, fmt.Sprintf("%s 寫了金額事實的表，卻沒有列為走入口或豁免（附理由）", query))
			case listed && exempt:
				violations = append(violations, fmt.Sprintf("%s 同時列為走入口與豁免", query))
			}
		}
	}
	for _, q := range slices.Concat(rule.Methods, slices.Sorted(maps.Keys(rule.Exempt))) {
		if !slices.Contains(writers, q) {
			violations = append(violations, fmt.Sprintf("名單裡的 %s 不是寫入金額事實表的查詢", q))
		}
	}
	return violations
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
