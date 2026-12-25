package arch

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"testing"
)

const ruleHeader = `package consumer

import (
	"io"
	"net/http"

	"` + platformPath + `db"
)

var (
	_ io.Reader
	_ *http.Client
	_ db.DBTX
)

type Module struct{ n int }

func (*Module) Do() {}
`

func checkRuleFixture(t *testing.T, src string) DependencyTypeReport {
	t.Helper()
	imp := fixtureImporter{loaded: map[string]*types.Package{}, std: importer.Default()}
	typeCheckFixture(t, imp, platformPath+"db", "package db\n\ntype DBTX interface{ Query() }\n")
	pkg := typeCheckFixture(t, imp, modulesPath+"consumer", ruleHeader+src)
	return CheckDependencyTypes(pkg, PlatformModules, AllowedDependencyTypes)
}

func runRuleCases(t *testing.T, cases []ruleCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := checkRuleFixture(t, c.src).Violations
			if c.want == "" {
				if len(got) != 0 {
					t.Errorf("不該有違規：%q", got)
				}
				return
			}
			if !slices.ContainsFunc(got, func(v string) bool { return strings.Contains(v, c.want) }) {
				t.Errorf("違規 = %q，預期含 %q", got, c.want)
			}
		})
	}
}

type ruleCase struct{ name, src, want string }

func TestCheckDependencyTypesSkipsParametersOfPureFunctions(t *testing.T) {
	runRuleCases(t, []ruleCase{
		{"回傳資料的函式收函式", "func Apply(f func()) []int { return nil }", ""},
		{"回傳 error 的函式收介面", "func Permanent(err error) error { return err }", ""},
		{"沒有回傳的函式收介面", "func Use(x any) {}", ""},
		{"回傳模組物件", "func Open(f func()) *Module { return nil }", "Open(f)：func() 是函式"},
		{"回傳內含函式的結構", "type Handle struct{ hook func() }\nfunc Open(f func()) Handle { return Handle{} }", "Open(f)：func() 是函式"},
		{"回傳物件的切片", "func Open(f func()) []*Module { return nil }", "Open(f)：func() 是函式"},
		{"回傳閉包", "func Bind(f func()) func() { return f }", "Bind(f)：func() 是函式"},
		{"回傳匿名介面", "func Open(f func()) interface{ Do() } { return nil }", "Open(f)：func() 是函式"},
		{"回傳 any", "func Open(f func()) any { return nil }", "Open(f)：func() 是函式"},
		{"回傳外部介面", "func Open(f func()) io.Reader { return nil }", "Open(f)：func() 是函式"},
		{"把函式塞進收到的物件", "func Bind(m *Module, f func()) {}", "Bind(f)：func() 是函式"},
		{"回傳模組自己的介面", "type Port interface{ Do() }\nfunc Open(f func()) Port { return nil }", "Open(f)：func() 是函式"},
	})
}

func TestCheckDependencyTypesAllowsDataCarriersOnlyAsMethodParameters(t *testing.T) {
	runRuleCases(t, []ruleCase{
		{"方法收串流、連線與錯誤", "func (*Module) Put(r io.Reader, q db.DBTX, errs ...error) {}", ""},
		{"方法的參數結構", "type In struct {\n\tBody io.Reader\n\tCause error\n}\nfunc (*Module) Put(in In) {}", ""},
		{"Deps 欄位", "type Deps struct{ R io.Reader }", "Deps.R：io.Reader 是介面"},
		{"Deps 的連線", "type Deps struct{ Q db.DBTX }", "db.DBTX 是介面"},
		{"建構函式參數", "func New(r io.Reader) *Module { return nil }", "New(r)：io.Reader 是介面"},
		{"方法收函式", "func (*Module) Run(f func()) {}", "Module.Run(f)：func() 是函式"},
		{"方法收其他介面", "func (*Module) Put(x any) {}", "Module.Put(x)：interface{} 是介面"},
		{"方法收 Deps", "type Deps struct{ R io.Reader }\nfunc (*Module) Put(d Deps) {}", "io.Reader 是介面"},
	})
}

func TestCheckDependencyTypesAllowsClientsOnlyAsConstructorParameters(t *testing.T) {
	runRuleCases(t, []ruleCase{
		{"建構函式收 client", "func New(c *http.Client) *Module { return nil }", ""},
		{"建構函式的設定結構", "type Config struct{ HTTP *http.Client }\nfunc New(c Config) *Module { return nil }", ""},
		{"Deps 欄位", "type Deps struct{ HTTP *http.Client }\nfunc New(d Deps) *Module { return nil }", "Deps.HTTP"},
		{"方法參數", "func (*Module) Use(c *http.Client) {}", "Module.Use(c)"},
	})
}

func TestPackageVarAssignmentsFlagsEveryWrite(t *testing.T) {
	const src = `package consumer

import "sync"

type slot struct{ hook func() }

var (
	hook   func()
	hooks  []func()
	byName = map[string]func(){}
	state  slot
	ptr    = new(func())
	cell   sync.Map
	count  int
	taken  func()
	fixed  = func() {}
	once   sync.Once
	limit  = 5
)

func Set(f func()) {
	hook = f
	hooks = append(hooks, f)
	byName["a"] = f
	state.hook = f
	*ptr = f
	cell.Store("a", f)
	count++
	*(&taken) = f
}

func Local() {
	var hook func()
	hook = nil
	_ = hook
	fixed()
	once.Do(fixed)
	_ = &limit
	_ = byName["a"]
}
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "fixture.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
	if _, err := (&types.Config{Importer: importer.Default()}).Check(modulesPath+"consumer", fset, []*ast.File{f}, info); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range PackageVarAssignments(fset, []*ast.File{f}, info) {
		_, name, _ := strings.Cut(p, "consumer.")
		name, _, _ = strings.Cut(name, " ")
		got = append(got, name)
	}
	want := []string{"hook", "hooks", "byName", "state", "ptr", "cell", "count", "taken"}
	if !slices.Equal(got, want) {
		t.Errorf("被抓到的變數 = %q，預期 %q", got, want)
	}
}

func TestTestDoublesAreImportedOnlyByTestsAndTestkit(t *testing.T) {
	const src = `package x

import _ "` + modulesPath + `media/mediatest"
`
	for name, c := range map[string]struct {
		file string
		want bool
	}{
		"測試檔":        {"internal/app/x_test.go", false},
		"testkit":    {"internal/testkit/sellerfixture/media.go", false},
		"替身自己":       {"internal/modules/media/mediatest/store.go", false},
		"正式程式":       {"internal/app/media.go", true},
		"模組根":        {"internal/modules/media/module.go", true},
		"測試輔助但不是測試檔": {"internal/httpapi/catalog/catalogtest/catalogtest.go", true},
	} {
		got, err := TestDoubleImportProblems(c.file, []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		if (len(got) != 0) != c.want {
			t.Errorf("%s：違規 = %q", name, got)
		}
	}
}

func TestTestDoublePackagesFollowTheDependencyTable(t *testing.T) {
	pkg := func(from, to string) []Package {
		return []Package{{ImportPath: ModulePath + "/internal/modules/" + from, Imports: []string{ModulePath + "/internal/modules/" + to}}}
	}
	deps := map[string][]string{"media": nil, "buyer": {"media"}, "identity": nil}
	modules := []string{"media", "buyer", "identity"}
	for name, c := range map[string]struct {
		pkgs []Package
		want bool
	}{
		"依賴表內的測試替身": {pkg("buyer", "media/mediatest"), false},
		"替身讀自己的內部":  {pkg("media/mediatest", "media/internal/storage"), false},
		"依賴表外的測試替身": {pkg("identity", "media/mediatest"), true},
		"替身讀別人的內部":  {pkg("media/mediatest", "buyer/internal/x"), true},
	} {
		got := Check(c.pkgs, deps, modules)
		if (len(got) != 0) != c.want {
			t.Errorf("%s：違規 = %v", name, got)
		}
		if internal := CheckInternal(c.pkgs, map[string]InternalGraph{"media": {}, "buyer": {}, "identity": {}}, modules); len(internal) != 0 && strings.Contains(c.pkgs[0].ImportPath, "mediatest") {
			t.Errorf("%s：替身套件被當成模組實作：%v", name, internal)
		}
	}
}
