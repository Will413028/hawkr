package catalog

import (
	"testing"

	"uuid"

	"connectrpc.com/connect"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/catalog/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestAdminListForwardsTheStatusFilter(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.m.page = catalog.ProductPage{Items: []catalog.ProductSummary{fullSummary(catalog.StatusActive, 3)}}
	for status, want := range map[pb.ProductStatus]catalog.ProductStatus{
		pb.ProductStatus_PRODUCT_STATUS_UNSPECIFIED: "",
		pb.ProductStatus_PRODUCT_STATUS_DRAFT:       catalog.StatusDraft,
		pb.ProductStatus_PRODUCT_STATUS_ACTIVE:      catalog.StatusActive,
		pb.ProductStatus_PRODUCT_STATUS_ARCHIVED:    catalog.StatusArchived,
	} {
		r.m.adminFilters = nil
		if _, err := r.adm.ListProducts(adminCtx(), connect.NewRequest(&adminpb.ListProductsRequest{Status: status})); err != nil {
			t.Fatal(err)
		}
		if len(r.m.adminFilters) != 1 || r.m.adminFilters[0].Status != want {
			t.Fatalf("status %v forwarded as %v, want %q", status, r.m.adminFilters, want)
		}
	}
}

func TestAdminListTokenIsBoundToTheStatusFilter(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.m.page = catalog.ProductPage{
		Items: []catalog.ProductSummary{fullSummary(catalog.StatusActive, 3)},
		Next:  &catalog.ListCursor{Key: 1, ID: uuid.UUID{1}},
	}
	first, err := r.adm.ListProducts(adminCtx(), connect.NewRequest(&adminpb.ListProductsRequest{Status: pb.ProductStatus_PRODUCT_STATUS_ACTIVE}))
	if err != nil {
		t.Fatal(err)
	}
	token := first.Msg.GetNextPageToken()
	if token == "" {
		t.Fatal("expected a next page token")
	}
	if _, err := r.adm.ListProducts(adminCtx(), connect.NewRequest(&adminpb.ListProductsRequest{Status: pb.ProductStatus_PRODUCT_STATUS_ACTIVE, PageToken: token})); err != nil {
		t.Fatalf("same filter accepts the token: %v", err)
	}
	if _, err := r.adm.ListProducts(adminCtx(), connect.NewRequest(&adminpb.ListProductsRequest{Status: pb.ProductStatus_PRODUCT_STATUS_DRAFT, PageToken: token})); codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("another status rejects the token: %v", err)
	}
	if _, err := r.adm.ListProducts(adminCtx(), connect.NewRequest(&adminpb.ListProductsRequest{PageToken: token})); codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("no status rejects the token: %v", err)
	}
}

func TestAdminProductStatsMapsEveryCountAndTheStoreScope(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.m.stats = catalog.AdminProductStats{Total: 10, Draft: 2, Active: 5, Archived: 3}
	got, err := r.adm.GetProductStats(adminCtx(), connect.NewRequest(&adminpb.GetProductStatsRequest{StoreId: idfixture.Store(42).String()}))
	if err != nil {
		t.Fatal(err)
	}
	m := got.Msg
	if m.GetTotalProducts() != 10 || m.GetDraftProducts() != 2 || m.GetActiveProducts() != 5 || m.GetArchivedProducts() != 3 {
		t.Fatalf("stats = %v", m)
	}
	if len(r.m.statsStores) != 1 || r.m.statsStores[0] == nil || *r.m.statsStores[0] != idfixture.Store(42) {
		t.Fatalf("store scope = %v", r.m.statsStores)
	}
	if _, err := r.adm.GetProductStats(adminCtx(), connect.NewRequest(&adminpb.GetProductStatsRequest{})); err != nil {
		t.Fatal(err)
	}
	if r.m.statsStores[1] != nil {
		t.Fatalf("no store_id is the whole site, got %v", *r.m.statsStores[1])
	}
	if _, err := r.adm.GetProductStats(adminCtx(), connect.NewRequest(&adminpb.GetProductStatsRequest{StoreId: "abc"})); codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("bad store_id: %v", err)
	}
}
