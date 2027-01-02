//go:build integration

package catalog

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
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

type switchableMatches struct {
	noMatches
	high *bool
}

func (m switchableMatches) Match(context.Context, contentmatch.Content, ids.MeasureID, ...ids.BankEntryID) (contentmatch.MatchHit, bool, error) {
	return contentmatch.MatchHit{Confidence: contentmatch.MatchConfidenceHigh}, *m.high, nil
}

func (m switchableMatches) MatchesHigh(context.Context, contentmatch.Content) (bool, error) {
	return *m.high, nil
}

func TestHighConfidenceMatchHoldsTheProductFromPublicReads(t *testing.T) {
	f := newProductFixture(t)
	storeID, acct := f.store()
	high := true
	deps := f.deps(f.d, f.media)
	deps.ContentMatch = switchableMatches{high: &high}
	m := newModule(deps)
	draft := f.create(storeID, acct, f.input("重刊商品"))
	if err := setStatusP(m, f.ct, storeID, draft.ID, StatusActive); err != nil {
		t.Fatalf("高信心命中時上架應照常成功：%v", err)
	}
	readable := func() bool {
		t.Helper()
		_, err := m.PublicProduct(f.ct, draft.ID, f.clock())
		if err != nil && !errors.Is(err, ErrProductNotFound) {
			t.Fatal(err)
		}
		return err == nil
	}
	if readable() {
		t.Fatal("高信心命中的商品讀得到")
	}
	hit, err := m.MatchContent(f.ct, contentkind.ContentRef{Kind: contentkind.Product, ID: draft.ID.UUID()}, ids.MeasureID{})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.ReleaseHold(f.ct, contentkind.ContentRef{Kind: contentkind.Product, ID: draft.ID.UUID()}, "another identity"); err != nil {
		t.Fatal(err)
	}
	if readable() {
		t.Fatal("識別值不同的解除放行了扣住的商品")
	}
	if err := m.ReleaseHold(f.ct, contentkind.ContentRef{Kind: contentkind.Product, ID: draft.ID.UUID()}, hit.Identity); err != nil {
		t.Fatal(err)
	}
	if !readable() {
		t.Fatal("識別值相同的解除沒有放行商品")
	}
	cur := f.mustProduct(storeID, draft.ID)
	if _, err := updateP(m, f.ct, storeID, media.Uploader{AccountID: acct}, draft.ID, keepImages(cur, "仍命中的新標題", f)); err != nil {
		t.Fatal(err)
	}
	if readable() {
		t.Fatal("改內容後仍高信心，商品卻讀得到")
	}
	high = false
	cur = f.mustProduct(storeID, draft.ID)
	if _, err := updateP(m, f.ct, storeID, media.Uploader{AccountID: acct}, draft.ID, keepImages(cur, "乾淨的標題", f)); err != nil {
		t.Fatal(err)
	}
	if !readable() {
		t.Fatal("改成沒命中的內容後商品仍讀不到")
	}
}

func TestActivationAndContentEditsPublishContentChanged(t *testing.T) {
	f := newProductFixture(t)
	storeID, acct := f.store()
	up := media.Uploader{AccountID: acct}
	draft := f.create(storeID, acct, f.input("草稿"))
	if _, err := updateP(f.m, f.ct, storeID, up, draft.ID, f.input("草稿改標題與圖")); err != nil {
		t.Fatal(err)
	}
	if got := f.content.changed(); len(got) != 0 {
		t.Fatalf("草稿編輯排了內容事件：%v", got)
	}

	f.activate(storeID, draft.ID)
	if got := f.content.changed(); !slices.Equal(got, []ids.ProductID{draft.ID}) {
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
	products []ids.ProductID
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

func (r *contentLog) changed() []ids.ProductID {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]ids.ProductID(nil), r.products...)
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
	closed := func(ref *contentkind.EvidenceSnapshotRef, allowed bool) int {
		before := len(f.content.changed())
		if err := f.d.InTx(f.ct, func(ctx context.Context) error {
			return f.m.CloseMatchReview(ctx, contentaction.ReviewClosing{
				ReviewID: ids.New[ids.MatchReviewID](uuid.NewV7), StoreID: storeID, Content: contentkind.ContentRef{Kind: contentkind.Product, ID: p.ID.UUID()}, EvidenceRef: ref, ContentAllowed: allowed,
			})
		}); err != nil {
			t.Fatal(err)
		}
		return len(f.content.changed()) - before
	}
	missing := &contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerCatalog, SnapshotID: uuid.NewV7()}
	if got := closed(missing, true); got != 0 {
		t.Fatalf("草稿結案發了 %d 個內容變更事件", got)
	}
	if _, err := f.m.SetProductStatus(f.ct, storeID, p.ID, p.Version, StatusActive, nil); err != nil {
		t.Fatal(err)
	}
	for name, ref := range map[string]*contentkind.EvidenceSnapshotRef{"沒有快照參照": nil, "快照列不存在": missing} {
		if got := closed(ref, true); got != 1 {
			t.Fatalf("%s：發了 %d 個內容變更事件，預期 1", name, got)
		}
	}
	if got := closed(missing, false); got != 0 {
		t.Fatalf("確認違規的結案發了 %d 個內容變更事件", got)
	}
}
