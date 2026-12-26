package arch

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func walkProductionFiles(t *testing.T, root, dir string, visit func(rel string, src []byte)) int {
	t.Helper()
	scanned := 0
	err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.Contains(path, "/testdata/") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if generatedFile(src) {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		scanned++
		visit(filepath.ToSlash(rel), src)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return scanned
}

func TestModulesAreOnlyConstructedByTheAssembly(t *testing.T) {
	root := moduleRoot(t)
	modules := modulesOnDisk(t, root)
	scanned := 0
	for _, top := range []string{"cmd", "internal"} {
		scanned += walkProductionFiles(t, root, top, func(rel string, src []byte) {
			problems, err := ModuleConstructorProblems(rel, src, modules)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range problems {
				t.Error(p)
			}
		})
	}
	if scanned < 300 {
		t.Fatalf("只掃到 %d 個檔：檢查範圍不對", scanned)
	}
}

func TestModuleConstructorProblems(t *testing.T) {
	const imp = "package x\nimport \"" + modulesPath + "low\"\n"
	cases := []struct {
		name, file, src string
		want            int
	}{
		{"app.go 直接建模組", "internal/app/app.go", imp + "var m = low.New(low.Deps{})\n", 1},
		{"httpapitest 直接建模組", "internal/httpapi/httpapitest/modules.go", imp + "var m = low.NewRetention(low.RetentionDeps{})\n", 1},
		{"另一個模組建模組", "internal/modules/high/high.go", imp + "var m = low.NewWorker(low.WorkerDeps{})\n", 1},
		{"窄建構函式", "internal/app/app.go", imp + "var r = low.NewReader(nil, nil)\n", 0},
		{"assembly 可以", "internal/assembly/core.go", imp + "var m = low.New(low.Deps{})\n", 0},
		{"testkit 可以", "internal/testkit/xfixture/x.go", imp + "var m = low.NewSubscriber(low.SubscriberDeps{})\n", 0},
		{"命令列檔案建別的模組", "internal/app/payment.go", imp + "var m = low.New(low.Deps{})\n", 1},
		{"命令列檔案建點名的模組", "internal/app/payment.go", "package x\nimport \"" + modulesPath + "payment\"\nvar m = payment.New(payment.Deps{})\n", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ModuleConstructorProblems(c.file, []byte(c.src), []string{"low", "payment"})
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != c.want {
				t.Fatalf("違規 %v，預期 %d 條", got, c.want)
			}
		})
	}
}

func TestAssemblyLayerCannotSmuggleDependencies(t *testing.T) {
	scanned := walkProductionFiles(t, moduleRoot(t), assemblyDir, func(rel string, src []byte) {
		problems, err := AssemblyFileProblems(rel, src)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range problems {
			t.Error(p)
		}
	})
	if scanned < 4 {
		t.Fatalf("internal/assembly 只掃到 %d 個檔：檢查範圍不對", scanned)
	}
}

func TestAssemblyImportDirection(t *testing.T) {
	m := ModulePath + "/internal/modules/"
	assembly := ModulePath + "/internal/assembly"
	deps := map[string][]string{"low": {}}
	cases := []struct {
		name string
		pkg  Package
		want string
	}{
		{"app 依賴 assembly", Package{ModulePath + "/internal/app", []string{assembly}}, ""},
		{"httpapitest 依賴 assembly", Package{ModulePath + "/internal/httpapi/httpapitest", []string{assembly}}, ""},
		{"assembly 依賴模組與 platform", Package{assembly, []string{m + "low", ModulePath + "/internal/platform/db"}}, ""},
		{"模組依賴 assembly", Package{m + "low", []string{assembly}}, "模組只能依賴 platform"},
		{"platform 依賴 assembly", Package{ModulePath + "/internal/platform/db", []string{assembly}}, "platform 只能依賴 platform"},
		{"httpapi 正式程式依賴 assembly", Package{ModulePath + "/internal/httpapi/rpc", []string{assembly}}, "httpapi 只能依賴"},
		{"legacy 依賴 assembly", Package{ModulePath + "/internal/legacy/accountservice", []string{assembly}}, "legacy 只能依賴"},
		{"命令列工具依賴 assembly", Package{ModulePath + "/cmd/new-module", []string{assembly}}, "能 import internal/assembly"},
		{"assembly 依賴 httpapi", Package{assembly, []string{ModulePath + "/internal/httpapi/rpc"}}, "internal/assembly 只能依賴"},
		{"assembly 依賴 app", Package{assembly, []string{ModulePath + "/internal/app"}}, "internal/assembly 只能依賴"},
		{"assembly 依賴模組內部", Package{assembly, []string{m + "low/internal/store"}}, "internal/assembly 只能依賴"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Check([]Package{c.pkg}, deps, []string{"low"})
			if c.want == "" {
				if len(got) != 0 {
					t.Fatalf("不該違規：%v", got)
				}
				return
			}
			if len(got) != 1 || !strings.Contains(got[0].Rule, c.want) {
				t.Fatalf("violations = %v，預期含 %q", got, c.want)
			}
		})
	}
}
