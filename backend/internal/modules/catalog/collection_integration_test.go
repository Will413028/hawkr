//go:build integration

package catalog

import (
	"errors"
	"slices"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var collectionActor = adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "/hawkr.admin.catalog.v1.CatalogAdminService/CreateCollection"}

func (f *productFixture) priced(storeID ids.StoreID, acct ids.AccountID, title string, skus ...SkuInput) Product {
	f.t.Helper()
	in := f.input(title)
	in.Skus = skus
	if len(skus) > 1 {
		values := make([]string, len(skus))
		for i := range skus {
			values[i] = string(rune('a' + i))
			in.Skus[i].Option1 = values[i]
		}
		in.Axes = []Axis{{Name: "款式", Values: values}}
	}
	return f.active(storeID, acct, in)
}

func (f *productFixture) collectionIDs(id ids.CollectionID, size int32) []ids.ProductID {
	f.t.Helper()
	var out []ids.ProductID
	var after *CollectionCursor
	for {
		page, version, err := f.m.ListCollectionProducts(f.ct, f.clock(), id, after, size)
		if err != nil {
			f.t.Fatal(err)
		}
		out = append(out, f.ids(page)...)
		if page.Next == nil {
			return out
		}
		after = &CollectionCursor{Version: version, After: *page.Next}
	}
}

func price(p int64) SkuInput { return SkuInput{Currency: "TWD", Price: p, StockQty: 1} }

func discounted(p, was int64) SkuInput {
	return SkuInput{Currency: "TWD", Price: p, CompareAtPrice: &was, StockQty: 1}
}

func TestOnSaleMeansAnyLiveSkuHasACompareAtPrice(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	s, acct := f.store()
	plain := f.priced(s, acct, "plain", price(100))
	single := f.priced(s, acct, "single", discounted(100, 101))
	mixed := f.priced(s, acct, "mixed", price(100), discounted(200, 300))
	page, err := f.m.ListPublicProducts(f.ct, f.clock(), PublicFilter{StoreIDs: []ids.StoreID{s}, OnSale: true}, SortLatest, nil, 50)
	if err != nil {
		t.Fatal(err)
	}
	got := f.ids(page)
	if !slices.Contains(got, single.ID) || !slices.Contains(got, mixed.ID) || slices.Contains(got, plain.ID) || len(got) != 2 {
		t.Fatalf("on sale = a compare-at price on any live SKU: %v (plain %v)", got, plain.ID)
	}
	n, err := f.m.CountPublicProducts(f.ct, f.clock(), PublicFilter{StoreIDs: []ids.StoreID{s}, OnSale: true}, 100)
	if err != nil || n.Size != 2 {
		t.Fatalf("the count applies the same condition: %v %v", n, err)
	}
	all, err := f.m.ListPublicProducts(f.ct, f.clock(), PublicFilter{StoreIDs: []ids.StoreID{s}}, SortLatest, nil, 50)
	if err != nil || len(all.Items) != 3 {
		t.Fatalf("without on_sale nothing is filtered: %d %v", len(all.Items), err)
	}
}

func TestRuleCollectionListsOnlyMatchingVisibleProducts(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	a, aAcct := f.store()
	b, bAcct := f.store()
	cheap := f.priced(a, aAcct, "cheap", discounted(100, 150))
	dear := f.priced(a, aAcct, "dear", discounted(900, 950))
	f.priced(a, aAcct, "full price", price(300))
	hidden := f.priced(b, bAcct, "hidden store", discounted(200, 250))
	f.setExposable(b, false)
	c, err := f.m.AdminCreateCollection(f.ct, collectionActor, CollectionInput{
		Kind: CollectionRule, Name: " 特價 ", Filter: PublicFilter{StoreIDs: []ids.StoreID{a, b}, OnSale: true}, Sort: SortPriceAsc,
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "特價" || c.Version != 1 || c.Sort != SortPriceAsc {
		t.Fatalf("created collection: %+v", c)
	}
	if got := f.collectionIDs(c.ID, 1); !slices.Equal(got, []ids.ProductID{cheap.ID, dear.ID}) {
		t.Fatalf("matching visible products in the rule's order, page by page: %v (hidden %v)", got, hidden.ID)
	}
	var audits int
	f.must(f.d.Pool().QueryRow(f.ct, `SELECT count(*) FROM adminaudit.records WHERE target_type = 'catalog_collection' AND target_id = $1 AND admin_id = '00000000-0000-7000-8000-000000000007'`, c.ID.String()).Scan(&audits))
	if audits != 1 {
		t.Fatalf("one audit row for the create: %d", audits)
	}
}

func TestManualCollectionKeepsTheGivenOrderAndSkipsInvisibleProducts(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	s, acct := f.store()
	p1 := f.priced(s, acct, "one", price(100))
	p2 := f.priced(s, acct, "two", price(100))
	p3 := f.priced(s, acct, "three", price(100))
	draft := f.create(s, acct, f.input("draft"))
	c, err := f.m.AdminCreateCollection(f.ct, collectionActor, CollectionInput{Kind: CollectionManual, Name: "編輯推薦", ProductIDs: []ids.ProductID{p3.ID, draft.ID, p1.ID, p2.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.collectionIDs(c.ID, 1); !slices.Equal(got, []ids.ProductID{p3.ID, p1.ID, p2.ID}) {
		t.Fatalf("the given order, the draft skipped, paged without gap: %v", got)
	}
	got, err := f.m.AdminGetCollection(f.ct, c.ID)
	if err != nil || !slices.Equal(got.ProductIDs, []ids.ProductID{p3.ID, draft.ID, p1.ID, p2.ID}) {
		t.Fatalf("the admin reads every stored product in order: %v %v", got.ProductIDs, err)
	}
	updated, err := f.m.AdminUpdateCollection(f.ct, collectionActor, c.ID, c.Version, CollectionInput{Kind: CollectionManual, Name: "編輯推薦", ProductIDs: []ids.ProductID{p2.ID, p1.ID}})
	if err != nil || updated.Version != 2 {
		t.Fatalf("update: %+v %v", updated, err)
	}
	if got := f.collectionIDs(c.ID, 10); !slices.Equal(got, []ids.ProductID{p2.ID, p1.ID}) {
		t.Fatalf("an update replaces the list: %v", got)
	}
	empty, err := f.m.AdminCreateCollection(f.ct, collectionActor, CollectionInput{Kind: CollectionManual, Name: "空"})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.collectionIDs(empty.ID, 10); len(got) != 0 {
		t.Fatalf("an empty manual collection is an empty page: %v", got)
	}
}

func TestCollectionWritesCheckVersionKindAndInput(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	s, acct := f.store()
	p := f.priced(s, acct, "p", price(100))
	c, err := f.m.AdminCreateCollection(f.ct, collectionActor, CollectionInput{Kind: CollectionManual, Name: "m", ProductIDs: []ids.ProductID{p.ID}})
	if err != nil {
		t.Fatal(err)
	}
	invalid := func(name, field string, in CollectionInput) {
		t.Helper()
		_, err := f.m.AdminCreateCollection(f.ct, collectionActor, in)
		var bad *InvalidInputError
		if !errors.As(err, &bad) || bad.Field != field {
			t.Errorf("%s: want invalid %s, got %v", name, field, err)
		}
	}
	invalid("blank name", "Name", CollectionInput{Kind: CollectionManual, Name: "  "})
	invalid("unknown kind", "Kind", CollectionInput{Kind: "SMART", Name: "x"})
	invalid("manual with a rule", "Rule", CollectionInput{Kind: CollectionManual, Name: "x", Filter: PublicFilter{OnSale: true}})
	invalid("rule with products", "ProductIDs", CollectionInput{Kind: CollectionRule, Name: "x", ProductIDs: []ids.ProductID{p.ID}})
	invalid("duplicate products", "ProductIDs", CollectionInput{Kind: CollectionManual, Name: "x", ProductIDs: []ids.ProductID{p.ID, p.ID}})
	invalid("unknown product", "ProductIDs", CollectionInput{Kind: CollectionManual, Name: "x", ProductIDs: []ids.ProductID{ids.New[ids.ProductID](uuid.NewV7)}})
	invalid("unknown category", "CategoryIDs", CollectionInput{Kind: CollectionRule, Name: "x", Filter: PublicFilter{CategoryIDs: []ids.CategoryID{ids.New[ids.CategoryID](uuid.NewV7)}}})
	invalid("relevance", "Sort", CollectionInput{Kind: CollectionRule, Name: "x", Sort: SortRelevance})
	lo, hi := int64(500), int64(100)
	invalid("inverted price", "Price", CollectionInput{Kind: CollectionRule, Name: "x", Filter: PublicFilter{PriceMin: &lo, PriceMax: &hi, PriceCurrency: "TWD"}})

	if _, err := f.m.AdminUpdateCollection(f.ct, collectionActor, c.ID, c.Version+1, CollectionInput{Kind: CollectionManual, Name: "m"}); !errors.Is(err, ErrCollectionVersionConflict) {
		t.Fatalf("a stale version is a conflict: %v", err)
	}
	if _, err := f.m.AdminUpdateCollection(f.ct, collectionActor, c.ID, c.Version, CollectionInput{Kind: CollectionRule, Name: "m"}); err == nil {
		t.Fatal("the kind cannot change")
	}
	updated, err := f.m.AdminUpdateCollection(f.ct, collectionActor, c.ID, c.Version, CollectionInput{Kind: CollectionManual, Name: "m2", ProductIDs: []ids.ProductID{p.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.m.ListCollectionProducts(f.ct, f.clock(), c.ID, &CollectionCursor{Version: c.Version, After: ListCursor{Key: 0, ID: p.ID.UUID()}}, 10); !errors.Is(err, ErrCollectionCursorStale) {
		t.Fatalf("a token from before the update is stale: %v", err)
	}
	if err := f.m.AdminDeleteCollection(f.ct, collectionActor, c.ID, c.Version); !errors.Is(err, ErrCollectionVersionConflict) {
		t.Fatalf("delete checks the version: %v", err)
	}
	if err := f.m.AdminDeleteCollection(f.ct, collectionActor, c.ID, updated.Version); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.m.ListCollectionProducts(f.ct, f.clock(), c.ID, nil, 10); !errors.Is(err, ErrCollectionNotFound) {
		t.Fatalf("a deleted collection is not found: %v", err)
	}
	var audits int
	f.must(f.d.Pool().QueryRow(f.ct, `SELECT count(*) FROM adminaudit.records WHERE target_type = 'catalog_collection' AND target_id = $1`, c.ID.String()).Scan(&audits))
	if audits != 3 {
		t.Fatalf("create, update and delete each leave one audit row: %d", audits)
	}
}

func TestSeedCollectionsMatchTheInitialHomeBlocks(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	page, err := f.m.AdminListCollections(f.ct, nil, 100)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Collection{}
	for _, c := range page.Items {
		byName[c.Name] = c
	}
	want := map[string]struct {
		kind   CollectionKind
		sort   ProductSort
		onSale bool
		cats   int
	}{
		"編輯推薦": {CollectionManual, "", false, 0}, "新上架": {CollectionRule, SortLatest, false, 0}, "限時優惠": {CollectionRule, SortSales, true, 0},
		"穿搭選品": {CollectionRule, SortLatest, false, 2}, "3C 新品": {CollectionRule, SortLatest, false, 1}, "居家好物": {CollectionRule, SortLatest, false, 2}, "運動戶外": {CollectionRule, SortLatest, false, 1},
	}
	for name, w := range want {
		c, ok := byName[name]
		if !ok || c.Kind != w.kind || c.Sort != w.sort || c.Filter.OnSale != w.onSale || len(c.Filter.CategoryIDs) != w.cats {
			t.Errorf("%s: %+v", name, c)
		}
		for _, id := range c.Filter.CategoryIDs {
			var top bool
			f.must(f.d.Pool().QueryRow(f.ct, `SELECT parent_id IS NULL FROM catalog.categories WHERE id = $1`, id).Scan(&top))
			if !top {
				t.Errorf("%s points at a top-level category: %v", name, id)
			}
		}
	}
}

func TestDeletedProductsDropOutOfAManualCollectionAndItsDeleteAudit(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	s, acct := f.store()
	keep := f.priced(s, acct, "keep", price(100))
	gone := f.priced(s, acct, "gone", price(100))
	c, err := f.m.AdminCreateCollection(f.ct, collectionActor, CollectionInput{Kind: CollectionManual, Name: "m", ProductIDs: []ids.ProductID{gone.ID, keep.ID}})
	if err != nil {
		t.Fatal(err)
	}
	f.must(f.m.DeleteProduct(f.ct, s, gone.ID, 0, nil))
	got, err := f.m.AdminGetCollection(f.ct, c.ID)
	if err != nil || !slices.Equal(got.ProductIDs, []ids.ProductID{keep.ID}) {
		t.Fatalf("a deleted product drops out of the admin read: %v %v", got.ProductIDs, err)
	}
	updated, err := f.m.AdminUpdateCollection(f.ct, collectionActor, c.ID, c.Version, CollectionInput{Kind: CollectionManual, Name: "renamed", ProductIDs: got.ProductIDs})
	if err != nil {
		t.Fatalf("saving back what the admin read still works: %v", err)
	}
	f.must(f.m.AdminDeleteCollection(f.ct, collectionActor, c.ID, updated.Version))
	var ids []string
	f.must(f.d.Pool().QueryRow(f.ct, `SELECT ARRAY(SELECT jsonb_array_elements_text(detail->'product_ids')) FROM adminaudit.records WHERE target_id = $1 AND detail->>'operation' = 'delete'`, c.ID.String()).Scan(&ids))
	if !slices.Equal(ids, []string{keep.ID.String()}) {
		t.Fatalf("the delete audit keeps the removed products: %v", ids)
	}
}
