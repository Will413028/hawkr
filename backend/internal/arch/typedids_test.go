package arch

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/idcolumns"
)

var typedIDExceptions = map[string]string{
	"internal/platform/contentkind/ref.go ids.From":                         "ContentRef.Product() 的定義：Kind 是商品才轉（ADR D2）",
	"internal/modules/catalog/internal/product/read.go SingleSkuID":         "summaryRow 照抄 sqlc 的列；來源是 ::uuid 運算式，sqlc 不套 override，在 summary() 轉成 ids.SkuID",
	"internal/modules/notification/internal/registry/content.go ids.From":   "跨受眾共用的分頁游標（PageRequest.After）只在買家追蹤者分支入口轉一次；游標是 job 參數，維持 uuid.UUID（ADR D2）",
	"internal/modules/notification/internal/registry/principal.go ids.From": "Principal.Buyer() 的定義：Side 是買家才轉（ADR D2）",
	"internal/modules/social/internal/model/actor.go ids.From":              "Actor.Buyer() 的定義：Kind 是買家才轉（ADR D2）",
}

func TestConvertedIDKindsKeepTheirTypes(t *testing.T) {
	root := moduleRoot(t)
	used := map[string]bool{}
	scanned := 0
	known := slices.Collect(maps.Values(idcolumns.Columns))
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if name := d.Name(); name == "testdata" || name == "gen" || strings.HasSuffix(filepath.ToSlash(path), "/internal/store") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if generatedFile(src) {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			scanned++
			violations, err := CheckTypedIDs(filepath.ToSlash(rel), src, idcolumns.Converted, known)
			if err != nil {
				return err
			}
			for _, v := range violations {
				key := v.File + " " + v.Name
				if _, ok := typedIDExceptions[key]; ok {
					used[key] = true
					continue
				}
				t.Error(v)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if scanned == 0 {
		t.Fatal("沒有掃到任何檔")
	}
	for key := range typedIDExceptions {
		if !used[key] {
			t.Errorf("例外 %s 已經沒有對應的宣告，從名單拿掉", key)
		}
	}
}

func TestCheckTypedIDs(t *testing.T) {
	const head = "package x\n\nimport (\n\t\"uuid\"\n\n\t\"" + idsPackage + "\"\n)\n\n"
	const store = "package x\n\nimport (\n\t\"uuid\"\n\n\t\"" + ModulePath + "/internal/modules/catalog/internal/store\"\n\t\"" + idsPackage + "\"\n)\n\n"
	for name, c := range map[string]struct {
		file, src string
		want      []string
		kinds     []string
	}{
		"參數":             {"internal/a.go", head + "func f(skuID uuid.UUID) {}\n", []string{"skuID"}, nil},
		"切片參數與指標欄位":      {"internal/a.go", head + "func f(skuIDs []uuid.UUID) {}\ntype t struct{ SingleSkuID *uuid.UUID }\n", []string{"skuIDs", "SingleSkuID"}, nil},
		"具名結果與方法結果":      {"internal/a.go", head + "func f() (newSKUID uuid.UUID) { return }\ntype i interface{ SkuIDs() []uuid.UUID }\n", []string{"newSKUID", "SkuIDs"}, nil},
		"區域變數":           {"internal/a.go", head + "func f() {\n\tvar skuID uuid.UUID\n\tskuIDs := make([]uuid.UUID, 0)\n\t_, _ = skuID, skuIDs\n}\n", []string{"skuID", "skuIDs"}, nil},
		"型別對了":           {"internal/a.go", head + "func f(skuID ids.SkuID, productID uuid.UUID) {}\n", nil, nil},
		"以 kind 查別的值":    {"internal/a.go", head + "func AccountIDBySkuID() uuid.UUID { return uuid.Nil() }\nfunc CurrentSkuID() uuid.UUID { return uuid.Nil() }\n", []string{"CurrentSkuID"}, nil},
		"服務層轉型":          {"internal/a.go", head + "func f(id uuid.UUID) { _ = ids.From[ids.SkuID](id) }\n", []string{"ids.From"}, nil},
		"store 邊界轉型":     {"internal/a.go", store + "func f(id uuid.UUID) { _ = ids.From[ids.SkuID](id) }\n", nil, nil},
		"rpc 轉型":         {"internal/httpapi/rpc/a.go", head + "func f(id uuid.UUID) { _ = ids.FromPtr[ids.SkuID](&id) }\n", nil, nil},
		"訂單 ID":          {"internal/a.go", head + "func f(orderID, buyerOrderID uuid.UUID) {}\n", []string{"orderID", "buyerOrderID"}, nil},
		"別的種類不要求訂單型別":    {"internal/a.go", head + "func f(paymentOrderID, authorityOrderID uuid.UUID, paymentOrderIDs map[uuid.UUID]bool) {}\n", nil, nil},
		"別的種類標成訂單型別":     {"internal/a.go", head + "func f(paymentOrderID ids.OrderID, SourceAuthorityOrderIDs []ids.OrderID) {}\n", []string{"paymentOrderID", "SourceAuthorityOrderIDs"}, nil},
		"較長的種類換完後要求它的型別": {"internal/a.go", head + "func f(paymentOrderID uuid.UUID) {}\n", []string{"paymentOrderID"}, []string{"OrderID", "PaymentOrderID"}},
		"字中的大寫邊界":        {"internal/a.go", head + "func f(repaymentOrderID uuid.UUID) {}\n", []string{"repaymentOrderID"}, nil},
		"種類名從字中間開始不算":    {"internal/a.go", head + "func f(returnID uuid.UUID) {}\n", nil, []string{"TurnID"}},
	} {
		kinds := c.kinds
		if kinds == nil {
			kinds = []string{"SkuID", "BuyerID", "OrderID"}
		}
		got, err := CheckTypedIDs(c.file, []byte(c.src), kinds, slices.Collect(maps.Values(idcolumns.Columns)))
		if err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		var names []string
		for _, v := range got {
			names = append(names, v.Name)
		}
		if !slices.Equal(names, c.want) {
			t.Errorf("%s：%v，預期 %v", name, got, c.want)
		}
	}
}
