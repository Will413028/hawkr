package arch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFixtureModule(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	files["go.mod"] = "module " + ModulePath + "\n\ngo 1.25\n"
	for name, src := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

const fixtureModule = "package x\n\ntype Module struct{ n *int }\n\nfunc (*Module) Do() {}\n\ntype Deps struct{}\n\nfunc New(Deps) *Module { return &Module{} }\n"

func TestModuleDependencyTypesAreCheckedUnderTheIntegrationTag(t *testing.T) {
	root := writeFixtureModule(t, map[string]string{
		"internal/modules/x/x.go":         fixtureModule,
		"internal/modules/x/testports.go": "//go:build integration\n\npackage x\n\ntype Ports struct{ Store interface{ Get() int } }\n\nfunc NewWithPorts(Ports) *Module { return &Module{} }\n",
	})
	reports, err := ModuleDependencyTypeReports(t.Context(), root, []string{"x"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := reports["x"].Violations; len(got) == 0 || !strings.Contains(strings.Join(got, "\n"), "Store") {
		t.Fatalf("integration 標籤下收介面的建構入口沒被抓到：%q", got)
	}
}

func TestPlatformModulesAreCheckedAsRoots(t *testing.T) {
	root := writeFixtureModule(t, map[string]string{
		"internal/modules/x/x.go":  fixtureModule,
		"internal/platform/p/p.go": "package p\n\nfunc New(s interface{ Get() int }) {}\n",
	})
	reports, err := ModuleDependencyTypeReports(t.Context(), root, []string{"x"}, []string{"p"})
	if err != nil {
		t.Fatal(err)
	}
	if got := reports["p"].Violations; len(got) != 1 || !strings.HasPrefix(got[0], "p.New(s)：") {
		t.Fatalf("平台套件的介面參數沒被抓到：%q", got)
	}
}

func TestTestKitsCannotBuildModulesFromInterfaces(t *testing.T) {
	for name, c := range map[string]struct {
		src  string
		want bool
	}{
		"收介面":     {"func Build(s interface{ Get() int }) *x.Module { return nil }", true},
		"收裝介面的結構": {"type Fakes struct{ Store interface{ Get() int } }\n\nfunc Build(Fakes) *x.Module { return nil }", true},
		"函式變數":    {"var Build = func(interface{ Get() int }) *x.Module { return nil }", true},
		"只收具體型別":  {"func Build(x.Deps) *x.Module { return x.New(x.Deps{}) }", false},
		"不建模組":    {"func Read(interface{ Get() int }) int { return 0 }\n\nvar _ = x.New", false},
	} {
		imports := "import \"" + modulesPath + "x\""
		if strings.Contains(c.src, "xtest.") {
			imports += "\nimport \"" + modulesPath + "x/xtest\""
		}
		root := writeFixtureModule(t, map[string]string{
			"internal/modules/x/xtest/x.go":  "package xtest\n\ntype Store struct{ Backend interface{ Get() int } }\n",
			"internal/modules/x/x.go":        fixtureModule,
			"internal/testkit/yfixture/y.go": "//go:build integration\n\npackage yfixture\n\n" + imports + "\n\n" + c.src + "\n",
		})
		got, err := TestKitConstructionProblems(t.Context(), root)
		if err != nil {
			t.Fatal(err)
		}
		if (len(got) != 0) != c.want {
			t.Errorf("%s：problems = %q", name, got)
		}
	}
}

func TestHTTPTestKitIsImportedOnlyByHTTPAndLegacyTests(t *testing.T) {
	const src = "package x\n\nimport _ \"" + ModulePath + "/" + httpTestKitDir + "\"\n"
	for name, c := range map[string]struct {
		file string
		want bool
	}{
		"httpapi 的測試":   {"internal/httpapi/seller/x_test.go", false},
		"legacy 的測試":    {"internal/legacy/sellerserver/x_test.go", false},
		"httpapi 的正式程式": {"internal/httpapi/seller/x.go", true},
		"legacy 的正式程式":  {"internal/legacy/sellerserver/x.go", true},
		"app 的測試":       {"internal/app/x_test.go", true},
		"模組的測試":         {"internal/modules/seller/x_test.go", true},
		"testkit":       {"internal/testkit/sellerfixture/x.go", true},
	} {
		got, err := HTTPTestKitImportProblems(c.file, []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		if (len(got) != 0) != c.want {
			t.Errorf("%s：problems = %q", name, got)
		}
	}
}
