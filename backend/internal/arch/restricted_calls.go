package arch

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path"
	"slices"
	"strings"
)

type RestrictedCalls struct {
	Names []string

	AllowedDirs []string

	AllowedFiles []string

	Why string
}

var SuspensionEntries = RestrictedCalls{
	Names:       []string{"SuspendAccount", "RescheduleSuspension", "UnsuspendAccount"},
	AllowedDirs: []string{"internal/modules/moderation", "internal/modules/identity"},
	Why:         "停權與解除只能經 moderation（有店不能停權在那裡檢查）",
}

var BuyerRestrictionEntries = RestrictedCalls{
	Names:       []string{"RestrictBuyer", "RescheduleRestriction", "LiftRestriction"},
	AllowedDirs: []string{"internal/modules/moderation", "internal/modules/buyer"},
	Why:         "限制與解除買家身分只能經 moderation",
}

var ContentRowLookups = RestrictedCalls{
	Names: []string{"GetComment", "LockComment", "GetForumEntry", "LockForumEntry"},
	AllowedFiles: []string{
		"internal/modules/social/internal/comment/relay.go",
		"internal/modules/social/internal/evidence/evidence.go",
		"internal/modules/social/internal/fetch/comment.go",
		"internal/modules/social/internal/fetch/forum.go",
	},
	Why: "只憑 ID 取留言與討論區留言會洩漏看不到的內容，買家與店家的路徑走 social/internal/fetch 依動作取列",
}

var CallerLookups = RestrictedCalls{
	Names:       []string{"RequireAccount", "PrincipalFrom", "SessionFrom", "CurrentBuyerID", "CurrentStore", "ActingStore"},
	AllowedDirs: []string{"internal/httpapi/rpc", "internal/httpapi/adminauth", "internal/httpapi/internal/adminfile"},
	AllowedFiles: []string{
		"internal/httpapi/buyer_restrictions.go",
		"internal/httpapi/identity/admin.go",
		"internal/httpapi/identity/weblogin.go",
		"internal/httpapi/ordering/evidence_file.go",
		"internal/httpapi/reviewqueue/review_queue.go",
		"internal/httpapi/seller/declaration.go",
		"internal/httpapi/subject.go",
	},
	Why: "handler 要呼叫者的身分只能經 rpc.Caller，它會核對這支方法的宣告",
}

type RestrictedCallsResult struct {
	Violations []string

	Allowed int
}

func CheckRestrictedCalls(filename string, src []byte, rule RestrictedCalls) (RestrictedCallsResult, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return RestrictedCallsResult{}, err
	}
	allowed := slices.Contains(rule.AllowedFiles, filename)
	for _, dir := range rule.AllowedDirs {
		if strings.HasPrefix(filename, dir+"/") {
			allowed = true
		}
	}
	var res RestrictedCallsResult
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		for _, name := range rule.Names {
			if sel.Sel.Name != name {
				continue
			}
			if allowed {
				res.Allowed++
			} else {
				res.Violations = append(res.Violations, fmt.Sprintf("%s：不得使用 %s：%s", fset.Position(sel.Sel.Pos()), name, rule.Why))
			}
		}
		return true
	})
	return res, nil
}

type RestrictedPackageCalls struct {
	ImportPath string

	Names []string

	AllowedDirs []string

	Why string
}

var LLMClientCalls = RestrictedPackageCalls{
	ImportPath:  "google.golang.org/genai",
	Names:       []string{"NewClient"},
	AllowedDirs: []string{"internal/platform/llm"},
	Why:         "LLM client 只能由 internal/platform/llm 建構（A9-D10、AD5）",
}

func CheckRestrictedPackageCalls(filename string, src []byte, rule RestrictedPackageCalls) (RestrictedCallsResult, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return RestrictedCallsResult{}, err
	}
	allowed := false
	for _, dir := range rule.AllowedDirs {
		if strings.HasPrefix(filename, dir+"/") {
			allowed = true
		}
	}
	names := map[string]bool{}
	dot := false
	for _, imp := range f.Imports {
		if strings.Trim(imp.Path.Value, "\"`") != rule.ImportPath {
			continue
		}
		switch {
		case imp.Name == nil:
			names[path.Base(rule.ImportPath)] = true
		case imp.Name.Name == ".":
			dot = true
		case imp.Name.Name != "_":
			names[imp.Name.Name] = true
		}
	}
	var res RestrictedCallsResult
	hit := func(pos token.Pos, name string) {
		if allowed {
			res.Allowed++
			return
		}
		res.Violations = append(res.Violations, fmt.Sprintf("%s：不得使用 %s.%s：%s", fset.Position(pos), path.Base(rule.ImportPath), name, rule.Why))
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			id, ok := x.X.(*ast.Ident)
			if ok && names[id.Name] && slices.Contains(rule.Names, x.Sel.Name) {
				hit(x.Sel.Pos(), x.Sel.Name)
			}
		case *ast.CallExpr:
			if id, ok := x.Fun.(*ast.Ident); ok && dot && slices.Contains(rule.Names, id.Name) {
				hit(id.Pos(), id.Name)
			}
		}
		return true
	})
	return res, nil
}

var StateLockModules = []string{"identity", "buyer", "seller"}

var stateLockPrefixes = []string{"Lock", "ShareLock", "RequireActiveForUpdate"}

type StateLockEntry struct {
	Caller string
	Method string
	Reason string
}

type StateLockCall struct {
	Caller string
	Method string
	Pos    token.Position
}

func StateLockMethods(filename string, src []byte) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), filename, src, 0)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || !fn.Name.IsExported() {
			continue
		}
		if slices.ContainsFunc(stateLockPrefixes, func(prefix string) bool { return strings.HasPrefix(fn.Name.Name, prefix) }) {
			out = append(out, fn.Name.Name)
		}
	}
	return out, nil
}

func FindStateLockCalls(filename string, src []byte, methods []string) ([]StateLockCall, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return nil, err
	}
	pkg := strings.TrimPrefix(path.Dir(filename), "internal/modules/")
	var out []StateLockCall
	for _, d := range f.Decls {
		caller, delegating := pkg+".var", ""
		if fn, ok := d.(*ast.FuncDecl); ok {
			caller, delegating = pkg+"."+fn.Name.Name, fn.Name.Name
			if fn.Recv != nil {
				recv := strings.TrimPrefix(types.ExprString(fn.Recv.List[0].Type), "*")
				caller = pkg + "." + recv + "." + fn.Name.Name
			}
		}
		ast.Inspect(d, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name != delegating && slices.Contains(methods, sel.Sel.Name) {
				out = append(out, StateLockCall{Caller: caller, Method: sel.Sel.Name, Pos: fset.Position(sel.Sel.Pos())})
			}
			return true
		})
	}
	return out, nil
}

const stateLockReasonGuide = "在 internal/arch/restricted_calls_test.go 的 stateLockEntries 登記 {呼叫端, 方法, 理由}；理由要回答晚到的一列為什麼讀取濾不掉或沒有人清，或鎖住之後同交易就要改那一列。答不出來就改成不上鎖的讀取（docs/adr/2026-12-30-module-boundaries-and-transaction-rules-consolidated.md D3）"

func CheckStateLockCallers(methods []string, calls []StateLockCall, listed []StateLockEntry) []string {
	var out []string
	entries := map[string]bool{}
	for _, e := range listed {
		id := e.Caller + " → " + e.Method
		if entries[id] {
			out = append(out, "清單重複列出 "+id)
		}
		entries[id] = true
		if strings.TrimSpace(e.Reason) == "" {
			out = append(out, "清單的 "+id+" 沒有寫理由："+stateLockReasonGuide)
		}
	}
	found, called := map[string]bool{}, map[string]bool{}
	for _, c := range calls {
		id := c.Caller + " → " + c.Method
		called[c.Method] = true
		if !entries[id] && !found[id] {
			out = append(out, fmt.Sprintf("%s：%s 用了狀態檢查鎖 %s，清單沒有登記理由：%s", c.Pos, c.Caller, c.Method, stateLockReasonGuide))
		}
		found[id] = true
	}
	for _, e := range listed {
		if id := e.Caller + " → " + e.Method; !found[id] {
			out = append(out, "清單的 "+id+" 在程式裡已不存在：從 internal/arch/restricted_calls_test.go 的 stateLockEntries 刪掉")
		}
	}
	for _, method := range methods {
		if !called[method] {
			out = append(out, method+" 是公開的上鎖方法，卻沒有任何呼叫端：刪掉它")
		}
	}
	return out
}
