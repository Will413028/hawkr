//go:build integration

package catalog

import (
	"errors"
	"maps"
	"slices"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const testBuyerCurrency = "TWD"

func (f *productFixture) leavesInTwoTopCategories() (first, second, firstTop ids.CategoryID) {
	f.t.Helper()
	rows, err := f.d.Pool().Query(f.ct, `SELECT id, parent_id FROM catalog.categories WHERE parent_id IS NOT NULL ORDER BY parent_id, id`)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, parent ids.CategoryID
		if err := rows.Scan(&id, &parent); err != nil {
			f.t.Fatal(err)
		}
		switch {
		case first.IsZero():
			first, firstTop = id, parent
		case parent != firstTop:
			return first, id, firstTop
		}
	}
	f.t.Fatal("need leaves under two top categories")
	return first, second, firstTop
}

func (f *productFixture) inCategory(storeID ids.StoreID, acct ids.AccountID, leaf ids.CategoryID, title string, skus ...SkuInput) Product {
	f.t.Helper()
	in := f.input(title)
	in.CategoryID, in.Skus = leaf, skus
	return f.active(storeID, acct, in)
}

func (f *productFixture) options(filter PublicFilter) FilterOptions {
	f.t.Helper()
	out, err := f.m.PublicFilterOptions(f.ct, f.clock(), filter, testBuyerCurrency, 1000)
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

func categoryCounts(t *testing.T, o FilterOptions) map[ids.CategoryID]int32 {
	t.Helper()
	if !slices.IsSortedFunc(o.Categories, func(a, b CategoryCount) int { return a.CategoryID.Compare(b.CategoryID) }) {
		t.Fatalf("categories are not in a fixed order: %v", o.Categories)
	}
	out := map[ids.CategoryID]int32{}
	for _, c := range o.Categories {
		out[c.CategoryID] = c.Count
	}
	return out
}

type optionsFixture struct {
	*productFixture
	store        ids.StoreID
	account      ids.AccountID
	a, b, topOfA ids.CategoryID
}

func newOptionsFixture(t *testing.T) optionsFixture {
	t.Helper()
	f := newProductFixture(t)
	s, acct := f.store()
	a, b, topA := f.leavesInTwoTopCategories()
	o := optionsFixture{productFixture: f, store: s, account: acct, a: a, b: b, topOfA: topA}
	f.inCategory(s, acct, a, "山藥片", price(100))
	f.inCategory(s, acct, a, "山藥粉", discounted(500, 600))
	f.inCategory(s, acct, b, "茶葉", discounted(900, 950))
	return o
}

func TestFilterOptionsCategoriesIgnoreTheSelectedCategories(t *testing.T) {
	t.Parallel()
	f := newOptionsFixture(t)
	got := categoryCounts(t, f.options(PublicFilter{CategoryIDs: []ids.CategoryID{f.a}}))
	if want := map[ids.CategoryID]int32{f.a: 2, f.b: 1}; !maps.Equal(got, want) {
		t.Fatalf("category counts = %v, want %v", got, want)
	}
	if total := f.options(PublicFilter{CategoryIDs: []ids.CategoryID{f.a}}).Total; total.Size != 2 || total.LowerBound {
		t.Fatalf("the total applies the categories: %+v", total)
	}
}

func TestFilterOptionsOnSaleCountFollowsTheOtherConditionsOnly(t *testing.T) {
	t.Parallel()
	f := newOptionsFixture(t)
	for name, filter := range map[string]PublicFilter{"unchecked": {}, "checked": {OnSale: true}} {
		if got := f.options(filter).OnSaleCount; got != 2 {
			t.Errorf("%s: on sale count = %d, want 2", name, got)
		}
	}
	if got := categoryCounts(t, f.options(PublicFilter{OnSale: true})); !maps.Equal(got, map[ids.CategoryID]int32{f.a: 1, f.b: 1}) {
		t.Fatalf("the categories apply on_sale: %v", got)
	}
}

func TestFilterOptionsPriceRangeIgnoresThePriceBounds(t *testing.T) {
	t.Parallel()
	f := newOptionsFixture(t)
	lo, hi := int64(400), int64(600)
	filter := PublicFilter{PriceMin: &lo, PriceMax: &hi, PriceCurrency: testBuyerCurrency}
	got := f.options(filter)
	if got.Price == nil || *got.Price != (PriceRange{Min: 100, Max: 900, Currency: testBuyerCurrency}) {
		t.Fatalf("price range = %+v, want 100..900", got.Price)
	}
	if counts := categoryCounts(t, got); !maps.Equal(counts, map[ids.CategoryID]int32{f.a: 1}) {
		t.Fatalf("the categories apply the price bounds: %v", counts)
	}
	if got.OnSaleCount != 1 {
		t.Fatalf("the sale count applies the price bounds: %d", got.OnSaleCount)
	}
}

func TestFilterOptionsPriceRangeKeepsCategoriesWithoutACountedProduct(t *testing.T) {
	t.Parallel()
	f := newOptionsFixture(t)
	lo, hi := int64(50), int64(200)
	got := f.options(PublicFilter{PriceMin: &lo, PriceMax: &hi, PriceCurrency: testBuyerCurrency})
	if counts := categoryCounts(t, got); !maps.Equal(counts, map[ids.CategoryID]int32{f.a: 1}) {
		t.Fatalf("only the category with a product inside the bounds is listed: %v", counts)
	}
	if got.Price == nil || got.Price.Max != 900 {
		t.Fatalf("price range = %+v, want max 900 from the category without a counted product", got.Price)
	}
}

func TestFilterOptionsOfATopCategoryKeepSaleAndPriceInside(t *testing.T) {
	t.Parallel()
	f := newOptionsFixture(t)
	got := f.options(PublicFilter{CategoryIDs: []ids.CategoryID{f.topOfA}})
	if got.OnSaleCount != 1 {
		t.Errorf("on sale count = %d, want 1", got.OnSaleCount)
	}
	if got.Price == nil || got.Price.Min != 100 || got.Price.Max != 500 {
		t.Errorf("price range = %+v, want 100..500", got.Price)
	}
	if counts := categoryCounts(t, got); !maps.Equal(counts, map[ids.CategoryID]int32{f.a: 2, f.b: 1}) {
		t.Errorf("the category counts are not limited by the selection: %v", counts)
	}
}

func TestFilterOptionsMatchTheKeywordAndAreEmptyWithoutMatches(t *testing.T) {
	t.Parallel()
	f := newOptionsFixture(t)
	got := f.options(PublicFilter{Query: "山藥"})
	if counts := categoryCounts(t, got); !maps.Equal(counts, map[ids.CategoryID]int32{f.a: 2}) {
		t.Fatalf("keyword categories = %v", counts)
	}
	none := f.options(PublicFilter{Query: "沒有這種商品"})
	if len(none.Categories) != 0 || none.OnSaleCount != 0 || none.Price != nil {
		t.Fatalf("no match: %+v", none)
	}
}

func TestFilterOptionsCountOnlyProductsBuyersSee(t *testing.T) {
	t.Parallel()
	f := newOptionsFixture(t)
	hidden, hiddenAccount := f.productFixture.store()
	f.inCategory(hidden, hiddenAccount, f.a, "hidden", discounted(1, 2))
	f.setExposable(hidden, false)
	f.create(f.store, f.account, f.input("draft"))
	got := f.options(PublicFilter{})
	if counts := categoryCounts(t, got); !maps.Equal(counts, map[ids.CategoryID]int32{f.a: 2, f.b: 1}) {
		t.Errorf("category counts = %v", counts)
	}
	if got.OnSaleCount != 2 {
		t.Errorf("on sale count = %d, want 2", got.OnSaleCount)
	}
	if got.Price == nil || got.Price.Min != 100 {
		t.Errorf("price range = %+v, want min 100", got.Price)
	}
}

func TestFilterOptionsPriceRangeIsOfTheBuyerCurrencyOnly(t *testing.T) {
	t.Parallel()
	f := newOptionsFixture(t)
	foreign := f.inCategory(f.store, f.account, f.b, "usd", price(5000))
	f.flipToUSD(foreign.ID)
	got := f.options(PublicFilter{})
	if got.Price == nil || got.Price.Max != 900 {
		t.Fatalf("price range = %+v, want max 900", got.Price)
	}
	if counts := categoryCounts(t, got); counts[f.b] != 2 {
		t.Fatalf("without a price condition the counts are not limited to a currency: %v", counts)
	}
}

func TestFilterOptionCountsAreExactBeyondTheTotalCap(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	s, _ := f.store()
	leaf := f.leaf()
	f.exec(`INSERT INTO catalog.products (id, store_id, category_id, title, status, first_published_at, min_price, max_price, currency, searchable_text, created_at, updated_at)
		SELECT uuidv7(), $1, $2, 'bulk' || i, 'ACTIVE', $3::timestamptz - (i || ' seconds')::interval, 100, 100, 'TWD', 'bulk' || i, $3, $3 FROM generate_series(1, 1005) i`, s, leaf, f.clock())
	f.exec(`INSERT INTO catalog.product_skus (id, product_id, price, compare_at_price, currency, stock_qty, created_at, updated_at)
		SELECT uuidv7(), id, 100, 200, currency, 1, $1, $1 FROM catalog.products`, f.clock())
	got := f.options(PublicFilter{})
	if counts := categoryCounts(t, got); counts[leaf] != 1005 {
		t.Errorf("category count = %v, want 1005", counts)
	}
	if got.OnSaleCount != 1005 {
		t.Errorf("on sale count = %d, want 1005", got.OnSaleCount)
	}
	if got.Total.Size != 1000 || !got.Total.LowerBound {
		t.Errorf("total = %+v, want the cap", got.Total)
	}
}

func (f *productFixture) collectionTotal(c Collection, after *CollectionCursor, limit int32) (CappedCount, ProductPage) {
	f.t.Helper()
	page, version, total, err := f.m.ListCollectionProductsWithTotal(f.ct, f.clock(), c.ID, after, 50, limit)
	if err != nil {
		f.t.Fatal(err)
	}
	if version != c.Version {
		f.t.Fatalf("version = %d, want %d", version, c.Version)
	}
	return total, page
}

func TestCollectionTotalCountsVisibleProductsOfBothKinds(t *testing.T) {
	t.Parallel()
	f := newOptionsFixture(t)
	hidden, hiddenAccount := f.productFixture.store()
	invisible := f.inCategory(hidden, hiddenAccount, f.a, "hidden", discounted(1, 2))
	f.setExposable(hidden, false)
	visible := f.priced(f.store, f.account, "listed", price(100))
	manual, err := f.m.AdminCreateCollection(f.ct, collectionActor, CollectionInput{Kind: CollectionManual, Name: "m", ProductIDs: []ids.ProductID{invisible.ID, visible.ID}})
	if err != nil {
		t.Fatal(err)
	}
	rule, err := f.m.AdminCreateCollection(f.ct, collectionActor, CollectionInput{Kind: CollectionRule, Name: "r", Sort: SortLatest, Filter: PublicFilter{OnSale: true}})
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		c    Collection
		want int32
	}{"manual": {manual, 1}, "rule": {rule, 2}} {
		total, page := f.collectionTotal(tc.c, nil, 1000)
		if total.Size != tc.want || total.LowerBound || len(page.Items) != int(tc.want) {
			t.Errorf("%s total = %+v with %d products, want %d", name, total, len(page.Items), tc.want)
		}
		if capped, _ := f.collectionTotal(tc.c, nil, 1); capped.Size != 1 || capped.LowerBound != (tc.want > 1) {
			t.Errorf("%s capped = %+v", name, capped)
		}
		stale := &CollectionCursor{Version: tc.c.Version + 1, After: ListCursor{Key: 0, ID: visible.ID.UUID()}}
		if _, _, _, err := f.m.ListCollectionProductsWithTotal(f.ct, f.clock(), tc.c.ID, stale, 50, 1000); !errors.Is(err, ErrCollectionCursorStale) {
			t.Errorf("%s: a token from another version is stale: %v", name, err)
		}
	}
	if _, _, _, err := f.m.ListCollectionProductsWithTotal(f.ct, f.clock(), ids.New[ids.CollectionID](uuid.NewV7), nil, 50, 1000); !errors.Is(err, ErrCollectionNotFound) {
		t.Fatalf("unknown collection: %v", err)
	}
}
