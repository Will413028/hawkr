//go:build integration

package catalog

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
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
	if got := f.content.changed(); len(got) != 0 {
		t.Fatalf("被擋的上架排了內容事件：%v", got)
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

func TestActivationAndContentEditsPublishContentChanged(t *testing.T) {
	f := newProductFixture(t)
	storeID, acct := f.store()
	up := media.Uploader{ID: acct}
	draft := f.create(storeID, acct, f.input("草稿"))
	if _, err := updateP(f.m, f.ct, storeID, up, draft.ID, f.input("草稿改標題與圖")); err != nil {
		t.Fatal(err)
	}
	if got := f.content.changed(); len(got) != 0 {
		t.Fatalf("草稿編輯排了內容事件：%v", got)
	}

	f.activate(storeID, draft.ID)
	if got := f.content.changed(); !slices.Equal(got, []uuid.UUID{draft.ID}) {
		t.Fatalf("上架後內容事件 = %v，預期只有 %s", got, draft.ID)
	}

	cur := f.mustProduct(storeID, draft.ID)
	if _, err := updateP(f.m, f.ct, storeID, up, draft.ID, keepImages(cur, cur.Title, f)); err != nil {
		t.Fatal(err)
	}
	if got := f.content.changed(); len(got) != 1 {
		t.Fatalf("標題與圖都沒改的編輯排了內容事件：%v", got)
	}

	cur = f.mustProduct(storeID, draft.ID)
	priced := keepImages(cur, cur.Title, f)
	priced.Skus[0].Price++
	priced.Skus[0].StockQty++
	priced.Hashtags = []string{"changed"}
	if _, err := updateP(f.m, f.ct, storeID, up, draft.ID, priced); err != nil {
		t.Fatal(err)
	}
	if got := f.content.changed(); len(got) != 1 {
		t.Fatalf("只改價格、庫存與標籤的編輯排了內容事件：%v", got)
	}

	if _, err := updateP(f.m, f.ct, storeID, up, draft.ID, keepImages(cur, "改了標題", f)); err != nil {
		t.Fatal(err)
	}
	if got := f.content.changed(); len(got) != 2 || got[1] != draft.ID {
		t.Fatalf("改標題後內容事件 = %v，預期多一筆", got)
	}

	cur = f.mustProduct(storeID, draft.ID)
	if _, err := updateP(f.m, f.ct, storeID, up, draft.ID, func() ProductInput {
		in := f.input(cur.Title)
		in.CategoryID = cur.CategoryID
		return in
	}()); err != nil {
		t.Fatal(err)
	}
	if got := f.content.changed(); len(got) != 3 || got[2] != draft.ID {
		t.Fatalf("改圖後內容事件 = %v，預期多一筆", got)
	}

	if err := setStatusP(f.m, f.ct, storeID, draft.ID, StatusArchived); err != nil {
		t.Fatal(err)
	}
	cur = f.mustProduct(storeID, draft.ID)
	if _, err := updateP(f.m, f.ct, storeID, up, draft.ID, keepImages(cur, "封存後改標題", f)); err != nil {
		t.Fatal(err)
	}
	if got := f.content.changed(); len(got) != 4 {
		t.Fatalf("封存商品改標題後內容事件 = %v，預期多一筆", got)
	}
}

type contentLog struct {
	mu       sync.Mutex
	products []uuid.UUID
}

func (r *contentLog) contentChanged(ctx context.Context, e ProductContentChanged) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("catalog test: content event published outside the write transaction")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.products = append(r.products, e.ProductID)
	return nil
}

func (r *contentLog) changed() []uuid.UUID {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]uuid.UUID(nil), r.products...)
}

func TestContentWritesFailWithoutTheNamedSubscriber(t *testing.T) {
	f := newProductFixture(t)
	storeID, acct := f.store()
	draft := f.create(storeID, acct, f.input("沒有訂閱"))
	deps := f.deps(f.d, f.media)
	deps.Events = events.NewBus()
	m := newModule(deps)
	if _, err := m.SetProductStatus(f.ct, storeID, draft.ID, draft.Version, StatusActive, nil); !errors.Is(err, events.ErrNoSubscriber) {
		t.Fatalf("沒有訂閱時上架 err = %v，預期 ErrNoSubscriber", err)
	}
	after := f.mustProduct(storeID, draft.ID)
	if after.Status != StatusDraft || after.Version != draft.Version {
		t.Fatalf("失敗的上架改了商品：status=%s version=%d", after.Status, after.Version)
	}
}

func TestClosingAReviewWithoutAReadableSnapshotTreatsTheProductAsChanged(t *testing.T) {
	f := newProductFixture(t)
	storeID, acct := f.store()
	p := f.create(storeID, acct, f.input("結案比較"))
	closed := func(ref *seller.EvidenceSnapshotRef, status seller.MatchReviewStatus) int {
		before := len(f.content.changed())
		if err := f.d.InTx(f.ct, func(ctx context.Context) error {
			return f.m.OnMatchReviewClosed(ctx, seller.MatchReviewClosed{
				ReviewID: uuid.NewV7(), StoreID: storeID, Content: seller.ContentRef{Kind: seller.ContentProduct, ID: p.ID}, EvidenceRef: ref, Status: status,
			})
		}); err != nil {
			t.Fatal(err)
		}
		return len(f.content.changed()) - before
	}
	missing := &seller.EvidenceSnapshotRef{OwnerKind: seller.EvidenceOwnerCatalog, SnapshotID: uuid.NewV7()}
	if got := closed(missing, seller.MatchReviewVoided); got != 0 {
		t.Fatalf("草稿結案發了 %d 個內容變更事件", got)
	}
	if _, err := f.m.SetProductStatus(f.ct, storeID, p.ID, p.Version, StatusActive, nil); err != nil {
		t.Fatal(err)
	}
	for name, ref := range map[string]*seller.EvidenceSnapshotRef{"沒有快照參照": nil, "快照列不存在": missing} {
		if got := closed(ref, seller.MatchReviewVoided); got != 1 {
			t.Fatalf("%s：發了 %d 個內容變更事件，預期 1", name, got)
		}
	}
	if got := closed(missing, seller.MatchReviewConfirmed); got != 0 {
		t.Fatalf("確認違規的結案發了 %d 個內容變更事件", got)
	}
}
