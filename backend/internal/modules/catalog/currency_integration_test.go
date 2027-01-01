//go:build integration

package catalog

import (
	"errors"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
)

func (f *productFixture) rejectsExec(name, sql string, args ...any) {
	f.t.Helper()
	if _, err := f.d.Pool().Exec(f.ct, sql, args...); err == nil {
		f.t.Errorf("%s: the database accepted it", name)
	}
}

func TestProductAndSkuStoreTheStoreCurrencyCopy(t *testing.T) {
	f := newProductFixture(t)
	storeID, acct := f.store()
	p := f.create(storeID, acct, f.input("山藥"))
	if p.Currency != "TWD" || len(p.Skus) != 1 || p.Skus[0].Currency != "TWD" {
		t.Fatalf("product currency %q, sku %+v", p.Currency, p.Skus)
	}
	if n := f.count(`SELECT count(*) FROM catalog.products p JOIN catalog.product_skus k ON k.product_id = p.id WHERE p.id = $1 AND p.currency = 'TWD' AND k.currency = 'TWD'`, p.ID); n != 1 {
		t.Fatalf("stored copies = %d, want 1", n)
	}
	read, err := f.m.Product(f.ct, storeID, p.ID)
	if err != nil || read.Currency != "TWD" || read.Skus[0].Currency != "TWD" {
		t.Fatalf("read back %+v, %v", read, err)
	}
}

func TestWriteRejectsAMoneyCurrencyThatIsNotTheStoreCurrency(t *testing.T) {
	f := newProductFixture(t)
	storeID, acct := f.store()
	up := media.Uploader{AccountID: acct}
	assertMismatch := func(name string, err error) {
		t.Helper()
		var bad *InvalidInputError
		if !errors.As(err, &bad) || bad.Field != "Skus[0].Price" || bad.Reason != ReasonCurrencyMismatch {
			t.Errorf("%s: want a currency mismatch on Skus[0].Price, got %v", name, err)
		}
	}
	in := f.input("山藥")
	in.Skus[0].Currency = "USD"
	_, err := createP(f.m, f.ct, storeID, up, in)
	assertMismatch("create", err)
	in.Skus[0].Currency = ""
	_, err = createP(f.m, f.ct, storeID, up, in)
	assertMismatch("create without a currency", err)
	if n := f.count(`SELECT count(*) FROM catalog.products WHERE store_id = $1`, storeID); n != 0 {
		t.Fatalf("a rejected create left %d products", n)
	}

	p := f.create(storeID, acct, f.input("好吃"))
	upd := f.input("好吃")
	upd.Skus[0].Currency = "USD"
	upd.Skus[0].Price = 999
	_, err = updateP(f.m, f.ct, storeID, up, p.ID, upd)
	assertMismatch("update", err)
	if n := f.count(`SELECT count(*) FROM catalog.product_skus WHERE product_id = $1 AND price = 100 AND currency = 'TWD'`, p.ID); n != 1 {
		t.Fatalf("a rejected update changed the sku: %d", n)
	}
}

func TestCurrencyColumnsAreRequiredAndLimitedToThePlatformTable(t *testing.T) {
	f := newProductFixture(t)
	storeID, acct := f.store()
	p := f.create(storeID, acct, f.input("山藥"))
	const insertProduct = `INSERT INTO catalog.products (id, store_id, category_id, title, status, min_price, max_price, currency, created_at, updated_at) SELECT uuidv7(), store_id, category_id, 'x', 'DRAFT', 1, 1, $2::text, now(), now() FROM catalog.products WHERE id = $1`
	f.exec(insertProduct, p.ID, "TWD")
	f.rejectsExec("product currency NULL", insertProduct, p.ID, nil)
	f.rejectsExec("product currency NULL on update", `UPDATE catalog.products SET currency = NULL WHERE id = $1`, p.ID)
	f.rejectsExec("product currency outside the table", `UPDATE catalog.products SET currency = 'USD' WHERE id = $1`, p.ID)
	f.rejectsExec("sku currency NULL", `UPDATE catalog.product_skus SET currency = NULL WHERE product_id = $1`, p.ID)
	f.rejectsExec("sku currency outside the table", `UPDATE catalog.product_skus SET currency = 'USD' WHERE product_id = $1`, p.ID)
}

func TestCollectionCurrencyExistsExactlyWhenThereIsAPriceFilter(t *testing.T) {
	f := newProductFixture(t)
	lo := int64(100)
	invalid := func(name string, in CollectionInput) {
		t.Helper()
		_, err := f.m.AdminCreateCollection(f.ct, collectionActor, in)
		var bad *InvalidInputError
		if !errors.As(err, &bad) || bad.Field != "Price" {
			t.Errorf("%s: want invalid Price, got %v", name, err)
		}
	}
	invalid("price without a currency", CollectionInput{Kind: CollectionRule, Name: "x", Filter: PublicFilter{PriceMin: &lo}})
	invalid("price in a currency outside the table", CollectionInput{Kind: CollectionRule, Name: "x", Filter: PublicFilter{PriceMin: &lo, PriceCurrency: "USD"}})
	invalid("currency without a price", CollectionInput{Kind: CollectionRule, Name: "x", Filter: PublicFilter{PriceCurrency: "TWD"}})

	priced, err := f.m.AdminCreateCollection(f.ct, collectionActor, CollectionInput{Kind: CollectionRule, Name: "priced", Sort: SortLatest, Filter: PublicFilter{PriceMin: &lo, PriceCurrency: "TWD"}})
	if err != nil || priced.Filter.PriceCurrency != "TWD" {
		t.Fatalf("priced collection %+v, %v", priced.Filter, err)
	}
	plain, err := f.m.AdminCreateCollection(f.ct, collectionActor, CollectionInput{Kind: CollectionRule, Name: "plain", Sort: SortLatest, Filter: PublicFilter{OnSale: true}})
	if err != nil || plain.Filter.PriceCurrency != "" {
		t.Fatalf("plain collection %+v, %v", plain.Filter, err)
	}
	if n := f.count(`SELECT count(*) FROM catalog.product_collections WHERE id = $1 AND currency IS NULL`, plain.ID); n != 1 {
		t.Fatalf("a collection without a price filter has a currency")
	}
	f.rejectsExec("currency without a price", `UPDATE catalog.product_collections SET currency = 'TWD' WHERE id = $1`, plain.ID)
	f.rejectsExec("price without a currency", `UPDATE catalog.product_collections SET currency = NULL WHERE id = $1`, priced.ID)
	f.rejectsExec("collection currency outside the table", `UPDATE catalog.product_collections SET currency = 'USD' WHERE id = $1`, priced.ID)
}
