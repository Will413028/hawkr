package arch

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/idcolumns"
)

var typedIDExceptions = map[string]string{
	"internal/modules/catalog/internal/product/read.go SingleSkuID":          "summaryRow 照抄 sqlc 的列；來源是 ::uuid 運算式，sqlc 不套 override，在 summary() 轉成 ids.SkuID",
	"internal/httpapi/buyer/blocks.go ids.From":                              "多型來源（ADR D2）：來源是內容作者 social.Actor.ID（依 Kind 是買家或店）",
	"internal/httpapi/seller/app.go ids.From":                                "多型來源（ADR D2）：來源是追蹤者清單 buyer.Item.ID（依清單種類是買家或店）",
	"internal/httpapi/seller/blocks.go ids.From":                             "多型來源（ADR D2）：來源是內容作者 social.Actor.ID",
	"internal/httpapi/social/public.go ids.From":                             "多型來源（ADR D2）：來源是 social.Actor.ID",
	"internal/modules/notification/internal/intake/blocks.go ids.From":       "多型來源（ADR D2）：來源是 registry.Principal.ID（依 Side 是買家或店）",
	"internal/modules/notification/internal/registry/content.go ids.From":    "多型來源（ADR D2）：來源是回覆對象、作者與分頁游標，依受眾是買家或店",
	"internal/modules/notification/internal/registry/governance.go ids.From": "多型來源（ADR D2）：來源是 ReporterRef.ID（依受眾是買家或店）",
	"internal/modules/notification/internal/registry/resolve.go ids.From":    "多型來源（ADR D2）：來源是 registry.Principal.ID",
	"internal/modules/social/internal/actor/actor.go ids.From":               "多型來源（ADR D2）：來源是 Actor.ID（依 Kind 是買家或店）",
}

func TestConvertedIDKindsKeepTheirTypes(t *testing.T) {
	root := moduleRoot(t)
	used := map[string]bool{}
	scanned := 0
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
			violations, err := CheckTypedIDs(filepath.ToSlash(rel), src, idcolumns.Converted)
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
	}{
		"參數":          {"internal/a.go", head + "func f(skuID uuid.UUID) {}\n", []string{"skuID"}},
		"切片參數與指標欄位":   {"internal/a.go", head + "func f(skuIDs []uuid.UUID) {}\ntype t struct{ SingleSkuID *uuid.UUID }\n", []string{"skuIDs", "SingleSkuID"}},
		"具名結果與方法結果":   {"internal/a.go", head + "func f() (newSKUID uuid.UUID) { return }\ntype i interface{ SkuIDs() []uuid.UUID }\n", []string{"newSKUID", "SkuIDs"}},
		"區域變數":        {"internal/a.go", head + "func f() {\n\tvar skuID uuid.UUID\n\tskuIDs := make([]uuid.UUID, 0)\n\t_, _ = skuID, skuIDs\n}\n", []string{"skuID", "skuIDs"}},
		"型別對了":        {"internal/a.go", head + "func f(skuID ids.SkuID, productID uuid.UUID) {}\n", nil},
		"以 kind 查別的值": {"internal/a.go", head + "func AccountIDBySkuID() uuid.UUID { return uuid.Nil() }\nfunc CurrentSkuID() uuid.UUID { return uuid.Nil() }\n", []string{"CurrentSkuID"}},
		"服務層轉型":       {"internal/a.go", head + "func f(id uuid.UUID) { _ = ids.From[ids.SkuID](id) }\n", []string{"ids.From"}},
		"store 邊界轉型":  {"internal/a.go", store + "func f(id uuid.UUID) { _ = ids.From[ids.SkuID](id) }\n", nil},
		"rpc 轉型":      {"internal/httpapi/rpc/a.go", head + "func f(id uuid.UUID) { _ = ids.FromPtr[ids.SkuID](&id) }\n", nil},
	} {
		got, err := CheckTypedIDs(c.file, []byte(c.src), []string{"SkuID"})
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
