//go:build integration

package catalog

import (
	"slices"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (f *productFixture) flipToUSD(id ids.ProductID) {
	f.t.Helper()
	f.exec(`ALTER TABLE catalog.product_skus DROP CONSTRAINT skus_product_currency_fkey`)
	f.exec(`ALTER TABLE catalog.products DROP CONSTRAINT products_currency_check`)
	f.exec(`UPDATE catalog.products SET currency = 'USD' WHERE id = $1`, id)
}

func TestPriceFilterComparesOnlyProductsInTheFilterCurrency(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	s, acct := f.store()
	twd := f.priced(s, acct, "twd", price(100))
	usd := f.priced(s, acct, "usd", price(100))
	f.flipToUSD(usd.ID)
	lo := int64(50)
	for name, fl := range map[string]struct {
		currency string
		want     ids.ProductID
		other    ids.ProductID
	}{
		"TWD": {"TWD", twd.ID, usd.ID},
		"USD": {"USD", usd.ID, twd.ID},
	} {
		filter := PublicFilter{StoreIDs: []ids.StoreID{s}, PriceMin: &lo, PriceCurrency: fl.currency}
		page, err := f.m.ListPublicProducts(f.ct, f.clock(), filter, SortLatest, nil, 50)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.ids(page); !slices.Equal(got, []ids.ProductID{fl.want}) {
			t.Errorf("%s list = %v, want only %v (not %v)", name, got, fl.want, fl.other)
		}
		n, err := f.m.CountPublicProducts(f.ct, f.clock(), filter, 100)
		if err != nil || n.Size != 1 {
			t.Errorf("%s count = %+v, %v, want 1", name, n, err)
		}
	}
	all, err := f.m.ListPublicProducts(f.ct, f.clock(), PublicFilter{StoreIDs: []ids.StoreID{s}}, SortLatest, nil, 50)
	if err != nil || len(all.Items) != 2 {
		t.Fatalf("without a price filter both currencies are listed: %d %v", len(all.Items), err)
	}
}

func TestRuleCollectionComparesPricesInTheCollectionsOwnCurrency(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	s, acct := f.store()
	twd := f.priced(s, acct, "twd", price(100))
	usd := f.priced(s, acct, "usd", price(100))
	f.flipToUSD(usd.ID)
	lo := int64(50)
	c, err := f.m.AdminCreateCollection(f.ct, collectionActor, CollectionInput{Kind: CollectionRule, Name: "priced", Sort: SortLatest, Filter: PublicFilter{StoreIDs: []ids.StoreID{s}, PriceMin: &lo, PriceCurrency: "TWD"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.collectionIDs(c.ID, 50); !slices.Equal(got, []ids.ProductID{twd.ID}) {
		t.Fatalf("collection products = %v, want only %v (not the %v priced in another currency)", got, twd.ID, usd.ID)
	}
	read, err := f.m.AdminGetCollection(f.ct, c.ID)
	if err != nil || read.Filter.PriceCurrency != "TWD" {
		t.Fatalf("the collection keeps its own currency: %+v, %v", read.Filter, err)
	}
}
