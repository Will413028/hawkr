//go:build integration

package review_test

import (
	"context"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (f *fixture) holdSubject(t *testing.T, subject preservation.Subject) (release func()) {
	t.Helper()
	ctx := context.Background()
	registry := preservation.New(preservation.Deps{DB: f.db, Now: f.clock})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, subject, holder, preservation.Indefinite())
	}); err != nil {
		t.Fatal(err)
	}
	owner := preservation.OwnerIdentity
	if subject.Kind == preservation.SubjectStore {
		owner = preservation.OwnerSeller
	}
	return func() {
		if err := f.db.InTx(ctx, func(ctx context.Context) error { return registry.Release(ctx, owner, holder) }); err != nil {
			t.Fatal(err)
		}
	}
}

func (f *fixture) assetStateOf(t *testing.T, id ids.AssetID) string {
	t.Helper()
	st, err := media.AssetStateOf(context.Background(), f.db, id)
	if err != nil {
		t.Fatal(err)
	}
	return string(st)
}

func TestHidingAClosedAuthorWithdrawsImagesAndKeepsTheReview(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID := f.exposableStore(t)
	b := f.newBuyer(t)
	tokens, assets := f.stage(t, b, 1)
	it := f.order(b, storeID, 700)
	r := must[review.Review](t)(f.module.Submit(ctx, review.SubmitInput{BuyerID: b.BuyerID, OrderNo: it.orderNo, OrderItemID: it.itemID, Rating: 4, StagedTokens: tokens}))
	f.requestDeletion(t, b)
	if mine := must[review.Page](t)(f.module.ListMyReviews(ctx, b.BuyerID, nil, nil, 50)); len(mine.Reviews) != 0 {
		t.Fatalf("停用後作者自己的列表也要和清除後一樣：%d", len(mine.Reviews))
	}
	for range 2 {
		if err := f.module.HideAuthor(ctx, b.BuyerID); err != nil {
			t.Fatal(err)
		}
	}
	var kept ids.AssetID
	if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT asset_id FROM review.review_images WHERE review_id = $1", r.ID).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if kept == assets[0] || f.assetStateOf(t, assets[0]) != "DELETING" || f.assetStateOf(t, kept) == "DELETING" {
		t.Fatalf("公開圖要標記刪除、改指保留的副本：%s %s", f.assetStateOf(t, assets[0]), f.assetStateOf(t, kept))
	}
	if n := f.reviewsOf(t, b); n != 1 {
		t.Fatalf("隱藏不刪評價：%d", n)
	}
	if err := f.module.PurgeAuthor(ctx, b.BuyerID); err != nil {
		t.Fatal(err)
	}
	if f.reviewsOf(t, b) != 0 || f.assetStateOf(t, kept) != "DELETING" {
		t.Fatalf("清除時刪評價與副本：%d %s", f.reviewsOf(t, b), f.assetStateOf(t, kept))
	}
}

func TestPurgeKeepsReviewsOfHeldPartiesUntilReleased(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	heldStore, freeStore := f.exposableStore(t), f.exposableStore(t)
	b := f.newBuyer(t)
	f.submit(t, b, heldStore, 700, 5, "")
	f.submit(t, b, freeStore, 701, 4, "")
	releaseStore := f.holdSubject(t, preservation.Store(heldStore))
	releaseBuyer := f.holdSubject(t, preservation.Account(b.AccountID))
	f.requestDeletion(t, b)
	purge := func() {
		if err := f.module.PurgeAuthor(ctx, b.BuyerID); err != nil {
			t.Fatal(err)
		}
	}
	purge()
	if n := f.reviewsOf(t, b); n != 2 {
		t.Fatalf("買家帳號被保留時一則都不刪：%d", n)
	}
	releaseBuyer()
	purge()
	purge()
	if n := f.scalar(t, "SELECT count(*) FROM review.reviews WHERE buyer_id = $1 AND store_id = $2", b.BuyerID, heldStore); n != 1 || f.reviewsOf(t, b) != 1 {
		t.Fatalf("只留保留店家的那一則：%d %d", n, f.reviewsOf(t, b))
	}
	releaseStore()
	purge()
	if n := f.reviewsOf(t, b); n != 0 {
		t.Fatalf("解除後補清：%d", n)
	}
}

func TestHideSweepFindsOnlyInactiveAuthorsWithPublicImages(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID := f.exposableStore(t)
	leaving, staying := f.newBuyer(t), f.newBuyer(t)
	for i, b := range []buyer.Profile{leaving, staying} {
		tokens, _ := f.stage(t, b, 1)
		it := f.order(b, storeID, 700+i)
		must[review.Review](t)(f.module.Submit(ctx, review.SubmitInput{BuyerID: b.BuyerID, OrderNo: it.orderNo, OrderItemID: it.itemID, Rating: 4, StagedTokens: tokens}))
	}
	f.requestDeletion(t, leaving)
	sweep := func(want int) {
		t.Helper()
		n, err := f.module.SweepHidden(ctx)
		if err != nil || n != want {
			t.Fatalf("隱藏補跑排了 %d 個 err=%v，預期 %d", n, err, want)
		}
	}
	sweep(1)
	sweep(1)
	if err := f.module.HideAuthor(ctx, leaving.BuyerID); err != nil {
		t.Fatal(err)
	}
	sweep(0)
}

func TestHideSweepStopsAfterAnImageThatIsNoLongerPublic(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID := f.exposableStore(t)
	b := f.newBuyer(t)
	tokens, assets := f.stage(t, b, 1)
	it := f.order(b, storeID, 700)
	must[review.Review](t)(f.module.Submit(ctx, review.SubmitInput{BuyerID: b.BuyerID, OrderNo: it.orderNo, OrderItemID: it.itemID, Rating: 4, StagedTokens: tokens}))
	f.requestDeletion(t, b)
	if err := f.db.InTx(ctx, func(ctx context.Context) error { return f.media.MarkDeleted(ctx, assets) }); err != nil {
		t.Fatal(err)
	}
	if err := f.module.HideAuthor(ctx, b.BuyerID); err != nil {
		t.Fatal(err)
	}
	if n, err := f.module.SweepHidden(ctx); err != nil || n != 0 {
		t.Fatalf("公開檔已經不在的圖不能每輪重排：%d %v", n, err)
	}
}
