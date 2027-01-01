package arch

import (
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

var deactivationEvents = []string{"BuyerDeletionRequested", "BuyerDeleted", "AccountDeleted"}

var deactivationCalls = []string{"EnqueueHide", "MarkAuthorInactive", "VoidBuyerVouchers", "PurgeTokensOnAccountDeleted", "deleteAccountTokens", "MarkBuyerDeleted", "StopBuyer", "EnqueueCloseDeletedAccount"}

var deactivationNotices = map[string]string{"notification": "Accept"}

var deactivationDestroys = regexp.MustCompile(`^(?i:delete|clear|cancel|erase|purge|scrub|remove|anonymize)`)

var deactivationPublisherCalls = []string{"DeleteSessionsOfAccount", "DeleteAccountRoles", "DeleteAccount"}

func deactivationPublishers(filename string, src []byte) (publishers int, violations []string, err error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return 0, nil, err
	}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		publishes := false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if lit, ok := n.(*ast.CompositeLit); ok && slices.Contains(deactivationEvents, typeName(lit.Type)) {
				publishes = true
			}
			return true
		})
		if !publishes {
			continue
		}
		publishers++
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if name := typeName(call.Fun); deactivationDestroys.MatchString(name) && !slices.Contains(deactivationPublisherCalls, name) {
				violations = append(violations, fset.Position(call.Pos()).String()+"：發布停用事件的路徑不能清資料（只有登入憑證與帳號停用標記例外），這裡呼叫了 "+name)
			}
			return true
		})
	}
	return publishers, violations, nil
}

func TestDeactivationPublishersDestroyOnlyCredentials(t *testing.T) {
	root := moduleRoot(t)
	seen := 0
	for _, module := range moduleNames(t, root) {
		moduleSources(t, root, module, func(path string, src []byte) {
			if !strings.HasSuffix(path, ".go") {
				return
			}
			n, violations, err := deactivationPublishers(path, src)
			if err != nil {
				t.Fatal(err)
			}
			seen += n
			for _, v := range violations {
				t.Error(v)
			}
		})
	}
	if seen < 3 {
		t.Fatalf("只找到 %d 個發布停用事件的函式：檢查範圍不對", seen)
	}
}

func TestDeactivationPublisherGuardFlagsDataRemoval(t *testing.T) {
	cases := []struct {
		name, body string
		want       int
	}{
		{"只發事件與撤登入", "q.DeleteSessionsOfAccount(ctx, 1); q.DeleteAccountRoles(ctx, 1); publish(buyer.BuyerDeleted{})", 0},
		{"順手刪補貨訂閱", "s.CancelRestock(ctx, 1); publish(model.BuyerDeleted{})", 1},
		{"順手刪列", "q.DeleteAddresses(ctx, 1); publish(identity.AccountDeleted{})", 1},
		{"不發停用事件不管", "q.DeleteAddresses(ctx, 1); publish(model.BuyerErasable{})", 0},
	}
	for _, c := range cases {
		_, violations, err := deactivationPublishers("x.go", []byte("package x\n\nfunc f() { "+c.body+" }\n"))
		if err != nil || len(violations) != c.want {
			t.Errorf("%s：違規 %d 筆 err=%v，預期 %d：%v", c.name, len(violations), err, c.want, violations)
		}
	}
}

var hidingModules = []string{"im", "review", "social"}

func deactivationHandlers(filename string, src []byte) (handlers int, violations []string, err error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return 0, nil, err
	}
	ast.Inspect(f, func(n ast.Node) bool {
		var ft *ast.FuncType
		var body *ast.BlockStmt
		switch v := n.(type) {
		case *ast.FuncDecl:
			ft, body = v.Type, v.Body
		case *ast.FuncLit:
			ft, body = v.Type, v.Body
		default:
			return true
		}
		if body == nil || !slices.ContainsFunc(ft.Params.List, func(p *ast.Field) bool { return slices.Contains(deactivationEvents, typeName(p.Type)) }) {
			return true
		}
		handlers++
		ast.Inspect(body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			name := typeName(call.Fun)
			if !slices.Contains(deactivationCalls, name) {
				violations = append(violations, fset.Position(call.Pos()).String()+"：停用事件的訂閱者只能隱藏與停用（"+strings.Join(deactivationCalls, "、")+"），這裡呼叫了 "+name)
			}
			return true
		})
		return true
	})
	return handlers, violations, nil
}

func typeName(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		return v.Sel.Name
	case *ast.StarExpr:
		return typeName(v.X)
	}
	return ""
}

var deactivatedViews = regexp.MustCompile(`pub_(inactive|closed)_buyers`)

var sqlcName = regexp.MustCompile(`(?m)^-- name: (\w+) `)

var hideSweepFiles = []string{"modules/im/internal/purge/hide_sweep.go", "modules/review/internal/purge/hide_sweep.go", "modules/procurement/internal/retention/hide_sweep.go"}

var hideSweepCalls = []string{"EnqueueHide", "EnqueuePages", "FromSlice", "InTx", "SweepHide", "SweepOpts", "UUID", "len", "q"}

var writingSQL = regexp.MustCompile(`(?i)\b(DELETE|UPDATE|INSERT|TRUNCATE|MERGE)\b`)

func hideSweepViolations(filename string, src []byte, listings []string) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return nil, err
	}
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		if v, ok := n.(*ast.CallExpr); ok {
			fun := v.Fun
			if generic, ok := fun.(*ast.IndexExpr); ok {
				fun = generic.X
			}
			if name := typeName(fun); !slices.Contains(hideSweepCalls, name) && !slices.Contains(listings, name) {
				out = append(out, fset.Position(v.Pos()).String()+"：隱藏補跑只能列出停用的作者並排隱藏工作，不能呼叫 "+name)
			}
		}
		return true
	})
	return out, nil
}

func readOnlyListings(sql string) []string {
	var out []string
	marks := sqlcName.FindAllStringSubmatchIndex(sql, -1)
	for i, m := range marks {
		end := len(sql)
		if i+1 < len(marks) {
			end = marks[i+1][0]
		}
		if body := sql[m[1]:end]; deactivatedViews.MatchString(body) && !writingSQL.MatchString(body) {
			out = append(out, sql[m[2]:m[3]])
		}
	}
	return out
}

func queriesReadingDeactivatedBuyers(sql string) []string {
	var out []string
	marks := sqlcName.FindAllStringSubmatchIndex(sql, -1)
	for i, m := range marks {
		end := len(sql)
		if i+1 < len(marks) {
			end = marks[i+1][0]
		}
		if deactivatedViews.MatchString(sql[m[1]:end]) {
			out = append(out, sql[m[2]:m[3]])
		}
	}
	return out
}

func clearingReads(filename string, src []byte, queries []string) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return nil, err
	}
	dir := filepath.Base(filepath.Dir(filename))
	clearingFile := dir == "purge" || dir == "deletion" || dir == "retention" || dir == "erasure"
	var out []string
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !clearingFile && (!ok || !strings.Contains(strings.ToLower(fn.Name.Name), "sweep")) {
			continue
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.CallExpr:
				if slices.Contains(queries, typeName(v.Fun)) {
					out = append(out, fset.Position(v.Pos()).String()+"：清除與補清只能讀 buyer.pub_erasable_buyers()，這裡呼叫了 "+typeName(v.Fun))
				}
			case *ast.BasicLit:
				if s, err := strconv.Unquote(v.Value); err == nil && deactivatedViews.MatchString(s) {
					out = append(out, fset.Position(v.Pos()).String()+"：清除與補清只能讀 buyer.pub_erasable_buyers()")
				}
			}
			return true
		})
	}
	return out, nil
}

func moduleSources(t *testing.T, root, module string, visit func(path string, src []byte)) {
	t.Helper()
	err := filepath.WalkDir(filepath.Join(root, "internal", "modules", module), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || strings.HasSuffix(path, "_test.go") || strings.Contains(path, "/testdata/") {
			return nil
		}
		if !strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, ".sql") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		visit(path, src)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func moduleNames(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, "internal", "modules"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

func TestDeactivationEventsOnlyHide(t *testing.T) {
	root := moduleRoot(t)
	seen := map[string]int{}
	violating := map[string][]string{}
	for _, module := range moduleNames(t, root) {
		moduleSources(t, root, module, func(path string, src []byte) {
			if !strings.HasSuffix(path, ".go") {
				return
			}
			n, violations, err := deactivationHandlers(path, src)
			if err != nil {
				t.Fatal(err)
			}
			seen[module] += n
			violating[module] = append(violating[module], violations...)
		})
	}
	for module, violations := range violating {
		for _, v := range violations {
			if notice := deactivationNotices[module]; notice == "" || !strings.HasSuffix(v, "這裡呼叫了 "+notice) {
				t.Error(v)
			}
		}
	}
	for _, module := range hidingModules {
		if seen[module] == 0 {
			t.Errorf("%s 看不到任何停用事件訂閱者：檢查範圍不對", module)
		}
	}
}

func TestClearingNeverReadsDeactivatedBuyers(t *testing.T) {
	root := moduleRoot(t)
	found, exempted := 0, 0
	for _, module := range moduleNames(t, root) {
		var queries, listings []string
		sources := map[string][]byte{}
		moduleSources(t, root, module, func(path string, src []byte) {
			if strings.HasSuffix(path, ".go") {
				sources[path] = src
			} else if strings.Contains(path, "/db/queries/") {
				queries = append(queries, queriesReadingDeactivatedBuyers(string(src))...)
				listings = append(listings, readOnlyListings(string(src))...)
			}
		})
		found += len(queries)
		for path, src := range sources {
			if generatedFile(src) {
				continue
			}
			check, allowed := clearingReads, queries
			if slices.ContainsFunc(hideSweepFiles, func(f string) bool { return strings.HasSuffix(filepath.ToSlash(path), f) }) {
				check, allowed = hideSweepViolations, listings
				exempted++
			}
			violations, err := check(path, src, allowed)
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range violations {
				t.Error(v)
			}
		}
	}
	if found < 20 {
		t.Fatalf("只找到 %d 條讀停用買家的查詢：檢查範圍不對", found)
	}
	if exempted != len(hideSweepFiles) {
		t.Fatalf("隱藏補跑的例外檔找到 %d 個，列了 %d 個", exempted, len(hideSweepFiles))
	}
}

func TestHideSweepGuardAllowsOnlyListingAndHiding(t *testing.T) {
	sql := "-- name: ListGone :many\nSELECT 1 FROM buyer.pub_closed_buyers();\n\n-- name: DropGone :exec\nDELETE FROM x WHERE id IN (SELECT buyer_id FROM buyer.pub_closed_buyers());\n"
	listings := readOnlyListings(sql)
	if !slices.Equal(listings, []string{"ListGone"}) {
		t.Fatalf("唯讀列表查詢：%v", listings)
	}
	cases := []struct {
		name, body string
		want       int
	}{
		{"列出並排隱藏", "q.ListGone(ctx); s.EnqueueHide(ctx, 1)", 0},
		{"刪除查詢", "q.DropGone(ctx)", 1},
		{"抹除工作", "s.EnqueuePurge(ctx, 1)", 1},
		{"撤媒體", "s.d.Media.MarkDeleted(ctx, nil)", 1},
		{"直接清除", "s.Purge(ctx, 1)", 1},
	}
	for _, c := range cases {
		violations, err := hideSweepViolations("hide_sweep.go", []byte("package purge\n\nfunc f() { "+c.body+" }\n"), listings)
		if err != nil || len(violations) != c.want {
			t.Errorf("%s：違規 %d 筆 err=%v，預期 %d：%v", c.name, len(violations), err, c.want, violations)
		}
	}
}

func TestDeactivationHandlerGuardFlagsAnythingButHiding(t *testing.T) {
	cases := []struct {
		name, src string
		want      int
	}{
		{"隱藏", "package x\n\nfunc (m *M) On(ctx context.Context, e buyer.BuyerDeleted) error { return m.p.EnqueueHide(ctx, e.BuyerID) }\n", 0},
		{"清除", "package x\n\nfunc (m *M) On(ctx context.Context, e buyer.BuyerDeleted) error { return m.p.EnqueuePurge(ctx, e.BuyerID) }\n", 1},
		{"別名型別", "package x\n\nfunc (m *M) On(ctx context.Context, e BuyerDeletionRequested) error { return m.p.Erase(ctx, e.BuyerID) }\n", 1},
		{"匿名函式", "package x\n\nvar f = func(ctx context.Context, e identity.AccountDeleted) error { return clear(ctx) }\n", 1},
		{"停用券與裝置 token", "package x\n\nfunc (m *M) On(ctx context.Context, e buyer.BuyerDeleted) error { m.p.VoidBuyerVouchers(ctx, 1); return m.i.deleteAccountTokens(ctx, 1) }\n", 0},
		{"可清除事件不管", "package x\n\nfunc (m *M) On(ctx context.Context, e buyer.BuyerErasable) error { return m.p.EnqueuePurge(ctx, e.BuyerID) }\n", 0},
	}
	for _, c := range cases {
		_, violations, err := deactivationHandlers("x.go", []byte(c.src))
		if err != nil || len(violations) != c.want {
			t.Errorf("%s：違規 %d 筆 err=%v，預期 %d：%v", c.name, len(violations), err, c.want, violations)
		}
	}
}

func TestDeactivatedBuyerReadGuardFlagsSweepsAndPurges(t *testing.T) {
	sql := "-- name: ListGone :many\nSELECT 1 FROM buyer.pub_closed_buyers();\n\n-- name: ListDue :many\nSELECT 1 FROM buyer.pub_erasable_buyers();\n\n-- name: ListHidden :many\nSELECT 1 FROM buyer.pub_inactive_buyers();\n"
	queries := queriesReadingDeactivatedBuyers(sql)
	if !slices.Equal(queries, []string{"ListGone", "ListHidden"}) {
		t.Fatalf("查詢：%v", queries)
	}
	cases := []struct {
		name, file, src string
		want            int
	}{
		{"清除套件", "m/internal/purge/a.go", "package purge\n\nfunc f() { q.ListGone(ctx) }\n", 1},
		{"補清函式", "m/internal/block/a.go", "package block\n\nfunc (s *S) Sweep() { q.ListHidden(ctx) }\n", 1},
		{"手寫 SQL", "m/internal/deletion/a.go", "package deletion\n\nvar q = \"SELECT 1 FROM buyer.pub_inactive_buyers()\"\n", 1},
		{"讀取端", "m/internal/read/a.go", "package read\n\nfunc f() { q.ListGone(ctx) }\n", 0},
		{"可清除", "m/internal/purge/a.go", "package purge\n\nfunc Sweep() { q.ListDue(ctx) }\n", 0},
	}
	for _, c := range cases {
		violations, err := clearingReads(c.file, []byte(c.src), queries)
		if err != nil || len(violations) != c.want {
			t.Errorf("%s：違規 %d 筆 err=%v，預期 %d：%v", c.name, len(violations), err, c.want, violations)
		}
	}
}
