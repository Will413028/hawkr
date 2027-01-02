//go:build integration

package catalog

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *productFixture) reportTarget(productID ids.ProductID) ReportEvidenceInput {
	return ReportEvidenceInput{ProductID: productID, AccountID: idfixture.Account(9001), CapturedAt: f.clock()}
}

func (f *productFixture) freezeReport(productID ids.ProductID, caseID ids.CaseID) (EvidenceSnapshot, error) {
	var snapshot EvidenceSnapshot
	err := f.d.InTx(f.ct, func(ctx context.Context) error {
		target, err := f.m.LockReportEvidenceTarget(ctx, f.reportTarget(productID))
		if err != nil {
			return err
		}
		snapshot, err = f.m.FreezeReportEvidence(ctx, target, caseID)
		return err
	})
	return snapshot, err
}

func (f *productFixture) secureCopies() int {
	n := 0
	for _, call := range f.media.Calls() {
		if strings.HasPrefix(call, "copy-to-secure ") {
			n++
		}
	}
	return n
}

func TestReportEvidenceStaysAsCapturedAfterTheSellerEditsTheProduct(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p := f.active(storeID, acct, f.input("檢舉當下的標題"))
	original := p.Gallery[0].AssetID
	caseID := ids.New[ids.CaseID](uuid.New)
	frozen, err := f.freezeReport(p.ID, caseID)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := updateP(f.m, f.ct, storeID, media.Uploader{AccountID: acct}, p.ID, f.input("事後改掉的標題")); err != nil {
		t.Fatal(err)
	}
	if !f.media.IsDeleted(original) {
		t.Fatal("the edit should have retired the original image")
	}

	got, err := f.m.GetEvidenceSnapshot(f.ct, frozen.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ProductID != p.ID || got.StoreID != storeID || !reflect.DeepEqual(got.Content, frozen.Content) {
		t.Fatalf("the snapshot changed with the product: got %+v want %+v", got, frozen)
	}
	if got.Content.Title != "檢舉當下的標題" || len(got.Content.Gallery) != 1 {
		t.Fatalf("snapshot content = %+v", got.Content)
	}
	image := got.Content.Gallery[0]
	if image.OriginalAssetID != original || image.SecureAssetID == original || image.SecureAssetID.IsZero() || f.media.IsDeleted(image.SecureAssetID) {
		t.Fatalf("the snapshot must keep its own secure copy of the image: %+v (original %s)", image, original)
	}
	if n := f.count(`SELECT count(*) FROM preservation.holds WHERE owner_module = 'catalog' AND subject_id = $1 AND holder_kind = 'REPORT_CASE' AND holder_id = $2`, frozen.ID.String(), caseID); n != 1 {
		t.Fatalf("report case holds = %d, want 1", n)
	}
	if _, err := f.m.RunEvidenceCleanup(f.ct); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.GetEvidenceSnapshot(f.ct, frozen.ID); err != nil {
		t.Fatalf("a held snapshot survives the cleanup: %v", err)
	}
}

func TestReportEvidenceResendOfOneCaptureKeepsOneSnapshot(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p := f.active(storeID, acct, f.input("重送"))
	caseID := ids.New[ids.CaseID](uuid.New)
	first, err := f.freezeReport(p.ID, caseID)
	if err != nil {
		t.Fatal(err)
	}
	copies := f.secureCopies()
	again, err := f.freezeReport(p.ID, caseID)
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != first.ID {
		t.Fatalf("the resend froze a second snapshot: %s and %s", first.ID, again.ID)
	}
	if n := f.count(`SELECT count(*) FROM catalog.evidence_snapshots WHERE product_id = $1`, p.ID); n != 1 {
		t.Fatalf("snapshots = %d, want 1", n)
	}
	if got := f.secureCopies(); got != copies {
		t.Fatalf("the resend copied the images again: %d then %d", copies, got)
	}
}

func TestReportEvidenceKeepsOneSnapshotUntilTheContentChanges(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p := f.active(storeID, acct, f.input("原標題"))
	caseID := ids.New[ids.CaseID](uuid.New)
	first, err := f.freezeReport(p.ID, caseID)
	if err != nil {
		t.Fatal(err)
	}
	copies := f.secureCopies()

	f.must(setStatusP(f.m, f.ct, storeID, p.ID, StatusArchived))
	unchanged, err := f.freezeReport(p.ID, caseID)
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.ID != first.ID || f.secureCopies() != copies {
		t.Fatalf("unchanged content was frozen again: %s then %s, copies %d then %d", first.ID, unchanged.ID, copies, f.secureCopies())
	}

	in := f.input("新標題")
	in.Gallery = []Image{{AssetID: p.Gallery[0].AssetID}}
	if _, err := updateP(f.m, f.ct, storeID, media.Uploader{AccountID: acct}, p.ID, in); err != nil {
		t.Fatal(err)
	}
	changed, err := f.freezeReport(p.ID, caseID)
	if err != nil {
		t.Fatal(err)
	}
	if changed.ID == first.ID || changed.Content.Title != "新標題" {
		t.Fatalf("the new title needs its own snapshot: %+v", changed)
	}
	if n := f.count(`SELECT count(*) FROM catalog.evidence_snapshots WHERE product_id = $1`, p.ID); n != 2 {
		t.Fatalf("snapshots = %d, want 2", n)
	}
}

func TestReportEvidenceCoversAProductTheSellerDeleted(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	in := f.input("刪除前的標題")
	in.Axes = colorSize()
	in.Skus = []SkuInput{{Currency: "TWD", Option1: "紅", Option2: "S", Price: 100}, {Currency: "TWD", Option1: "藍", Option2: "M", Price: 200}}
	p := f.active(storeID, acct, in)
	before, err := f.freezeReport(p.ID, ids.New[ids.CaseID](uuid.New))
	if err != nil {
		t.Fatal(err)
	}
	f.advance(time.Minute)
	f.must(f.m.DeleteProduct(f.ct, storeID, p.ID, f.mustProduct(storeID, p.ID).Version, nil))

	after, err := f.freezeReport(p.ID, ids.New[ids.CaseID](uuid.New))
	if err != nil {
		t.Fatal(err)
	}
	withoutCopies := func(c EvidenceSnapshotContent) EvidenceSnapshotContent {
		c.Gallery = slices.Clone(c.Gallery)
		for i := range c.Gallery {
			c.Gallery[i].SecureAssetID = ids.AssetID{}
		}
		return c
	}
	if len(after.Content.Skus) != 2 || !reflect.DeepEqual(withoutCopies(after.Content), withoutCopies(before.Content)) {
		t.Fatalf("the snapshot of a deleted product differs from before the deletion: got %+v want %+v", after.Content, before.Content)
	}

	err = f.d.InTx(f.ct, func(ctx context.Context) error {
		return f.m.CaptureOrderEvidence(ctx, contentaction.OrderCapture{AuthorityOrderID: ids.New[ids.AuthorityOrderID](uuid.New), ProductIDs: []ids.ProductID{p.ID}, StoreID: &storeID, AccountID: acct, HoldUntil: f.clock().Add(time.Hour)})
	})
	var takedown *TakedownContentError
	if !errors.As(err, &takedown) {
		t.Fatalf("an authority order still looks at live products only: %v", err)
	}
}

func TestReportEvidenceOfAPurgedRetiredStoreProductHasNoImages(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p := f.active(storeID, acct, f.input("退場店家"))
	if _, err := f.m.PurgeRetiredStore(f.ct, storeID); err != nil {
		t.Fatal(err)
	}
	if !f.media.IsDeleted(p.Gallery[0].AssetID) {
		t.Fatal("the purge should have retired the image")
	}
	_, err := f.freezeReport(p.ID, ids.New[ids.CaseID](uuid.New))
	var image *EvidenceImageUnavailableError
	if !errors.As(err, &image) || image.ContentID != p.ID.UUID() {
		t.Fatalf("err = %v, want the evidence image to be unavailable", err)
	}
}

func TestReportEvidenceCoversProductsThatWereOncePublic(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	for _, c := range []struct {
		name string
		hide func(storeID ids.StoreID, p Product)
	}{
		{"archived", func(storeID ids.StoreID, p Product) { f.must(setStatusP(f.m, f.ct, storeID, p.ID, StatusArchived)) }},
		{"back to draft", func(storeID ids.StoreID, p Product) { f.must(setStatusP(f.m, f.ct, storeID, p.ID, StatusDraft)) }},
		{"taken down by the platform", func(_ ids.StoreID, p Product) {
			f.exec(`INSERT INTO catalog.content_takedowns (measure_id, product_id) VALUES ($1, $2)`, uuid.New(), p.ID)
		}},
		{"store not exposable", func(storeID ids.StoreID, _ Product) { f.setExposable(storeID, false) }},
	} {
		storeID, acct := f.store()
		p := f.active(storeID, acct, f.input(c.name))
		c.hide(storeID, p)
		snapshot, err := f.freezeReport(p.ID, ids.New[ids.CaseID](uuid.New))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if snapshot.ProductID != p.ID || snapshot.Content.Title != c.name {
			t.Fatalf("%s: snapshot = %+v", c.name, snapshot)
		}
	}
}

func TestReportEvidenceDoesNotFindProductsThatWereNeverPublicOrDoNotExist(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	draft := f.create(storeID, acct, f.input("草稿"))
	shelved := f.create(storeID, acct, f.input("未上架就下架"))
	f.must(setStatusP(f.m, f.ct, storeID, shelved.ID, StatusArchived))
	deleted := f.create(storeID, acct, f.input("未上架就刪除"))
	f.must(f.m.DeleteProduct(f.ct, storeID, deleted.ID, deleted.Version, nil))

	for name, id := range map[string]ids.ProductID{"draft": draft.ID, "archived before publishing": shelved.ID, "deleted before publishing": deleted.ID, "unknown": ids.New[ids.ProductID](uuid.New)} {
		_, err := f.freezeReport(id, ids.New[ids.CaseID](uuid.New))
		if !errors.Is(err, ErrProductNotFound) || apperr.KindOf(err) != apperr.KindNotFound {
			t.Errorf("%s: err = %v (kind %v), want product not found", name, err, apperr.KindOf(err))
		}
	}
	if n := f.count(`SELECT count(*) FROM catalog.evidence_snapshots`); n != 0 {
		t.Fatalf("snapshots = %d, want none", n)
	}
}

func TestReportEvidenceRunsInTheTransactionThatLockedTheProduct(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p := f.active(storeID, acct, f.input("交易"))

	if _, err := f.m.LockReportEvidenceTarget(f.ct, f.reportTarget(p.ID)); err == nil {
		t.Fatal("locking without a transaction must fail")
	}

	var target EvidenceTarget
	if err := f.d.InTx(f.ct, func(ctx context.Context) error {
		var err error
		target, err = f.m.LockReportEvidenceTarget(ctx, f.reportTarget(p.ID))
		if err != nil {
			return err
		}
		if !f.lockedNow(`SELECT id FROM catalog.products WHERE id = $1 FOR UPDATE NOWAIT`, p.ID) {
			t.Error("the product row must stay locked until the caller's transaction ends")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := f.m.FreezeReportEvidence(f.ct, target, ids.New[ids.CaseID](uuid.New)); err == nil {
		t.Fatal("freezing without a transaction must fail")
	}
	if err := f.d.InTx(f.ct, func(ctx context.Context) error {
		_, err := f.m.FreezeReportEvidence(ctx, target, ids.New[ids.CaseID](uuid.New))
		return err
	}); err == nil {
		t.Fatal("freezing in another transaction must fail")
	}
	if n := f.count(`SELECT count(*) FROM catalog.evidence_snapshots`); n != 0 {
		t.Fatalf("snapshots = %d, want none", n)
	}
}
