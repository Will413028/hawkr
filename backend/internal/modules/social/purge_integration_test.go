//go:build integration

package social_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/revalidate"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func TestBuyerDeletionOnlyHidesAndErasablePurgesOnce(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	leaving, staying := f.newBuyer(t), f.newBuyer(t)
	p := f.publishedPost(t, storeID, "貼文")
	cl := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(leaving), social.CommentInput{PostID: p.ID, Body: "要離開的人的留言"}))
	cs := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(staying), social.CommentInput{PostID: p.ID, Body: "留下的人的留言"}))
	mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(leaving), social.ForumInput{StoreID: storeID, Body: "要離開的人的討論"}))
	top := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(staying), social.ForumInput{StoreID: storeID, Body: "留下的人的討論"}))
	mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(leaving), social.ForumInput{StoreID: storeID, Body: "回覆", ParentID: &top.ID}))
	mustV[bool](t)(f.module.LikePost(ctx, leaving.BuyerID, p.ID))
	mustV[bool](t)(f.module.RecordShare(ctx, leaving.BuyerID, p.ID))
	mustV[bool](t)(f.module.LikeComment(ctx, f.asBuyer(leaving), cs.ID))
	if got := mustV[social.Post](t)(f.module.PublicPost(ctx, social.Caller{}, p.ID)); got.Stats.Comments != 2 {
		t.Fatalf("清除前 %+v", got.Stats)
	}
	f.jobs.reset()

	must(t, f.buyers.BeginDeletion(ctx, leaving.BuyerID))
	if slices.Contains(f.jobs.kinds(), "social.purge_buyer_content") {
		t.Fatalf("進入刪除中只隱藏，不排清除 job：%v", f.jobs.kinds())
	}
	for _, q := range []string{
		"SELECT count(*) FROM social.post_stats WHERE post_id = $1 AND like_count = 0 AND share_count = 0 AND comment_count = 1",
		"SELECT count(*) FROM social.post_likes WHERE post_id = $1",
		"SELECT count(*) FROM social.post_shares WHERE post_id = $1",
	} {
		if n := f.scalar(t, q, p.ID); n != 1 {
			t.Fatalf("停用後計數要扣掉、資料要留著：%s = %d", q, n)
		}
	}
	page := mustV[social.CommentPage](t)(f.module.ListComments(ctx, social.Caller{}, p.ID, nil, 10))
	if len(page.Comments) != 1 || page.Comments[0].ID != cs.ID {
		t.Fatalf("刪除中的買家的留言讀不到：%+v", page.Comments)
	}
	if n := f.scalar(t, "SELECT count(*) FROM social.comments WHERE deleted_at IS NOT NULL"); n != 0 {
		t.Fatal("訂閱者只改旗標與複本，不軟刪內容（軟刪是清除 job 的事）")
	}

	must(t, f.module.PurgeBuyerContent(ctx, leaving.BuyerID))
	snapshot := func() []int64 {
		return []int64{
			f.scalar(t, "SELECT count(*) FROM social.comments WHERE actor_kind = 'BUYER' AND actor_id = $1 AND deleted_at IS NULL", leaving.BuyerID),
			f.scalar(t, "SELECT count(*) FROM social.forum_entries WHERE actor_kind = 'BUYER' AND actor_id = $1 AND deleted_at IS NULL", leaving.BuyerID),
			f.scalar(t, "SELECT count(*) FROM social.post_likes WHERE buyer_id = $1", leaving.BuyerID),
			f.scalar(t, "SELECT count(*) FROM social.post_shares WHERE buyer_id = $1", leaving.BuyerID),
			f.scalar(t, "SELECT count(*) FROM social.comment_likes WHERE actor_kind = 'BUYER' AND actor_id = $1", leaving.BuyerID),
			f.scalar(t, "SELECT count(*) FROM social.comments WHERE actor_kind = 'BUYER' AND actor_id = $1 AND deleted_at IS NOT NULL", staying.BuyerID),
			f.scalar(t, "SELECT comment_count FROM social.post_stats WHERE post_id = $1", p.ID),
			f.scalar(t, "SELECT like_count + share_count FROM social.post_stats WHERE post_id = $1", p.ID),
			f.scalar(t, "SELECT like_count FROM social.comment_stats WHERE comment_id = $1", cs.ID),
			f.scalar(t, "SELECT reply_count FROM social.forum_entry_stats WHERE forum_entry_id = $1", top.ID),
		}
	}
	want := []int64{0, 0, 0, 0, 0, 0, 1, 0, 0, 0}
	if got := snapshot(); !slices.Equal(got, want) {
		t.Fatalf("清除之後 %v，預期 %v", got, want)
	}
	if len(f.jobs.revalidations()) == 0 {
		t.Fatal("受影響的貼文要排快取失效")
	}
	f.assertStatsMatchTheDataset(t, "清除之後")
	_ = cl
	f.jobs.reset()
	must(t, f.buyers.CloseForDeletion(ctx, leaving.BuyerID))
	if n := strings.Count(strings.Join(f.jobs.kinds(), ","), "social.purge_buyer_content"); n != 0 {
		t.Fatalf("關閉不排清除 job：%v", f.jobs.kinds())
	}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		return f.module.OnBuyerErasable(ctx, buyer.BuyerErasable{BuyerID: leaving.BuyerID, AccountID: leaving.AccountID, OccurredAt: f.clock()})
	}))
	if n := strings.Count(strings.Join(f.jobs.kinds(), ","), "social.purge_buyer_content"); n != 1 {
		t.Fatalf("可清除事件排清除 job：%v", f.jobs.kinds())
	}
	must(t, f.module.PurgeBuyerContent(ctx, leaving.BuyerID))
	must(t, f.module.PurgeBuyerContent(ctx, leaving.BuyerID))
	if got := snapshot(); !slices.Equal(got, want) {
		t.Fatalf("重跑之後 %v，預期 %v", got, want)
	}
}

func TestStoreRetirementEnqueuesAnIdempotentPurge(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	otherID, _ := f.exposableStore(t)
	b := f.newBuyer(t)
	p := f.publishedPost(t, storeID, "貼文", "水果")
	keep := f.publishedPost(t, otherID, "別家的貼文", "水果")
	postAsset, keepAsset := f.postAsset(t, p.ID), f.postAsset(t, keep.ID)
	if f.assetState(t, postAsset) != "ACTIVE" {
		t.Fatal("發布後貼文圖是 ACTIVE")
	}
	mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(b), social.ForumInput{StoreID: storeID, Body: "討論"}))
	mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asStore(t, storeID), social.ForumInput{StoreID: storeID, Body: "店家的公告"}))
	c := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(b), social.CommentInput{PostID: keep.ID, Body: "別家貼文的留言"}))
	reply := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asStore(t, otherID), social.CommentInput{PostID: keep.ID, Body: "x", ParentID: &c.ID}))
	_ = reply
	storeComment := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asStore(t, storeID), social.CommentInput{PostID: p.ID, Body: "自己貼文下的"}))
	_ = storeComment
	if got := mustV[[]social.HashtagCount](t)(f.module.SuggestHashtags(ctx, "水", false, 10)); len(got) != 1 || got[0].Posts != 2 {
		t.Fatalf("退場前 %+v", got)
	}
	f.jobs.reset()
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		return f.module.OnStoreRetired(ctx, seller.StoreRetired{StoreID: storeID})
	}))
	if !slices.Equal(f.jobs.kinds(), []string{"social.purge_store_content"}) {
		t.Fatalf("只排清除 job：%v", f.jobs.kinds())
	}
	f.setExposable(t, storeID, false)
	if got := mustV[[]social.HashtagCount](t)(f.module.SuggestHashtags(ctx, "水", false, 10)); len(got) != 1 || got[0].Posts != 1 {
		t.Fatalf("標籤數量在讀取時算，退場的店不算（SD16）：%+v", got)
	}
	if feed := mustV[social.PostPage](t)(f.module.ListFeed(ctx, social.Caller{}, nil, 10)); len(feed.Posts) != 1 || feed.Posts[0].ID != keep.ID {
		t.Fatalf("動態牆：%+v", feed.Posts)
	}
	for range 2 {
		must(t, f.module.PurgeStoreContent(ctx, storeID))
		if n := f.scalar(t, "SELECT count(*) FROM social.posts WHERE store_id = $1 AND (deleted_at IS NULL OR image_asset_id IS NOT NULL)", storeID); n != 0 {
			t.Fatalf("貼文已軟刪、圖片欄位已清：%d", n)
		}
		if n := f.scalar(t, "SELECT count(*) FROM social.forum_entries WHERE store_id = $1 AND deleted_at IS NULL", storeID); n != 0 {
			t.Fatalf("討論區（含買家寫的與店家公告）已清：%d", n)
		}
		if n := f.scalar(t, "SELECT count(*) FROM social.comments WHERE actor_kind = 'STORE' AND actor_id = $1 AND deleted_at IS NULL", storeID); n != 0 {
			t.Fatalf("店家身分的留言已清：%d", n)
		}
		if n := f.scalar(t, "SELECT count(*) FROM social.comments WHERE id = $1 AND deleted_at IS NULL", c.ID); n != 1 {
			t.Fatal("別人的留言不動")
		}
	}
	if got := f.assetState(t, postAsset); got != "DELETING" {
		t.Fatalf("退場店家的貼文圖 state=%s，預期 DELETING", got)
	}
	if got := f.assetState(t, keepAsset); got != "ACTIVE" {
		t.Fatalf("別家的貼文圖 state=%s，預期 ACTIVE", got)
	}
	f.assertStatsMatchTheDataset(t, "店家清除之後")
	if _, err := f.module.PublicPost(ctx, social.Caller{}, p.ID); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("%v", err)
	}
}

func TestBuyerPurgeScrubsBodiesAndKeepsTombstones(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	leaving, staying := f.newBuyer(t), f.newBuyer(t)
	p := f.publishedPost(t, storeID, "貼文")
	top := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(leaving), social.CommentInput{PostID: p.ID, Body: "SECRET頂層留言"}))
	mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asStore(t, storeID), social.CommentInput{PostID: p.ID, ParentID: &top.ID, Body: "店家的回覆"}))
	own := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(leaving), social.CommentInput{PostID: p.ID, Body: "SECRET自己刪掉的留言"}))
	other := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(staying), social.CommentInput{PostID: p.ID, Body: "留下的人的留言"}))
	_ = other
	fstay := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(staying), social.ForumInput{StoreID: storeID, Body: "留下的人的討論"}))
	mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(leaving), social.ForumInput{StoreID: storeID, Body: "SECRET回覆別人的討論", ParentID: &fstay.ID}))
	ftop := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(leaving), social.ForumInput{StoreID: storeID, Body: "SECRET討論"}))
	mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asStore(t, storeID), social.ForumInput{StoreID: storeID, Body: "店家回討論", ParentID: &ftop.ID}))
	fown := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(leaving), social.ForumInput{StoreID: storeID, Body: "SECRET自己刪掉的討論"}))
	must(t, f.module.DeleteComment(ctx, f.asBuyer(leaving), own.ID, 0))
	must(t, f.module.DeleteForumEntry(ctx, f.asBuyer(leaving), fown.ID, 0))
	if n := f.scalar(t, "SELECT count(*) FROM social.comments WHERE id = $1 AND deleted_at IS NOT NULL AND body = 'SECRET自己刪掉的留言'", own.ID); n != 1 {
		t.Fatal("作者自己刪除時內文仍然保留（一般刪除存的東西不變）")
	}

	for _, q := range []string{
		"UPDATE social.comments SET body = NULL WHERE id = $1",
		"UPDATE social.forum_entries SET body = NULL WHERE id = $1",
	} {
		id := top.ID
		if strings.Contains(q, "forum") {
			id = ftop.ID
		}
		if _, err := f.db.Conn(ctx).Exec(ctx, q, id); err == nil || !strings.Contains(err.Error(), "scrubbed_check") {
			t.Fatalf("未刪除的列不能清空內文：%v", err)
		}
	}

	must(t, f.buyers.BeginDeletion(ctx, leaving.BuyerID))
	must(t, f.module.PurgeBuyerContent(ctx, leaving.BuyerID))
	must(t, f.module.PurgeBuyerContent(ctx, leaving.BuyerID))

	rows, err := f.db.Conn(ctx).Query(ctx, `SELECT table_name, column_name FROM information_schema.columns
		WHERE table_schema = 'social' AND data_type IN ('text', 'character varying', 'jsonb', 'json') ORDER BY 1, 2`)
	must(t, err)
	type col struct{ table, column string }
	var cols []col
	for rows.Next() {
		var c col
		must(t, rows.Scan(&c.table, &c.column))
		cols = append(cols, c)
	}
	must(t, rows.Err())
	if len(cols) < 10 {
		t.Fatalf("掃描的欄位太少：%d", len(cols))
	}
	for _, c := range cols {
		if n := f.scalar(t, `SELECT count(*) FROM social.`+c.table+` WHERE `+c.column+`::text LIKE '%SECRET%'`); n != 0 {
			t.Errorf("social.%s.%s 還留著買家寫過的字：%d 列", c.table, c.column, n)
		}
	}
	if n := f.scalar(t, "SELECT count(*) FROM social.comments WHERE actor_kind = 'BUYER' AND actor_id = $1 AND body IS NULL AND deleted_at IS NOT NULL", leaving.BuyerID); n != 2 {
		t.Fatalf("買家的 2 則留言要留下 NULL 內文的墓碑：%d", n)
	}
	if n := f.scalar(t, "SELECT count(*) FROM social.forum_entries WHERE actor_kind = 'BUYER' AND actor_id = $1 AND body IS NULL AND deleted_at IS NOT NULL", leaving.BuyerID); n != 3 {
		t.Fatalf("買家的 3 則討論區留言要留下 NULL 內文的墓碑：%d", n)
	}
	if n := f.scalar(t, "SELECT count(*) FROM social.comments WHERE body IN ('店家的回覆', '留下的人的留言') ") + f.scalar(t, "SELECT count(*) FROM social.forum_entries WHERE body IN ('店家回討論', '留下的人的討論')"); n != 4 {
		t.Fatalf("別人的內容不受影響：%d", n)
	}
	page := mustV[social.CommentPage](t)(f.module.ListComments(ctx, social.Caller{}, p.ID, nil, 10))
	var placeholder *social.Comment
	for i, c := range page.Comments {
		if c.ID == top.ID {
			placeholder = &page.Comments[i]
		}
		if c.ID == own.ID {
			t.Fatal("沒有回覆的已刪除留言不出現")
		}
	}
	if placeholder == nil || placeholder.State != social.CommentDeleted || placeholder.Body != "" || placeholder.Actor.ID != uuid.Nil() {
		t.Fatalf("有店家回覆的頂層留言是佔位項目：%+v", placeholder)
	}
	replies := mustV[social.CommentPage](t)(f.module.ListReplies(ctx, social.Caller{}, top.PostID, top.ID, nil, 10))
	if len(replies.Comments) != 1 || replies.Comments[0].Body != "店家的回覆" {
		t.Fatalf("佔位項目底下的回覆還在：%+v", replies.Comments)
	}
	fpage := mustV[social.ForumPage](t)(f.module.ListForumEntries(ctx, social.Caller{}, storeID, nil, 10))
	var fplaceholder *social.ForumEntry
	for i, e := range fpage.Entries {
		if e.ID == ftop.ID {
			fplaceholder = &fpage.Entries[i]
		}
		if e.ID == fown.ID {
			t.Fatal("沒有回覆的已刪除討論區留言不出現")
		}
	}
	if fplaceholder == nil || fplaceholder.State != social.CommentDeleted || fplaceholder.Body != "" {
		t.Fatalf("討論區的佔位項目：%+v", fplaceholder)
	}
	f.assertStatsMatchTheDataset(t, "內文清除之後")
}

func TestDirectCloseStillHidesUncountsAndPurges(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	b := f.newBuyer(t)
	p := f.publishedPost(t, storeID, "貼文")
	c := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(b), social.CommentInput{PostID: p.ID, Body: "留言"}))
	f.jobs.reset()
	must(t, f.buyers.CloseForDeletion(ctx, b.BuyerID))
	if _, err := f.module.CreateComment(ctx, f.asStore(t, storeID), social.CommentInput{PostID: p.ID, ParentID: &c.ID, Body: "回覆"}); kindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("回覆停用作者的留言要和清除後一樣是引用無效：%v", err)
	}
	must(t, f.module.DeleteComment(ctx, f.asStore(t, storeID), c.ID, 0))
	purges := 0
	for _, k := range f.jobs.kinds() {
		if k == "social.purge_buyer_content" {
			purges++
		}
	}
	if purges != 0 {
		t.Fatalf("直接關閉只發 BuyerDeleted，不排清除 job：%v", f.jobs.kinds())
	}
	if n := f.scalar(t, "SELECT count(*) FROM social.comments WHERE actor_kind = 'BUYER' AND actor_id = $1 AND deleted_at IS NULL", b.BuyerID); n != 1 {
		t.Fatalf("直接關閉不動內容：%d", n)
	}
	if n := f.scalar(t, "SELECT count(*) FROM social.inactive_authors WHERE buyer_id = $1", b.BuyerID); n != 1 {
		t.Fatalf("直接關閉要記下複本：%d", n)
	}
	if n := f.scalar(t, "SELECT comment_count FROM social.post_stats WHERE post_id = $1", p.ID); n != 0 {
		t.Fatalf("直接關閉之後留言數 %d，預期 0", n)
	}
	if page := mustV[social.CommentPage](t)(f.module.ListComments(ctx, social.Caller{}, p.ID, nil, 10)); len(page.Comments) != 0 {
		t.Fatalf("已關閉的買家的留言讀不到：%+v", page.Comments)
	}
	must(t, f.module.PurgeBuyerContent(ctx, b.BuyerID))
	f.assertStatsMatchTheDataset(t, "直接關閉之後")
}

func TestReconcileAddsTheBuyersTheSubscriberMissed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	b, other := f.newBuyer(t), f.newBuyer(t)
	p := f.publishedPost(t, storeID, "貼文")
	mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(b), social.CommentInput{PostID: p.ID, Body: "留言"}))
	mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(other), social.CommentInput{PostID: p.ID, Body: "留下的人的留言"}))
	f.exec(t, "UPDATE buyer.buyers SET status = 'PENDING_DELETION' WHERE buyer_id = $1", b.BuyerID)
	if n := f.scalar(t, "SELECT comment_count FROM social.post_stats WHERE post_id = $1", p.ID); n != 2 {
		t.Fatalf("前提：沒有事件，社群不知道，留言數 %d", n)
	}
	rep, err := f.module.Reconcile(ctx)
	must(t, err)
	if rep.AuthorsAdded != 1 || rep.Drifted < 1 {
		t.Fatalf("對帳要補上 1 位買家並回報漂移：%+v", rep)
	}
	if n := f.scalar(t, "SELECT comment_count FROM social.post_stats WHERE post_id = $1", p.ID); n != 1 {
		t.Fatalf("補上之後留言數 %d，預期 1（只剩留下的人）", n)
	}
	f.assertStatsMatchTheDataset(t, "對帳補複本")
	rep, err = f.module.Reconcile(ctx)
	must(t, err)
	if rep.AuthorsAdded != 0 || rep.Drifted != 0 {
		t.Fatalf("補好之後再對帳不該有漂移：%+v", rep)
	}
}

func TestBuyerPurgeBustsTheStorePagesOfTheirForumEntries(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeA, _ := f.exposableStore(t)
	storeB, _ := f.exposableStore(t)
	b := f.newBuyer(t)
	for _, in := range []social.ForumInput{{StoreID: storeA, Body: "甲一"}, {StoreID: storeA, Body: "甲二"}, {StoreID: storeB, Body: "乙"}} {
		mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(b), in))
	}
	must(t, f.buyers.BeginDeletion(ctx, b.BuyerID))
	f.jobs.reset()
	must(t, f.module.PurgeBuyerContent(ctx, b.BuyerID))
	var got []string
	for _, tags := range f.jobs.revalidations() {
		got = append(got, tags...)
	}
	for _, id := range []ids.StoreID{storeA, storeB} {
		st := f.store(t, id)
		for _, tag := range revalidate.StoreTags(st.StoreID, st.StoreCode) {
			if n := slices.Index(got, tag); n < 0 || slices.Index(got[n+1:], tag) >= 0 {
				t.Fatalf("店家 %s 的 tag %q 要送一次：%v", id, tag, got)
			}
		}
	}
}

func (q *queue) sweptIDs(t *testing.T, kind, field string) []uuid.UUID {
	t.Helper()
	q.mu.Lock()
	defer q.mu.Unlock()
	var out []uuid.UUID
	for _, a := range q.args {
		if a.Kind() != kind {
			continue
		}
		raw, err := json.Marshal(a)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]uuid.UUID
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		out = append(out, m[field])
	}
	return out
}

func TestSweepPurgeEnqueuesOnlyInactiveBuyersWithContentLeft(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	stuck, drained, active := f.newBuyer(t), f.newBuyer(t), f.newBuyer(t)
	p := f.publishedPost(t, storeID, "貼文")
	mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(stuck), social.CommentInput{PostID: p.ID, Body: "留言"}))
	mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(active), social.CommentInput{PostID: p.ID, Body: "營運中的留言"}))
	must(t, f.buyers.BeginDeletion(ctx, stuck.BuyerID))
	must(t, f.buyers.BeginDeletion(ctx, drained.BuyerID))
	f.jobs.reset()
	if n, err := f.module.SweepPurge(ctx); err != nil || n != 0 {
		t.Fatalf("只停用、還不可清除的買家不補排：n=%d err=%v", n, err)
	}
	f.exec(t, "UPDATE buyer.buyers SET status = 'CLOSED', deleted_at = now(), erasable_at = now() WHERE buyer_id IN ($1, $2)", stuck.BuyerID, drained.BuyerID)

	n, err := f.module.SweepPurge(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.jobs.sweptIDs(t, "social.purge_buyer_content", "buyer_id"); n != 1 || !slices.Equal(got, []uuid.UUID{stuck.BuyerID.UUID()}) {
		t.Fatalf("只補排還有內容的刪帳者：n=%d %v", n, got)
	}

	must(t, f.module.PurgeBuyerContent(ctx, stuck.BuyerID))
	f.jobs.reset()
	n, err = f.module.SweepPurge(ctx)
	if err != nil || n != 0 || len(f.jobs.kinds()) != 0 {
		t.Fatalf("清除完成後不再排：n=%d err=%v %v", n, err, f.jobs.kinds())
	}
}

func TestSweepPurgeEnqueuesOnlyRetiredStoresWithContentLeft(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	stuck, drained, active := mustStore(t, f), mustStore(t, f), mustStore(t, f)
	for _, id := range []ids.StoreID{stuck, drained, active} {
		f.publishedPost(t, id, "貼文")
	}
	retire := func(id ids.StoreID) {
		store := mustV[seller.Store](t)(f.sellerMod.Store(ctx, id))
		mustV[seller.Store](t)(sellerfixture.Close(ctx, f.db, f.sellerMod, store.AccountID))
		f.advance(retention.Period(retention.StoreClosure) + time.Second)
		mustV[int](t)(f.sellerMod.PurgePII(ctx))
	}
	retire(stuck)
	retire(drained)
	must(t, f.module.PurgeStoreContent(ctx, drained))
	f.jobs.reset()

	n, err := f.module.SweepPurge(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.jobs.sweptIDs(t, "social.purge_store_content", "store_id"); n != 1 || !slices.Equal(got, []uuid.UUID{stuck.UUID()}) {
		t.Fatalf("只補排還有內容的退場店家：n=%d %v", n, got)
	}

	must(t, f.module.PurgeStoreContent(ctx, stuck))
	f.jobs.reset()
	n, err = f.module.SweepPurge(ctx)
	if err != nil || n != 0 || len(f.jobs.kinds()) != 0 {
		t.Fatalf("清除完成後不再排：n=%d err=%v %v", n, err, f.jobs.kinds())
	}
}

func mustStore(t *testing.T, f *fixture) ids.StoreID {
	t.Helper()
	id, _ := f.exposableStore(t)
	return id
}
