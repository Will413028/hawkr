package arch

import (
	"slices"
	"sort"
	"strings"
)

type RestrictedImports struct {
	Paths []string

	AllowedPackages []string

	Why string
}

var LLMClientImports = RestrictedImports{
	Paths: []string{
		"google.golang.org/adk/v2/model/",
		"github.com/openai/openai-go/v3",
	},
	AllowedPackages: []string{ModulePath + "/internal/platform/llm"},
	Why:             "LLM client 只能由 internal/platform/llm 建構（A9-D10、AD5）",
}

func underPath(importPath, root string) bool {
	if strings.HasSuffix(root, "/") {
		return strings.HasPrefix(importPath, root)
	}
	return importPath == root || strings.HasPrefix(importPath, root+"/")
}

func CheckRestrictedImports(pkgs []Package, rule RestrictedImports) (violations []Violation, allowed int) {
	for _, p := range pkgs {
		ok := slices.ContainsFunc(rule.AllowedPackages, func(a string) bool { return underPath(p.ImportPath, a) })
		for _, imp := range p.Imports {
			if !slices.ContainsFunc(rule.Paths, func(r string) bool { return underPath(imp, r) }) {
				continue
			}
			if ok {
				allowed++
				continue
			}
			violations = append(violations, Violation{Package: p.ImportPath, Import: imp, Rule: rule.Why})
		}
	}
	sort.Slice(violations, func(i, j int) bool { return violations[i].String() < violations[j].String() })
	return violations, allowed
}
