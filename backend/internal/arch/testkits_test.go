package arch

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var testKitTable = map[string][]string{"m": {"a", "b"}, "a": {"c"}, "b": {}, "c": {}, "x": {}}

func requireTestKitProblem(t *testing.T, problems []string, want string) {
	t.Helper()
	if len(problems) != 1 || !strings.Contains(problems[0], want) {
		t.Fatalf("要剛好一個含「%s」的問題，得到 %q", want, problems)
	}
}

func TestTestKitMustBeDeclared(t *testing.T) {
	t.Parallel()
	requireTestKitProblem(t, CheckTestKits(nil, map[string]TestKitUsage{"k": {}}, testKitTable), "沒有在 TestKits 宣告")
}

func TestTestKitDeclarationMustExist(t *testing.T) {
	t.Parallel()
	requireTestKitProblem(t, CheckTestKits(map[string]TestKit{"k": {}}, nil, testKitTable), "不存在的套件")
}

func checkOneTestKit(kit TestKit, usage TestKitUsage) []string {
	return CheckTestKits(map[string]TestKit{"k": kit}, map[string]TestKitUsage{"k": usage}, testKitTable)
}

func TestTestKitDeclaresOneKind(t *testing.T) {
	t.Parallel()
	requireTestKitProblem(t, checkOneTestKit(TestKit{Builds: "a", Serves: "m"}, TestKitUsage{}), "只能宣告一個")
}

func TestBuildingTestKitStopsAtDirectDependencies(t *testing.T) {
	t.Parallel()
	ok := TestKitUsage{Imports: []string{"a", "b", "m"}, Exposed: []string{"a", "m"}}
	if problems := checkOneTestKit(TestKit{Builds: "m", Modules: ok.Imports}, ok); len(problems) != 0 {
		t.Fatal(problems)
	}
	requireTestKitProblem(t, checkOneTestKit(TestKit{Builds: "m", Modules: []string{"c"}}, TestKitUsage{Imports: []string{"c"}}), "超出可 import 的範圍")
	requireTestKitProblem(t, checkOneTestKit(TestKit{Builds: "m"}, TestKitUsage{Exposed: []string{"c"}}), "讓測試拿到 c")
}

func TestServingTestKitStaysInTheClosureWithoutTheServedModule(t *testing.T) {
	t.Parallel()
	ok := TestKitUsage{Imports: []string{"a", "c"}, Exposed: []string{"a"}}
	if problems := checkOneTestKit(TestKit{Serves: "m", Modules: ok.Imports}, ok); len(problems) != 0 {
		t.Fatal(problems)
	}
	requireTestKitProblem(t, checkOneTestKit(TestKit{Serves: "m", Modules: []string{"x"}}, TestKitUsage{Imports: []string{"x"}}), "超出可 import 的範圍")
	requireTestKitProblem(t, checkOneTestKit(TestKit{Serves: "m", Modules: []string{"m"}}, TestKitUsage{Imports: []string{"m"}}), "超出可 import 的範圍")
}

func TestServingTestKitExposesOnlyDirectDependencies(t *testing.T) {
	t.Parallel()
	requireTestKitProblem(t, checkOneTestKit(TestKit{Serves: "m"}, TestKitUsage{Exposed: []string{"c"}}), "讓測試拿到 c")
}

func TestTestKitWithoutModulesImportsNone(t *testing.T) {
	t.Parallel()
	requireTestKitProblem(t, checkOneTestKit(TestKit{Modules: []string{"a"}}, TestKitUsage{Imports: []string{"a"}}), "超出可 import 的範圍")
}

func TestTestKitStaysInRangeThroughAnotherKit(t *testing.T) {
	t.Parallel()
	kits := map[string]TestKit{"base": {Builds: "a", Modules: []string{"a", "c"}}, "plain": {}, "far": {Serves: "x"}, "near": {Serves: "m"}}
	base := TestKitUsage{Imports: []string{"a", "c"}}
	check := func(user string) []string {
		return CheckTestKits(map[string]TestKit{"base": kits["base"], user: kits[user]}, map[string]TestKitUsage{"base": base, user: {Kits: []string{"base"}}}, testKitTable)
	}
	if problems := check("near"); len(problems) != 0 {
		t.Fatal(problems)
	}
	for _, user := range []string{"plain", "far"} {
		if problems := check(user); len(problems) != 2 || !strings.Contains(problems[0], "經由 base 用到範圍外的 a") {
			t.Fatalf("%s：%q", user, problems)
		}
	}
}

func TestTestKitDeclarationMatchesItsImports(t *testing.T) {
	t.Parallel()
	requireTestKitProblem(t, checkOneTestKit(TestKit{Serves: "m", Modules: []string{"a"}}, TestKitUsage{}), "沒有 import")
	requireTestKitProblem(t, checkOneTestKit(TestKit{Serves: "m"}, TestKitUsage{Imports: []string{"a"}}), "沒有宣告")
}

func TestServingTestKitIsImportedOnlyByTheServedModuleTests(t *testing.T) {
	t.Parallel()
	kits := map[string]TestKit{"internal/testkit/mfixture": {Serves: "m"}}
	src := []byte("package p\n\nimport _ \"" + ModulePath + "/internal/testkit/mfixture\"\n")
	for name, want := range map[string]int{
		"internal/modules/m/a_test.go":  0,
		"internal/modules/m/a.go":       1,
		"internal/modules/a/a_test.go":  1,
		"internal/app/a_test.go":        1,
		"internal/testkit/other/kit.go": 1,
	} {
		problems, err := TestKitImportProblems(name, src, kits, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(problems) != want {
			t.Errorf("%s：%d 個問題，預期 %d：%q", name, len(problems), want, problems)
		}
	}
}

func TestBuildingTestKitIsImportedOnlyByModulesThatMayUseTheBuiltModule(t *testing.T) {
	t.Parallel()
	kits := map[string]TestKit{"internal/testkit/mfixture": {Builds: "m"}}
	deps := map[string][]string{"m": {}, "above": {"m"}, "below": {}}
	src := []byte("package p\n\nimport _ \"" + ModulePath + "/internal/testkit/mfixture\"\n")
	for name, want := range map[string]int{
		"internal/modules/m/a_test.go":              0,
		"internal/modules/above/a_test.go":          0,
		"internal/app/a_test.go":                    0,
		"internal/modules/below/a_test.go":          1,
		"internal/modules/below/internal/x_test.go": 1,
	} {
		problems, err := TestKitImportProblems(name, src, kits, deps)
		if err != nil {
			t.Fatal(err)
		}
		if len(problems) != want {
			t.Errorf("%s：%d 個問題，預期 %d：%q", name, len(problems), want, problems)
		}
	}
}

func TestTestKitsAreImportedOnlyByTests(t *testing.T) {
	t.Parallel()
	kits := map[string]TestKit{"internal/testkit/anyfixture": {}}
	src := []byte("package p\n\nimport _ \"" + ModulePath + "/internal/testkit/anyfixture\"\n")
	for name, want := range map[string]int{
		"internal/modules/a/a_test.go":            0,
		"internal/testkit/other/kit.go":           0,
		"internal/httpapi/httpapitest/modules.go": 0,
		"internal/modules/a/a.go":                 1,
		"internal/app/app.go":                     1,
		"cmd/hawkr/main.go":                       1,
	} {
		problems, err := TestKitImportProblems(name, src, kits, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(problems) != want {
			t.Errorf("%s：%d 個問題，預期 %d：%q", name, len(problems), want, problems)
		}
	}
}

type checkedImporter struct {
	checked map[string]*types.Package
	std     types.Importer
}

func (i checkedImporter) Import(path string) (*types.Package, error) {
	if p := i.checked[path]; p != nil {
		return p, nil
	}
	return i.std.Import(path)
}

func TestExposedModulesSeesEveryWayOut(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	imp := checkedImporter{checked: map[string]*types.Package{}, std: importer.Default()}
	check := func(path, src string) *types.Package {
		f, err := parser.ParseFile(fset, path+".go", src, 0)
		if err != nil {
			t.Fatal(err)
		}
		pkg, err := (&types.Config{Importer: imp}).Check(path, fset, []*ast.File{f}, nil)
		if err != nil {
			t.Fatal(err)
		}
		imp.checked[path] = pkg
		return pkg
	}
	for _, m := range []string{"result", "field", "method", "callback", "variable", "given", "alias", "unreturned", "option", "configured", "asked"} {
		check(modulesPath+m, "package "+m+"\n\ntype Module struct{}\n")
	}
	kit := check(testKitPath+"k", `package k

import (
	"`+modulesPath+`alias"
	"`+modulesPath+`asked"
	"`+modulesPath+`callback"
	"`+modulesPath+`configured"
	"`+modulesPath+`field"
	"`+modulesPath+`given"
	"`+modulesPath+`method"
	"`+modulesPath+`option"
	"`+modulesPath+`result"
	"`+modulesPath+`unreturned"
	"`+modulesPath+`variable"
)

type Kit struct {
	Field  []*field.Module
	hidden *given.Module
}

func (Kit) Method() *method.Module { return nil }

func New(*given.Module) (Kit, *result.Module) { return Kit{}, nil }

func With(func(*callback.Module)) {}

type Alias = alias.Module

type Unreturned struct{ M *unreturned.Module }

type Config struct {
	Given *given.Module
	Ready func(*configured.Module)
}

type Option func(*option.Module)

func Build(Config, ...Option) {}

func (Kit) Ask(func(*asked.Module)) {}

var Variable *variable.Module
`)
	want := []string{"alias", "asked", "callback", "configured", "field", "method", "option", "result", "unreturned", "variable"}
	if got := ExposedModules(kit); !slices.Equal(got, want) {
		t.Fatalf("got %q，預期 %q", got, want)
	}
	outer := check(testKitPath+"o", "package o\n\nimport \""+testKitPath+"k\"\n\ntype Modules struct{ Kit k.Kit }\n")
	if got := ExposedModules(outer); !slices.Equal(got, []string{"asked", "field", "method"}) {
		t.Fatalf("另一個測試工具的型別帶出的模組：%q", got)
	}
	erased := check(testKitPath+"e", "package e\n\nfunc Anything() any { return nil }\n")
	if got := ExposedModules(erased); !slices.Equal(got, []string{hiddenType}) {
		t.Fatalf("any 會藏住模組：%q", got)
	}
}

func TestTestKitsStayWithinTheirDeclarations(t *testing.T) {
	t.Parallel()
	root := moduleRoot(t)
	found, err := LoadTestKits(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) == 0 {
		t.Fatal("一個測試工具套件都沒找到")
	}
	for _, p := range CheckTestKits(TestKits, found, Dependencies) {
		t.Error(p)
	}
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
				return err
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			problems, err := TestKitImportProblems(filepath.ToSlash(rel), src, TestKits, Dependencies)
			for _, p := range problems {
				t.Error(p)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
