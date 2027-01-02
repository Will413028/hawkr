//go:build integration

package social_test

import (
	"context"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func storeCommentIDs(page social.CommentPage) []uuid.UUID {
	out := make([]uuid.UUID, len(page.Comments))
	for i, c := range page.Comments {
		out[i] = c.ID
	}
	return out
}

func (f *fixture) listAllStoreComments(t *testing.T, storeID ids.StoreID, postID *uuid.UUID, unreplied bool, size int32) []uuid.UUID {
	t.Helper()
	var out []uuid.UUID
	var after *social.CommentCursor
	for range 50 {
		page, err := f.module.ListStoreComments(context.Background(), f.store(t, storeID), postID, unreplied, after, size)
		must(t, err)
		out = append(out, storeCommentIDs(page)...)
		if page.Next == nil {
			return out
		}
		after = page.Next
	}
	t.Fatal("分頁沒有結束")
	return nil
}

func TestStoreCommentsScopeAndUnreplied(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	otherStore, _ := f.exposableStore(t)
	asStore := f.asStore(t, storeID)
	post1 := f.publishedPost(t, storeID, "貼文一")
	post2 := f.publishedPost(t, storeID, "貼文二")
	foreign := f.publishedPost(t, otherStore, "別家的貼文")
	comment := func(p social.Post, who social.Caller, body string) social.Comment {
		return mustV[social.Comment](t)(f.module.CreateComment(ctx, who, social.CommentInput{PostID: p.ID, Body: body}))
	}
	reply := func(p social.Post, parent social.Comment) social.Comment {
		return mustV[social.Comment](t)(f.module.CreateComment(ctx, asStore, social.CommentInput{PostID: p.ID, Body: "回覆", ParentID: &parent.ID}))
	}
	b := func() social.Caller { return f.asBuyer(f.newBuyer(t)) }

	unreplied := comment(post1, b(), "未回覆")
	replied := comment(post1, b(), "已回覆")
	reply(post1, replied)
	repliedThenDeleted := comment(post1, b(), "回覆被刪")
	must(t, f.module.DeleteComment(ctx, asStore, reply(post1, repliedThenDeleted).ID, 0))
	repliedThenHidden := comment(post1, b(), "回覆被隱藏")
	hiddenReply := reply(post1, repliedThenHidden)
	f.takedowns(t).create(t, storeID, ref(contentkind.Comment, hiddenReply.ID))
	hidden := comment(post1, b(), "被隱藏")
	err := f.hide(ctx, social.Target{Kind: social.TargetComment, ID: hidden.ID})
	must(t, err)
	author := b()
	deleted := comment(post1, author, "作者刪掉")
	must(t, f.module.DeleteComment(ctx, author, deleted.ID, 0))
	own := comment(post1, asStore, "店家自己的留言")
	onPost2 := comment(post2, b(), "貼文二的留言")
	fromForeign := comment(foreign, b(), "別家貼文的留言")
	_, err = f.module.UnpublishPost(ctx, f.store(t, storeID), post2.ID, f.current(t, storeID, post2).Version, nil)
	must(t, err)

	all := f.listAllStoreComments(t, storeID, nil, false, 3)
	for _, want := range []social.Comment{unreplied, replied, repliedThenDeleted, repliedThenHidden, own, onPost2} {
		if !slices.Contains(all, want.ID) {
			t.Errorf("店家範圍缺 %q", want.Body)
		}
	}
	for _, not := range []social.Comment{hidden, deleted, fromForeign} {
		if slices.Contains(all, not.ID) {
			t.Errorf("店家範圍不該有 %q", not.Body)
		}
	}
	if !slices.Equal(all, f.listAllStoreComments(t, storeID, nil, false, 50)) {
		t.Error("不同頁大小的結果不同：keyset 重複或漏掉了")
	}

	got := f.listAllStoreComments(t, storeID, nil, true, 2)
	want := []uuid.UUID{unreplied.ID, repliedThenDeleted.ID, repliedThenHidden.ID, onPost2.ID}
	slices.SortFunc(got, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	slices.SortFunc(want, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	if !slices.Equal(got, want) {
		t.Errorf("unreplied = %v，預期 %v", got, want)
	}
	for _, c := range []social.Comment{replied, hidden, deleted, own, fromForeign} {
		if slices.Contains(got, c.ID) {
			t.Errorf("unreplied 不該有 %q", c.Body)
		}
	}

	post1ID := post1.ID
	onlyPost1 := f.listAllStoreComments(t, storeID, &post1ID, true, 50)
	if slices.Contains(onlyPost1, onPost2.ID) || !slices.Contains(onlyPost1, unreplied.ID) || len(onlyPost1) != 3 {
		t.Errorf("指定貼文的 unreplied = %v", onlyPost1)
	}
	foreignID := foreign.ID
	if _, err := f.module.ListStoreComments(ctx, f.store(t, storeID), &foreignID, false, nil, 10); kindOf(err) != apperr.KindNotFound {
		t.Errorf("別家的貼文：%v", err)
	}
	reply(post1, unreplied)
	if slices.Contains(f.listAllStoreComments(t, storeID, nil, true, 50), unreplied.ID) {
		t.Error("店主回覆後仍在未回覆")
	}
}

func TestStoreReadsFollowTheContractCapability(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	p := f.publishedPost(t, storeID, "貼文")
	live := f.store(t, storeID)
	suspended := live
	suspended.Sanctions = seller.SanctionedBy(seller.EffectiveRestriction{SourceID: ids.New[ids.MeasureID](uuid.NewV7)})
	if _, err := f.module.ListStoreComments(ctx, suspended, nil, false, nil, 10); err != nil {
		t.Errorf("停權讀留言：%v", err)
	}
	if _, err := f.module.MyPost(ctx, suspended, p.ID); err != nil {
		t.Errorf("停權讀貼文：%v", err)
	}
	if _, err := f.module.ListMyPosts(ctx, suspended, "", nil, nil, 10); err != nil {
		t.Errorf("停權列貼文：%v", err)
	}
	if _, err := f.module.StoreSocialSummary(ctx, suspended); err != nil {
		t.Errorf("停權動態數：%v", err)
	}
	closed := live
	closed.Conditions.Active = false
	if _, err := f.module.ListStoreComments(ctx, closed, nil, false, nil, 10); kindOf(err) != apperr.KindNotFound {
		t.Errorf("關閉的店家：%v", err)
	}
	if _, err := f.module.StoreSocialSummary(ctx, closed); kindOf(err) != apperr.KindNotFound {
		t.Errorf("關閉的店家動態數：%v", err)
	}
	otherStore, _ := f.exposableStore(t)
	if _, err := f.module.MyPost(ctx, f.store(t, otherStore), p.ID); kindOf(err) != apperr.KindNotFound {
		t.Errorf("別家的貼文：%v", err)
	}
}

func TestStoreSocialSummaryCountsPostsByStatus(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	otherStore, _ := f.exposableStore(t)
	st := f.store(t, storeID)

	empty := mustV[social.StoreSummary](t)(f.module.StoreSocialSummary(ctx, st))
	if len(empty.Posts) != len(social.PostStatusValues()) || empty.Scheduled[social.StatusDraft] != 0 {
		t.Fatalf("沒有貼文時每個狀態都要有一項：%+v", empty)
	}
	for status, n := range empty.Posts {
		if n != 0 {
			t.Errorf("%s = %d", status, n)
		}
	}

	f.draft(t, storeID)
	scheduledDraft := f.draft(t, storeID)
	deletedDraft := f.draft(t, storeID)
	f.publishedPost(t, storeID, "發布一")
	f.publishedPost(t, storeID, "發布二")
	f.publishedPost(t, storeID, "發布三")
	unpublished := f.publishedPost(t, storeID, "下架")
	_, err := f.module.UnpublishPost(ctx, st, unpublished.ID, f.current(t, storeID, unpublished).Version, nil)
	must(t, err)
	must(t, f.module.DeleteOwnPost(ctx, st, deletedDraft.ID, 0, nil))
	f.publishedPost(t, otherStore, "別家")
	f.draft(t, otherStore)
	f.schedule(t, storeID, scheduledDraft, time.Hour, f.owner())

	got := mustV[social.StoreSummary](t)(f.module.StoreSocialSummary(ctx, st))
	if got.Posts[social.StatusDraft] != 2 || got.Posts[social.StatusPublished] != 3 || got.Posts[social.StatusUnpublished] != 1 || got.Scheduled[social.StatusDraft] != 1 || got.Scheduled[social.StatusPublished] != 0 || got.Scheduled[social.StatusUnpublished] != 0 {
		t.Fatalf("summary = %+v，預期 草稿 2、已發布 3、已下架 1、待發布排程 1", got)
	}
	must(t, f.cancelSchedule(t, storeID, scheduledDraft))
	if got = mustV[social.StoreSummary](t)(f.module.StoreSocialSummary(ctx, st)); got.Scheduled[social.StatusDraft] != 0 || got.Posts[social.StatusDraft] != 2 {
		t.Fatalf("取消排程後：%+v", got)
	}
}

func TestStoreSocialSummaryCountsScheduledPostsPerStatus(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	st := f.store(t, storeID)

	draft := f.draft(t, storeID)
	f.draft(t, storeID)
	unpublished := f.publishedPost(t, storeID, "下架後排程")
	_, err := f.module.UnpublishPost(ctx, st, unpublished.ID, f.current(t, storeID, unpublished).Version, nil)
	must(t, err)
	f.schedule(t, storeID, draft, time.Hour, f.owner())
	f.schedule(t, storeID, unpublished, time.Hour, f.owner())

	got := mustV[social.StoreSummary](t)(f.module.StoreSocialSummary(ctx, st))
	if got.Posts[social.StatusDraft] != 2 || got.Scheduled[social.StatusDraft] != 1 ||
		got.Posts[social.StatusUnpublished] != 1 || got.Scheduled[social.StatusUnpublished] != 1 {
		t.Fatalf("summary = %+v，預期 草稿 2（排程 1）、已下架 1（排程 1）", got)
	}
}

func TestUpdatePostResponseReflectsTheWrite(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	st := f.store(t, storeID)
	p := mustV[social.Post](t)(f.module.CreatePost(ctx, st, social.CreatePostInput{Body: "舊", Hashtags: []string{"tea"}}, nil))
	tags := []string{"coffee"}
	up := mustV[social.Post](t)(f.module.UpdatePost(ctx, st, social.UpdatePostInput{PostID: p.ID, Version: p.Version, Body: ptr("新"), Hashtags: &tags}, nil))
	if up.Body != "新" || up.Version != p.Version+1 || len(up.Hashtags) != 1 || up.Hashtags[0].Name != "coffee" {
		t.Fatalf("回應 = %+v", up)
	}
	if _, err := f.module.UpdatePost(ctx, st, social.UpdatePostInput{PostID: p.ID, Version: p.Version, Body: ptr("過期")}, nil); kindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("過期版本：%v", err)
	}
}
