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
	"strings"
	"unicode"
)

const (
	errTextMaxDepth  = 6
	errTextMaxJoined = 8

	errTextRegistry = "backend/internal/modules/notification/internal/registry"
)

type ErrTextPackage struct {
	Path      string
	Files     []*ast.File
	Info      *types.Info
	Generated map[*ast.File]bool
}

type ErrTextResult struct {
	Entries    int
	Violations []string
}

type errTextAnalyzer struct {
	fset     *token.FileSet
	root     string
	wrappers map[string]int
	values   map[types.Object][]errTextValue
	fields   map[types.Object][]errTextValue
	returns  map[string][]errTextValue
	params   map[types.Object]errTextParam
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
	text  string
	user  bool
	param *errTextParam
}

func AnalyzeErrText(fset *token.FileSet, root string, pkgs []*ErrTextPackage) ErrTextResult {
	a := &errTextAnalyzer{
		fset:     fset,
		root:     root,
		wrappers: map[string]int{},
		values:   map[types.Object][]errTextValue{},
		fields:   map[types.Object][]errTextValue{},
		returns:  map[string][]errTextValue{},
		params:   map[types.Object]errTextParam{},
	}
	for _, p := range pkgs {
		a.index(p)
	}
	for {
		before := len(a.wrappers)
		for _, p := range pkgs {
			a.walk(p, nil)
		}
		if len(a.wrappers) == before {
			break
		}
	}
	res := ErrTextResult{}
	for _, p := range pkgs {
		a.walk(p, &res)
		a.constructors(p, &res)
	}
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

func (a *errTextAnalyzer) sinkFor(p *ErrTextPackage, call *ast.CallExpr) (int, bool) {
	o := errTextCallee(p, call)
	if o == nil {
		return 0, false
	}
	if f, ok := o.(*types.Func); ok && f.Pkg() != nil && f.Signature().Recv() == nil {
		pkg, name := f.Pkg().Path(), f.Name()
		switch {
		case strings.HasSuffix(pkg, "internal/platform/apperr") && (name == "DeveloperOnly" || name == "DeveloperViolation"):
			return 1, true
		case strings.HasSuffix(pkg, "internal/httpapi/rpc") && (name == "Error" || name == "DeveloperError" || name == "DeveloperFieldError"):
			return 1, true
		case pkg == "connectrpc.com/connect" && name == "NewError" && len(call.Args) == 2:
			inner, ok := ast.Unparen(call.Args[1]).(*ast.CallExpr)
			if !ok {
				return 0, false
			}
			made, ok := errTextCallee(p, inner).(*types.Func)
			return 1, ok && made.Pkg() != nil && made.Pkg().Path() == "errors"
		}
	}
	index, ok := a.wrappers[a.objectKey(o)]
	return index, ok
}

func (a *errTextAnalyzer) trace(p *ErrTextPackage, e ast.Expr, depth int, seen map[types.Object]bool) []errTextTrace {
	e = ast.Unparen(e)
	unknown := []errTextTrace{{text: "〈" + types.ExprString(e) + "〉"}}
	if depth > errTextMaxDepth {
		return unknown
	}
	tv := p.Info.Types[e]
	if tv.Value != nil && tv.Value.Kind() == constant.String {
		return []errTextTrace{{text: constant.StringVal(tv.Value)}}
	}
	sentence := []errTextTrace{{text: "〈使用者句 " + types.ExprString(e) + "〉", user: true}}
	if errTextIsMessage(tv.Type) {
		return sentence
	}
	asVariable := func(values []errTextValue) []errTextTrace {
		var out []errTextTrace
		for _, v := range values {
			out = append(out, a.trace(v.pkg, v.expr, depth+1, seen)...)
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
			return []errTextTrace{{text: "〈參數 " + param.name + "〉", param: &param}}
		}
		if seen[o] {
			return nil
		}
		seen[o] = true
		defer delete(seen, o)
		return asVariable(a.values[o])
	case *ast.SelectorExpr:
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
		if sel, ok := ast.Unparen(v.Fun).(*ast.SelectorExpr); ok {
			recv := p.Info.TypeOf(sel.X)
			if f.Name() == "String" && errTextIsMessage(recv) {
				return sentence
			}
			if f.Name() == "Message" && (errTextNamed(recv, "internal/platform/apperr", "Error") || errTextNamed(recv, "internal/platform/apperr", "FieldViolation")) {
				return sentence
			}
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
					t = errTextTrace{text: "〈" + types.ExprString(e) + "〉"}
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
			t := errTextTrace{text: x.text + y.text, user: x.user || y.user, param: x.param}
			if y.param != nil {
				t.param = y.param
			}
			if t.param != nil && !t.user && errTextHasHan(t.text) {
				t.param = nil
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
	merged.user = slices.ContainsFunc(traces, func(t errTextTrace) bool { return t.user })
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

func (a *errTextAnalyzer) position(n ast.Node) (string, int) {
	pos := a.fset.Position(n.Pos())
	rel, err := filepath.Rel(a.root, pos.Filename)
	if err != nil {
		rel = pos.Filename
	}
	return filepath.ToSlash(rel), pos.Line
}

func errTextOwnsMessages(path string) bool {
	return strings.HasSuffix(path, "internal/platform/apperr") || strings.HasSuffix(path, "internal/platform/uitext")
}

var errTextPlaceholder = regexp.MustCompile(`〈[^〉]*〉`)

func (a *errTextAnalyzer) walk(p *ErrTextPackage, res *ErrTextResult) {
	if errTextOwnsMessages(p.Path) {
		return
	}
	for _, f := range p.Files {
		if p.Generated[f] {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if res != nil && errTextEntry(errTextCallee(p, call)) {
				res.Entries++
			}
			index, ok := a.sinkFor(p, call)
			if !ok || index >= len(call.Args) {
				return true
			}
			done := map[string]bool{}
			for _, t := range a.format(p, call.Args[index], call.Args[index+1:], 0, map[types.Object]bool{}) {
				if t.param != nil {
					if _, known := a.wrappers[t.param.key]; !known {
						a.wrappers[t.param.key] = t.param.index
					}
				}
				if res == nil || done[t.text] {
					continue
				}
				done[t.text] = true
				if t.user || errTextHasHan(errTextPlaceholder.ReplaceAllString(t.text, "")) {
					file, line := a.position(call)
					res.Violations = append(res.Violations, fmt.Sprintf("%s:%d %s：開發者入口收到使用者句或漢字 %s", file, line, types.ExprString(call.Fun), t.text))
				}
			}
			return true
		})
	}
}

func errTextEntry(o types.Object) bool {
	f, ok := o.(*types.Func)
	return ok && f.Pkg() != nil && strings.HasSuffix(f.Pkg().Path(), "internal/platform/apperr") &&
		(f.Name() == "ForUser" || f.Name() == "DeveloperOnly")
}

func (a *errTextAnalyzer) constructors(p *ErrTextPackage, res *ErrTextResult) {
	for _, f := range p.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			fn, ok := p.Info.Uses[id].(*types.Func)
			if !ok || fn.Pkg() == nil || !strings.HasSuffix(fn.Pkg().Path(), "internal/platform/uitext") {
				return true
			}
			file, line := a.position(id)
			var rule string
			switch fn.Name() {
			case "CatalogMessage":
				if !p.Generated[f] {
					rule = "只有生成檔可以呼叫 uitext.CatalogMessage"
				}
			case "StoredContent":
				if path.Dir(file) != errTextRegistry {
					rule = "只有公告 registry 可以呼叫 uitext.StoredContent"
				}
			case "TestMessage":
				rule = "只有測試可以呼叫 uitext.TestMessage"
			}
			if rule != "" {
				res.Violations = append(res.Violations, fmt.Sprintf("%s:%d %s", file, line, rule))
			}
			return true
		})
	}
}

func generatedFile(src []byte) bool {
	head := string(src)
	if len(head) > 600 {
		head = head[:600]
	}
	return strings.Contains(head, "Code generated") && strings.Contains(head, "DO NOT EDIT")
}
