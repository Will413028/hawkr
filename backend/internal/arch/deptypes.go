package arch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	modulesPath        = ModulePath + "/internal/modules/"
	platformPath       = ModulePath + "/internal/platform/"
	testPortsFunc      = "NewWithPorts"
	testPortsBuildExpr = "integration"
)

type TypePosition int

const (
	Anywhere TypePosition = iota
	MethodParam
	ExportedVar
	ErrorsAsTarget
	InMethodParams
	InConstructorParams
)

type TypePlace struct {
	Type string
	At   TypePosition
}

type AllowedType struct {
	Name   string
	Places []TypePlace
}

func AllowAnywhere(name string) AllowedType {
	return AllowedType{Name: name, Places: []TypePlace{{name, Anywhere}}}
}

var AllowedDependencyTypes = []AllowedType{
	AllowAnywhere("context.Context"),
	AllowAnywhere("*log/slog.Logger"),
	AllowAnywhere("*" + platformPath + "db.DB"),
	AllowAnywhere("*" + platformPath + "jobs.Client"),
	AllowAnywhere("*" + platformPath + "events.Bus"),
	AllowAnywhere("*" + platformPath + "inbox.Inbox"),
	{Name: "*" + platformPath + "stripe.Client", Places: []TypePlace{{"*" + platformPath + "stripe.Client", InConstructorParams}}},
	AllowAnywhere("func() time.Time"),
	AllowAnywhere("func() uuid.UUID"),
	{Name: "*github.com/riverqueue/river.Workers", Places: []TypePlace{{"*github.com/riverqueue/river.Workers", MethodParam}}},
	{Name: "error", Places: []TypePlace{
		{"error", ExportedVar},
		{"any", ErrorsAsTarget},
		{"error", InMethodParams},
	}},
	{Name: "io.Reader", Places: []TypePlace{{"io.Reader", InMethodParams}}},
	{Name: platformPath + "db.DBTX", Places: []TypePlace{{platformPath + "db.DBTX", InMethodParams}}},
	{Name: "*net/http.Client", Places: []TypePlace{{"*net/http.Client", InConstructorParams}}},
}

type DependencyException struct {
	Module string
	Field  string
	Type   string
	Reason string
}

func (e DependencyException) String() string {
	return e.Module + ".Deps." + e.Field + "（" + e.Type + "）"
}

var DependencyTypeExceptions = []DependencyException{
	{Module: "buyer", Field: "SKUs", Type: modulesPath + "buyer/internal/model.SKUs", Reason: "步驟 9 消除"},
	{Module: "seller", Field: "ProductStores", Type: modulesPath + "seller/internal/views.ProductStores", Reason: "步驟 9 消除"},
}

var PlatformModules = []string{"preservation", "contentmatch", "fcm", "resend"}

var UnconvertedModules = []string{
	"assistant", "imageai",
	"procurement",
}

var TestPortsUsers = []string{
	"internal/app/accountsuspension_integration_test.go",
	"internal/app/catalog_repost_screen_integration_test.go",
	"internal/app/catalog_seller_stub_test.go",
	"internal/app/catalog_social_review_integration_test.go",
	"internal/app/dev_seed_integration_test.go",
	"internal/app/module_events_lockorder_integration_test.go",
	"internal/app/offboarding_lockorder_integration_test.go",
	"internal/httpapi/buyer/buyer_integration_test.go",
	"internal/httpapi/cart/characterization/monolith_integration_test.go",
	"internal/httpapi/catalog/catalogtest/catalogtest.go",
	"internal/httpapi/catalog/characterization/monolith_integration_test.go",
	"internal/httpapi/content/content_integration_test.go",
	"internal/httpapi/coupon/characterization/monolith_integration_test.go",
	"internal/httpapi/delegation/admin_integration_test.go",
	"internal/httpapi/discovery/home_integration_test.go",
	"internal/httpapi/identity/identity_integration_test.go",
	"internal/httpapi/identity/weblogin_integration_test.go",
	"internal/httpapi/moderation/admin_integration_test.go",
	"internal/httpapi/notification/admin_integration_test.go",
	"internal/httpapi/notification/app_integration_test.go",
	"internal/httpapi/ordering/characterization/monolith_integration_test.go",
	"internal/httpapi/seller/admin_integration_test.go",
	"internal/httpapi/social/characterization/monolith_integration_test.go",
	"internal/modules/buyer/buyer_integration_test.go",
	"internal/modules/cart/cart_integration_test.go",
	"internal/modules/content/content_integration_test.go",
	"internal/modules/content/media_integration_test.go",
	"internal/modules/coupon/coupon_integration_test.go",
	"internal/modules/coupon/expiry_integration_test.go",
	"internal/modules/coupon/retry_integration_test.go",
	"internal/modules/crm/fixture_integration_test.go",
	"internal/modules/delegation/delegation_integration_test.go",
	"internal/modules/delegation/own_session_integration_test.go",
	"internal/modules/discovery/discovery_integration_test.go",
	"internal/modules/im/fixture_integration_test.go",
	"internal/modules/im/realtime_helpers_integration_test.go",
	"internal/modules/moderation/fixture_integration_test.go",
	"internal/modules/offboarding/offboarding_integration_test.go",
	"internal/modules/ordering/checkout_integration_test.go",
	"internal/modules/ordering/lifecycle_integration_test.go",
	"internal/modules/payment/charge_integration_test.go",
	"internal/modules/payment/earnings_reads_integration_test.go",
	"internal/modules/payment/payment_integration_test.go",
	"internal/modules/payment/settlement_river_integration_test.go",
	"internal/modules/review/fixture_integration_test.go",
	"internal/modules/seller/kyc_integration_test.go",
	"internal/modules/seller/seller_integration_test.go",
	"internal/modules/social/fixture_integration_test.go",
	"internal/testkit/sellerfixture/ports.go",
}

var AppForbiddenImports = []string{"reflect", "unsafe"}

var AppForbiddenCalls = RestrictedPackageCalls{
	ImportPath: "context",
	Names:      []string{"WithValue"},
	Why:        "組裝處不得用 context 夾帶依賴",
}

func AssemblyFileProblems(filename string, src []byte) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), filename, src, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return nil, err
		}
		if slices.Contains(AppForbiddenImports, path) {
			problems = append(problems, fmt.Sprintf("%s：組裝處不得 import %s", filename, path))
		}
	}
	calls, err := CheckRestrictedPackageCalls(filename, src, AppForbiddenCalls)
	if err != nil {
		return nil, err
	}
	return append(problems, calls.Violations...), nil
}

type DependencyTypeReport struct {
	Violations []string
	Used       map[string]bool
	Excepted   map[string]bool
}

type typeWalk struct {
	allowed []AllowedType
	modules []string
	report  DependencyTypeReport
	seen    map[walkKey]bool
	reached map[string]bool
	queue   []*types.Named
	home    string
	scope   TypePosition

	deps       *types.Struct
	exceptions []DependencyException
}

type walkKey struct {
	t     types.Type
	full  bool
	scope TypePosition
}

func CheckDependencyTypes(pkg *types.Package, platformModules []string, allowed []AllowedType, exceptions ...DependencyException) DependencyTypeReport {
	w := &typeWalk{
		allowed: allowed, modules: platformModules,
		report: DependencyTypeReport{Used: map[string]bool{}, Excepted: map[string]bool{}},
		seen:   map[walkKey]bool{}, reached: map[string]bool{},
		home: pkg.Path(),
	}
	if obj, ok := pkg.Scope().Lookup("Deps").(*types.TypeName); ok {
		w.deps, _ = obj.Type().Underlying().(*types.Struct)
	}
	for _, e := range exceptions {
		if pkg.Path() == modulesPath+e.Module {
			w.exceptions = append(w.exceptions, e)
		}
	}
	for _, name := range pkg.Scope().Names() {
		obj := pkg.Scope().Lookup(name)
		if !obj.Exported() {
			continue
		}
		switch o := obj.(type) {
		case *types.TypeName:
			if s, ok := o.Type().Underlying().(*types.Struct); ok && strings.HasSuffix(name, "Deps") {
				w.fields(name, s, true)
			}
			w.reach(o.Type())
		case *types.Func:
			w.function(name, o.Signature())
		case *types.Var:
			w.variable(name, o.Type())
		}
	}
	for i := 0; i < len(w.queue); i++ {
		w.methodsOf(w.queue[i])
	}
	slices.Sort(w.report.Violations)
	w.report.Violations = slices.Compact(w.report.Violations)
	return w.report
}

func (w *typeWalk) function(name string, sig *types.Signature) {
	for v := range sig.Results().Variables() {
		if w.holdsModuleObject(v.Type(), true, map[types.Type]bool{}) {
			w.signature(name, sig, Anywhere, InConstructorParams)
			return
		}
	}
	for v := range sig.Params().Variables() {
		if w.holdsModuleObject(v.Type(), false, map[types.Type]bool{}) {
			w.signature(name, sig, MethodParam, InMethodParams)
			return
		}
	}
	for v := range sig.Results().Variables() {
		w.reach(v.Type())
	}
}

func (w *typeWalk) holdsModuleObject(t types.Type, opaque bool, seen map[types.Type]bool) bool {
	t = types.Unalias(t)
	if seen[t] || isErrorValue(t) {
		return false
	}
	seen[t] = true
	switch u := t.(type) {
	case *types.Named:
		for arg := range u.TypeArgs().Types() {
			if w.holdsModuleObject(arg, opaque, seen) {
				return true
			}
		}
		if types.IsInterface(u) {
			return opaque
		}
		if !w.inHomeTree(u) {
			return false
		}
		return hasPointerMethods(u) || w.holdsModuleObject(u.Underlying(), opaque, seen)
	case *types.Signature, *types.Interface:
		return opaque
	case *types.Struct:
		for f := range u.Fields() {
			if _, ok := f.Type().Underlying().(*types.Signature); ok && opaque {
				return true
			}
			if w.holdsModuleObject(f.Type(), opaque, seen) {
				return true
			}
		}
	case *types.Map:
		return w.holdsModuleObject(u.Key(), opaque, seen) || w.holdsModuleObject(u.Elem(), opaque, seen)
	case interface{ Elem() types.Type }:
		return w.holdsModuleObject(u.Elem(), opaque, seen)
	}
	return false
}

func isErrorValue(t types.Type) bool {
	return types.TypeString(types.Unalias(t), nil) == "error"
}

func hasPointerMethods(n *types.Named) bool {
	for m := range n.Methods() {
		if _, ok := m.Signature().Recv().Type().(*types.Pointer); ok {
			return true
		}
	}
	return false
}

func (w *typeWalk) variable(name string, t types.Type) {
	w.reach(t)
	value := types.Unalias(t)
	if p, ok := value.(*types.Pointer); ok {
		value = types.Unalias(p.Elem())
	}
	if n, ok := value.(*types.Named); ok && isErrorType(n) {
		return
	}
	w.walk(name, t, false, ExportedVar)
}

func (w *typeWalk) reach(t types.Type) {
	switch u := types.Unalias(t).(type) {
	case *types.Named:
		for arg := range u.TypeArgs().Types() {
			w.reach(arg)
		}
		if key := types.TypeString(u, nil); w.inHomeTree(u) && !w.reached[key] {
			w.reached[key] = true
			w.queue = append(w.queue, u)
			if s, ok := u.Underlying().(*types.Struct); ok {
				for f := range s.Fields() {
					if f.Exported() {
						w.reach(f.Type())
					}
				}
			} else if !types.IsInterface(u) {
				w.reach(u.Underlying())
			}
		}
	case *types.Map:
		w.reach(u.Key())
		w.reach(u.Elem())
	case *types.Interface:
		for m := range u.Methods() {
			if m.Exported() {
				w.signature("匿名介面."+m.Name(), m.Signature(), MethodParam, InMethodParams)
			}
		}
	case interface{ Elem() types.Type }:
		w.reach(u.Elem())
	}
}

func (w *typeWalk) methodsOf(n *types.Named) {
	var holder types.Type = n
	if !types.IsInterface(n) {
		holder = types.NewPointer(n)
	}
	methods := exportedMethods(holder)
	errorType := isErrorType(n)
	if s, ok := n.Underlying().(*types.Struct); ok && isModuleObjectStruct(n) {
		for f := range s.Fields() {
			path := n.Obj().Name() + "." + f.Name()
			switch {
			case f.Embedded() && w.embeddable(f.Type()):
			case f.Embedded():
				w.report.Violations = append(w.report.Violations, path+"：模組物件不得有嵌入欄位")
			case f.Exported():
				w.report.Violations = append(w.report.Violations, path+"：模組物件不得有匯出欄位")
			}
		}
	} else if ok && len(methods) > len(exportedMethods(n)) {
		for f := range s.Fields() {
			if f.Exported() && !slices.Contains([]string{"error", "[]error"}, dependencyTypeName(f.Type())) {
				w.walk(n.Obj().Name()+"."+f.Name(), f.Type(), f.Embedded(), Anywhere)
			}
		}
	}
	for _, m := range methods {
		sig := m.Type().(*types.Signature)
		w.signature(n.Obj().Name()+"."+m.Name(), sig, methodParamPosition(m.Name(), sig, errorType), InMethodParams)
	}
}

func (w *typeWalk) embeddable(t types.Type) bool {
	t = types.Unalias(t)
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	n, ok := t.(*types.Named)
	if !ok || !w.inHomeTree(n) || !isModuleObjectStruct(n) {
		return false
	}
	w.reach(n)
	return true
}

func isModuleObjectStruct(n *types.Named) bool {
	s, ok := n.Underlying().(*types.Struct)
	return ok && len(exportedMethods(types.NewPointer(n))) > 0 && !isErrorType(n) && holdsState(s)
}

func holdsState(s *types.Struct) bool {
	return structHoldsState(s, map[*types.Struct]bool{})
}

func structHoldsState(s *types.Struct, seen map[*types.Struct]bool) bool {
	if seen[s] {
		return false
	}
	seen[s] = true
	for f := range s.Fields() {
		switch f.Type().Underlying().(type) {
		case *types.Signature, *types.Interface:
			return true
		}
		if !f.Exported() {
			return true
		}
		if inner := embeddedModuleStruct(f); inner != nil && structHoldsState(inner, seen) {
			return true
		}
	}
	return false
}

func embeddedModuleStruct(f *types.Var) *types.Struct {
	t := types.Unalias(f.Type())
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	n, ok := t.(*types.Named)
	if !f.Embedded() || !ok || n.Obj().Pkg() == nil || !strings.HasPrefix(n.Obj().Pkg().Path(), modulesPath) {
		return nil
	}
	s, _ := n.Underlying().(*types.Struct)
	return s
}

func exportedMethods(t types.Type) []*types.Func {
	set := types.NewMethodSet(t)
	var out []*types.Func
	for i := range set.Len() {
		if f := set.At(i).Obj().(*types.Func); f.Exported() {
			out = append(out, f)
		}
	}
	return out
}

func (w *typeWalk) inHomeTree(n *types.Named) bool {
	p := n.Obj().Pkg()
	return p != nil && (p.Path() == w.home || strings.HasPrefix(p.Path(), w.home+"/"))
}

func (w *typeWalk) signature(at string, sig *types.Signature, position, scope TypePosition) {
	for v := range sig.Params().Variables() {
		outer := w.scope
		w.scope = scope
		w.walk(at+"("+v.Name()+")", v.Type(), false, position)
		w.scope = outer
	}
	for v := range sig.Results().Variables() {
		w.reach(v.Type())
	}
}

func methodParamPosition(name string, sig *types.Signature, errorReceiver bool) TypePosition {
	if errorReceiver && sig.Params().Len() == 1 && sig.Results().Len() == 1 && dependencyTypeName(sig.Results().At(0).Type()) == "bool" {
		if name == "As" && dependencyTypeName(sig.Params().At(0).Type()) == "any" {
			return ErrorsAsTarget
		}
	}
	return MethodParam
}

func dependencyTypeName(t types.Type) string {
	if i, ok := types.Unalias(t).(*types.Interface); ok && i.Empty() {
		return "any"
	}
	return types.TypeString(types.Unalias(t), nil)
}

func isErrorType(n *types.Named) bool {
	if strings.HasSuffix(n.Obj().Name(), "Deps") || types.IsInterface(n) {
		return false
	}
	iface := types.Universe.Lookup("error").Type().Underlying().(*types.Interface)
	return types.Implements(n, iface) || types.Implements(types.NewPointer(n), iface)
}

func (w *typeWalk) allows(t types.Type, position TypePosition) bool {
	name := dependencyTypeName(t)
	for _, a := range w.allowed {
		for _, p := range a.Places {
			if p.Type == name && (p.At == Anywhere || p.At == position || p.At == w.scope) {
				w.report.Used[a.Name] = true
				return true
			}
		}
	}
	return false
}

func (w *typeWalk) fields(at string, s *types.Struct, full bool) {
	for f := range s.Fields() {
		if w.excepted(s, f) {
			continue
		}
		if full || f.Exported() || f.Embedded() {
			w.walk(at+"."+f.Name(), f.Type(), f.Embedded(), Anywhere)
		}
	}
}

func (w *typeWalk) excepted(s *types.Struct, f *types.Var) bool {
	if s != w.deps {
		return false
	}
	for _, e := range w.exceptions {
		if e.Field == f.Name() && e.Type == types.TypeString(types.Unalias(f.Type()), nil) {
			w.report.Excepted[e.String()] = true
			return true
		}
	}
	return false
}

func (w *typeWalk) reject(at string, t types.Type, kind string) {
	w.report.Violations = append(w.report.Violations, fmt.Sprintf("%s：%s 是%s", at, types.TypeString(t, nil), kind))
}

func (w *typeWalk) walk(at string, t types.Type, embedded bool, position TypePosition) {
	t = types.Unalias(t)
	if w.allows(t, position) {
		return
	}
	switch u := t.(type) {
	case *types.Basic:
		if u.Kind() == types.UnsafePointer {
			w.reject(at, t, " unsafe 指標")
		}
	case *types.Pointer:
		w.walk(at, u.Elem(), embedded, Anywhere)
	case *types.Slice:
		w.walk(at+"[]", u.Elem(), false, Anywhere)
	case *types.Array:
		w.walk(at+"[]", u.Elem(), false, Anywhere)
	case *types.Map:
		w.walk(at+"[鍵]", u.Key(), false, Anywhere)
		w.walk(at+"[值]", u.Elem(), false, Anywhere)
	case *types.Struct:
		w.fields(at, u, true)
	case *types.Named:
		w.named(at, u, embedded)
	case *types.Signature:
		w.reject(at, t, "函式")
	case *types.Interface:
		w.reject(at, t, "介面")
	default:
		w.reject(at, t, "不准許的型別")
	}
}

func (w *typeWalk) named(at string, n *types.Named, embedded bool) {
	for arg := range n.TypeArgs().Types() {
		w.walk(at+"[型別參數]", arg, false, Anywhere)
	}
	switch u := n.Underlying().(type) {
	case *types.Interface:
		w.reject(at, n, "介面")
	case *types.Signature:
		w.reject(at, n, "函式")
	default:
		w.contents(at, n, u, embedded)
	}
}

func (w *typeWalk) contents(at string, n *types.Named, u types.Type, embedded bool) {
	object := !embedded && !strings.HasSuffix(n.Obj().Name(), "Deps") && w.moduleObject(n)
	outer := w.scope
	defer func() { w.scope = outer }()
	if strings.HasSuffix(n.Obj().Name(), "Deps") {
		w.scope = Anywhere
	}
	key := walkKey{n, !object, w.scope}
	if w.seen[key] {
		return
	}
	w.seen[key] = true
	before := len(w.report.Violations)
	if s, ok := u.(*types.Struct); ok {
		w.fields(at, s, !object)
	} else {
		w.walk(at, u, false, Anywhere)
	}
	if len(w.report.Violations) > before {
		delete(w.seen, key)
	}
}

func (w *typeWalk) moduleObject(n *types.Named) bool {
	p := n.Obj().Pkg()
	if p == nil {
		return false
	}
	inModule := strings.HasPrefix(p.Path(), modulesPath)
	if rest, ok := strings.CutPrefix(p.Path(), platformPath); ok {
		inModule = slices.Contains(w.modules, rest)
	}
	return inModule && len(exportedMethods(types.NewPointer(n))) > 0
}

func CheckConversionList(violations map[string][]string, unconverted []string) []string {
	var problems []string
	for _, m := range slices.Sorted(maps.Keys(violations)) {
		listed := slices.Contains(unconverted, m)
		switch {
		case !listed && len(violations[m]) > 0:
			for _, v := range violations[m] {
				problems = append(problems, fmt.Sprintf("模組 %s 不符合型別允許清單：%s", m, v))
			}
		case listed && len(violations[m]) == 0:
			problems = append(problems, fmt.Sprintf("模組 %s 已經符合型別允許清單，從 UnconvertedModules 移除", m))
		}
	}
	for _, m := range unconverted {
		if _, ok := violations[m]; !ok {
			problems = append(problems, fmt.Sprintf("UnconvertedModules 的 %s 沒有模組目錄，移除", m))
		}
	}
	return problems
}

func CheckAllowedTypesUsed(allowed []AllowedType, used map[string]bool) []string {
	var problems []string
	for _, a := range allowed {
		if !used[a.Name] {
			problems = append(problems, fmt.Sprintf("准許清單的 %s 沒有任何已轉換模組在用，移除", a.Name))
		}
	}
	return problems
}

func CheckExceptionsUsed(exceptions []DependencyException, used map[string]bool) []string {
	var problems []string
	for _, e := range exceptions {
		if !used[e.String()] {
			problems = append(problems, fmt.Sprintf("暫時例外 %s 沒有對應的欄位，移除", e))
		}
	}
	return problems
}

type listedPackage struct {
	ImportPath string
	Export     string
	Imports    []string
	Dir        string
	GoFiles    []string
}

func decodeList(root string, cmd *exec.Cmd) ([]listedPackage, error) {
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list 失敗：%w\n%s", err, stderr.String())
	}
	dec := json.NewDecoder(strings.NewReader(string(out)))
	var pkgs []listedPackage
	for {
		var p listedPackage
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			return pkgs, nil
		} else if err != nil {
			return nil, err
		}
		pkgs = append(pkgs, p)
	}
}

func LoadModuleRoots(ctx context.Context, root string, modules []string) (map[string]*types.Package, error) {
	listed, err := decodeList(root, exec.CommandContext(ctx, "go", "list", "-export", "-deps", "-json=ImportPath,Export", "./internal/modules/..."))
	if err != nil {
		return nil, err
	}
	imp := listedImporter(token.NewFileSet(), listed)
	out := map[string]*types.Package{}
	for _, m := range modules {
		pkg, err := imp.Import(modulesPath + m)
		if err != nil {
			return nil, err
		}
		out[m] = pkg
	}
	return out, nil
}

func listedImporter(fset *token.FileSet, listed []listedPackage) types.Importer {
	exports := map[string]string{}
	for _, p := range listed {
		exports[p.ImportPath] = p.Export
	}
	return importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		if exports[path] == "" {
			return nil, fmt.Errorf("沒有 %s 的 export 資料", path)
		}
		return os.Open(exports[path])
	})
}

func isTestDouble(importPath string) bool {
	rest, ok := strings.CutPrefix(importPath, modulesPath)
	if !ok {
		return false
	}
	module, sub, _ := strings.Cut(rest, "/")
	return sub == module+"test"
}

func TestDoubleImportProblems(filename string, src []byte) ([]string, error) {
	if strings.HasSuffix(filename, "_test.go") || strings.HasPrefix(filename, "internal/testkit/") {
		return nil, nil
	}
	f, err := parser.ParseFile(token.NewFileSet(), filename, src, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return nil, err
		}
		if isTestDouble(path) && !strings.HasPrefix(ModulePath+"/"+filename, path+"/") {
			problems = append(problems, fmt.Sprintf("%s：測試替身 %s 只有測試檔與 internal/testkit 可以 import", filename, path))
		}
	}
	return problems, nil
}

func PackageVarAssignments(fset *token.FileSet, files []*ast.File, info *types.Info) []string {
	var problems []string
	report := func(e ast.Expr) {
		if v := packageVarOf(e, info); v != nil {
			pos := fset.Position(e.Pos())
			problems = append(problems, fmt.Sprintf("%s:%d：套件變數 %s.%s 不得在宣告以外改寫", pos.Filename, pos.Line, v.Pkg().Name(), v.Name()))
		}
	}
	for _, file := range files {
		if ast.IsGenerated(file) {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				if x.Tok != token.DEFINE {
					for _, lhs := range x.Lhs {
						report(lhs)
					}
				}
			case *ast.IncDecStmt:
				report(x.X)
			case *ast.UnaryExpr:
				if v := packageVarOf(x.X, info); x.Op == token.AND && v != nil && carriesCode(v.Type(), map[types.Type]bool{}) {
					report(x.X)
				}
			case *ast.SelectorExpr:
				if s := info.Selections[x]; s != nil && s.Kind() == types.MethodVal && isSharedCell(s.Recv()) {
					report(x.X)
				}
			}
			return true
		})
	}
	return problems
}

func carriesCode(t types.Type, seen map[types.Type]bool) bool {
	t = types.Unalias(t)
	if seen[t] {
		return false
	}
	seen[t] = true
	switch u := t.Underlying().(type) {
	case *types.Signature, *types.Interface:
		return true
	case *types.Struct:
		for f := range u.Fields() {
			if carriesCode(f.Type(), seen) {
				return true
			}
		}
	case *types.Map:
		return carriesCode(u.Key(), seen) || carriesCode(u.Elem(), seen)
	case interface{ Elem() types.Type }:
		return carriesCode(u.Elem(), seen)
	}
	return false
}

func isSharedCell(t types.Type) bool {
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := types.Unalias(t).(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return false
	}
	path := n.Obj().Pkg().Path()
	return path == "sync/atomic" || path == "sync" && (n.Obj().Name() == "Map" || n.Obj().Name() == "Pool")
}

func packageVarOf(e ast.Expr, info *types.Info) *types.Var {
	for {
		var id *ast.Ident
		switch x := ast.Unparen(e).(type) {
		case *ast.Ident:
			id = x
		case *ast.SelectorExpr:
			id = x.Sel
			if info.Selections[x] != nil {
				e = x.X
				continue
			}
		case *ast.IndexExpr:
			e = x.X
			continue
		case *ast.StarExpr:
			e = x.X
			continue
		default:
			return nil
		}
		v, ok := info.Uses[id].(*types.Var)
		if !ok || v.Pkg() == nil || v.Parent() != v.Pkg().Scope() || !strings.HasPrefix(v.Pkg().Path(), modulesPath) {
			return nil
		}
		return v
	}
}

func ModulePackageVarAssignments(ctx context.Context, root string) ([]string, error) {
	listed, err := decodeList(root, exec.CommandContext(ctx, "go", "list", "-export", "-deps", "-json=ImportPath,Export,Dir,GoFiles", "./internal/modules/..."))
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	imp := listedImporter(fset, listed)
	var problems []string
	for _, p := range listed {
		if moduleOfImport(p.ImportPath) == "" || isTestDouble(p.ImportPath) {
			continue
		}
		var files []*ast.File
		for _, name := range p.GoFiles {
			f, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, parser.ParseComments)
			if err != nil {
				return nil, err
			}
			files = append(files, f)
		}
		info := &types.Info{Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
		if _, err := (&types.Config{Importer: imp}).Check(p.ImportPath, fset, files, info); err != nil {
			return nil, err
		}
		problems = append(problems, PackageVarAssignments(fset, files, info)...)
	}
	return problems, nil
}

func moduleOfImport(importPath string) string {
	rest, ok := strings.CutPrefix(importPath, modulesPath)
	if !ok {
		return ""
	}
	module, _, _ := strings.Cut(rest, "/")
	return module
}

func ModuleImports(ctx context.Context, root string) (map[string]map[string]bool, error) {
	listed, err := decodeList(root, exec.CommandContext(ctx, "go", "list", "-json=ImportPath,Imports", "./internal/modules/..."))
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]bool{}
	for _, p := range listed {
		if isTestDouble(p.ImportPath) {
			continue
		}
		for _, imp := range p.Imports {
			addEdge(out, moduleOfImport(p.ImportPath), moduleOfImport(imp))
		}
	}
	return out, nil
}

func addEdge(edges map[string]map[string]bool, from, to string) {
	if from == "" || to == "" || from == to {
		return
	}
	if edges[from] == nil {
		edges[from] = map[string]bool{}
	}
	edges[from][to] = true
}

func PublishedViewRefs(root string, modules []string) (map[string]map[string]bool, error) {
	out := map[string]map[string]bool{}
	for _, m := range modules {
		dir := os.DirFS(filepath.Join(root, "internal", "modules", m))
		err := fs.WalkDir(dir, ".", func(path string, entry fs.DirEntry, err error) error {
			if err == nil && entry.IsDir() && (entry.Name() == "migrations" || entry.Name() == "testdata") {
				return fs.SkipDir
			}
			if err != nil || entry.IsDir() || filepath.Ext(path) != ".sql" {
				return err
			}
			b, err := fs.ReadFile(dir, path)
			if err != nil {
				return err
			}
			sql := " " + strings.NewReplacer("(", " ", "\n", " ", "\t", " ", ",", " ").Replace(StripSQLComments(string(b)))
			for _, owner := range modules {
				if strings.Contains(sql, " "+owner+".pub_") {
					addEdge(out, m, owner)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func CheckUnusedEdges(deps map[string][]string, imports, views map[string]map[string]bool, unconverted []string) []string {
	var problems []string
	for _, from := range slices.Sorted(maps.Keys(deps)) {
		if slices.Contains(unconverted, from) {
			continue
		}
		for _, to := range deps[from] {
			if !imports[from][to] && !views[from][to] {
				problems = append(problems, fmt.Sprintf("依賴表的 %s → %s 沒有正式程式的 import 或 pub_* 查詢在用，從 internal/arch/modules.go 移除", from, to))
			}
		}
	}
	return problems
}

func TestPortsDeclarationProblems(filename string, src []byte) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), filename, src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	declares := false
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == testPortsFunc {
			declares = true
		}
	}
	if !declares {
		return nil, nil
	}
	for _, group := range f.Comments {
		for _, c := range group.List {
			if c.Pos() < f.Package && constraint.IsGoBuild(c.Text) {
				expr, err := constraint.Parse(c.Text)
				if err != nil {
					return nil, err
				}
				if expr.String() == testPortsBuildExpr {
					return nil, nil
				}
			}
		}
	}
	return []string{fmt.Sprintf("%s：%s 只能在 //go:build %s 下編譯", filename, testPortsFunc, testPortsBuildExpr)}, nil
}

func UsesTestPorts(filename string, src []byte) (bool, error) {
	f, err := parser.ParseFile(token.NewFileSet(), filename, src, 0)
	if err != nil {
		return false, err
	}
	modules := map[string]bool{}
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return false, err
		}
		if m := moduleOfImport(path); m != "" && path == modulesPath+m {
			if imp.Name != nil {
				m = imp.Name.Name
			}
			modules[m] = true
		}
	}
	own := strings.HasPrefix(filename, "internal/modules/")
	found := false
	declared := map[*ast.Ident]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			declared[x.Name] = true
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && x.Sel.Name == testPortsFunc && modules[id.Name] {
				found = true
			}
			declared[x.Sel] = true
		case *ast.Ident:
			if own && x.Name == testPortsFunc && !declared[x] {
				found = true
			}
		}
		return true
	})
	return found, nil
}

func CheckTestPortsUsers(found, listed []string) []string {
	var problems []string
	for _, f := range found {
		if !slices.Contains(listed, f) {
			problems = append(problems, fmt.Sprintf("%s 用了 %s 但沒列在 TestPortsUsers：改用真的模組，確實需要替身才列入", f, testPortsFunc))
		}
	}
	for _, f := range listed {
		if !slices.Contains(found, f) {
			problems = append(problems, fmt.Sprintf("TestPortsUsers 的 %s 已經沒用 %s，移除", f, testPortsFunc))
		}
	}
	return problems
}
