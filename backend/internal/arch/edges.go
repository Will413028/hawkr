package arch

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

func moduleOfImport(importPath string) string {
	rest, ok := strings.CutPrefix(importPath, modulesPath)
	if !ok {
		return ""
	}
	module, _, _ := strings.Cut(rest, "/")
	return module
}

func ModuleImports(ctx context.Context, root string) (map[string]map[string]bool, error) {
	listed, err := decodeList(root, exec.CommandContext(ctx, "go", "list", "-json=ImportPath,Imports", "./internal/modules/..."))
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]bool{}
	for _, p := range listed {
		if isTestDouble(p.ImportPath) {
			continue
		}
		for _, imp := range p.Imports {
			addEdge(out, moduleOfImport(p.ImportPath), moduleOfImport(imp))
		}
	}
	return out, nil
}

func addEdge(edges map[string]map[string]bool, from, to string) {
	if from == "" || to == "" || from == to {
		return
	}
	if edges[from] == nil {
		edges[from] = map[string]bool{}
	}
	edges[from][to] = true
}

func PublishedViewRefs(root string, modules []string) (map[string]map[string]bool, error) {
	out := map[string]map[string]bool{}
	for _, m := range modules {
		dir := os.DirFS(filepath.Join(root, "internal", "modules", m))
		err := fs.WalkDir(dir, ".", func(path string, entry fs.DirEntry, err error) error {
			if err == nil && entry.IsDir() && (entry.Name() == "migrations" || entry.Name() == "testdata") {
				return fs.SkipDir
			}
			if err != nil || entry.IsDir() || filepath.Ext(path) != ".sql" {
				return err
			}
			b, err := fs.ReadFile(dir, path)
			if err != nil {
				return err
			}
			sql := " " + strings.NewReplacer("(", " ", "\n", " ", "\t", " ", ",", " ").Replace(StripSQLComments(string(b)))
			for _, owner := range modules {
				if strings.Contains(sql, " "+owner+".pub_") {
					addEdge(out, m, owner)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func CheckUnusedEdges(deps map[string][]string, imports, views map[string]map[string]bool) []string {
	var problems []string
	for _, from := range slices.Sorted(maps.Keys(deps)) {
		for _, to := range deps[from] {
			if !imports[from][to] && !views[from][to] {
				problems = append(problems, fmt.Sprintf("依賴表的 %s → %s 沒有正式程式的 import 或 pub_* 查詢在用，從 internal/arch/modules.go 移除", from, to))
			}
		}
	}
	return problems
}
