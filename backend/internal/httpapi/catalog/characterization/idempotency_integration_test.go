//go:build integration

package characterization

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1/catalogv1alpha1connect"
)

func (m *monolith) ownerClient(token string) catalogv1alpha1connect.SellerCatalogAppServiceClient {
	return catalogv1alpha1connect.NewSellerCatalogAppServiceClient(m.srv.Client(), m.srv.URL, connect.WithInterceptors(bearer(token)))
}

func localizedMessage(t *testing.T, ce *connect.Error) string {
	t.Helper()
	for _, d := range ce.Details() {
		v, err := d.Value()
		if err != nil {
			t.Fatal(err)
		}
		if lm, ok := v.(*errdetails.LocalizedMessage); ok {
			return lm.GetMessage()
		}
	}
	t.Fatal("錯誤沒有 LocalizedMessage")
	return ""
}

func (m *monolith) storeRequests(t *testing.T, requestID string) int {
	t.Helper()
	var n int
	if err := m.db.Pool().QueryRow(t.Context(), `SELECT count(*) FROM idempotency.store_requests WHERE request_id = $1`, requestID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (m *monolith) attempts(t *testing.T, sessionID int64, requestID string) map[string]int {
	t.Helper()
	rows, err := m.db.Pool().Query(t.Context(), `SELECT result || ':' || COALESCE(failure_reason, '') FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND request_id = $2`, sessionID, requestID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]int{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		got[k]++
	}
	return got
}

func TestOwnerAndDelegatedRetriesReturnTheFirstResponseUntilItExpires(t *testing.T) {
	m := startMonolith(t)
	ctx := t.Context()
	token, store := m.newCustomer(t, true)
	owner := m.ownerClient(token)
	s := m.delegate(t, "idem", store, append(productCaps, delegation.CapabilityProductsDelete)...)
	category := m.leafCategory(t)

	rid := newRequestID()
	req := &pb.CreateProductRequest{RequestId: rid, Product: delegatedInput(category, "店主建立")}
	first, err := owner.CreateProduct(ctx, connect.NewRequest(req))
	if err != nil {
		t.Fatal(err)
	}
	again, err := owner.CreateProduct(ctx, connect.NewRequest(req))
	if err != nil || !proto.Equal(again.Msg, first.Msg) {
		t.Fatalf("店主同鍵重送 = %v，預期第一次的回應", err)
	}
	changed := proto.Clone(req).(*pb.CreateProductRequest)
	changed.Product.Title = "改過"
	_, err = owner.CreateProduct(ctx, connect.NewRequest(changed))
	wantCode(t, err, connect.CodeInvalidArgument)

	p := publish(t, s, first.Msg.GetProduct())
	drid := newRequestID()
	del := &pb.DeleteProductRequest{RequestId: drid, ProductId: p.GetId(), Etag: p.GetEtag()}
	if _, err := s.client.DeleteProduct(ctx, connect.NewRequest(del)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.client.DeleteProduct(ctx, connect.NewRequest(del)); err != nil {
		t.Fatalf("代行刪除後重送 = %v，預期第一次的成功", err)
	}
	other := proto.Clone(del).(*pb.DeleteProductRequest)
	other.Etag = "99"
	_, err = s.client.DeleteProduct(ctx, connect.NewRequest(other))
	wantCode(t, err, connect.CodeInvalidArgument)
	var reused *connect.Error
	if !errors.As(err, &reused) {
		t.Fatalf("err = %v，預期 connect 錯誤", err)
	}
	if got := localizedMessage(t, reused); got != "這個請求已用不同的內容送出過，請重新操作。" {
		t.Fatalf("LocalizedMessage = %q，預期同鍵不同內容的專屬句子", got)
	}
	got := m.attempts(t, s.id, drid)
	if got["SUCCEEDED:"] != 1 || got["REPLAYED:"] != 1 || got["FAILED:IDEMPOTENCY_KEY_REUSED"] != 1 || len(got) != 3 {
		t.Fatalf("代行刪除的稽核 = %v，預期執行一列 SUCCEEDED、重播一列 REPLAYED、一列 KEY_REUSED", got)
	}
	if m.storeRequests(t, drid) != 1 {
		t.Fatal("代行刪除應留一筆冪等紀錄")
	}

	vrid := newRequestID()
	_, err = owner.CreateProduct(ctx, connect.NewRequest(&pb.CreateProductRequest{RequestId: vrid, Product: &pb.ProductInput{CategoryId: category}}))
	wantCode(t, err, connect.CodeInvalidArgument)
	if m.storeRequests(t, vrid) != 0 {
		t.Fatal("驗證失敗不得留冪等紀錄")
	}

	second, err := owner.CreateProduct(ctx, connect.NewRequest(&pb.CreateProductRequest{RequestId: newRequestID(), Product: delegatedInput(category, "更新用")}))
	if err != nil {
		t.Fatal(err)
	}
	urid := newRequestID()
	upd := &pb.UpdateProductRequest{RequestId: urid, ProductId: second.Msg.GetProduct().GetId(), Etag: second.Msg.GetProduct().GetEtag(), Product: delegatedInput(category, "更新後")}
	updated, err := owner.UpdateProduct(ctx, connect.NewRequest(upd))
	if err != nil {
		t.Fatal(err)
	}
	if again, err := owner.UpdateProduct(ctx, connect.NewRequest(upd)); err != nil || !proto.Equal(again.Msg, updated.Msg) {
		t.Fatalf("未到期重送 = %v，預期第一次的回應", err)
	}
	if _, err := m.db.Pool().Exec(ctx, `UPDATE idempotency.store_requests SET created_at = created_at - interval '25 hours', expires_at = expires_at - interval '25 hours' WHERE request_id = $1`, urid); err != nil {
		t.Fatal(err)
	}
	_, err = owner.UpdateProduct(ctx, connect.NewRequest(upd))
	wantCode(t, err, connect.CodeAborted)
}

func (m *monolith) delegateAgain(t *testing.T, key string, store int64, caps ...delegation.Capability) delegatedSession {
	t.Helper()
	ctx := t.Context()
	a, err := m.identity.Authenticate(ctx, m.adminToken)
	if err != nil {
		t.Fatal(err)
	}
	started, err := m.delegation.StartDelegation(ctx, delegation.StartDelegationInput{
		AdminID: a.Principal.ID, StoreID: store, Reason: delegation.ReasonSellerRequest, CaseReference: "HK-2026-" + key,
		Capabilities: caps, TTLSeconds: 1800, IdempotencyKey: "start-" + key, RequestID: "start-" + key, CorrelationID: "corr-" + key, UserAgent: "integration-test",
	})
	if err != nil {
		t.Fatal(err)
	}
	r, err := m.delegation.RedeemDelegationHandoff(ctx, started.HandoffCode)
	if err != nil {
		t.Fatal(err)
	}
	s, err := m.delegation.ResolveDelegation(ctx, r.Credential, false)
	if err != nil {
		t.Fatal(err)
	}
	header := connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			req.Header().Set(httpdelegation.OperationSessionHeader, r.Credential)
			return next(ctx, req)
		}
	})
	return delegatedSession{
		id: s.ID, credential: r.Credential, storeID: store,
		client: catalogv1alpha1connect.NewSellerCatalogAppServiceClient(m.srv.Client(), m.srv.URL, connect.WithInterceptors(header)),
	}
}

func (m *monolith) products(t *testing.T, storeID int64) int {
	t.Helper()
	var n int
	if err := m.db.Pool().QueryRow(t.Context(), `SELECT count(*) FROM catalog.products WHERE store_id = $1`, storeID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestTheSameRequestIDFromAnotherSessionDoesNotRerun(t *testing.T) {
	m := startMonolith(t)
	ctx := t.Context()
	token, store := m.newCustomer(t, true)
	storeID, err := strconv.ParseInt(store, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	owner := m.ownerClient(token)
	a := m.delegate(t, "idem-a", store, productCaps...)
	category := m.leafCategory(t)

	rid := newRequestID()
	req := &pb.CreateProductRequest{RequestId: rid, Product: delegatedInput(category, "跨工作階段")}
	first, err := a.client.CreateProduct(ctx, connect.NewRequest(req))
	if err != nil {
		t.Fatal(err)
	}
	if err := m.delegation.EndDelegation(ctx, a.credential); err != nil {
		t.Fatal(err)
	}
	b := m.delegateAgain(t, "idem-b", storeID, productCaps...)
	fromB, err := b.client.CreateProduct(ctx, connect.NewRequest(req))
	if err != nil || !proto.Equal(fromB.Msg, first.Msg) {
		t.Fatalf("另一個代行工作階段同鍵 = %v，預期第一次的回應", err)
	}
	fromOwner, err := owner.CreateProduct(ctx, connect.NewRequest(req))
	if err != nil || !proto.Equal(fromOwner.Msg, first.Msg) {
		t.Fatalf("店主同鍵 = %v，預期第一次的回應", err)
	}
	if n := m.products(t, storeID); n != 1 {
		t.Fatalf("商品數 = %d，預期只建立一次", n)
	}
	if m.storeRequests(t, rid) != 1 {
		t.Fatal("三次請求應只留一筆冪等紀錄")
	}
	if got := m.attempts(t, a.id, rid); got["SUCCEEDED:"] != 1 || len(got) != 1 {
		t.Fatalf("工作階段 A 的稽核 = %v，預期執行一列成功", got)
	}
	if got := m.attempts(t, b.id, rid); got["REPLAYED:"] != 1 || len(got) != 1 {
		t.Fatalf("工作階段 B 的稽核 = %v，預期重播一列 REPLAYED", got)
	}
}

func TestAnInFlightRequestWithTheSameKeyIsAbortedWithARetryableReason(t *testing.T) {
	m := startMonolith(t)
	ctx := t.Context()
	token, store := m.newCustomer(t, true)
	storeID, err := strconv.ParseInt(store, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	owner := m.ownerClient(token)
	category := m.leafCategory(t)

	rid := newRequestID()
	req := &pb.CreateProductRequest{RequestId: rid, Product: delegatedInput(category, "處理中")}
	holder, err := m.db.Pool().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := holder.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('idempotency:' || $1::bigint::text || ':' || $2::text || ':' || $3::uuid::text, 0))`,
		storeID, catalogv1alpha1connect.SellerCatalogAppServiceCreateProductProcedure, rid); err != nil {
		t.Fatal(err)
	}

	_, err = owner.CreateProduct(ctx, connect.NewRequest(req))
	wantCode(t, err, connect.CodeAborted)
	var ce *connect.Error
	if !errors.As(err, &ce) {
		t.Fatalf("err = %v，預期 connect 錯誤", err)
	}
	var reason string
	var retry *errdetails.RetryInfo
	for _, d := range ce.Details() {
		v, derr := d.Value()
		if derr != nil {
			t.Fatal(derr)
		}
		switch x := v.(type) {
		case *errdetails.ErrorInfo:
			reason = x.GetReason()
		case *errdetails.RetryInfo:
			retry = x
		}
	}
	if reason != "REQUEST_IN_PROGRESS" {
		t.Fatalf("reason = %q，預期 REQUEST_IN_PROGRESS", reason)
	}
	if got := localizedMessage(t, ce); got != "相同的請求仍在處理中，請稍後再試。" {
		t.Fatalf("LocalizedMessage = %q，預期處理中的專屬句子", got)
	}
	if retry == nil || retry.GetRetryDelay().AsDuration() <= 0 {
		t.Fatalf("RetryInfo = %v，預期帶重試間隔", retry)
	}
	if m.products(t, storeID) != 0 || m.storeRequests(t, rid) != 0 {
		t.Fatal("處理中被拒的請求不得建立商品或留冪等紀錄")
	}

	if err := holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.CreateProduct(ctx, connect.NewRequest(req)); err != nil {
		t.Fatalf("鎖釋放後重送 = %v，預期成功", err)
	}
	if m.products(t, storeID) != 1 || m.storeRequests(t, rid) != 1 {
		t.Fatal("釋放後應只建立一個商品與一筆冪等紀錄")
	}
}

func TestAMediaWaitIsNotStoredAndTheSameKeyRunsAgain(t *testing.T) {
	m := startMonolith(t)
	ctx := t.Context()
	token, store := m.newCustomer(t, true)
	owner := m.ownerClient(token)
	category := m.leafCategory(t)

	m.media.SetFailConfirm(apperr.FailedPrecondition("圖片還在處理"))
	rid := newRequestID()
	req := &pb.CreateProductRequest{RequestId: rid, Product: delegatedInput(category, "圖片處理中")}
	_, err := owner.CreateProduct(ctx, connect.NewRequest(req))
	wantCode(t, err, connect.CodeInvalidArgument)
	if n := m.storeRequests(t, rid); n != 0 {
		t.Fatalf("圖片未就緒後冪等紀錄 = %d，預期 0", n)
	}
	_, err = owner.CreateProduct(ctx, connect.NewRequest(req))
	wantCode(t, err, connect.CodeInvalidArgument)
	if n := m.storeRequests(t, rid); n != 0 {
		t.Fatalf("同鍵重送後冪等紀錄 = %d，預期 0", n)
	}

	m.media.SetFailConfirm(nil)
	res, err := owner.CreateProduct(ctx, connect.NewRequest(req))
	if err != nil {
		t.Fatalf("圖片就緒後同鍵重送 = %v，預期成功", err)
	}
	if res.Msg.GetProduct().GetId() == "" {
		t.Fatal("成功的回應沒有商品")
	}
	if m.storeRequests(t, rid) != 1 {
		t.Fatal("成功後應留一筆冪等紀錄")
	}
	storeID, err := strconv.ParseInt(store, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if n := m.products(t, storeID); n != 1 {
		t.Fatalf("商品數 = %d，預期 1", n)
	}
}
