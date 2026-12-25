package arch

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
	"testing"
)

func TestOnlyTheDelegationGlueCallsTheSteps(t *testing.T) {
	sources := listSources(t)
	fset := token.NewFileSet()
	imp := exportImporter(fset, sources)
	pkg, err := imp.Import(delegationModulePath)
	if err != nil {
		t.Fatal(err)
	}
	module := pkg.Scope().Lookup("Module").Type()
	packages, allowed := 0, 0
	for _, p := range sources {
		if p.DepOnly || !strings.HasPrefix(p.ImportPath, ModulePath+"/") {
			continue
		}
		var files []*ast.File
		for _, name := range append(append([]string{}, p.GoFiles...), p.CgoFiles...) {
			f, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, f)
		}
		info, err := checkTypes(fset, imp, p.ImportPath, files, len(p.CgoFiles) > 0)
		if err != nil {
			t.Fatalf("%s 型別檢查失敗：%v", p.ImportPath, err)
		}
		report, err := CheckDelegationStepCallers(fset, info, p.ImportPath, module)
		if err != nil {
			t.Fatal(err)
		}
		packages++
		allowed += report.Allowed
		for _, v := range report.Violations {
			t.Error(v)
		}
	}
	if packages < 100 || allowed < len(DelegationStepMethods) {
		t.Fatalf("只掃到 %d 個套件、%d 個准許的步驟呼叫：檢查範圍不對", packages, allowed)
	}
}

const stepsModuleFixture = `package delegation

type Ticket struct{ issued bool }

type Module struct{}

func (*Module) BeginDelegatedRead(string) (Ticket, error)   { return Ticket{}, nil }
func (*Module) CompleteDelegatedRead(Ticket) error          { return nil }
func (*Module) FailDelegatedRead(Ticket, error) error       { return nil }
func (*Module) BeginDelegatedWrite(string) (Ticket, error)  { return Ticket{}, nil }
func (*Module) CompleteDelegatedWrite(Ticket) error         { return nil }
func (*Module) FailDelegatedWrite(Ticket, error) error      { return nil }
func (*Module) RecordDelegatedFailure(string, error)        {}
func (*Module) RecordDelegatedReplay(string) error          { return nil }
func (*Module) CheckDelegated(string) error                 { return nil }
`

func checkStepsFixture(t *testing.T, callerPath, src string) DelegationStepReport {
	t.Helper()
	imp := fixtureImporter{loaded: map[string]*types.Package{}, std: importer.Default()}
	module := typeCheckFixture(t, imp, delegationModulePath, stepsModuleFixture)
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "handler.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}}
	if _, err := (&types.Config{Importer: imp}).Check(callerPath, fset, []*ast.File{f}, info); err != nil {
		t.Fatal(err)
	}
	report, err := CheckDelegationStepCallers(fset, info, callerPath, module.Scope().Lookup("Module").Type())
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func TestCheckDelegationStepCallersRejectsOtherHandlers(t *testing.T) {
	const head = "package handler\n\nimport \"" + delegationModulePath + "\"\n\nvar _ delegation.Ticket\n\n"
	other := ModulePath + "/internal/httpapi/catalog"
	for name, tc := range map[string]struct {
		src  string
		want int
	}{
		"直接呼叫": {`func f(m *delegation.Module) { _, _ = m.BeginDelegatedRead("x") }`, 1},
		"每一個步驟": {`func f(m *delegation.Module, t delegation.Ticket) {
	_, _ = m.BeginDelegatedRead(""); _ = m.CompleteDelegatedRead(t); _ = m.FailDelegatedRead(t, nil)
	_, _ = m.BeginDelegatedWrite(""); _ = m.CompleteDelegatedWrite(t); _ = m.FailDelegatedWrite(t, nil)
	m.RecordDelegatedFailure("", nil); _ = m.RecordDelegatedReplay("")
}`, 8},
		"宣告同名介面繞過": {`type runner interface{ CompleteDelegatedWrite(delegation.Ticket) error }

func f(r runner) { _ = r.CompleteDelegatedWrite(delegation.Ticket{}) }`, 1},
		"嵌入後提升": {`type wrapper struct{ *delegation.Module }

func f(w wrapper) { _ = w.RecordDelegatedReplay("") }`, 1},
		"當函式值取用": {`func f(m *delegation.Module) func(string) error { return m.RecordDelegatedReplay }`, 1},
		"方法運算式":  {`func f() func(*delegation.Module, string) error { return (*delegation.Module).RecordDelegatedReplay }`, 1},
		"型別參數限制": {`func f[T interface{ RecordDelegatedReplay(string) error }](v T) { _ = v.RecordDelegatedReplay("") }`, 1},
		"同名但簽章不同": {`type other interface{ RecordDelegatedReplay(int) error }

func f(o other) { _ = o.RecordDelegatedReplay(1) }`, 0},
		"不是步驟的方法": {`func f(m *delegation.Module) { _ = m.CheckDelegated("") }`, 0},
	} {
		if got := checkStepsFixture(t, other, head+tc.src); len(got.Violations) != tc.want {
			t.Errorf("%s：違規 %q，預期 %d 筆", name, got.Violations, tc.want)
		}
	}
}

func TestCheckDelegationStepCallersLetsTheGlueCallTheSteps(t *testing.T) {
	src := "package delegation\n\nimport m \"" + delegationModulePath + "\"\n\nfunc f(x *m.Module) { _ = x.RecordDelegatedReplay(\"\") }\n"
	if got := checkStepsFixture(t, delegationGluePath, src); len(got.Violations) != 0 || got.Allowed != 1 {
		t.Fatalf("串接套件：違規 %q、准許 %d", got.Violations, got.Allowed)
	}
}
