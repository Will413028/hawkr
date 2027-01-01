package read

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var orderCarryingResults = []string{"Order", "OrderPage", "OrderDetail", "AfterSalePage", "AfterSaleView", "AdminOrderDetail"}

var notReadByStores = []string{"ListOrders", "BuyerOrderView", "BuyerAfterSales", "BuyerAfterSale", "AfterSale", "SearchOrders", "AdminOrderView"}

func returnsOrders(fn *ast.FuncDecl) bool {
	if fn.Type.Results == nil {
		return false
	}
	found := false
	for _, field := range fn.Type.Results.List {
		ast.Inspect(field.Type, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && slices.Contains(orderCarryingResults, sel.Sel.Name) {
				found = true
			}
			return true
		})
	}
	return found
}

func callsMask(fn *ast.FuncDecl) bool {
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if name, ok := call.Fun.(*ast.Ident); ok && name.Name == "maskForStore" {
				found = true
			}
		}
		return true
	})
	return found
}

func unmaskedReads(files []*ast.File) []string {
	var out []string
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || !fn.Name.IsExported() || !returnsOrders(fn) {
				continue
			}
			if !slices.Contains(notReadByStores, fn.Name.Name) && !callsMask(fn) {
				out = append(out, fn.Name.Name)
			}
		}
	}
	return out
}

func TestEveryStoreReadMasksTheHiddenRecipient(t *testing.T) {
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	if got := unmaskedReads(files); len(got) != 0 {
		t.Fatalf("these reads return orders without maskForStore; mask them or list them as not read by stores: %v", got)
	}
}

func TestTheMaskGuardCatchesAnUnmaskedRead(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "x.go", `package read
func (s *Service) StoreExport(storeID uuid.UUID) ([]model.Order, error) { return nil, nil }
func (s *Service) StoreMasked(storeID uuid.UUID) (o model.Order, err error) { maskForStore(&o); return }`, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := unmaskedReads([]*ast.File{file}); !slices.Equal(got, []string{"StoreExport"}) {
		t.Fatalf("unmasked = %v", got)
	}
}
