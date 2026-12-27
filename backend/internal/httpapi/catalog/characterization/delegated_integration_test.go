//go:build integration

package characterization

import (
	"context"
	"strconv"
	"testing"
	"uuid"

	"connectrpc.com/connect"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1/catalogv1alpha1connect"
	socialpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1alpha1/socialv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func subscribeProductAudit(bus *events.Bus, m *delegation.Module) {
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductCreated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductUpdated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductPublished)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductUnpublished)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductPublishRepeated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductUnpublishRepeated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductsUnpublished)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductDrafted)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductDraftRepeated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductDeleted)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductStockAdjusted)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductStockSet)
}

type delegatedSession struct {
	id      uuid.UUID
	adminID int64
	storeID int64
	client  catalogv1alpha1connect.SellerCatalogAppServiceClient
}

func (m *monolith) delegate(t *testing.T, key string, storeID string, caps ...delegation.Capability) delegatedSession {
	t.Helper()
	ctx := t.Context()
	store, err := strconv.ParseInt(storeID, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	a, err := m.identity.Authenticate(ctx, m.adminToken)
	if err != nil {
		t.Fatal(err)
	}
	admin := a.Principal.ID
	if _, err := m.delegation.GrantDelegationAuthorization(ctx, delegation.DelegationAuthorizationChange{
		AdminID: admin, StoreID: store, Source: delegation.AuthorizationContract, SourceReference: "CT-2026-" + key,
		Capabilities: caps, OperationReason: "合約簽署", RequestID: "grant-" + key,
	}); err != nil {
		t.Fatal(err)
	}
	started, err := m.delegation.StartDelegation(ctx, delegation.StartDelegationInput{
		AdminID: admin, StoreID: store, Reason: delegation.ReasonSellerRequest, CaseReference: "HK-2026-" + key,
		Capabilities: caps, TTLSeconds: 1800, RequestID: "start-" + key, CorrelationID: "corr-" + key, UserAgent: "integration-test",
	})
	if err != nil {
		t.Fatal(err)
	}
	id := started.Session.ID
	return delegatedSession{
		id: id, adminID: admin, storeID: store,
		client: catalogv1alpha1connect.NewSellerCatalogAppServiceClient(m.srv.Client(), m.srv.URL, connect.WithInterceptors(m.asDelegate(id))),
	}
}

func (m *monolith) delegateImage(t *testing.T, s delegatedSession) string {
	t.Helper()
	return m.uploads.Public(t, media.Uploader{ID: s.adminID, Admin: true, Store: s.storeID}, newImageName()).Token
}

func (m *monolith) asDelegate(sessionID uuid.UUID) connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			req.Header().Set("Authorization", "Bearer "+m.adminToken)
			req.Header().Set(httpdelegation.DelegationSessionHeader, sessionID.String())
			return next(ctx, req)
		}
	}
}

func (m *monolith) leafCategory(t *testing.T) string {
	t.Helper()
	var id uuid.UUID
	if err := m.db.Pool().QueryRow(t.Context(), `SELECT c.id FROM catalog.categories c WHERE NOT EXISTS (SELECT 1 FROM catalog.categories k WHERE k.parent_id = c.id) ORDER BY c.position, c.id LIMIT 1`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id.String()
}

func (m *monolith) auditRows(t *testing.T, sessionID uuid.UUID, action, result string) int {
	t.Helper()
	var n int
	if err := m.db.Pool().QueryRow(t.Context(), `SELECT count(*) FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND action = $2 AND result = $3`, sessionID, action, result).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func delegatedInput(category, title, image string) *pb.ProductInput {
	return &pb.ProductInput{Title: title, CategoryId: category, Skus: []*pb.SkuInput{{Price: twd(300), InitialStock: 5}},
		Gallery: []*pb.ImageInput{{Source: &pb.ImageInput_StagedToken{StagedToken: image}}}}
}

func publish(t *testing.T, s delegatedSession, p *pb.SellerProduct) *pb.SellerProduct {
	t.Helper()
	res, err := s.client.SetProductStatus(t.Context(), connect.NewRequest(&pb.SetProductStatusRequest{RequestId: newRequestID(), ProductId: p.GetId(), Etag: p.GetEtag(), Status: pb.ProductStatus_PRODUCT_STATUS_ACTIVE}))
	if err != nil {
		t.Fatal(err)
	}
	return res.Msg.GetProduct()
}

func wantCode(t *testing.T, err error, code connect.Code) {
	t.Helper()
	if connect.CodeOf(err) != code {
		t.Fatalf("err = %v，預期 %v", err, code)
	}
}

var productCaps = []delegation.Capability{delegation.CapabilityProductsRead, delegation.CapabilityProductsWrite, delegation.CapabilityProductsPublish}

func TestDelegatedCallsToTheOwnerServiceWriteAuditRowsInTheSessionStore(t *testing.T) {
	m := startMonolith(t)
	ctx := t.Context()
	_, store := m.newCustomer(t, true)
	s := m.delegate(t, "audit", store, productCaps...)
	category := m.leafCategory(t)

	created, err := s.client.CreateProduct(ctx, connect.NewRequest(&pb.CreateProductRequest{RequestId: newRequestID(), Product: delegatedInput(category, "代行建立", m.delegateImage(t, s))}))
	if err != nil {
		t.Fatal(err)
	}
	p := created.Msg.GetProduct()
	if n := m.auditRows(t, s.id, "PRODUCT_CREATE", "SUCCEEDED"); n != 1 {
		t.Fatalf("PRODUCT_CREATE 成功稽核列 %d，預期 1", n)
	}
	got, err := s.client.GetMyProduct(ctx, connect.NewRequest(&pb.GetMyProductRequest{ProductId: p.GetId()}))
	if err != nil || got.Msg.GetProduct().GetTitle() != "代行建立" {
		t.Fatalf("代行讀回 = %v %v", got, err)
	}
	var owner int64
	if err := m.db.Pool().QueryRow(ctx, `SELECT store_id FROM catalog.products WHERE id = $1`, p.GetId()).Scan(&owner); err != nil || owner != s.storeID {
		t.Fatalf("商品的店家 = %d（%v），預期 session 的店家 %d", owner, err, s.storeID)
	}
	if _, err := s.client.AdjustStock(ctx, connect.NewRequest(&pb.AdjustStockRequest{RequestId: newRequestID(), SkuId: p.GetSkus()[0].GetId(), Delta: 3})); err != nil {
		t.Fatal(err)
	}
	if n := m.auditRows(t, s.id, "PRODUCT_STOCK_ADJUST", "SUCCEEDED"); n != 1 {
		t.Fatalf("PRODUCT_STOCK_ADJUST 成功稽核列 %d，預期 1", n)
	}
	p = publish(t, s, p)
	if n := m.auditRows(t, s.id, "PRODUCT_PUBLISH", "SUCCEEDED"); n != 1 {
		t.Fatalf("轉上架的稽核動作要是 PRODUCT_PUBLISH：%d 列", n)
	}
	if _, err := s.client.SetProductStatus(ctx, connect.NewRequest(&pb.SetProductStatusRequest{RequestId: newRequestID(), ProductId: p.GetId(), Etag: p.GetEtag(), Status: pb.ProductStatus_PRODUCT_STATUS_ARCHIVED})); err != nil {
		t.Fatal(err)
	}
	if n := m.auditRows(t, s.id, "PRODUCT_UNPUBLISH", "SUCCEEDED"); n != 1 {
		t.Fatalf("轉下架的稽核動作要是 PRODUCT_UNPUBLISH：%d 列", n)
	}
}

func TestDelegatedDeleteWithoutTheDeleteCapabilityIsDeniedAndAudited(t *testing.T) {
	m := startMonolith(t)
	ctx := t.Context()
	_, store := m.newCustomer(t, true)
	s := m.delegate(t, "nodelete", store, productCaps...)
	created, err := s.client.CreateProduct(ctx, connect.NewRequest(&pb.CreateProductRequest{RequestId: newRequestID(), Product: delegatedInput(m.leafCategory(t), "不能刪", m.delegateImage(t, s))}))
	if err != nil {
		t.Fatal(err)
	}
	id := created.Msg.GetProduct().GetId()
	_, err = s.client.DeleteProduct(ctx, connect.NewRequest(&pb.DeleteProductRequest{RequestId: newRequestID(), ProductId: id}))
	wantCode(t, err, connect.CodePermissionDenied)
	if n := m.auditRows(t, s.id, "PRODUCT_DELETE", "FAILED"); n != 1 {
		t.Fatalf("被拒的刪除要寫一列 FAILED：%d 列", n)
	}
	if _, err := s.client.GetMyProduct(ctx, connect.NewRequest(&pb.GetMyProductRequest{ProductId: id})); err != nil {
		t.Fatalf("被拒的刪除後商品要還在：%v", err)
	}
}

func TestDelegatedSessionCannotReachAnotherStoresProduct(t *testing.T) {
	m := startMonolith(t)
	ctx := t.Context()
	ownerToken, _ := m.newCustomer(t, true)
	_, target := m.newCustomer(t, true)
	owner := catalogv1alpha1connect.NewSellerCatalogAppServiceClient(m.srv.Client(), m.srv.URL, connect.WithInterceptors(bearer(ownerToken)))
	other, err := owner.CreateProduct(ctx, connect.NewRequest(&pb.CreateProductRequest{RequestId: newRequestID(), Product: delegatedInput(m.leafCategory(t), "別家的", m.image(t, ownerToken))}))
	if err != nil {
		t.Fatal(err)
	}
	s := m.delegate(t, "scope", target, productCaps...)
	_, err = s.client.GetMyProduct(ctx, connect.NewRequest(&pb.GetMyProductRequest{ProductId: other.Msg.GetProduct().GetId()}))
	wantCode(t, err, connect.CodeNotFound)
	_, err = s.client.SetProductStatus(ctx, connect.NewRequest(&pb.SetProductStatusRequest{RequestId: newRequestID(), ProductId: other.Msg.GetProduct().GetId(), Etag: other.Msg.GetProduct().GetEtag(), Status: pb.ProductStatus_PRODUCT_STATUS_ARCHIVED}))
	wantCode(t, err, connect.CodeNotFound)
}

func TestDelegatedBatchArchiveIsAtomic(t *testing.T) {
	m := startMonolith(t)
	ctx := t.Context()
	_, store := m.newCustomer(t, true)
	s := m.delegate(t, "batch", store, productCaps...)
	category := m.leafCategory(t)
	var items []*pb.BatchArchiveItem
	for _, title := range []string{"甲", "乙"} {
		c, err := s.client.CreateProduct(ctx, connect.NewRequest(&pb.CreateProductRequest{RequestId: newRequestID(), Product: delegatedInput(category, title, m.delegateImage(t, s))}))
		if err != nil {
			t.Fatal(err)
		}
		p := publish(t, s, c.Msg.GetProduct())
		items = append(items, &pb.BatchArchiveItem{ProductId: p.GetId(), Etag: p.GetEtag()})
	}
	stale := []*pb.BatchArchiveItem{items[0], {ProductId: items[1].GetProductId(), Etag: "99"}}
	_, err := s.client.BatchArchiveProducts(ctx, connect.NewRequest(&pb.BatchArchiveProductsRequest{RequestId: newRequestID(), Items: stale}))
	wantCode(t, err, connect.CodeAborted)
	first, err := s.client.GetMyProduct(ctx, connect.NewRequest(&pb.GetMyProductRequest{ProductId: items[0].GetProductId()}))
	if err != nil || first.Msg.GetProduct().GetStatus() == pb.ProductStatus_PRODUCT_STATUS_ARCHIVED {
		t.Fatalf("有一項版本衝突時整批都不能下架：%v %v", first.Msg.GetProduct().GetStatus(), err)
	}
	if n := m.auditRows(t, s.id, "PRODUCT_BATCH_UNPUBLISH", "SUCCEEDED"); n != 0 {
		t.Fatalf("衝突的批次不得記成功：%d 列", n)
	}
	res, err := s.client.BatchArchiveProducts(ctx, connect.NewRequest(&pb.BatchArchiveProductsRequest{RequestId: newRequestID(), Items: items}))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Msg.GetProducts() {
		if p.GetStatus() != pb.ProductStatus_PRODUCT_STATUS_ARCHIVED {
			t.Fatalf("批次下架的結果 %v", res.Msg.GetProducts())
		}
	}
	if n := m.auditRows(t, s.id, "PRODUCT_BATCH_UNPUBLISH", "SUCCEEDED"); n != 1 {
		t.Fatalf("批次下架要一列成功稽核：%d 列", n)
	}
}

func TestAppMethodsOutsideTheDelegableSetRejectTheDelegationHeader(t *testing.T) {
	m := startMonolith(t)
	ctx := t.Context()
	_, store := m.newCustomer(t, true)
	s := m.delegate(t, "outside", store, productCaps...)
	social := socialv1alpha1connect.NewSocialAppServiceClient(m.srv.Client(), m.srv.URL, connect.WithInterceptors(m.asDelegate(s.id)))
	_, err := social.LikePost(ctx, connect.NewRequest(&socialpb.LikePostRequest{PostId: uuid.NewV4().String()}))
	wantCode(t, err, connect.CodePermissionDenied)
}

func bearer(token string) connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			req.Header().Set("Authorization", "Bearer "+token)
			return next(ctx, req)
		}
	}
}

func TestAStoreOwnerBearerWithADelegationSessionIsRejected(t *testing.T) {
	m := startMonolith(t)
	ctx := t.Context()
	_, store := m.newCustomer(t, true)
	s := m.delegate(t, "suspended-bearer", store, productCaps...)
	account, err := m.identity.DevNewAccount(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.identity.SuspendAccount(ctx, identity.SuspendInput{AccountID: account, Category: policy.Other, Reason: "檢舉成立", SourceRef: "test:1"}); err != nil {
		t.Fatal(err)
	}
	token, err := m.identity.DevSession(ctx, account)
	if err != nil {
		t.Fatal(err)
	}
	header := connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			req.Header().Set(httpdelegation.DelegationSessionHeader, s.id.String())
			return next(ctx, req)
		}
	})
	delegated := catalogv1alpha1connect.NewSellerCatalogAppServiceClient(m.srv.Client(), m.srv.URL, connect.WithInterceptors(bearer(token), header))
	category := m.leafCategory(t)
	_, err = delegated.CreateProduct(ctx, connect.NewRequest(&pb.CreateProductRequest{RequestId: newRequestID(), Product: delegatedInput(category, "停權帳號帶代行標頭", m.image(t, token))}))
	wantCode(t, err, connect.CodePermissionDenied)
	ownerToken, _ := m.newCustomer(t, true)
	owner := catalogv1alpha1connect.NewSellerCatalogAppServiceClient(m.srv.Client(), m.srv.URL, connect.WithInterceptors(bearer(ownerToken), header))
	_, err = owner.CreateProduct(ctx, connect.NewRequest(&pb.CreateProductRequest{RequestId: newRequestID(), Product: delegatedInput(category, "店主帶代行標頭", m.image(t, ownerToken))}))
	wantCode(t, err, connect.CodePermissionDenied)
	suspendedOnly := catalogv1alpha1connect.NewSellerCatalogAppServiceClient(m.srv.Client(), m.srv.URL, connect.WithInterceptors(bearer(token)))
	_, err = suspendedOnly.CreateProduct(ctx, connect.NewRequest(&pb.CreateProductRequest{RequestId: newRequestID(), Product: delegatedInput(category, "停權帳號自己寫", m.image(t, token))}))
	wantCode(t, err, connect.CodePermissionDenied)
}
