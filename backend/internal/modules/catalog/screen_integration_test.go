//go:build integration

package catalog

import (
	"context"
	"errors"
	"slices"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

func keepImages(p Product, title string, f *productFixture) ProductInput {
	in := f.input(title)
	in.CategoryID = p.CategoryID
	in.Gallery = make([]Image, len(p.Gallery))
	for i, image := range p.Gallery {
		in.Gallery[i] = Image{AssetID: image.AssetID, Alt: image.Alt}
	}
	return in
}

func (f *productFixture) openReview(productID uuid.UUID) {
	f.t.Helper()
	if err := f.d.InTx(f.ct, func(ctx context.Context) error {
		return f.m.OnMatchReviewOpened(ctx, seller.MatchReviewOpened{ReviewID: uuid.NewV7(), Content: seller.ContentRef{Kind: seller.ContentProduct, ID: productID}, Reopened: true})
	}); err != nil {
		f.t.Fatal(err)
	}
}

func TestOpenMatchReviewBlocksActivationWithoutWrites(t *testing.T) {
	f := newProductFixture(t)
	storeID, acct := f.store()
	draft := f.create(storeID, acct, f.input("待審草稿"))
	f.openReview(draft.ID)
	_, err := f.m.SetProductStatus(f.ct, storeID, draft.ID, draft.Version, StatusActive, nil)
	if !errors.Is(err, ErrMatchReviewPending) {
		t.Fatalf("有 OPEN 待審時上架 err = %v，預期 ErrMatchReviewPending", err)
	}
	after := f.mustProduct(storeID, draft.ID)
	if after.Status != StatusDraft || after.Version != draft.Version || after.FirstPublishedAt != nil {
		t.Fatalf("被擋的上架改了商品：status=%s version=%d→%d first=%v", after.Status, draft.Version, after.Version, after.FirstPublishedAt)
	}
	if got := f.jobs.screened(); len(got) != 0 {
		t.Fatalf("被擋的上架排了篩選 job：%v", got)
	}

	live := f.active(storeID, acct, f.input("已上架"))
	before := f.mustProduct(storeID, live.ID)
	f.openReview(live.ID)
	_, err = f.m.SetProductStatus(f.ct, storeID, live.ID, before.Version, StatusActive, nil)
	if !errors.Is(err, ErrMatchReviewPending) {
		t.Fatalf("已上架且有 OPEN 待審時再上架 err = %v，預期 ErrMatchReviewPending", err)
	}
	if again := f.mustProduct(storeID, live.ID); again.Version != before.Version {
		t.Fatalf("被擋的重複上架改了版本 %d→%d", before.Version, again.Version)
	}
	if _, err := f.m.SetProductStatus(f.ct, storeID, live.ID, before.Version, StatusArchived, nil); err != nil {
		t.Fatalf("有 OPEN 待審時下架應照常：%v", err)
	}
}

func TestActivationAndContentEditsEnqueueScreenInTheWrite(t *testing.T) {
	f := newProductFixture(t)
	storeID, acct := f.store()
	up := media.Uploader{ID: acct}
	draft := f.create(storeID, acct, f.input("草稿"))
	if _, err := updateP(f.m, f.ct, storeID, up, draft.ID, f.input("草稿改標題與圖")); err != nil {
		t.Fatal(err)
	}
	if got := f.jobs.screened(); len(got) != 0 {
		t.Fatalf("草稿編輯排了篩選 job：%v", got)
	}

	f.activate(storeID, draft.ID)
	if got := f.jobs.screened(); !slices.Equal(got, []uuid.UUID{draft.ID}) {
		t.Fatalf("上架後篩選 job = %v，預期只有 %s", got, draft.ID)
	}

	cur := f.mustProduct(storeID, draft.ID)
	if _, err := updateP(f.m, f.ct, storeID, up, draft.ID, keepImages(cur, cur.Title, f)); err != nil {
		t.Fatal(err)
	}
	if got := f.jobs.screened(); len(got) != 1 {
		t.Fatalf("標題與圖都沒改的編輯排了篩選 job：%v", got)
	}

	if _, err := updateP(f.m, f.ct, storeID, up, draft.ID, keepImages(cur, "改了標題", f)); err != nil {
		t.Fatal(err)
	}
	if got := f.jobs.screened(); len(got) != 2 || got[1] != draft.ID {
		t.Fatalf("改標題後篩選 job = %v，預期多一筆", got)
	}

	cur = f.mustProduct(storeID, draft.ID)
	if _, err := updateP(f.m, f.ct, storeID, up, draft.ID, func() ProductInput {
		in := f.input(cur.Title)
		in.CategoryID = cur.CategoryID
		return in
	}()); err != nil {
		t.Fatal(err)
	}
	if got := f.jobs.screened(); len(got) != 3 || got[2] != draft.ID {
		t.Fatalf("改圖後篩選 job = %v，預期多一筆", got)
	}

	if err := setStatusP(f.m, f.ct, storeID, draft.ID, StatusArchived); err != nil {
		t.Fatal(err)
	}
	cur = f.mustProduct(storeID, draft.ID)
	if _, err := updateP(f.m, f.ct, storeID, up, draft.ID, keepImages(cur, "封存後改標題", f)); err != nil {
		t.Fatal(err)
	}
	if got := f.jobs.screened(); len(got) != 4 {
		t.Fatalf("封存商品改標題後篩選 job = %v，預期多一筆", got)
	}
}

func (r *recordedJobs) screened() []uuid.UUID {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]uuid.UUID(nil), r.products...)
}
