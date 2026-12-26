//go:build integration

package social_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
)

func adminPostIDs(p social.CreatedPostPage) []uuid.UUID {
	out := make([]uuid.UUID, len(p.Posts))
	for i, post := range p.Posts {
		out[i] = post.ID
	}
	return out
}

func TestListAdminPostsFiltersTakenDownAndExcludesDraftsAndDeleted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	td := f.takedowns(t)
	storeID, _ := f.exposableStore(t)
	st := f.store(t, storeID)

	taken := f.publishedPost(t, storeID, "被下架", "organic")
	f.advance(time.Minute)
	plain := f.publishedPost(t, storeID, "正常")
	f.advance(time.Minute)
	f.draft(t, storeID)
	f.advance(time.Minute)
	gone := f.publishedPost(t, storeID, "已刪除")
	must(t, f.module.DeleteOwnPost(ctx, st, gone.ID, gone.Version, nil))
	measure := td.create(t, storeID, ref(contentkind.Post, taken.ID))

	all := mustV[social.CreatedPostPage](t)(f.module.ListAdminPosts(ctx, social.AdminPostFilter{}, nil, 0))
	if got := adminPostIDs(all); len(got) != 2 || got[0] != plain.ID || got[1] != taken.ID {
		t.Fatalf("全部 = %v，預期 [正常, 被下架]（不含草稿與已刪除）", got)
	}
	if all.Posts[0].TakedownMeasureID != nil || all.Posts[1].TakedownMeasureID == nil || *all.Posts[1].TakedownMeasureID != measure {
		t.Fatalf("措施 ID：%v、%v，預期 nil 與 %s", all.Posts[0].TakedownMeasureID, all.Posts[1].TakedownMeasureID, measure)
	}

	only := mustV[social.CreatedPostPage](t)(f.module.ListAdminPosts(ctx, social.AdminPostFilter{TakenDown: true}, nil, 0))
	if got := adminPostIDs(only); len(got) != 1 || got[0] != taken.ID || *only.Posts[0].TakedownMeasureID != measure {
		t.Fatalf("只列下架 = %v", got)
	}

	td.revoke(t, storeID, measure, ref(contentkind.Post, taken.ID))
	only = mustV[social.CreatedPostPage](t)(f.module.ListAdminPosts(ctx, social.AdminPostFilter{TakenDown: true}, nil, 0))
	if len(only.Posts) != 0 {
		t.Fatalf("撤銷後不該再列出：%v", adminPostIDs(only))
	}
}

func TestListAdminPostsKeysetPagingHasNoDuplicatesOrGaps(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	var want []uuid.UUID
	for range 3 {
		want = append([]uuid.UUID{f.publishedPost(t, storeID, "貼文").ID}, want...)
		f.advance(time.Minute)
	}
	var got []uuid.UUID
	var cur *social.CreatedPostCursor
	for pages := 0; ; pages++ {
		if pages > 3 {
			t.Fatal("分頁沒有結束")
		}
		p := mustV[social.CreatedPostPage](t)(f.module.ListAdminPosts(ctx, social.AdminPostFilter{}, cur, 1))
		got = append(got, adminPostIDs(p)...)
		if p.Next == nil {
			break
		}
		cur = p.Next
	}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("走完的順序 = %v，預期 %v", got, want)
	}
}
