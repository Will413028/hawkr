package moderation

import (
	"context"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/repost"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

type RepostArgs = repost.Args

type RepostQueue struct{ queue *repost.Queue }

func NewRepostQueue(j *jobs.Client) *RepostQueue {
	required.Deps("moderation.NewRepostQueue", map[string]bool{"Jobs": j == nil})
	return &RepostQueue{queue: repost.NewQueue(j)}
}

func (q *RepostQueue) OnProductContentChanged(ctx context.Context, e catalog.ProductContentChanged) error {
	return q.queue.OnProductContentChanged(ctx, e)
}

func (q *RepostQueue) OnPostContentChanged(ctx context.Context, e social.PostContentChanged) error {
	return q.queue.OnPostContentChanged(ctx, e)
}

type RepostDeps struct {
	DB      *db.DB
	Catalog *catalog.Module
	Social  *social.Module
	Seller  *seller.Module
}

type Repost struct{ service *repost.Service }

func NewRepost(d RepostDeps) *Repost {
	required.Deps("moderation.NewRepost", map[string]bool{"DB": d.DB == nil, "Catalog": d.Catalog == nil, "Social": d.Social == nil, "Seller": d.Seller == nil})
	return &Repost{service: repost.New(repost.Deps{
		DB: d.DB, Seller: d.Seller,
		Owners: map[contentkind.Kind]repost.Owner{contentkind.Product: d.Catalog, contentkind.Post: d.Social},
	})}
}

func (r *Repost) Screen(ctx context.Context, args RepostArgs) error {
	return r.service.Screen(ctx, args)
}

func (r *Repost) AddWorkers(workers *river.Workers) { repost.AddWorkers(workers, r.service) }
