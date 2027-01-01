//go:build integration

package catalog_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	moneypb "google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/proto"

	"github.com/Will413028/hawkr/backend/internal/httpapi"
	httpcatalog "github.com/Will413028/hawkr/backend/internal/httpapi/catalog"
	"github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1/catalogv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/httpapitest"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/prospect"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type acting struct{ w *httpapitest.CatalogWorld }

func (a acting) ActingStore(ctx context.Context, accountID int64, _ seller.Capability) (seller.Store, error) {
	var id int64
	if err := a.w.DB.Pool().QueryRow(ctx, `SELECT store_id FROM seller.stores WHERE account_id = $1`, accountID).Scan(&id); err != nil {
		return seller.Store{}, apperr.DeveloperOnly(apperr.KindNotFound, "no store")
	}
	return seller.Store{StoreID: id, AccountID: accountID}, nil
}

func (a acting) CurrentStore(context.Context, int64) (seller.Store, error) {
	return seller.Store{}, errors.New("賣家方法要以能力取店家")
}

var integrationAccess = map[string]rpc.Access{
	catalogv1alpha1connect.SellerCatalogAppServiceListMyProductsProcedure:       {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapProductManage)},
	catalogv1alpha1connect.SellerCatalogAppServiceGetMyProductProcedure:         {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapProductManage)},
	catalogv1alpha1connect.SellerCatalogAppServiceCountMyProductsProcedure:      {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapProductManage)},
	catalogv1alpha1connect.SellerCatalogAppServiceCreateProductProcedure:        {Identities: rpc.CallerAccount | rpc.CallerStore, Seller: rpc.AtResolver(seller.CapProductManage)},
	catalogv1alpha1connect.SellerCatalogAppServiceUpdateProductProcedure:        {Identities: rpc.CallerAccount | rpc.CallerStore, Seller: rpc.AtResolver(seller.CapProductManage)},
	catalogv1alpha1connect.SellerCatalogAppServiceSetProductStatusProcedure:     {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapProductManage)},
	catalogv1alpha1connect.SellerCatalogAppServiceDeleteProductProcedure:        {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapProductManage)},
	catalogv1alpha1connect.SellerCatalogAppServiceAdjustStockProcedure:          {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapProductManage)},
	catalogv1alpha1connect.SellerCatalogAppServiceSetStockProcedure:             {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapProductManage)},
	catalogv1alpha1connect.SellerCatalogAppServiceBatchArchiveProductsProcedure: {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapProductManage)},
}

type cards struct{}

func (cards) StoreCards(_ context.Context, ids []int64) ([]seller.StoreCard, error) {
	out := make([]seller.StoreCard, len(ids))
	for i, id := range ids {
		name := "店" + strconv.FormatInt(id, 10)
		out[i] = seller.StoreCard{StoreID: id, StoreCode: id, Name: &name, Status: seller.CardOpen}
	}
	return out, nil
}

const accountHeader = "X-Test-Account"

type env struct {
	w      *httpapitest.CatalogWorld
	url    string
	public catalogv1alpha1connect.CatalogPublicServiceClient
}

func setup(t *testing.T) *env {
	t.Helper()
	w := httpapitest.NewCatalogWorld(t, pg.NewDB(t, httpapitest.Migrations()...))
	images := characterize.Images(t)
	log := slog.New(slog.DiscardHandler)
	presenter, err := httpcatalog.NewPresenter(cards{}, characterize.Stats(t), images)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := httpcatalog.NewPublic(w.Module, presenter, w.Now)
	if err != nil {
		t.Fatal(err)
	}
	app, err := httpcatalog.NewApp(w.Module, rpc.NewCaller(nil, acting{w}), delegation.New(delegation.Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Identity: &identity.Module{}, Jobs: jobs.NewDiscard(), Now: time.Now, Events: events.NewBus(), NewID: uuid.NewV7, Seller: &seller.Reader{}, Social: &social.Module{}}), w.Idem, images, log)
	if err != nil {
		t.Fatal(err)
	}
	opts := connect.WithInterceptors(rpc.NewInterceptor(log))
	mux := http.NewServeMux()
	path, h := catalogv1alpha1connect.NewCatalogPublicServiceHandler(pub, opts)
	mux.Handle(path, h)
	path, h = catalogv1alpha1connect.NewSellerCatalogAppServiceHandler(app, opts, connect.WithInterceptors(rpc.NewAccessInterceptor(integrationAccess)))
	mux.Handle(path, h)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if v := r.Header.Get(accountHeader); v != "" {
			id, _ := strconv.ParseInt(v, 10, 64)
			r = r.WithContext(rpc.WithPrincipal(r.Context(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: id}))
		}
		mux.ServeHTTP(rw, r)
	}))
	t.Cleanup(srv.Close)
	return &env{w: w, url: srv.URL, public: catalogv1alpha1connect.NewCatalogPublicServiceClient(srv.Client(), srv.URL)}
}

func (e *env) seller(account int64) catalogv1alpha1connect.SellerCatalogAppServiceClient {
	as := connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			req.Header().Set(accountHeader, strconv.FormatInt(account, 10))
			return next(ctx, req)
		}
	})
	return catalogv1alpha1connect.NewSellerCatalogAppServiceClient(http.DefaultClient, e.url, connect.WithInterceptors(as))
}

func wantCode(t *testing.T, err error, code connect.Code) {
	t.Helper()
	var ce *connect.Error
	if !errors.As(err, &ce) || ce.Code() != code {
		t.Fatalf("err=%v，預期 %v", err, code)
	}
}

func listedIDs(products []*pb.ProductSummary) []string {
	out := make([]string, len(products))
	for i, p := range products {
		out[i] = p.GetId()
	}
	return out
}

func contains(ids []string, id uuid.UUID) bool {
	for _, x := range ids {
		if x == id.String() {
			return true
		}
	}
	return false
}

func TestSellerCannotReadOrWriteAnotherStoresProduct(t *testing.T) {
	t.Parallel()
	e := setup(t)
	ctx := context.Background()
	storeA, acctA := e.w.Store()
	storeB, acctB := e.w.Store()
	if storeA == storeB || acctA == acctB || storeA == acctA || storeA == acctB || storeB == acctA || storeB == acctB {
		t.Fatalf("測試的店家 ID（%d、%d）與帳號 ID（%d、%d）要互不相同", storeA, storeB, acctA, acctB)
	}
	a := e.w.Active(storeA, acctA, e.w.Input(acctA, "A 店的山藥", 5))
	sku := a.Skus[0].ID.String()
	b := e.seller(acctB)

	_, err := b.GetMyProduct(ctx, connect.NewRequest(&pb.GetMyProductRequest{ProductId: a.ID.String()}))
	wantCode(t, err, connect.CodeNotFound)
	_, err = b.UpdateProduct(ctx, connect.NewRequest(&pb.UpdateProductRequest{RequestId: uuid.NewV4().String(),
		ProductId: a.ID.String(), Etag: catalog.Etag(a.Version),
		Product: &pb.ProductInput{Title: "被 B 改掉", CategoryId: a.CategoryID.String(), Skus: []*pb.SkuInput{{Price: twd(1)}}},
	}))
	wantCode(t, err, connect.CodeNotFound)
	_, err = b.SetProductStatus(ctx, connect.NewRequest(&pb.SetProductStatusRequest{RequestId: uuid.NewV4().String(), ProductId: a.ID.String(), Etag: catalog.Etag(a.Version), Status: pb.ProductStatus_PRODUCT_STATUS_ARCHIVED}))
	wantCode(t, err, connect.CodeNotFound)
	_, err = b.DeleteProduct(ctx, connect.NewRequest(&pb.DeleteProductRequest{RequestId: uuid.NewV4().String(), ProductId: a.ID.String()}))
	wantCode(t, err, connect.CodeNotFound)
	_, err = b.AdjustStock(ctx, connect.NewRequest(&pb.AdjustStockRequest{SkuId: sku, Delta: 100, RequestId: uuid.NewV4().String()}))
	wantCode(t, err, connect.CodeNotFound)
	_, err = b.SetStock(ctx, connect.NewRequest(&pb.SetStockRequest{SkuId: sku, Quantity: 999, ExpectedQuantity: 5, RequestId: uuid.NewV4().String()}))
	wantCode(t, err, connect.CodeNotFound)

	list, err := b.ListMyProducts(ctx, connect.NewRequest(&pb.ListMyProductsRequest{}))
	if err != nil || len(list.Msg.GetProducts()) != 0 {
		t.Fatalf("B 的清單 = %v, %v，不該看到 A 的商品", list.Msg.GetProducts(), err)
	}
	count, err := b.CountMyProducts(ctx, connect.NewRequest(&pb.CountMyProductsRequest{}))
	if err != nil || count.Msg.GetCount() != 0 {
		t.Fatalf("B 的計數 = %v, %v", count.Msg.GetCount(), err)
	}

	got, err := e.w.Module.Product(ctx, storeA, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "A 店的山藥" || got.Status != catalog.StatusActive || got.Version != a.Version || got.Skus[0].StockQty != 5 {
		t.Fatalf("A 的商品被改了：%+v", got)
	}
	own, err := e.seller(acctA).GetMyProduct(ctx, connect.NewRequest(&pb.GetMyProductRequest{ProductId: a.ID.String()}))
	if err != nil || own.Msg.GetProduct().GetTitle() != "A 店的山藥" {
		t.Fatalf("A 讀自己的商品 = %v, %v", own, err)
	}
	setReq := &pb.SetStockRequest{SkuId: sku, Quantity: 8, ExpectedQuantity: 5, RequestId: uuid.NewV4().String()}
	set, err := e.seller(acctA).SetStock(ctx, connect.NewRequest(setReq))
	if err != nil || set.Msg.GetSku().GetStockQty() != 8 || set.Msg.GetSku().GetAvailability() != pb.ProductAvailability_PRODUCT_AVAILABILITY_IN_STOCK {
		t.Fatalf("A 設定庫存 = %v, %v", set, err)
	}
	again, err := e.seller(acctA).SetStock(ctx, connect.NewRequest(setReq))
	if err != nil || again.Msg.GetSku().GetStockQty() != 8 {
		t.Fatalf("同一個 request_id 重送設定庫存 = %v, %v", again, err)
	}
}

func TestSetStockMismatchIsAVersionConflictCarryingTheCurrentQuantity(t *testing.T) {
	t.Parallel()
	e := setup(t)
	ctx := context.Background()
	storeID, acct := e.w.Store()
	p := e.w.Active(storeID, acct, e.w.Input(acct, "山藥", 5))
	req := &pb.SetStockRequest{SkuId: p.Skus[0].ID.String(), Quantity: 9, ExpectedQuantity: 4, RequestId: uuid.NewV4().String()}
	_, err := e.seller(acct).SetStock(ctx, connect.NewRequest(req))
	wantCode(t, err, connect.CodeAborted)
	var ce *connect.Error
	if !errors.As(err, &ce) {
		t.Fatal(err)
	}
	var info *errdetails.ErrorInfo
	for _, d := range ce.Details() {
		if v, vErr := d.Value(); vErr == nil {
			if x, ok := v.(*errdetails.ErrorInfo); ok {
				info = x
			}
		}
	}
	if info == nil || info.GetReason() != "VERSION_CONFLICT" || info.GetMetadata()["conflictTarget"] != "stock" || info.GetMetadata()["currentQuantity"] != "5" {
		t.Fatalf("ErrorInfo = %v", info)
	}
	got, err := e.w.Module.Product(ctx, storeID, p.ID)
	if err != nil || got.Skus[0].StockQty != 5 {
		t.Fatalf("a mismatch must not write: %+v, %v", got, err)
	}
}

func TestSellerWritesCarryEtagAndRequestID(t *testing.T) {
	t.Parallel()
	e := setup(t)
	ctx := context.Background()
	_, acct := e.w.Store()
	s := e.seller(acct)
	in := e.w.Input(acct, "山藥", 3)
	create := &pb.CreateProductRequest{RequestId: uuid.NewV4().String(), Product: &pb.ProductInput{
		Title: in.Title, CategoryId: in.CategoryID.String(),
		Gallery: []*pb.ImageInput{{Source: &pb.ImageInput_StagedToken{StagedToken: in.Gallery[0].Token}}},
		Skus:    []*pb.SkuInput{{Price: twd(100), InitialStock: 3}},
	}}
	first, err := s.CreateProduct(ctx, connect.NewRequest(create))
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.CreateProduct(ctx, connect.NewRequest(create))
	if err != nil || again.Msg.GetProduct().GetId() != first.Msg.GetProduct().GetId() {
		t.Fatalf("同一個 request_id 重送要回同一個商品：%v, %v", again, err)
	}
	p := first.Msg.GetProduct()
	if p.GetStatus() != pb.ProductStatus_PRODUCT_STATUS_DRAFT || p.GetEtag() == "" || p.GetSkus()[0].GetStockQty() != 3 {
		t.Fatalf("新商品 = %v", p)
	}
	stale := strconv.FormatInt(mustVersion(t, p.GetEtag())+1, 10)
	_, err = s.SetProductStatus(ctx, connect.NewRequest(&pb.SetProductStatusRequest{RequestId: uuid.NewV4().String(), ProductId: p.GetId(), Etag: stale, Status: pb.ProductStatus_PRODUCT_STATUS_ACTIVE}))
	wantCode(t, err, connect.CodeAborted)
	adjust := &pb.AdjustStockRequest{SkuId: p.GetSkus()[0].GetId(), Delta: 2, RequestId: uuid.NewV4().String()}
	for range 2 {
		adjusted, err := s.AdjustStock(ctx, connect.NewRequest(adjust))
		if err != nil || adjusted.Msg.GetSku().GetStockQty() != 5 {
			t.Fatalf("調整庫存 = %v, %v", adjusted, err)
		}
	}
	active, err := s.SetProductStatus(ctx, connect.NewRequest(&pb.SetProductStatusRequest{RequestId: uuid.NewV4().String(), ProductId: p.GetId(), Etag: p.GetEtag(), Status: pb.ProductStatus_PRODUCT_STATUS_ACTIVE}))
	if err != nil {
		t.Fatalf("調整庫存不改 etag，用舊 etag 上架要成功：%v", err)
	}
	if active.Msg.GetProduct().GetStatus() != pb.ProductStatus_PRODUCT_STATUS_ACTIVE || active.Msg.GetProduct().GetSkus()[0].GetStockQty() != 5 {
		t.Fatalf("上架後 = %v", active.Msg.GetProduct())
	}
	_, err = s.SetStock(ctx, connect.NewRequest(&pb.SetStockRequest{SkuId: p.GetSkus()[0].GetId(), Quantity: 1, ExpectedQuantity: 3, RequestId: uuid.NewV4().String()}))
	wantCode(t, err, connect.CodeAborted)
	count, err := s.CountMyProducts(ctx, connect.NewRequest(&pb.CountMyProductsRequest{Filter: &pb.MyProductFilter{Status: pb.ProductStatus_PRODUCT_STATUS_ACTIVE, StockStatus: pb.StockStatus_STOCK_STATUS_LOW}}))
	if err != nil || count.Msg.GetCount() != 1 || count.Msg.GetDefaultLowStockThreshold() != catalog.DefaultLowStockThreshold {
		t.Fatalf("低庫存計數 = %v, %v", count, err)
	}
}

func mustVersion(t *testing.T, etag string) int64 {
	t.Helper()
	v, err := catalog.ParseEtag(etag)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestNonExposableStoreProductsAreInvisibleToThePublic(t *testing.T) {
	t.Parallel()
	e := setup(t)
	ctx := context.Background()
	hiddenStore, hiddenAcct := e.w.Store()
	shownStore, shownAcct := e.w.Store()
	hidden := e.w.Active(hiddenStore, hiddenAcct, e.w.Input(hiddenAcct, "暫停店的蘋果", 3))
	shown := e.w.Active(shownStore, shownAcct, e.w.Input(shownAcct, "正常店的蘋果", 3))

	visible := func() (list, search []string, getErr error) {
		l, err := e.public.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{}))
		if err != nil {
			t.Fatal(err)
		}
		s, err := e.public.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{Query: "蘋果"}))
		if err != nil {
			t.Fatal(err)
		}
		_, getErr = e.public.GetProduct(ctx, connect.NewRequest(&pb.GetProductRequest{ProductId: hidden.ID.String()}))
		return listedIDs(l.Msg.GetProducts()), listedIDs(s.Msg.GetProducts()), getErr
	}
	list, search, getErr := visible()
	if !contains(list, hidden.ID) || !contains(search, hidden.ID) || getErr != nil {
		t.Fatalf("可曝光時要看得到：list=%v search=%v get=%v", list, search, getErr)
	}
	e.w.SetExposable(hiddenStore, false)
	list, search, getErr = visible()
	if contains(list, hidden.ID) || contains(search, hidden.ID) {
		t.Fatalf("不可曝光的店的商品出現在公開列表 %v 或搜尋 %v", list, search)
	}
	wantCode(t, getErr, connect.CodeNotFound)
	if !contains(list, shown.ID) || !contains(search, shown.ID) {
		t.Fatalf("另一家可曝光的店的商品不該消失：list=%v search=%v", list, search)
	}
	options, err := e.public.GetProductFilterOptions(ctx, connect.NewRequest(&pb.GetProductFilterOptionsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if categories := options.Msg.GetCategories(); options.Msg.GetTotalSize() != 1 || len(categories) != 1 || categories[0].GetProductCount() != 1 {
		t.Fatalf("不可曝光的店的商品計入了選項：total=%d categories=%v", options.Msg.GetTotalSize(), categories)
	}
	byStore, err := e.public.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{Filter: &pb.ProductFilter{StoreIds: []string{strconv.FormatInt(hiddenStore, 10)}}}))
	if err != nil || len(byStore.Msg.GetProducts()) != 0 {
		t.Fatalf("指定不可曝光的店 = %v, %v", byStore, err)
	}
	e.w.SetExposable(hiddenStore, true)
	list, _, getErr = visible()
	if !contains(list, hidden.ID) || getErr != nil {
		t.Fatalf("恢復曝光後要回來：%v %v", list, getErr)
	}
}

func TestArchivedProductPageIsReadableButNotPurchasable(t *testing.T) {
	t.Parallel()
	e := setup(t)
	ctx := context.Background()
	store, acct := e.w.Store()
	p := e.w.Active(store, acct, e.w.Input(acct, "香蕉", 4))
	get := func(id uuid.UUID) (*pb.Product, error) {
		r, err := e.public.GetProduct(ctx, connect.NewRequest(&pb.GetProductRequest{ProductId: id.String()}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetProduct(), nil
	}
	got, err := get(p.ID)
	if err != nil || got.GetAvailability() != pb.ProductAvailability_PRODUCT_AVAILABILITY_IN_STOCK || got.GetSkus()[0].GetAvailability() != pb.ProductAvailability_PRODUCT_AVAILABILITY_IN_STOCK {
		t.Fatalf("ACTIVE = %v, %v", got, err)
	}
	e.w.SetStatus(store, p.ID, catalog.StatusArchived)
	got, err = get(p.ID)
	if err != nil {
		t.Fatalf("下架的商品頁要讀得到：%v", err)
	}
	if got.GetTitle() != "香蕉" || got.GetAvailability() != pb.ProductAvailability_PRODUCT_AVAILABILITY_DISCONTINUED || got.GetSkus()[0].GetAvailability() != pb.ProductAvailability_PRODUCT_AVAILABILITY_DISCONTINUED || got.GetSkus()[0].GetStockQty() != 4 {
		t.Fatalf("ARCHIVED 的商品頁 = %v", got)
	}
	l, err := e.public.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{}))
	if err != nil || contains(listedIDs(l.Msg.GetProducts()), p.ID) {
		t.Fatalf("下架的商品不該在列表：%v %v", l, err)
	}
	e.w.SetStatus(store, p.ID, catalog.StatusDraft)
	_, err = get(p.ID)
	wantCode(t, err, connect.CodeNotFound)
	draft := e.w.Create(store, acct, e.w.Input(acct, "草稿", 1))
	_, err = get(draft.ID)
	wantCode(t, err, connect.CodeNotFound)
	if err := e.w.Module.DeleteProduct(ctx, store, p.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	_, err = get(p.ID)
	wantCode(t, err, connect.CodeNotFound)
}

func TestPublicListPagesWithoutRepeatOrGap(t *testing.T) {
	t.Parallel()
	e := setup(t)
	ctx := context.Background()
	store, acct := e.w.Store()
	var want []uuid.UUID
	for i := range 5 {
		want = append(want, e.w.Active(store, acct, e.w.Input(acct, "商品"+strconv.Itoa(i), 2)).ID)
	}
	seen := map[string]bool{}
	token := ""
	for range 10 {
		r, err := e.public.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{PageSize: 2, PageToken: token}))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range r.Msg.GetProducts() {
			if seen[p.GetId()] {
				t.Fatalf("重複：%s", p.GetId())
			}
			seen[p.GetId()] = true
			if p.GetStore().GetId() != strconv.FormatInt(store, 10) || p.GetCoverImage() == nil {
				t.Fatalf("卡片的店家或主圖沒有組：%v", p)
			}
		}
		if token = r.Msg.GetNextPageToken(); token == "" {
			break
		}
	}
	for _, id := range want {
		if !seen[id.String()] {
			t.Fatalf("漏掉 %s", id)
		}
	}
}

func TestPublicGetsVaryOnAcceptLanguage(t *testing.T) {
	t.Parallel()
	w := httpapitest.NewCatalogWorld(t, pg.NewDB(t, httpapitest.Migrations()...))
	log := slog.New(slog.DiscardHandler)
	h, err := httpapi.NewHandler(httpapi.Deps{Prospect: &prospect.Module{}, Idempotency: w.Idem,
		Procurement: &procurement.Module{}, Catalog: w.Module, ImageAI: &imageai.Module{}, Assistant: &assistant.Module{}, CRM: &crm.Module{}, Coupon: &coupon.Module{}, Cart: &cart.Module{}, Ordering: &ordering.Module{},
		Buyer: &buyer.Module{}, Social: &social.Module{}, Moderation: &moderation.Module{}, Notification: &notification.Module{},
		Ready: func(context.Context) error { return nil }, Delegation: delegation.New(delegation.Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Identity: &identity.Module{}, Jobs: jobs.NewDiscard(), Now: time.Now, Events: events.NewBus(), NewID: uuid.NewV7, Seller: &seller.Reader{}, Social: &social.Module{}}),
		Deletion: &offboarding.Module{}, Seller: &seller.Module{}, Shipping: &shipping.Module{}, Stats: characterize.Stats(t), WebOrigin: characterize.WebOrigin(t), Images: characterize.Images(t),
		ClosingOrders: struct{ httpseller.ClosingOrders }{}, DashboardOrders: struct{ httpseller.DashboardOrders }{}, Discovery: &discovery.Module{}, ReviewQueue: &reviewqueue.Module{}, Review: &review.Module{},
		IM: &im.Module{}, Identity: &identity.Module{}, BizCalendar: &bizcalendar.Store{}, Payment: &payment.Module{}, Logger: log,
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	type result struct {
		StatusCode int
		Header     http.Header
	}
	get := func(procedure, message, lang string) (result, string) {
		t.Helper()
		u := srv.URL + procedure + "?" + url.Values{"connect": {"v1"}, "encoding": {"json"}, "message": {message}}.Encode()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, u, nil)
		if err != nil {
			t.Fatal(err)
		}
		if lang != "" {
			req.Header.Set("Accept-Language", lang)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return result{StatusCode: resp.StatusCode, Header: resp.Header}, string(body)
	}
	varyTokens := func(resp result) map[string]int {
		out := map[string]int{}
		for _, line := range resp.Header.Values("Vary") {
			for _, tok := range strings.Split(line, ",") {
				out[strings.TrimSpace(tok)]++
			}
		}
		return out
	}
	var zh, en string
	if err := w.DB.Pool().QueryRow(t.Context(), `SELECT name->>'zh-TW', COALESCE(name->>'en', '') FROM catalog.categories WHERE parent_id IS NULL ORDER BY position, id LIMIT 1`).Scan(&zh, &en); err != nil {
		t.Fatal(err)
	}
	if en == "" || en == zh {
		t.Fatalf("測試要有與 zh-TW 不同的英文分類名：%q %q", zh, en)
	}
	const list = catalogv1alpha1connect.CatalogPublicServiceListCategoriesProcedure
	for lang, want := range map[string]string{"en": en, "": zh, "zh-TW": zh} {
		resp, body := get(list, "{}", lang)
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Cache-Control") != "public, no-cache" {
			t.Fatalf("%q：%d Cache-Control %q", lang, resp.StatusCode, resp.Header.Get("Cache-Control"))
		}
		tokens := varyTokens(resp)
		for _, name := range []string{"Accept-Language", "Accept-Encoding", "Authorization", "Cookie"} {
			if tokens[name] != 1 {
				t.Fatalf("%q：Vary = %q，缺 %s（或重複）", lang, resp.Header.Values("Vary"), name)
			}
		}
		var parsed struct {
			Categories []struct{ Name string } `json:"categories"`
		}
		if err := json.Unmarshal([]byte(body), &parsed); err != nil || len(parsed.Categories) == 0 || parsed.Categories[0].Name != want {
			t.Fatalf("%q：第一個頂層分類不是 %q：%v %.200s", lang, want, err, body)
		}
	}
	resp, _ := get(catalogv1alpha1connect.CatalogPublicServiceGetProductProcedure, `{"productId":"`+uuid.NewV7().String()+`"}`, "en")
	if resp.StatusCode != http.StatusNotFound || varyTokens(resp)["Accept-Language"] != 1 {
		t.Fatalf("not_found：%d Vary = %q", resp.StatusCode, resp.Header.Values("Vary"))
	}
}

func TestStockWriteReplayAfterTheProductIsDeletedReturnsTheFirstResponse(t *testing.T) {
	t.Parallel()
	e := setup(t)
	ctx := context.Background()
	storeID, acct := e.w.Store()
	p := e.w.Active(storeID, acct, e.w.Input(acct, "將被刪除", 5))
	sku := p.Skus[0].ID.String()
	s := e.seller(acct)

	rid := uuid.NewV4().String()
	first, err := s.AdjustStock(ctx, connect.NewRequest(&pb.AdjustStockRequest{SkuId: sku, Delta: 2, RequestId: rid}))
	if err != nil || first.Msg.GetSku().GetStockQty() != 7 {
		t.Fatalf("第一次調整 = %v, %v", first, err)
	}
	if _, err := s.DeleteProduct(ctx, connect.NewRequest(&pb.DeleteProductRequest{RequestId: uuid.NewV4().String(), ProductId: p.ID.String()})); err != nil {
		t.Fatal(err)
	}
	again, err := s.AdjustStock(ctx, connect.NewRequest(&pb.AdjustStockRequest{SkuId: sku, Delta: 2, RequestId: rid}))
	if err != nil || !proto.Equal(again.Msg, first.Msg) {
		t.Fatalf("商品刪除後重送同一個 request_id 要回第一次的回應：%v, %v，預期 %v", again, err, first.Msg)
	}
	_, otherAcct := e.w.Store()
	_, err = e.seller(otherAcct).AdjustStock(ctx, connect.NewRequest(&pb.AdjustStockRequest{SkuId: sku, Delta: 1, RequestId: uuid.NewV4().String()}))
	wantCode(t, err, connect.CodeNotFound)
}

func TestPublicListCardCarriesCompareAtRangeAndSingleSkuID(t *testing.T) {
	t.Parallel()
	e := setup(t)
	ctx := context.Background()
	store, acct := e.w.Store()
	single := e.w.Input(acct, "單規格", 3)
	single.Skus[0].CompareAtPrice = new(int64(150))
	one := e.w.Active(store, acct, single)
	multi := e.w.Input(acct, "多規格", 3)
	multi.Axes = []catalog.Axis{{Name: "重量", Values: []string{"小", "中", "大"}}}
	multi.Skus = []catalog.SkuInput{
		{Option1: "小", Price: 100, Currency: "TWD", CompareAtPrice: new(int64(180)), StockQty: 1},
		{Option1: "中", Price: 200, Currency: "TWD", StockQty: 1},
		{Option1: "大", Price: 300, Currency: "TWD", CompareAtPrice: new(int64(420)), StockQty: 1},
	}
	many := e.w.Active(store, acct, multi)
	plain := e.w.Active(store, acct, e.w.Input(acct, "無劃線", 3))
	r, err := e.public.SearchProducts(ctx, connect.NewRequest(&pb.SearchProductsRequest{Filter: &pb.ProductFilter{StoreIds: []string{strconv.FormatInt(store, 10)}}}))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]*pb.ProductSummary{}
	for _, p := range r.Msg.GetProducts() {
		got[p.GetId()] = p
	}
	if p := got[one.ID.String()]; p.GetSingleSkuId() != one.Skus[0].ID.String() || p.GetCompareAtMinPrice().GetUnits() != 150 || p.GetCompareAtMaxPrice().GetUnits() != 150 {
		t.Fatalf("單規格卡片：%v", p)
	}
	if p := got[many.ID.String()]; p.SingleSkuId != nil || p.GetCompareAtMinPrice().GetUnits() != 180 || p.GetCompareAtMaxPrice().GetUnits() != 420 {
		t.Fatalf("多規格卡片：%v", p)
	}
	if p := got[plain.ID.String()]; p.CompareAtMinPrice != nil || p.CompareAtMaxPrice != nil || p.SingleSkuId == nil {
		t.Fatalf("沒有劃線價的卡片：%v", p)
	}
}

func twd(units int64) *moneypb.Money { return &moneypb.Money{CurrencyCode: "TWD", Units: units} }
