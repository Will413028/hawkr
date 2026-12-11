//go:build integration

package characterization

import (
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1/catalogv1alpha1connect"
)

func (m *monolith) ownerClient(token string) catalogv1alpha1connect.SellerCatalogAppServiceClient {
	return catalogv1alpha1connect.NewSellerCatalogAppServiceClient(m.srv.Client(), m.srv.URL, connect.WithInterceptors(bearer(token)))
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
	got := m.attempts(t, s.id, drid)
	if got["SUCCEEDED:"] != 2 || got["FAILED:IDEMPOTENCY_KEY_REUSED"] != 1 || len(got) != 2 {
		t.Fatalf("代行刪除的稽核 = %v，預期執行與重播各一列成功、一列 KEY_REUSED", got)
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
