package arch

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

const txClosureBoundary = "只檢查傳給 InTx 的函式字面值本體，不追進被呼叫的函式，也不檢查條件賦值留下的舊值"

type TxClosuresResult struct {
	Violations []string

	Closures int

	ByValue int
}

func CheckTxClosures(fset *token.FileSet, files []*ast.File, info *types.Info) TxClosuresResult {
	literals := map[types.Object]*ast.FuncLit{}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch s := n.(type) {
			case *ast.AssignStmt:
				if len(s.Lhs) != len(s.Rhs) {
					return true
				}
				for i, l := range s.Lhs {
					id, ok := l.(*ast.Ident)
					lit, isLit := s.Rhs[i].(*ast.FuncLit)
					if ok && isLit {
						literals[objectOf(info, id)] = lit
					}
				}
			case *ast.ValueSpec:
				if len(s.Names) != len(s.Values) {
					return true
				}
				for i, id := range s.Names {
					if lit, ok := s.Values[i].(*ast.FuncLit); ok {
						literals[objectOf(info, id)] = lit
					}
				}
			}
			return true
		})
	}
	var res TxClosuresResult
	var checked []*ast.FuncLit
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			named, shaped := txRunner(info, call)
			if !named && !shaped {
				return true
			}
			for _, arg := range call.Args {
				lit, ok := ast.Unparen(arg).(*ast.FuncLit)
				if id, isIdent := ast.Unparen(arg).(*ast.Ident); isIdent {
					lit, ok = literals[objectOf(info, id)]
				}
				if !ok || slices.ContainsFunc(checked, func(outer *ast.FuncLit) bool { return within(outer, lit.Pos()) }) {
					continue
				}
				checked = append(checked, lit)
				res.Closures++
				if !named {
					res.ByValue++
				}
				res.Violations = append(res.Violations, checkTxClosure(fset, info, lit)...)
			}
			return true
		})
	}
	return res
}

func objectOf(info *types.Info, id *ast.Ident) types.Object {
	if o := info.Defs[id]; o != nil {
		return o
	}
	return info.Uses[id]
}

func txRunner(info *types.Info, call *ast.CallExpr) (named, shaped bool) {
	var name string
	switch fun := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		name = fun.Name
	case *ast.SelectorExpr:
		name = fun.Sel.Name
	}
	if name == "InReadSnapshot" {
		return false, false
	}
	if name == "InTx" {
		return true, false
	}
	t := info.TypeOf(call.Fun)
	if t == nil {
		return false, false
	}
	sig, ok := t.Underlying().(*types.Signature)
	if !ok || sig.Params().Len() != 2 || !returnsOnlyError(sig) || !isContext(sig.Params().At(0).Type()) {
		return false, false
	}
	inner, ok := sig.Params().At(1).Type().Underlying().(*types.Signature)
	return false, ok && inner.Params().Len() == 1 && isContext(inner.Params().At(0).Type()) && returnsOnlyError(inner)
}

func returnsOnlyError(sig *types.Signature) bool {
	return sig.Results().Len() == 1 && types.Identical(sig.Results().At(0).Type(), types.Universe.Lookup("error").Type())
}

func isContext(t types.Type) bool {
	named, ok := t.(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "context" && named.Obj().Name() == "Context"
}

func within(n ast.Node, pos token.Pos) bool { return n.Pos() <= pos && pos < n.End() }

type outerPath struct {
	object types.Object
	path   string
}

type outerReset struct {
	target outerPath
	end    token.Pos
	block  ast.Node
}

func checkTxClosure(fset *token.FileSet, info *types.Info, lit *ast.FuncLit) []string {
	var out []string
	var resets []outerReset
	var blocks []ast.Node
	var stack []ast.Node
	report := func(pos token.Pos, what string) {
		out = append(out, fmt.Sprintf("%s：InTx 閉包%s：最外層會重跑整個閉包（%s）", fset.Position(pos), what, txClosureBoundary))
	}
	outer := func(e ast.Expr) (outerPath, bool) {
		var parts []string
		for {
			switch x := e.(type) {
			case *ast.ParenExpr:
				e = x.X
			case *ast.StarExpr:
				e = x.X
			case *ast.IndexExpr:
				parts = append(parts, "[]")
				e = x.X
			case *ast.SelectorExpr:
				if s, ok := info.Selections[x]; ok && s.Kind() == types.FieldVal {
					parts = append(parts, x.Sel.Name)
					e = x.X
					continue
				}
				e = x.Sel
			case *ast.Ident:
				v, ok := objectOf(info, x).(*types.Var)
				if !ok || within(lit, v.Pos()) {
					return outerPath{}, false
				}
				slices.Reverse(parts)
				return outerPath{object: v, path: "." + strings.Join(parts, ".")}, true
			default:
				return outerPath{}, false
			}
		}
	}
	name := func(p outerPath) string { return p.object.Name() + strings.TrimSuffix(p.path, ".") }
	update := func(pos token.Pos, target ast.Expr) {
		p, ok := outer(target)
		if !ok {
			return
		}
		for _, r := range resets {
			covers := r.target.object == p.object && strings.HasPrefix(p.path+".", strings.TrimSuffix(r.target.path, ".")+".")
			if covers && r.end <= pos && slices.Contains(blocks, r.block) {
				return
			}
		}
		report(pos, "以舊值更新閉包外的 "+name(p))
	}
	reads := func(e ast.Expr, p outerPath) bool {
		found := false
		ast.Inspect(e, func(n ast.Node) bool {
			x, ok := n.(ast.Expr)
			if !ok || found {
				return !found
			}
			if got, ok := outer(x); ok {
				found = got.object == p.object && (got.path == p.path || strings.HasPrefix(got.path, strings.TrimSuffix(p.path, ".")+"."))
				return false
			}
			return true
		})
		return found
	}
	truncates := func(e ast.Expr, p outerPath) bool {
		slice, ok := ast.Unparen(e).(*ast.SliceExpr)
		if !ok || slice.Low != nil || slice.High == nil {
			return false
		}
		high := info.Types[slice.High].Value
		got, ok := outer(slice.X)
		return ok && got == p && high != nil && high.String() == "0"
	}
	mapWrite := func(target ast.Expr) bool {
		index, ok := ast.Unparen(target).(*ast.IndexExpr)
		if !ok {
			return false
		}
		t := info.TypeOf(index.X)
		if t == nil {
			return false
		}
		_, isMap := t.Underlying().(*types.Map)
		return isMap
	}
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		if n == nil {
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if len(blocks) > 0 && blocks[len(blocks)-1] == top {
				blocks = blocks[:len(blocks)-1]
			}
			return true
		}
		stack = append(stack, n)
		switch s := n.(type) {
		case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause:
			blocks = append(blocks, n)
		case *ast.GoStmt:
			report(s.Pos(), "啟動 goroutine")
		case *ast.IncDecStmt:
			update(s.Pos(), s.X)
		case *ast.CallExpr:
			id, ok := s.Fun.(*ast.Ident)
			if ok && len(s.Args) > 0 {
				if b, ok := info.Uses[id].(*types.Builtin); ok && b.Name() == "delete" {
					update(s.Pos(), s.Args[0])
				}
			}
		case *ast.AssignStmt:
			for i, l := range s.Lhs {
				if s.Tok != token.ASSIGN && s.Tok != token.DEFINE {
					update(s.Pos(), l)
					continue
				}
				if mapWrite(l) {
					update(s.Pos(), ast.Unparen(l).(*ast.IndexExpr).X)
					continue
				}
				p, ok := outer(l)
				if !ok {
					continue
				}
				rhs := s.Rhs[min(i, len(s.Rhs)-1)]
				if !truncates(rhs, p) && reads(rhs, p) {
					update(s.Pos(), l)
					continue
				}
				if _, indexed := ast.Unparen(l).(*ast.IndexExpr); !indexed {
					resets = append(resets, outerReset{target: p, end: s.End(), block: blocks[len(blocks)-1]})
				}
			}
		}
		return true
	})
	return out
}
