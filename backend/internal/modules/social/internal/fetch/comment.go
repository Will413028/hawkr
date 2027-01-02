package fetch

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/actor"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/reads"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (r Rows) commentByID(ctx context.Context, id uuid.UUID) (store.GetCommentRow, bool, error) {
	row, err := r.q(ctx).GetComment(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.GetCommentRow{}, false, nil
	}
	if err != nil {
		return store.GetCommentRow{}, false, fmt.Errorf("social：讀取留言 %s：%w", id, err)
	}
	return row, true, nil
}

func (r Rows) lockedComment(ctx context.Context, id uuid.UUID) (store.LockCommentRow, bool, error) {
	row, err := r.q(ctx).LockComment(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.LockCommentRow{}, false, nil
	}
	if err != nil {
		return store.LockCommentRow{}, false, fmt.Errorf("social：鎖定留言 %s：%w", id, err)
	}
	return row, true, nil
}

func (r Rows) commentIsReadable(ctx context.Context, c model.Caller, id uuid.UUID, postStore ids.StoreID, now time.Time) (bool, error) {
	ok, err := r.found(ctx, reads.ReadableCommentPost(id, now, actor.ViewerFor(c, postStore)))
	if err != nil {
		return false, fmt.Errorf("social：讀取留言 %s：%w", id, err)
	}
	return ok, nil
}

func (r Rows) ReadableComment(ctx context.Context, c model.Caller, id uuid.UUID, now time.Time) (store.GetCommentRow, bool, error) {
	row, ok, err := r.commentByID(ctx, id)
	if err != nil || !ok {
		return store.GetCommentRow{}, false, err
	}
	ok, err = r.commentIsReadable(ctx, c, id, row.PostStoreID, now)
	if err != nil || !ok {
		return store.GetCommentRow{}, false, err
	}
	return row, true, nil
}

func (r Rows) CommentStore(ctx context.Context, id uuid.UUID) (ids.StoreID, bool, error) {
	row, ok, err := r.commentByID(ctx, id)
	return row.PostStoreID, ok, err
}

func (r Rows) ReplyTargetComment(ctx context.Context, c model.Caller, id, postID, threadID uuid.UUID, postStore ids.StoreID) (store.SocialComment, bool, error) {
	ok, err := r.flag(ctx, reads.ReplyTargetIsReadable(id, postID, threadID, actor.ViewerFor(c, postStore)))
	if err != nil {
		return store.SocialComment{}, false, fmt.Errorf("social：讀取留言 %s：%w", id, err)
	}
	if !ok {
		return store.SocialComment{}, false, nil
	}
	row, ok, err := r.commentByID(ctx, id)
	return row.SocialComment, ok, err
}

func (r Rows) ListedCommentThread(ctx context.Context, c model.Caller, postID, id uuid.UUID, postStore ids.StoreID) (bool, error) {
	ok, err := r.flag(ctx, reads.CommentThreadIsListed(postID, id, actor.ViewerFor(c, postStore)))
	if err != nil {
		return false, fmt.Errorf("social：讀取留言 %s：%w", id, err)
	}
	return ok, nil
}

func (r Rows) EditableComment(ctx context.Context, c model.Caller, id uuid.UUID, now time.Time, refuse Refusal, authorize func(author model.Actor, postStore ids.StoreID) error) (store.SocialComment, ids.StoreID, error) {
	pre, ok, err := r.commentByID(ctx, id)
	if err != nil {
		return store.SocialComment{}, ids.StoreID{}, err
	}
	if !ok || pre.SocialComment.DeletedAt != nil {
		return store.SocialComment{}, ids.StoreID{}, refuse.NotFound
	}
	author := model.ActorFrom(pre.SocialComment.ActorKind, pre.SocialComment.ActorID)
	if !c.IsAuthor(author) {
		visible := c.OwnsStore(pre.PostStoreID)
		if !visible {
			if visible, err = r.commentIsReadable(ctx, c, id, pre.PostStoreID, now); err != nil {
				return store.SocialComment{}, ids.StoreID{}, err
			}
		}
		if visible {
			return store.SocialComment{}, ids.StoreID{}, refuse.Denied
		}
		return store.SocialComment{}, ids.StoreID{}, refuse.NotFound
	}
	if err := authorize(author, pre.PostStoreID); err != nil {
		return store.SocialComment{}, ids.StoreID{}, err
	}
	row, ok, err := r.lockedComment(ctx, id)
	if err != nil {
		return store.SocialComment{}, ids.StoreID{}, err
	}
	if !ok || row.SocialComment.DeletedAt != nil {
		return store.SocialComment{}, ids.StoreID{}, refuse.NotFound
	}
	return row.SocialComment, row.PostStoreID, nil
}

func (r Rows) RemovableComment(ctx context.Context, c model.Caller, id uuid.UUID, now time.Time, refuse Refusal) (store.SocialComment, ids.StoreID, error) {
	row, ok, err := r.lockedComment(ctx, id)
	if err != nil {
		return store.SocialComment{}, ids.StoreID{}, err
	}
	if !ok {
		return store.SocialComment{}, ids.StoreID{}, refuse.NotFound
	}
	if c.IsAuthor(model.ActorFrom(row.SocialComment.ActorKind, row.SocialComment.ActorID)) || c.OwnsStore(row.PostStoreID) {
		return row.SocialComment, row.PostStoreID, nil
	}
	visible, err := r.commentIsReadable(ctx, c, id, row.PostStoreID, now)
	if err != nil {
		return store.SocialComment{}, ids.StoreID{}, err
	}
	if visible {
		return store.SocialComment{}, ids.StoreID{}, refuse.Denied
	}
	return store.SocialComment{}, ids.StoreID{}, refuse.NotFound
}
