package rfq

import (
	"testing"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
)

func TestRequestChanged(t *testing.T) {
	shipTo := uuid.NewV7()
	published := revisionRow()
	published.ShipToID = &shipTo
	approval := approvalRow()
	current := func(f func(*store.ProcurementRequestRevision)) *store.ProcurementRequestRevision {
		r := published
		r.ID = uuid.NewV7()
		f(&r)
		return &r
	}
	for name, c := range map[string]struct {
		current *store.ProcurementRequestRevision
		want    bool
	}{
		"沒有現行修訂":    {nil, true},
		"內容相同的新修訂":  {current(func(*store.ProcurementRequestRevision) {}), false},
		"只改預算":      {current(func(r *store.ProcurementRequestRevision) { r.BudgetPerUnit = ptr(int64(1)) }), false},
		"缺單位":       {current(func(r *store.ProcurementRequestRevision) { r.Unit = nil }), true},
		"換收件地址列":    {current(func(r *store.ProcurementRequestRevision) { r.ShipToID = ptr(uuid.NewV7()) }), true},
		"收件地址清空":    {current(func(r *store.ProcurementRequestRevision) { r.ShipToID = nil }), true},
		"改數量":       {current(func(r *store.ProcurementRequestRevision) { r.Quantity = ptr(int32(9)) }), true},
		"分類名稱被清掉":   {current(func(r *store.ProcurementRequestRevision) { r.ItemResolutionLabel = nil }), true},
		"重選回相同分類名稱": {current(func(r *store.ProcurementRequestRevision) { r.ItemResolutionLabel = ptr("小白菜") }), false},
	} {
		got, err := RequestChanged(approval, published, c.current)
		if err != nil || got != c.want {
			t.Errorf("%s：%v、%v，要 %v", name, got, err, c.want)
		}
	}
}
