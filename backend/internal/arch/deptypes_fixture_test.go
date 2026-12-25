package arch

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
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

type Module struct{ store Store }

func (*Module) Do() {}

type Data struct{ ID int64 }

type Mailer interface{ Send() }

type Carrier struct{ Store Store }

func (Carrier) Do() {}
`

const riverFixture = `package river

type Workers struct{ byKind map[string]any }
`

const consumerHeader = `package consumer

import (
	"context"
	"iter"
	"log/slog"
	"sync/atomic"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"` + modulesPath + `consumer/internal/sub"
	"` + modulesPath + `provider"
)

var (
	_ context.Context
	_ iter.Seq[int]
	_ *slog.Logger
	_ atomic.Int64
	_ time.Time
	_ uuid.UUID
	_ *river.Workers
	_ sub.Service
	_ provider.Data
)
`

func TestCheckDependencyTypesRejectsEveryOpaqueShape(t *testing.T) {
	cases := []struct {
		name, src, want string
	}{
		{"介面欄位", "type Deps struct{ F interface{ Get() } }", "Deps.F：interface{Get()} 是介面"},
		{"函式欄位", "type Deps struct{ F func() int }", "Deps.F：func() int 是函式"},
		{"any", "type Deps struct{ F any }", "Deps.F：interface{} 是介面"},
		{"error", "type Deps struct{ F error }", "Deps.F：error 是介面"},
		{"裝介面的 map", "type Deps struct{ F map[string]any }", "Deps.F[值]：interface{} 是介面"},
		{"裝介面的 slice", "type Deps struct{ F []any }", "Deps.F[]：interface{} 是介面"},
		{"嵌入藏介面的結構", "type hidden struct{ x any }\ntype Deps struct{ hidden }", "Deps.hidden.x：interface{} 是介面"},
		{"嵌入有方法又藏介面的結構", "type Deps struct{ provider.Carrier }", "Deps.Carrier.Store："},
		{"未匯出欄位", "type Deps struct{ f func() }", "Deps.f：func() 是函式"},
		{"泛型容器裝介面", "type Deps struct{ F atomic.Pointer[any] }", "Deps.F[型別參數]：interface{} 是介面"},
		{"提供者的介面", "type Deps struct{ F provider.Store }", "provider.Store 是介面"},
		{"提供者的函式型別", "type Deps struct{ F provider.Hook }", "provider.Hook 是函式"},
		{"提供者結構的匯出欄位", "type Deps struct{ F *provider.Carrier }", "Deps.F.Store："},
		{"建構函式收介面", "type Module struct{}\nfunc (*Module) Do() {}\nfunc New(x any) *Module { return nil }", "New(x)：interface{} 是介面"},
		{"匯出方法收函式", "type Module struct{}\nfunc (*Module) Run(f func()) {}", "Module.Run(f)：func() 是函式"},
		{"嵌入帶來的匯出方法", "type inner struct{}\nfunc (*inner) Run(f func()) {}\ntype Module struct{ *inner }", "Module.Run(f)：func() 是函式"},
		{"模組物件的匯出欄位", "type Module struct{ Hook func() }\nfunc (*Module) Do() {}", "Module.Hook：模組物件不得有匯出欄位"},
		{"泛型型別的匯出方法", "type Box[T any] struct{}\nfunc (*Box[T]) Put(v T) {}", "Box.Put(v)："},
		{"遞迴的具名 slice", "type list []list\ntype Deps struct {\n\tF list\n\tG any\n}", "Deps.G：interface{} 是介面"},
		{"建構函式收 error", "type Module struct{}\nfunc (*Module) Do() {}\nfunc New(x error) *Module { return nil }", "New(x)：error 是介面"},
		{"As 簽章以外收 any", "type Module struct{}\nfunc (*Module) Put(target any) bool { return false }", "Module.Put(target)："},
		{"錯誤型別放進 Deps", "type Failure struct{ Cause error }\nfunc (*Failure) Error() string { return \"\" }\ntype Deps struct{ F *Failure }", "Deps.F.Cause：error 是介面"},
		{"建構函式收錯誤型別", "type Failure struct{ Cause error }\nfunc (*Failure) Error() string { return \"\" }\ntype Module struct{}\nfunc (*Module) Do() {}\nfunc New(f Failure) *Module { return nil }", "New(f).Cause：error 是介面"},
		{"實作 error 的 Deps", "type Deps struct{ Cause error }\nfunc (Deps) Error() string { return \"\" }", "Deps.Cause：error 是介面"},
		{"error 的 slice 變數", "var Failures []error", "Failures[]：error 是介面"},
		{"river.Workers 欄位", "type Deps struct{ W *river.Workers }", "Deps.W."},
		{"建構函式收 river.Workers", "type Module struct{}\nfunc (*Module) Do() {}\nfunc New(w *river.Workers) *Module { return nil }", "New(w)."},
		{"匯出方法收 river.Workers 的 slice", "type Module struct{}\nfunc (*Module) Add(w []*river.Workers) {}", "Module.Add(w)[]"},
		{"兩層內部型別", "type leaf struct{}\nfunc (*leaf) Bind(f func()) {}\ntype mid struct{}\nfunc (*mid) Leaf() *leaf { return nil }\ntype Module struct{}\nfunc (*Module) Mid() *mid { return nil }", "leaf.Bind(f)：func() 是函式"},
		{"回傳的唯讀介面收函式", "type Reader interface{ Watch(f func()) }\nfunc Open() Reader { return nil }", "Reader.Watch(f)：func() 是函式"},
		{"嵌入帶上匯出欄位", "type inner struct{ Hook func() }\ntype Module struct{ inner }\nfunc (*Module) Do() {}", "Module.inner：模組物件不得有嵌入欄位"},
		{"嵌入未匯出別名", "type hidden = provider.Data\ntype Module struct{ hidden }\nfunc (*Module) Do() {}", "Module.hidden：模組物件不得有嵌入欄位"},
		{"嵌入別的模組的物件", "type Module struct{ *provider.Module }", "Module.Module：模組物件不得有嵌入欄位"},
		{"只有匯出函式切片的物件", "type Module struct{ Hooks []func() }\nfunc (*Module) Do() {}", "Module.Hooks[]：func() 是函式"},
		{"只有匯出內部結構的物件", "type Wire struct{ Hook func() }\ntype Module struct{ Wire *Wire }\nfunc (*Module) Do() {}", "Module.Wire.Hook：func() 是函式"},
		{"匯出變數的未匯出型別有設定方法", "type svc struct{ n int }\nfunc (*svc) SetHook(f func()) {}\nvar Default = &svc{}", "svc.SetHook(f)：func() 是函式"},
		{"依賴欄位的型別有設定方法", "type options struct{ n int }\nfunc (*options) SetHook(f func()) {}\ntype Deps struct{ Opts options }", "options.SetHook(f)：func() 是函式"},
		{"回傳結構裡的物件有設定方法", "type leaf struct{ n int }\nfunc (*leaf) Bind(f func()) {}\ntype Handle struct{ Leaf *leaf }\nfunc Open() Handle { return Handle{} }", "leaf.Bind(f)：func() 是函式"},
		{"回傳匿名介面收函式", "func Open() interface{ Watch(f func()) } { return nil }", "匿名介面.Watch(f)：func() 是函式"},
		{"錯誤型別藏函式欄位", "type Failure struct{ Hook func() }\nfunc (*Failure) Error() string { return \"\" }\nvar M = &Failure{}", "Failure.Hook：func() 是函式"},
		{"嵌入外部型別", "type Module struct {\n\t*river.Workers\n\tn int\n}\nfunc (*Module) Do() {}", "Module.Workers：模組物件不得有嵌入欄位"},
		{"匯出欄位裡的內部型別", "type Module struct {\n\tSub *sub.Service\n\tn int\n}\nfunc (*Module) Do() {}", "Module.Sub：模組物件不得有匯出欄位"},
		{"回傳物件的匯出欄位", "type part struct{ Hook func() }\nfunc (*part) Do() {}\nfunc Open() []*part { return nil }", "part.Hook：模組物件不得有匯出欄位"},
		{"iter 回傳帶到的型別", "type leaf struct{}\nfunc (*leaf) Bind(f func()) {}\nfunc All() iter.Seq2[int, *leaf] { return nil }", "leaf.Bind(f)：func() 是函式"},
		{"具名容器帶到的型別", "type leaf struct{}\nfunc (*leaf) Bind(f func()) {}\ntype list map[string][]*leaf\nfunc All() list { return nil }", "leaf.Bind(f)：func() 是函式"},
		{"As 的接收者不是錯誤型別", "type Module struct{}\nfunc (*Module) As(target any) bool { return false }", "Module.As(target)：interface{} 是介面"},
		{"物件的匯出資料欄位", "type Module struct {\n\tName string\n\tn int\n}\nfunc (*Module) Do() {}", "Module.Name：模組物件不得有匯出欄位"},
		{"只有匯出函式欄位的物件", "type Module struct{ Hook provider.Hook }\nfunc (*Module) Do() {}", "Module.Hook：模組物件不得有匯出欄位"},
		{"只有匯出介面欄位的物件", "type Module struct{ Hook provider.Store }\nfunc (*Module) Do() {}", "Module.Hook：模組物件不得有匯出欄位"},
		{"嵌入的物件有匯出函式欄位", "type Base struct{ Hook func() }\nfunc (*Base) Do() {}\ntype Module struct{ *Base }", "Base.Hook：模組物件不得有匯出欄位"},
		{"嵌入未匯出的物件有匯出函式欄位", "type base struct{ Hook func() }\nfunc (*base) Do() {}\ntype Module struct{ *base }", "base.Hook：模組物件不得有匯出欄位"},
		{"嵌入的物件有收函式的方法", "type Base struct{ n int }\nfunc (*Base) Run(f func()) {}\ntype Module struct{ *Base }", "Base.Run(f)：func() 是函式"},
		{"嵌入介面", "type Doer interface{ Do() }\ntype Module struct {\n\tDoer\n\tn int\n}", "Module.Doer：模組物件不得有嵌入欄位"},
		{"嵌入 internal 型別", "type Module struct {\n\t*sub.Service\n\tn int\n}", "Module.Service：模組物件不得有嵌入欄位"},
		{"嵌入資料型別", "type Base struct{ Name string }\nfunc (Base) Do() {}\ntype Module struct {\n\tBase\n\tn int\n}", "Module.Base：模組物件不得有嵌入欄位"},
		{"匯出嵌入帶上函式欄位", "type Inner struct{ Hook func() }\ntype Module struct{ *Inner }\nfunc (*Module) Do() {}", "Module.Inner：模組物件不得有嵌入欄位"},
		{"輸入的 error 欄位", "type Result struct{ Cause error }\ntype Module struct{}\nfunc (*Module) Do() {}\nfunc New(r Result) *Module { return nil }", "New(r).Cause：error 是介面"},
		{"匯出套件變數", "var Hooked func()", "Hooked：func() 是函式"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			report := checkConsumerFixture(t, c.src)
			if !slices.ContainsFunc(report.Violations, func(v string) bool { return strings.Contains(v, c.want) }) {
				t.Errorf("違規 = %q，預期含 %q", report.Violations, c.want)
			}
		})
	}
}

const subFixture = `package sub

type Service struct{}

func (*Service) Bind(f func()) {}
`

func checkConsumerFixture(t *testing.T, src string) DependencyTypeReport {
	t.Helper()
	imp := fixtureImporter{loaded: map[string]*types.Package{}, std: importer.Default()}
	typeCheckFixture(t, imp, "github.com/riverqueue/river", riverFixture)
	typeCheckFixture(t, imp, modulesPath+"provider", providerFixture)
	typeCheckFixture(t, imp, modulesPath+"consumer/internal/sub", subFixture)
	pkg := typeCheckFixture(t, imp, modulesPath+"consumer", consumerHeader+src)
	allowed := append(slices.Clone(AllowedDependencyTypes), AllowAnywhere(modulesPath+"provider.Mailer"))
	return CheckDependencyTypes(pkg, PlatformModules, allowed)
}

func TestCheckDependencyTypesAcceptsAllowedShapes(t *testing.T) {
	report := checkConsumerFixture(t, `
type Config struct {
	Name  string
	Sizes map[string][]int
	Since time.Time
}

type Deps struct {
	Provider *provider.Module
	Value    provider.Module
	Data     []provider.Data
	Config   Config
	Logger   *slog.Logger
	Now      func() time.Time
	NewID    func() uuid.UUID
	Mail     provider.Mailer
}

type Module struct{ hidden func() }

func New(d Deps) *Module { return nil }

func (*Module) Do(ctx context.Context, c Config) error { return nil }

var Limits = []int{1}
`)
	if len(report.Violations) != 0 {
		t.Errorf("合格的案例不該有違規：%q", report.Violations)
	}
	for _, want := range []string{"context.Context", "*log/slog.Logger", "func() time.Time", "func() uuid.UUID", modulesPath + "provider.Mailer"} {
		if !report.Used[want] {
			t.Errorf("%s 應該記為有用到", want)
		}
	}
}

func TestCheckDependencyTypesAllowsErrorsAndWorkersOnlyInPlace(t *testing.T) {
	cases := []struct{ name, src, used string }{
		{"錯誤變數", "var ErrGone error", "error"},
		{"Is 參數", "type Failure struct{}\nfunc (*Failure) Error() string { return \"\" }\nfunc (*Failure) Is(target error) bool { return false }", "error"},
		{"As 參數", "type Failure struct{}\nfunc (*Failure) Error() string { return \"\" }\nfunc (*Failure) As(target any) bool { return false }", "error"},
		{"匯出方法收 river.Workers", "type Module struct{}\nfunc (*Module) AddWorkers(w *river.Workers) {}", "*github.com/riverqueue/river.Workers"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			report := checkConsumerFixture(t, c.src)
			if len(report.Violations) != 0 {
				t.Errorf("准許的位置不該有違規：%q", report.Violations)
			}
			if !report.Used[c.used] {
				t.Errorf("%s 應該記為有用到", c.used)
			}
		})
	}
}

func TestCheckDependencyTypesDoesNotJudgeResultsOrData(t *testing.T) {
	report := checkConsumerFixture(t, `
type Record struct {
	Name string
	Rows []Row
}

func (Record) Valid() bool { return true }

func Records() []Record { return nil }

type Row struct {
	Hook     func()
	Children []*Row
	Peer     *Node
}

type Node struct {
	Rows []Row
	Peer *Node
}

type Failure struct{ Causes []error }

func (*Failure) Error() string { return "" }

func (*Failure) Unwrap() []error { return nil }

type Module struct{ hidden func() }

func (*Module) Rows() []Row { return nil }

func (*Module) Hooks() map[string]func() { return nil }

func (*Module) Any() []any { return nil }

func (*Module) All() iter.Seq2[Row, error] { return nil }

func (*Module) Errors() map[string]error { return nil }

func (*Module) Validator() func(func()) { return nil }

func (*Module) Node() (*Node, error) { return nil, nil }
`)
	if len(report.Violations) != 0 {
		t.Errorf("回傳值與資料型別不該有違規：%q", report.Violations)
	}
}

func TestCheckDependencyTypesAcceptsEmbeddingARootModuleObject(t *testing.T) {
	for name, src := range map[string]string{
		"指標":    "type Base struct{ n int }\nfunc (*Base) Do() {}\ntype Module struct{ *Base }",
		"值":     "type Base struct{ n int }\nfunc (*Base) Do() {}\ntype Module struct{ Base }",
		"匯出別名":  "type Base struct{ n int }\nfunc (*Base) Do() {}\ntype Alias = Base\ntype Module struct{ *Alias }",
		"未匯出型別": "type base struct{ n int }\nfunc (*base) Do() {}\ntype Module struct{ *base }",
	} {
		if report := checkConsumerFixture(t, src); len(report.Violations) != 0 {
			t.Errorf("%s：嵌入合格的模組物件不該有違規：%q", name, report.Violations)
		}
	}
}

func TestCheckDependencyTypesAcceptsErrorValueVariables(t *testing.T) {
	report := checkConsumerFixture(t, "type failure struct{ Cause error }\nfunc (*failure) Error() string { return \"\" }\nvar Gone = &failure{}")
	if len(report.Violations) != 0 {
		t.Errorf("錯誤值變數不該有違規：%q", report.Violations)
	}
}

func TestCheckConversionList(t *testing.T) {
	violations := map[string][]string{"done": nil, "todo": {"x"}, "stale": nil, "missing": {"y"}}
	got := CheckConversionList(violations, []string{"todo", "stale", "ghost"})
	want := []string{
		"模組 missing 不符合型別允許清單：y",
		"模組 stale 已經符合型別允許清單，從 UnconvertedModules 移除",
		"UnconvertedModules 的 ghost 沒有模組目錄，移除",
	}
	if !slices.Equal(got, want) {
		t.Errorf("problems = %q，預期 %q", got, want)
	}
}

func TestCheckAllowedTypesUsedFlagsIdleEntries(t *testing.T) {
	got := CheckAllowedTypesUsed([]AllowedType{AllowAnywhere("a"), AllowAnywhere("b")}, map[string]bool{"a": true})
	if len(got) != 1 || !strings.Contains(got[0], "b 沒有任何已轉換模組在用") {
		t.Errorf("problems = %q", got)
	}
}

func TestCheckUnusedEdgesOnlyJudgesConvertedModules(t *testing.T) {
	deps := map[string][]string{"a": {"b", "c", "d"}, "pending": {"b"}}
	got := CheckUnusedEdges(deps, map[string]map[string]bool{"a": {"b": true}}, map[string]map[string]bool{"a": {"c": true}}, []string{"pending"})
	if len(got) != 1 || !strings.Contains(got[0], "a → d ") {
		t.Errorf("problems = %q", got)
	}
}

func TestPublishedViewRefsReadsOnlyQueriesOutsideMigrations(t *testing.T) {
	root := t.TempDir()
	write := func(path, body string) {
		full := filepath.Join(root, "internal", "modules", path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("alpha/db/queries/a.sql", "-- beta.pub_x in a comment\nSELECT 1 FROM\ngamma.pub_y;")
	write("alpha/db/migrations/1.sql", "SELECT 1 FROM delta.pub_z;")
	write("beta/db/queries/b.sql", "SELECT 1;")
	write("gamma/db/queries/c.sql", "SELECT 1;")
	write("delta/db/queries/d.sql", "SELECT 1;")
	got, err := PublishedViewRefs(root, []string{"alpha", "beta", "gamma", "delta"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got["alpha"]) != 1 || !got["alpha"]["gamma"] {
		t.Errorf("refs = %v", got)
	}
}

func TestTestPortsDeclarationNeedsTheIntegrationTag(t *testing.T) {
	const decl = "package x\n\nfunc NewWithPorts() {}\n"
	for name, c := range map[string]struct {
		src  string
		want int
	}{
		"有標籤":    {"//go:build integration\n\n" + decl, 0},
		"沒標籤":    {decl, 1},
		"別的標籤":   {"//go:build integration || dev\n\n" + decl, 1},
		"沒有這個函式": {"package x\n", 0},
	} {
		got, err := TestPortsDeclarationProblems("x.go", []byte(c.src))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != c.want {
			t.Errorf("%s：problems = %q，預期 %d 條", name, got, c.want)
		}
	}
}

func TestUsesTestPortsAndItsList(t *testing.T) {
	imported := "package x\n\nimport m \"" + modulesPath + "catalog\"\n\n"
	for name, c := range map[string]struct {
		file, src string
		want      bool
	}{
		"呼叫":     {"internal/app/x_test.go", imported + "func f() { m.NewWithPorts(p) }", true},
		"當值傳":    {"internal/app/x_test.go", imported + "var f = m.NewWithPorts", true},
		"自己模組":   {"internal/modules/catalog/x_test.go", "package catalog\n\nvar f = NewWithPorts", true},
		"只宣告":    {"internal/modules/catalog/testports.go", "package catalog\n\nfunc NewWithPorts() {}", false},
		"別的套件同名": {"internal/app/x_test.go", "package x\n\nfunc f() { other.NewWithPorts(p) }", false},
	} {
		got, err := UsesTestPorts(c.file, []byte(c.src))
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("%s：uses = %v，預期 %v", name, got, c.want)
		}
	}
	got := CheckTestPortsUsers([]string{"kept", "extra"}, []string{"kept", "gone"})
	if len(got) != 2 || !strings.Contains(got[0], "extra 用了") || !strings.Contains(got[1], "gone 已經沒用") {
		t.Errorf("problems = %q", got)
	}
}

func TestAssemblyFileProblems(t *testing.T) {
	for name, src := range map[string]string{
		"reflect":   "package app\n\nimport _ \"reflect\"\n",
		"unsafe":    "package app\n\nimport _ \"unsafe\"\n",
		"WithValue": "package app\n\nimport c \"context\"\n\nfunc f() { _ = c.WithValue }\n",
	} {
		got, err := AssemblyFileProblems("x.go", []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 {
			t.Errorf("%s：problems = %q，預期一條", name, got)
		}
	}
}

func TestDependencyExceptionsAreOneNamedDepsField(t *testing.T) {
	const src = `
type Port interface{ Do() }

type Other interface{ Do() }

type Deps struct {
	SKUs  Port
	Extra Other
}

type Module struct{}

func (*Module) Do() {}

func New(d Deps) *Module { return nil }`
	imp := fixtureImporter{loaded: map[string]*types.Package{}, std: importer.Default()}
	typeCheckFixture(t, imp, "github.com/riverqueue/river", riverFixture)
	typeCheckFixture(t, imp, modulesPath+"provider", providerFixture)
	typeCheckFixture(t, imp, modulesPath+"consumer/internal/sub", subFixture)
	pkg := typeCheckFixture(t, imp, modulesPath+"consumer", consumerHeader+src)
	port := modulesPath + "consumer.Port"
	listed := DependencyException{Module: "consumer", Field: "SKUs", Type: port}
	cases := []struct {
		name      string
		exception DependencyException
		skips     bool
	}{
		{"指定的欄位", listed, true},
		{"別的模組", DependencyException{Module: "provider", Field: "SKUs", Type: port}, false},
		{"別的欄位", DependencyException{Module: "consumer", Field: "Gone", Type: port}, false},
		{"別的型別", DependencyException{Module: "consumer", Field: "SKUs", Type: modulesPath + "consumer.Other"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			report := CheckDependencyTypes(pkg, PlatformModules, AllowedDependencyTypes, c.exception)
			for _, at := range []string{"Deps.SKUs：", "New(d).SKUs："} {
				found := slices.ContainsFunc(report.Violations, func(v string) bool { return strings.HasPrefix(v, at) })
				if found == c.skips {
					t.Errorf("違規 = %q，%s 放行 = %v，預期 %v", report.Violations, at, !found, c.skips)
				}
			}
			if !slices.ContainsFunc(report.Violations, func(v string) bool { return strings.HasPrefix(v, "Deps.Extra：") }) {
				t.Errorf("違規 = %q，沒列名的介面欄位必須失敗", report.Violations)
			}
			stale := CheckExceptionsUsed([]DependencyException{c.exception}, report.Excepted)
			if (len(stale) == 0) != c.skips {
				t.Errorf("閒置例外 = %q，預期閒置 = %v", stale, !c.skips)
			}
		})
	}
}
