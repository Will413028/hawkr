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

const httpTestKitDir = "internal/httpapi/httpapitest"

const integrationTag = "integration"

func ModuleDependencyTypeReports(ctx context.Context, root string, modules, platformModules []string) (map[string]DependencyTypeReport, error) {
	paths := map[string]string{}
	for _, m := range modules {
		paths[m] = modulesPath + m
	}
	for _, m := range platformModules {
		paths[m] = platformPath + m
	}
	out := map[string]DependencyTypeReport{}
	for _, integration := range []bool{false, true} {
		pkgs, err := loadPackages(ctx, root, paths, integration)
		if err != nil {
			return nil, err
		}
		for name, pkg := range pkgs {
			report := CheckDependencyTypes(pkg, AllowedDependencyTypes, DependencyTypeExceptions...)
			merged, ok := out[name]
			if !ok {
				out[name] = report
				continue
			}
			merged.Violations = append(merged.Violations, report.Violations...)
			slices.Sort(merged.Violations)
			merged.Violations = slices.Compact(merged.Violations)
			maps.Copy(merged.Used, report.Used)
			maps.Copy(merged.Excepted, report.Excepted)
			out[name] = merged
		}
	}
	return out, nil
}

func CheckConstructionEntries(pkg *types.Package, platformModules []string, allowed []string) []string {
	d := newDeclaredInputs(pkg, allowed, nil)
	for _, name := range pkg.Scope().Names() {
		obj := pkg.Scope().Lookup(name)
		if !obj.Exported() {
			continue
		}
		if _, isType := obj.(*types.TypeName); isType {
			continue
		}
		sig, ok := obj.Type().Underlying().(*types.Signature)
		if !ok {
			continue
		}
		for v := range sig.Results().Variables() {
			if isModuleObject(v.Type(), platformModules) {
				d.params(name, withoutTestDoubles(sig))
				break
			}
		}
	}
	return d.result().Violations
}

func withoutTestDoubles(sig *types.Signature) *types.Signature {
	var params []*types.Var
	for v := range sig.Params().Variables() {
		t := types.Unalias(v.Type())
		if p, ok := t.(*types.Pointer); ok {
			t = types.Unalias(p.Elem())
		}
		if n, ok := t.(*types.Named); ok && n.Obj().Pkg() != nil && isTestDouble(n.Obj().Pkg().Path()) {
			continue
		}
		params = append(params, v)
	}
	return types.NewSignatureType(nil, nil, nil, types.NewTuple(params...), sig.Results(), false)
}

func isModuleObject(t types.Type, platformModules []string) bool {
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := types.Unalias(t).(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return false
	}
	path := n.Obj().Pkg().Path()
	inModule := strings.HasPrefix(path, modulesPath)
	if rest, ok := strings.CutPrefix(path, platformPath); ok {
		inModule = slices.Contains(platformModules, rest)
	}
	set := types.NewMethodSet(types.NewPointer(n))
	for m := range set.Methods() {
		if m.Obj().Exported() {
			return inModule
		}
	}
	return false
}

func TestKitConstructionProblems(ctx context.Context, root string) ([]string, error) {
	listed, err := decodeList(root, exec.CommandContext(ctx, "go", "list", "-tags", integrationTag, "-export", "-deps", "-json=ImportPath,Export", "./"+testKitDir+"..."))
	if err != nil {
		return nil, err
	}
	imp := listedImporter(token.NewFileSet(), listed)
	var problems []string
	for _, p := range listed {
		if !strings.HasPrefix(p.ImportPath, testKitPath) {
			continue
		}
		pkg, err := imp.Import(p.ImportPath)
		if err != nil {
			return nil, err
		}
		for _, v := range CheckConstructionEntries(pkg, PlatformModules, AllowedDependencyTypes) {
			problems = append(problems, strings.TrimPrefix(p.ImportPath, ModulePath+"/")+"："+v)
		}
	}
	slices.Sort(problems)
	return problems, nil
}

func HTTPTestKitImportProblems(filename string, src []byte) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), filename, src, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	allowed := strings.HasSuffix(filename, "_test.go") && (strings.HasPrefix(filename, "internal/httpapi/") || strings.HasPrefix(filename, "internal/legacy/"))
	var problems []string
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return nil, err
		}
		if path == ModulePath+"/"+httpTestKitDir && !allowed {
			problems = append(problems, fmt.Sprintf("%s：%s 只有 internal/httpapi 與 internal/legacy 的測試可以 import", filename, httpTestKitDir))
		}
	}
	return problems, nil
}

func PackagesWithIntegrationTests(ctx context.Context, root string) ([]Package, error) {
	listed, err := decodeList(root, exec.CommandContext(ctx, "go", "list", "-tags", integrationTag, "-json=ImportPath,Imports,TestImports,XTestImports", "./..."))
	if err != nil {
		return nil, err
	}
	isTestKit := func(path string) bool {
		return strings.HasPrefix(path, testKitPath) || path == ModulePath+"/"+httpTestKitDir || path == ModulePath+"/internal/arch"
	}
	var out []Package
	for _, p := range listed {
		if strings.HasPrefix(p.ImportPath, testKitPath) {
			continue
		}
		imports := slices.DeleteFunc(slices.Concat(p.Imports, p.TestImports, p.XTestImports), isTestKit)
		out = append(out, Package{ImportPath: p.ImportPath, Imports: imports})
	}
	return out, nil
}
