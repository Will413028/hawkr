package arch

import (
	"fmt"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

var DelegationStepMethods = []string{
	"BeginDelegatedRead", "CompleteDelegatedRead", "FailDelegatedRead",
	"BeginDelegatedWrite", "CompleteDelegatedWrite", "FailDelegatedWrite",
	"RecordDelegatedFailure", "RecordDelegatedReplay",
}

const (
	delegationModulePath = modulesPath + "delegation"
	delegationGluePath   = ModulePath + "/internal/httpapi/delegation"
)

func mayCallDelegationSteps(path string) bool {
	return path == delegationGluePath || path == delegationModulePath || strings.HasPrefix(path, delegationModulePath+"/")
}

type DelegationStepReport struct {
	Violations []string
	Allowed    int
}

func CheckDelegationStepCallers(fset *token.FileSet, info *types.Info, callerPath string, module types.Type) (DelegationStepReport, error) {
	steps := map[string]types.Type{}
	methods := types.NewMethodSet(types.NewPointer(module))
	for i := range methods.Len() {
		if f := methods.At(i).Obj().(*types.Func); slices.Contains(DelegationStepMethods, f.Name()) {
			steps[f.Name()] = f.Type()
		}
	}
	var report DelegationStepReport
	for _, name := range DelegationStepMethods {
		if steps[name] == nil {
			return report, fmt.Errorf("%s 沒有步驟方法 %s：守門對不到東西", module, name)
		}
	}
	for sel, s := range info.Selections {
		if s.Kind() != types.MethodVal && s.Kind() != types.MethodExpr {
			continue
		}
		f := s.Obj().(*types.Func)
		if step := steps[f.Name()]; step == nil || !types.Identical(f.Type(), step) {
			continue
		}
		if mayCallDelegationSteps(callerPath) {
			report.Allowed++
			continue
		}
		pos := fset.Position(sel.Sel.Pos())
		report.Violations = append(report.Violations, fmt.Sprintf("%s:%d：%s 只有 %s 與 delegation 模組可以呼叫", pos.Filename, pos.Line, f.Name(), delegationGluePath))
	}
	slices.Sort(report.Violations)
	return report, nil
}
