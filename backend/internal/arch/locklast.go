package arch

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/platform/lockorder"
	"github.com/Will413028/hawkr/backend/internal/platform/pgtree"
)

var holdModulePlatformImports = []string{"apperr", "db", "ids", "required"}

var rawSQLCalls = []string{"Exec", "Query", "QueryRow", "SendBatch", "CopyFrom"}

func LockLastProblems(module string, deps map[string][]string, files map[string][]byte) ([]string, error) {
	var problems []string
	add := func(format string, args ...any) {
		problems = append(problems, module+"："+fmt.Sprintf(format, args...))
	}
	if len(deps[module]) > 0 {
		add("依賴了 %s", strings.Join(deps[module], "、"))
	}
	own := module + ".holds"
	writes := 0
	for _, path := range slices.Sorted(maps.Keys(files)) {
		slashed := filepath.ToSlash(path)
		switch {
		case strings.Contains(slashed, "/db/queries/") && strings.HasSuffix(slashed, ".sql"), strings.HasSuffix(slashed, "/db/objects.sql"):
			written, locked, err := writtenAndLocked(string(files[path]))
			if err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			for _, table := range written {
				if table != own {
					add("%s 寫 %s", slashed, table)
					continue
				}
				writes++
			}
			for _, table := range locked {
				if table != own {
					add("%s 鎖 %s", slashed, table)
				}
			}
		case strings.HasSuffix(slashed, ".go") && !strings.Contains(slashed, "/internal/store/"):
			f, err := parser.ParseFile(token.NewFileSet(), path, files[path], 0)
			if err != nil {
				return nil, err
			}
			for _, imported := range f.Imports {
				p, err := strconv.Unquote(imported.Path.Value)
				if err != nil {
					return nil, err
				}
				platform, isPlatform := strings.CutPrefix(p, platformPath)
				ownPackage := strings.HasPrefix(p, modulesPath+module+"/")
				switch {
				case isPlatform && !slices.Contains(holdModulePlatformImports, platform),
					!isPlatform && !ownPackage && strings.HasPrefix(p, ModulePath+"/"),
					strings.HasPrefix(p, "github.com/riverqueue/"):
					add("%s import %s，可能寫別人的資料", slashed, p)
				}
			}
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && slices.Contains(rawSQLCalls, sel.Sel.Name) {
					add("%s 直接呼叫 %s，SQL 只能放在 db/queries", slashed, sel.Sel.Name)
				}
				return true
			})
		}
	}
	if writes == 0 {
		add("沒有寫自己的 hold 列")
	}
	return problems, nil
}

func writtenAndLocked(sql string) (written, locked []string, err error) {
	tree, err := pgtree.Parse(sql)
	if err != nil {
		return nil, nil, err
	}
	pgtree.Walk(tree, func(node map[string]any) {
		for _, kind := range []string{"InsertStmt", "UpdateStmt", "DeleteStmt", "MergeStmt"} {
			if statement, ok := node[kind].(map[string]any); ok {
				relation, _ := statement["relation"].(map[string]any)
				schema, _ := relation["schemaname"].(string)
				table, _ := relation["relname"].(string)
				written = append(written, schema+"."+table)
			}
		}
		if _, ok := node["TruncateStmt"]; ok {
			written = append(written, "TRUNCATE")
		}
	})
	locks, err := lockorder.Classify(sql)
	if err != nil {
		return nil, nil, err
	}
	for _, l := range locks {
		if l.IsHoldRegistry() {
			continue
		}
		locked = append(locked, l.Schema+"."+l.Table)
	}
	return written, locked, nil
}
