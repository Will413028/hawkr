package arch

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
)

type TypedIDViolation struct {
	File   string
	Line   int
	Name   string
	Detail string
}

func (v TypedIDViolation) String() string {
	return fmt.Sprintf("%s:%d %s %s", v.File, v.Line, v.Name, v.Detail)
}

const idsPackage = ModulePath + "/internal/platform/ids"

func namesKind(name string, kinds []string) (string, bool) {
	lower := strings.ToLower(name)
	for _, kind := range kinds {
		k := strings.ToLower(kind)
		if strings.HasSuffix(lower, k) || strings.HasSuffix(lower, k+"s") {
			return kind, true
		}
	}
	return "", false
}

func lookupKey(name string, kinds []string) bool {
	kind, ok := namesKind(name, kinds)
	if !ok {
		return false
	}
	lower := strings.ToLower(name)
	k := strings.ToLower(kind)
	return strings.HasSuffix(strings.TrimSuffix(strings.TrimSuffix(lower, "s"), k), "by")
}

func mentionsUUID(expr ast.Expr) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok {
			if x, ok := s.X.(*ast.Ident); ok && x.Name == "uuid" && s.Sel.Name == "UUID" {
				found = true
			}
		}
		_, fn := n.(*ast.FuncType)
		return !found && !fn
	})
	return found
}

func allocatedType(expr ast.Expr) ast.Expr {
	switch e := expr.(type) {
	case *ast.CompositeLit:
		return e.Type
	case *ast.CallExpr:
		if f, ok := e.Fun.(*ast.Ident); ok && (f.Name == "make" || f.Name == "new") && len(e.Args) > 0 {
			return e.Args[0]
		}
	}
	return nil
}

func convertsUUIDs(file string, f *ast.File) bool {
	if strings.HasPrefix(file, "internal/platform/ids/") || strings.HasPrefix(file, "internal/httpapi/rpc/") ||
		strings.HasPrefix(file, "internal/testkit/") || strings.HasSuffix(file, "_test.go") {
		return true
	}
	return slices.ContainsFunc(f.Imports, func(i *ast.ImportSpec) bool {
		path, err := strconv.Unquote(i.Path.Value)
		return err == nil && strings.HasPrefix(path, ModulePath+"/internal/") && strings.HasSuffix(path, "/internal/store")
	})
}

func CheckTypedIDs(file string, src []byte, kinds []string) ([]TypedIDViolation, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("arch：%w", err)
	}
	var out []TypedIDViolation
	add := func(at ast.Node, name, detail string) {
		out = append(out, TypedIDViolation{File: file, Line: fset.Position(at.Pos()).Line, Name: name, Detail: detail})
	}
	declared := func(name *ast.Ident, typ ast.Expr) {
		if kind, ok := namesKind(name.Name, kinds); ok && typ != nil && mentionsUUID(typ) {
			add(name, name.Name, "宣告成 uuid.UUID，要用 ids."+kind)
		}
	}
	function := func(name *ast.Ident, typ *ast.FuncType) {
		if typ.Results == nil || lookupKey(name.Name, kinds) {
			return
		}
		for _, result := range typ.Results.List {
			declared(name, result.Type)
		}
	}
	idsName := ""
	for _, i := range f.Imports {
		if path, err := strconv.Unquote(i.Path.Value); err == nil && path == idsPackage {
			idsName = "ids"
			if i.Name != nil {
				idsName = i.Name.Name
			}
		}
	}
	allowed := convertsUUIDs(file, f)
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Field:
			for _, name := range x.Names {
				declared(name, x.Type)
				if method, ok := x.Type.(*ast.FuncType); ok {
					function(name, method)
				}
			}
		case *ast.FuncDecl:
			function(x.Name, x.Type)
		case *ast.ValueSpec:
			for _, name := range x.Names {
				declared(name, x.Type)
			}
		case *ast.AssignStmt:
			if x.Tok == token.DEFINE && len(x.Lhs) == len(x.Rhs) {
				for i, lhs := range x.Lhs {
					if name, ok := lhs.(*ast.Ident); ok {
						declared(name, allocatedType(x.Rhs[i]))
					}
				}
			}
		case *ast.SelectorExpr:
			if pkg, ok := x.X.(*ast.Ident); ok && !allowed && idsName != "" && pkg.Name == idsName && strings.HasPrefix(x.Sel.Name, "From") {
				add(x, "ids."+x.Sel.Name, "從 uuid.UUID 轉型別只能在 store 邊界、httpapi/rpc 與 ids")
			}
		}
		return true
	})
	return out, nil
}
