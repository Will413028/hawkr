package arch

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadErrTextPackages(t *testing.T, fset *token.FileSet) []*ErrTextPackage {
	t.Helper()
	sources := listSources(t)
	imp := exportImporter(fset, sources)
	var out []*ErrTextPackage
	for _, p := range sources {
		if p.DepOnly || !strings.HasPrefix(p.ImportPath, ModulePath+"/") {
			continue
		}
		pkg := &ErrTextPackage{Path: p.ImportPath, Generated: map[*ast.File]bool{}}
		for _, name := range append(append([]string{}, p.GoFiles...), p.CgoFiles...) {
			src, err := os.ReadFile(filepath.Join(p.Dir, name))
			if err != nil {
				t.Fatal(err)
			}
			f, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), src, parser.ParseComments)
			if err != nil {
				t.Fatal(err)
			}
			pkg.Files = append(pkg.Files, f)
			pkg.Generated[f] = generatedFile(src)
		}
		info, err := checkTypes(fset, imp, p.ImportPath, pkg.Files, len(p.CgoFiles) > 0)
		if err != nil {
			t.Fatalf("%s 型別檢查失敗：%v", p.ImportPath, err)
		}
		pkg.Info = info
		out = append(out, pkg)
	}
	return out
}

func TestUserErrorSentencesComeOnlyFromTheCatalog(t *testing.T) {
	root := moduleRoot(t)
	fset := token.NewFileSet()
	res := AnalyzeErrText(fset, filepath.Dir(root), loadErrTextPackages(t, fset))
	if res.Entries < 1000 {
		t.Fatalf("只掃到 %d 個錯誤入口：檢查範圍不對", res.Entries)
	}
	for _, v := range res.Violations {
		t.Error(v)
	}
}

func errTextSource(body string) string {
	return `package x

import (
	"errors"
	"fmt"

	"connectrpc.com/connect"

	"` + ModulePath + `/internal/httpapi/rpc"
	"` + ModulePath + `/internal/platform/apperr"
	"` + ModulePath + `/internal/platform/uitext"
)

const sentence = "甲"

var (
	_ = errors.New
	_ = fmt.Sprintf
	_ = connect.NewError
	_ = rpc.DeveloperError
	_ = apperr.ForUser
	_ uitext.Message
)

` + body
}

func analyzeErrTextSource(t *testing.T, body string) []string {
	t.Helper()
	sources := listSources(t)
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "/x/p/x.go", errTextSource(body), 0)
	if err != nil {
		t.Fatal(err)
	}
	info, err := checkTypes(fset, exportImporter(fset, sources), "x", []*ast.File{file}, false)
	if err != nil {
		t.Fatal(err)
	}
	pkg := &ErrTextPackage{Path: "x", Files: []*ast.File{file}, Info: info, Generated: map[*ast.File]bool{}}
	return AnalyzeErrText(fset, "/x", []*ErrTextPackage{pkg}).Violations
}

func TestErrTextForbidsUserSentencesInDeveloperEntries(t *testing.T) {
	cases := map[string]string{
		"漢字字面值":            `func f() { _ = apperr.DeveloperOnly(apperr.KindNotFound, "找不到") }`,
		"漢字常數":             `func f() { _ = rpc.DeveloperError(1, sentence) }`,
		"英文前綴加漢字引數":        `func f() { _ = apperr.DeveloperOnly(apperr.KindNotFound, fmt.Sprintf("missing %s", sentence)) }`,
		"欄位違規帶漢字":          `func f() { _ = apperr.DeveloperViolation("a", "必填") }`,
		"欄位錯誤帶漢字":          `func f() { _ = rpc.DeveloperFieldError("a", "必填") }`,
		"connect 錯誤帶漢字":    `func f() { _ = connect.NewError(connect.CodeInternal, errors.New("找不到")) }`,
		"connect 錯誤配格式化漢字": `func f() { _ = connect.NewError(connect.CodeInternal, fmt.Errorf("讀取 %d", 1)) }`,
		"目錄句轉成字串":          `func f(m uitext.Message) { _ = apperr.DeveloperOnly(apperr.KindNotFound, m.String()) }`,
		"讀出錯誤訊息再轉送":        `func f(e *apperr.Error) { _ = apperr.DeveloperOnly(apperr.KindNotFound, e.DeveloperMessage()) }`,
		"英文前綴加錯誤訊息":        `func f(e *apperr.Error) { _ = apperr.DeveloperOnly(apperr.KindNotFound, "bad "+e.DeveloperMessage()) }`,
		"讀出欄位訊息再轉送":        `func f(v apperr.FieldViolation) { _ = rpc.DeveloperFieldError("a", v.DeveloperMessage()) }`,
		"套件層變數帶漢字":         `var broken = apperr.DeveloperOnly(apperr.KindNotFound, "找不到")`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if got := analyzeErrTextSource(t, body); len(got) != 1 {
				t.Errorf("violations = %v，預期 1 筆", got)
			}
		})
	}
}

func TestErrTextAllowsTheCatalogAndEnglishDeveloperMessages(t *testing.T) {
	const body = `func f(m uitext.Message, err error) { _ = apperr.DeveloperOnly(apperr.KindNotFound, "bad "+fmt.Sprintf("%d", 1)+err.Error()); _ = apperr.ForUser(apperr.KindNotFound, m); _ = rpc.DeveloperFieldError("id", "id is invalid"); _ = connect.NewError(connect.CodeInternal, err) }`
	if got := analyzeErrTextSource(t, body); len(got) != 0 {
		t.Errorf("violations = %v", got)
	}
}

var uitextConstructorRules = []RestrictedPackageCalls{
	{
		ImportPath: ModulePath + "/internal/platform/uitext",
		Names:      []string{"CatalogMessage"},
		Why:        "只有生成檔可以呼叫",
	},
	{
		ImportPath:  ModulePath + "/internal/platform/uitext",
		Names:       []string{"StoredContent"},
		AllowedDirs: []string{"internal/modules/notification/internal/registry"},
		Why:         "只有公告 registry 可以呼叫",
	},
	{
		ImportPath: ModulePath + "/internal/platform/uitext",
		Names:      []string{"TestMessage"},
		Why:        "只有測試可以呼叫",
	},
}

func checkUitextConstructors(filename string, src []byte) ([]string, error) {
	var out []string
	for _, rule := range uitextConstructorRules {
		if rule.Names[0] == "CatalogMessage" && generatedFile(src) {
			continue
		}
		res, err := CheckRestrictedPackageCalls(filename, src, rule)
		if err != nil {
			return nil, err
		}
		out = append(out, res.Violations...)
	}
	return out, nil
}

func TestUitextMessagesAreBuiltOnlyByTheirOwners(t *testing.T) {
	root := moduleRoot(t)
	scanned := 0
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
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
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			violations, err := checkUitextConstructors(filepath.ToSlash(rel), src)
			if err != nil {
				return err
			}
			scanned++
			for _, v := range violations {
				t.Error(v)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if scanned < 300 {
		t.Fatalf("只掃到 %d 個檔：檢查範圍不對", scanned)
	}
}

func TestUitextConstructorRules(t *testing.T) {
	const imp = "package x\nimport \"" + ModulePath + "/internal/platform/uitext\"\n"
	const generated = "// Code generated by x; DO NOT EDIT.\n"
	cases := []struct {
		name, file, src string
		want            int
	}{
		{"生產程式自建測試訊息", "internal/modules/seller/x.go", imp + "func f() { _ = uitext.TestMessage(uitext.ZhTW, \"a\") }", 1},
		{"公告以外建立資料庫訊息", "internal/modules/seller/x.go", imp + "func f() { _ = uitext.StoredContent(uitext.ZhTW, \"a\") }", 1},
		{"公告建立資料庫訊息", "internal/modules/notification/internal/registry/x.go", imp + "func f() { _ = uitext.StoredContent(uitext.EN, \"a\") }", 0},
		{"手寫程式建立目錄句", "internal/modules/seller/x.go", imp + "func f() { _ = uitext.CatalogMessage(\"k\", uitext.ZhTW, \"a\") }", 1},
		{"公告也不能建立目錄句", "internal/modules/notification/internal/registry/x.go", imp + "func f() { _ = uitext.CatalogMessage(\"k\", uitext.ZhTW, \"a\") }", 1},
		{"把建立函式當值傳", "internal/modules/seller/x.go", imp + "var build = uitext.CatalogMessage", 1},
		{"生成檔建立目錄句", "internal/modules/seller/internal/text/x.go", generated + imp + "func f() { _ = uitext.CatalogMessage(\"k\", uitext.ZhTW, \"a\") }", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := checkUitextConstructors(c.file, []byte(c.src))
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != c.want {
				t.Fatalf("違規 %d 處，預期 %d：%v", len(got), c.want, got)
			}
		})
	}
}

func TestUserSentencesCannotBeWrittenAsStrings(t *testing.T) {
	sources := listSources(t)
	cases := []struct {
		name string
		body string
		want string
	}{
		{"對照：目錄型別與讀取方法", `func f(e *apperr.Error, m uitext.Message) { _ = apperr.ForUser(apperr.KindNotFound, m); _ = apperr.UserViolation("a", m); _ = rpc.UserError(connect.CodeNotFound, m); _ = rpc.UserFieldError("a", m); _ = e.DeveloperMessage() }`, ""},
		{"字串傳給 apperr.ForUser", `func f() { _ = apperr.ForUser(apperr.KindNotFound, sentence) }`, "cannot use sentence"},
		{"字串傳給 apperr.UserViolation", `func f() { _ = apperr.UserViolation("a", sentence) }`, "cannot use sentence"},
		{"字串傳給 rpc.UserError", `func f() { _ = rpc.UserError(connect.CodeNotFound, sentence) }`, "cannot use sentence"},
		{"字串傳給 rpc.UserFieldError", `func f() { _ = rpc.UserFieldError("a", sentence) }`, "cannot use sentence"},
		{"在別的套件手寫 Message", `func f() { _ = uitext.Message{Text: "甲"} }`, "unknown field Text"},
		{"指定錯誤的訊息方法", `func f(e *apperr.Error) { e.DeveloperMessage = nil }`, "cannot assign to e.DeveloperMessage"},
		{"指定錯誤的訊息欄位", `func f(e *apperr.Error) { e.developer = sentence }`, "e.developer undefined"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, "/x/x.go", errTextSource(c.body), 0)
			if err != nil {
				t.Fatal(err)
			}
			_, err = checkTypes(fset, exportImporter(fset, sources), "x", []*ast.File{file}, false)
			switch {
			case c.want == "" && err != nil:
				t.Fatalf("對照案例要能通過型別檢查：%v", err)
			case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
				t.Fatalf("型別錯誤 = %v，預期含 %q", err, c.want)
			}
		})
	}
}
