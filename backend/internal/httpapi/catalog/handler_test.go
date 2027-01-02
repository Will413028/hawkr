package catalog

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	"github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/catalog/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1/catalogv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var callerAccount = idfixture.Account(3001)

var (
	callerStore = idfixture.Store(9002)
)

var fixedNow = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

type fakeModule struct {
	collIn       catalog.CollectionInput
	collID       ids.CollectionID
	collAfter    *catalog.CollectionCursor
	collPage     catalog.ProductPage
	collVersion  int64
	collCount    catalog.CappedCount
	options      catalog.FilterOptions
	currencies   []string
	collection   catalog.Collection
	stores       []ids.StoreID
	uploader     []ids.AccountID
	at           []time.Time
	filters      []catalog.PublicFilter
	adminFilters []catalog.AdminFilter
	statsStores  []*ids.StoreID
	stats        catalog.AdminProductStats
	sorts        []catalog.ProductSort
	sizes        []int32
	versions     []int64
	deltas       []int32
	calls        []string
	queries      []string

	product  catalog.Product
	sku      catalog.SkuState
	page     catalog.ProductPage
	count    catalog.CappedCount
	limits   []int32
	evidence catalog.EvidenceSnapshot
	err      error
}

func (f *fakeModule) rec(name string) { f.calls = append(f.calls, name) }

func (f *fakeModule) PublicProduct(_ context.Context, _ ids.ProductID, at time.Time) (catalog.Product, error) {
	f.rec("PublicProduct")
	f.at = append(f.at, at)
	return f.product, f.err
}

func (f *fakeModule) ListPublicProducts(_ context.Context, at time.Time, fl catalog.PublicFilter, sort catalog.ProductSort, _ *catalog.ListCursor, size int32) (catalog.ProductPage, error) {
	f.rec("ListPublicProducts")
	f.at, f.filters, f.sorts, f.sizes = append(f.at, at), append(f.filters, fl), append(f.sorts, sort), append(f.sizes, size)
	return f.page, f.err
}

func (f *fakeModule) CountPublicProducts(_ context.Context, at time.Time, fl catalog.PublicFilter, limit int32) (catalog.CappedCount, error) {
	f.rec("CountPublicProducts")
	f.at, f.filters, f.limits = append(f.at, at), append(f.filters, fl), append(f.limits, limit)
	return f.count, f.err
}

func (f *fakeModule) PublicFilterOptions(_ context.Context, at time.Time, fl catalog.PublicFilter, currency string, limit int32) (catalog.FilterOptions, error) {
	f.rec("PublicFilterOptions")
	f.at, f.filters, f.currencies, f.limits = append(f.at, at), append(f.filters, fl), append(f.currencies, currency), append(f.limits, limit)
	return f.options, f.err
}

func (f *fakeModule) ListCollectionProductsWithTotal(_ context.Context, at time.Time, id ids.CollectionID, after *catalog.CollectionCursor, _, limit int32) (catalog.ProductPage, int64, catalog.CappedCount, error) {
	f.rec("ListCollectionProductsWithTotal")
	f.collID, f.collAfter = id, after
	f.at, f.limits = append(f.at, at), append(f.limits, limit)
	return f.collPage, f.collVersion, f.collCount, f.err
}

func (f *fakeModule) SuggestProductNames(_ context.Context, at time.Time, query string, _ int32) ([]string, error) {
	f.rec("SuggestProductNames")
	f.queries = append(f.queries, query)
	f.at = append(f.at, at)
	return nil, f.err
}

func (f *fakeModule) SuggestHashtags(_ context.Context, at time.Time, _ string, _ bool, _ int32) ([]catalog.HashtagCount, error) {
	f.rec("SuggestHashtags")
	f.at = append(f.at, at)
	return nil, f.err
}

func (f *fakeModule) TrendingHashtags(_ context.Context, at time.Time, _ int32) ([]catalog.HashtagCount, error) {
	f.rec("TrendingHashtags")
	f.at = append(f.at, at)
	return nil, f.err
}

func (f *fakeModule) Categories(context.Context) ([]catalog.Category, error) { return nil, f.err }

func (f *fakeModule) ListSellerProducts(_ context.Context, storeID ids.StoreID, _ catalog.SellerFilter, _ *catalog.ListCursor, _ int32) (catalog.ProductPage, error) {
	f.rec("ListSellerProducts")
	f.stores = append(f.stores, storeID)
	return f.page, f.err
}

func (f *fakeModule) CountSellerProducts(_ context.Context, storeID ids.StoreID, _ catalog.SellerFilter) (int32, error) {
	f.rec("CountSellerProducts")
	f.stores = append(f.stores, storeID)
	return 0, f.err
}

func (f *fakeModule) Product(_ context.Context, storeID ids.StoreID, _ ids.ProductID) (catalog.Product, error) {
	f.rec("Product")
	f.stores = append(f.stores, storeID)
	return f.product, f.err
}

func (f *fakeModule) OwnSku(_ context.Context, storeID ids.StoreID, _ ids.SkuID) (catalog.SkuState, error) {
	f.rec("OwnSku")
	f.stores = append(f.stores, storeID)
	if f.sku.Sku.Currency == "" {
		f.sku.Sku.Currency = "TWD"
	}
	return f.sku, f.err
}

func (f *fakeModule) CreateProduct(_ context.Context, storeID ids.StoreID, up media.Uploader, _ catalog.ProductInput, _ *delegatedactor.Actor) (catalog.Product, error) {
	f.rec("CreateProduct")
	f.stores, f.uploader = append(f.stores, storeID), append(f.uploader, up.AccountID)
	return f.product, f.err
}

func (f *fakeModule) UpdateProduct(_ context.Context, storeID ids.StoreID, up media.Uploader, _ ids.ProductID, version int64, _ catalog.ProductInput, _ *delegatedactor.Actor) (catalog.Product, error) {
	f.rec("UpdateProduct")
	f.stores, f.uploader, f.versions = append(f.stores, storeID), append(f.uploader, up.AccountID), append(f.versions, version)
	return f.product, f.err
}

func (f *fakeModule) SetProductStatus(_ context.Context, storeID ids.StoreID, _ ids.ProductID, version int64, _ catalog.ProductStatus, _ *delegatedactor.Actor) (catalog.Product, error) {
	f.rec("SetProductStatus")
	f.stores, f.versions = append(f.stores, storeID), append(f.versions, version)
	return f.product, f.err
}

func (f *fakeModule) DeleteProduct(_ context.Context, storeID ids.StoreID, _ ids.ProductID, version int64, _ *delegatedactor.Actor) error {
	f.rec("DeleteProduct")
	f.stores, f.versions = append(f.stores, storeID), append(f.versions, version)
	return f.err
}

func (f *fakeModule) UnpublishProducts(_ context.Context, storeID ids.StoreID, items []catalog.VersionedProduct, _ *delegatedactor.Actor) ([]catalog.UnpublishedItem, error) {
	f.rec("UnpublishProducts")
	f.stores = append(f.stores, storeID)
	out := make([]catalog.UnpublishedItem, len(items))
	for i, it := range items {
		out[i] = catalog.UnpublishedItem{ProductID: it.ProductID, VersionBefore: it.Version, VersionAfter: it.Version + 1, Changed: true}
	}
	return out, f.err
}

func (f *fakeModule) AdjustStock(_ context.Context, storeID ids.StoreID, _ ids.SkuID, delta int32, _ *delegatedactor.Actor) error {
	f.rec("AdjustStock")
	f.stores, f.deltas = append(f.stores, storeID), append(f.deltas, delta)
	return f.err
}

func (f *fakeModule) SetStock(_ context.Context, storeID ids.StoreID, _ ids.SkuID, _, _ int32, _ *delegatedactor.Actor) error {
	f.rec("SetStock")
	f.stores = append(f.stores, storeID)
	return f.err
}

func (f *fakeModule) AdminProduct(context.Context, ids.ProductID) (catalog.Product, error) {
	f.rec("AdminProduct")
	return f.product, f.err
}

func (f *fakeModule) ListAdminProducts(_ context.Context, flt catalog.AdminFilter, _ *catalog.ListCursor, _ int32) (catalog.ProductPage, int32, error) {
	f.rec("ListAdminProducts")
	f.adminFilters = append(f.adminFilters, flt)
	return f.page, 0, f.err
}

func (f *fakeModule) AdminProductStats(_ context.Context, storeID *ids.StoreID) (catalog.AdminProductStats, error) {
	f.rec("AdminProductStats")
	f.statsStores = append(f.statsStores, storeID)
	return f.stats, f.err
}

func (f *fakeModule) GetEvidenceSnapshot(context.Context, uuid.UUID) (catalog.EvidenceSnapshot, error) {
	f.rec("GetEvidenceSnapshot")
	return f.evidence, f.err
}

type fakeActing struct {
	asked []seller.Capability
	err   error
}

func (a *fakeActing) ActingStore(_ context.Context, accountID ids.AccountID, c seller.Capability) (seller.Store, error) {
	a.asked = append(a.asked, c)
	if a.err != nil {
		return seller.Store{}, a.err
	}
	if accountID != callerAccount {
		return seller.Store{}, errors.New("沒有這個帳號的店")
	}
	return seller.Store{StoreID: callerStore, AccountID: accountID}, nil
}

type fakeCards struct{}

func (fakeCards) StoreCards(_ context.Context, ids []ids.StoreID) ([]seller.StoreCard, error) {
	out := make([]seller.StoreCard, len(ids))
	for i, id := range ids {
		name := "店" + id.String()
		logo, cover, region, area, town := "logo/"+name, "cover/"+name, "TW", "63000", "63000010"
		out[i] = seller.StoreCard{StoreID: id, StoreCode: idfixture.Number(id.UUID()) + 5, Name: &name, Status: seller.CardOpen, LogoKey: &logo, CoverKey: &cover, RegionCode: &region, AdministrativeArea: &area, Locality: &town}
	}
	return out, nil
}

type rig struct {
	m      *fakeModule
	acting *fakeActing
	app    *App
	pub    *Public
	adm    *Admin
}

func newRig(t *testing.T) *rig {
	t.Helper()
	images := characterize.Images(t)
	m, acting := &fakeModule{}, &fakeActing{}
	app, err := NewApp(m, rpc.NewCaller(nil, acting), &fakeRunner{}, &fakeIdem{}, images, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	presenter, err := NewPresenter(fakeCards{}, characterize.Stats(t), images)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := NewPublic(m, presenter, func() time.Time { return fixedNow })
	if err != nil {
		t.Fatal(err)
	}
	adm, err := NewAdmin(m, images)
	if err != nil {
		t.Fatal(err)
	}
	return &rig{m: m, acting: acting, app: app, pub: pub, adm: adm}
}

func (a *fakeActing) CurrentStore(context.Context, ids.AccountID) (seller.Store, error) {
	return seller.Store{}, errors.New("賣家方法要以能力取店家")
}

var testAccess = map[string]rpc.Access{
	catalogv1connect.SellerCatalogAppServiceListMyProductsProcedure:       {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapProductManage)},
	catalogv1connect.SellerCatalogAppServiceGetMyProductProcedure:         {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapProductManage)},
	catalogv1connect.SellerCatalogAppServiceCountMyProductsProcedure:      {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapProductManage)},
	catalogv1connect.SellerCatalogAppServiceCreateProductProcedure:        {Identities: rpc.CallerAccount | rpc.CallerStore, Seller: rpc.AtResolver(seller.CapProductManage)},
	catalogv1connect.SellerCatalogAppServiceUpdateProductProcedure:        {Identities: rpc.CallerAccount | rpc.CallerStore, Seller: rpc.AtResolver(seller.CapProductManage)},
	catalogv1connect.SellerCatalogAppServiceSetProductStatusProcedure:     {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapProductManage)},
	catalogv1connect.SellerCatalogAppServiceDeleteProductProcedure:        {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapProductManage)},
	catalogv1connect.SellerCatalogAppServiceAdjustStockProcedure:          {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapProductManage)},
	catalogv1connect.SellerCatalogAppServiceSetStockProcedure:             {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapProductManage)},
	catalogv1connect.SellerCatalogAppServiceBatchArchiveProductsProcedure: {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapProductManage)},
}

func declared(ctx context.Context, method string) context.Context {
	procedure := "/hawkr.catalog.v1.SellerCatalogAppService/" + method
	return rpc.WithAccess(ctx, procedure, testAccess[procedure])
}

func signedIn() context.Context {
	return rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: callerAccount})
}

func adminCtx() context.Context {
	return rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(11)})
}

func codeOf(err error) connect.Code {
	return connect.CodeOf(rpc.ConnectError(context.Background(), err))
}

func reasonAndFields(err error) (reason string, fields []string) {
	for _, d := range rpc.ConnectError(context.Background(), err).Details() {
		v, e := d.Value()
		if e != nil {
			continue
		}
		switch x := v.(type) {
		case *errdetails.ErrorInfo:
			reason = x.GetReason()
		case *errdetails.BadRequest:
			for _, f := range x.GetFieldViolations() {
				fields = append(fields, f.GetField())
			}
		}
	}
	return reason, fields
}

type catalogTestRequest struct {
	connect.AnyRequest
	procedure string
	message   any
}

func (r catalogTestRequest) Spec() connect.Spec { return connect.Spec{Procedure: r.procedure} }
func (r catalogTestRequest) Any() any           { return r.message }

func sampleProduct() catalog.Product {
	return catalog.Product{ID: ids.From[ids.ProductID](uuid.UUID{1}), StoreID: callerStore, CategoryID: ids.From[ids.CategoryID](uuid.UUID{2}), Title: "山藥", Status: catalog.StatusActive,
		Currency: "TWD", Skus: []catalog.Sku{{ID: ids.From[ids.SkuID](uuid.UUID{3}), Price: 100, Currency: "TWD", StockQty: 4}}, Version: 3}
}

func validRequestID() string { return uuid.NewV4().String() }

func sampleInput() *pb.ProductInput {
	return &pb.ProductInput{Title: "山藥", CategoryId: uuid.UUID{2}.String(), Skus: []*pb.SkuInput{{Price: twd(100)}}}
}

func TestSellerMethodsUseTheActingStoreForEveryCall(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.m.product = sampleProduct()
	r.m.page = catalog.ProductPage{}
	ctx := signedIn()
	id := uuid.UUID{1}.String()
	sku := uuid.UUID{3}.String()
	calls := []func() error{
		func() error {
			_, e := r.app.ListMyProducts(declared(ctx, "ListMyProducts"), connect.NewRequest(&pb.ListMyProductsRequest{}))
			return e
		},
		func() error {
			_, e := r.app.GetMyProduct(declared(ctx, "GetMyProduct"), connect.NewRequest(&pb.GetMyProductRequest{ProductId: id}))
			return e
		},
		func() error {
			_, e := r.app.CountMyProducts(declared(ctx, "CountMyProducts"), connect.NewRequest(&pb.CountMyProductsRequest{}))
			return e
		},
		func() error {
			_, e := r.app.CreateProduct(declared(ctx, "CreateProduct"), connect.NewRequest(&pb.CreateProductRequest{Product: sampleInput(), RequestId: validRequestID()}))
			return e
		},
		func() error {
			_, e := r.app.UpdateProduct(declared(ctx, "UpdateProduct"), connect.NewRequest(&pb.UpdateProductRequest{RequestId: validRequestID(), ProductId: id, Etag: "3", Product: sampleInput()}))
			return e
		},
		func() error {
			_, e := r.app.SetProductStatus(declared(ctx, "SetProductStatus"), connect.NewRequest(&pb.SetProductStatusRequest{RequestId: validRequestID(), ProductId: id, Etag: "3", Status: pb.ProductStatus_PRODUCT_STATUS_ARCHIVED}))
			return e
		},
		func() error {
			_, e := r.app.DeleteProduct(declared(ctx, "DeleteProduct"), connect.NewRequest(&pb.DeleteProductRequest{RequestId: validRequestID(), ProductId: id}))
			return e
		},
		func() error {
			_, e := r.app.AdjustStock(declared(ctx, "AdjustStock"), connect.NewRequest(&pb.AdjustStockRequest{SkuId: sku, Delta: 2, RequestId: validRequestID()}))
			return e
		},
		func() error {
			_, e := r.app.SetStock(declared(ctx, "SetStock"), connect.NewRequest(&pb.SetStockRequest{SkuId: sku, Quantity: 9, ExpectedQuantity: 4, RequestId: validRequestID()}))
			return e
		},
	}
	for i, call := range calls {
		if err := call(); err != nil {
			t.Fatalf("第 %d 個呼叫：%v", i, err)
		}
	}
	if len(r.m.stores) == 0 {
		t.Fatal("模組沒有被呼叫")
	}
	for _, s := range r.m.stores {
		if s != callerStore {
			t.Fatalf("模組收到的店家 = %s，預期推導出的 %s（帳號是 %s）", s, callerStore, callerAccount)
		}
	}
	for _, u := range r.m.uploader {
		if u != callerAccount {
			t.Fatalf("上傳者 = %s，預期帳號 %s", u, callerAccount)
		}
	}
	if len(r.acting.asked) != len(calls) {
		t.Fatalf("向 seller 要店家 %d 次，預期每個方法一次（%d）", len(r.acting.asked), len(calls))
	}
	for _, c := range r.acting.asked {
		if c != seller.CapProductManage {
			t.Fatalf("要的能力 = %s，預期 CAP_PRODUCT_MANAGE", c)
		}
	}
}

func TestSellerMethodsStopBeforeTheModuleWhenTheStoreCannotBeResolved(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.acting.err = rpc.DeveloperError(connect.CodePermissionDenied, "the store is suspended")
	_, err := r.app.AdjustStock(declared(signedIn(), "AdjustStock"), connect.NewRequest(&pb.AdjustStockRequest{SkuId: uuid.UUID{3}.String(), Delta: 1, RequestId: validRequestID()}))
	if codeOf(err) != connect.CodePermissionDenied || len(r.m.calls) != 0 {
		t.Fatalf("停權：code=%v 呼叫=%v", codeOf(err), r.m.calls)
	}
	r.acting.err = nil
	_, err = r.app.GetMyProduct(declared(adminCtx(), "GetMyProduct"), connect.NewRequest(&pb.GetMyProductRequest{ProductId: uuid.UUID{1}.String()}))
	if codeOf(err) != connect.CodePermissionDenied || len(r.m.calls) != 0 {
		t.Fatalf("管理員：code=%v 呼叫=%v", codeOf(err), r.m.calls)
	}
}

func TestDeclarationsMatchTheService(t *testing.T) {
	t.Parallel()
	if err := rpc.CheckSellerDeclarations("httpapi/catalog", declarations, serviceDescriptor()); err != nil {
		t.Fatal(err)
	}
	for procedure := range declarations {
		table := map[string]declaration{}
		for k, v := range declarations {
			if k != procedure {
				table[k] = v
			}
		}
		if err := rpc.CheckSellerDeclarations("httpapi/catalog", table, serviceDescriptor()); err == nil {
			t.Fatalf("缺 %s 的宣告要不能啟動", procedure)
		}
	}
	extra := map[string]declaration{"/hawkr.catalog.v1.SellerCatalogAppService/Nope": requires(seller.CapProductManage, productRead)}
	for k, v := range declarations {
		extra[k] = v
	}
	if err := rpc.CheckSellerDeclarations("httpapi/catalog", extra, serviceDescriptor()); err == nil {
		t.Fatal("多一個不存在方法的宣告要不能啟動")
	}
	bad := map[string]declaration{}
	for k, v := range declarations {
		bad[k] = v
	}
	bad[catalogv1connect.SellerCatalogAppServiceSetStockProcedure] = declaration{SellerAccess: rpc.AtResolver("CAP_NOPE"), delegated: productRead}
	if err := rpc.CheckSellerDeclarations("httpapi/catalog", bad, serviceDescriptor()); err == nil {
		t.Fatal("不存在的能力要不能啟動")
	}
	bad[catalogv1connect.SellerCatalogAppServiceSetStockProcedure] = declaration{SellerAccess: rpc.AtResolver(seller.CapProductManage), delegated: productMethod("products.nope", moddelegation.AuditProductStockSet)}
	if err := rpc.CheckSellerDeclarations("httpapi/catalog", bad, serviceDescriptor()); err == nil {
		t.Fatal("不存在的代行能力要不能啟動")
	}
	r := newRig(t)
	if _, err := newApp(map[string]declaration{}, r.m, rpc.NewCaller(nil, r.acting), &fakeRunner{}, &fakeIdem{}, characterize.Images(t), slog.New(slog.DiscardHandler)); err == nil {
		t.Fatal("空的宣告表要不能啟動")
	}
}

func TestPublicReadsPassTheRequestClock(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.m.product = sampleProduct()
	ctx := context.Background()
	if _, err := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{})); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{Query: "山藥"})); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pub.GetProductFilterOptions(ctx, connect.NewRequest(&pb.GetProductFilterOptionsRequest{})); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pub.ListCollectionProducts(ctx, connect.NewRequest(&pb.ListCollectionProductsRequest{CollectionId: uuid.UUID{1}.String()})); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pub.GetProduct(ctx, connect.NewRequest(&pb.GetProductRequest{ProductId: uuid.UUID{1}.String()})); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pub.SuggestProductNames(ctx, connect.NewRequest(&pb.SuggestProductNamesRequest{Query: "山"})); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pub.SuggestHashtags(ctx, connect.NewRequest(&pb.SuggestHashtagsRequest{Query: "茶"})); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pub.SuggestTrendingHashtags(ctx, connect.NewRequest(&pb.SuggestTrendingHashtagsRequest{})); err != nil {
		t.Fatal(err)
	}
	if len(r.m.at) != 10 {
		t.Fatalf("模組被呼叫 %d 次，預期 10", len(r.m.at))
	}
	for _, at := range r.m.at {
		if !at.Equal(fixedNow) {
			t.Fatalf("模組收到的時間 = %v，預期請求的 clock %v", at, fixedNow)
		}
	}
}

func TestPublicListAndSearchInputRules(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	cases := []struct {
		name  string
		err   func() error
		field string
	}{
		{"負的 page_size", func() error {
			_, e := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{PageSize: -1}))
			return e
		}, "page_size"},
		{"瀏覽不接受相關度", func() error {
			_, e := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{Sort: pb.ProductSort_PRODUCT_SORT_RELEVANCE}))
			return e
		}, "sort"},
		{"空白關鍵字等同瀏覽，不接受相關度", func() error {
			_, e := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{Query: " 　 ", Sort: pb.ProductSort_PRODUCT_SORT_RELEVANCE}))
			return e
		}, "sort"},
		{"關鍵字太長", func() error {
			q := make([]rune, int(maxSearchRunes)+1)
			for i := range q {
				q[i] = '山'
			}
			_, e := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{Query: string(q)}))
			return e
		}, "query"},
		{"選項的關鍵字太長", func() error {
			_, e := r.pub.GetProductFilterOptions(ctx, connect.NewRequest(&pb.GetProductFilterOptionsRequest{Query: strings.Repeat("山", int(maxSearchRunes)+1)}))
			return e
		}, "query"},
		{"選項的壞分類 ID", func() error {
			_, e := r.pub.GetProductFilterOptions(ctx, connect.NewRequest(&pb.GetProductFilterOptionsRequest{Filter: &pb.ProductFilter{CategoryIds: []string{"x"}}}))
			return e
		}, "filter.category_ids"},
		{"店家太多", func() error {
			ids := make([]string, int(maxFilterStores)+1)
			for i := range ids {
				ids[i] = idfixture.Store(int64(i + 1)).String()
			}
			_, e := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{Filter: &pb.ProductFilter{StoreIds: ids}}))
			return e
		}, "filter.store_ids"},
		{"壞的店家 ID", func() error {
			_, e := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{Filter: &pb.ProductFilter{StoreIds: []string{"abc"}}}))
			return e
		}, "filter.store_ids"},
		{"壞的分類 ID", func() error {
			_, e := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{Filter: &pb.ProductFilter{CategoryIds: []string{"x"}}}))
			return e
		}, "filter.category_ids"},
		{"負的 max_results", func() error {
			_, e := r.pub.SuggestHashtags(ctx, connect.NewRequest(&pb.SuggestHashtagsRequest{Query: "a", MaxResults: -1}))
			return e
		}, "max_results"},
	}
	for _, c := range cases {
		err := c.err()
		_, fields := reasonAndFields(err)
		if codeOf(err) != connect.CodeInvalidArgument || !slices.Equal(fields, []string{c.field}) {
			t.Errorf("%s：code=%v 欄位=%v，預期 invalid_argument 指向 %s", c.name, codeOf(err), fields, c.field)
		}
	}
	if len(r.m.calls) != 0 {
		t.Fatalf("擋在入口的輸入不該碰模組：%v", r.m.calls)
	}
	for _, query := range []string{"", "  　 "} {
		if _, err := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{Query: query})); err != nil {
			t.Fatal(err)
		}
		if got := r.m.sorts[len(r.m.sorts)-1]; got != catalog.SortLatest {
			t.Fatalf("瀏覽沒有指定排序的預設 = %q，預期 LATEST", got)
		}
		if got := r.m.filters[len(r.m.filters)-1].Query; got != "" {
			t.Fatalf("空白關鍵字要當成沒有：%q", got)
		}
	}
	if _, err := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{Query: "  山藥 "})); err != nil {
		t.Fatal(err)
	}
	if got := r.m.sorts[len(r.m.sorts)-1]; got != catalog.SortRelevance {
		t.Fatalf("搜尋沒有指定排序的預設 = %q，預期 RELEVANCE", got)
	}
	if got := r.m.filters[len(r.m.filters)-1].Query; got != "山藥" {
		t.Fatalf("搜尋關鍵字要去頭尾空白：%q", got)
	}
}

func TestPageTokenIsBoundToTheFilter(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.m.page = catalog.ProductPage{Items: []catalog.ProductSummary{{ID: ids.From[ids.ProductID](uuid.UUID{1}), StoreID: idfixture.Store(7), Currency: "TWD"}}, Next: &catalog.ListCursor{Key: 5, ID: uuid.UUID{1}}}
	ctx := context.Background()
	first, err := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{Filter: &pb.ProductFilter{StoreIds: []string{idfixture.Store(7).String()}}}))
	if err != nil {
		t.Fatal(err)
	}
	token := first.Msg.GetNextPageToken()
	if token == "" {
		t.Fatal("有下一頁要回 token")
	}
	if _, err := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{Filter: &pb.ProductFilter{StoreIds: []string{idfixture.Store(7).String()}}, PageToken: token})); err != nil {
		t.Fatalf("同一組篩選要接得上：%v", err)
	}
	for name, req := range map[string]*pb.SearchProductsRequest{
		"換店家":            {Filter: &pb.ProductFilter{StoreIds: []string{idfixture.Store(8).String()}}, PageToken: token},
		"換排序":            {Filter: &pb.ProductFilter{StoreIds: []string{idfixture.Store(7).String()}}, Sort: pb.ProductSort_PRODUCT_SORT_SALES, PageToken: token},
		"壞 token":        {Filter: &pb.ProductFilter{StoreIds: []string{idfixture.Store(7).String()}}, PageToken: "garbage"},
		"瀏覽的 token 拿去搜尋": {Query: "山", Filter: &pb.ProductFilter{StoreIds: []string{idfixture.Store(7).String()}}, PageToken: token},
	} {
		if _, err := r.pub.SearchProducts(ctx, connect.NewRequest(req)); codeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s：code=%v，預期 invalid_argument", name, codeOf(err))
		}
	}
	searched, err := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{Query: "山", Filter: &pb.ProductFilter{StoreIds: []string{idfixture.Store(7).String()}}}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{Filter: &pb.ProductFilter{StoreIds: []string{idfixture.Store(7).String()}}, PageToken: searched.Msg.GetNextPageToken()})); codeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("搜尋的 token 不能拿去瀏覽：%v", err)
	}
	sellerFirst, err := r.app.ListMyProducts(declared(signedIn(), "ListMyProducts"), connect.NewRequest(&pb.ListMyProductsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.app.ListMyProducts(declared(signedIn(), "ListMyProducts"), connect.NewRequest(&pb.ListMyProductsRequest{PageToken: sellerFirst.Msg.GetNextPageToken(), Filter: &pb.MyProductFilter{Query: "別的"}})); codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("賣家清單的 token 換了篩選要被拒：%v", err)
	}
}

func TestCategoryTreeNamesFollowTheLocale(t *testing.T) {
	t.Parallel()
	top, leaf, bare := ids.From[ids.CategoryID](uuid.UUID{1}), ids.From[ids.CategoryID](uuid.UUID{2}), ids.From[ids.CategoryID](uuid.UUID{3})
	cats := []catalog.Category{
		{ID: top, NameZhTW: "蔬果", NameEn: "Produce"},
		{ID: leaf, ParentID: &top, NameZhTW: "葉菜", NameEn: "Leafy"},
		{ID: bare, ParentID: &top, NameZhTW: "根莖"},
	}
	en := categoryTree(cats, uitext.EN)
	if len(en) != 1 || en[0].GetName() != "Produce" || len(en[0].GetChildren()) != 2 || en[0].GetChildren()[0].GetName() != "Leafy" || en[0].GetChildren()[1].GetName() != "根莖" {
		t.Fatalf("en = %v", en)
	}
	zh := categoryTree(cats, uitext.ZhTW)
	if zh[0].GetName() != "蔬果" || zh[0].GetChildren()[0].GetName() != "葉菜" || len(zh[0].GetChildren()[0].GetChildren()) != 0 {
		t.Fatalf("zh = %v", zh)
	}
}

func TestModuleErrorsMapToTheContract(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		err    error
		paths  rpc.FieldPaths
		code   connect.Code
		reason string
		fields []string
	}{
		{"商品不存在", catalog.ErrProductNotFound, noPaths, connect.CodeNotFound, "", nil},
		{"規格不存在", catalog.ErrSkuNotFound, noPaths, connect.CodeNotFound, "", nil},
		{"版本衝突", catalog.ErrVersionConflict, noPaths, connect.CodeAborted, "VERSION_CONFLICT", nil},
		{"上架沒有主圖", catalog.ErrActiveRequiresGalleryImage, noPaths, connect.CodeFailedPrecondition, "", nil},
		{"商品有進行中的措施", catalog.ErrActiveMeasure, noPaths, connect.CodeFailedPrecondition, "PRODUCT_HAS_ACTIVE_MEASURE", nil},
		{"庫存不足", &catalog.InsufficientStockError{}, adjustPaths, connect.CodeFailedPrecondition, "", nil},
		{"庫存預期不符", &catalog.StockMismatchError{Current: 12}, setPaths, connect.CodeAborted, "VERSION_CONFLICT", nil},
		{"標題必填", &catalog.InvalidInputError{Field: "Title", Reason: catalog.ReasonRequired}, createPaths, connect.CodeInvalidArgument, "", []string{"product.title"}},
		{"第二個 SKU 價格", &catalog.InvalidInputError{Field: "Skus[1].Price", Reason: catalog.ReasonOutOfRange}, updatePaths, connect.CodeInvalidArgument, "", []string{"product.skus[1].price"}},
		{"SKU 幣別與店家不符", &catalog.InvalidInputError{Field: "Skus[0].Price", Reason: catalog.ReasonCurrencyMismatch}, createPaths, connect.CodeInvalidArgument, "", []string{"product.skus[0].price"}},
		{"初始庫存", &catalog.InvalidInputError{Field: "Skus[0].StockQty", Reason: catalog.ReasonOutOfRange}, createPaths, connect.CodeInvalidArgument, "", []string{"product.skus[0].initial_stock"}},
		{"描述的段落", &catalog.InvalidInputError{Field: "Description[2].Text", Reason: catalog.ReasonRequired}, createPaths, connect.CodeInvalidArgument, "", []string{"product.description[2].paragraph"}},
		{"表格儲存格", &catalog.InvalidInputError{Field: "Description[1].Rows[3][4]", Reason: catalog.ReasonTooLong}, createPaths, connect.CodeInvalidArgument, "", []string{"product.description[1].table.rows[3].cells[4]"}},
		{"圖片重複的索引是圖片序號不是區塊序號", &catalog.InvalidInputError{Field: "Description.Image[5]", Reason: catalog.ReasonDuplicate}, createPaths, connect.CodeInvalidArgument, "", []string{"product.description"}},
		{"標籤", &catalog.InvalidInputError{Field: "Hashtags", Reason: catalog.ReasonTooMany}, createPaths, connect.CodeInvalidArgument, "", []string{"product.hashtag_inputs"}},
		{"賣家列表的狀態篩選", &catalog.InvalidInputError{Field: "StockStatus", Reason: catalog.ReasonUnknown}, sellerListPaths, connect.CodeInvalidArgument, "", []string{"filter.stock_status"}},
		{"沒有分類的錯誤原樣", errors.New("db down"), noPaths, connect.CodeInternal, "", nil},
	}
	for _, c := range cases {
		err := failure(context.Background(), c.err, c.paths)
		reason, fields := reasonAndFields(err)
		if codeOf(err) != c.code || reason != c.reason || !slices.Equal(fields, c.fields) {
			t.Errorf("%s：code=%v reason=%q 欄位=%v，預期 %v %q %v", c.name, codeOf(err), reason, fields, c.code, c.reason, c.fields)
		}
	}
	if failure(context.Background(), nil, noPaths) != nil {
		t.Fatal("nil 要回 nil")
	}
}

func TestFieldPathsExistInTheRequests(t *testing.T) {
	t.Parallel()
	checks := []struct {
		name  string
		paths rpc.FieldPaths
		desc  func() []string
	}{
		{"create", createPaths, func() []string {
			return rpc.CheckFieldPaths((&pb.CreateProductRequest{}).ProtoReflect().Descriptor(), createPaths)
		}},
		{"update", updatePaths, func() []string {
			return rpc.CheckFieldPaths((&pb.UpdateProductRequest{}).ProtoReflect().Descriptor(), updatePaths)
		}},
		{"status", statusPaths, func() []string {
			return rpc.CheckFieldPaths((&pb.SetProductStatusRequest{}).ProtoReflect().Descriptor(), statusPaths)
		}},
		{"delete", deletePaths, func() []string {
			return rpc.CheckFieldPaths((&pb.DeleteProductRequest{}).ProtoReflect().Descriptor(), deletePaths)
		}},
		{"adjust", adjustPaths, func() []string {
			return rpc.CheckFieldPaths((&pb.AdjustStockRequest{}).ProtoReflect().Descriptor(), adjustPaths)
		}},
		{"set", setPaths, func() []string {
			return rpc.CheckFieldPaths((&pb.SetStockRequest{}).ProtoReflect().Descriptor(), setPaths)
		}},
		{"seller list", sellerListPaths, func() []string {
			return rpc.CheckFieldPaths((&pb.ListMyProductsRequest{}).ProtoReflect().Descriptor(), sellerListPaths)
		}},
		{"public list", publicListPaths, func() []string {
			return rpc.CheckFieldPaths((&pb.SearchProductsRequest{}).ProtoReflect().Descriptor(), publicListPaths)
		}},
		{"filter options", filterOptionsPaths, func() []string {
			return rpc.CheckFieldPaths((&pb.GetProductFilterOptionsRequest{}).ProtoReflect().Descriptor(), filterOptionsPaths)
		}},
	}
	for _, c := range checks {
		if missing := c.desc(); len(missing) != 0 {
			t.Errorf("%s 的對應表有請求裡不存在的路徑：%v", c.name, missing)
		}
	}
}

func TestAdminMethodsRequireAnAdmin(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	if _, err := r.adm.ListProducts(signedIn(), connect.NewRequest(&adminpb.ListProductsRequest{})); codeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("顧客：%v", err)
	}
	if _, err := r.adm.GetProduct(signedIn(), connect.NewRequest(&adminpb.GetProductRequest{ProductId: uuid.UUID{1}.String()})); codeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("顧客：%v", err)
	}
	if len(r.m.calls) != 0 {
		t.Fatalf("被擋的呼叫不該碰模組：%v", r.m.calls)
	}
	if _, err := r.adm.GetProduct(adminCtx(), connect.NewRequest(&adminpb.GetProductRequest{ProductId: "not-a-uuid"})); codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("壞 ID：%v", err)
	}
}

func TestAdminGetEvidenceSnapshotReturnsTypedSnapshot(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	snapshotID, productID, categoryID, originalID, secureID := uuid.UUID{1}, ids.From[ids.ProductID](uuid.UUID{2}), ids.From[ids.CategoryID](uuid.UUID{3}), ids.From[ids.AssetID](uuid.UUID{4}), ids.From[ids.AssetID](uuid.UUID{5})
	compareAt := int64(250)
	r.m.evidence = catalog.EvidenceSnapshot{
		ID: snapshotID, ProductID: productID, StoreID: callerStore, CapturedAt: fixedNow, ContentVersion: 9,
		Content: catalog.EvidenceSnapshotContent{
			Title: "凍結標題", CategoryID: categoryID, MinPrice: 100, MaxPrice: 200, Currency: "TWD",
			Gallery: []catalog.EvidenceSnapshotImage{{OriginalAssetID: originalID, SecureAssetID: secureID, Alt: "封面"}},
			Description: []catalog.EvidenceSnapshotBlock{
				{Kind: catalog.BlockParagraph, Text: "描述"},
				{Kind: catalog.BlockList, Items: []string{"項目"}},
				{Kind: catalog.BlockTable, Rows: [][]string{{"欄位"}}},
				{Kind: catalog.BlockImage, Image: &catalog.EvidenceSnapshotImage{OriginalAssetID: originalID, SecureAssetID: secureID}},
			},
			Axes:     []catalog.EvidenceSnapshotAxis{{Name: "顏色", Values: []string{"紅"}}},
			Skus:     []catalog.EvidenceSnapshotSKU{{Option1: "紅", Price: 200, CompareAtPrice: &compareAt}},
			Hashtags: []catalog.EvidenceSnapshotHashtag{{Name: "tag", Display: "標籤"}},
		},
	}
	response, err := r.adm.GetEvidenceSnapshot(adminCtx(), connect.NewRequest(&adminpb.GetEvidenceSnapshotRequest{
		SnapshotId: snapshotID.String(),
	}))
	if err != nil {
		t.Fatal(err)
	}
	snapshot := response.Msg.GetSnapshot()
	if snapshot.GetSnapshotId() != snapshotID.String() || snapshot.GetProductId() != productID.String() || snapshot.GetStoreId() != callerStore.String() || snapshot.GetContentVersion() != 9 || !snapshot.GetCapturedAt().AsTime().Equal(fixedNow) {
		t.Fatalf("快照中繼資料錯誤：%+v", snapshot)
	}
	if snapshot.GetTitle() != "凍結標題" || snapshot.GetCategoryId() != categoryID.String() || snapshot.GetMinPrice().GetUnits() != 100 || snapshot.GetMaxPrice().GetUnits() != 200 || len(snapshot.GetGallery()) != 1 || snapshot.GetGallery()[0].GetOriginalAssetId() != originalID.String() || snapshot.GetGallery()[0].GetSecureAssetId() != secureID.String() || snapshot.GetGallery()[0].GetAlt() != "封面" || len(snapshot.GetDescription()) != 4 || snapshot.GetDescription()[0].GetParagraph() != "描述" || snapshot.GetDescription()[1].GetBulletList().GetItems()[0] != "項目" || snapshot.GetDescription()[2].GetTable().GetRows()[0].GetCells()[0] != "欄位" || len(snapshot.GetAxes()) != 1 || snapshot.GetAxes()[0].GetValues()[0] != "紅" || len(snapshot.GetSkus()) != 1 || snapshot.GetSkus()[0].GetCompareAtPrice().GetUnits() != compareAt || len(snapshot.GetHashtags()) != 1 || snapshot.GetHashtags()[0].GetDisplay() != "標籤" {
		t.Fatalf("快照內容錯誤：%+v", snapshot)
	}
	image := snapshot.GetDescription()[3].GetImage()
	if image.GetSecureAssetId() != secureID.String() {
		t.Fatalf("快照圖片錯誤：%+v", snapshot)
	}
}

func TestAdminGetEvidenceSnapshotRequiresSnapshotID(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	wrapped := rpc.NewInterceptor(slog.New(slog.DiscardHandler)).WrapUnary(func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		return r.adm.GetEvidenceSnapshot(ctx, connect.NewRequest(req.Any().(*adminpb.GetEvidenceSnapshotRequest)))
	})
	req := &adminpb.GetEvidenceSnapshotRequest{}
	_, err := wrapped(adminCtx(), catalogTestRequest{AnyRequest: connect.NewRequest(req), procedure: "/hawkr.admin.catalog.v1.CatalogAdminService/GetEvidenceSnapshot", message: req})
	var ce *connect.Error
	if !errors.As(err, &ce) || ce.Code() != connect.CodeInvalidArgument {
		t.Fatalf("err=%v", err)
	}
	var fields []string
	for _, detail := range ce.Details() {
		value, err := detail.Value()
		if err == nil {
			if bad, ok := value.(*errdetails.BadRequest); ok {
				for _, violation := range bad.GetFieldViolations() {
					fields = append(fields, violation.GetField())
				}
			}
		}
	}
	if !slices.Equal(fields, []string{"snapshot_id"}) {
		t.Fatalf("err=%v fields=%v", err, fields)
	}
}

func TestAdminGetEvidenceSnapshotRejectsMalformedDescriptionBlock(t *testing.T) {
	for _, tc := range []struct {
		name  string
		block catalog.EvidenceSnapshotBlock
	}{
		{name: "image without image data", block: catalog.EvidenceSnapshotBlock{Kind: catalog.BlockImage}},
		{name: "unknown kind", block: catalog.EvidenceSnapshotBlock{Kind: "UNKNOWN"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			r.m.evidence = catalog.EvidenceSnapshot{
				ID: uuid.UUID{1}, ProductID: ids.From[ids.ProductID](uuid.UUID{2}),
				Content: catalog.EvidenceSnapshotContent{Description: []catalog.EvidenceSnapshotBlock{tc.block}},
			}
			wrapped := rpc.NewInterceptor(slog.New(slog.DiscardHandler)).WrapUnary(func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
				return r.adm.GetEvidenceSnapshot(ctx, connect.NewRequest(req.Any().(*adminpb.GetEvidenceSnapshotRequest)))
			})
			req := &adminpb.GetEvidenceSnapshotRequest{SnapshotId: uuid.UUID{1}.String()}
			_, err := wrapped(adminCtx(), catalogTestRequest{AnyRequest: connect.NewRequest(req), procedure: "/hawkr.admin.catalog.v1.CatalogAdminService/GetEvidenceSnapshot", message: req})
			if connect.CodeOf(err) != connect.CodeInternal {
				t.Fatalf("err=%v code=%v", err, connect.CodeOf(err))
			}
		})
	}
}

func TestSellerWriteRequestsAreCheckedAtTheDoor(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := signedIn()
	id, sku := uuid.UUID{1}.String(), uuid.UUID{3}.String()
	cases := []struct {
		name  string
		err   func() error
		field string
	}{
		{"建立缺 request_id", func() error {
			_, e := r.app.CreateProduct(declared(ctx, "CreateProduct"), connect.NewRequest(&pb.CreateProductRequest{Product: sampleInput()}))
			return e
		}, "request_id"},
		{"建立的 request_id 不是 v4", func() error {
			_, e := r.app.CreateProduct(declared(ctx, "CreateProduct"), connect.NewRequest(&pb.CreateProductRequest{Product: sampleInput(), RequestId: uuid.NewV7().String()}))
			return e
		}, "request_id"},
		{"建立缺 product", func() error {
			_, e := r.app.CreateProduct(declared(ctx, "CreateProduct"), connect.NewRequest(&pb.CreateProductRequest{RequestId: validRequestID()}))
			return e
		}, "product"},
		{"修改缺 etag", func() error {
			_, e := r.app.UpdateProduct(declared(ctx, "UpdateProduct"), connect.NewRequest(&pb.UpdateProductRequest{RequestId: validRequestID(), ProductId: id, Product: sampleInput()}))
			return e
		}, "etag"},
		{"切換狀態缺 etag", func() error {
			_, e := r.app.SetProductStatus(declared(ctx, "SetProductStatus"), connect.NewRequest(&pb.SetProductStatusRequest{RequestId: validRequestID(), ProductId: id, Status: pb.ProductStatus_PRODUCT_STATUS_ACTIVE}))
			return e
		}, "etag"},
		{"切換狀態是 UNSPECIFIED", func() error {
			_, e := r.app.SetProductStatus(declared(ctx, "SetProductStatus"), connect.NewRequest(&pb.SetProductStatusRequest{RequestId: validRequestID(), ProductId: id, Etag: "3"}))
			return e
		}, "status"},
		{"調整量為 0", func() error {
			_, e := r.app.AdjustStock(declared(ctx, "AdjustStock"), connect.NewRequest(&pb.AdjustStockRequest{SkuId: sku, RequestId: validRequestID()}))
			return e
		}, "delta"},
		{"調整缺 request_id", func() error {
			_, e := r.app.AdjustStock(declared(ctx, "AdjustStock"), connect.NewRequest(&pb.AdjustStockRequest{SkuId: sku, Delta: 1}))
			return e
		}, "request_id"},
		{"設定的庫存為負", func() error {
			_, e := r.app.SetStock(declared(ctx, "SetStock"), connect.NewRequest(&pb.SetStockRequest{SkuId: sku, Quantity: -1, RequestId: validRequestID()}))
			return e
		}, "quantity"},
	}
	for _, c := range cases {
		err := c.err()
		_, fields := reasonAndFields(err)
		if codeOf(err) != connect.CodeInvalidArgument || !slices.Equal(fields, []string{c.field}) {
			t.Errorf("%s：code=%v 欄位=%v，預期 invalid_argument 指向 %s", c.name, codeOf(err), fields, c.field)
		}
	}
	if _, err := r.app.UpdateProduct(declared(ctx, "UpdateProduct"), connect.NewRequest(&pb.UpdateProductRequest{RequestId: validRequestID(), ProductId: id, Etag: "abc", Product: sampleInput()})); codeOf(err) != connect.CodeAborted {
		t.Fatalf("亂寫的 etag：%v", err)
	}
	if len(r.m.calls) != 0 {
		t.Fatalf("擋在入口的請求不該碰模組：%v", r.m.calls)
	}
}

func TestEtagAndRequestIDReachTheModule(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.m.product = sampleProduct()
	ctx := signedIn()
	id, sku := uuid.UUID{1}.String(), uuid.UUID{3}.String()
	rid := validRequestID()
	if _, err := r.app.UpdateProduct(declared(ctx, "UpdateProduct"), connect.NewRequest(&pb.UpdateProductRequest{RequestId: validRequestID(), ProductId: id, Etag: catalog.Etag(41), Product: sampleInput()})); err != nil {
		t.Fatal(err)
	}
	if _, err := r.app.SetProductStatus(declared(ctx, "SetProductStatus"), connect.NewRequest(&pb.SetProductStatusRequest{RequestId: validRequestID(), ProductId: id, Etag: catalog.Etag(42), Status: pb.ProductStatus_PRODUCT_STATUS_ARCHIVED})); err != nil {
		t.Fatal(err)
	}
	if _, err := r.app.DeleteProduct(declared(ctx, "DeleteProduct"), connect.NewRequest(&pb.DeleteProductRequest{RequestId: validRequestID(), ProductId: id, Etag: catalog.Etag(43)})); err != nil {
		t.Fatal(err)
	}
	if _, err := r.app.DeleteProduct(declared(ctx, "DeleteProduct"), connect.NewRequest(&pb.DeleteProductRequest{RequestId: validRequestID(), ProductId: id})); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.m.versions, []int64{41, 42, 43, 0}) {
		t.Fatalf("版本 = %v，預期 [41 42 43 0]（刪除不帶 etag 是 0 不比對）", r.m.versions)
	}
	if _, err := r.app.AdjustStock(declared(ctx, "AdjustStock"), connect.NewRequest(&pb.AdjustStockRequest{SkuId: sku, Delta: -2, RequestId: rid})); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.m.deltas, []int32{-2}) {
		t.Fatalf("變動量 %v", r.m.deltas)
	}
}

func TestStockWritesRespondWithTheAppliedStateEvenWhenTheSkuIsGone(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.m.sku = catalog.SkuState{Sku: catalog.Sku{ID: ids.From[ids.SkuID](uuid.UUID{3}), Price: 100, Currency: "TWD", StockQty: 7}, Availability: catalog.AvailabilityDiscontinued}
	ctx := signedIn()
	sku := uuid.UUID{3}.String()
	adj, err := r.app.AdjustStock(declared(ctx, "AdjustStock"), connect.NewRequest(&pb.AdjustStockRequest{SkuId: sku, Delta: 2, RequestId: validRequestID()}))
	if err != nil || adj.Msg.GetSku().GetStockQty() != 7 || adj.Msg.GetSku().GetAvailability() != pb.ProductAvailability_PRODUCT_AVAILABILITY_DISCONTINUED {
		t.Fatalf("AdjustStock = %v, %v", adj, err)
	}
	set, err := r.app.SetStock(declared(ctx, "SetStock"), connect.NewRequest(&pb.SetStockRequest{SkuId: sku, Quantity: 7, ExpectedQuantity: 5, RequestId: validRequestID()}))
	if err != nil || set.Msg.GetSku().GetStockQty() != 7 {
		t.Fatalf("SetStock = %v, %v", set, err)
	}
}

func TestSuggestProductNamesNormalizesTheQueryBeforeCheckingAndPassingIt(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	exact := strings.Repeat("山", int(maxSuggestRunes))
	for _, q := range []string{"  " + exact + "  ", "\u3000" + exact + "\u3000"} {
		if _, err := r.pub.SuggestProductNames(ctx, connect.NewRequest(&pb.SuggestProductNamesRequest{Query: q})); err != nil {
			t.Fatalf("去掉頭尾空白剛好是上限的關鍵字要接受：%v", err)
		}
	}
	if len(r.m.queries) != 2 || r.m.queries[0] != exact || r.m.queries[1] != exact {
		t.Fatalf("模組收到 %q，預期去空白後的關鍵字", r.m.queries)
	}
	_, err := r.pub.SuggestProductNames(ctx, connect.NewRequest(&pb.SuggestProductNamesRequest{Query: exact + "山"}))
	if codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("超過上限要回 invalid_argument：%v", err)
	}
}

func TestAdminListProductsChecksTheQueryAgainstItsOwnLimit(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := adminCtx()
	exact := strings.Repeat("山", int(maxAdminQueryRunes))
	if _, err := r.adm.ListProducts(ctx, connect.NewRequest(&adminpb.ListProductsRequest{Query: " " + exact + " "})); err != nil {
		t.Fatalf("去掉頭尾空白剛好是上限的關鍵字要接受：%v", err)
	}
	_, err := r.adm.ListProducts(ctx, connect.NewRequest(&adminpb.ListProductsRequest{Query: exact + "山"}))
	if codeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("超過上限要回 invalid_argument：%v", err)
	}
}

func TestSearchProductsReportsACappedTotalOverTheSameFilter(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		count catalog.CappedCount
	}{
		{"exact", catalog.CappedCount{Size: 37}},
		{"lower bound", catalog.CappedCount{Size: 1000, LowerBound: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			r.m.count = tc.count
			res, err := r.pub.SearchProducts(context.Background(), connect.NewRequest(&pb.SearchProductsRequest{
				Query:  "山藥",
				Filter: &pb.ProductFilter{Hashtags: []string{"有機"}},
			}))
			if err != nil {
				t.Fatal(err)
			}
			if res.Msg.GetTotalSize() != tc.count.Size || res.Msg.GetTotalSizeIsLowerBound() != tc.count.LowerBound {
				t.Fatalf("總數 = (%d, %v)，預期 (%d, %v)", res.Msg.GetTotalSize(), res.Msg.GetTotalSizeIsLowerBound(), tc.count.Size, tc.count.LowerBound)
			}
			if len(r.m.limits) != 1 || r.m.limits[0] != 1000 {
				t.Fatalf("計數上限 = %v，預期 [1000]", r.m.limits)
			}
			if len(r.m.filters) != 2 || r.m.filters[0].Query != r.m.filters[1].Query || len(r.m.filters[1].Hashtags) != 1 {
				t.Fatalf("計數與列表要用同一個篩選：%+v", r.m.filters)
			}
			if r.m.at[0] != r.m.at[1] {
				t.Fatal("計數與列表要用同一個時間點")
			}
		})
	}
}

func TestBrowsingReportsTheTotalOnEveryPageAndNeverAggregates(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	r.m.count = catalog.CappedCount{Size: 42}
	r.m.page = catalog.ProductPage{Next: &catalog.ListCursor{Key: 5, ID: uuid.UUID{1}}}
	first, err := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	second, err := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{PageToken: first.Msg.GetNextPageToken()}))
	if err != nil {
		t.Fatal(err)
	}
	if first.Msg.GetTotalSize() != 42 || second.Msg.GetTotalSize() != 42 {
		t.Fatalf("總數 = %d、%d，預期每頁都是 42", first.Msg.GetTotalSize(), second.Msg.GetTotalSize())
	}
	if _, err := r.pub.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{Query: "山"})); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(r.m.calls, "PublicFilterOptions") || slices.Contains(r.m.calls, "ListCollectionProductsWithTotal") {
		t.Fatalf("列表與搜尋不觸發聚合：%v", r.m.calls)
	}
}

func TestGetProductFilterOptionsReturnsTheModuleAggregates(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	id := ids.New[ids.CategoryID](uuid.NewV7)
	r.m.options = catalog.FilterOptions{Categories: []catalog.CategoryCount{{CategoryID: id, Count: 3200}}, OnSaleCount: 17, Price: &catalog.PriceRange{Min: 100, Max: 900, Currency: "TWD"}}
	r.m.options.Total = catalog.CappedCount{Size: 1000, LowerBound: true}
	res, err := r.pub.GetProductFilterOptions(context.Background(), connect.NewRequest(&pb.GetProductFilterOptionsRequest{Query: " 山藥 ", Filter: &pb.ProductFilter{OnSale: true}}))
	if err != nil {
		t.Fatal(err)
	}
	m := res.Msg
	if len(m.GetCategories()) != 1 || m.GetCategories()[0].GetCategoryId() != id.String() || m.GetCategories()[0].GetProductCount() != 3200 {
		t.Fatalf("分類 = %v", m.GetCategories())
	}
	if m.GetOnSaleProductCount() != 17 || m.GetTotalSize() != 1000 || !m.GetTotalSizeIsLowerBound() {
		t.Fatalf("件數 = %d、%d、%v", m.GetOnSaleProductCount(), m.GetTotalSize(), m.GetTotalSizeIsLowerBound())
	}
	if m.GetMinPrice().GetUnits() != 100 || m.GetMaxPrice().GetUnits() != 900 || m.GetMinPrice().GetCurrencyCode() != "TWD" {
		t.Fatalf("價格 = %v、%v", m.GetMinPrice(), m.GetMaxPrice())
	}
	if len(r.m.currencies) != 1 || r.m.currencies[0] != "TWD" {
		t.Fatalf("價格上下限用買家幣別：%v", r.m.currencies)
	}
	if len(r.m.limits) != 1 || r.m.limits[0] != 1000 {
		t.Fatalf("總數的上限 = %v", r.m.limits)
	}
	if len(r.m.filters) != 1 || r.m.filters[0].Query != "山藥" || !r.m.filters[0].OnSale {
		t.Fatalf("模組收到的條件：%+v", r.m.filters)
	}
	if !slices.Equal(r.m.calls, []string{"PublicFilterOptions"}) {
		t.Fatalf("模組只呼叫一次：%v", r.m.calls)
	}
}

func TestGetProductFilterOptionsLeavesThePriceUnsetWithoutProducts(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	res, err := r.pub.GetProductFilterOptions(context.Background(), connect.NewRequest(&pb.GetProductFilterOptionsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if res.Msg.MinPrice != nil || res.Msg.MaxPrice != nil {
		t.Fatalf("沒有商品時價格不設：%v %v", res.Msg.MinPrice, res.Msg.MaxPrice)
	}
}

func (f *fakeModule) ListCollectionProducts(_ context.Context, _ time.Time, id ids.CollectionID, after *catalog.CollectionCursor, _ int32) (catalog.ProductPage, int64, error) {
	f.rec("ListCollectionProducts")
	f.collID, f.collAfter = id, after
	return f.collPage, f.collVersion, f.err
}

func (f *fakeModule) AdminCreateCollection(_ context.Context, _ adminaudit.Actor, in catalog.CollectionInput) (catalog.Collection, error) {
	f.collIn = in
	return f.collection, f.err
}

func (f *fakeModule) AdminUpdateCollection(_ context.Context, _ adminaudit.Actor, id ids.CollectionID, _ int64, in catalog.CollectionInput) (catalog.Collection, error) {
	f.collID, f.collIn = id, in
	return f.collection, f.err
}

func (f *fakeModule) AdminDeleteCollection(_ context.Context, _ adminaudit.Actor, id ids.CollectionID, _ int64) error {
	f.collID = id
	return f.err
}

func (f *fakeModule) AdminGetCollection(_ context.Context, id ids.CollectionID) (catalog.Collection, error) {
	f.collID = id
	return f.collection, f.err
}

func (f *fakeModule) AdminListCollections(context.Context, *catalog.ListCursor, int32) (catalog.CollectionPage, error) {
	return catalog.CollectionPage{Items: []catalog.Collection{f.collection}}, f.err
}
