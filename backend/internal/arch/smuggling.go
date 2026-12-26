package arch

import (
	"fmt"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
)

var AppForbiddenImports = []string{"reflect", "unsafe"}

var AppForbiddenCalls = RestrictedPackageCalls{
	ImportPath: "context",
	Names:      []string{"WithValue"},
	Why:        "組裝處不得用 context 夾帶依賴",
}

func AssemblyFileProblems(filename string, src []byte) ([]string, error) {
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
		if slices.Contains(AppForbiddenImports, path) {
			problems = append(problems, fmt.Sprintf("%s：組裝處不得 import %s", filename, path))
		}
	}
	calls, err := CheckRestrictedPackageCalls(filename, src, AppForbiddenCalls)
	if err != nil {
		return nil, err
	}
	return append(problems, calls.Violations...), nil
}
