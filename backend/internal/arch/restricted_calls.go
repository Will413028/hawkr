package arch

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"slices"
	"strings"
)

type RestrictedCalls struct {
	Names []string

	AllowedDirs []string

	Why string
}

var SuspensionEntries = RestrictedCalls{
	Names:       []string{"SuspendAccount", "RescheduleSuspension", "UnsuspendAccount"},
	AllowedDirs: []string{"internal/modules/moderation", "internal/modules/identity"},
	Why:         "停權與解除只能經 moderation（有店不能停權在那裡檢查）",
}

var BuyerRestrictionEntries = RestrictedCalls{
	Names:       []string{"RestrictBuyer", "RescheduleRestriction", "LiftRestriction"},
	AllowedDirs: []string{"internal/modules/moderation", "internal/modules/buyer"},
	Why:         "限制與解除買家身分只能經 moderation",
}

type RestrictedCallsResult struct {
	Violations []string

	Allowed int
}

func CheckRestrictedCalls(filename string, src []byte, rule RestrictedCalls) (RestrictedCallsResult, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return RestrictedCallsResult{}, err
	}
	allowed := false
	for _, dir := range rule.AllowedDirs {
		if strings.HasPrefix(filename, dir+"/") {
			allowed = true
		}
	}
	var res RestrictedCallsResult
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		for _, name := range rule.Names {
			if sel.Sel.Name != name {
				continue
			}
			if allowed {
				res.Allowed++
			} else {
				res.Violations = append(res.Violations, fmt.Sprintf("%s：不得使用 %s：%s", fset.Position(sel.Sel.Pos()), name, rule.Why))
			}
		}
		return true
	})
	return res, nil
}

type RestrictedPackageCalls struct {
	ImportPath string

	Names []string

	AllowedDirs []string

	Why string
}

var LLMClientCalls = RestrictedPackageCalls{
	ImportPath:  "google.golang.org/genai",
	Names:       []string{"NewClient"},
	AllowedDirs: []string{"internal/platform/llm"},
	Why:         "LLM client 只能由 internal/platform/llm 建構（A9-D10、AD5）",
}

func CheckRestrictedPackageCalls(filename string, src []byte, rule RestrictedPackageCalls) (RestrictedCallsResult, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return RestrictedCallsResult{}, err
	}
	allowed := false
	for _, dir := range rule.AllowedDirs {
		if strings.HasPrefix(filename, dir+"/") {
			allowed = true
		}
	}
	names := map[string]bool{}
	dot := false
	for _, imp := range f.Imports {
		if strings.Trim(imp.Path.Value, "\"`") != rule.ImportPath {
			continue
		}
		switch {
		case imp.Name == nil:
			names[path.Base(rule.ImportPath)] = true
		case imp.Name.Name == ".":
			dot = true
		case imp.Name.Name != "_":
			names[imp.Name.Name] = true
		}
	}
	var res RestrictedCallsResult
	hit := func(pos token.Pos, name string) {
		if allowed {
			res.Allowed++
			return
		}
		res.Violations = append(res.Violations, fmt.Sprintf("%s：不得使用 %s.%s：%s", fset.Position(pos), path.Base(rule.ImportPath), name, rule.Why))
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			id, ok := x.X.(*ast.Ident)
			if ok && names[id.Name] && slices.Contains(rule.Names, x.Sel.Name) {
				hit(x.Sel.Pos(), x.Sel.Name)
			}
		case *ast.CallExpr:
			if id, ok := x.Fun.(*ast.Ident); ok && dot && slices.Contains(rule.Names, id.Name) {
				hit(id.Pos(), id.Name)
			}
		}
		return true
	})
	return res, nil
}
