//go:build integration

package delegation

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
)

var (
	methodProductDraft       = DelegatedMethod{Capability: CapabilityProductsPublish, Action: AuditProductDraft, Resource: ResourceProduct}
	methodProductDelete      = DelegatedMethod{Capability: CapabilityProductsDelete, Action: AuditProductDelete, Resource: ResourceProduct}
	methodProductStockAdjust = DelegatedMethod{Capability: CapabilityProductsWrite, Action: AuditProductStockAdjust, Resource: ResourceProduct}
	methodProductStockSet    = DelegatedMethod{Capability: CapabilityProductsWrite, Action: AuditProductStockSet, Resource: ResourceProduct}
)

func (f *fixture) delegatedDo(c DelegatedCaller, op uuid.UUID, id uuid.UUID, do func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) error) (DelegatedWriteResult, error) {
	w := DelegatedWrite{RequestID: op, ResourceID: id.String(), PayloadHash: DelegatedPayloadHash(c.Method.Action, id, op)}
	res, err := f.m.DelegatedWrite(context.Background(), c, w,
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) error {
			return handlerErr(do(ctx, st, actor))
		})
	if err != nil {
		f.m.RecordDelegatedFailure(context.Background(), c, w, err)
	}
	return res, err
}

func (f *fixture) productAuditRow(t *testing.T, sid int64, action string) (result, capability, resourceID string, after *int64) {
	t.Helper()
	if n := f.auditRows(t, sid, action); n != 1 {
		t.Fatalf("%s 的稽核要恰好一列：%d", action, n)
	}
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT result, capability, coalesce(resource_id, ''), resource_version_after
		FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND action = $2`, sid, action).Scan(&result, &capability, &resourceID, &after); err != nil {
		t.Fatal(err)
	}
	return result, capability, resourceID, after
}

func TestDelegatedDraftStockAndDeleteEachLeaveOneAuditRowOfTheirOwnAction(t *testing.T) {
	f := build(t, true)
	ctx := context.Background()
	o := f.newOperator(t, "prod-stock-delete", append(productCaps, CapabilityProductsDelete)...)
	sid := o.session.Session.ID

	p := f.activeProduct(t, o, "地瓜")
	sku := p.Skus[0].ID
	if _, err := f.setProductStatus(f.caller(t, o, methodProductDraft), f.op("轉草稿"), p.ID, p.Version, catalog.StatusDraft); err != nil {
		t.Fatal(err)
	}
	if _, err := f.delegatedDo(f.caller(t, o, methodProductStockAdjust), f.op("補貨"), p.ID, func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) error {
		return f.catalog.AdjustStock(ctx, st.StoreID, uuid.NewV7().String(), sku, 5, actor)
	}); err != nil {
		t.Fatal(err)
	}
	cur, err := f.catalog.Product(ctx, o.storeID, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.delegatedDo(f.caller(t, o, methodProductStockSet), f.op("盤點"), p.ID, func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) error {
		return f.catalog.SetStock(ctx, st.StoreID, uuid.NewV7().String(), sku, 2, cur.Skus[0].StockQty, actor)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.delegatedDo(f.caller(t, o, methodProductDelete), f.op("刪除"), p.ID, func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) error {
		return f.catalog.DeleteProduct(ctx, st.StoreID, p.ID, cur.Version, actor)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.catalog.Product(ctx, o.storeID, p.ID); !errors.Is(err, catalog.ErrProductNotFound) {
		t.Fatalf("刪除後讀商品 = %v", err)
	}

	for _, w := range []struct{ action, capability string }{
		{"PRODUCT_DRAFT", "products.publish"},
		{"PRODUCT_STOCK_ADJUST", "products.write"},
		{"PRODUCT_STOCK_SET", "products.write"},
		{"PRODUCT_DELETE", "products.delete"},
	} {
		result, capability, resourceID, after := f.productAuditRow(t, sid, w.action)
		if result != "SUCCEEDED" || capability != w.capability || resourceID != p.ID.String() || after == nil || *after != cur.Version {
			t.Fatalf("%s 的稽核列 = %s %s %s after=%v，預期版本 %d", w.action, result, capability, resourceID, after, cur.Version)
		}
	}
	if n := f.auditRows(t, sid, "PRODUCT_UNPUBLISH"); n != 0 {
		t.Fatalf("轉草稿不得記成下架：%d 列", n)
	}
}

func TestDeleteWithoutTheDeleteCapabilityIsDeniedAndTheProductStays(t *testing.T) {
	f := build(t, true)
	ctx := context.Background()
	o := f.newOperator(t, "prod-no-delete", productCaps...)
	sid := o.session.Session.ID
	p := f.mustCreateProduct(t, o, "芋頭")
	c := f.caller(t, o, methodProductDelete)

	if d, ok := DelegationDenialOf(f.m.AuthorizeDelegated(ctx, c)); !ok || d.Denial != DenialCapabilityDenied {
		t.Fatalf("沒有 products.delete 的授權檢查 = %+v", d)
	}
	called := false
	if _, err := f.delegatedDo(c, f.op("刪除"), p.ID, func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) error {
		called = true
		return f.catalog.DeleteProduct(ctx, st.StoreID, p.ID, 0, actor)
	}); !isCapabilityDenied(err) {
		t.Fatalf("沒有 products.delete 的刪除 = %v", err)
	}
	if called {
		t.Fatal("被拒的刪除仍呼叫了 catalog")
	}
	if _, err := f.catalog.Product(ctx, o.storeID, p.ID); err != nil {
		t.Fatalf("被拒的刪除後商品應還在：%v", err)
	}
	if f.auditRows(t, sid, "PRODUCT_DELETE") == 0 {
		t.Fatal("被拒的刪除要留 FAILED 列")
	}
	if result, _, _, _ := f.firstProductAuditRow(t, sid, "PRODUCT_DELETE"); result != "FAILED" {
		t.Fatalf("被拒的刪除列 = %s", result)
	}
}

func (f *fixture) firstProductAuditRow(t *testing.T, sid int64, action string) (result, capability, resourceID string, after *int64) {
	t.Helper()
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT result, capability, coalesce(resource_id, ''), resource_version_after
		FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND action = $2 ORDER BY id LIMIT 1`, sid, action).Scan(&result, &capability, &resourceID, &after); err != nil {
		t.Fatal(err)
	}
	return result, capability, resourceID, after
}

func TestOwnerDraftStockAndDeleteLeaveNoAuditRows(t *testing.T) {
	f := build(t, true)
	ctx := context.Background()
	o := f.newOperator(t, "prod-owner", productCaps...)
	p := f.activeProduct(t, o, "南瓜")
	before := f.totalAuditRows(t)
	if _, err := f.catalog.SetProductStatus(ctx, o.storeID, p.ID, p.Version, catalog.StatusDraft, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.catalog.AdjustStock(ctx, o.storeID, uuid.NewV7().String(), p.Skus[0].ID, 1, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.catalog.SetStock(ctx, o.storeID, uuid.NewV7().String(), p.Skus[0].ID, 0, p.Skus[0].StockQty+1, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.catalog.DeleteProduct(ctx, o.storeID, p.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	if after := f.totalAuditRows(t); after != before {
		t.Fatalf("店主的寫入留下 %d 列稽核", after-before)
	}
}

func (f *fixture) totalAuditRows(t *testing.T) int {
	t.Helper()
	var n int
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT count(*) FROM delegation.admin_operation_audit_logs`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func isCapabilityDenied(err error) bool {
	d, ok := DelegationDenialOf(err)
	return ok && d.Denial == DenialCapabilityDenied
}
