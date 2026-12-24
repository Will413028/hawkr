//go:build integration

package social_test

import (
	"context"
	"slices"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/revalidate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

func (f *fixture) beforeTheRerun(t *testing.T, table string, interfere func()) {
	t.Helper()
	failed := testdb.FailFirstCommit(t, f.db, table, "40001")
	done := false
	f.mu.Lock()
	defer f.mu.Unlock()
	f.onClock = func() {
		if done || !failed() {
			return
		}
		done = true
		interfere()
		f.jobs.reset()
	}
}

func (f *fixture) revalidatedTags() []string {
	var out []string
	for _, tags := range f.jobs.revalidations() {
		out = append(out, tags...)
	}
	return out
}

func TestBuyerPurgeRebuildsItsBatchWhenTheTransactionIsRerun(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	leaving, staying := f.newBuyer(t), f.newBuyer(t)
	kept, dropped := f.publishedPost(t, storeID, "保留"), f.publishedPost(t, storeID, "收回")
	var comments []social.Comment
	for _, p := range []social.Post{kept, dropped} {
		c := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(staying), social.CommentInput{PostID: p.ID, Body: "留言"}))
		mustV[bool](t)(f.module.LikeComment(ctx, f.asBuyer(leaving), c.ID))
		comments = append(comments, c)
	}
	must(t, f.buyers.BeginDeletion(ctx, leaving.BuyerID))
	f.jobs.reset()
	f.beforeTheRerun(t, "social.comment_likes", func() {
		f.exec(t, "DELETE FROM social.comment_likes WHERE comment_id = $1", comments[1].ID)
	})

	must(t, f.module.PurgeBuyerContent(ctx, leaving.BuyerID))

	got := f.revalidatedTags()
	if !slices.Contains(got, revalidate.PostTag(kept.ID)) || slices.Contains(got, revalidate.PostTag(dropped.ID)) {
		t.Fatalf("重跑的批次只能帶本輪讀到的貼文：%v", got)
	}
}

func TestStorePurgeRebuildsItsBatchWhenTheTransactionIsRerun(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	kept, dropped := f.publishedPost(t, storeID, "保留"), f.publishedPost(t, storeID, "收回")
	f.jobs.reset()
	f.beforeTheRerun(t, "social.posts", func() {
		f.exec(t, "UPDATE social.posts SET deleted_at = updated_at, image_key = NULL, image_asset_id = NULL WHERE id = $1", dropped.ID)
	})

	must(t, f.module.PurgeStoreContent(ctx, storeID))

	got := f.revalidatedTags()
	if !slices.Contains(got, revalidate.PostTag(kept.ID)) || slices.Contains(got, revalidate.PostTag(dropped.ID)) {
		t.Fatalf("重跑的批次只能帶本輪讀到的貼文：%v", got)
	}
}

func TestReconcileCountsARepairedFlagOnceWhenTheTransactionIsRerun(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	b := f.newBuyer(t)
	p := f.publishedPost(t, storeID, "貼文")
	cm := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(b), social.CommentInput{PostID: p.ID, Body: "留言"}))
	f.exec(t, "UPDATE social.comments SET counted = FALSE WHERE id = $1", cm.ID)
	testdb.FailFirstCommit(t, f.db, "social.comments", "40001")

	rep, err := f.module.Reconcile(ctx)
	must(t, err)

	if rep.FlagsFixed != 1 {
		t.Fatalf("修正的旗標 %d，預期 1", rep.FlagsFixed)
	}
}

func TestReconcileReportsADriftOnceWhenTheTransactionIsRerun(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ table, drift string }{
		"post":        {"social.post_stats", "UPDATE social.post_stats SET like_count = 3"},
		"comment":     {"social.comment_stats", "UPDATE social.comment_stats SET like_count = 3"},
		"forum_entry": {"social.forum_entry_stats", "UPDATE social.forum_entry_stats SET reply_count = 3"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			f := setup(t)
			storeID, _ := f.exposableStore(t)
			b := f.newBuyer(t)
			p := f.publishedPost(t, storeID, "貼文")
			mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(b), social.CommentInput{PostID: p.ID, Body: "留言"}))
			mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(b), social.ForumInput{StoreID: storeID, Body: "討論"}))
			f.exec(t, c.drift)
			testdb.FailFirstCommit(t, f.db, c.table, "40001")

			rep, err := f.module.Reconcile(ctx)
			must(t, err)

			if rep.Drifted != 1 || len(rep.Drifts) != 1 {
				t.Fatalf("漂移 %d、明細 %d，各預期 1：%+v", rep.Drifted, len(rep.Drifts), rep.Drifts)
			}
		})
	}
}
