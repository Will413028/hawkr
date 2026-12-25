package arch

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
)

const (
	errTextDirect    = "直接"
	errTextWrapper   = "包裝函式"
	errTextVariable  = "變數"
	errTextMessage   = "Message 字面值"
	errTextDotText   = ".Text"
	errTextForward   = "轉送"
	errTextDeveloper = "純英文開發者訊息"
	errTextCatalog   = "已用目錄或 Reason"

	errTextMaxDepth  = 6
	errTextMaxJoined = 8
)

type ErrTextPackage struct {
	Path      string
	Files     []*ast.File
	Info      *types.Info
	Generated map[*ast.File]bool
}

type ErrTextSite struct {
	File     string
	Line     int
	Column   int
	Func     string
	Node     string
	Call     string
	Field    string
	Sentence string
	Source   string
	Reasoned bool

	Developer bool
	Param     bool
}

type ErrTextResult struct {
	Sites      []ErrTextSite
	Edges      map[string]map[string]bool
	Methods    map[string][]string
	Funcs      []ErrTextFunc
	Constructs int
	Entries    int

	LocaleReads  []ErrTextSite
	Constructors []ErrTextSite
}

type ErrTextFunc struct {
	Node      string
	Package   string
	Name      string
	File      string
	Exported  bool
	Request   string
	HTTPEntry bool
	JobEntry  bool
}

type errTextSink struct {
	name      string
	sentence  int
	field     int
	kind      string
	developer bool
}

type errTextAnalyzer struct {
	fset     *token.FileSet
	root     string
	pkgs     []*ErrTextPackage
	wrappers map[string]errTextSink
	reasonW  map[string]bool
	values   map[types.Object][]errTextValue
	fields   map[types.Object][]errTextValue
	returns  map[string][]errTextValue
	params   map[types.Object]errTextParam
	consumed map[ast.Expr]bool
}

type errTextValue struct {
	expr ast.Expr
	pkg  *ErrTextPackage
}

type errTextParam struct {
	key   string
	index int
	name  string
}

type errTextTrace struct {
	text   string
	source string
	param  *errTextParam
}

func AnalyzeErrText(fset *token.FileSet, root string, pkgs []*ErrTextPackage) ErrTextResult {
	a := &errTextAnalyzer{
		fset:     fset,
		root:     root,
		pkgs:     pkgs,
		wrappers: map[string]errTextSink{},
		reasonW:  map[string]bool{},
		values:   map[types.Object][]errTextValue{},
		fields:   map[types.Object][]errTextValue{},
		returns:  map[string][]errTextValue{},
		params:   map[types.Object]errTextParam{},
		consumed: map[ast.Expr]bool{},
	}
	for _, p := range pkgs {
		a.index(p)
	}
	for {
		before := len(a.wrappers) + len(a.reasonW)
		for _, p := range pkgs {
			a.walk(p, nil)
		}
		if len(a.wrappers)+len(a.reasonW) == before {
			break
		}
	}
	res := ErrTextResult{Edges: map[string]map[string]bool{}, Methods: map[string][]string{}}
	a.consumed = map[ast.Expr]bool{}
	for _, p := range pkgs {
		a.walk(p, &res)
	}
	for _, p := range pkgs {
		a.reads(p, &res)
		a.graph(p, &res)
	}
	sort.SliceStable(res.Sites, func(i, j int) bool {
		x, y := res.Sites[i], res.Sites[j]
		if x.File != y.File {
			return x.File < y.File
		}
		if x.Line != y.Line {
			return x.Line < y.Line
		}
		return x.Column < y.Column
	})
	return res
}

func errTextFuncKey(f *types.Func) string { return f.Origin().FullName() }

func (a *errTextAnalyzer) objectKey(o types.Object) string {
	if f, ok := o.(*types.Func); ok {
		return errTextFuncKey(f)
	}
	if o.Pkg() != nil && o.Parent() == o.Pkg().Scope() {
		return o.Pkg().Path() + "." + o.Name()
	}
	pos := a.fset.Position(o.Pos())
	return fmt.Sprintf("%s:%d:%d", pos.Filename, pos.Line, pos.Column)
}

func (a *errTextAnalyzer) index(p *ErrTextPackage) {
	addValue := func(m map[types.Object][]errTextValue, o types.Object, e ast.Expr) {
		if o != nil && e != nil {
			m[o] = append(m[o], errTextValue{e, p})
		}
	}
	registerParams := func(key string, ft *ast.FuncType) {
		i := 0
		for _, field := range ft.Params.List {
			if len(field.Names) == 0 {
				i++
				continue
			}
			for _, n := range field.Names {
				if o := p.Info.Defs[n]; o != nil {
					a.params[o] = errTextParam{key: key, index: i, name: n.Name}
				}
				i++
			}
		}
	}
	for _, f := range p.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.FuncDecl:
				o, ok := p.Info.Defs[v.Name].(*types.Func)
				if !ok {
					return true
				}
				key := errTextFuncKey(o)
				registerParams(key, v.Type)
				if v.Body != nil {
					ast.Inspect(v.Body, func(m ast.Node) bool {
						if _, lit := m.(*ast.FuncLit); lit {
							return false
						}
						if r, ok := m.(*ast.ReturnStmt); ok && len(r.Results) > 0 {
							a.returns[key] = append(a.returns[key], errTextValue{r.Results[0], p})
						}
						return true
					})
				}
			case *ast.ValueSpec:
				for i, name := range v.Names {
					if i < len(v.Values) {
						addValue(a.values, p.Info.Defs[name], v.Values[i])
						if lit, ok := v.Values[i].(*ast.FuncLit); ok {
							registerParams(a.objectKey(p.Info.Defs[name]), lit.Type)
						}
					}
				}
			case *ast.AssignStmt:
				for i, lhs := range v.Lhs {
					id, ok := lhs.(*ast.Ident)
					if !ok {
						continue
					}
					o := p.Info.Defs[id]
					if o == nil {
						o = p.Info.Uses[id]
					}
					if o == nil {
						continue
					}
					rhs := v.Rhs[0]
					if len(v.Rhs) == len(v.Lhs) {
						rhs = v.Rhs[i]
					}
					addValue(a.values, o, rhs)
					if lit, ok := rhs.(*ast.FuncLit); ok {
						registerParams(a.objectKey(o), lit.Type)
					}
				}
			case *ast.RangeStmt:
				if id, ok := v.Value.(*ast.Ident); ok {
					addValue(a.values, p.Info.Defs[id], v.X)
				}
			case *ast.CompositeLit:
				st := errTextStruct(p.Info.TypeOf(v))
				if st == nil {
					return true
				}
				for i, el := range v.Elts {
					if kv, ok := el.(*ast.KeyValueExpr); ok {
						if id, ok := kv.Key.(*ast.Ident); ok {
							addValue(a.fields, p.Info.Uses[id], kv.Value)
						}
					} else if i < st.NumFields() {
						addValue(a.fields, st.Field(i), el)
					}
				}
			}
			return true
		})
	}
}

func errTextStruct(t types.Type) *types.Struct {
	if t == nil {
		return nil
	}
	if ptr, ok := t.Underlying().(*types.Pointer); ok {
		t = ptr.Elem()
	}
	st, _ := t.Underlying().(*types.Struct)
	return st
}

func errTextNamed(t types.Type, pkgSuffix, name string) bool {
	if t == nil {
		return false
	}
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	n, ok := types.Unalias(t).(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return false
	}
	return n.Obj().Name() == name && strings.HasSuffix(n.Obj().Pkg().Path(), pkgSuffix)
}

func errTextIsMessage(t types.Type) bool {
	return errTextNamed(t, "internal/platform/uitext", "Message")
}

func errTextCallee(p *ErrTextPackage, call *ast.CallExpr) types.Object {
	fun := ast.Unparen(call.Fun)
	if ix, ok := fun.(*ast.IndexExpr); ok {
		fun = ix.X
	}
	switch v := fun.(type) {
	case *ast.Ident:
		return p.Info.Uses[v]
	case *ast.SelectorExpr:
		return p.Info.Uses[v.Sel]
	}
	return nil
}

func (a *errTextAnalyzer) sinkFor(p *ErrTextPackage, call *ast.CallExpr) (errTextSink, bool) {
	o := errTextCallee(p, call)
	if o == nil {
		return errTextSink{}, false
	}
	if f, ok := o.(*types.Func); ok && f.Pkg() != nil {
		path, name := f.Pkg().Path(), f.Name()
		sig := f.Signature()
		switch {
		case strings.HasSuffix(path, "internal/platform/apperr") && sig.Recv() == nil:
			switch name {
			case "InvalidInput", "NotFound", "VersionConflict", "AlreadyExists", "FailedPrecondition", "Unauthenticated", "PermissionDenied", "Unavailable":
				return errTextSink{name: "apperr." + name, sentence: 0, field: -1, kind: errTextDirect}, true
			case "InvalidInputOn":
				return errTextSink{name: "apperr." + name, sentence: 1, field: 0, kind: errTextDirect}, true
			case "InvalidInputFields":
				return errTextSink{name: "apperr." + name, sentence: 1, field: -1, kind: errTextDirect}, true
			case "ResourceExhausted":
				return errTextSink{name: "apperr." + name, sentence: 1, field: -1, kind: errTextDirect}, true
			case "LegacyViolation":
				return errTextSink{name: "apperr." + name, sentence: 1, field: 0, kind: errTextDirect}, true
			case "DeveloperOnly":
				return errTextSink{name: "apperr." + name, sentence: 1, field: -1, kind: errTextDeveloper, developer: true}, true
			case "DeveloperViolation":
				return errTextSink{name: "apperr." + name, sentence: 1, field: 0, kind: errTextDeveloper, developer: true}, true
			}
		case strings.HasSuffix(path, "internal/httpapi/rpc") && sig.Recv() == nil:
			switch name {
			case "Error":
				return errTextSink{name: "rpc.Error", sentence: 1, field: -1, kind: errTextDeveloper}, true
			case "DeveloperError":
				return errTextSink{name: "rpc." + name, sentence: 1, field: -1, kind: errTextDeveloper, developer: true}, true
			case "DeveloperFieldError":
				return errTextSink{name: "rpc." + name, sentence: 1, field: 0, kind: errTextDeveloper, developer: true}, true
			case "CommonError", "CommonFailure", "NegotiatedCommonError", "NegotiatedRetryLater", "RetryLater":
				return errTextSink{name: "rpc." + name, sentence: -1, field: -1, kind: errTextCatalog}, true
			}
		case path == "errors" && name == "New":
			return errTextSink{}, false
		case path == "connectrpc.com/connect" && name == "NewError":
			return errTextSink{name: "connect.NewError", sentence: 1, field: -1, kind: errTextDirect}, true
		}
	}
	w, ok := a.wrappers[a.objectKey(o)]
	return w, ok
}

func (a *errTextAnalyzer) trace(p *ErrTextPackage, e ast.Expr, depth int, seen map[types.Object]bool) []errTextTrace {
	e = ast.Unparen(e)
	if depth > errTextMaxDepth {
		return []errTextTrace{{text: "〈" + types.ExprString(e) + "〉", source: errTextVariable}}
	}
	tv := p.Info.Types[e]
	if tv.Value != nil && tv.Value.Kind() == constant.String {
		return []errTextTrace{{text: constant.StringVal(tv.Value), source: errTextDirect}}
	}
	unknown := []errTextTrace{{text: "〈" + types.ExprString(e) + "〉", source: errTextVariable}}
	if errTextIsMessage(tv.Type) {
		return []errTextTrace{{text: "〈目錄句 " + types.ExprString(e) + "〉", source: errTextCatalog}}
	}
	asVariable := func(values []errTextValue) []errTextTrace {
		var out []errTextTrace
		for _, v := range values {
			for _, t := range a.trace(v.pkg, v.expr, depth+1, seen) {
				if t.source == errTextDirect {
					t.source = errTextVariable
				}
				out = append(out, t)
			}
		}
		if len(out) == 0 {
			return unknown
		}
		return out
	}
	switch v := e.(type) {
	case *ast.Ident:
		o := p.Info.Uses[v]
		if o == nil {
			return unknown
		}
		if param, ok := a.params[o]; ok {
			return []errTextTrace{{text: "〈參數 " + param.name + "〉", source: errTextForward, param: &param}}
		}
		if seen[o] {
			return nil
		}
		seen[o] = true
		defer delete(seen, o)
		return asVariable(a.values[o])
	case *ast.SelectorExpr:
		if v.Sel.Name == "Text" && errTextIsMessage(p.Info.TypeOf(v.X)) {
			a.consumed[v] = true
			return []errTextTrace{{text: "〈目錄句 " + types.ExprString(v.X) + "〉", source: errTextDotText}}
		}
		if v.Sel.Name == "Message" && errTextNamed(p.Info.TypeOf(v.X), "internal/platform/apperr", "Error") {
			a.consumed[v] = true
			return []errTextTrace{{text: "〈" + types.ExprString(v) + "〉", source: errTextForward}}
		}
		if v.Sel.Name == "Message" && errTextNamed(p.Info.TypeOf(v.X), "internal/platform/apperr", "FieldViolation") {
			return []errTextTrace{{text: "〈" + types.ExprString(v) + "〉", source: errTextForward}}
		}
		o := p.Info.Uses[v.Sel]
		if o == nil || seen[o] {
			return unknown
		}
		seen[o] = true
		defer delete(seen, o)
		if field, ok := o.(*types.Var); ok && field.IsField() {
			return asVariable(a.fields[o])
		}
		return asVariable(a.values[o])
	case *ast.IndexExpr:
		return a.trace(p, v.X, depth+1, seen)
	case *ast.CompositeLit:
		var out []errTextTrace
		for _, el := range v.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				el = kv.Value
			}
			out = append(out, a.trace(p, el, depth+1, seen)...)
		}
		return out
	case *ast.BinaryExpr:
		return errTextJoin(a.trace(p, v.X, depth+1, seen), a.trace(p, v.Y, depth+1, seen))
	case *ast.CallExpr:
		o := errTextCallee(p, v)
		f, ok := o.(*types.Func)
		if !ok {
			if conv := p.Info.Types[v.Fun]; conv.IsType() && len(v.Args) == 1 {
				return a.trace(p, v.Args[0], depth+1, seen)
			}
			return unknown
		}
		if sel, ok := ast.Unparen(v.Fun).(*ast.SelectorExpr); ok && f.Name() == "String" && errTextIsMessage(p.Info.TypeOf(sel.X)) {
			return []errTextTrace{{text: "〈目錄句 " + types.ExprString(sel.X) + "〉", source: errTextDotText}}
		}
		if f.Pkg() != nil && f.Pkg().Path() == "fmt" && f.Name() == "Sprintf" && len(v.Args) > 0 {
			return a.format(p, v.Args[0], v.Args[1:], depth, seen)
		}
		if f.Pkg() != nil && f.Pkg().Path() == "errors" && f.Name() == "New" && len(v.Args) == 1 {
			return a.trace(p, v.Args[0], depth+1, seen)
		}
		if seen[o] {
			return nil
		}
		seen[o] = true
		defer delete(seen, o)
		var out []errTextTrace
		for _, r := range a.returns[errTextFuncKey(f)] {
			for _, t := range a.trace(r.pkg, r.expr, depth+1, seen) {
				if t.param != nil {
					t = errTextTrace{text: "〈" + types.ExprString(e) + "〉", source: errTextVariable}
				}
				if t.source == errTextDirect {
					t.source = errTextVariable
				}
				out = append(out, t)
			}
		}
		if len(out) == 0 {
			return unknown
		}
		return out
	}
	return unknown
}

func errTextJoin(left, right []errTextTrace) []errTextTrace {
	if len(left)*len(right) > errTextMaxJoined {
		left, right = errTextMerge(left), errTextMerge(right)
	}
	var out []errTextTrace
	for _, x := range left {
		for _, y := range right {
			t := errTextTrace{text: x.text + y.text, source: errTextVariable, param: x.param}
			if y.param != nil {
				t.param = y.param
			}
			for _, side := range []errTextTrace{x, y} {
				if side.source != errTextDirect {
					t.source = side.source
				}
			}
			if t.param != nil && t.source == errTextForward && errTextHasHan(t.text) {
				t.param, t.source = nil, errTextVariable
			}
			out = append(out, t)
		}
	}
	return out
}

func errTextMerge(traces []errTextTrace) []errTextTrace {
	if len(traces) < 2 {
		return traces
	}
	var texts []string
	for _, t := range traces {
		texts = append(texts, t.text)
	}
	merged := traces[0]
	merged.text = strings.Join(slices.Compact(texts), "|")
	return []errTextTrace{merged}
}

func errTextOnlyVerbs(format string) bool {
	rest := format
	for _, verb := range []string{"%s", "%v", "%d", "%q"} {
		rest = strings.ReplaceAll(rest, verb, "")
	}
	return strings.TrimFunc(rest, func(r rune) bool { return !unicode.IsLetter(r) }) == ""
}

func (a *errTextAnalyzer) format(p *ErrTextPackage, format ast.Expr, args []ast.Expr, depth int, seen map[types.Object]bool) []errTextTrace {
	head := a.trace(p, format, depth+1, seen)
	if len(args) == 0 {
		return head
	}
	tv := p.Info.Types[ast.Unparen(format)]
	if tv.Value == nil || !errTextOnlyVerbs(constant.StringVal(tv.Value)) {
		return head
	}
	var out []errTextTrace
	for _, arg := range args {
		if t := p.Info.TypeOf(arg); t != nil {
			if b, ok := t.Underlying().(*types.Basic); ok && b.Info()&types.IsString == 0 {
				continue
			}
		}
		out = append(out, a.trace(p, arg, depth+1, seen)...)
	}
	if len(out) == 0 {
		return head
	}
	return out
}

func errTextHasHan(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Han, r) })
}

func (a *errTextAnalyzer) position(n ast.Node) (string, int, int) {
	pos := a.fset.Position(n.Pos())
	rel, err := filepath.Rel(a.root, pos.Filename)
	if err != nil {
		rel = pos.Filename
	}
	return filepath.ToSlash(rel), pos.Line, pos.Column
}

type errTextScope struct {
	node string
	name string
}

func (a *errTextAnalyzer) topLevel(p *ErrTextPackage, d ast.Decl) []struct {
	scope errTextScope
	body  ast.Node
} {
	var out []struct {
		scope errTextScope
		body  ast.Node
	}
	add := func(o types.Object, name string, body ast.Node) {
		if o == nil {
			return
		}
		out = append(out, struct {
			scope errTextScope
			body  ast.Node
		}{errTextScope{a.objectKey(o), name}, body})
	}
	switch v := d.(type) {
	case *ast.FuncDecl:
		name := v.Name.Name
		if v.Recv != nil && len(v.Recv.List) == 1 {
			name = "(" + types.ExprString(v.Recv.List[0].Type) + ")." + name
		}
		if v.Body != nil {
			add(p.Info.Defs[v.Name], name, v.Body)
		}
	case *ast.GenDecl:
		if v.Tok != token.VAR {
			return nil
		}
		for _, spec := range v.Specs {
			vs := spec.(*ast.ValueSpec)
			for i, n := range vs.Names {
				if i < len(vs.Values) && n.Name != "_" {
					add(p.Info.Defs[n], n.Name, vs.Values[i])
				}
			}
		}
	}
	return out
}

func errTextReasoned(p *ErrTextPackage, body ast.Node) map[*ast.CallExpr]bool {
	reasoned := map[*ast.CallExpr]bool{}
	vars := map[types.Object][]*ast.CallExpr{}
	var mark func(e ast.Expr)
	mark = func(e ast.Expr) {
		switch v := ast.Unparen(e).(type) {
		case *ast.CallExpr:
			reasoned[v] = true
			if sel, ok := v.Fun.(*ast.SelectorExpr); ok {
				mark(sel.X)
			}
		case *ast.Ident:
			for _, c := range vars[p.Info.Uses[v]] {
				reasoned[c] = true
			}
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.AssignStmt:
			for i, lhs := range v.Lhs {
				if id, ok := lhs.(*ast.Ident); ok && len(v.Lhs) == len(v.Rhs) {
					if c, ok := v.Rhs[i].(*ast.CallExpr); ok {
						o := p.Info.Defs[id]
						if o == nil {
							o = p.Info.Uses[id]
						}
						vars[o] = append(vars[o], c)
					}
				}
			}
		case *ast.CallExpr:
			switch fun := ast.Unparen(v.Fun).(type) {
			case *ast.SelectorExpr:
				if fun.Sel.Name == "WithReason" {
					if len(v.Args) == 1 {
						mark(fun.X)
					} else if len(v.Args) == 2 {
						mark(v.Args[0])
					}
				}
				if fun.Sel.Name == "DenyWithReason" {
					reasoned[v] = true
				}
			case *ast.Ident:
				if (fun.Name == "WithReason" || fun.Name == "DenyWithReason") && len(v.Args) > 0 {
					mark(v.Args[0])
					reasoned[v] = true
				}
			}
		}
		return true
	})
	return reasoned
}

func (a *errTextAnalyzer) walk(p *ErrTextPackage, res *ErrTextResult) {
	if errTextOwnsMessages(p.Path) {
		return
	}
	for _, f := range p.Files {
		if p.Generated[f] {
			continue
		}
		for _, d := range f.Decls {
			for _, top := range a.topLevel(p, d) {
				a.walkBody(p, top.scope, top.body, res)
			}
		}
	}
}

func errTextOwnsMessages(path string) bool {
	return strings.HasSuffix(path, "internal/platform/apperr") || strings.HasSuffix(path, "internal/platform/uitext")
}

func (a *errTextAnalyzer) register(param *errTextParam, kind string, developer bool) {
	if _, ok := a.wrappers[param.key]; ok {
		return
	}
	a.wrappers[param.key] = errTextSink{name: errTextShort(param.key), sentence: param.index, field: -1, kind: kind, developer: developer}
}

func errTextShort(key string) string {
	if strings.Count(key, ":") >= 2 {
		return "區域閉包"
	}
	trimmed := strings.ReplaceAll(key, ModulePath+"/internal/", "")
	return trimmed[strings.LastIndex(trimmed, "/")+1:]
}

func (a *errTextAnalyzer) walkBody(p *ErrTextPackage, scope errTextScope, body ast.Node, res *ErrTextResult) {
	reasoned := errTextReasoned(p, body)
	emit := func(n ast.Node, call, field, sentence, source string, isReasoned bool, developer, param bool) {
		if res == nil {
			return
		}
		file, line, col := a.position(n)
		res.Sites = append(res.Sites, ErrTextSite{
			File: file, Line: line, Column: col, Func: scope.name, Node: scope.node,
			Call: call, Field: field, Sentence: sentence, Source: source, Reasoned: isReasoned,
			Developer: developer, Param: param,
		})
	}
	text := func(e ast.Expr) string {
		if tv := p.Info.Types[e]; tv.Value != nil && tv.Value.Kind() == constant.String {
			return constant.StringVal(tv.Value)
		}
		return types.ExprString(e)
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.CallExpr:
			sink, ok := a.sinkFor(p, v)
			if !ok {
				return true
			}
			_, direct := map[string]bool{errTextDirect: true, errTextDeveloper: true, errTextCatalog: true}[sink.kind]
			if res != nil && strings.HasPrefix(sink.name, "apperr.") {
				res.Constructs++
			}
			isReasoned := reasoned[v] || sink.name == "apperr.VersionConflict" || (!direct && a.reasonW[a.calleeKey(p, v)])
			field := ""
			if sink.field >= 0 && sink.field < len(v.Args) {
				field = text(v.Args[sink.field])
			}
			if sink.sentence < 0 {
				var args []string
				for _, arg := range v.Args {
					if sel, ok := arg.(*ast.SelectorExpr); ok && strings.HasPrefix(sel.Sel.Name, "Code") {
						args = append(args, sel.Sel.Name)
					}
				}
				emit(v, sink.name, field, "〈共用通用句 "+strings.Join(args, " ")+"〉", errTextCatalog, isReasoned, false, false)
				return true
			}
			if sink.sentence >= len(v.Args) {
				return true
			}
			if sink.name == "connect.NewError" {
				inner, ok := ast.Unparen(v.Args[sink.sentence]).(*ast.CallExpr)
				if !ok {
					return true
				}
				if f, ok := errTextCallee(p, inner).(*types.Func); !ok || f.Pkg() == nil || f.Pkg().Path() != "errors" {
					return true
				}
			}
			traces := a.format(p, v.Args[sink.sentence], v.Args[sink.sentence+1:], 0, map[types.Object]bool{})
			done := map[string]bool{}
			for _, t := range traces {
				if t.param != nil {
					a.register(t.param, errTextWrapper, sink.developer)
					if isReasoned {
						a.reasonW[t.param.key] = true
					}
				}
				if done[t.text] {
					continue
				}
				done[t.text] = true
				source := t.source
				switch {
				case source == errTextDirect && !errTextHasHan(t.text) && !isReasoned:
					source = errTextDeveloper
				case sink.name == "rpc.Error" || sink.developer:
				case isReasoned && (source == errTextDirect || source == errTextVariable):
					source = errTextCatalog
				case source == errTextDirect && !direct:
					source = errTextWrapper
				}
				emit(v, sink.name, field, t.text, source, isReasoned, sink.developer, t.param != nil)
			}
		case *ast.CompositeLit:
			typ := p.Info.TypeOf(v)
			if !errTextIsMessage(typ) {
				return true
			}
			textField, label := "Text", "uitext.Message"
			var value ast.Expr
			for i, el := range v.Elts {
				if kv, ok := el.(*ast.KeyValueExpr); ok {
					if id, ok := kv.Key.(*ast.Ident); ok && id.Name == textField {
						value = kv.Value
					}
				} else if i == 0 {
					value = el
				}
			}
			if value == nil {
				return true
			}
			for _, t := range a.trace(p, value, 0, map[types.Object]bool{}) {
				if t.param != nil {
					a.register(t.param, errTextWrapper, false)
				}
				source := t.source
				if source == errTextDirect || source == errTextVariable {
					source = errTextMessage
				}
				emit(v, label, "", t.text, source, false, false, t.param != nil)
			}
		}
		return true
	})
}

func (a *errTextAnalyzer) calleeKey(p *ErrTextPackage, call *ast.CallExpr) string {
	if o := errTextCallee(p, call); o != nil {
		return a.objectKey(o)
	}
	return ""
}

func (a *errTextAnalyzer) reads(p *ErrTextPackage, res *ErrTextResult) {
	if errTextOwnsMessages(p.Path) {
		return
	}
	for _, f := range p.Files {
		if p.Generated[f] {
			continue
		}
		for _, d := range f.Decls {
			for _, top := range a.topLevel(p, d) {
				ast.Inspect(top.body, func(n ast.Node) bool {
					if id, ok := n.(*ast.Ident); ok {
						if errTextEntry(p.Info.Uses[id]) {
							res.Entries++
						}
						if name, ok := errTextConstructor(p.Info.Uses[id]); ok {
							file, line, col := a.position(id)
							res.Constructors = append(res.Constructors, ErrTextSite{File: file, Line: line, Column: col, Func: top.scope.name, Call: name})
						}
						return true
					}
					sel, ok := n.(*ast.SelectorExpr)
					if ok && sel.Sel.Name == "Locale" && errTextIsMessage(p.Info.TypeOf(sel.X)) {
						file, line, col := a.position(sel)
						res.LocaleReads = append(res.LocaleReads, ErrTextSite{File: file, Line: line, Column: col, Func: top.scope.name, Call: "讀取", Sentence: types.ExprString(sel)})
						return true
					}
					if !ok || a.consumed[sel] {
						return true
					}
					var source string
					switch {
					case sel.Sel.Name == "Text" && errTextIsMessage(p.Info.TypeOf(sel.X)):
						source = errTextDotText
					case sel.Sel.Name == "Message" && errTextNamed(p.Info.TypeOf(sel.X), "internal/platform/apperr", "Error"):
						source = errTextForward
					default:
						return true
					}
					file, line, col := a.position(sel)
					res.Sites = append(res.Sites, ErrTextSite{
						File: file, Line: line, Column: col, Func: top.scope.name, Node: top.scope.node,
						Call: "讀取", Sentence: "〈讀取 " + types.ExprString(sel) + "〉", Source: source,
					})
					return true
				})
			}
		}
	}
}

func errTextEntry(o types.Object) bool {
	f, ok := o.(*types.Func)
	return ok && f.Pkg() != nil && strings.HasSuffix(f.Pkg().Path(), "internal/platform/apperr") &&
		(f.Name() == "ForUser" || f.Name() == "DeveloperOnly")
}

func errTextConstructor(o types.Object) (string, bool) {
	f, ok := o.(*types.Func)
	if !ok || f.Pkg() == nil || !strings.HasSuffix(f.Pkg().Path(), "internal/platform/uitext") {
		return "", false
	}
	switch f.Name() {
	case "StoredContent", "TestMessage":
		return f.Name(), true
	}
	return "", false
}

var errTextPlaceholder = regexp.MustCompile(`〈[^〉]*〉`)

type ErrTextUsage struct {
	Hardcoded int
	Legacy    int
	Reads     int
}

var errTextConstructorCallers = map[string][]string{
	"StoredContent": {"backend/internal/modules/notification/internal/registry"},
}

func ErrTextLedger(res ErrTextResult) (map[string]ErrTextUsage, []string) {
	usage := map[string]ErrTextUsage{}
	var forbidden []string
	at := func(s ErrTextSite) string { return fmt.Sprintf("%s:%d %s", s.File, s.Line, s.Call) }
	add := func(s ErrTextSite, u ErrTextUsage) {
		dir := path.Dir(s.File)
		sum := usage[dir]
		sum.Hardcoded += u.Hardcoded
		sum.Legacy += u.Legacy
		sum.Reads += u.Reads
		usage[dir] = sum
	}
	for _, s := range res.Sites {
		switch {
		case s.Developer:
			userSentence := errTextHasHan(errTextPlaceholder.ReplaceAllString(s.Sentence, "")) || s.Source == errTextCatalog || s.Source == errTextDotText || (s.Source == errTextForward && !s.Param)
			if userSentence {
				forbidden = append(forbidden, at(s)+"：開發者入口收到使用者句或漢字 "+s.Sentence)
			}
		case s.Call == "讀取":
			add(s, ErrTextUsage{Reads: 1})
		case s.Call == "uitext.Message":
			add(s, ErrTextUsage{Hardcoded: 1})
		case strings.HasPrefix(s.Sentence, "〈共用通用句"):
		default:
			u := ErrTextUsage{Legacy: 1}
			switch s.Source {
			case errTextDirect, errTextWrapper, errTextVariable, errTextMessage, errTextForward, errTextDeveloper:
				u.Hardcoded = 1
			case errTextDotText:
				u.Reads = 1
			}
			add(s, u)
		}
	}
	for _, s := range res.LocaleReads {
		add(s, ErrTextUsage{Reads: 1})
	}
	for _, s := range res.Constructors {
		if !slices.Contains(errTextConstructorCallers[s.Call], path.Dir(s.File)) {
			forbidden = append(forbidden, at(s)+"：只有資料庫內容的公告與測試可以自己建立 uitext.Message")
		}
	}
	return usage, forbidden
}

func generatedFile(src []byte) bool {
	head := string(src)
	if len(head) > 600 {
		head = head[:600]
	}
	return strings.Contains(head, "Code generated") && strings.Contains(head, "DO NOT EDIT")
}

func errTextUnalias(t types.Type) types.Type {
	switch v := types.Unalias(t).(type) {
	case *types.Pointer:
		return types.NewPointer(errTextUnalias(v.Elem()))
	case *types.Slice:
		return types.NewSlice(errTextUnalias(v.Elem()))
	case *types.Map:
		return types.NewMap(errTextUnalias(v.Key()), errTextUnalias(v.Elem()))
	default:
		return v
	}
}

func errTextSignature(f *types.Func) string {
	s := f.Signature()
	qual := func(p *types.Package) string { return p.Path() }
	tuple := func(t *types.Tuple) string {
		var parts []string
		for i := range t.Len() {
			parts = append(parts, types.TypeString(errTextUnalias(t.At(i).Type()), qual))
		}
		return strings.Join(parts, ",")
	}
	return f.Name() + "(" + tuple(s.Params()) + ")(" + tuple(s.Results()) + ")"
}

func (a *errTextAnalyzer) graph(p *ErrTextPackage, res *ErrTextResult) {
	for _, f := range p.Files {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				if o, ok := p.Info.Defs[fd.Name].(*types.Func); ok {
					file, _, _ := a.position(fd)
					fn := ErrTextFunc{Node: errTextFuncKey(o), Package: p.Path, Name: fd.Name.Name, File: file, Exported: fd.Name.IsExported()}
					if o.Signature().Recv() != nil {
						res.Methods[errTextSignature(o)] = append(res.Methods[errTextSignature(o)], fn.Node)
					}
					params := o.Signature().Params()
					for i := range params.Len() {
						t := params.At(i).Type()
						if errTextNamed(t, "connectrpc.com/connect", "Request") {
							if n, ok := types.Unalias(t.(*types.Pointer).Elem()).(*types.Named); ok && n.TypeArgs().Len() == 1 {
								if req, ok := n.TypeArgs().At(0).(*types.Named); ok {
									fn.Request = req.Obj().Name()
								}
							}
						}
						if errTextNamed(t, "net/http", "Request") {
							fn.HTTPEntry = true
						}
						if errTextNamed(t, "riverqueue/river", "Job") {
							fn.JobEntry = true
						}
					}
					res.Funcs = append(res.Funcs, fn)
				}
			}
			for _, top := range a.topLevel(p, d) {
				from := top.scope.node
				ast.Inspect(top.body, func(n ast.Node) bool {
					id, ok := n.(*ast.Ident)
					if !ok {
						return true
					}
					var to string
					switch o := p.Info.Uses[id].(type) {
					case *types.Func:
						if o.Pkg() == nil || !strings.HasPrefix(o.Pkg().Path(), ModulePath) {
							return true
						}
						if recv := o.Signature().Recv(); recv != nil && types.IsInterface(recv.Type()) {
							to = "介面 " + errTextSignature(o)
						} else {
							to = errTextFuncKey(o)
						}
					case *types.Var:
						if o.Pkg() == nil || !strings.HasPrefix(o.Pkg().Path(), ModulePath) || o.Parent() != o.Pkg().Scope() {
							return true
						}
						to = o.Pkg().Path() + "." + o.Name()
					default:
						return true
					}
					if res.Edges[from] == nil {
						res.Edges[from] = map[string]bool{}
					}
					res.Edges[from][to] = true
					return true
				})
			}
		}
	}
}
