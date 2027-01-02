package catalog

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/protobuf/proto"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1/catalogv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const (
	goodSessionRef = "0196a2b0-0000-7000-8000-000000000009"
)

var (
	sessionStore = idfixture.Store(5)
	sessionAdmin = idfixture.Admin(31)
)

var sessionID = ids.MustParse[ids.DelegationSessionID](goodSessionRef)

var allProductCaps = []moddelegation.Capability{moddelegation.CapabilityProductsRead, moddelegation.CapabilityProductsWrite, moddelegation.CapabilityProductsPublish, moddelegation.CapabilityProductsDelete}

type fakeSessions struct {
	sessions map[string]moddelegation.DelegationSession
	denied   []string
}

func (f *fakeSessions) TouchDelegation(context.Context, ids.DelegationSessionID) error { return nil }

func (f *fakeSessions) OwnDelegationSession(_ context.Context, id ids.DelegationSessionID, _ ids.AdminID) (moddelegation.DelegationSession, error) {
	v, ok := f.sessions[id.String()]
	if !ok {
		return moddelegation.DelegationSession{}, apperr.DeveloperOnly(apperr.KindNotFound, "delegation session not found")
	}
	return v, nil
}

func (f *fakeSessions) AuthorizeDelegated(_ context.Context, c moddelegation.DelegatedCaller) error {
	if !slices.Contains(c.Session.Capabilities, c.Method.Capability) {
		f.denied = append(f.denied, string(c.Method.Action))
		return apperr.DeveloperOnly(apperr.KindPermissionDenied, "session lacks the capability")
	}
	return nil
}

func sessionWith(caps ...moddelegation.Capability) moddelegation.DelegationSession {
	return moddelegation.DelegationSession{
		ID: sessionID, Status: moddelegation.DelegationActive, Capabilities: caps,
		Actor:  moddelegation.DelegationActor{AdminID: sessionAdmin},
		Target: moddelegation.DelegationTarget{StoreID: sessionStore},
	}
}

type fakeRunner struct {
	readID   string
	write    moddelegation.DelegatedWrite
	failures []error
	replays  []string
	deny     error

	action     moddelegation.AuditAction
	capability moddelegation.Capability
}

func (f *fakeRunner) BeginDelegatedRead(_ context.Context, c moddelegation.DelegatedCaller, resourceID string) (moddelegation.DelegatedReadTicket, seller.Store, error) {
	f.readID = resourceID
	return moddelegation.DelegatedReadTicket{}, seller.Store{StoreID: c.Session.Target.StoreID}, nil
}

func (f *fakeRunner) CompleteDelegatedRead(context.Context, moddelegation.DelegatedReadTicket) error {
	return nil
}

func (f *fakeRunner) FailDelegatedRead(context.Context, moddelegation.DelegatedReadTicket, error) error {
	return nil
}

func (f *fakeRunner) BeginDelegatedWrite(_ context.Context, c moddelegation.DelegatedCaller, w moddelegation.DelegatedWrite) (moddelegation.DelegatedWriteTicket, seller.Store, *delegatedactor.Actor, error) {
	f.write, f.action, f.capability = w, c.Method.Action, c.Method.Capability
	st := seller.Store{StoreID: c.Session.Target.StoreID}
	if f.deny != nil {
		return moddelegation.DelegatedWriteTicket{}, seller.Store{}, nil, f.deny
	}
	return moddelegation.DelegatedWriteTicket{}, st, &delegatedactor.Actor{SessionID: c.Session.ID, StoreID: st.StoreID}, nil
}

func (f *fakeRunner) CompleteDelegatedWrite(context.Context, moddelegation.DelegatedWriteTicket) error {
	return nil
}

func (f *fakeRunner) FailDelegatedWrite(_ context.Context, _ moddelegation.DelegatedWriteTicket, cause error) error {
	f.failures = append(f.failures, cause)
	return nil
}

func (f *fakeRunner) CheckDelegated(context.Context, moddelegation.DelegatedCaller) error { return nil }

func (f *fakeRunner) RecordDelegatedFailure(_ context.Context, _ moddelegation.DelegatedCaller, _ moddelegation.DelegatedWrite, cause error) {
	f.failures = append(f.failures, cause)
}

func (f *fakeRunner) RecordDelegatedReplay(_ context.Context, _ moddelegation.DelegatedCaller, w moddelegation.DelegatedWrite) error {
	f.replays = append(f.replays, w.RequestID.String())
	return nil
}

type fakeIdem struct {
	replay *idempotency.Result
	keys   []idempotency.Key
	kept   []error
}

func (f *fakeIdem) Run(ctx context.Context, key idempotency.Key, _ []byte, codec idempotency.ErrorCodec, do func(ctx context.Context) ([]byte, error)) (idempotency.Result, error) {
	f.keys = append(f.keys, key)
	if f.replay != nil {
		return *f.replay, nil
	}
	out, err := do(ctx)
	if err != nil {
		if codec.Keep(err) {
			f.kept = append(f.kept, err)
		}
		return idempotency.Result{}, err
	}
	return idempotency.Result{Response: out}, nil
}

type fakeDelegatedModule struct {
	calls     []string
	stores    []ids.StoreID
	uploaders []media.Uploader
	versions  []int64
	inputs    []catalog.ProductInput
	actors    []*delegatedactor.Actor
	statuses  []catalog.ProductStatus
	batch     []catalog.VersionedProduct
	products  map[ids.ProductID]catalog.Product
	product   catalog.Product
	page      catalog.ProductPage
	err       error
	listSize  int32
}

func (f *fakeDelegatedModule) rec(name string, store ids.StoreID, actor *delegatedactor.Actor) {
	f.calls = append(f.calls, name)
	f.stores = append(f.stores, store)
	f.actors = append(f.actors, actor)
}

func (f *fakeDelegatedModule) ListSellerProducts(_ context.Context, storeID ids.StoreID, _ catalog.SellerFilter, _ *catalog.ListCursor, size int32) (catalog.ProductPage, error) {
	f.rec("List", storeID, nil)
	f.listSize = size
	return f.page, f.err
}

func (f *fakeDelegatedModule) Product(_ context.Context, storeID ids.StoreID, id ids.ProductID) (catalog.Product, error) {
	f.rec("Product", storeID, nil)
	if p, ok := f.products[id]; ok {
		return p, f.err
	}
	return f.product, f.err
}

func (f *fakeDelegatedModule) CreateProduct(_ context.Context, storeID ids.StoreID, up media.Uploader, in catalog.ProductInput, a *delegatedactor.Actor) (catalog.Product, error) {
	f.rec("Create", storeID, a)
	f.uploaders, f.inputs = append(f.uploaders, up), append(f.inputs, in)
	return f.product, f.err
}

func (f *fakeDelegatedModule) UpdateProduct(_ context.Context, storeID ids.StoreID, up media.Uploader, _ ids.ProductID, version int64, in catalog.ProductInput, a *delegatedactor.Actor) (catalog.Product, error) {
	f.rec("Update", storeID, a)
	f.uploaders, f.versions, f.inputs = append(f.uploaders, up), append(f.versions, version), append(f.inputs, in)
	return f.product, f.err
}

func (f *fakeDelegatedModule) SetProductStatus(_ context.Context, storeID ids.StoreID, _ ids.ProductID, version int64, to catalog.ProductStatus, a *delegatedactor.Actor) (catalog.Product, error) {
	f.rec("SetStatus", storeID, a)
	f.versions, f.statuses = append(f.versions, version), append(f.statuses, to)
	return f.product, f.err
}

func (f *fakeDelegatedModule) UnpublishProducts(_ context.Context, storeID ids.StoreID, items []catalog.VersionedProduct, a *delegatedactor.Actor) ([]catalog.UnpublishedItem, error) {
	f.rec("UnpublishMany", storeID, a)
	f.batch = items
	out := make([]catalog.UnpublishedItem, len(items))
	for i, it := range items {
		out[i] = catalog.UnpublishedItem{ProductID: it.ProductID, VersionBefore: it.Version, VersionAfter: it.Version + 1, Changed: true}
	}
	return out, f.err
}

func (f *fakeDelegatedModule) CountSellerProducts(_ context.Context, storeID ids.StoreID, _ catalog.SellerFilter) (int32, error) {
	f.rec("Count", storeID, nil)
	return 3, f.err
}

func (f *fakeDelegatedModule) OwnSku(_ context.Context, storeID ids.StoreID, id ids.SkuID) (catalog.SkuState, error) {
	f.rec("OwnSku", storeID, nil)
	return catalog.SkuState{Sku: catalog.Sku{ID: id, Currency: "TWD"}}, f.err
}

func (f *fakeDelegatedModule) DeleteProduct(_ context.Context, storeID ids.StoreID, _ ids.ProductID, version int64, a *delegatedactor.Actor) error {
	f.rec("Delete", storeID, a)
	f.versions = append(f.versions, version)
	return f.err
}

func (f *fakeDelegatedModule) AdjustStock(_ context.Context, storeID ids.StoreID, _ ids.SkuID, _ int32, a *delegatedactor.Actor) error {
	f.rec("AdjustStock", storeID, a)
	return f.err
}

func (f *fakeDelegatedModule) SetStock(_ context.Context, storeID ids.StoreID, _ ids.SkuID, _, _ int32, a *delegatedactor.Actor) error {
	f.rec("SetStock", storeID, a)
	return f.err
}

type noOwner struct{}

func (noOwner) ActingStore(context.Context, ids.AccountID, seller.Capability) (seller.Store, error) {
	return seller.Store{}, apperr.DeveloperOnly(apperr.KindPermissionDenied, "a delegated request must not look up the owner's store")
}

func (noOwner) CurrentStore(context.Context, ids.AccountID) (seller.Store, error) {
	return seller.Store{}, apperr.DeveloperOnly(apperr.KindPermissionDenied, "a delegated request must not look up the owner's store")
}

type delegatedRig struct {
	sessions *fakeSessions
	runner   *fakeRunner
	idem     *fakeIdem
	m        *fakeDelegatedModule
	client   catalogv1connect.SellerCatalogAppServiceClient
}

func newDelegatedRig(t *testing.T, caps ...moddelegation.Capability) *delegatedRig {
	t.Helper()
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.DiscardHandler)
	sessions := &fakeSessions{sessions: map[string]moddelegation.DelegationSession{goodSessionRef: sessionWith(caps...)}}
	runner := &fakeRunner{}
	m := &fakeDelegatedModule{product: sampleProduct()}
	idem := &fakeIdem{}
	h, err := NewApp(m, rpc.NewCaller(nil, noOwner{}), runner, idem, images, logger)
	if err != nil {
		t.Fatal(err)
	}
	in, err := httpdelegation.NewInterceptor(sessions, logger, DelegatedDeclaration)
	if err != nil {
		t.Fatal(err)
	}
	path, handler := catalogv1connect.NewSellerCatalogAppServiceHandler(h, connect.WithInterceptors(rpc.NewInterceptor(logger, DelegatedDeclaration.Procedures()...), rpc.NewAccessInterceptor(testAccess), in))
	mux := http.NewServeMux()
	mux.Handle(path, handler)
	srv := httptest.NewServer(asAdmin(mux, idfixture.Admin(31)))
	t.Cleanup(srv.Close)
	return &delegatedRig{sessions: sessions, runner: runner, idem: idem, m: m, client: catalogv1connect.NewSellerCatalogAppServiceClient(srv.Client(), srv.URL)}
}

func asAdmin(next http.Handler, adminID ids.AdminID) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(httpdelegation.DelegationSessionHeader) != "" {
			r = r.WithContext(rpc.WithPrincipal(r.Context(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: adminID}))
		}
		next.ServeHTTP(w, r)
	})
}

func asSession[T any](msg *T) *connect.Request[T] {
	req := connect.NewRequest(msg)
	req.Header().Set(httpdelegation.DelegationSessionHeader, goodSessionRef)
	return req
}

func operation() string {
	return validRequestID()
}

func (r *delegatedRig) calls(t *testing.T) map[string]func() error {
	t.Helper()
	ctx := t.Context()
	id := uuid.UUID{1}.String()
	sku := uuid.UUID{2}.String()
	return map[string]func() error{
		catalogv1connect.SellerCatalogAppServiceListMyProductsProcedure: func() error {
			_, err := r.client.ListMyProducts(ctx, asSession(&pb.ListMyProductsRequest{}))
			return err
		},
		catalogv1connect.SellerCatalogAppServiceGetMyProductProcedure: func() error {
			_, err := r.client.GetMyProduct(ctx, asSession(&pb.GetMyProductRequest{ProductId: id}))
			return err
		},
		catalogv1connect.SellerCatalogAppServiceCountMyProductsProcedure: func() error {
			_, err := r.client.CountMyProducts(ctx, asSession(&pb.CountMyProductsRequest{}))
			return err
		},
		catalogv1connect.SellerCatalogAppServiceCreateProductProcedure: func() error {
			_, err := r.client.CreateProduct(ctx, asSession(&pb.CreateProductRequest{RequestId: operation(), Product: sampleInput()}))
			return err
		},
		catalogv1connect.SellerCatalogAppServiceUpdateProductProcedure: func() error {
			_, err := r.client.UpdateProduct(ctx, asSession(&pb.UpdateProductRequest{RequestId: operation(), ProductId: id, Etag: "3", Product: sampleInput()}))
			return err
		},
		catalogv1connect.SellerCatalogAppServiceSetProductStatusProcedure: func() error {
			_, err := r.client.SetProductStatus(ctx, asSession(&pb.SetProductStatusRequest{RequestId: operation(), ProductId: id, Etag: "3", Status: pb.ProductStatus_PRODUCT_STATUS_ACTIVE}))
			return err
		},
		catalogv1connect.SellerCatalogAppServiceDeleteProductProcedure: func() error {
			_, err := r.client.DeleteProduct(ctx, asSession(&pb.DeleteProductRequest{RequestId: operation(), ProductId: id, Etag: "3"}))
			return err
		},
		catalogv1connect.SellerCatalogAppServiceAdjustStockProcedure: func() error {
			_, err := r.client.AdjustStock(ctx, asSession(&pb.AdjustStockRequest{RequestId: operation(), SkuId: sku, Delta: 2}))
			return err
		},
		catalogv1connect.SellerCatalogAppServiceSetStockProcedure: func() error {
			_, err := r.client.SetStock(ctx, asSession(&pb.SetStockRequest{RequestId: operation(), SkuId: sku, Quantity: 4, ExpectedQuantity: 2}))
			return err
		},
		catalogv1connect.SellerCatalogAppServiceBatchArchiveProductsProcedure: func() error {
			_, err := r.client.BatchArchiveProducts(ctx, asSession(&pb.BatchArchiveProductsRequest{RequestId: operation(), Items: []*pb.BatchArchiveItem{{ProductId: id, Etag: "3"}}}))
			return err
		},
	}
}

func TestEveryDelegatedMethodDeclaresItsCapabilityAndAuditAction(t *testing.T) {
	t.Parallel()
	want := map[string]moddelegation.DelegatedMethod{
		catalogv1connect.SellerCatalogAppServiceListMyProductsProcedure:       {Capability: "PRODUCTS_READ", Action: "PRODUCT_READ", Resource: "PRODUCT"},
		catalogv1connect.SellerCatalogAppServiceGetMyProductProcedure:         {Capability: "PRODUCTS_READ", Action: "PRODUCT_READ", Resource: "PRODUCT"},
		catalogv1connect.SellerCatalogAppServiceCountMyProductsProcedure:      {Capability: "PRODUCTS_READ", Action: "PRODUCT_READ", Resource: "PRODUCT"},
		catalogv1connect.SellerCatalogAppServiceCreateProductProcedure:        {Capability: "PRODUCTS_WRITE", Action: "PRODUCT_CREATE", Resource: "PRODUCT"},
		catalogv1connect.SellerCatalogAppServiceUpdateProductProcedure:        {Capability: "PRODUCTS_WRITE", Action: "PRODUCT_UPDATE", Resource: "PRODUCT"},
		catalogv1connect.SellerCatalogAppServiceSetProductStatusProcedure:     {Capability: "PRODUCTS_PUBLISH", Action: "PRODUCT_PUBLISH", Resource: "PRODUCT"},
		catalogv1connect.SellerCatalogAppServiceDeleteProductProcedure:        {Capability: "PRODUCTS_DELETE", Action: "PRODUCT_DELETE", Resource: "PRODUCT"},
		catalogv1connect.SellerCatalogAppServiceAdjustStockProcedure:          {Capability: "PRODUCTS_WRITE", Action: "PRODUCT_STOCK_ADJUST", Resource: "PRODUCT"},
		catalogv1connect.SellerCatalogAppServiceSetStockProcedure:             {Capability: "PRODUCTS_WRITE", Action: "PRODUCT_STOCK_SET", Resource: "PRODUCT"},
		catalogv1connect.SellerCatalogAppServiceBatchArchiveProductsProcedure: {Capability: "PRODUCTS_PUBLISH", Action: "PRODUCT_BATCH_UNPUBLISH", Resource: "PRODUCT"},
	}
	if len(want) != len(DelegatedDeclaration.Methods) {
		t.Fatalf("宣告 %d 個方法，預期 %d 個", len(DelegatedDeclaration.Methods), len(want))
	}
	for proc, w := range want {
		if got := DelegatedDeclaration.Methods[proc]; got != w {
			t.Errorf("%s 的宣告 = %+v，預期 %+v", proc, got, w)
		}
	}
}

func TestMissingCapabilityIsPermissionDeniedForEveryMethod(t *testing.T) {
	t.Parallel()
	for proc, w := range DelegatedDeclaration.Methods {
		r := newDelegatedRig(t, slices.DeleteFunc(slices.Clone(allProductCaps), func(c moddelegation.Capability) bool { return c == w.Capability })...)
		err := r.calls(t)[proc]()
		if connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("%s 沒有 %s：%v，預期 permission_denied", proc, w.Capability, err)
		}
		if len(r.m.calls) != 0 {
			t.Errorf("%s 被拒絕後仍呼叫了模組：%v", proc, r.m.calls)
		}
		if len(r.sessions.denied) != 1 || r.sessions.denied[0] != string(w.Action) {
			t.Errorf("%s 拒絕的稽核動作 = %v，預期 [%s]", proc, r.sessions.denied, w.Action)
		}
	}
}

func TestSessionWithoutPublishCapabilityCannotChangeStatusOrBatchArchive(t *testing.T) {
	t.Parallel()
	for _, proc := range []string{catalogv1connect.SellerCatalogAppServiceSetProductStatusProcedure, catalogv1connect.SellerCatalogAppServiceBatchArchiveProductsProcedure} {
		r := newDelegatedRig(t, moddelegation.CapabilityProductsRead, moddelegation.CapabilityProductsWrite, moddelegation.CapabilityProductsDelete)
		err := r.calls(t)[proc]()
		if connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("%s 沒有 products.publish：%v，預期 permission_denied", proc, err)
		}
		if len(r.m.calls) != 0 {
			t.Errorf("%s 被拒絕後仍呼叫了模組：%v", proc, r.m.calls)
		}
	}
}

func TestSessionWithoutDeleteCapabilityCannotDelete(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, moddelegation.CapabilityProductsRead, moddelegation.CapabilityProductsWrite, moddelegation.CapabilityProductsPublish)
	err := r.calls(t)[catalogv1connect.SellerCatalogAppServiceDeleteProductProcedure]()
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("沒有 products.delete 的刪除：%v，預期 permission_denied", err)
	}
	if len(r.m.calls) != 0 {
		t.Fatalf("被拒絕後仍呼叫了模組：%v", r.m.calls)
	}
}

func TestEveryDelegatedMethodUsesTheSessionStoreAndPassesTheActor(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, allProductCaps...)
	for proc, do := range r.calls(t) {
		if err := do(); err != nil {
			t.Fatalf("%s：%v", proc, err)
		}
	}
	if len(r.m.calls) < len(DelegatedDeclaration.Methods) {
		t.Fatalf("模組呼叫 %v，少於方法數", r.m.calls)
	}
	for i, s := range r.m.stores {
		if s != sessionStore {
			t.Errorf("模組的第 %d 次呼叫 %s 收到店家 %s，預期 session 的店家 %s", i, r.m.calls[i], s, sessionStore)
		}
	}
	reads := []string{"List", "Product", "Count", "OwnSku"}
	for i, name := range r.m.calls {
		if !slices.Contains(reads, name) && (r.m.actors[i] == nil || r.m.actors[i].SessionID != sessionID) {
			t.Errorf("%s 傳給模組的代行者 = %+v，預期元件交來的那一個", name, r.m.actors[i])
		}
	}
	want := media.Uploader{AdminID: sessionAdmin, Store: sessionStore}
	for _, up := range r.m.uploaders {
		if up != want {
			t.Errorf("上傳者 = %+v，預期 %+v", up, want)
		}
	}
}

func TestEveryDelegatedWriteGoesThroughTheAuditedComponent(t *testing.T) {
	t.Parallel()
	for proc, w := range DelegatedDeclaration.Methods {
		if w.Action == moddelegation.AuditProductRead {
			continue
		}
		r := newDelegatedRig(t, allProductCaps...)
		if err := r.calls(t)[proc](); err != nil {
			t.Fatalf("%s：%v", proc, err)
		}
		if r.runner.write.RequestID == (uuid.UUID{}) {
			t.Errorf("%s 沒有經過 DelegatedWrite：%+v", proc, r.runner.write)
		}
	}
}

func TestSetProductStatusAuditsTheActionOfTheTargetStatus(t *testing.T) {
	t.Parallel()
	for status, want := range map[pb.ProductStatus]moddelegation.AuditAction{
		pb.ProductStatus_PRODUCT_STATUS_ACTIVE:   moddelegation.AuditProductPublish,
		pb.ProductStatus_PRODUCT_STATUS_ARCHIVED: moddelegation.AuditProductUnpublish,
		pb.ProductStatus_PRODUCT_STATUS_DRAFT:    moddelegation.AuditProductDraft,
	} {
		r := newDelegatedRig(t, allProductCaps...)
		if _, err := r.client.SetProductStatus(t.Context(), asSession(&pb.SetProductStatusRequest{RequestId: operation(), ProductId: uuid.UUID{1}.String(), Etag: "3", Status: status})); err != nil {
			t.Fatal(err)
		}
		if r.runner.action != want || r.runner.capability != moddelegation.CapabilityProductsPublish {
			t.Errorf("%v 的稽核 = %s／%s，預期 %s／products.publish", status, r.runner.action, r.runner.capability, want)
		}
	}
}

func TestAppMethodsOutsideTheDelegableSetRejectTheDelegationHeader(t *testing.T) {
	t.Parallel()
	logger := slog.New(slog.DiscardHandler)
	called := false
	inner := connect.UnaryFunc(func(context.Context, connect.AnyRequest) (connect.AnyResponse, error) {
		called = true
		return nil, nil
	})
	req := connect.NewRequest(&pb.ListMyProductsRequest{})
	req.Header().Set(httpdelegation.DelegationSessionHeader, goodSessionRef)
	admin := rpc.WithPrincipal(t.Context(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(31)})
	_, err := rpc.NewInterceptor(logger).WrapUnary(inner)(admin, &specRequest{Request: req, procedure: catalogv1connect.SellerCatalogAppServiceListMyProductsProcedure})
	if connect.CodeOf(err) != connect.CodePermissionDenied || called {
		t.Fatalf("不在集合的 App 方法帶代行標頭：%v（called=%v），預期 permission_denied", err, called)
	}
	_, err = rpc.NewInterceptor(logger, DelegatedDeclaration.Procedures()...).WrapUnary(inner)(admin, &specRequest{Request: req, procedure: catalogv1connect.SellerCatalogAppServiceListMyProductsProcedure})
	if err != nil || !called {
		t.Fatalf("集合內的 App 方法帶代行標頭：%v（called=%v），預期放行給代行 interceptor", err, called)
	}
}

type specRequest struct {
	*connect.Request[pb.ListMyProductsRequest]
	procedure string
}

func (r *specRequest) Spec() connect.Spec {
	return connect.Spec{Procedure: r.procedure, StreamType: connect.StreamTypeUnary}
}

func TestOwnerRequestWithoutTheHeaderDoesNotResolveADelegation(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, allProductCaps...)
	_, err := r.client.CountMyProducts(t.Context(), connect.NewRequest(&pb.CountMyProductsRequest{}))
	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("沒有代行標頭也沒有帳號：%v，預期 unauthenticated", err)
	}
	if len(r.m.calls) != 0 {
		t.Fatalf("呼叫了模組：%v", r.m.calls)
	}
}

func TestDelegatedWritesRequireAUUIDv4RequestID(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, allProductCaps...)
	id := uuid.UUID{1}.String()
	ctx := t.Context()
	bad := map[string]string{
		"missing":      "",
		"not a uuidv4": uuid.UUID{9}.String(),
	}
	for name, requestID := range bad {
		_, err := r.client.SetProductStatus(ctx, asSession(&pb.SetProductStatusRequest{RequestId: requestID, ProductId: id, Etag: "3", Status: pb.ProductStatus_PRODUCT_STATUS_ACTIVE}))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s：%v，預期 invalid_argument", name, err)
		}
	}
	if len(r.m.calls) != 0 {
		t.Fatalf("不合法的 operation 仍呼叫了模組：%v", r.m.calls)
	}
}

func TestCreatePassesTheOperationRequestIDToTheRunner(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, allProductCaps...)
	op := operation()
	if _, err := r.client.CreateProduct(t.Context(), asSession(&pb.CreateProductRequest{RequestId: op, Product: sampleInput()})); err != nil {
		t.Fatal(err)
	}
	w := r.runner.write
	if w.RequestID.String() != op {
		t.Fatalf("交給元件的 request_id = %s", w.RequestID)
	}
	if w.ResourceName != "山藥" {
		t.Fatalf("建立的稽核資料 = %+v", w)
	}
}

func TestDelegatedUpdateReplacesTheWholeInput(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, allProductCaps...)
	id := uuid.UUID{1}.String()
	send := func(title string) {
		in := sampleInput()
		in.Title = title
		if _, err := r.client.UpdateProduct(t.Context(), asSession(&pb.UpdateProductRequest{RequestId: operation(), ProductId: id, Etag: catalog.Etag(41), Product: in})); err != nil {
			t.Fatal(err)
		}
	}
	send("同一個")
	if got := r.m.inputs[0]; got.Title != "同一個" || r.m.versions[0] != 41 {
		t.Fatalf("模組收到 %+v、版本 %d，預期整份輸入與 etag 的 41", got, r.m.versions[0])
	}
	if r.runner.write.ResourceID != id || r.runner.write.Version == nil || *r.runner.write.Version != 41 {
		t.Fatalf("稽核的資源 = %+v", r.runner.write)
	}
}

func TestPublishAndUnpublishSetTheTargetStatusWithTheEtag(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, allProductCaps...)
	id := uuid.UUID{1}.String()
	ctx := t.Context()
	if _, err := r.client.SetProductStatus(ctx, asSession(&pb.SetProductStatusRequest{RequestId: operation(), ProductId: id, Etag: catalog.Etag(7), Status: pb.ProductStatus_PRODUCT_STATUS_ACTIVE})); err != nil {
		t.Fatal(err)
	}
	if _, err := r.client.SetProductStatus(ctx, asSession(&pb.SetProductStatusRequest{RequestId: operation(), ProductId: id, Etag: catalog.Etag(8), Status: pb.ProductStatus_PRODUCT_STATUS_ARCHIVED})); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.m.statuses, []catalog.ProductStatus{catalog.StatusActive, catalog.StatusArchived}) || !slices.Equal(r.m.versions, []int64{7, 8}) {
		t.Fatalf("狀態 %v、版本 %v", r.m.statuses, r.m.versions)
	}
	if _, err := r.client.SetProductStatus(ctx, asSession(&pb.SetProductStatusRequest{RequestId: operation(), ProductId: id, Status: pb.ProductStatus_PRODUCT_STATUS_ACTIVE})); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("沒有 etag：%v，預期 invalid_argument", err)
	}
}

func TestADelegationDenialInsideTheWriteIsNotStoredForReplay(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, allProductCaps...)
	revoked := moddelegation.New(moddelegation.Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Identity: &identity.Module{}, Jobs: jobs.NewDiscard(), Now: time.Now, Events: events.NewBus(), NewID: uuid.NewV7, Seller: &seller.Reader{}, Social: &social.Module{}}).
		CheckDelegated(t.Context(), moddelegation.DelegatedCaller{Session: moddelegation.DelegationSession{Status: moddelegation.DelegationRevoked}})
	if !moddelegation.IsDelegationDenial(revoked) {
		t.Fatalf("撤銷的 session 應回代行拒絕：%v", revoked)
	}
	r.runner.deny = revoked
	_, err := r.client.CreateProduct(t.Context(), asSession(&pb.CreateProductRequest{RequestId: operation(), Product: sampleInput()}))
	if err == nil {
		t.Fatal("代行拒絕應回錯誤")
	}
	if len(r.idem.kept) != 0 {
		t.Fatalf("代行拒絕被存成冪等結果：%v", r.idem.kept)
	}
	r.runner.deny = nil
	r.m.err = apperr.DeveloperOnly(apperr.KindNotFound, "product not found")
	_, _ = r.client.CreateProduct(t.Context(), asSession(&pb.CreateProductRequest{RequestId: operation(), Product: sampleInput()}))
	if len(r.idem.kept) != 1 {
		t.Fatalf("資源模組的業務錯誤應保存：%v", r.idem.kept)
	}
}

func TestReplayAnswersFromTheIdempotencyRecordWithoutCallingTheModuleAndAuditsTheAttempt(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, allProductCaps...)
	first := uuid.UUID{6}
	stored, err := proto.Marshal(&pb.CreateProductResponse{Product: &pb.SellerProduct{Id: first.String(), Title: "第一次的結果", Etag: catalog.Etag(9)}})
	if err != nil {
		t.Fatal(err)
	}
	r.m.err = apperr.DeveloperOnly(apperr.KindNotFound, "product deleted")
	r.idem.replay = &idempotency.Result{Replayed: true, Response: stored}
	rid := operation()
	res, err := r.client.CreateProduct(t.Context(), asSession(&pb.CreateProductRequest{RequestId: rid, Product: sampleInput()}))
	if err != nil {
		t.Fatal(err)
	}
	got := res.Msg.GetProduct()
	if got.GetId() != first.String() || got.GetTitle() != "第一次的結果" || got.GetEtag() != catalog.Etag(9) {
		t.Fatalf("重送的回應 = %v，預期冪等紀錄存下的回應", res.Msg)
	}
	if len(r.m.calls) != 0 {
		t.Fatalf("重送不該再讀或寫模組：%v", r.m.calls)
	}
	if !slices.Equal(r.runner.replays, []string{rid}) || len(r.runner.failures) != 0 {
		t.Fatalf("重送的稽核 = %v、失敗 %v，預期一列重送", r.runner.replays, r.runner.failures)
	}
	want := idempotency.Key{StoreID: sessionStore, Method: catalogv1connect.SellerCatalogAppServiceCreateProductProcedure, RequestID: uuid.MustParse(rid)}
	if len(r.idem.keys) != 1 || r.idem.keys[0] != want {
		t.Fatalf("冪等鍵 = %v，預期 %v", r.idem.keys, want)
	}
}

func TestDelegatedDeleteWithoutAnEtagIsInvalidArgumentAndNeverReachesTheModule(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, allProductCaps...)
	_, err := r.client.DeleteProduct(t.Context(), asSession(&pb.DeleteProductRequest{RequestId: operation(), ProductId: uuid.UUID{9}.String()}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("沒有 etag 的代行刪除 = %v，預期 invalid_argument", err)
	}
	if len(r.m.calls) != 0 || len(r.idem.keys) != 0 {
		t.Fatalf("驗證失敗不該進冪等層或模組：%v %v", r.m.calls, r.idem.keys)
	}
}

func TestReplayedStoredErrorIsAuditedAsAReplayNotAFailure(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, allProductCaps...)
	stored, err := proto.Marshal(&status.Status{Code: int32(connect.CodeAborted), Message: "第一次的錯誤"})
	if err != nil {
		t.Fatal(err)
	}
	r.idem.replay = &idempotency.Result{Replayed: true, Error: stored, ErrorKind: "failed_precondition", ErrorReason: "PRODUCT_HAS_ACTIVE_MEASURE"}
	_, err = r.client.CreateProduct(t.Context(), asSession(&pb.CreateProductRequest{RequestId: operation(), Product: sampleInput()}))
	if connect.CodeOf(err) != connect.CodeAborted {
		t.Fatalf("重播的錯誤 = %v，預期第一次的 aborted", err)
	}
	if len(r.runner.failures) != 0 || len(r.runner.replays) != 1 {
		t.Fatalf("稽核 失敗=%v 重送=%v，預期一列重送、沒有失敗列", r.runner.failures, r.runner.replays)
	}
}

func TestReplayedErrorWithAnUnknownRecordedKindStillReturnsTheStoredErrorAndAuditsAReplay(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, allProductCaps...)
	stored, err := proto.Marshal(&status.Status{Code: int32(connect.CodeAborted), Message: "第一次的錯誤"})
	if err != nil {
		t.Fatal(err)
	}
	r.idem.replay = &idempotency.Result{Replayed: true, Error: stored, ErrorKind: "retired_kind", ErrorReason: "RETIRED_REASON"}
	_, err = r.client.CreateProduct(t.Context(), asSession(&pb.CreateProductRequest{RequestId: operation(), Product: sampleInput()}))
	if connect.CodeOf(err) != connect.CodeAborted {
		t.Fatalf("重播的錯誤 = %v，預期存下的 aborted 與訊息，不是 internal", err)
	}
	if len(r.runner.failures) != 0 || len(r.runner.replays) != 1 {
		t.Fatalf("稽核 失敗=%v 重送=%v，預期一列重送", r.runner.failures, r.runner.replays)
	}
}

func TestListClampsThePageSizeAndBindsTheTokenToTheSessionStoreAndFilter(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, allProductCaps...)
	next := &catalog.ListCursor{Key: 5, ID: uuid.UUID{3}}
	r.m.page = catalog.ProductPage{Next: next}
	res, err := r.client.ListMyProducts(t.Context(), asSession(&pb.ListMyProductsRequest{PageSize: 500, Filter: &pb.MyProductFilter{Status: pb.ProductStatus_PRODUCT_STATUS_ACTIVE}}))
	if err != nil {
		t.Fatal(err)
	}
	if r.m.listSize != maxDelegatedPageSize {
		t.Fatalf("page size = %d，預期夾到 %d", r.m.listSize, maxDelegatedPageSize)
	}
	if _, err := r.client.ListMyProducts(t.Context(), asSession(&pb.ListMyProductsRequest{})); err != nil {
		t.Fatal(err)
	}
	if r.m.listSize != maxDelegatedPageSize {
		t.Fatalf("沒帶 page_size 的代行 page size = %d，預期 %d", r.m.listSize, maxDelegatedPageSize)
	}
	token := res.Msg.GetNextPageToken()
	if token == "" {
		t.Fatal("有下一頁卻沒有 next_page_token")
	}
	_, err = r.client.ListMyProducts(t.Context(), asSession(&pb.ListMyProductsRequest{PageToken: token, Filter: &pb.MyProductFilter{Status: pb.ProductStatus_PRODUCT_STATUS_DRAFT}}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("換篩選用同一個 token：%v，預期 invalid_argument", err)
	}
	if _, err = r.client.ListMyProducts(t.Context(), asSession(&pb.ListMyProductsRequest{PageToken: token, Filter: &pb.MyProductFilter{Status: pb.ProductStatus_PRODUCT_STATUS_ACTIVE}})); err != nil {
		t.Fatalf("同篩選的 token：%v", err)
	}
}

func batchRequest(items ...*pb.BatchArchiveItem) *pb.BatchArchiveProductsRequest {
	return &pb.BatchArchiveProductsRequest{RequestId: operation(), Items: items}
}

func item(n byte, etag string) *pb.BatchArchiveItem {
	return &pb.BatchArchiveItem{ProductId: uuid.UUID{n}.String(), Etag: etag}
}

func TestBatchUnpublishValidatesItems(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, allProductCaps...)
	tooMany := make([]*pb.BatchArchiveItem, moddelegation.DelegationMaxBatch+1)
	for i := range tooMany {
		tooMany[i] = item(byte(i+1), "3")
	}
	for name, req := range map[string]*pb.BatchArchiveProductsRequest{
		"no items":  batchRequest(),
		"too many":  batchRequest(tooMany...),
		"duplicate": batchRequest(item(1, "3"), item(1, "4")),
		"no etag":   batchRequest(item(1, "")),
		"bad id":    batchRequest(&pb.BatchArchiveItem{ProductId: "x", Etag: "3"}),
	} {
		if _, err := r.client.BatchArchiveProducts(t.Context(), asSession(req)); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s：%v，預期 invalid_argument", name, err)
		}
	}
	if len(r.m.calls) != 0 {
		t.Fatalf("不合法的批次仍呼叫了模組：%v", r.m.calls)
	}
}

func TestBatchUnpublishIsOneComponentCallOneModuleCallAndOrderIndependentItems(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, allProductCaps...)
	a, b := ids.From[ids.ProductID](uuid.UUID{2}), ids.From[ids.ProductID](uuid.UUID{1})
	pa, pb2 := sampleProduct(), sampleProduct()
	pa.ID, pa.Version, pa.Status = a, 5, catalog.StatusArchived
	pb2.ID, pb2.Version, pb2.Status = b, 8, catalog.StatusArchived
	r.m.products = map[ids.ProductID]catalog.Product{a: pa, b: pb2}
	res, err := r.client.BatchArchiveProducts(t.Context(), asSession(batchRequest(item(2, catalog.Etag(4)), item(1, catalog.Etag(7)))))
	if err != nil {
		t.Fatal(err)
	}
	if got := r.m.batch; len(got) != 2 || got[0].ProductID != a || got[0].Version != 4 || got[1].ProductID != b || got[1].Version != 7 {
		t.Fatalf("模組收到的項目 = %+v", got)
	}
	unpublish := 0
	for _, c := range r.m.calls {
		if c == "UnpublishMany" {
			unpublish++
		}
	}
	if unpublish != 1 || r.runner.write.ResourceName != "2 項商品" {
		t.Fatalf("模組批次呼叫 %d 次、稽核名稱 %q", unpublish, r.runner.write.ResourceName)
	}
	ps := res.Msg.GetProducts()
	if len(ps) != 2 || ps[0].GetProductId() != a.String() || ps[0].GetEtag() != catalog.Etag(5) || ps[1].GetStatus() != pb.ProductStatus_PRODUCT_STATUS_ARCHIVED {
		t.Fatalf("回應 = %v", ps)
	}
}

func TestBatchConflictIsAbortedWithTheConflictingIDsInTheErrorDetails(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, allProductCaps...)
	r.m.err = &catalog.BatchVersionConflictError{ProductIDs: []ids.ProductID{ids.From[ids.ProductID](uuid.UUID{9}), ids.From[ids.ProductID](uuid.UUID{3})}}
	_, err := r.client.BatchArchiveProducts(t.Context(), asSession(batchRequest(item(3, "3"), item(9, "3"), item(5, "3"))))
	if connect.CodeOf(err) != connect.CodeAborted {
		t.Fatalf("code = %v，預期 aborted：%v", connect.CodeOf(err), err)
	}
	var info *errdetails.ErrorInfo
	var ce *connect.Error
	if !errors.As(err, &ce) {
		t.Fatal(err)
	}
	for _, d := range ce.Details() {
		if v, e := d.Value(); e == nil {
			if x, ok := v.(*errdetails.ErrorInfo); ok {
				info = x
			}
		}
	}
	if info == nil || info.GetReason() != "VERSION_CONFLICT" {
		t.Fatalf("ErrorInfo = %v，預期 reason VERSION_CONFLICT", info)
	}
	want := uuid.UUID{3}.String() + "," + uuid.UUID{9}.String()
	if got := info.GetMetadata()["conflictingProductIds"]; got != want {
		t.Fatalf("conflictingProductIds = %q，預期 %q", got, want)
	}
}

func TestSingleVersionConflictIsAbortedWithVersionConflict(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, allProductCaps...)
	r.m.err = catalog.ErrVersionConflict
	_, err := r.client.SetProductStatus(t.Context(), asSession(&pb.SetProductStatusRequest{RequestId: operation(), ProductId: uuid.UUID{1}.String(), Etag: "3", Status: pb.ProductStatus_PRODUCT_STATUS_ARCHIVED}))
	if connect.CodeOf(err) != connect.CodeAborted {
		t.Fatalf("code = %v，預期 aborted", connect.CodeOf(err))
	}
}

func TestWriteDeclarationsAgreeWithTheAuditSubscriberMapping(t *testing.T) {
	t.Parallel()
	events := map[string]any{
		catalogv1connect.SellerCatalogAppServiceCreateProductProcedure:        catalog.ProductCreated{},
		catalogv1connect.SellerCatalogAppServiceUpdateProductProcedure:        catalog.ProductUpdated{},
		catalogv1connect.SellerCatalogAppServiceSetProductStatusProcedure:     catalog.ProductPublished{},
		catalogv1connect.SellerCatalogAppServiceDeleteProductProcedure:        catalog.ProductDeleted{},
		catalogv1connect.SellerCatalogAppServiceAdjustStockProcedure:          catalog.ProductStockAdjusted{},
		catalogv1connect.SellerCatalogAppServiceSetStockProcedure:             catalog.ProductStockSet{},
		catalogv1connect.SellerCatalogAppServiceBatchArchiveProductsProcedure: catalog.ProductsUnpublished{},
	}
	for proc, e := range events {
		w, ok := moddelegation.ProductWriteFor(e)
		if !ok {
			t.Fatalf("%T 不是代行會稽核的事件", e)
		}
		if m := DelegatedDeclaration.Methods[proc]; m.Capability != w.Capability || m.Action != w.Action {
			t.Errorf("%s 宣告 %+v，訂閱者寫 %+v", proc, m, w)
		}
	}
	if _, ok := moddelegation.ProductWriteFor(catalog.ProductWritten{}); ok {
		t.Fatal("共用欄位型別不是事件")
	}
}

func TestBatchUnpublishFirstCallAnswersFromTheWriteOutcome(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, allProductCaps...)
	if _, err := r.client.BatchArchiveProducts(t.Context(), asSession(batchRequest(item(1, catalog.Etag(4))))); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.m.calls, []string{"UnpublishMany"}) {
		t.Fatalf("模組呼叫 = %v，預期只有 UnpublishMany", r.m.calls)
	}
}

func TestPublishAndUnpublishAnswerFromTheWrittenProductWithoutReReading(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, allProductCaps...)
	p := sampleProduct()
	p.ID, p.Version = ids.From[ids.ProductID](uuid.UUID{1}), 8
	r.m.product = p
	res, err := r.client.SetProductStatus(t.Context(), asSession(&pb.SetProductStatusRequest{RequestId: operation(), ProductId: p.ID.String(), Etag: catalog.Etag(7), Status: pb.ProductStatus_PRODUCT_STATUS_ACTIVE}))
	if err != nil {
		t.Fatal(err)
	}
	if res.Msg.GetProduct().GetId() != p.ID.String() || res.Msg.GetProduct().GetEtag() != catalog.Etag(8) {
		t.Fatalf("回應 = %v，預期寫入後的商品", res.Msg.GetProduct())
	}
	if !slices.Equal(r.m.calls, []string{"SetStatus"}) {
		t.Fatalf("模組呼叫 = %v，預期只有 SetStatus（不再讀商品）", r.m.calls)
	}
}

func TestDelegatedUnpublishOfDraftsIsFailedPreconditionWithTheDraftIDs(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, allProductCaps...)
	r.m.err = catalog.ErrNotPublished
	_, err := r.client.SetProductStatus(t.Context(), asSession(&pb.SetProductStatusRequest{RequestId: operation(), ProductId: uuid.UUID{1}.String(), Etag: "3", Status: pb.ProductStatus_PRODUCT_STATUS_ARCHIVED}))
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("單一下架草稿 code = %v，預期 failed_precondition：%v", connect.CodeOf(err), err)
	}
	if info := errorInfoOf(t, err); info == nil || info.GetReason() != "PRODUCT_NOT_PUBLISHED" || info.GetMetadata()["notPublishedProductIds"] != (uuid.UUID{1}).String() {
		t.Fatalf("單一 ErrorInfo = %v，預期 PRODUCT_NOT_PUBLISHED 與該商品 ID", info)
	}
	r.m.err = &catalog.BatchNotPublishedError{ProductIDs: []ids.ProductID{ids.From[ids.ProductID](uuid.UUID{3}), ids.From[ids.ProductID](uuid.UUID{9})}}
	_, err = r.client.BatchArchiveProducts(t.Context(), asSession(batchRequest(item(3, "3"), item(9, "3"), item(5, "3"))))
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("批次含草稿 code = %v，預期 failed_precondition：%v", connect.CodeOf(err), err)
	}
	want := uuid.UUID{3}.String() + "," + uuid.UUID{9}.String()
	if info := errorInfoOf(t, err); info == nil || info.GetReason() != "PRODUCT_NOT_PUBLISHED" || info.GetMetadata()["notPublishedProductIds"] != want {
		t.Fatalf("批次 ErrorInfo = %v，預期 PRODUCT_NOT_PUBLISHED 與 %q", info, want)
	}
}

func errorInfoOf(t *testing.T, err error) *errdetails.ErrorInfo {
	t.Helper()
	var ce *connect.Error
	if !errors.As(err, &ce) {
		t.Fatal(err)
	}
	for _, d := range ce.Details() {
		if v, e := d.Value(); e == nil {
			if x, ok := v.(*errdetails.ErrorInfo); ok {
				return x
			}
		}
	}
	return nil
}

func TestSingleReadPassesTheProductIDAndListsPassNone(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, allProductCaps...)
	id := uuid.UUID{1}.String()
	if _, err := r.client.GetMyProduct(t.Context(), asSession(&pb.GetMyProductRequest{ProductId: id})); err != nil {
		t.Fatal(err)
	}
	if r.runner.readID != id {
		t.Fatalf("單筆讀取的資源 ID = %q，預期 %q", r.runner.readID, id)
	}
	if _, err := r.client.ListMyProducts(t.Context(), asSession(&pb.ListMyProductsRequest{})); err != nil {
		t.Fatal(err)
	}
	if r.runner.readID != "" {
		t.Fatalf("列表讀取的資源 ID = %q，預期空", r.runner.readID)
	}
}
