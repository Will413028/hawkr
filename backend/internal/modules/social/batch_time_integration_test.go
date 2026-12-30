//go:build integration && !race

package social_test

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
)

func TestReportsTheTimeOfAFullBatchClearingTransaction(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	leaving, staying := f.newBuyer(t), f.newBuyer(t)
	const batch = 200
	for range batch {
		p := f.publishedPost(t, storeID, "貼文")
		mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(leaving), social.CommentInput{PostID: p.ID, Body: "留言"}))
		other := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(staying), social.CommentInput{PostID: p.ID, Body: "別人的留言"}))
		mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(leaving), social.ForumInput{StoreID: storeID, Body: "討論"}))
		mustV[bool](t)(f.module.LikePost(ctx, leaving.BuyerID, p.ID))
		mustV[bool](t)(f.module.RecordShare(ctx, leaving.BuyerID, p.ID))
		mustV[bool](t)(f.module.LikeComment(ctx, f.asBuyer(leaving), other.ID))
	}
	must(t, f.buyers.BeginDeletion(ctx, leaving.BuyerID))
	left := func() int64 {
		return f.scalar(t, `SELECT (SELECT count(*) FROM social.comments WHERE actor_kind = 'BUYER' AND actor_id = $1 AND deleted_at IS NULL)
			+ (SELECT count(*) FROM social.forum_entries WHERE actor_kind = 'BUYER' AND actor_id = $1 AND deleted_at IS NULL)
			+ (SELECT count(*) FROM social.post_likes WHERE buyer_id = $1)
			+ (SELECT count(*) FROM social.post_shares WHERE buyer_id = $1)
			+ (SELECT count(*) FROM social.comment_likes WHERE actor_kind = 'BUYER' AND actor_id = $1)`, leaving.BuyerID)
	}
	if n := left(); n != 5*batch {
		t.Fatalf("清除前要有 %d 列，實際 %d", 5*batch, n)
	}

	started := time.Now()
	must(t, f.module.PurgeBuyerContent(ctx, leaving.BuyerID))
	elapsed := time.Since(started)

	if n := left(); n != 0 {
		t.Fatalf("清除後還有 %d 列", n)
	}
	t.Logf("hold-registry-lock: social.purge_buyer_content cleared %d comments, forum entries, likes, shares and comment likes each in one batch in %s", batch, elapsed)
	if elapsed > 5*time.Second {
		t.Fatalf("清除超過 5 秒：%s（docs/adr/2026-12-30-hold-registry-lock.md 的重新評估門檻）", elapsed)
	}
}
