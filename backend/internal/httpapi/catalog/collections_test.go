package catalog

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"uuid"

	"connectrpc.com/connect"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/catalog/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestListCollectionProductsBindsTheTokenToTheCollectionAndItsVersion(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	id := ids.New[ids.CollectionID](uuid.NewV7)
	r.m.collPage = catalog.ProductPage{Next: &catalog.ListCursor{Key: 3, ID: uuid.NewV7()}}
	r.m.collVersion = 4
	res, err := r.pub.ListCollectionProducts(ctx, connect.NewRequest(&pb.ListCollectionProductsRequest{CollectionId: id.String()}))
	if err != nil {
		t.Fatal(err)
	}
	if r.m.collID != id || r.m.collAfter != nil {
		t.Fatalf("first page reads the collection without a cursor: %v %v", r.m.collID, r.m.collAfter)
	}
	if _, err := r.pub.ListCollectionProducts(ctx, connect.NewRequest(&pb.ListCollectionProductsRequest{CollectionId: id.String(), PageToken: res.Msg.GetNextPageToken()})); err != nil {
		t.Fatal(err)
	}
	if a := r.m.collAfter; a == nil || a.Version != 4 || a.After.Key != 3 {
		t.Fatalf("the token carries the collection version and cursor: %+v", a)
	}
	other := uuid.NewV7().String()
	if _, err := r.pub.ListCollectionProducts(ctx, connect.NewRequest(&pb.ListCollectionProductsRequest{CollectionId: other, PageToken: res.Msg.GetNextPageToken()})); codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("a token from another collection is rejected: %v", err)
	}
	if _, err := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{PageToken: res.Msg.GetNextPageToken()})); codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("a collection token does not page the plain list: %v", err)
	}
}

func TestListCollectionProductsRejectsABadIDOrPageSize(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	id := uuid.NewV7().String()
	for name, tc := range map[string]struct {
		req   *pb.ListCollectionProductsRequest
		field string
	}{
		"blank id":           {&pb.ListCollectionProductsRequest{}, "collection_id"},
		"bad id":             {&pb.ListCollectionProductsRequest{CollectionId: "x"}, "collection_id"},
		"negative page size": {&pb.ListCollectionProductsRequest{CollectionId: id, PageSize: -1}, "page_size"},
	} {
		_, err := r.pub.ListCollectionProducts(context.Background(), connect.NewRequest(tc.req))
		if _, fields := reasonAndFields(err); codeOf(err) != connect.CodeInvalidArgument || !slices.Equal(fields, []string{tc.field}) {
			t.Errorf("%s: %v %v", name, err, fields)
		}
	}
	if len(r.m.calls) != 0 {
		t.Fatalf("rejected input does not reach the module: %v", r.m.calls)
	}
}

func TestListCollectionProductsReportsTheTotalFromTheSameRead(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.m.collVersion = 9
	r.m.collCount = catalog.CappedCount{Size: 1000, LowerBound: true}
	res, err := r.pub.ListCollectionProducts(context.Background(), connect.NewRequest(&pb.ListCollectionProductsRequest{CollectionId: uuid.NewV7().String()}))
	if err != nil {
		t.Fatal(err)
	}
	if res.Msg.GetTotalSize() != 1000 || !res.Msg.GetTotalSizeIsLowerBound() {
		t.Fatalf("total = %d %v", res.Msg.GetTotalSize(), res.Msg.GetTotalSizeIsLowerBound())
	}
	if !slices.Equal(r.m.calls, []string{"ListCollectionProductsWithTotal"}) || !slices.Equal(r.m.limits, []int32{1000}) {
		t.Fatalf("one read with the cap: %v %v", r.m.calls, r.m.limits)
	}
}

func TestCollectionFirstPageDoesNotCountTheCollection(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	if _, _, err := r.pub.CollectionFirstPage(context.Background(), ids.New[ids.CollectionID](uuid.NewV7), 20); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.m.calls, []string{"ListCollectionProducts"}) {
		t.Fatalf("the home block reads the page only: %v", r.m.calls)
	}
}

func TestOnSaleFilterReachesTheModuleAndBindsTheToken(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.m.page = catalog.ProductPage{Next: &catalog.ListCursor{Key: 1, ID: uuid.NewV7()}}
	res, err := r.pub.SearchProducts(context.Background(), connect.NewRequest(&pb.SearchProductsRequest{Filter: &pb.ProductFilter{OnSale: true}}))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.m.filters) != 2 || !r.m.filters[0].OnSale || !r.m.filters[1].OnSale {
		t.Fatal("on_sale reaches the module")
	}
	if _, err := r.pub.SearchProducts(context.Background(), connect.NewRequest(&pb.SearchProductsRequest{PageToken: res.Msg.GetNextPageToken()})); codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("a token taken with on_sale does not page the list without it: %v", err)
	}
}

func TestAdminCollectionRoundTripsTheRule(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	cat, lo := ids.New[ids.CategoryID](uuid.NewV7), int64(100)
	_, err := r.adm.CreateCollection(adminCtx(), connect.NewRequest(&adminpb.CreateCollectionRequest{Collection: &adminpb.CollectionInput{
		Kind: adminpb.CollectionKind_COLLECTION_KIND_RULE, Name: "特價",
		RuleFilter: &adminpb.CollectionRuleFilter{CategoryIds: []string{cat.String()}, PriceMin: twd(lo), StoreIds: []string{idfixture.Store(12).String()}, OnSale: true, HashtagMatch: pb.HashtagMatch_HASHTAG_MATCH_ALL},
		RuleSort:   pb.ProductSort_PRODUCT_SORT_SALES,
	}}))
	if err != nil {
		t.Fatal(err)
	}
	in := r.m.collIn
	if in.Kind != catalog.CollectionRule || in.Sort != catalog.SortSales || !in.Filter.OnSale || !in.Filter.HashtagAll || len(in.Filter.CategoryIDs) != 1 || in.Filter.CategoryIDs[0] != cat || *in.Filter.PriceMin != 100 || in.Filter.StoreIDs[0] != idfixture.Store(12) {
		t.Fatalf("input conversion: %+v", in)
	}
	r.m.collection = catalog.Collection{ID: ids.New[ids.CollectionID](uuid.NewV7), Kind: catalog.CollectionRule, Name: "特價", Filter: in.Filter, Sort: in.Sort, Version: 3}
	got, err := r.adm.GetCollection(adminCtx(), connect.NewRequest(&adminpb.GetCollectionRequest{CollectionId: r.m.collection.ID.String()}))
	if err != nil {
		t.Fatal(err)
	}
	c := got.Msg.GetCollection()
	if c.GetEtag() != catalog.Etag(3) || c.GetRuleSort() != pb.ProductSort_PRODUCT_SORT_SALES || !c.GetRuleFilter().GetOnSale() || c.GetRuleFilter().GetStoreIds()[0] != idfixture.Store(12).String() || c.GetRuleFilter().GetHashtagMatch() != pb.HashtagMatch_HASHTAG_MATCH_ALL {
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
	list, err := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{Filter: &pb.ProductFilter{PriceMin: &lo}}))
	if err != nil {
		t.Fatal(err)
	}
	if got := list.Msg.GetPriceFilterCurrencyCode(); got != "TWD" {
		t.Fatalf("list price_filter_currency_code = %q", got)
	}
	if f := r.m.filters[len(r.m.filters)-1]; f.PriceCurrency != "TWD" || *f.PriceMin != 50 {
		t.Fatalf("the module gets the filled currency: %+v", f)
	}
	empty, err := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{}))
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
