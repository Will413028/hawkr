package arch

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var eventName = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)

var loggerReceiver = regexp.MustCompile(`(^|\.)(lg|[A-Za-z]*(?i:log|logger))(\(\))?$`)

var logMessageIndex = map[string]int{
	"Debug": 0, "Info": 0, "Warn": 0, "Error": 0,
	"DebugContext": 1, "InfoContext": 1, "WarnContext": 1, "ErrorContext": 1,
	"Log": 2, "LogAttrs": 2,
}

var consoleOutputFiles = []string{"cmd/", "internal/app/app.go", "internal/modules/social/perf/", "internal/platform/testdb/"}

func FileLogViolations(path string, src []byte) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		return nil, err
	}
	console := slices.ContainsFunc(consoleOutputFiles, func(p string) bool { return strings.HasPrefix(path, p) })
	var found []string
	report := func(n ast.Node, what string) {
		found = append(found, fmt.Sprintf("%s: %s", fset.Position(n.Pos()), what))
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			if id, ok := x.Fun.(*ast.Ident); ok && !console && (id.Name == "print" || id.Name == "println") {
				report(x, id.Name+" writes outside the logger")
			}
			sel, ok := x.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			index, isLog := logMessageIndex[sel.Sel.Name]
			if !isLog || index >= len(x.Args) || !loggerReceiver.MatchString(types.ExprString(sel.X)) {
				return true
			}
			if lit, ok := x.Args[index].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if msg, err := strconv.Unquote(lit.Value); err == nil && !eventName.MatchString(msg) {
					report(x, fmt.Sprintf("log message %q is not a <domain>.<event> name", msg))
				}
			}
		case *ast.SelectorExpr:
			name := types.ExprString(x)
			if name == "slog.Default" {
				report(x, "slog.Default replaces an injected logger")
			}
			if name == "slog.SetDefault" && path != "internal/app/app.go" {
				report(x, "only the process entry sets the default logger")
			}
			if console {
				return true
			}
			if name == "os.Stderr" || name == "os.Stdout" || strings.HasPrefix(name, "fmt.Print") {
				report(x, name+" writes outside the logger")
			}
		}
		return true
	})
	return found, nil
}

func TreeLogViolations(root string) ([]string, error) {
	var found []string
	for _, dir := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" || d.Name() == "templates" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			src, err := os.ReadFile(path) //nolint:gosec
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			more, err := FileLogViolations(filepath.ToSlash(rel), src)
			found = append(found, more...)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return found, nil
}
