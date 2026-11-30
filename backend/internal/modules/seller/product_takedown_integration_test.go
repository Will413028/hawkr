//go:build integration

package seller_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
)

func TestMeasureContentsHoldsOnlyTargets(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.open(t)
	product := TakedownContent{ContentRef: ContentRef{Kind: ContentProduct, ID: uuid.NewV7()}}
	post := targetsOf([]ContentRef{{Kind: ContentPost, ID: uuid.NewV7()}})[0]
	m := f.takedownTargets(t, s.StoreID, []TakedownContent{product, post})

	rows, err := f.db.Pool().Query(ctx, `SELECT column_name FROM information_schema.columns WHERE table_schema = 'seller' AND table_name = 'measure_contents' ORDER BY column_name`)
	must(t, err)
	defer rows.Close()
	var columns []string
	for rows.Next() {
		var name string
		must(t, rows.Scan(&name))
		columns = append(columns, name)
	}
	must(t, rows.Err())
	want := []string{"case_snapshot_id", "content_id", "content_kind", "measure_id", "measure_status"}
	if !slices.Equal(columns, want) {
		t.Fatalf("measure_contents 只留對象、狀態與案件快照參照：%v，預期 %v", columns, want)
	}
	got := f.measureOf(t, m.ID).Contents
	if len(got) != 2 {
		t.Fatalf("讀回的對象 %+v", got)
	}
	for _, c := range got {
		if c.CaseSnapshotID != nil {
			t.Errorf("沒有帶案件快照參照的對象不該有參照：%+v", c)
		}
	}
}

func TestCreateMeasureRejectsACaseSnapshotOnAProductAndAProductTargetTwice(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.open(t)
	id, caseID := uuid.NewV7(), uuid.NewV7()
	withCase := []TakedownContent{{ContentRef: ContentRef{Kind: ContentProduct, ID: id}, CaseSnapshotID: &caseID}}
	if _, err := f.module.CreateMeasure(ctx, f.takedownWith(s.StoreID, withCase)); err == nil {
		t.Fatal("商品帶案件快照參照必須被拒絕")
	}
	f.takedownTargets(t, s.StoreID, []TakedownContent{{ContentRef: ContentRef{Kind: ContentProduct, ID: id}}})
	if _, err := f.module.CreateMeasure(ctx, f.takedownWith(s.StoreID, []TakedownContent{{ContentRef: ContentRef{Kind: ContentProduct, ID: id}}})); err == nil {
		t.Fatal("同一件商品已有生效中的下架措施，不能再建一個")
	}
}

func TestMeasureContentsCaseSnapshotCheckBlocksProducts(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.open(t)
	product := TakedownContent{ContentRef: ContentRef{Kind: ContentProduct, ID: uuid.NewV7()}}
	post := targetsOf([]ContentRef{{Kind: ContentPost, ID: uuid.NewV7()}})[0]
	m := f.takedownTargets(t, s.StoreID, []TakedownContent{product, post})
	_, err := f.db.Pool().Exec(ctx, `UPDATE seller.measure_contents SET case_snapshot_id = $2 WHERE measure_id = $1 AND content_kind = 'PRODUCT'`, m.ID, uuid.NewV7())
	if err == nil || !strings.Contains(err.Error(), "measure_contents_case_snapshot_check") {
		t.Fatalf("商品列帶案件快照參照必須被 measure_contents_case_snapshot_check 擋下：%v", err)
	}
}
