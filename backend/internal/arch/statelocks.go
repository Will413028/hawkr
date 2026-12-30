package arch

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strings"
)

var StatusTables = map[string]string{
	"identity": "identity.accounts",
	"buyer":    "buyer.buyers",
	"seller":   "seller.stores",
}

type StatePackage struct {
	Path  string
	Files []*ast.File
	Info  *types.Info
}

type StateLockCall struct {
	Caller string
	Method string
	Pos    token.Pos
}

type StateLockEntry struct {
	Caller string
	Method string
	Reason string
}

type StateLockScan struct {
	Methods  []string
	PureLock []string
	Calls    []StateLockCall
}

type stateFunc struct {
	module string
	name   string
	recv   string
	sig    string
	uses   []stateUse
}

type stateUse struct {
	fn  *types.Func
	pos token.Pos
}

type stateTouch struct {
	locked, written map[string]bool
}

func ScanStateLocks(pkgs []StatePackage, imp types.Importer, tables map[string]string, queries map[string]map[string]string) (StateLockScan, error) {
	leaves := map[string]map[string]stateTouch{}
	for module, byName := range queries {
		leaves[module] = map[string]stateTouch{}
		for name, sql := range byName {
			written, locked, err := writtenAndLocked(sql)
			if err != nil {
				return StateLockScan{}, fmt.Errorf("%s.%s：%w", module, name, err)
			}
			touch := stateTouch{locked: map[string]bool{}, written: map[string]bool{}}
			for _, t := range locked {
				touch.locked[t] = true
			}
			for _, t := range written {
				touch.written[t] = true
			}
			leaves[module][name] = touch
		}
	}
	funcs := map[string]*stateFunc{}
	var order []string
	for _, p := range pkgs {
		for _, f := range p.Files {
			for _, d := range f.Decls {
				key, fn := declaredStateFunc(p, d)
				ast.Inspect(d, func(n ast.Node) bool {
					id, ok := n.(*ast.Ident)
					if !ok {
						return true
					}
					if used, ok := p.Info.Uses[id].(*types.Func); ok && used.Pkg() != nil {
						fn.uses = append(fn.uses, stateUse{fn: used.Origin(), pos: id.Pos()})
					}
					return true
				})
				if _, ok := funcs[key]; ok {
					funcs[key].uses = append(funcs[key].uses, fn.uses...)
					continue
				}
				funcs[key] = fn
				order = append(order, key)
			}
		}
	}

	implementations := func(method *types.Func) []string {
		var out []string
		for _, key := range order {
			fn := funcs[key]
			if fn.recv != "" && fn.module == moduleOfImport(method.Pkg().Path()) && strings.HasSuffix(key, "."+method.Name()) && fn.sig == signatureText(method) {
				out = append(out, key)
			}
		}
		return out
	}
	var reach func(key, module string, seen map[string]bool, out stateTouch)
	reach = func(key, module string, seen map[string]bool, out stateTouch) {
		if seen[key] {
			return
		}
		seen[key] = true
		for _, use := range funcs[key].uses {
			if moduleOfImport(use.fn.Pkg().Path()) != module {
				continue
			}
			if isStoreQuery(use.fn, module) {
				touch := leaves[module][use.fn.Name()]
				maps.Copy(out.locked, touch.locked)
				maps.Copy(out.written, touch.written)
				continue
			}
			if isInterfaceMethod(use.fn) {
				for _, next := range implementations(use.fn) {
					reach(next, module, seen, out)
				}
				continue
			}
			if next := funcKey(use.fn); funcs[next] != nil {
				reach(next, module, seen, out)
			}
		}
	}

	var scan StateLockScan
	locking := map[string]map[string]*types.Func{}
	for _, p := range pkgs {
		module := moduleOfImport(p.Path)
		table, ok := tables[module]
		if !ok || p.Path != modulesPath+module {
			continue
		}
		for _, f := range p.Files {
			for _, d := range f.Decls {
				decl, ok := d.(*ast.FuncDecl)
				if !ok || !decl.Name.IsExported() {
					continue
				}
				obj := p.Info.Defs[decl.Name].(*types.Func)
				touch := stateTouch{locked: map[string]bool{}, written: map[string]bool{}}
				reach(funcKey(obj), module, map[string]bool{}, touch)
				if !touch.locked[table] || touch.written[table] {
					continue
				}
				if locking[module] == nil {
					locking[module] = map[string]*types.Func{}
				}
				locking[module][obj.Name()] = obj
				scan.Methods = append(scan.Methods, module+"."+obj.Name())
				if len(touch.written) == 0 {
					scan.PureLock = append(scan.PureLock, module+"."+obj.Name())
				}
			}
		}
	}
	slices.Sort(scan.Methods)
	slices.Sort(scan.PureLock)

	moduleTypes := map[string]types.Type{}
	for module := range locking {
		pkg, err := imp.Import(modulesPath + module)
		if err != nil {
			return StateLockScan{}, err
		}
		object := pkg.Scope().Lookup("Module")
		if object == nil {
			return StateLockScan{}, fmt.Errorf("%s 沒有 Module 型別", module)
		}
		moduleTypes[module] = types.NewPointer(object.Type())
	}
	targets := func(used *types.Func) []string {
		if !isInterfaceMethod(used) {
			module := moduleOfImport(used.Pkg().Path())
			if m, ok := locking[module][used.Name()]; ok && funcKey(m) == funcKey(used) {
				return []string{module + "." + used.Name()}
			}
			return nil
		}
		iface := used.Signature().Recv().Type().Underlying().(*types.Interface)
		var out []string
		for _, module := range slices.Sorted(maps.Keys(locking)) {
			if _, ok := locking[module][used.Name()]; ok && types.Implements(moduleTypes[module], iface) {
				out = append(out, module+"."+used.Name())
			}
		}
		return out
	}
	type port struct{ module, name, sig string }
	adapters := map[string][]string{}
	ports := map[port][]string{}
	for _, key := range order {
		fn := funcs[key]
		for _, use := range fn.uses {
			for _, method := range targets(use.fn) {
				owner, name, _ := strings.Cut(method, ".")
				if fn.module == "" || fn.module == owner || fn.recv == "" || !strings.HasSuffix(key, "."+name) || fn.sig != signatureText(use.fn) {
					continue
				}
				adapters[key] = append(adapters[key], method)
				ports[port{fn.module, name, fn.sig}] = append(ports[port{fn.module, name, fn.sig}], method)
			}
		}
	}

	pure := map[string]bool{}
	for _, method := range scan.PureLock {
		pure[method] = true
	}
	seen := map[string]bool{}
	forwarded := map[string]bool{}
	var direct []StateLockCall
	add := func(fn *stateFunc, method string, pos token.Pos) {
		owner, _, _ := strings.Cut(method, ".")
		if fn.module == owner || fn.module == "" && !pure[method] || seen[fn.name+" "+method] {
			return
		}
		seen[fn.name+" "+method] = true
		scan.Calls = append(scan.Calls, StateLockCall{Caller: fn.name, Method: method, Pos: pos})
	}
	for _, key := range order {
		fn := funcs[key]
		for _, use := range fn.uses {
			through := adapters[funcKey(use.fn)]
			if isInterfaceMethod(use.fn) {
				through = ports[port{fn.module, use.fn.Name(), signatureText(use.fn)}]
			}
			for _, method := range through {
				if slices.Contains(adapters[key], method) {
					continue
				}
				forwarded[method+" "+fn.module] = true
				add(fn, method, use.pos)
			}
			for _, method := range targets(use.fn) {
				if slices.Contains(adapters[key], method) {
					direct = append(direct, StateLockCall{Caller: fn.name, Method: method, Pos: use.pos})
					continue
				}
				add(fn, method, use.pos)
			}
		}
	}
	for _, call := range direct {
		if !forwarded[call.Method+" "+moduleOfCaller(call.Caller)] {
			scan.Calls = append(scan.Calls, call)
		}
	}
	return scan, nil
}

func moduleOfCaller(caller string) string {
	if strings.HasPrefix(caller, "internal/") || strings.HasPrefix(caller, "cmd/") {
		return ""
	}
	return caller[:strings.IndexAny(caller, "/.")]
}

const stateLockReasonGuide = "在 internal/arch/statelocks_test.go 的 stateLockEntries 登記 {呼叫端, 方法, 理由}；理由要回答晚到的一列為什麼讀取濾不掉或沒有人清，或鎖住之後同交易就要改那一列。答不出來就改成不上鎖的讀取（docs/adr/2026-12-30-module-boundaries-and-transaction-rules-consolidated.md D3）"

func CheckStateLockCallers(fset *token.FileSet, scan StateLockScan, listed []StateLockEntry) []string {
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
	found := map[string]bool{}
	called := map[string]bool{}
	for _, c := range scan.Calls {
		called[c.Method] = true
		id := c.Caller + " → " + c.Method
		found[id] = true
		if !entries[id] {
			out = append(out, fmt.Sprintf("%s：%s 呼叫了會鎖帳號、買家或店家列而不改它的 %s，清單沒有登記理由：%s", fset.Position(c.Pos), c.Caller, c.Method, stateLockReasonGuide))
		}
	}
	for _, e := range listed {
		if id := e.Caller + " → " + e.Method; !found[id] {
			out = append(out, "清單的 "+id+" 在程式裡已不存在：從 internal/arch/statelocks_test.go 的 stateLockEntries 刪掉")
		}
	}
	for _, method := range scan.PureLock {
		if !called[method] {
			out = append(out, method+" 是只上鎖不寫入的公開方法，卻沒有任何模組呼叫：刪掉它，或從呼叫端登記理由")
		}
	}
	return out
}

func declaredStateFunc(p StatePackage, d ast.Decl) (string, *stateFunc) {
	relative := strings.TrimPrefix(strings.TrimPrefix(p.Path, modulesPath), ModulePath+"/")
	module := moduleOfImport(p.Path)
	decl, ok := d.(*ast.FuncDecl)
	if !ok {
		return p.Path + ".var", &stateFunc{module: module, name: relative + ".var"}
	}
	obj := p.Info.Defs[decl.Name].(*types.Func)
	recv := receiverName(obj)
	name := relative + "." + obj.Name()
	if recv != "" {
		name = relative + "." + recv + "." + obj.Name()
	}
	key := funcKey(obj)
	if recv == "" && obj.Name() == "init" {
		key = fmt.Sprintf("%s#%d", key, decl.Pos())
	}
	return key, &stateFunc{module: module, name: name, recv: recv, sig: signatureText(obj)}
}

func receiverName(fn *types.Func) string {
	recv := fn.Signature().Recv()
	if recv == nil {
		return ""
	}
	t := recv.Type()
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	if named, ok := t.(*types.Named); ok {
		return named.Obj().Name()
	}
	return ""
}

func funcKey(fn *types.Func) string {
	return fn.Pkg().Path() + "." + receiverName(fn) + "." + fn.Name()
}

func signatureText(fn *types.Func) string {
	sig := fn.Signature()
	var b strings.Builder
	for _, tuple := range []*types.Tuple{sig.Params(), sig.Results()} {
		b.WriteByte('(')
		for v := range tuple.Variables() {
			b.WriteString(types.TypeString(v.Type(), nil))
			b.WriteByte(',')
		}
		b.WriteByte(')')
	}
	return b.String()
}

func isInterfaceMethod(fn *types.Func) bool {
	recv := fn.Signature().Recv()
	return recv != nil && types.IsInterface(recv.Type())
}

func isStoreQuery(fn *types.Func, module string) bool {
	return fn.Pkg().Path() == modulesPath+module+"/internal/store" && receiverName(fn) == "Queries"
}
