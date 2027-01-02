//go:build integration

package social_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func refusalOf(t *testing.T, err error) string {
	t.Helper()
	var e *apperr.Error
	if !errors.As(err, &e) {
		t.Fatalf("要 apperr 錯誤：%v", err)
	}
	sentence, _ := e.UserSentence()
	violations := ""
	for _, v := range e.FieldViolations() {
		s, _ := v.Sentence()
		violations += fmt.Sprintf("%s=%v;", v.Field, s)
	}
	return fmt.Sprintf("%v|%v|%v|%v|%s", e.Kind(), e.Reason, sentence, e.DeveloperMessage(), violations)
}

func sameRefusal(t *testing.T, kind apperr.Kind, missing error, hidden map[string]error) {
	t.Helper()
	if kindOf(missing) != kind {
		t.Fatalf("不存在：kind = %v，要 %v（%v）", kindOf(missing), kind, missing)
	}
	want := refusalOf(t, missing)
	for name, err := range hidden {
		if err == nil {
			t.Errorf("%s：看不到的資源成功了", name)
			continue
		}
		if got := refusalOf(t, err); got != want {
			t.Errorf("%s：回應和不存在不同：\n%s\n%s", name, got, want)
		}
	}
}

type refusalWorld struct {
	f                                          *fixture
	storeID                                    ids.StoreID
	store, author, other                       social.Caller
	post, elsewhere, unpublished               social.Post
	visible, deleted, hidden, unreadable, away social.Comment
}

func newRefusalWorld(t *testing.T) refusalWorld {
	t.Helper()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	w := refusalWorld{f: f, storeID: storeID, store: f.asStore(t, storeID), author: f.asBuyer(f.newBuyer(t)), other: f.asBuyer(f.newBuyer(t))}
	w.post, w.elsewhere = f.publishedPost(t, storeID, "貼文"), f.publishedPost(t, storeID, "別篇")
	w.unpublished = f.publishedPost(t, storeID, "會下架的貼文")
	comment := func(post social.Post, body string) social.Comment {
		return mustV[social.Comment](t)(f.module.CreateComment(ctx, w.author, social.CommentInput{PostID: post.ID, Body: body}))
	}
	w.visible, w.deleted, w.hidden = comment(w.post, "看得到"), comment(w.post, "刪掉"), comment(w.post, "下架")
	w.unreadable, w.away = comment(w.unpublished, "貼文下架"), comment(w.elsewhere, "別篇的")
	must(t, f.module.DeleteComment(ctx, w.author, w.deleted.ID, 0))
	must(t, f.hide(ctx, social.Target{Kind: social.TargetComment, ID: w.hidden.ID}))
	mustV[social.Post](t)(f.module.UnpublishPost(ctx, f.store(t, storeID), w.unpublished.ID, w.unpublished.Version, nil))
	return w
}

func TestAParentCommentTheStoreCannotReplyToLooksMissing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRefusalWorld(t)
	reply := func(parent uuidT) error {
		_, err := w.f.module.CreateComment(ctx, w.store, social.CommentInput{PostID: w.post.ID, Body: "回覆", ParentID: &parent})
		return err
	}
	gone := mustV[social.Comment](t)(w.f.module.CreateComment(ctx, w.store, social.CommentInput{PostID: w.post.ID, Body: "刪掉的回覆", ParentID: &w.visible.ID}))
	must(t, w.f.module.DeleteComment(ctx, w.store, gone.ID, 0))
	leaving := w.f.newBuyer(t)
	orphaned := mustV[social.Comment](t)(w.f.module.CreateComment(ctx, w.f.asBuyer(leaving), social.CommentInput{PostID: w.post.ID, Body: "作者離開"}))
	kept := mustV[social.Comment](t)(w.f.module.CreateComment(ctx, w.store, social.CommentInput{PostID: w.post.ID, Body: "店家回覆", ParentID: &orphaned.ID}))
	must(t, w.f.buyers.CloseForDeletion(ctx, leaving.BuyerID))
	_, toKept := w.f.module.CreateComment(ctx, w.store, social.CommentInput{PostID: w.post.ID, Body: "回覆", ParentID: &orphaned.ID, ReplyToID: &kept.ID})
	sameRefusal(t, apperr.KindInvalidInput, reply(uuidNew()), map[string]error{
		"作者已離開、reply_to 看得到": toKept,
		"別篇":                 reply(w.away.ID), "已刪除": reply(w.deleted.ID), "已下架": reply(w.hidden.ID), "已刪除的回覆": reply(gone.ID),
	})
	must(t, reply(w.visible.ID))
}

func TestAForumParentTheBuyerCannotReplyToLooksMissing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRefusalWorld(t)
	blockedAuthor := w.f.newBuyer(t)
	enter := func(c social.Caller, body string) social.ForumEntry {
		return mustV[social.ForumEntry](t)(w.f.module.CreateForumEntry(ctx, c, social.ForumInput{StoreID: w.storeID, Body: body}))
	}
	visible, deleted, hidden := enter(w.author, "看得到"), enter(w.author, "刪掉"), enter(w.author, "下架")
	blocked := enter(w.f.asBuyer(blockedAuthor), "被封鎖者")
	must(t, w.f.module.DeleteForumEntry(ctx, w.author, deleted.ID, 0))
	must(t, w.f.hide(ctx, social.Target{Kind: social.TargetForumEntry, ID: hidden.ID}))
	gone := mustV[social.ForumEntry](t)(w.f.module.CreateForumEntry(ctx, w.author, social.ForumInput{StoreID: w.storeID, Body: "刪掉的回覆", ParentID: &visible.ID}))
	must(t, w.f.module.DeleteForumEntry(ctx, w.author, gone.ID, 0))
	viewer := w.f.newBuyer(t)
	w.f.blockBuyer(t, viewer, blockedAuthor)
	reply := func(parent uuidT) error {
		_, err := w.f.module.CreateForumEntry(ctx, w.f.asBuyer(viewer), social.ForumInput{StoreID: w.storeID, Body: "回覆", ParentID: &parent})
		return err
	}
	sameRefusal(t, apperr.KindInvalidInput, reply(uuidNew()), map[string]error{
		"已刪除": reply(deleted.ID), "已下架": reply(hidden.ID), "被封鎖者": reply(blocked.ID), "已刪除的回覆": reply(gone.ID),
	})
	must(t, reply(visible.ID))
}

func TestListingRepliesOfAnUnseenCommentLooksMissing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRefusalWorld(t)
	list := func(c social.Caller, post, parent uuidT) error {
		_, err := w.f.module.ListReplies(ctx, c, post, parent, nil, 10)
		return err
	}
	sameRefusal(t, apperr.KindNotFound, list(w.other, w.post.ID, uuidNew()), map[string]error{
		"已刪除而沒有回覆": list(w.other, w.post.ID, w.deleted.ID),
		"已下架而沒有回覆": list(w.other, w.post.ID, w.hidden.ID),
		"別篇":       list(w.other, w.post.ID, w.away.ID),
	})
	sameRefusal(t, apperr.KindNotFound, list(w.other, w.unpublished.ID, uuidNew()), map[string]error{
		"貼文下架": list(w.other, w.unpublished.ID, w.unreadable.ID),
	})
	must(t, list(w.other, w.post.ID, w.visible.ID))

	enter := mustV[social.ForumEntry](t)(w.f.module.CreateForumEntry(ctx, w.author, social.ForumInput{StoreID: w.storeID, Body: "討論"}))
	forum := func(parent uuidT) error {
		_, err := w.f.module.ListForumReplies(ctx, w.other, w.storeID, parent, nil, 10)
		return err
	}
	must(t, forum(enter.ID))
	must(t, w.f.module.DeleteForumEntry(ctx, w.author, enter.ID, 0))
	sameRefusal(t, apperr.KindNotFound, forum(uuidNew()), map[string]error{"討論區已刪除而沒有回覆": forum(enter.ID)})
}

func TestChangingAnUnseenCommentLooksMissing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRefusalWorld(t)
	gone := map[string]uuidT{"已刪除": w.deleted.ID, "已下架": w.hidden.ID, "貼文下架": w.unreadable.ID}
	for name, call := range map[string]func(id uuidT) error{
		"修改": func(id uuidT) error {
			_, err := w.f.module.UpdateComment(ctx, w.other, id, 1, "偷改")
			return err
		},
		"刪除": func(id uuidT) error { return w.f.module.DeleteComment(ctx, w.other, id, 0) },
		"按讚": func(id uuidT) error {
			_, err := w.f.module.LikeComment(ctx, w.other, id)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			hidden := map[string]error{}
			for n, id := range gone {
				hidden[n] = call(id)
			}
			sameRefusal(t, apperr.KindNotFound, call(uuidNew()), hidden)
		})
	}
	if _, err := w.f.module.UpdateComment(ctx, w.other, w.visible.ID, 1, "偷改"); kindOf(err) != apperr.KindPermissionDenied {
		t.Errorf("看得到但不是作者的修改要 permission_denied：%v", err)
	}
	if _, err := w.f.module.UpdateComment(ctx, w.store, w.hidden.ID, 1, "偷改"); kindOf(err) != apperr.KindPermissionDenied {
		t.Errorf("店家改自己貼文下的留言要 permission_denied：%v", err)
	}
	if err := w.f.module.DeleteComment(ctx, w.other, w.visible.ID, 0); kindOf(err) != apperr.KindPermissionDenied {
		t.Errorf("看得到但不能刪要 permission_denied：%v", err)
	}
	must(t, w.f.module.DeleteComment(ctx, w.author, w.deleted.ID, 0))
	must(t, w.f.module.DeleteComment(ctx, w.store, w.deleted.ID, 0))
	must(t, w.f.module.DeleteComment(ctx, w.store, w.hidden.ID, 0))
}

func TestChangingAnUnseenForumEntryLooksMissing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRefusalWorld(t)
	enter := func(body string) social.ForumEntry {
		return mustV[social.ForumEntry](t)(w.f.module.CreateForumEntry(ctx, w.author, social.ForumInput{StoreID: w.storeID, Body: body}))
	}
	visible, deleted, hidden := enter("看得到"), enter("刪掉"), enter("下架")
	must(t, w.f.module.DeleteForumEntry(ctx, w.author, deleted.ID, 0))
	must(t, w.f.hide(ctx, social.Target{Kind: social.TargetForumEntry, ID: hidden.ID}))
	for name, call := range map[string]func(id uuidT) error{
		"修改": func(id uuidT) error {
			_, err := w.f.module.UpdateForumEntry(ctx, w.other, id, 1, "偷改")
			return err
		},
		"刪除": func(id uuidT) error { return w.f.module.DeleteForumEntry(ctx, w.other, id, 0) },
	} {
		t.Run(name, func(t *testing.T) {
			sameRefusal(t, apperr.KindNotFound, call(uuidNew()), map[string]error{"已刪除": call(deleted.ID), "已下架": call(hidden.ID)})
			if err := call(visible.ID); kindOf(err) != apperr.KindPermissionDenied {
				t.Errorf("看得到但不是作者要 permission_denied：%v", err)
			}
		})
	}
	must(t, w.f.module.DeleteForumEntry(ctx, w.author, deleted.ID, 0))
	must(t, w.f.module.DeleteForumEntry(ctx, w.store, hidden.ID, 0))
}

func TestUnlikingACommentNeverTellsWhetherItExists(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRefusalWorld(t)
	otherStore, _ := w.f.exposableStore(t)
	liker := w.f.asBuyer(w.f.newBuyer(t))
	mustV[bool](t)(w.f.module.LikeComment(ctx, liker, w.visible.ID))
	for name, c := range map[string]struct {
		caller social.Caller
		id     uuidT
	}{
		"不存在":       {w.other, uuidNew()},
		"看不到":       {w.other, w.unreadable.ID},
		"沒按過讚":      {w.other, w.visible.ID},
		"別家店看到存在的":  {w.f.asStore(t, otherStore), w.visible.ID},
		"別家店看到不存在的": {w.f.asStore(t, otherStore), uuidNew()},
	} {
		removed, err := w.f.module.UnlikeComment(ctx, c.caller, c.id)
		if err != nil || removed {
			t.Errorf("%s：removed=%v err=%v，要同樣的成功", name, removed, err)
		}
	}
	if !mustV[bool](t)(w.f.module.UnlikeComment(ctx, liker, w.visible.ID)) {
		t.Error("別人的收回讚不能動到這個讚")
	}
}
