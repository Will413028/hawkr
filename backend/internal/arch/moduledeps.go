package arch

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type constructor struct{ module, name string }

func requiredDeps(root string) (map[constructor][]string, error) {
	files, err := filepath.Glob(filepath.Join(root, "internal", "modules", "*", "*.go"))
	if err != nil {
		return nil, err
	}
	out := map[constructor][]string{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		module := filepath.Base(filepath.Dir(file))
		for _, decl := range parsed.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Body != nil {
				if fields := requiredFields(fn.Body); len(fields) > 0 {
					out[constructor{module, fn.Name.Name}] = fields
				}
			}
		}
	}
	return out, nil
}

func requiredFields(body *ast.BlockStmt) []string {
	var fields []string
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 || !isSelector(call.Fun, "required", "Deps") {
			return true
		}
		if lit, ok := call.Args[1].(*ast.CompositeLit); ok {
			for _, elt := range lit.Elts {
				if pair, ok := elt.(*ast.KeyValueExpr); ok {
					if name, ok := quotedText(pair.Key); ok {
						fields = append(fields, name)
					}
				}
			}
		}
		return false
	})
	return fields
}

func isSelector(e ast.Expr, pkg, name string) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != name {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	return ok && x.Name == pkg
}

func quotedText(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}

func isDepsType(e ast.Expr) bool {
	if sel, ok := e.(*ast.SelectorExpr); ok {
		e = sel.Sel
	}
	name, ok := e.(*ast.Ident)
	return ok && (strings.HasSuffix(name.Name, "Deps") || strings.HasSuffix(strings.ToLower(name.Name), "ports"))
}

func depsModule(e ast.Expr, imported map[string]string, local string) string {
	switch t := e.(type) {
	case *ast.Ident:
		if t.Name == "Deps" {
			return local
		}
	case *ast.SelectorExpr:
		if x, ok := t.X.(*ast.Ident); ok && t.Sel.Name == "Deps" {
			return imported[x.Name]
		}
	}
	return ""
}

func setsField(lit *ast.CompositeLit, field string) bool {
	return slices.ContainsFunc(lit.Elts, func(e ast.Expr) bool {
		pair, ok := e.(*ast.KeyValueExpr)
		if !ok {
			return true
		}
		key, ok := pair.Key.(*ast.Ident)
		return ok && key.Name == field
	})
}

var partialDepsFiles = []string{"internal/modules/ordering/ports_test.go"}

var templateAction = regexp.MustCompile(`\{\{[^}]*\}\}`)

func FileMissingDeps(name string, src []byte, required map[constructor][]string) ([]string, error) {
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	imported, local := map[string]string{}, ""
	if dir := path.Dir(filepath.ToSlash(name)); path.Dir(dir) == "internal/modules" {
		local = path.Base(dir)
	}
	for _, spec := range parsed.Imports {
		target, _ := quotedText(spec.Path)
		module, ok := strings.CutPrefix(target, modulesPath)
		if !ok || strings.Contains(module, "/") {
			continue
		}
		switch {
		case spec.Name == nil:
			imported[module] = module
		case spec.Name.Name == ".":
			local = module
		default:
			imported[spec.Name.Name] = module
		}
	}
	var found []string
	checked := map[*ast.CompositeLit]bool{}
	check := func(lit *ast.CompositeLit, target constructor) {
		checked[lit] = true
		for _, field := range required[target] {
			if !setsField(lit, field) {
				found = append(found, fmt.Sprintf("%s:%d %s.%s lacks %s", name, fset.Position(lit.Pos()).Line, target.module, target.name, field))
			}
		}
	}
	ast.Inspect(parsed, func(n ast.Node) bool {
		if lit, ok := n.(*ast.CompositeLit); ok && !checked[lit] {
			if module := depsModule(lit.Type, imported, local); module != "" {
				check(lit, constructor{module, "New"})
			}
			return true
		}
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		var target constructor
		switch fn := call.Fun.(type) {
		case *ast.Ident:
			target = constructor{local, fn.Name}
		case *ast.SelectorExpr:
			if x, ok := fn.X.(*ast.Ident); ok {
				target = constructor{imported[x.Name], fn.Sel.Name}
			}
		}
		for _, arg := range call.Args {
			if lit, ok := arg.(*ast.CompositeLit); ok && isDepsType(lit.Type) {
				check(lit, target)
			}
		}
		return true
	})
	return found, nil
}

func TreeMissingDeps(root string) ([]string, error) {
	required, err := requiredDeps(root)
	if err != nil {
		return nil, err
	}
	var found []string
	for _, dir := range []string{"internal", "cmd"} {
		err = filepath.WalkDir(filepath.Join(root, dir), func(file string, entry fs.DirEntry, err error) error {
			template := strings.HasSuffix(file, ".go.tmpl")
			if err != nil || entry.IsDir() || !strings.HasSuffix(file, ".go") && !template || entry.Name() == "required_test.go" {
				return err
			}
			src, err := os.ReadFile(file) //nolint:gosec // 路徑由 WalkDir 走訪 repo 內的目錄產生
			if err != nil {
				return err
			}
			if template {
				src = templateAction.ReplaceAll(src, []byte("x"))
			}
			rel, err := filepath.Rel(root, file)
			if err != nil || slices.Contains(partialDepsFiles, filepath.ToSlash(rel)) {
				return err
			}
			missing, err := FileMissingDeps(filepath.ToSlash(rel), src, required)
			found = append(found, missing...)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return found, nil
}
