//go:build integration

package social_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func wantBuyerRestricted(t *testing.T, name string, err error) {
	t.Helper()
	var e *apperr.Error
	if !errors.As(err, &e) || e.Kind() != apperr.KindPermissionDenied || e.Reason != apperr.ReasonBuyerRestricted {
		t.Fatalf("%s：%v，預期 BUYER_RESTRICTED", name, err)
	}
}

func TestRestrictedBuyerCannotInteractButItsStoreCan(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	otherStore, _ := f.exposableStore(t)
	ownStore, _ := f.exposableStore(t)
	b := f.newBuyer(t)
	store := f.store(t, ownStore)
	caller := social.Caller{BuyerID: b.BuyerID, Store: &store}
	post := f.publishedPost(t, otherStore, "別家店")
	own := f.publishedPost(t, ownStore, "自己的店")
	comment := mustV[social.Comment](t)(f.module.CreateComment(ctx, caller, social.CommentInput{PostID: post.ID, Body: "先前的留言"}))
	entry := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, caller, social.ForumInput{StoreID: otherStore, Body: "先前的討論"}))
	mustV[bool](t)(f.module.LikePost(ctx, b.BuyerID, post.ID))
	mustV[bool](t)(f.module.LikeComment(ctx, caller, comment.ID))

	restrictionID := ids.New[ids.MeasureID](uuid.New)
	must(t, f.buyers.RestrictBuyer(ctx, buyer.RestrictInput{MeasureID: restrictionID, BuyerID: b.BuyerID, At: time.Now()}))

	_, err := f.module.CreateComment(ctx, caller, social.CommentInput{PostID: post.ID, Body: "新留言"})
	wantBuyerRestricted(t, "留言", err)
	_, err = f.module.UpdateComment(ctx, caller, comment.ID, comment.Version, "改過")
	wantBuyerRestricted(t, "編輯留言", err)
	_, err = f.module.CreateForumEntry(ctx, caller, social.ForumInput{StoreID: otherStore, Body: "新討論"})
	wantBuyerRestricted(t, "討論區", err)
	_, err = f.module.UpdateForumEntry(ctx, caller, entry.ID, entry.Version, "改過")
	wantBuyerRestricted(t, "編輯討論區", err)
	_, err = f.module.LikePost(ctx, b.BuyerID, post.ID)
	wantBuyerRestricted(t, "按讚貼文", err)
	_, err = f.module.LikeComment(ctx, caller, comment.ID)
	wantBuyerRestricted(t, "按讚留言", err)
	_, err = f.module.RecordShare(ctx, b.BuyerID, post.ID)
	wantBuyerRestricted(t, "分享", err)

	if _, err := f.module.CreateComment(ctx, caller, social.CommentInput{PostID: own.ID, Body: "店家回留言"}); err != nil {
		t.Fatalf("以店家身分留言要照常：%v", err)
	}
	if _, err := f.module.CreateForumEntry(ctx, caller, social.ForumInput{StoreID: ownStore, Body: "店家發言"}); err != nil {
		t.Fatalf("以店家身分在討論區發言要照常：%v", err)
	}
	if removed, err := f.module.UnlikePost(ctx, b.BuyerID, post.ID); err != nil || !removed {
		t.Fatalf("取消讚要照常：%v %v", removed, err)
	}
	if _, err := f.module.UnlikeComment(ctx, caller, comment.ID); err != nil {
		t.Fatalf("取消留言的讚要照常：%v", err)
	}
	if err := f.module.DeleteComment(ctx, caller, comment.ID, 0); err != nil {
		t.Fatalf("刪留言要照常：%v", err)
	}
	if err := f.module.DeleteForumEntry(ctx, caller, entry.ID, 0); err != nil {
		t.Fatalf("刪討論區留言要照常：%v", err)
	}

	must(t, f.buyers.LiftRestriction(ctx, b.BuyerID, restrictionID, time.Now()))
	if _, err := f.module.CreateComment(ctx, caller, social.CommentInput{PostID: post.ID, Body: "解除後"}); err != nil {
		t.Fatalf("解除後下一個請求就生效：%v", err)
	}
}
