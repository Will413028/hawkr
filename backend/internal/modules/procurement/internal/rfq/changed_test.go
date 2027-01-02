package rfq

import (
	"testing"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestRequestChanged(t *testing.T) {
	published := revisionRow()
	approval := approvalRow()
	current := func(f func(*store.ProcurementRequestRevision)) *store.ProcurementRequestRevision {
		r := published
		r.ID = ids.New[ids.RequestRevisionID](uuid.NewV7)
		f(&r)
		return &r
	}
	for name, c := range map[string]struct {
		current *store.ProcurementRequestRevision
		want    bool
	}{
		"沒有現行修訂":   {nil, true},
		"內容相同的新修訂": {current(func(*store.ProcurementRequestRevision) {}), false},
		"只改預算":     {current(func(r *store.ProcurementRequestRevision) { r.BudgetPerUnit = ptr(int64(1)) }), false},
		"改規格":      {current(func(r *store.ProcurementRequestRevision) { r.Spec = ptr("黑色") }), true},
		"缺單位":      {current(func(r *store.ProcurementRequestRevision) { r.Unit = nil }), true},
		"換行政區":     {current(func(r *store.ProcurementRequestRevision) { r.Locality = ptr("63000030") }), true},
		"送達地點清空": {current(func(r *store.ProcurementRequestRevision) {
			r.RegionCode, r.AdministrativeArea, r.Locality = nil, nil, nil
		}), true},
		"改數量":       {current(func(r *store.ProcurementRequestRevision) { r.Quantity = ptr(int32(9)) }), true},
		"分類名稱被清掉":   {current(func(r *store.ProcurementRequestRevision) { r.ItemResolutionLabel = nil }), true},
		"重選回相同分類名稱": {current(func(r *store.ProcurementRequestRevision) { r.ItemResolutionLabel = ptr("帆布袋") }), false},
	} {
		got, err := RequestChanged(approval, published, c.current)
		if err != nil || got != c.want {
			t.Errorf("%s：%v、%v，要 %v", name, got, err, c.want)
		}
	}
}
