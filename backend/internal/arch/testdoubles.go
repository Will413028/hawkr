package arch

import (
	"fmt"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
)

func isTestDouble(importPath string) bool {
	rest, ok := strings.CutPrefix(importPath, modulesPath)
	if !ok {
		return false
	}
	module, sub, _ := strings.Cut(rest, "/")
	return sub == module+"test"
}

func TestDoubleImportProblems(filename string, src []byte) ([]string, error) {
	if strings.HasSuffix(filename, "_test.go") || strings.HasPrefix(filename, "internal/testkit/") {
		return nil, nil
	}
	f, err := parser.ParseFile(token.NewFileSet(), filename, src, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return nil, err
		}
		if isTestDouble(path) && !strings.HasPrefix(ModulePath+"/"+filename, path+"/") {
			problems = append(problems, fmt.Sprintf("%s：測試替身 %s 只有測試檔與 internal/testkit 可以 import", filename, path))
		}
	}
	return problems, nil
}
