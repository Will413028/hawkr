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

type fixtureImporter struct {
	loaded map[string]*types.Package
	std    types.Importer
}

func (f fixtureImporter) Import(path string) (*types.Package, error) {
	if p, ok := f.loaded[path]; ok {
		return p, nil
	}
	return f.std.Import(path)
}

func typeCheckFixture(t *testing.T, imp fixtureImporter, path, src string) *types.Package {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "fixture.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := (&types.Config{Importer: imp}).Check(path, fset, []*ast.File{f}, nil)
	if err != nil {
		t.Fatal(err)
	}
	imp.loaded[path] = pkg
	return pkg
}

const providerFixture = `package provider

type Store interface{ Get() }

type Hook func()

type Module struct{ n int }

func (*Module) Run(f func()) {}

type Data struct{ ID int64 }

type Carrier struct{ Store Store }
`

const subFixture = `package sub

type Service struct{}

func (*Service) Bind(f func()) {}
`

const consumerHeader = `package consumer

import (
	"context"
	"io"
	"net/http"
	"time"
	"uuid"

	"` + modulesPath + `consumer/internal/sub"
	"` + modulesPath + `provider"
	"` + platformPath + `db"
)

var (
	_ context.Context
	_ io.Reader
	_ *http.Client
	_ time.Time
	_ uuid.UUID
	_ *sub.Service
	_ provider.Data
	_ db.DBTX
)
`

func consumerFixture(t *testing.T, src string) *types.Package {
	t.Helper()
	imp := fixtureImporter{loaded: map[string]*types.Package{}, std: importer.Default()}
	typeCheckFixture(t, imp, platformPath+"db", "package db\n\ntype DBTX interface{ Query() }\n")
	typeCheckFixture(t, imp, modulesPath+"provider", providerFixture)
	typeCheckFixture(t, imp, modulesPath+"consumer/internal/sub", subFixture)
	return typeCheckFixture(t, imp, modulesPath+"consumer", consumerHeader+src)
}

func checkConsumerFixture(t *testing.T, src string, exceptions ...DependencyException) DependencyTypeReport {
	t.Helper()
	return CheckDependencyTypes(consumerFixture(t, src), AllowedDependencyTypes, exceptions...)
}

func TestCheckDependencyTypesRejectsOpaqueInputs(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"函式的介面參數", "func New(s interface{ Get() }) {}", "consumer.New(s)："},
		{"函式參數", "func New(f func() int) {}", "consumer.New(f)：func() int 是函式"},
		{"提供者的介面", "func New(s provider.Store) {}", "provider.Store 是介面"},
		{"提供者的函式型別", "func New(h provider.Hook) {}", "provider.Hook 是函式"},
		{"型別參數", "func Use[T any](v T) {}", "consumer.Use(v)：T 是介面"},
		{"匯出方法", "type Module struct{}\nfunc (*Module) Run(f func()) {}", "consumer.Module.Run(f)："},
		{"值接收者的方法", "type Module struct{}\nfunc (Module) Run(f func()) {}", "consumer.Module.Run(f)："},
		{"同模組套件嵌入帶上的方法", "type Module struct{ *sub.Service }", "consumer.Module.Bind(f)："},
		{"匯出套件變數", "var Hooked func()", "consumer.Hooked：func() 是函式"},
		{"指標", "func New(s *provider.Store) {}", "consumer.New(s)："},
		{"slice", "func New(s []provider.Store) {}", "consumer.New(s)[]："},
		{"可變參數", "func New(s ...provider.Store) {}", "consumer.New(s)[]："},
		{"array", "func New(s [2]provider.Store) {}", "consumer.New(s)[]："},
		{"map 的值", "func New(s map[string]provider.Store) {}", "consumer.New(s)[值]："},
		{"具名 slice", "type Hooks []func()\nfunc New(h Hooks) {}", "consumer.New(h)[]："},
		{"匯出欄位", "type Deps struct{ F any }\nfunc New(d Deps) {}", "consumer.Deps.F："},
		{"匿名結構的匯出欄位", "func New(d struct{ F any }) {}", "consumer.New(d).F："},
		{"提供者結構的匯出欄位", "func New(c *provider.Carrier) {}", "consumer.modules/provider.Carrier.Store："},
		{"嵌入未匯出結構的匯出欄位", "type hidden struct{ F any }\ntype Deps struct{ hidden }\nfunc New(d Deps) {}", "consumer.hidden.F："},
		{"嵌入未匯出結構指標的匯出欄位", "type hidden struct{ F any }\ntype Deps struct{ *hidden }\nfunc New(d Deps) {}", "consumer.hidden.F："},
		{"遞迴結構", "type Node struct {\n\tNext *Node\n\tF any\n}\nfunc New(n Node) {}", "consumer.Node.F："},
		{"遞迴的具名 slice", "type list []list\ntype Deps struct {\n\tF list\n\tG any\n}\nfunc New(d Deps) {}", "consumer.Deps.G："},
		{"同一具名型別的第二個參數", "type Hooks []func()\nfunc New(a, b Hooks) {}", "consumer.New(b)[]："},
		{"建構函式回傳指標的匯出欄位", "type Module struct{ Hook func() }\nfunc New() *Module { return nil }", "consumer.Module.Hook：func() 是函式"},
		{"指標別名的匯出方法", "type impl struct{}\nfunc (*impl) Bind(f func()) {}\ntype Module = *impl", "consumer.Module.Bind(f)："},
		{"建構函式回傳值的匯出欄位", "type Module struct{ Port provider.Store }\nfunc NewModule() (Module, error) { return Module{}, nil }", "consumer.Module.Port："},
		{"建構函式回傳嵌入結構的匯出欄位", "type hidden struct{ F any }\ntype Module struct{ hidden }\nfunc New() *Module { return nil }", "consumer.hidden.F："},
		{"建構函式回傳匿名結構", "func New() struct{ F any } { return struct{ F any }{} }", "consumer.New().F："},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := checkConsumerFixture(t, c.src).Violations
			if !slices.ContainsFunc(got, func(v string) bool { return strings.Contains(v, c.want) }) {
				t.Errorf("違規 = %q，預期含 %q", got, c.want)
			}
		})
	}
}

func TestCheckDependencyTypesAcceptsAllowedTypes(t *testing.T) {
	report := checkConsumerFixture(t, `
func New(ctx context.Context, r io.Reader, q db.DBTX, now func() time.Time, newID func() uuid.UUID, errs ...error) {}
`)
	if len(report.Violations) != 0 {
		t.Errorf("允許清單內的型別不該有違規：%q", report.Violations)
	}
	if got := CheckAllowedTypesUsed(AllowedDependencyTypes, report.Used); len(got) != 0 {
		t.Errorf("每一筆都有用到，卻回報 %q", got)
	}
}

func TestCheckDependencyTypesReadsOnlyDeclaredInputs(t *testing.T) {
	cases := []struct{ name, src string }{
		{"具體型別與資料", "type Config struct {\n\tSizes map[string][]int\n\tSince time.Time\n}\nfunc New(m *provider.Module, d provider.Data, c Config) {}"},
		{"停在外部的結構", "func New(c *http.Client) {}"},
		{"未匯出欄位", "type Module struct{ hook func() }\nfunc New(m *Module) {}"},
		{"回傳值", "func Open() func() { return nil }"},
		{"匯出介面的宣告", "type Port interface{ Watch(f func()) }"},
		{"未匯出的函式、方法與變數", "var hook func()\nfunc open(f func()) {}\ntype Module struct{}\nfunc (*Module) run(f func()) {}"},
		{"別的模組嵌入帶上的方法", "type Module struct{ *provider.Module }"},
		{"只宣告、沒有地方收的結構", "type Result struct{ Cause any }"},
		{"建構函式回傳的未匯出欄位與資料", "type Module struct {\n\thook func()\n\tName string\n\tSub *provider.Module\n}\nfunc New() *Module { return nil }"},
		{"其他函式與方法回傳的結構", "type Result struct{ Cause any }\nfunc Open() *Result { return nil }\ntype Module struct{}\nfunc (*Module) New() *Result { return nil }"},
		{"建構函式回傳物件的方法回傳", "type Part struct{ Hook func() }\ntype Module struct{}\nfunc (*Module) Part() *Part { return nil }\nfunc New() *Module { return nil }"},
		{"沒有介面的遞迴型別", "type Node struct{ Next *Node }\ntype list []list\nfunc New(n Node, l list) {}"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := checkConsumerFixture(t, c.src).Violations; len(got) != 0 {
				t.Errorf("不該有違規：%q", got)
			}
		})
	}
}

func TestDependencyExceptionsNameOneInputAndType(t *testing.T) {
	const src = `
type Port interface{ Do() }

type Other interface{ Do() }

type Deps struct {
	SKUs  Port
	Extra Other
}

func New(d Deps) {}`
	port := modulesPath + "consumer.Port"
	cases := []struct {
		name      string
		exception DependencyException
		skips     bool
	}{
		{"指定的輸入", DependencyException{Input: "consumer.Deps.SKUs", Type: port}, true},
		{"別的模組", DependencyException{Input: "provider.Deps.SKUs", Type: port}, false},
		{"別的欄位", DependencyException{Input: "consumer.Deps.Gone", Type: port}, false},
		{"欄位換了型別", DependencyException{Input: "consumer.Deps.SKUs", Type: modulesPath + "consumer.Other"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			report := checkConsumerFixture(t, src, c.exception)
			found := slices.ContainsFunc(report.Violations, func(v string) bool { return strings.HasPrefix(v, "consumer.Deps.SKUs：") })
			if found == c.skips {
				t.Errorf("違規 = %q，預期放行 = %v", report.Violations, c.skips)
			}
			if !slices.ContainsFunc(report.Violations, func(v string) bool { return strings.HasPrefix(v, "consumer.Deps.Extra：") }) {
				t.Errorf("違規 = %q，沒列名的介面欄位必須失敗", report.Violations)
			}
			stale := CheckExceptionsUsed([]DependencyException{c.exception}, report.Excepted)
			if (len(stale) == 0) != c.skips {
				t.Errorf("閒置例外 = %q，預期閒置 = %v", stale, !c.skips)
			}
		})
	}
}

func TestCheckAllowedTypesUsedFlagsIdleEntries(t *testing.T) {
	got := CheckAllowedTypesUsed([]string{"a", "b"}, map[string]bool{"a": true})
	if len(got) != 1 || !strings.Contains(got[0], "b 沒有任何已轉換模組在用") {
		t.Errorf("problems = %q", got)
	}
}
