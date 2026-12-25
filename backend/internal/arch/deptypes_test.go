package arch

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestModuleDependencyTypesAreOnTheAllowList(t *testing.T) {
	root := moduleRoot(t)
	modules := modulesOnDisk(t, root)
	pkgs, err := LoadModuleRoots(t.Context(), root, modules)
	if err != nil {
		t.Fatal(err)
	}
	violations := map[string][]string{}
	used := map[string]bool{}
	excepted := map[string]bool{}
	for _, m := range modules {
		report := CheckDependencyTypes(pkgs[m], PlatformModules, AllowedDependencyTypes, DependencyTypeExceptions...)
		violations[m] = report.Violations
		maps.Copy(excepted, report.Excepted)
		if !slices.Contains(UnconvertedModules, m) {
			for a := range report.Used {
				used[a] = true
			}
		}
	}
	for _, p := range CheckConversionList(violations, UnconvertedModules) {
		t.Error(p)
	}
	for _, p := range CheckAllowedTypesUsed(AllowedDependencyTypes, used) {
		t.Error(p)
	}
	for _, p := range CheckExceptionsUsed(DependencyTypeExceptions, excepted) {
		t.Error(p)
	}
}

func TestConvertedModulesHaveNoUnusedDependencyEdges(t *testing.T) {
	root := moduleRoot(t)
	imports, err := ModuleImports(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	views, err := PublishedViewRefs(root, modulesOnDisk(t, root))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range CheckUnusedEdges(Dependencies, imports, views, UnconvertedModules) {
		t.Error(p)
	}
}

func TestModulePackageVariablesDoNotCollectDependencies(t *testing.T) {
	problems, err := ModulePackageVarAssignments(t.Context(), moduleRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		t.Error(p)
	}
}

func TestOnlyListedFilesBuildModulesFromPorts(t *testing.T) {
	root := moduleRoot(t)
	var users []string
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && d.Name() == "testdata" {
				return fs.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if !strings.HasSuffix(rel, "_test.go") {
				problems, err := TestPortsDeclarationProblems(rel, src)
				if err != nil {
					return err
				}
				for _, p := range problems {
					t.Error(p)
				}
			}
			problems, err := TestDoubleImportProblems(rel, src)
			if err != nil {
				return err
			}
			for _, p := range problems {
				t.Error(p)
			}
			uses, err := UsesTestPorts(rel, src)
			if uses {
				users = append(users, rel)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range CheckTestPortsUsers(users, TestPortsUsers) {
		t.Error(p)
	}
}

func TestAssemblyPackageCannotSmuggleDependencies(t *testing.T) {
	root := moduleRoot(t)
	scanned := 0
	err := filepath.WalkDir(filepath.Join(root, "internal", "app"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		problems, err := AssemblyFileProblems(path, src)
		if err != nil {
			return err
		}
		scanned++
		for _, p := range problems {
			t.Error(p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if scanned < 10 {
		t.Fatalf("internal/app 只掃到 %d 個檔：檢查範圍不對", scanned)
	}
}
