package arch

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCatalogNeverHardDeletesProductsOrSkus(t *testing.T) {
	root := filepath.Join(moduleRoot(t), "internal", "modules")
	scanned := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".sql") && !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		scanned++
		for _, hit := range CatalogHardDeletes(path, string(raw)) {
			t.Errorf("%s: %q：cart 等模組以 SKU ID 參照 catalog，商品與規格只能軟刪；要硬刪就由 catalog 發刪除事件、參照方在同一個 transaction 清掉", path, hit)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if scanned < 1000 {
		t.Fatalf("只掃了 %d 個檔，檢查範圍不對", scanned)
	}
}

func TestCatalogHardDeletesFlagsEveryForm(t *testing.T) {
	for _, c := range []struct{ path, src string }{
		{"q.sql", "DELETE FROM catalog.product_skus WHERE id = $1"},
		{"q.sql", "delete from catalog . products where id = $1"},
		{"q.sql", `DELETE FROM "catalog"."products" WHERE id = $1`},
		{"q.sql", "DELETE\n  FROM product_skus"},
		{"q.sql", "TRUNCATE TABLE catalog.product_skus"},
		{"q.sql", "truncate only products"},
		{"q.sql", "TRUNCATE catalog.categories, catalog.products"},
		{"q.sql", "TRUNCATE catalog.categories CASCADE"},
		{"x.go", "//go:embed db/migrations/*.sql\nvar f embed.FS\nconst q = `DELETE FROM catalog.product_skus WHERE id = $1`"},
		{"x.go", `_, err := tx.Exec(ctx, "DELETE FROM catalog.products WHERE id = $1")`},
	} {
		if len(CatalogHardDeletes(c.path, c.src)) == 0 {
			t.Errorf("沒抓到 %s：%q", c.path, c.src)
		}
	}
	for _, c := range []struct{ path, src string }{
		{"q.sql", "DELETE FROM catalog.product_images WHERE product_id = $1"},
		{"q.sql", "UPDATE catalog.product_skus SET deleted_at = $1"},
		{"q.sql", "-- DELETE FROM catalog.products\nSELECT 1"},
		{"q.sql", "DELETE FROM catalog.products_archive"},
		{"q.sql", "TRUNCATE cart.cart_lines"},
		{"x.go", "s = strings.TrimSpace(title)\nx := text.Truncate(name, 10)\nproducts := catalog.Products()"},
	} {
		if hits := CatalogHardDeletes(c.path, c.src); len(hits) != 0 {
			t.Errorf("誤報 %s %q：%v", c.path, c.src, hits)
		}
	}
}
