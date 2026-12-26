package arch

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

const (
	eventsPath         = ModulePath + "/internal/platform/events"
	delegatedActorPath = ModulePath + "/internal/platform/delegatedactor"
)

var ClosureSubscriptionExceptions = []string{
	"contentmatch.measure_ended",
	"contentmatch.measure_revised",
	"contentmatch.measure_revoked",
}

type SubscriptionReport struct {
	Violations []string
	Exceptions []string
	Required   []string
}

type eventFunc struct {
	subscribe bool
	required  string
}

func eventFuncOf(f *types.Func) (eventFunc, bool) {
	if f.Pkg() == nil {
		return eventFunc{}, false
	}
	switch f.Pkg().Path() + "." + f.Name() {
	case eventsPath + ".Subscribe", eventsPath + ".SubscribeNamed":
		return eventFunc{subscribe: true}, true
	case eventsPath + ".Publish", eventsPath + ".PublishRequired", delegatedActorPath + ".Publish":
		return eventFunc{}, true
	}
	return eventFunc{}, false
}

func moduleName(path string) string {
	rest, ok := strings.CutPrefix(path, modulesPath)
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(rest, "/")
	return name
}

func mayDependOn(module, owner string) bool {
	return owner != "" && (owner == module || slices.Contains(Dependencies[module], owner))
}

func CheckSubscriptions(fset *token.FileSet, info *types.Info, path string, files []*ast.File) SubscriptionReport {
	var report SubscriptionReport
	if path == eventsPath {
		return report
	}
	fail := func(pos token.Pos, format string, args ...any) {
		at := fset.Position(pos)
		report.Violations = append(report.Violations, fmt.Sprintf("%s:%d：", at.Filename, at.Line)+fmt.Sprintf(format, args...))
	}
	calls := map[*ast.Ident]*ast.CallExpr{}
	for _, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if id := calleeIdent(call.Fun); id != nil {
					calls[id] = call
				}
			}
			return true
		})
	}
	if module := moduleName(path); module != "" {
		checkModuleEvents(info, module, files, calls, &report, fail)
	} else {
		checkOutsideSubscriptions(info, calls, &report, fail)
	}
	slices.Sort(report.Violations)
	slices.Sort(report.Required)
	return report
}

func calleeIdent(e ast.Expr) *ast.Ident {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		return x
	case *ast.SelectorExpr:
		return x.Sel
	case *ast.IndexExpr:
		return calleeIdent(x.X)
	case *ast.IndexListExpr:
		return calleeIdent(x.X)
	}
	return nil
}

func checkOutsideSubscriptions(info *types.Info, calls map[*ast.Ident]*ast.CallExpr, report *SubscriptionReport, fail func(token.Pos, string, ...any)) {
	for id, obj := range info.Uses {
		f, ok := obj.(*types.Func)
		if !ok {
			continue
		}
		if kind, ok := eventFuncOf(f); !ok || !kind.subscribe {
			continue
		}
		call := calls[id]
		if call == nil {
			fail(id.Pos(), "%s 只能直接呼叫", f.Name())
			continue
		}
		handler := ast.Unparen(call.Args[len(call.Args)-1])
		if _, closure := handler.(*ast.FuncLit); closure && f.Name() == "SubscribeNamed" {
			if name := constantString(info, call.Args[1]); slices.Contains(ClosureSubscriptionExceptions, name) {
				report.Exceptions = append(report.Exceptions, name)
				continue
			}
		}
		sel, ok := handler.(*ast.SelectorExpr)
		var method *types.Selection
		if ok {
			method = info.Selections[sel]
		}
		if method == nil || method.Kind() != types.MethodVal || len(method.Index()) != 1 || !method.Obj().Exported() {
			fail(handler.Pos(), "處理函式必須直接是模組公開型別的方法值")
			continue
		}
		receiver := method.Recv()
		if p, ok := types.Unalias(receiver).(*types.Pointer); ok {
			receiver = p.Elem()
		}
		named, ok := types.Unalias(receiver).(*types.Named)
		if !ok || types.IsInterface(named) || !named.Obj().Exported() || moduleName(named.Obj().Pkg().Path()) == "" {
			fail(handler.Pos(), "處理函式必須直接是模組公開型別的方法值")
			continue
		}
		module := moduleName(named.Obj().Pkg().Path())
		event := method.Type().(*types.Signature).Params().At(1).Type()
		if e, ok := types.Unalias(event).(*types.Named); !ok || e.Obj().Pkg() == nil || !mayDependOn(module, moduleName(e.Obj().Pkg().Path())) {
			fail(handler.Pos(), "%s 訂閱 %s，但依賴表不允許", module, event)
		}
	}
}

func constantString(info *types.Info, e ast.Expr) string {
	if v := info.Types[e].Value; v != nil && v.Kind() == constant.String {
		return constant.StringVal(v)
	}
	return ""
}

func checkModuleEvents(info *types.Info, module string, files []*ast.File, calls map[*ast.Ident]*ast.CallExpr, report *SubscriptionReport, fail func(token.Pos, string, ...any)) {
	wrappers := map[*types.Func]eventFunc{}
	forwards := map[*types.Func]*ast.Ident{}
	seen := map[*ast.Ident]bool{}
	for changed := true; changed; {
		changed = false
		for id, instance := range info.Instances {
			f, ok := info.Uses[id].(*types.Func)
			if !ok || seen[id] {
				continue
			}
			kind, ok := eventFuncOf(f)
			if !ok {
				kind, ok = wrappers[f.Origin()]
			} else if f.Pkg().Path() == delegatedActorPath {
				kind.required = "delegation.audit"
			} else if f.Name() == "PublishRequired" {
				if call := calls[id]; call != nil {
					kind.required = constantString(info, call.Args[3])
				}
				if kind.required == "" {
					fail(id.Pos(), "PublishRequired 的訂閱者名稱必須是常數")
				}
			}
			if !ok {
				continue
			}
			seen[id], changed = true, true
			event := types.Unalias(instance.TypeArgs.At(0))
			switch e := event.(type) {
			case *types.TypeParam:
				decl := enclosingFunc(files, id.Pos())
				if decl == nil || decl.Recv != nil || decl.Name.IsExported() {
					fail(id.Pos(), "轉發事件型別的函式只能是未公開的套件函式")
					continue
				}
				wrapper := info.Defs[decl.Name].(*types.Func)
				if first := forwards[wrapper]; wrapper.Signature().TypeParams().Len() != 1 || (first != nil && first != id) {
					fail(id.Pos(), "轉發事件型別的函式只能有一個型別參數、只呼叫一次事件函式")
					continue
				}
				forwards[wrapper] = id
				if _, known := wrappers[wrapper]; !known {
					wrappers[wrapper] = kind
					clear(seen)
					report.Required = nil
				}
			case *types.Named:
				owner := ""
				if e.Obj().Pkg() != nil {
					owner = moduleName(e.Obj().Pkg().Path())
				}
				if kind.subscribe && !mayDependOn(module, owner) {
					fail(id.Pos(), "%s 訂閱 %s，但依賴表不允許", module, e)
				}
				if !kind.subscribe && owner != module {
					fail(id.Pos(), "%s 發布別處宣告的事件 %s：訂閱方的 import 就看不出發布方", module, e)
				}
				if kind.required != "" {
					report.Required = append(report.Required, strings.TrimPrefix(e.Obj().Pkg().Path(), ModulePath+"/")+"."+e.Obj().Name()+" "+kind.required)
				}
			default:
				fail(id.Pos(), "事件型別 %s 判斷不出擁有者", event)
			}
		}
	}
	slices.Sort(report.Violations)
	report.Violations = slices.Compact(report.Violations)
}

func enclosingFunc(files []*ast.File, pos token.Pos) *ast.FuncDecl {
	for _, file := range files {
		for _, d := range file.Decls {
			if f, ok := d.(*ast.FuncDecl); ok && f.Pos() <= pos && pos < f.End() {
				return f
			}
		}
	}
	return nil
}
