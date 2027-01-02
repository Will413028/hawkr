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
