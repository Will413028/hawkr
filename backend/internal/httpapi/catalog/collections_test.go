package catalog

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"uuid"

	"connectrpc.com/connect"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/catalog/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
)

func TestListProductsByCollectionBindsTheTokenToTheCollectionAndItsVersion(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	id := uuid.NewV7()
	r.m.collPage = catalog.ProductPage{Next: &catalog.ListCursor{Key: 3, ID: uuid.NewV7()}}
	r.m.collVersion = 4
	res, err := r.pub.ListProducts(ctx, connect.NewRequest(&pb.ListProductsRequest{CollectionId: id.String()}))
	if err != nil {
		t.Fatal(err)
	}
	if r.m.collID != id || r.m.collAfter != nil {
		t.Fatalf("first page reads the collection without a cursor: %v %v", r.m.collID, r.m.collAfter)
	}
	if _, err := r.pub.ListProducts(ctx, connect.NewRequest(&pb.ListProductsRequest{CollectionId: id.String(), PageToken: res.Msg.GetNextPageToken()})); err != nil {
		t.Fatal(err)
	}
	if a := r.m.collAfter; a == nil || a.Version != 4 || a.After.Key != 3 {
		t.Fatalf("the token carries the collection version and cursor: %+v", a)
	}
	other := uuid.NewV7().String()
	if _, err := r.pub.ListProducts(ctx, connect.NewRequest(&pb.ListProductsRequest{CollectionId: other, PageToken: res.Msg.GetNextPageToken()})); codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("a token from another collection is rejected: %v", err)
	}
	if _, err := r.pub.ListProducts(ctx, connect.NewRequest(&pb.ListProductsRequest{PageToken: res.Msg.GetNextPageToken()})); codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("a collection token does not page the plain list: %v", err)
	}
}

func TestListProductsByCollectionRejectsAFilterOrSort(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	id := uuid.NewV7().String()
	for name, req := range map[string]*pb.ListProductsRequest{
		"filter": {CollectionId: id, Filter: &pb.ProductFilter{OnSale: true}},
		"sort":   {CollectionId: id, Sort: pb.ProductSort_PRODUCT_SORT_SALES},
		"bad id": {CollectionId: "x"},
	} {
		if _, err := r.pub.ListProducts(context.Background(), connect.NewRequest(req)); codeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestOnSaleFilterReachesTheModuleAndBindsTheToken(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.m.page = catalog.ProductPage{Next: &catalog.ListCursor{Key: 1, ID: uuid.NewV7()}}
	res, err := r.pub.ListProducts(context.Background(), connect.NewRequest(&pb.ListProductsRequest{Filter: &pb.ProductFilter{OnSale: true}}))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.m.filters) != 1 || !r.m.filters[0].OnSale {
		t.Fatal("on_sale reaches the module")
	}
	if _, err := r.pub.ListProducts(context.Background(), connect.NewRequest(&pb.ListProductsRequest{PageToken: res.Msg.GetNextPageToken()})); codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("a token taken with on_sale does not page the list without it: %v", err)
	}
}

func TestAdminCollectionRoundTripsTheRule(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	cat, lo := uuid.NewV7(), int64(100)
	_, err := r.adm.CreateCollection(adminCtx(), connect.NewRequest(&adminpb.CreateCollectionRequest{Collection: &adminpb.CollectionInput{
		Kind: adminpb.CollectionKind_COLLECTION_KIND_RULE, Name: "特價",
		RuleFilter: &adminpb.CollectionRuleFilter{CategoryIds: []string{cat.String()}, PriceMin: twd(lo), StoreIds: []string{"12"}, OnSale: true, HashtagMatch: pb.HashtagMatch_HASHTAG_MATCH_ALL},
		RuleSort:   pb.ProductSort_PRODUCT_SORT_SALES,
	}}))
	if err != nil {
		t.Fatal(err)
	}
	in := r.m.collIn
	if in.Kind != catalog.CollectionRule || in.Sort != catalog.SortSales || !in.Filter.OnSale || !in.Filter.HashtagAll || len(in.Filter.CategoryIDs) != 1 || in.Filter.CategoryIDs[0] != cat || *in.Filter.PriceMin != 100 || in.Filter.StoreIDs[0] != 12 {
		t.Fatalf("input conversion: %+v", in)
	}
	r.m.collection = catalog.Collection{ID: uuid.NewV7(), Kind: catalog.CollectionRule, Name: "特價", Filter: in.Filter, Sort: in.Sort, Version: 3}
	got, err := r.adm.GetCollection(adminCtx(), connect.NewRequest(&adminpb.GetCollectionRequest{CollectionId: r.m.collection.ID.String()}))
	if err != nil {
		t.Fatal(err)
	}
	c := got.Msg.GetCollection()
	if c.GetEtag() != catalog.Etag(3) || c.GetRuleSort() != pb.ProductSort_PRODUCT_SORT_SALES || !c.GetRuleFilter().GetOnSale() || c.GetRuleFilter().GetStoreIds()[0] != "12" || c.GetRuleFilter().GetHashtagMatch() != pb.HashtagMatch_HASHTAG_MATCH_ALL {
		t.Fatalf("output conversion: %+v", c)
	}
	if _, err := r.adm.CreateCollection(adminCtx(), connect.NewRequest(&adminpb.CreateCollectionRequest{Collection: &adminpb.CollectionInput{Kind: adminpb.CollectionKind_COLLECTION_KIND_RULE, Name: "x", RuleSort: pb.ProductSort_PRODUCT_SORT_RELEVANCE}})); codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("relevance is rejected: %v", err)
	}
	if _, err := r.adm.UpdateCollection(adminCtx(), connect.NewRequest(&adminpb.UpdateCollectionRequest{CollectionId: r.m.collection.ID.String(), Collection: &adminpb.CollectionInput{Kind: adminpb.CollectionKind_COLLECTION_KIND_MANUAL, Name: "x"}})); codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("update requires an etag: %v", err)
	}
	r.m.err = catalog.ErrCollectionVersionConflict
	if _, err := r.adm.DeleteCollection(adminCtx(), connect.NewRequest(&adminpb.DeleteCollectionRequest{CollectionId: r.m.collection.ID.String(), Etag: catalog.Etag(2)})); codeOf(err) != connect.CodeAborted {
		t.Fatalf("a version conflict is aborted: %v", err)
	}
}

func TestAdminCollectionErrorsPointAtTheAdminFields(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	_, err := r.adm.CreateCollection(adminCtx(), connect.NewRequest(&adminpb.CreateCollectionRequest{Collection: &adminpb.CollectionInput{
		Kind: adminpb.CollectionKind_COLLECTION_KIND_RULE, Name: "x", RuleFilter: &adminpb.CollectionRuleFilter{CategoryIds: []string{"bad"}},
	}}))
	if codeOf(err) != connect.CodeInvalidArgument || !strings.Contains(fmt.Sprint(err), "collection.rule_filter.category_ids") {
		t.Fatalf("the error names the admin field: %v", err)
	}
	name := strings.Repeat("山", int(maxCollectionName))
	if _, err := r.adm.CreateCollection(adminCtx(), connect.NewRequest(&adminpb.CreateCollectionRequest{Collection: &adminpb.CollectionInput{Kind: adminpb.CollectionKind_COLLECTION_KIND_MANUAL, Name: name + " \n"}})); err != nil {
		t.Fatalf("the limit counts the trimmed name: %v", err)
	}
}

func TestPublicListAndSearchTellTheClientTheFilterCurrency(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	lo := int64(50)
	list, err := r.pub.ListProducts(ctx, connect.NewRequest(&pb.ListProductsRequest{Filter: &pb.ProductFilter{PriceMin: &lo}}))
	if err != nil {
		t.Fatal(err)
	}
	if got := list.Msg.GetPriceFilterCurrencyCode(); got != "TWD" {
		t.Fatalf("list price_filter_currency_code = %q", got)
	}
	if f := r.m.filters[len(r.m.filters)-1]; f.PriceCurrency != "TWD" || *f.PriceMin != 50 {
		t.Fatalf("the module gets the filled currency: %+v", f)
	}
	empty, err := r.pub.ListProducts(ctx, connect.NewRequest(&pb.ListProductsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if got := empty.Msg.GetPriceFilterCurrencyCode(); got != "TWD" {
		t.Fatalf("the currency is returned without a price filter: %q", got)
	}
	search, err := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{Query: "山", Filter: &pb.ProductFilter{PriceMax: &lo}}))
	if err != nil {
		t.Fatal(err)
	}
	if got := search.Msg.GetPriceFilterCurrencyCode(); got != "TWD" {
		t.Fatalf("search price_filter_currency_code = %q", got)
	}
}
