package arch

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

func CheckApperrLiterals(filename string, src []byte) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return nil, err
	}
	reasoned := map[*ast.CallExpr]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "WithReason" {
				if recv, ok := sel.X.(*ast.CallExpr); ok {
					reasoned[recv] = true
				}
				if len(call.Args) == 2 {
					if inner, ok := call.Args[0].(*ast.CallExpr); ok {
						reasoned[inner] = true
					}
				}
			}
		}
		return true
	})
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || reasoned[call] {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if pkg, ok := sel.X.(*ast.Ident); !ok || pkg.Name != "apperr" || sel.Sel.Name == "IndexedField" || sel.Sel.Name == "VersionConflict" {
			return true
		}
		for _, arg := range call.Args {
			ast.Inspect(arg, func(m ast.Node) bool {
				switch v := m.(type) {
				case *ast.CompositeLit:
					return false
				case *ast.CallExpr:

					if inner, ok := v.Fun.(*ast.SelectorExpr); ok {
						if pkg, ok := inner.X.(*ast.Ident); ok && pkg.Name == "apperr" {
							return false
						}
					}
				case *ast.BasicLit:
					if v.Kind == token.STRING && v.Value != `"%s"` {
						out = append(out, fmt.Sprintf("%s：apperr.%s 的參數有字串字面值 %s（句子要來自 internal/text 的目錄）", fset.Position(v.Pos()), sel.Sel.Name, v.Value))
					}
				}
				return true
			})
		}
		return true
	})
	return out, nil
}

func generatedFile(src []byte) bool {
	head := string(src)
	if len(head) > 600 {
		head = head[:600]
	}
	return strings.Contains(head, "Code generated") && strings.Contains(head, "DO NOT EDIT")
}
