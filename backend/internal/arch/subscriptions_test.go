package arch

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestEverySubscriptionIsVisibleToTheDependencyTable(t *testing.T) {
	sources := listSources(t)
	fset := token.NewFileSet()
	imp := exportImporter(fset, sources)
	listed, err := os.ReadFile(filepath.Join(moduleRoot(t), "internal", "app", "testdata", "named_subscriptions.txt"))
	if err != nil {
		t.Fatal(err)
	}
	named := strings.Split(strings.TrimSpace(string(listed)), "\n")
	packages := 0
	var exceptions, required []string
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
		report := CheckSubscriptions(fset, info, p.ImportPath, files)
		for _, v := range report.Violations {
			t.Error(v)
		}
		packages++
		exceptions = append(exceptions, report.Exceptions...)
		required = append(required, report.Required...)
	}
	slices.Sort(exceptions)
	if !slices.Equal(exceptions, ClosureSubscriptionExceptions) {
		t.Errorf("閉包訂閱的例外清單和程式不一致（清單只能變短）：用到 %v，清單 %v", exceptions, ClosureSubscriptionExceptions)
	}
	for _, r := range required {
		if !slices.Contains(named, r) {
			t.Errorf("必須有人接的事件沒登記在 internal/app/testdata/named_subscriptions.txt：%s", r)
		}
	}
	if packages < 100 || len(required) < 30 {
		t.Fatalf("只掃到 %d 個套件、%d 個必須有人接的事件：檢查範圍不對", packages, len(required))
	}
}

func TestCheckSubscriptionsRejectsEveryIndirectForm(t *testing.T) {
	sources := listSources(t)
	fset := token.NewFileSet()
	imp := exportImporter(fset, sources)
	const header = `package fixture

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

var (
	_ context.Context
	_ *buyer.Module
	_ *catalog.Module
	_ *seller.Module
	_ *events.Bus
)
`
	app, payment, cart := ModulePath+"/internal/app", modulesPath+"payment", modulesPath+"cart"
	const closure = `func(context.Context, buyer.FavoriteAdded) error { return nil }`
	for name, c := range map[string]struct {
		path, source string
		bad          bool
	}{
		"方法值":    {app, `func f(b *events.Bus, m *catalog.Module) { events.Subscribe(b, m.OnFavoriteAdded) }`, false},
		"閉包":     {app, `func f(b *events.Bus) { events.Subscribe(b, ` + closure + `) }`, true},
		"指名閉包":   {app, `func f(b *events.Bus) { events.SubscribeNamed(b, "cart.x", ` + closure + `) }`, true},
		"變數":     {app, `func f(b *events.Bus, m *catalog.Module) { h := m.OnFavoriteAdded; events.Subscribe(b, h) }`, true},
		"呼叫結果":   {app, `func h() func(context.Context, buyer.FavoriteAdded) error { return nil }; func f(b *events.Bus) { events.Subscribe(b, h()) }`, true},
		"套件函式":   {app, `func h(context.Context, buyer.FavoriteAdded) error { return nil }; func f(b *events.Bus) { events.Subscribe(b, h) }`, true},
		"內嵌提升":   {app, `type w struct{ *catalog.Module }; func f(b *events.Bus, m w) { events.Subscribe(b, m.OnFavoriteAdded) }`, true},
		"自訂型別":   {app, `type w struct{}; func (w) On(context.Context, buyer.FavoriteAdded) error { return nil }; func f(b *events.Bus) { events.Subscribe(b, w{}.On) }`, true},
		"介面方法":   {app, `type w interface{ On(context.Context, buyer.FavoriteAdded) error }; func f(b *events.Bus, m w) { events.Subscribe(b, m.On) }`, true},
		"函式別名":   {app, `func f(b *events.Bus, m *catalog.Module) { s := events.Subscribe[buyer.FavoriteAdded]; s(b, m.OnFavoriteAdded) }`, true},
		"包一層":    {app, `func s[E any](b *events.Bus, h func(context.Context, E) error) { events.Subscribe(b, h) }`, true},
		"依賴內訂閱":  {cart, `func f(b *events.Bus) { events.Subscribe(b, ` + closure + `) }`, false},
		"依賴外訂閱":  {payment, `func f(b *events.Bus) { events.Subscribe(b, func(context.Context, seller.StoreClosed) error { return nil }) }`, true},
		"依賴外經轉發": {payment, `func s[E any](b *events.Bus, h func(context.Context, E) error) { events.Subscribe(b, h) }; func f(b *events.Bus) { s(b, func(context.Context, seller.StoreClosed) error { return nil }) }`, true},
		"公開的轉發":  {payment, `func S[E any](b *events.Bus, h func(context.Context, E) error) { events.Subscribe(b, h) }`, true},
		"發布別人的":  {payment, `func f(b *events.Bus) { _ = events.Publish(context.Background(), b, seller.StoreClosed{}) }`, true},
		"經轉發發布":  {payment, `func p[E any](b *events.Bus, e E) { _ = events.Publish(context.Background(), b, e) }; func f(b *events.Bus) { p(b, seller.StoreClosed{}) }`, true},
		"單一轉發":   {payment, `type e struct{}; func p[E any](b *events.Bus, e E) { _ = events.Publish(context.Background(), b, e) }; func f(b *events.Bus) { p(b, e{}) }`, false},
		"多型別參數":  {payment, `type e struct{}; func s[K, E any](b *events.Bus, _ K, h func(context.Context, E) error) { events.Subscribe(b, h) }; func f(b *events.Bus) { s(b, e{}, func(context.Context, seller.StoreClosed) error { return nil }) }`, true},
		"轉發兩次":   {payment, `func s[E any](b *events.Bus, e E, h func(context.Context, E) error) { events.Subscribe(b, h); _ = events.Publish(context.Background(), b, e) }`, true},
		"介面型別":   {payment, `func f(b *events.Bus, e any) { _ = events.Publish(context.Background(), b, e) }`, true},
		"名稱非常數":  {payment, `type e struct{}; func f(b *events.Bus, n string) { _ = events.PublishRequired(context.Background(), b, e{}, n) }`, true},
	} {
		report := checkSubscriptionFixture(t, fset, imp, c.path, header+c.source)
		if (len(report.Violations) > 0) != c.bad {
			t.Errorf("%s：違規=%v", name, report.Violations)
		}
	}
	dot := `package fixture

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	. "github.com/Will413028/hawkr/backend/internal/platform/events"
)

func f(b *Bus) { Subscribe(b, func(context.Context, buyer.FavoriteAdded) error { return nil }) }
`
	if report := checkSubscriptionFixture(t, fset, imp, app, dot); len(report.Violations) == 0 {
		t.Error("點匯入的閉包訂閱沒有擋下")
	}
}

func checkSubscriptionFixture(t *testing.T, fset *token.FileSet, imp types.Importer, path, source string) SubscriptionReport {
	t.Helper()
	f, err := parser.ParseFile(fset, "fixture.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	info, err := checkTypes(fset, imp, path, []*ast.File{f}, false)
	if err != nil {
		t.Fatalf("%v\n%s", err, source)
	}
	return CheckSubscriptions(fset, info, path, []*ast.File{f})
}
