//go:build integration

package social_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type readable struct {
	post     bool
	comments int
	forum    int
	feed     bool
}

func (f *fixture) readable(t *testing.T, postID uuidT, storeID ids.StoreID) readable {
	t.Helper()
	ctx := context.Background()
	var r readable
	if _, err := f.module.PublicPost(ctx, social.Caller{}, postID); err == nil {
		r.post = true
	} else if kindOf(err) != apperr.KindNotFound {
		t.Fatal(err)
	}
	batch, err := f.module.PubliclyReadablePosts(ctx, []uuidT{postID, {}})
	must(t, err)
	if batch[postID] != r.post || batch[uuidT{}] {
		t.Fatalf("PubliclyReadablePosts = %v，與 PublicPost 讀得到 = %v 不一致", batch, r.post)
	}
	if page, err := f.module.ListComments(ctx, social.Caller{}, postID, nil, 50); err == nil {
		r.comments = len(page.Comments)
	} else if kindOf(err) != apperr.KindNotFound {
		t.Fatal(err)
	}
	if own, err := f.module.OwnPost(ctx, storeID, postID); err == nil && own.Readable != r.post {
		t.Fatalf("OwnPost.Readable = %v，與 PublicPost 讀得到 = %v 不一致", own.Readable, r.post)
	} else if err != nil && kindOf(err) != apperr.KindNotFound {
		t.Fatal(err)
	}
	if page, err := f.module.ListStoreComments(ctx, f.store(t, storeID), nil, false, nil, 50); err == nil {
		for _, c := range page.Comments {
			if c.PostID == postID && c.PostReadable != r.post {
				t.Fatalf("ListStoreComments 的 PostReadable = %v，與 PublicPost 讀得到 = %v 不一致", c.PostReadable, r.post)
			}
		}
	} else {
		t.Fatal(err)
	}
	forum, err := f.module.ListForumEntries(ctx, social.Caller{}, storeID, nil, 50)
	must(t, err)
	r.forum = len(forum.Entries)
	if r.forum > 0 && !forum.Readable {
		t.Fatalf("討論區有 %d 則可讀留言，ForumPage.Readable 卻是 false", r.forum)
	}
	feed, err := f.module.ListFeed(ctx, social.Caller{}, nil, 50)
	must(t, err)
	for _, p := range feed.Posts {
		if p.ID == postID {
			r.feed = true
		}
	}
	return r
}

func TestSD1SD2PublicReadabilityPredicate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	type scenario struct {
		name   string
		apply  func(t *testing.T, f *fixture, st social.Post, c social.Comment, e social.ForumEntry, b buyerP)
		revert func(t *testing.T, f *fixture, st social.Post, c social.Comment, e social.ForumEntry, b buyerP)
		want   readable
	}
	all := readable{post: true, comments: 1, forum: 1, feed: true}
	scenarios := []scenario{
		{name: "下架", want: readable{forum: 1},
			apply: func(t *testing.T, f *fixture, p social.Post, _ social.Comment, _ social.ForumEntry, _ buyerP) {
				_, err := f.module.UnpublishPost(ctx, f.store(t, p.StoreID), p.ID, p.Version, nil)
				must(t, err)
			},
			revert: func(t *testing.T, f *fixture, p social.Post, _ social.Comment, _ social.ForumEntry, _ buyerP) {
				cur := mustV[social.Post](t)(f.module.OwnPost(ctx, p.StoreID, p.ID))
				_, err := f.module.PublishPost(ctx, f.store(t, p.StoreID), p.ID, cur.Version, nil)
				must(t, err)
			}},
		{name: "貼文刪除", want: readable{forum: 1},
			apply: func(t *testing.T, f *fixture, p social.Post, _ social.Comment, _ social.ForumEntry, _ buyerP) {
				must(t, f.module.DeleteOwnPost(ctx, f.store(t, p.StoreID), p.ID, 0, nil))
			}},
		{name: "留言被隱藏", want: readable{post: true, forum: 1, feed: true},
			apply: func(t *testing.T, f *fixture, _ social.Post, c social.Comment, _ social.ForumEntry, _ buyerP) {
				err := f.hide(ctx, social.Target{Kind: social.TargetComment, ID: c.ID})
				must(t, err)
			},
			revert: func(t *testing.T, f *fixture, _ social.Post, c social.Comment, _ social.ForumEntry, _ buyerP) {
				err := f.unhide(ctx, social.Target{Kind: social.TargetComment, ID: c.ID})
				must(t, err)
			}},
		{name: "討論區留言被隱藏", want: readable{post: true, comments: 1, feed: true},
			apply: func(t *testing.T, f *fixture, _ social.Post, _ social.Comment, e social.ForumEntry, _ buyerP) {
				err := f.hide(ctx, social.Target{Kind: social.TargetForumEntry, ID: e.ID})
				must(t, err)
			},
			revert: func(t *testing.T, f *fixture, _ social.Post, _ social.Comment, e social.ForumEntry, _ buyerP) {
				err := f.unhide(ctx, social.Target{Kind: social.TargetForumEntry, ID: e.ID})
				must(t, err)
			}},
		{name: "店家不可曝光", want: readable{},
			apply: func(t *testing.T, f *fixture, p social.Post, _ social.Comment, _ social.ForumEntry, _ buyerP) {
				f.setExposable(t, p.StoreID, false)
			},
			revert: func(t *testing.T, f *fixture, p social.Post, _ social.Comment, _ social.ForumEntry, _ buyerP) {
				f.setExposable(t, p.StoreID, true)
			}},
		{name: "買家刪除中", want: readable{post: true, feed: true},
			apply: func(t *testing.T, f *fixture, _ social.Post, _ social.Comment, _ social.ForumEntry, b buyerP) {
				must(t, f.buyers.BeginDeletion(ctx, b.BuyerID))
			}},
		{name: "買家已關閉", want: readable{post: true, feed: true},
			apply: func(t *testing.T, f *fixture, _ social.Post, _ social.Comment, _ social.ForumEntry, b buyerP) {
				must(t, f.buyers.CloseForDeletion(ctx, b.BuyerID))
			}},
	}
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			storeID, _ := f.exposableStore(t)
			b := f.newBuyer(t)
			p := f.publishedPost(t, storeID, "貼文")
			c := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(b), social.CommentInput{PostID: p.ID, Body: "留言"}))
			e := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(b), social.ForumInput{StoreID: storeID, Body: "討論"}))
			if got := f.readable(t, p.ID, storeID); got != all {
				t.Fatalf("套用前 %+v", got)
			}
			sc.apply(t, f, p, c, e, b)
			if got := f.readable(t, p.ID, storeID); got != sc.want {
				t.Fatalf("套用後 %+v，預期 %+v", got, sc.want)
			}
			if sc.revert != nil {
				sc.revert(t, f, p, c, e, b)
				if got := f.readable(t, p.ID, storeID); got != all {
					t.Fatalf("還原後 %+v，預期全部可見", got)
				}
			}
		})
	}
}

func TestSD1DraftIsNotPublic(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	p := mustV[social.Post](t)(f.module.CreatePost(ctx, f.store(t, storeID), social.CreatePostInput{Body: "草稿"}, nil))
	if p.Status != social.StatusDraft || p.PublishedAt != nil {
		t.Fatalf("%+v", p)
	}
	if _, err := f.module.PublicPost(ctx, social.Caller{}, p.ID); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("匿名讀草稿：%v", err)
	}
	if _, err := f.module.ListComments(ctx, social.Caller{}, p.ID, nil, 10); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("匿名讀草稿的留言：%v", err)
	}
	b := f.newBuyer(t)
	if _, err := f.module.CreateComment(ctx, f.asBuyer(b), social.CommentInput{PostID: p.ID, Body: "x"}); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("草稿不能留言：%v", err)
	}
	if _, err := f.module.ListComments(ctx, f.asStore(t, storeID), p.ID, nil, 10); err != nil {
		t.Fatalf("店主讀自己的草稿的留言：%v", err)
	}
	if feed := mustV[social.PostPage](t)(f.module.ListFeed(ctx, social.Caller{}, nil, 10)); len(feed.Posts) != 0 {
		t.Fatalf("動態牆不含草稿：%+v", feed)
	}
}

func TestSD7SD13TakenDownBuyerContentIsPreviewedAndCannotBeEdited(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	author := f.newBuyer(t)
	p := f.publishedPost(t, storeID, "貼文")
	c := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(author), social.CommentInput{PostID: p.ID, Body: "原本的留言"}))
	e := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(author), social.ForumInput{StoreID: storeID, Body: "原本的討論"}))
	comment := social.Target{Kind: social.TargetComment, ID: c.ID}
	must(t, f.hide(ctx, comment))
	must(t, f.hide(ctx, social.Target{Kind: social.TargetForumEntry, ID: e.ID}))
	previews := mustV[[]social.ContentPreview](t)(f.module.ContentPreviews(ctx, []uuid.UUID{c.ID, e.ID}))
	if len(previews) != 2 {
		t.Fatalf("擁有者依內容 ID 讀回兩則內容：%+v", previews)
	}
	for _, it := range previews {
		if it.Body != "原本的留言" && it.Body != "原本的討論" {
			t.Fatalf("作者讀得到內容：%+v", it)
		}
	}
	if _, err := f.module.UpdateComment(ctx, f.asBuyer(author), c.ID, 1, "想偷改"); kindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("被下架的留言不能編輯：%v", err)
	}
	if _, err := f.module.UpdateForumEntry(ctx, f.asBuyer(author), e.ID, 1, "想偷改"); kindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("被下架的討論區留言不能編輯：%v", err)
	}
	var active *apperr.Error
	if err := f.hide(ctx, comment); !errors.As(err, &active) || active.Reason != apperr.ReasonContentTakedownActive {
		t.Fatalf("同一則內容同時只能有一個生效的下架：%v", err)
	}

	must(t, f.unhide(ctx, comment))
	page := mustV[social.CommentPage](t)(f.module.ListComments(ctx, social.Caller{}, p.ID, nil, 10))
	if len(page.Comments) != 1 || page.Comments[0].Body != "原本的留言" {
		t.Fatalf("還原後公開列表含該留言：%+v", page)
	}
	if _, err := f.module.UpdateComment(ctx, f.asBuyer(author), c.ID, 1, "改好了"); err != nil {
		t.Fatalf("還原後可以編輯：%v", err)
	}
	must(t, f.hide(ctx, comment))
}

func TestABuyerTakedownRefusesDeletedContent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	buyerP := f.newBuyer(t)
	p := f.publishedPost(t, storeID, "貼文")
	c := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(buyerP), social.CommentInput{PostID: p.ID, Body: "買家留言"}))
	must(t, f.module.DeleteComment(ctx, f.asBuyer(buyerP), c.ID, 0))
	err := f.db.InTx(ctx, func(ctx context.Context) error {
		_, err := f.module.ApplyTakedown(ctx, contentaction.Takedown{MeasureID: ids.New[ids.MeasureID](uuid.NewV7), BuyerID: buyerP.BuyerID, OccurredAt: f.clock(), Contents: []contentkind.ContentRef{{Kind: contentkind.Comment, ID: c.ID}}})
		return err
	})
	if kindOf(err) != apperr.KindNotFound {
		t.Fatalf("已刪除的買家內容不得下架：%v", err)
	}
}

func TestABuyerTakedownRefusesContentTheBuyerDidNotWrite(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	buyerP := f.newBuyer(t)
	p := f.publishedPost(t, storeID, "貼文")
	top := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(buyerP), social.CommentInput{PostID: p.ID, Body: "買家留言"}))
	reply := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asStore(t, storeID), social.CommentInput{PostID: p.ID, Body: "店家回覆", ParentID: &top.ID}))
	for name, ref := range map[string]contentkind.ContentRef{
		"店家的回覆":   {Kind: contentkind.Comment, ID: reply.ID},
		"貼文":      {Kind: contentkind.Post, ID: p.ID},
		"別的買家的留言": {Kind: contentkind.Comment, ID: top.ID},
	} {
		buyerID := buyerP.BuyerID
		if name == "別的買家的留言" {
			buyerID = f.newBuyer(t).BuyerID
		}
		err := f.db.InTx(ctx, func(ctx context.Context) error {
			_, err := f.module.ApplyTakedown(ctx, contentaction.Takedown{MeasureID: ids.New[ids.MeasureID](uuid.NewV7), BuyerID: buyerID, OccurredAt: f.clock(), Contents: []contentkind.ContentRef{ref}})
			return err
		})
		var refused *social.TakedownContentError
		if !errors.As(err, &refused) {
			t.Errorf("%s：買家處分不得下架：%v", name, err)
		}
	}
	if n := f.scalar(t, "SELECT count(*) FROM social.content_takedowns"); n != 0 {
		t.Fatalf("content_takedowns = %d", n)
	}
}

func TestPlaceholderForTopLevelCommentWithVisibleReplies(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	buyerP := f.newBuyer(t)
	p := f.publishedPost(t, storeID, "貼文")
	store := f.asStore(t, storeID)
	deleted := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(buyerP), social.CommentInput{PostID: p.ID, Body: "要被刪的"}))
	hidden := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(buyerP), social.CommentInput{PostID: p.ID, Body: "要被隱藏的"}))
	alone := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(buyerP), social.CommentInput{PostID: p.ID, Body: "沒人回覆又被刪"}))
	for _, parent := range []social.Comment{deleted, hidden} {
		mustV[social.Comment](t)(f.module.CreateComment(ctx, store, social.CommentInput{PostID: p.ID, Body: "回覆", ParentID: &parent.ID}))
	}
	must(t, f.module.DeleteComment(ctx, f.asBuyer(buyerP), deleted.ID, 0))
	must(t, f.module.DeleteComment(ctx, f.asBuyer(buyerP), alone.ID, 0))
	err := f.hide(ctx, social.Target{Kind: social.TargetComment, ID: hidden.ID})
	must(t, err)

	page := mustV[social.CommentPage](t)(f.module.ListComments(ctx, social.Caller{}, p.ID, nil, 10))
	if len(page.Comments) != 2 {
		t.Fatalf("兩個佔位項目，沒有回覆的那則不出現：%+v", page.Comments)
	}
	states := map[string]social.CommentState{}
	for _, c := range page.Comments {
		if c.Body != "" || c.Actor != (social.Actor{}) {
			t.Fatalf("佔位項目沒有內文與作者：%+v", c)
		}
		states[c.ID.String()] = c.State
		if c.ReplyCount != 1 {
			t.Fatalf("佔位項目帶回覆數：%+v", c)
		}
	}
	if states[deleted.ID.String()] != social.CommentDeleted || states[hidden.ID.String()] != social.CommentHidden {
		t.Fatalf("狀態：%v", states)
	}
	for _, c := range page.Comments {
		replies := mustV[social.CommentPage](t)(f.module.ListReplies(ctx, social.Caller{}, c.PostID, c.ID, nil, 10))
		if len(replies.Comments) != 1 || replies.Comments[0].Body != "回覆" {
			t.Fatalf("回覆照常顯示：%+v", replies)
		}
	}
	got := mustV[social.Post](t)(f.module.PublicPost(ctx, social.Caller{}, p.ID))
	if got.Stats.Comments != 2 {
		t.Fatalf("留言數含回覆、不含不計入的頂層：%d", got.Stats.Comments)
	}
	for _, c := range page.Comments {
		replies := mustV[social.CommentPage](t)(f.module.ListReplies(ctx, social.Caller{}, c.PostID, c.ID, nil, 10))
		must(t, f.module.DeleteComment(ctx, store, replies.Comments[0].ID, 0))
	}
	if page := mustV[social.CommentPage](t)(f.module.ListComments(ctx, social.Caller{}, p.ID, nil, 10)); len(page.Comments) != 0 {
		t.Fatalf("沒有可見的回覆時整則不出現：%+v", page.Comments)
	}
}

func TestForumPageReadableOnAnEmptyPage(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	page, err := f.module.ListForumEntries(ctx, social.Caller{}, storeID, nil, 50)
	must(t, err)
	if len(page.Entries) != 0 || !page.Readable {
		t.Fatalf("可曝光的店的空頁：entries=%d readable=%v，預期 0 與 true", len(page.Entries), page.Readable)
	}
	f.setExposable(t, storeID, false)
	page, err = f.module.ListForumEntries(ctx, social.Caller{}, storeID, nil, 50)
	must(t, err)
	if page.Readable {
		t.Fatal("店家不可曝光的空頁 Readable 應是 false")
	}
}

func TestReleasingAnotherMeasureLeavesContentTakenDown(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	author := f.newBuyer(t)
	p := f.publishedPost(t, storeID, "貼文")
	c := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(author), social.CommentInput{PostID: p.ID, Body: "留言"}))
	e := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(author), social.ForumInput{StoreID: storeID, Body: "討論"}))
	for _, target := range []social.Target{{Kind: social.TargetComment, ID: c.ID}, {Kind: social.TargetForumEntry, ID: e.ID}} {
		measure := ids.New[ids.MeasureID](uuid.NewV7)
		must(t, f.takedown(ctx, measure, target))
		taken := func() int64 {
			return f.scalar(t, "SELECT count(*) FROM social.content_takedowns WHERE comment_id = $1 OR forum_entry_id = $1", target.ID)
		}
		must(t, f.release(ctx, ids.New[ids.MeasureID](uuid.NewV7), target))
		if n := taken(); n != 1 {
			t.Fatalf("%v 解除別的措施時下架仍在：%d", target.Kind, n)
		}
		must(t, f.release(ctx, measure, target))
		if n := taken(); n != 0 {
			t.Fatalf("%v 解除自己的措施後沒有下架：%d", target.Kind, n)
		}
	}
}
