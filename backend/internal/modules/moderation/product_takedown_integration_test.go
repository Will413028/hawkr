//go:build integration

package moderation

import (
	"context"
	"slices"
	"strings"
	"testing"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func TestMeasureContentsHoldsOnlyTargets(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, s := f.open(t)
	product := TakedownContent{ContentRef: contentkind.ContentRef{Kind: contentkind.Product, ID: uuid.NewV7()}}
	post := targetsOf([]contentkind.ContentRef{{Kind: contentkind.Post, ID: uuid.NewV7()}})[0]
	m := f.takedownTargetsWithCategory(t, s.StoreID, []TakedownContent{product, post}, policy.MisleadingInfo)

	rows, err := f.db.Pool().Query(ctx, `SELECT column_name FROM information_schema.columns WHERE table_schema = 'moderation' AND table_name = 'measure_contents' ORDER BY column_name`)
	must(t, err)
	defer rows.Close()
	var columns []string
	for rows.Next() {
		var name string
		must(t, rows.Scan(&name))
		columns = append(columns, name)
	}
	must(t, rows.Err())
	want := []string{"content_id", "content_kind", "evidence_owner_kind", "evidence_snapshot_id", "images_chosen_at", "measure_id", "measure_status", "violating_asset_ids"}
	if !slices.Equal(columns, want) {
		t.Fatalf("measure_contents 只留對象、狀態與案件快照參照：%v，預期 %v", columns, want)
	}
	got := f.measureOf(t, m.ID).Contents
	if len(got) != 2 {
		t.Fatalf("讀回的對象 %+v", got)
	}
	for _, c := range got {
		if c.EvidenceRef != nil {
			t.Errorf("沒有帶 owner 證據參照的對象不該有參照：%+v", c)
		}
	}
}

func TestProductTakedownStoresCatalogEvidence(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, s := f.open(t)
	productID, snapshotID := uuid.NewV7(), uuid.NewV7()
	m := f.takedownTargetsWithCategory(t, s.StoreID, []TakedownContent{{
		ContentRef:  contentkind.ContentRef{Kind: contentkind.Product, ID: productID},
		EvidenceRef: &contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerCatalog, SnapshotID: snapshotID},
	}}, policy.Counterfeit)
	if len(m.Contents) != 1 || m.Contents[0].EvidenceRef == nil || m.Contents[0].EvidenceRef.OwnerKind != contentkind.EvidenceOwnerCatalog || m.Contents[0].EvidenceRef.SnapshotID != snapshotID {
		t.Fatalf("product takedown response must retain its catalog evidence reference: %+v", m.Contents)
	}
	var ownerKind string
	var gotSnapshotID uuid.UUID
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), `
		SELECT evidence_owner_kind, evidence_snapshot_id
		FROM moderation.measure_contents
		WHERE measure_id = $1 AND content_kind = 'PRODUCT' AND content_id = $2`, m.ID, productID).Scan(&ownerKind, &gotSnapshotID); err != nil {
		t.Fatal(err)
	}
	if ownerKind != string(contentkind.EvidenceOwnerCatalog) || gotSnapshotID != snapshotID {
		t.Fatalf("product takedown evidence = (%s, %s), want (CATALOG, %s)", ownerKind, gotSnapshotID, snapshotID)
	}
}

func TestCreateMeasureRejectsAnOwnerEvidenceReferenceOnAProductAndAProductTargetTwice(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, s := f.open(t)
	id, evidenceID := uuid.NewV7(), uuid.NewV7()
	withEvidence := []TakedownContent{{ContentRef: contentkind.ContentRef{Kind: contentkind.Product, ID: id}, EvidenceRef: &contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: evidenceID}}}
	if _, err := f.module.CreateMeasure(ctx, f.takedownWithCategory(s.StoreID, withEvidence, policy.Counterfeit)); err == nil {
		t.Fatal("商品帶 owner 證據參照必須被拒絕")
	}
	f.takedownTargetsWithCategory(t, s.StoreID, []TakedownContent{{ContentRef: contentkind.ContentRef{Kind: contentkind.Product, ID: id}}}, policy.Counterfeit)
	if _, err := f.module.CreateMeasure(ctx, f.takedownWithCategory(s.StoreID, []TakedownContent{{ContentRef: contentkind.ContentRef{Kind: contentkind.Product, ID: id}}}, policy.Counterfeit)); err == nil {
		t.Fatal("同一件商品已有生效中的下架措施，不能再建一個")
	}
}

func TestMeasureContentsEvidenceReferenceCheckMatchesOwnerMapping(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, s := f.open(t)
	cases := []struct {
		kind       contentkind.Kind
		owner      contentkind.EvidenceOwnerKind
		wrongOwner contentkind.EvidenceOwnerKind
	}{
		{contentkind.Post, contentkind.EvidenceOwnerSocial, contentkind.EvidenceOwnerCatalog},
		{contentkind.Comment, contentkind.EvidenceOwnerSocial, contentkind.EvidenceOwnerIM},
		{contentkind.ForumEntry, contentkind.EvidenceOwnerSocial, contentkind.EvidenceOwnerReview},
		{contentkind.Kind("CHAT_MESSAGE"), contentkind.EvidenceOwnerIM, contentkind.EvidenceOwnerSocial},
		{contentkind.Kind("REVIEW_REPLY"), contentkind.EvidenceOwnerReview, contentkind.EvidenceOwnerIM},
		{contentkind.Product, contentkind.EvidenceOwnerCatalog, contentkind.EvidenceOwnerSocial},
	}
	contents := make([]TakedownContent, len(cases))
	for i, c := range cases {
		contents[i] = TakedownContent{
			ContentRef:  contentkind.ContentRef{Kind: c.kind, ID: uuid.NewV7()},
			EvidenceRef: &contentkind.EvidenceSnapshotRef{OwnerKind: c.owner, SnapshotID: uuid.NewV7()},
		}
	}
	m := f.takedownTargetsWithCategory(t, s.StoreID, contents, policy.MisleadingInfo)
	for _, c := range cases {
		_, err := f.db.Pool().Exec(ctx, `
			UPDATE moderation.measure_contents
			SET evidence_owner_kind = $3, evidence_snapshot_id = $4
			WHERE measure_id = $1 AND content_kind = $2`, m.ID, string(c.kind), string(c.wrongOwner), uuid.NewV7())
		if err == nil || !strings.Contains(err.Error(), "measure_contents_evidence_ref_check") {
			t.Errorf("%s must reject evidence owner %s: %v", c.kind, c.wrongOwner, err)
		}
	}
}
