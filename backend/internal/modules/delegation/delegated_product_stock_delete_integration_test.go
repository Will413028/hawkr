//go:build integration

package delegation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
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

func (f *fixture) productAuditRow(t *testing.T, sid uuid.UUID, action string) (result, capability, resourceID string, after *int64) {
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

func (f *fixture) requireStockFields(t *testing.T, sid uuid.UUID, action string, sku uuid.UUID, before, after int32) {
	t.Helper()
	var raw []byte
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT changed_fields FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND action = $2`, sid, action).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf(`[{"field":"sku_id","label":"規格","before":%q,"after":%q},{"field":"stock_quantity","label":"庫存","before":"%d","after":"%d"}]`, sku, sku, before, after)
	var got, exp any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("%s 的 changed_fields = %q：%v", action, raw, err)
	}
	if err := json.Unmarshal([]byte(want), &exp); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, exp) {
		t.Fatalf("%s 的 changed_fields = %s，預期 %s", action, raw, want)
	}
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
		return f.catalog.AdjustStock(ctx, st.StoreID, sku, 5, actor)
	}); err != nil {
		t.Fatal(err)
	}
	cur, err := f.catalog.Product(ctx, o.storeID, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	afterAdjust := cur.Skus[0].StockQty
	if _, err := f.delegatedDo(f.caller(t, o, methodProductStockSet), f.op("盤點"), p.ID, func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) error {
		return f.catalog.SetStock(ctx, st.StoreID, sku, 2, cur.Skus[0].StockQty, actor)
	}); err != nil {
		t.Fatal(err)
	}
	f.requireStockFields(t, sid, "PRODUCT_STOCK_ADJUST", sku, afterAdjust-5, afterAdjust)
	f.requireStockFields(t, sid, "PRODUCT_STOCK_SET", sku, afterAdjust, 2)
	if _, err := f.delegatedDo(f.caller(t, o, methodProductDelete), f.op("刪除"), p.ID, func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) error {
		return f.catalog.DeleteProduct(ctx, st.StoreID, p.ID, cur.Version, actor)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.catalog.Product(ctx, o.storeID, p.ID); !errors.Is(err, catalog.ErrProductNotFound) {
		t.Fatalf("刪除後讀商品 = %v", err)
	}

	for _, w := range []struct{ action, capability string }{
		{"PRODUCT_DRAFT", "PRODUCTS_PUBLISH"},
		{"PRODUCT_STOCK_ADJUST", "PRODUCTS_WRITE"},
		{"PRODUCT_STOCK_SET", "PRODUCTS_WRITE"},
		{"PRODUCT_DELETE", "PRODUCTS_DELETE"},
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

func (f *fixture) firstProductAuditRow(t *testing.T, sid uuid.UUID, action string) (result, capability, resourceID string, after *int64) {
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
	if err := f.catalog.AdjustStock(ctx, o.storeID, p.Skus[0].ID, 1, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.catalog.SetStock(ctx, o.storeID, p.Skus[0].ID, 0, p.Skus[0].StockQty+1, nil); err != nil {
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

func TestReplayAuditRowsCarryTheFirstAttemptsResourceAndBatchItems(t *testing.T) {
	f := build(t, true)
	ctx := context.Background()
	o := f.newOperator(t, "replay-copy", productCaps...)
	sid := o.session.Session.ID
	a, b := f.activeProduct(t, o, "甲"), f.activeProduct(t, o, "乙")

	adjustCall := f.caller(t, o, methodProductStockAdjust)
	adjustOp := f.op("補貨")
	adjustWrite := DelegatedWrite{RequestID: adjustOp, PayloadHash: DelegatedPayloadHash(AuditProductStockAdjust, a.Skus[0].ID, 3)}
	if _, err := f.m.DelegatedWrite(ctx, adjustCall, adjustWrite, func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) error {
		return f.catalog.AdjustStock(ctx, st.StoreID, a.Skus[0].ID, 3, actor)
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.m.RecordDelegatedReplay(ctx, adjustCall, adjustWrite); err != nil {
		t.Fatal(err)
	}
	var rows int
	var resourceID, name string
	var after *int64
	if err := f.db.Pool().QueryRow(ctx, `SELECT count(*), min(resource_id), min(resource_name), min(resource_version_after) FROM delegation.admin_operation_audit_logs
		WHERE session_id = $1 AND request_id = $2 AND result IN ('SUCCEEDED', 'REPLAYED') AND resource_id = $3`, sid, adjustOp.String(), a.ID.String()).Scan(&rows, &resourceID, &name, &after); err != nil {
		t.Fatal(err)
	}
	var distinct, withFields int
	if err := f.db.Pool().QueryRow(ctx, `SELECT count(DISTINCT changed_fields::text), count(changed_fields) FROM delegation.admin_operation_audit_logs
		WHERE session_id = $1 AND request_id = $2 AND result IN ('SUCCEEDED', 'REPLAYED')`, sid, adjustOp.String()).Scan(&distinct, &withFields); err != nil {
		t.Fatal(err)
	}
	if distinct != 1 || withFields != 2 {
		t.Fatalf("庫存重送的 changed_fields：不同內容 %d、有值的列 %d，預期重送列帶第一次的內容（1、2）", distinct, withFields)
	}
	if rows != 2 || name != "甲" || after == nil || f.succeededRowsOfRequest(t, sid, adjustOp.String()) != 1 {
		t.Fatalf("庫存重送的稽核：帶資源 ID 的列 %d、名稱 %q、版本 %v，預期第一次與重送各一列、都指向商品 甲", rows, name, after)
	}

	batchCall := f.caller(t, o, methodProductBatch)
	batchOp := f.op("全部下架")
	items := versioned(a, b)
	if _, err := f.batchUnpublish(batchCall, batchOp, items); err != nil {
		t.Fatal(err)
	}
	batchWrite := DelegatedWrite{RequestID: batchOp, ResourceName: BatchResourceName(2), PayloadHash: DelegatedPayloadHash(AuditProductBatchUnpublish, items)}
	if err := f.m.RecordDelegatedReplay(ctx, batchCall, batchWrite); err != nil {
		t.Fatal(err)
	}
	counts, err := f.db.Pool().Query(ctx, `SELECT l.id, (SELECT count(*) FROM delegation.admin_operation_audit_log_items i WHERE i.audit_log_id = l.id)
		FROM delegation.admin_operation_audit_logs l WHERE l.session_id = $1 AND l.request_id = $2 AND l.result IN ('SUCCEEDED', 'REPLAYED')`, sid, batchOp.String())
	if err != nil {
		t.Fatal(err)
	}
	defer counts.Close()
	n := 0
	for counts.Next() {
		var id uuid.UUID
		var items int
		if err := counts.Scan(&id, &items); err != nil {
			t.Fatal(err)
		}
		if items != 2 {
			t.Fatalf("批次稽核列 %s 的品項 %d，預期 2", id, items)
		}
		n++
	}
	if n != 2 || f.succeededRowsOfRequest(t, sid, batchOp.String()) != 1 {
		t.Fatalf("批次的第一次與重送共 %d 列、其中 SUCCEEDED %d 列，預期 2 列、1 列", n, f.succeededRowsOfRequest(t, sid, batchOp.String()))
	}
}

func TestDelegatedReplayOfAnOwnersFirstRequestStillLeavesOneAuditRowWithTheResource(t *testing.T) {
	f := build(t, true)
	ctx := context.Background()
	o := f.newOperator(t, "owner-first", productCaps...)
	sid := o.session.Session.ID
	a := f.activeProduct(t, o, "丙")

	call := f.caller(t, o, methodProductStockAdjust)
	op := f.op("店主先送")
	if err := f.catalog.AdjustStock(ctx, o.session.Session.Target.StoreID, a.Skus[0].ID, 2, nil); err != nil {
		t.Fatal(err)
	}
	write := DelegatedWrite{RequestID: op, ResourceID: a.ID.String(), ResourceName: "丙", PayloadHash: DelegatedPayloadHash(AuditProductStockAdjust, a.Skus[0].ID, 2)}
	if err := f.m.RecordDelegatedReplay(ctx, call, write); err != nil {
		t.Fatalf("店主先送、代行重送：%v，預期仍記一列稽核", err)
	}
	var rows int
	var resourceID, name string
	if err := f.db.Pool().QueryRow(ctx, `SELECT count(*), min(resource_id), min(resource_name) FROM delegation.admin_operation_audit_logs
		WHERE session_id = $1 AND request_id = $2 AND result = 'REPLAYED'`, sid, op.String()).Scan(&rows, &resourceID, &name); err != nil {
		t.Fatal(err)
	}
	if rows != 1 || resourceID != a.ID.String() || name != "丙" {
		t.Fatalf("稽核列 %d、資源 %q、名稱 %q，預期一列指向商品 丙", rows, resourceID, name)
	}
	if n := f.succeededRowsOfRequest(t, sid, op.String()); n != 0 {
		t.Fatalf("重送留下 %d 列 SUCCEEDED，預期 0", n)
	}
}

func TestReplayWithoutAnyFirstSucceededRowLeavesOneReplayRowAndNoFailedRow(t *testing.T) {
	f := build(t, true)
	ctx := context.Background()
	o := f.newOperator(t, "replay-error", productCaps...)
	sid := o.session.Session.ID
	a := f.activeProduct(t, o, "丁")

	call := f.caller(t, o, methodProductStockAdjust)
	op := f.op("先失敗")
	write := DelegatedWrite{RequestID: op, ResourceID: a.ID.String(), ResourceName: "丁", PayloadHash: DelegatedPayloadHash(AuditProductStockAdjust, a.Skus[0].ID, 2)}
	f.m.RecordDelegatedFailure(ctx, call, write, apperr.NotFound("商品不存在"))
	if err := f.m.RecordDelegatedReplay(ctx, call, write); err != nil {
		t.Fatalf("先失敗後重送：%v，預期仍留一列重送稽核", err)
	}
	if f.resultRows(t, sid, "FAILED") != 1 || f.resultRows(t, sid, "REPLAYED") != 1 || f.succeededRowsOfRequest(t, sid, op.String()) != 0 {
		t.Fatalf("FAILED %d、REPLAYED %d、這個 request_id 的 SUCCEEDED %d，預期 1、1、0", f.resultRows(t, sid, "FAILED"), f.resultRows(t, sid, "REPLAYED"), f.succeededRowsOfRequest(t, sid, op.String()))
	}
}

func TestDelegatedReplayStillWritesItsRowWhenTheRequestContextIsCancelled(t *testing.T) {
	f := build(t, true)
	ctx := context.Background()
	o := f.newOperator(t, "replay-cancelled", productCaps...)
	sid := o.session.Session.ID
	a := f.activeProduct(t, o, "戊")

	call := f.caller(t, o, methodProductStockAdjust)
	op := f.op("取消後重送")
	write := DelegatedWrite{RequestID: op, ResourceID: a.ID.String(), ResourceName: "戊", PayloadHash: DelegatedPayloadHash(AuditProductStockAdjust, a.Skus[0].ID, 2)}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := f.m.RecordDelegatedReplay(cancelled, call, write); err != nil {
		t.Fatalf("請求 context 已取消：%v，預期重送稽核仍寫入", err)
	}
	var rows int
	if err := f.db.Pool().QueryRow(ctx, `SELECT count(*) FROM delegation.admin_operation_audit_logs
		WHERE session_id = $1 AND request_id = $2 AND result = 'REPLAYED'`, sid, op.String()).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("REPLAYED 列 %d，預期 1", rows)
	}
}
