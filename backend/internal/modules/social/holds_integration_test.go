//go:build integration

package social_test

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

func (f *fixture) holdSubject(t *testing.T, subject preservation.Subject) (release func()) {
	t.Helper()
	ctx := context.Background()
	registry := preservation.New(f.db, f.clock)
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

func (f *fixture) engagedIn(t *testing.T, buyerID, storeID int64) []int64 {
	t.Helper()
	return []int64{
		f.scalar(t, "SELECT count(*) FROM social.comments c JOIN social.posts p ON p.id = c.post_id WHERE c.actor_kind = 'BUYER' AND c.actor_id = $1 AND p.store_id = $2 AND c.body IS NOT NULL", buyerID, storeID),
		f.scalar(t, "SELECT count(*) FROM social.forum_entries WHERE actor_kind = 'BUYER' AND actor_id = $1 AND store_id = $2 AND body IS NOT NULL", buyerID, storeID),
		f.scalar(t, "SELECT count(*) FROM social.post_likes l JOIN social.posts p ON p.id = l.post_id WHERE l.buyer_id = $1 AND p.store_id = $2", buyerID, storeID),
		f.scalar(t, "SELECT count(*) FROM social.post_shares s JOIN social.posts p ON p.id = s.post_id WHERE s.buyer_id = $1 AND p.store_id = $2", buyerID, storeID),
		f.scalar(t, "SELECT count(*) FROM social.comment_likes l JOIN social.comments c ON c.id = l.comment_id JOIN social.posts p ON p.id = c.post_id WHERE l.actor_kind = 'BUYER' AND l.actor_id = $1 AND p.store_id = $2", buyerID, storeID),
	}
}

func TestBuyerPurgeKeepsContentUnderHeldStoresUntilReleased(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	heldStore, _ := f.exposableStore(t)
	freeStore, _ := f.exposableStore(t)
	leaving, staying := f.newBuyer(t), f.newBuyer(t)
	for _, storeID := range []int64{heldStore, freeStore} {
		p := f.publishedPost(t, storeID, "貼文")
		other := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(staying), social.CommentInput{PostID: p.ID, Body: "別人的留言"}))
		mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(leaving), social.CommentInput{PostID: p.ID, Body: "留言"}))
		mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(leaving), social.ForumInput{StoreID: storeID, Body: "討論"}))
		own := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(leaving), social.CommentInput{PostID: p.ID, Body: "自刪留言"}))
		ownEntry := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(leaving), social.ForumInput{StoreID: storeID, Body: "自刪討論"}))
		must(t, f.module.DeleteComment(ctx, f.asBuyer(leaving), own.ID, 0))
		must(t, f.module.DeleteForumEntry(ctx, f.asBuyer(leaving), ownEntry.ID, 0))
		mustV[bool](t)(f.module.LikePost(ctx, leaving.BuyerID, p.ID))
		mustV[bool](t)(f.module.RecordShare(ctx, leaving.BuyerID, p.ID))
		mustV[bool](t)(f.module.LikeComment(ctx, f.asBuyer(leaving), other.ID))
	}
	releaseStore := f.holdSubject(t, preservation.Store(heldStore))
	releaseBuyer := f.holdSubject(t, preservation.Account(leaving.AccountID))
	must(t, f.buyers.CloseForDeletion(ctx, leaving.BuyerID))
	check := func(storeID, want int64) {
		t.Helper()
		for i, n := range f.engagedIn(t, leaving.BuyerID, storeID) {
			rows := want
			if i < 2 {
				rows *= 2
			}
			if n != rows {
				t.Fatalf("店 %d 第 %d 類資料剩 %d，預期 %d", storeID, i, n, rows)
			}
		}
	}
	purge := func() {
		t.Helper()
		must(t, f.module.PurgeBuyerContent(ctx, leaving.BuyerID))
		f.assertStatsMatchTheDataset(t, "清除之後")
	}
	purge()
	check(heldStore, 1)
	check(freeStore, 1)
	releaseBuyer()
	purge()
	purge()
	check(heldStore, 1)
	check(freeStore, 0)
	releaseStore()
	purge()
	check(heldStore, 0)
}

func TestStorePurgeKeepsContentOfHeldBuyers(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	held, free := f.newBuyer(t), f.newBuyer(t)
	kept := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(held), social.ForumInput{StoreID: storeID, Body: "保留中"}))
	gone := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(free), social.ForumInput{StoreID: storeID, Body: "一般"}))
	release := f.holdSubject(t, preservation.Account(held.AccountID))
	f.setExposable(t, storeID, false)
	const live = "SELECT count(*) FROM social.forum_entries WHERE id = $1 AND deleted_at IS NULL"
	must(t, f.module.PurgeStoreContent(ctx, storeID))
	if f.scalar(t, live, kept.ID) != 1 || f.scalar(t, live, gone.ID) != 0 {
		t.Fatalf("只留被保留買家寫的：%d %d", f.scalar(t, live, kept.ID), f.scalar(t, live, gone.ID))
	}
	if page, err := f.module.ListForumEntries(ctx, social.Caller{}, storeID, nil, 10); err == nil && len(page.Entries) != 0 {
		t.Fatalf("留著的內容對外仍然看不到：%+v", page.Entries)
	}
	release()
	must(t, f.module.PurgeStoreContent(ctx, storeID))
	if n := f.scalar(t, live, kept.ID); n != 0 {
		t.Fatalf("解除後補清：%d", n)
	}
}

type engagement struct {
	postID    uuid.UUID
	commentID uuid.UUID
	leaving   int64
}

func (f *fixture) twoBuyersEngaged(t *testing.T) engagement {
	t.Helper()
	ctx := context.Background()
	storeID, _ := f.exposableStore(t)
	leaving, staying := f.newBuyer(t), f.newBuyer(t)
	p := f.publishedPost(t, storeID, "貼文")
	c := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asStore(t, storeID), social.CommentInput{PostID: p.ID, Body: "店家留言"}))
	for _, b := range []int64{leaving.BuyerID, staying.BuyerID} {
		mustV[bool](t)(f.module.LikePost(ctx, b, p.ID))
		mustV[bool](t)(f.module.RecordShare(ctx, b, p.ID))
		mustV[bool](t)(f.module.LikeComment(ctx, social.Caller{BuyerID: b}, c.ID))
	}
	return engagement{postID: p.ID, commentID: c.ID, leaving: leaving.BuyerID}
}

func (f *fixture) counts(t *testing.T, e engagement) [3]int64 {
	t.Helper()
	return [3]int64{
		f.scalar(t, "SELECT like_count FROM social.post_stats WHERE post_id = $1", e.postID),
		f.scalar(t, "SELECT share_count FROM social.post_stats WHERE post_id = $1", e.postID),
		f.scalar(t, "SELECT like_count FROM social.comment_stats WHERE comment_id = $1", e.commentID),
	}
}

func TestRowsOfAnInactiveAuthorNeverChangeTheCounts(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	e := f.twoBuyersEngaged(t)
	must(t, f.buyers.CloseForDeletion(ctx, e.leaving))
	one := [3]int64{1, 1, 1}
	if got := f.counts(t, e); got != one {
		t.Fatalf("停用時扣掉 %v", got)
	}
	f.exec(t, "DELETE FROM social.post_likes WHERE buyer_id = $1", e.leaving)
	f.exec(t, "DELETE FROM social.post_shares WHERE buyer_id = $1", e.leaving)
	f.exec(t, "DELETE FROM social.comment_likes WHERE actor_kind = 'BUYER' AND actor_id = $1", e.leaving)
	if got := f.counts(t, e); got != one {
		t.Fatalf("刪列不重複扣 %v", got)
	}
	f.exec(t, "INSERT INTO social.post_likes (post_id, buyer_id, created_at) VALUES ($1, $2, now())", e.postID, e.leaving)
	f.exec(t, "INSERT INTO social.post_shares (post_id, buyer_id, created_at) VALUES ($1, $2, now())", e.postID, e.leaving)
	f.exec(t, "INSERT INTO social.comment_likes (comment_id, actor_kind, actor_id, created_at) VALUES ($1, 'BUYER', $2, now())", e.commentID, e.leaving)
	if got := f.counts(t, e); got != one {
		t.Fatalf("停用後的寫入不加 %v", got)
	}
}

func TestInactiveEngagementMigrationUncountsExistingRows(t *testing.T) {
	t.Parallel()
	f := setup(t)
	e := f.twoBuyersEngaged(t)
	f.exec(t, "INSERT INTO social.inactive_authors (buyer_id, since) VALUES ($1, now())", e.leaving)
	if got := f.counts(t, e); got != [3]int64{2, 2, 2} {
		t.Fatalf("遷移前的狀態：停用作者仍被計入 %v", got)
	}
	names, err := fs.Glob(social.Migrations(), "*_social_uncount_inactive_engagement.sql")
	if err != nil || len(names) != 1 {
		t.Fatalf("找不到遷移檔：%v %v", names, err)
	}
	src, err := fs.ReadFile(social.Migrations(), names[0])
	if err != nil {
		t.Fatal(err)
	}
	_, updates, ok := strings.Cut(string(src), "\nUPDATE social.post_stats AS s SET like_count")
	if !ok {
		t.Fatal("遷移檔裡沒有扣減的更新")
	}
	for _, q := range strings.Split("UPDATE social.post_stats AS s SET like_count"+updates, ";\n") {
		if q = strings.TrimSpace(q); q != "" {
			f.exec(t, q)
		}
	}
	if got := f.counts(t, e); got != [3]int64{1, 1, 1} {
		t.Fatalf("遷移後 %v", got)
	}
}
