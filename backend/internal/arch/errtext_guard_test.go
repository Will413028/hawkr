package arch

import (
	"go/ast"
	"go/parser"
	"go/token"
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
	_ = rpc.Error
	_ = apperr.ForUser
	_ uitext.Message
)

` + body
}

func analyzeErrTextSource(t *testing.T, dir string, generated bool, body string) []string {
	t.Helper()
	sources := listSources(t)
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "/x/"+dir+"/x.go", errTextSource(body), 0)
	if err != nil {
		t.Fatal(err)
	}
	info, err := checkTypes(fset, exportImporter(fset, sources), "x", []*ast.File{file}, false)
	if err != nil {
		t.Fatal(err)
	}
	pkg := &ErrTextPackage{Path: "x", Files: []*ast.File{file}, Info: info, Generated: map[*ast.File]bool{file: generated}}
	return AnalyzeErrText(fset, "/x", []*ErrTextPackage{pkg}).Violations
}

func TestErrTextForbidsUserSentencesInDeveloperEntries(t *testing.T) {
	cases := map[string]string{
		"漢字字面值":         `func f() { _ = apperr.DeveloperOnly(apperr.KindNotFound, "找不到") }`,
		"變數帶漢字":         `func f() { s := "找不到"; _ = rpc.DeveloperError(1, s) }`,
		"包裝函式帶漢字":       `func w(m string) error { return apperr.DeveloperOnly(apperr.KindNotFound, m) }; func f() { _ = w("找不到") }`,
		"兩層包裝":          `func w(m string) error { return apperr.DeveloperOnly(apperr.KindNotFound, m) }; func u(m string) error { return w(m) }; func f() { _ = u("找不到") }`,
		"格式化帶入漢字":       `func f() { _ = apperr.DeveloperOnly(apperr.KindNotFound, fmt.Sprintf("%s", sentence)) }`,
		"欄位違規帶漢字":       `func f() { _ = apperr.DeveloperViolation("a", "必填") }`,
		"傳輸層錯誤帶漢字":      `func f() { _ = rpc.Error(connect.CodeInternal, "找不到") }`,
		"connect 錯誤帶漢字": `func f() { _ = connect.NewError(connect.CodeInternal, errors.New("找不到")) }`,
		"目錄句轉成字串":       `func f(m uitext.Message) { _ = apperr.DeveloperOnly(apperr.KindNotFound, m.String()) }`,
		"讀出錯誤訊息再轉送":     `func f(e *apperr.Error) { _ = apperr.DeveloperOnly(apperr.KindNotFound, e.Message()) }`,
		"錯誤訊息串接後轉送":     `func f(e *apperr.Error) { _ = apperr.DeveloperOnly(apperr.KindNotFound, "bad "+e.Message()) }`,
		"讀出欄位訊息再轉送":     `func f(v apperr.FieldViolation) { _ = rpc.DeveloperFieldError("a", v.Message()) }`,
		"生產程式自建測試訊息":    `func f() { _ = uitext.TestMessage(uitext.ZhTW, sentence) }`,
		"公告以外建立資料庫訊息":   `func f(s string) { _ = uitext.StoredContent(uitext.ZhTW, s) }`,
		"手寫程式建立目錄句":     `func f() { _ = uitext.CatalogMessage(uitext.ZhTW, sentence) }`,
		"把建立函式當值傳":      `var build = uitext.CatalogMessage`,
		"套件層變數帶漢字":      `var broken = apperr.DeveloperOnly(apperr.KindNotFound, "找不到")`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if got := analyzeErrTextSource(t, "p", false, body); len(got) != 1 {
				t.Errorf("violations = %v，預期 1 筆", got)
			}
		})
	}
}

func TestErrTextAllowsTheCatalogAndEnglishDeveloperMessages(t *testing.T) {
	cases := []struct {
		name      string
		dir       string
		generated bool
		body      string
	}{
		{"英文開發者訊息", "p", false, `func w(m string) error { return apperr.DeveloperOnly(apperr.KindNotFound, m) }; func f(m uitext.Message) { _ = w("bad " + fmt.Sprintf("%d", 1)); _ = apperr.ForUser(apperr.KindNotFound, m); _ = rpc.DeveloperFieldError("id", "id is invalid") }`},
		{"生成檔建立目錄句", "p", true, `func f() { _ = uitext.CatalogMessage(uitext.ZhTW, sentence) }`},
		{"公告建立資料庫訊息", errTextRegistry, false, `func f(s string) { _ = uitext.StoredContent(uitext.EN, s) }`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := analyzeErrTextSource(t, c.dir, c.generated, c.body); len(got) != 0 {
				t.Errorf("violations = %v", got)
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
		{"對照：目錄型別與讀取方法", `func f(e *apperr.Error, m uitext.Message) { _ = apperr.ForUser(apperr.KindNotFound, m); _ = apperr.UserViolation("a", m); _ = rpc.UserError(connect.CodeNotFound, m); _ = rpc.UserFieldError("a", m); _ = e.Message() }`, ""},
		{"字串傳給 apperr.ForUser", `func f() { _ = apperr.ForUser(apperr.KindNotFound, sentence) }`, "cannot use sentence"},
		{"字串傳給 apperr.UserViolation", `func f() { _ = apperr.UserViolation("a", sentence) }`, "cannot use sentence"},
		{"字串傳給 rpc.UserError", `func f() { _ = rpc.UserError(connect.CodeNotFound, sentence) }`, "cannot use sentence"},
		{"字串傳給 rpc.UserFieldError", `func f() { _ = rpc.UserFieldError("a", sentence) }`, "cannot use sentence"},
		{"在別的套件手寫 Message", `func f() { _ = uitext.Message{Text: "甲"} }`, "unknown field Text"},
		{"指定錯誤的訊息方法", `func f(e *apperr.Error) { e.Message = nil }`, "cannot assign to e.Message"},
		{"指定錯誤的訊息欄位", `func f(e *apperr.Error) { e.message = sentence }`, "unexported field message"},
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
