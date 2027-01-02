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

func (r Rows) entryByID(ctx context.Context, id uuid.UUID) (store.SocialForumEntry, bool, error) {
	row, err := r.q(ctx).GetForumEntry(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.SocialForumEntry{}, false, nil
	}
	if err != nil {
		return store.SocialForumEntry{}, false, fmt.Errorf("social：讀取討論區留言 %s：%w", id, err)
	}
	return row, true, nil
}

func (r Rows) lockedEntry(ctx context.Context, id uuid.UUID) (store.SocialForumEntry, bool, error) {
	row, err := r.q(ctx).LockForumEntry(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.SocialForumEntry{}, false, nil
	}
	if err != nil {
		return store.SocialForumEntry{}, false, fmt.Errorf("social：鎖定討論區留言 %s：%w", id, err)
	}
	return row, true, nil
}

func (r Rows) entryIsReadable(ctx context.Context, c model.Caller, id uuid.UUID, storeID ids.StoreID, now time.Time) (bool, error) {
	ok, err := r.found(ctx, reads.ReadableForumEntry(id, now, actor.ViewerFor(c, storeID)))
	if err != nil {
		return false, fmt.Errorf("social：讀取討論區留言 %s：%w", id, err)
	}
	return ok, nil
}

func (r Rows) ReadableForumEntry(ctx context.Context, c model.Caller, id uuid.UUID, now time.Time) (store.SocialForumEntry, bool, error) {
	row, ok, err := r.entryByID(ctx, id)
	if err != nil || !ok {
		return store.SocialForumEntry{}, false, err
	}
	ok, err = r.entryIsReadable(ctx, c, id, row.StoreID, now)
	if err != nil || !ok {
		return store.SocialForumEntry{}, false, err
	}
	return row, true, nil
}

func (r Rows) EditableForumEntry(ctx context.Context, c model.Caller, id uuid.UUID, now time.Time, refuse Refusal, authorize func(author model.Actor, storeID ids.StoreID) error) (store.SocialForumEntry, error) {
	pre, ok, err := r.entryByID(ctx, id)
	if err != nil {
		return store.SocialForumEntry{}, err
	}
	if !ok || pre.DeletedAt != nil {
		return store.SocialForumEntry{}, refuse.NotFound
	}
	author := model.ActorFrom(pre.ActorKind, pre.ActorID)
	if !c.IsAuthor(author) {
		visible := c.OwnsStore(pre.StoreID)
		if !visible {
			if visible, err = r.entryIsReadable(ctx, c, id, pre.StoreID, now); err != nil {
				return store.SocialForumEntry{}, err
			}
		}
		if visible {
			return store.SocialForumEntry{}, refuse.Denied
		}
		return store.SocialForumEntry{}, refuse.NotFound
	}
	if err := authorize(author, pre.StoreID); err != nil {
		return store.SocialForumEntry{}, err
	}
	row, ok, err := r.lockedEntry(ctx, id)
	if err != nil {
		return store.SocialForumEntry{}, err
	}
	if !ok || row.DeletedAt != nil {
		return store.SocialForumEntry{}, refuse.NotFound
	}
	return row, nil
}

func (r Rows) RemovableForumEntry(ctx context.Context, c model.Caller, id uuid.UUID, now time.Time, refuse Refusal) (store.SocialForumEntry, error) {
	row, ok, err := r.lockedEntry(ctx, id)
	if err != nil {
		return store.SocialForumEntry{}, err
	}
	if !ok {
		return store.SocialForumEntry{}, refuse.NotFound
	}
	if c.IsAuthor(model.ActorFrom(row.ActorKind, row.ActorID)) || c.OwnsStore(row.StoreID) {
		return row, nil
	}
	visible, err := r.entryIsReadable(ctx, c, id, row.StoreID, now)
	if err != nil {
		return store.SocialForumEntry{}, err
	}
	if visible {
		return store.SocialForumEntry{}, refuse.Denied
	}
	return store.SocialForumEntry{}, refuse.NotFound
}
