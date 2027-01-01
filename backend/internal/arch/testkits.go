package arch

import (
	"context"
	"fmt"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

const (
	testKitDir  = "internal/testkit/"
	testKitPath = ModulePath + "/" + testKitDir
	hiddenType  = "any"
)

type TestKit struct {
	Builds  string
	Serves  string
	Modules []string
}

var TestKits = map[string]TestKit{
	"internal/testkit/catalogfixture":    {Builds: "catalog", Modules: []string{"catalog", "contentmatch"}},
	"internal/testkit/delegationfixture": {Serves: "delegation", Modules: []string{"buyer", "catalog", "contentmatch", "preservation", "seller", "shipping", "social"}},
	"internal/testkit/idfixture":         {},
	"internal/testkit/jobsfixture":       {},
	"internal/testkit/moderationfixture": {Serves: "moderation", Modules: []string{"buyer", "catalog", "contentmatch", "im", "ordering", "preservation", "review", "seller", "shipping", "social"}},
	"internal/testkit/orderfixture":      {},
	"internal/testkit/partyfixture":      {},
	"internal/testkit/sellerfixture":     {Builds: "seller", Modules: []string{"buyer", "identity", "media", "payment", "preservation", "seller"}},
	"internal/testkit/shippingfixture":   {Builds: "shipping", Modules: []string{"seller", "shipping"}},
}

type TestKitUsage struct {
	Imports []string
	Kits    []string
	Exposed []string
}

func dependencyClosure(module string, deps map[string][]string) map[string]bool {
	out := map[string]bool{}
	var visit func(string)
	visit = func(m string) {
		for _, d := range deps[m] {
			if !out[d] {
				out[d] = true
				visit(d)
			}
		}
	}
	visit(module)
	return out
}

func directDependencies(module string, deps map[string][]string) map[string]bool {
	out := map[string]bool{}
	for _, d := range deps[module] {
		out[d] = true
	}
	return out
}

func checkTestKit(dir string, kits map[string]TestKit, usage TestKitUsage, deps map[string][]string) []string {
	kit := kits[dir]
	var problems []string
	add := func(format string, args ...any) {
		problems = append(problems, dir+"："+fmt.Sprintf(format, args...))
	}
	importable, exposable := map[string]bool{}, map[string]bool{}
	switch {
	case kit.Builds != "" && kit.Serves != "":
		add("Builds 與 Serves 只能宣告一個")
		return problems
	case kit.Builds != "":
		importable = directDependencies(kit.Builds, deps)
		importable[kit.Builds] = true
		exposable = importable
	case kit.Serves != "":
		importable = dependencyClosure(kit.Serves, deps)
		delete(importable, kit.Serves)
		exposable = directDependencies(kit.Serves, deps)
	}
	for _, m := range kit.Modules {
		if !importable[m] {
			add("宣告的 %s 超出可 import 的範圍", m)
		}
		if !slices.Contains(usage.Imports, m) {
			add("宣告了 %s 但沒有 import，移除", m)
		}
	}
	for _, m := range usage.Imports {
		if !slices.Contains(kit.Modules, m) {
			add("import 了 %s 但沒有宣告", m)
		}
	}
	for _, used := range usage.Kits {
		for _, m := range kits[used].Modules {
			if !importable[m] {
				add("經由 %s 用到範圍外的 %s", used, m)
			}
		}
	}
	for _, m := range usage.Exposed {
		if !exposable[m] {
			add("匯出的型別讓測試拿到 %s", m)
		}
	}
	return problems
}

func CheckTestKits(kits map[string]TestKit, found map[string]TestKitUsage, deps map[string][]string) []string {
	var problems []string
	for _, dir := range slices.Sorted(maps.Keys(found)) {
		if _, ok := kits[dir]; !ok {
			problems = append(problems, dir+"：沒有在 TestKits 宣告")
			continue
		}
		problems = append(problems, checkTestKit(dir, kits, found[dir], deps)...)
	}
	for _, dir := range slices.Sorted(maps.Keys(kits)) {
		if _, ok := found[dir]; !ok {
			problems = append(problems, dir+"：TestKits 宣告了不存在的套件，移除")
		}
	}
	return problems
}

func moduleOfFile(filename string) string {
	rest, ok := strings.CutPrefix(filename, "internal/modules/")
	if !ok {
		return ""
	}
	module, _, _ := strings.Cut(rest, "/")
	return module
}

func mayImportTestKits(filename string) bool {
	return strings.HasSuffix(filename, "_test.go") || strings.HasPrefix(filename, testKitDir) || strings.HasPrefix(filename, httpTestKitDir+"/")
}

func TestKitImportProblems(filename string, src []byte, kits map[string]TestKit, deps map[string][]string) ([]string, error) {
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
		dir, ok := strings.CutPrefix(path, ModulePath+"/")
		if !ok {
			continue
		}
		if strings.HasPrefix(path, testKitPath) && !mayImportTestKits(filename) {
			problems = append(problems, fmt.Sprintf("%s：%s 只有測試可以 import", filename, dir))
			continue
		}
		importer := moduleOfFile(filename)
		if built := kits[dir].Builds; built != "" && importer != "" && importer != built && !slices.Contains(deps[importer], built) {
			problems = append(problems, fmt.Sprintf("%s：%s 會建出 %s，%s 的依賴表沒有它", filename, dir, built, importer))
		}
		served := kits[dir].Serves
		if served == "" {
			continue
		}
		if !strings.HasSuffix(filename, "_test.go") || !strings.HasPrefix(filename, "internal/modules/"+served+"/") {
			problems = append(problems, fmt.Sprintf("%s：%s 只有 %s 自己的測試可以 import", filename, dir, served))
		}
	}
	return problems, nil
}

func inputTypes(pkg *types.Package) map[types.Object]bool {
	out := map[types.Object]bool{}
	for _, name := range pkg.Scope().Names() {
		f, ok := pkg.Scope().Lookup(name).(*types.Func)
		if !ok || !f.Exported() {
			continue
		}
		for p := range f.Signature().Params().Variables() {
			if named, ok := p.Type().(*types.Named); ok && named.Obj().Pkg() == pkg {
				out[named.Obj()] = true
			}
		}
	}
	return out
}

func ExposedModules(pkg *types.Package) []string {
	w := exposedWalk{seen: map[types.Type]bool{}, given: map[types.Type]bool{}, found: map[string]bool{}}
	inputs := inputTypes(pkg)
	for _, name := range pkg.Scope().Names() {
		obj := pkg.Scope().Lookup(name)
		if !obj.Exported() {
			continue
		}
		switch obj := obj.(type) {
		case *types.Func:
			sig := obj.Signature()
			w.tuple(sig.Results())
			w.callbacks(sig.Params())
		case *types.TypeName:
			if !inputs[obj] {
				w.walk(obj.Type())
			}
		case *types.Var, *types.Const:
			w.walk(obj.Type())
		}
	}
	return slices.Sorted(maps.Keys(w.found))
}

type exposedWalk struct {
	seen  map[types.Type]bool
	given map[types.Type]bool
	found map[string]bool
}

func (w *exposedWalk) tuple(t *types.Tuple) {
	for v := range t.Variables() {
		w.walk(v.Type())
	}
}

func (w *exposedWalk) callbacks(params *types.Tuple) {
	for v := range params.Variables() {
		w.callback(v.Type())
	}
}

func (w *exposedWalk) callback(t types.Type) {
	t = types.Unalias(t)
	if w.given[t] {
		return
	}
	w.given[t] = true
	switch t := t.(type) {
	case *types.Signature:
		w.walk(t)
	case *types.Pointer:
		w.callback(t.Elem())
	case *types.Slice:
		w.callback(t.Elem())
	case *types.Array:
		w.callback(t.Elem())
	case *types.Map:
		w.callback(t.Elem())
	case *types.Struct:
		for f := range t.Fields() {
			if f.Exported() || f.Embedded() {
				w.callback(f.Type())
			}
		}
	case *types.Named:
		_, function := t.Underlying().(*types.Signature)
		if function || (t.Obj().Pkg() != nil && strings.HasPrefix(t.Obj().Pkg().Path(), testKitPath)) {
			w.callback(t.Underlying())
		}
	}
}

func (w *exposedWalk) walk(t types.Type) {
	t = types.Unalias(t)
	if w.seen[t] {
		return
	}
	w.seen[t] = true
	switch t := t.(type) {
	case *types.Named:
		for arg := range t.TypeArgs().Types() {
			w.walk(arg)
		}
		if t.Obj().Pkg() == nil {
			return
		}
		path := t.Obj().Pkg().Path()
		if m := moduleOfImport(path); m != "" {
			w.found[m] = true
			return
		}
		if !strings.HasPrefix(path, testKitPath) {
			return
		}
		for method := range t.Methods() {
			if method.Exported() {
				w.tuple(method.Signature().Results())
				w.callbacks(method.Signature().Params())
			}
		}
		w.walk(t.Underlying())
	case *types.Pointer:
		w.walk(t.Elem())
	case *types.Slice:
		w.walk(t.Elem())
	case *types.Array:
		w.walk(t.Elem())
	case *types.Chan:
		w.walk(t.Elem())
	case *types.Map:
		w.walk(t.Key())
		w.walk(t.Elem())
	case *types.Signature:
		w.tuple(t.Params())
		w.tuple(t.Results())
	case *types.Struct:
		for f := range t.Fields() {
			if f.Exported() || f.Embedded() {
				w.walk(f.Type())
			}
		}
	case *types.Interface:
		if t.Empty() {
			w.found[hiddenType] = true
			return
		}
		for method := range t.Methods() {
			w.walk(method.Signature())
		}
	}
}

func LoadTestKits(ctx context.Context, root string) (map[string]TestKitUsage, error) {
	listed, err := decodeList(root, exec.CommandContext(ctx, "go", "list", "-tags", "integration", "-export", "-deps", "-json=ImportPath,Export,Imports", "./"+testKitDir+"..."))
	if err != nil {
		return nil, err
	}
	imp := listedImporter(token.NewFileSet(), listed)
	out := map[string]TestKitUsage{}
	for _, p := range listed {
		if !strings.HasPrefix(p.ImportPath, testKitPath) {
			continue
		}
		pkg, err := imp.Import(p.ImportPath)
		if err != nil {
			return nil, err
		}
		modules, kits := map[string]bool{}, map[string]bool{}
		for _, path := range p.Imports {
			if strings.HasPrefix(path, testKitPath) {
				kits[strings.TrimPrefix(path, ModulePath+"/")] = true
			}
			if m := moduleOfImport(path); m != "" {
				modules[m] = true
			}
		}
		out[strings.TrimPrefix(p.ImportPath, ModulePath+"/")] = TestKitUsage{
			Imports: slices.Sorted(maps.Keys(modules)), Kits: slices.Sorted(maps.Keys(kits)), Exposed: ExposedModules(pkg),
		}
	}
	return out, nil
}
