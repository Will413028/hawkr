package arch

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"unicode"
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

func namesKind(name string, kinds, known []string) (string, bool) {
	lower := strings.ToLower(name)
	best := ""
	for _, kind := range kinds {
		k := strings.ToLower(kind)
		if (endsWithWord(name, lower, k) || endsWithWord(name, lower, k+"s")) && len(kind) > len(best) {
			best = kind
		}
	}
	if best == "" || longerKind(name, best, known) != "" {
		return "", false
	}
	return best, true
}

func endsWithWord(name, lower, suffix string) bool {
	at := len(name) - len(suffix)
	return strings.HasSuffix(lower, suffix) && (at == 0 || unicode.IsUpper(rune(name[at])))
}

func longerKind(name, kind string, known []string) string {
	lower := strings.ToLower(name)
	best := ""
	for _, other := range known {
		if len(other) <= max(len(kind), len(best)) || !strings.HasSuffix(other, kind) {
			continue
		}
		k := strings.ToLower(other)
		for _, suffix := range []string{k, k + "s"} {
			if endsWithWord(name, lower, suffix) {
				best = other
			}
		}
	}
	return best
}

func lookupKey(name string, kinds, known []string) bool {
	kind, ok := namesKind(name, kinds, known)
	if !ok {
		return false
	}
	lower := strings.ToLower(name)
	k := strings.ToLower(kind)
	return strings.HasSuffix(strings.TrimSuffix(strings.TrimSuffix(lower, "s"), k), "by")
}

func idsTypes(expr ast.Expr, idsName string) []string {
	var out []string
	ast.Inspect(expr, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok {
			if x, ok := s.X.(*ast.Ident); ok && idsName != "" && x.Name == idsName {
				out = append(out, s.Sel.Name)
			}
		}
		_, fn := n.(*ast.FuncType)
		return !fn
	})
	return out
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

func CheckTypedIDs(file string, src []byte, kinds, known []string) ([]TypedIDViolation, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("arch：%w", err)
	}
	var out []TypedIDViolation
	add := func(at ast.Node, name, detail string) {
		out = append(out, TypedIDViolation{File: file, Line: fset.Position(at.Pos()).Line, Name: name, Detail: detail})
	}
	idsName := ""
	declared := func(name *ast.Ident, typ ast.Expr) {
		if typ == nil {
			return
		}
		if kind, ok := namesKind(name.Name, kinds, known); ok && mentionsUUID(typ) {
			add(name, name.Name, "宣告成 uuid.UUID，要用 ids."+kind)
		}
		for _, used := range idsTypes(typ, idsName) {
			if other := longerKind(name.Name, used, known); other != "" {
				add(name, name.Name, "是 "+other+"，不能宣告成 ids."+used)
			}
		}
	}
	function := func(name *ast.Ident, typ *ast.FuncType) {
		if typ.Results == nil || lookupKey(name.Name, kinds, known) {
			return
		}
		for _, result := range typ.Results.List {
			declared(name, result.Type)
		}
	}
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
