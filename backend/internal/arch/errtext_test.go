package arch

import (
	"encoding/csv"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const errTextInventoryEnv = "ERRTEXT_INVENTORY"

const (
	audienceUser     = "買家賣家"
	audienceAdmin    = "後台"
	audienceShared   = "共用"
	audienceClient   = "client 寫錯"
	audienceInternal = "內部"

	outcomeUser      = "使用者句"
	outcomeStaff     = "staff 句"
	outcomeDeveloper = "開發者訊息"
	outcomeDelete    = "刪除"
)

var errTextContentOnly = []string{
	"backend/internal/modules/notification/internal/registry/",
	"backend/internal/modules/assistant/",
	"backend/internal/modules/procurement/internal/reply/",
	"backend/internal/modules/seller/internal/model/onboarding.go",
	"backend/internal/modules/seller/internal/model/shipping_profile.go",
	"backend/internal/modules/seller/internal/measure/match_review.go",
}

func errTextIsContent(s ErrTextSite) bool {
	if s.Call != "讀取" && s.Call != "uitext.Message" {
		return false
	}
	if s.Func == "(Module).toStoreActionUnavailabilities" || s.Func == "toStoreActionUnavailabilities" {
		return true
	}
	if strings.HasSuffix(s.File, "measure/match_review.go") && !strings.Contains(s.Sentence, "Statement") {
		return false
	}
	return slices.ContainsFunc(errTextContentOnly, func(prefix string) bool { return strings.HasPrefix(s.File, prefix) })
}

var errTextColumns = []string{"端", "檔案:行", "函式", "欄位", "呼叫", "句子", "來源型態", "受眾", "去向", "判斷理由", "所屬步驟"}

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

func TestErrTextInventory(t *testing.T) {
	root := moduleRoot(t)
	fset := token.NewFileSet()
	res := AnalyzeErrText(fset, filepath.Dir(root), loadErrTextPackages(t, fset))
	if len(res.Sites) < 1000 || res.Constructs < 1000 {
		t.Fatalf("只掃到 %d 列、%d 個 apperr 建構呼叫：檢查範圍不對", len(res.Sites), res.Constructs)
	}
	out := os.Getenv(errTextInventoryEnv)
	if out == "" {
		return
	}
	writeErrTextInventory(t, out, res, errTextAudiences(t, filepath.Dir(root), res))
	t.Logf("%d 列、%d 個 apperr 建構呼叫 → %s", len(res.Sites), res.Constructs, out)
}

var (
	protoService = regexp.MustCompile(`(?m)^service\s+(\w+)`)
	protoRPC     = regexp.MustCompile(`(?m)^\s*rpc\s+\w+\(\s*([\w.]+)\s*\)`)
)

func requestAudiences(t *testing.T, repo string) map[string]map[string]bool {
	t.Helper()
	out := map[string]map[string]bool{}
	err := filepath.WalkDir(filepath.Join(repo, "api", "hawkr"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".proto") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		services := protoService.FindAllSubmatchIndex(src, -1)
		for i, s := range services {
			end := len(src)
			if i+1 < len(services) {
				end = services[i+1][0]
			}
			audience := audienceUser
			if strings.HasSuffix(string(src[s[2]:s[3]]), "AdminService") {
				audience = audienceAdmin
			}
			for _, m := range protoRPC.FindAllSubmatch(src[s[0]:end], -1) {
				name := string(m[1])
				name = name[strings.LastIndex(name, ".")+1:]
				if out[name] == nil {
					out[name] = map[string]bool{}
				}
				out[name][audience] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) < 100 {
		t.Fatalf("proto 只讀到 %d 個 request", len(out))
	}
	return out
}

func errTextAudiences(t *testing.T, repo string, res ErrTextResult) map[string]string {
	t.Helper()
	requests := requestAudiences(t, repo)
	roots := map[string][]string{}
	for _, f := range res.Funcs {
		switch {
		case f.Request != "":
			for a := range requests[f.Request] {
				roots[a] = append(roots[a], f.Node)
			}
		case strings.Contains(f.Package, "/cmd/") || f.JobEntry || f.Name == "Work" || strings.Contains(strings.ToLower(f.File), "webhook"):
			roots[audienceInternal] = append(roots[audienceInternal], f.Node)
		case f.HTTPEntry && strings.Contains(f.Package, "/internal/httpapi"):
			a := audienceUser
			if strings.Contains(filepath.Base(f.File), "admin") {
				a = audienceAdmin
			}
			roots[a] = append(roots[a], f.Node)
		}
	}
	reached := map[string]map[string]bool{}
	for audience, queue := range roots {
		seen := map[string]bool{}
		queue = slices.Clone(queue)
		for len(queue) > 0 {
			n := queue[0]
			queue = queue[1:]
			if seen[n] {
				continue
			}
			seen[n] = true
			if sig, ok := strings.CutPrefix(n, "介面 "); ok {
				queue = append(queue, res.Methods[sig]...)
				continue
			}
			for to := range res.Edges[n] {
				queue = append(queue, to)
			}
		}
		reached[audience] = seen
	}
	out := map[string]string{}
	for _, s := range res.Sites {
		user, admin := reached[audienceUser][s.Node], reached[audienceAdmin][s.Node]
		switch {
		case user && admin:
			out[s.Node] = audienceShared
		case user:
			out[s.Node] = audienceUser
		case admin:
			out[s.Node] = audienceAdmin
		case reached[audienceInternal][s.Node]:
			out[s.Node] = audienceInternal
		}
	}
	return out
}

func errTextStep(file string) string {
	parts := strings.Split(file, "/")
	if len(parts) > 3 && parts[1] == "internal" && parts[2] == "modules" {
		switch parts[3] {
		case "content":
			return "2"
		case "social", "moderation", "im", "review", "crm", "cart", "catalog", "coupon", "accountsuspension", "assistant":
			return "3"
		case "seller":
			return "4"
		case "payment", "buyer", "identity", "ordering":
			return "5"
		case "procurement", "notification", "delegation", "offboarding", "accountdeletion", "discovery", "media", "reviewqueue", "imageai":
			return "6"
		}
		return "未列"
	}
	if strings.HasPrefix(file, "backend/internal/platform/apperr/") || strings.HasPrefix(file, "backend/internal/platform/uitext/") || strings.HasPrefix(file, "backend/internal/httpapi/rpc/errors.go") || file == "backend/internal/httpapi/session.go" {
		return "2"
	}
	return "7"
}

func errTextDefault(s ErrTextSite, audience string) (string, string) {
	staff := audience == audienceAdmin
	switch {
	case s.Reasoned || s.Call == "rpc.Error" || s.Source == errTextDeveloper:
		return audience, outcomeDeveloper
	case audience == audienceInternal && s.Source != errTextCatalog && s.Source != errTextDotText:
		return audience, outcomeDeveloper
	case audience == "":
		return audience, ""
	case staff:
		return audience, outcomeStaff
	}
	return audience, outcomeUser
}

func errTextRowKey(row []string, seen map[string]int) string {
	file, _, _ := strings.Cut(row[1], ":")
	key := strings.Join([]string{row[0], file, row[2], row[3], row[4], row[5], row[6]}, "\x00")
	seen[key]++
	return key + "\x00" + strconv.Itoa(seen[key])
}

func writeErrTextInventory(t *testing.T, path string, res ErrTextResult, audiences map[string]string) {
	t.Helper()
	var others [][]string
	judged := map[string][]string{}
	f, err := os.Open(path)
	switch {
	case err == nil:
		rows, err := csv.NewReader(f).ReadAll()
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]int{}
		for i, row := range rows {
			switch {
			case i == 0:
			case row[0] != "backend":
				others = append(others, row)
			default:
				if key := errTextRowKey(row, seen); row[9] != "" {
					judged[key] = row
				}
			}
		}
	case !errors.Is(err, os.ErrNotExist):
		t.Fatal(err)
	}
	rows := [][]string{errTextColumns}
	seen := map[string]int{}
	for _, s := range res.Sites {
		if errTextIsContent(s) {
			continue
		}
		audience, outcome := errTextDefault(s, audiences[s.Node])
		row := []string{"backend", s.File + ":" + strconv.Itoa(s.Line), s.Func, s.Field, s.Call, s.Sentence, s.Source, audience, outcome, "", errTextStep(s.File)}
		key := errTextRowKey(row, seen)
		if old, ok := judged[key]; ok {
			row[7], row[8], row[9] = old[7], old[8], old[9]
			delete(judged, key)
		}
		rows = append(rows, row)
	}
	for key := range judged {
		t.Logf("判斷沒有對上任何列：%q", key)
	}
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := csv.NewWriter(out)
	if err := w.WriteAll(append(rows, others...)); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAnalyzeErrTextFollowsWrappersAndVariables(t *testing.T) {
	sources := listSources(t)
	fset := token.NewFileSet()
	src := `package x

import (
	"fmt"

	"` + ModulePath + `/internal/platform/apperr"
	"` + ModulePath + `/internal/platform/uitext"
)

func invalid(message string) error { return apperr.InvalidInput("%s", message) }

func twice(message string) error { return invalid(message) }

func f(m uitext.Message, cond bool) {
	_ = apperr.InvalidInput("直接句")
	_ = twice("包裝句")
	s := "甲"
	if cond {
		s = "乙"
	}
	_ = apperr.NotFound("%s", s)
	_ = apperr.NotFound(fmt.Sprintf("第 %d 個", 1))
	_ = apperr.NotFound("%s", m.Text)
	_ = apperr.NotFound("%s", m)
	_ = apperr.NotFound("english only")
	_ = apperr.NotFound("with reason").WithReason(apperr.ReasonVersionConflict)
	_ = uitext.Message{Text: "字面值", Locale: uitext.ZhTW}
	_ = apperr.FieldViolation{Field: "name", Message: "欄位句"}
}
`
	file, err := parser.ParseFile(fset, "/x/x.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	info, err := checkTypes(fset, exportImporter(fset, sources), "x", []*ast.File{file}, false)
	if err != nil {
		t.Fatal(err)
	}
	res := AnalyzeErrText(fset, "/x", []*ErrTextPackage{{Path: "x", Files: []*ast.File{file}, Info: info, Generated: map[*ast.File]bool{}}})
	var got []string
	for _, s := range res.Sites {
		got = append(got, s.Source+" "+s.Sentence)
	}
	want := []string{
		"轉送 〈參數 message〉",
		"轉送 〈參數 message〉",
		"直接 直接句",
		"包裝函式 包裝句",
		"變數 甲",
		"變數 乙",
		"直接 第 %d 個",
		".Text 〈目錄句 m〉",
		"已用目錄或 Reason 〈目錄句 m〉",
		"純英文開發者訊息 english only",
		"已用目錄或 Reason with reason",
		"Message 字面值 字面值",
		"直接 欄位句",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("得到 %q，預期 %q", got, want)
	}
}
