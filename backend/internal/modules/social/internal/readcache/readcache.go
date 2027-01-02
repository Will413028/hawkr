package readcache

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/revalidate"
)

type Stores interface {
	Store(ctx context.Context, storeID ids.StoreID) (seller.Store, error)
}

const maxPostsPerJob = 200

type Cache struct {
	Jobs   jobs.Enqueuer
	Stores Stores
}

func (c Cache) BustPost(ctx context.Context, postID uuid.UUID, storeID ids.StoreID) error {
	tags := []string{revalidate.PostTag(postID)}
	store, err := c.Stores.Store(ctx, storeID)
	switch {
	case err == nil:
		tags = append(tags, revalidate.StoreTags(store.StoreID, store.StoreCode)...)
	case apperr.KindOf(err) == apperr.KindNotFound:
	default:
		return err
	}
	return c.Jobs.Enqueue(ctx, revalidate.Args{Tags: tags}, nil)
}

func (c Cache) BustStore(ctx context.Context, storeID ids.StoreID) error {
	store, err := c.Stores.Store(ctx, storeID)
	switch {
	case err == nil:
		return c.Jobs.Enqueue(ctx, revalidate.Args{Tags: revalidate.StoreTags(store.StoreID, store.StoreCode)}, nil)
	case apperr.KindOf(err) == apperr.KindNotFound:
		return nil
	default:
		return err
	}
}

func (c Cache) BustPosts(ctx context.Context, postIDs []uuid.UUID) error {
	for len(postIDs) > 0 {
		n := min(len(postIDs), maxPostsPerJob)
		tags := make([]string, n)
		for i, id := range postIDs[:n] {
			tags[i] = revalidate.PostTag(id)
		}
		if err := c.Jobs.Enqueue(ctx, revalidate.Args{Tags: tags}, nil); err != nil {
			return err
		}
		postIDs = postIDs[n:]
	}
	return nil
}
