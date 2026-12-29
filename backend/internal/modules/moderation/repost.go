package moderation

import (
	"context"
	"log/slog"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/repost"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

type RepostArgs = repost.Args

type RepostBackfillArgs = sanction.RepostBackfillArgs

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
	DB           *db.DB
	Jobs         *jobs.Client
	Catalog      *catalog.Module
	Social       *social.Module
	ContentMatch *contentmatch.Module
	Sanctions    *Sanctions
	Logger       *slog.Logger
}

type Repost struct{ service *repost.Service }

func NewRepost(d RepostDeps) *Repost {
	required.Deps("moderation.NewRepost", map[string]bool{"DB": d.DB == nil, "Jobs": d.Jobs == nil, "Catalog": d.Catalog == nil, "Social": d.Social == nil, "ContentMatch": d.ContentMatch == nil, "Sanctions": d.Sanctions == nil, "Logger": d.Logger == nil})
	return &Repost{service: repost.New(repost.Deps{
		DB: d.DB, Jobs: d.Jobs, Logger: d.Logger, Samples: d.ContentMatch, Measures: d.Sanctions.measure,
		Owners: map[contentkind.Kind]repost.Owner{contentkind.Product: d.Catalog, contentkind.Post: d.Social},
	})}
}

func (r *Repost) Screen(ctx context.Context, args RepostArgs) error {
	return r.service.Screen(ctx, args)
}

func (r *Repost) Backfill(ctx context.Context, args RepostBackfillArgs) error {
	return r.service.Backfill(ctx, args)
}

func (r *Repost) Reassess(ctx context.Context, args ContentReassessArgs) error {
	return r.service.Reassess(ctx, args)
}

func (r *Repost) Rematch(ctx context.Context, args ContentRematchArgs) error {
	return r.service.Rematch(ctx, args)
}

func (r *Repost) AddWorkers(workers *river.Workers) { repost.AddWorkers(workers, r.service) }
