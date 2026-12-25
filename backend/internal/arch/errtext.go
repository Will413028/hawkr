package arch

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
	"unicode"
)

type ErrTextPackage struct {
	Path      string
	Files     []*ast.File
	Info      *types.Info
	Generated map[*ast.File]bool
}

type ErrTextResult struct {
	Entries    int
	Violations []string
}

func AnalyzeErrText(fset *token.FileSet, root string, pkgs []*ErrTextPackage) ErrTextResult {
	res := ErrTextResult{}
	for _, p := range pkgs {
		if strings.HasSuffix(p.Path, "internal/platform/apperr") || strings.HasSuffix(p.Path, "internal/platform/uitext") {
			continue
		}
		for _, f := range p.Files {
			if p.Generated[f] {
				continue
			}
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				callee := errTextCallee(p, call)
				if errTextEntry(callee) {
					res.Entries++
				}
				if !errTextDeveloperEntry(callee) {
					return true
				}
				if found := errTextUserSentence(p, call.Args); found != nil {
					pos := fset.Position(call.Pos())
					rel, err := filepath.Rel(root, pos.Filename)
					if err != nil {
						rel = pos.Filename
					}
					res.Violations = append(res.Violations, fmt.Sprintf("%s:%d %s：開發者入口收到使用者句或漢字 %s", filepath.ToSlash(rel), pos.Line, types.ExprString(call.Fun), types.ExprString(found)))
				}
				return true
			})
		}
	}
	return res
}

func errTextCallee(p *ErrTextPackage, call *ast.CallExpr) *types.Func {
	var id *ast.Ident
	switch v := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		id = v
	case *ast.SelectorExpr:
		id = v.Sel
	default:
		return nil
	}
	f, _ := p.Info.Uses[id].(*types.Func)
	return f
}

func errTextEntry(f *types.Func) bool {
	return f != nil && f.Pkg() != nil && strings.HasSuffix(f.Pkg().Path(), "internal/platform/apperr") &&
		(f.Name() == "ForUser" || f.Name() == "DeveloperOnly")
}

func errTextDeveloperEntry(f *types.Func) bool {
	if f == nil || f.Pkg() == nil || f.Signature().Recv() != nil {
		return false
	}
	pkg, name := f.Pkg().Path(), f.Name()
	switch {
	case strings.HasSuffix(pkg, "internal/platform/apperr"):
		return name == "DeveloperOnly" || name == "DeveloperViolation"
	case strings.HasSuffix(pkg, "internal/httpapi/rpc"):
		return name == "DeveloperError" || name == "DeveloperFieldError"
	}
	return pkg == "connectrpc.com/connect" && name == "NewError"
}

func errTextUserSentence(p *ErrTextPackage, args []ast.Expr) ast.Expr {
	var found ast.Expr
	for _, arg := range args {
		ast.Inspect(arg, func(n ast.Node) bool {
			e, ok := n.(ast.Expr)
			if !ok || found != nil {
				return found == nil
			}
			if v := p.Info.Types[e].Value; v != nil && v.Kind() == constant.String && strings.ContainsFunc(constant.StringVal(v), func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
				found = e
				return false
			}
			if call, ok := e.(*ast.CallExpr); ok && errTextReadsSentence(errTextCallee(p, call)) {
				found = e
				return false
			}
			return true
		})
	}
	return found
}

func errTextReadsSentence(f *types.Func) bool {
	if f == nil || f.Signature().Recv() == nil {
		return false
	}
	t := f.Signature().Recv().Type()
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	n, ok := types.Unalias(t).(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return false
	}
	pkg, name := n.Obj().Pkg().Path(), n.Obj().Name()+"."+f.Name()
	switch {
	case strings.HasSuffix(pkg, "internal/platform/uitext"):
		return name == "Message.String"
	case strings.HasSuffix(pkg, "internal/platform/apperr"):
		return name == "Error.DeveloperMessage" || name == "FieldViolation.DeveloperMessage"
	}
	return false
}

func generatedFile(src []byte) bool {
	head := string(src)
	if len(head) > 600 {
		head = head[:600]
	}
	return strings.Contains(head, "Code generated") && strings.Contains(head, "DO NOT EDIT")
}
