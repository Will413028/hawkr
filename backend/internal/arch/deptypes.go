package arch

import (
	"fmt"
	"go/types"
	"slices"
	"strings"
)

const (
	modulesPath  = ModulePath + "/internal/modules/"
	platformPath = ModulePath + "/internal/platform/"
)

var PlatformModules = []string{"contentmatch", "fcm", "resend", "llm", "bizcalendar", "gcis", "seal"}

var AllowedDependencyTypes = []string{
	"context.Context",
	"error",
	"io.Reader",
	platformPath + "db.DBTX",
	"func() time.Time",
	"func() uuid.UUID",
}

type DependencyException struct {
	Input  string
	Type   string
	Reason string
}

func (e DependencyException) String() string {
	return e.Input + "（" + e.Type + "）"
}

var DependencyTypeExceptions = []DependencyException{
	{Input: "buyer.Deps.SKUs", Type: modulesPath + "buyer/internal/model.SKUs", Reason: "步驟 9 消除"},
	{Input: "seller.Deps.ProductStores", Type: modulesPath + "seller/internal/views.ProductStores", Reason: "步驟 9 消除"},
	{Input: "delegation.PostWriteFor(e)", Type: "interface{}", Reason: "不留住傳入值的匯出輔助函式"},
	{Input: "delegation.ProductWriteFor(e)", Type: "interface{}", Reason: "不留住傳入值的匯出輔助函式"},
	{Input: "delegation.StoreWriteFor(e)", Type: "interface{}", Reason: "不留住傳入值的匯出輔助函式"},
	{Input: "media.ConfirmField(m)", Type: modulesPath + "media.Confirmer", Reason: "不留住傳入值的匯出輔助函式"},
	{Input: "media.ConfirmFields(m)", Type: modulesPath + "media.Confirmer", Reason: "不留住傳入值的匯出輔助函式"},
	{Input: "media.Withdraw(vault)", Type: modulesPath + "media.Vault", Reason: "不留住傳入值的匯出輔助函式"},
	{Input: "media.Published.Missing", Type: "func(context.Context) error", Reason: "`Withdraw` 的逐項回呼，用完不留住"},
	{Input: "media.Published.Repoint", Type: "func(ctx context.Context, kept uuid.UUID) error", Reason: "`Withdraw` 的逐項回呼，用完不留住"},
	{Input: "fcm.Config.TokenSource", Type: "golang.org/x/oauth2.TokenSource", Reason: "只供 fcm 自己的測試注入，正式組裝不設"},
}

type DependencyTypeReport struct {
	Violations []string
	Used       map[string]bool
	Excepted   map[string]bool
}

type declaredInputs struct {
	root       *types.Package
	allowed    []string
	exceptions []DependencyException
	seen       map[string]bool
	report     DependencyTypeReport
}

func newDeclaredInputs(root *types.Package, allowed []string, exceptions []DependencyException) *declaredInputs {
	return &declaredInputs{
		root: root, allowed: allowed, exceptions: exceptions, seen: map[string]bool{},
		report: DependencyTypeReport{Used: map[string]bool{}, Excepted: map[string]bool{}},
	}
}

func CheckDependencyTypes(pkg *types.Package, allowed []string, exceptions ...DependencyException) DependencyTypeReport {
	d := newDeclaredInputs(pkg, allowed, exceptions)
	for _, name := range pkg.Scope().Names() {
		obj := pkg.Scope().Lookup(name)
		if !obj.Exported() {
			continue
		}
		switch obj := obj.(type) {
		case *types.Func:
			d.params(name, obj.Signature())
			if strings.HasPrefix(name, "New") {
				d.built(name, obj.Signature())
			}
		case *types.Var:
			d.input(name, obj.Type())
		case *types.TypeName:
			d.methods(name, obj.Type())
		}
	}
	return d.result()
}

func (d *declaredInputs) result() DependencyTypeReport {
	slices.Sort(d.report.Violations)
	d.report.Violations = slices.Compact(d.report.Violations)
	return d.report
}

func (d *declaredInputs) methods(name string, t types.Type) {
	if types.IsInterface(t) {
		return
	}
	if _, isPointer := types.Unalias(t).(*types.Pointer); !isPointer {
		t = types.NewPointer(t)
	}
	for m := range types.NewMethodSet(t).Methods() {
		if fn, ok := m.Obj().(*types.Func); ok && fn.Exported() && d.inModule(fn.Pkg()) {
			d.params(name+"."+fn.Name(), fn.Signature())
		}
	}
}

func (d *declaredInputs) inModule(pkg *types.Package) bool {
	return pkg != nil && (pkg.Path() == d.root.Path() || strings.HasPrefix(pkg.Path(), d.root.Path()+"/"))
}

func (d *declaredInputs) params(at string, sig *types.Signature) {
	for v := range sig.Params().Variables() {
		d.input(at+"("+v.Name()+")", v.Type())
	}
}

func (d *declaredInputs) built(name string, sig *types.Signature) {
	for v := range sig.Results().Variables() {
		t := types.Unalias(v.Type())
		if p, ok := t.Underlying().(*types.Pointer); ok {
			t = types.Unalias(p.Elem())
		}
		if s, ok := t.Underlying().(*types.Struct); ok {
			d.fields(name+"()", t, s)
		}
	}
}

func (d *declaredInputs) input(at string, t types.Type) {
	t = types.Unalias(t)
	name := types.TypeString(t, nil)
	if slices.Contains(d.allowed, name) {
		d.report.Used[name] = true
		return
	}
	if named, ok := t.(*types.Named); ok {
		if d.seen[name] {
			return
		}
		d.seen[name] = true
		if _, isStruct := named.Underlying().(*types.Struct); !isStruct {
			defer delete(d.seen, name)
		}
	}
	switch u := t.Underlying().(type) {
	case *types.Interface:
		d.reject(at, name, "介面")
	case *types.Signature:
		d.reject(at, name, "函式")
	case *types.Pointer:
		d.input(at, u.Elem())
	case *types.Slice:
		d.input(at+"[]", u.Elem())
	case *types.Array:
		d.input(at+"[]", u.Elem())
	case *types.Map:
		d.input(at+"[值]", u.Elem())
	case *types.Struct:
		d.fields(at, t, u)
	}
}

func (d *declaredInputs) fields(at string, t types.Type, s *types.Struct) {
	if n, ok := t.(*types.Named); ok {
		pkg := n.Obj().Pkg()
		if pkg == nil || !strings.HasPrefix(pkg.Path(), ModulePath+"/") {
			return
		}
		at = n.Obj().Name()
		if pkg != d.root {
			at = strings.TrimPrefix(pkg.Path(), ModulePath+"/internal/") + "." + at
		}
	}
	for f := range s.Fields() {
		if f.Exported() || f.Embedded() && embedsStruct(f.Type()) {
			d.input(at+"."+f.Name(), f.Type())
		}
	}
}

func embedsStruct(t types.Type) bool {
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem()
	}
	_, ok := t.Underlying().(*types.Struct)
	return ok
}

func (d *declaredInputs) reject(at, typeName, kind string) {
	input := d.root.Name() + "." + at
	for _, e := range d.exceptions {
		if e.Input == input && e.Type == typeName {
			d.report.Excepted[e.String()] = true
			return
		}
	}
	d.report.Violations = append(d.report.Violations, fmt.Sprintf("%s：%s 是%s", input, typeName, kind))
}

func CheckAllowedTypesUsed(allowed []string, used map[string]bool) []string {
	var problems []string
	for _, name := range allowed {
		if !used[name] {
			problems = append(problems, fmt.Sprintf("准許清單的 %s 沒有任何已轉換模組在用，移除", name))
		}
	}
	return problems
}

func CheckExceptionsUsed(exceptions []DependencyException, used map[string]bool) []string {
	var problems []string
	for _, e := range exceptions {
		if !used[e.String()] {
			problems = append(problems, fmt.Sprintf("暫時例外 %s 沒有對應的輸入，移除", e))
		}
	}
	return problems
}
