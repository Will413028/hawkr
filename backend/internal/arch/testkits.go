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
	"internal/testkit/delegationfixture": {Serves: "delegation", Modules: []string{"buyer", "catalog", "seller", "social"}},
	"internal/testkit/jobsfixture":       {},
	"internal/testkit/moderationfixture": {Serves: "moderation", Modules: []string{"accountsuspension", "buyer", "catalog", "im", "ordering", "review", "seller", "social"}},
	"internal/testkit/orderfixture":      {},
	"internal/testkit/partyfixture":      {},
	"internal/testkit/sellerfixture":     {Builds: "seller", Modules: []string{"buyer", "identity", "media", "payment", "seller"}},
}

type TestKitUsage struct {
	Imports []string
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

func checkTestKit(dir string, kit TestKit, usage TestKitUsage, deps map[string][]string) []string {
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
		kit, ok := kits[dir]
		if !ok {
			problems = append(problems, dir+"：沒有在 TestKits 宣告")
			continue
		}
		problems = append(problems, checkTestKit(dir, kit, found[dir], deps)...)
	}
	for _, dir := range slices.Sorted(maps.Keys(kits)) {
		if _, ok := found[dir]; !ok {
			problems = append(problems, dir+"：TestKits 宣告了不存在的套件，移除")
		}
	}
	return problems
}

func TestKitImportProblems(filename string, src []byte, kits map[string]TestKit) ([]string, error) {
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

func ExposedModules(pkg *types.Package) []string {
	w := exposedWalk{seen: map[types.Type]bool{}, found: map[string]bool{}}
	for _, name := range pkg.Scope().Names() {
		obj := pkg.Scope().Lookup(name)
		if !obj.Exported() {
			continue
		}
		switch obj := obj.(type) {
		case *types.Func:
			sig := obj.Signature()
			w.tuple(sig.Results())
			for p := range sig.Params().Variables() {
				if callback, ok := p.Type().Underlying().(*types.Signature); ok {
					w.walk(callback)
				}
			}
		case *types.Var, *types.Const:
			w.walk(obj.Type())
		}
	}
	return slices.Sorted(maps.Keys(w.found))
}

type exposedWalk struct {
	seen  map[types.Type]bool
	found map[string]bool
}

func (w *exposedWalk) tuple(t *types.Tuple) {
	for v := range t.Variables() {
		w.walk(v.Type())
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
		modules := map[string]bool{}
		for _, path := range p.Imports {
			if m := moduleOfImport(path); m != "" {
				modules[m] = true
			}
		}
		out[strings.TrimPrefix(p.ImportPath, ModulePath+"/")] = TestKitUsage{
			Imports: slices.Sorted(maps.Keys(modules)), Exposed: ExposedModules(pkg),
		}
	}
	return out, nil
}
