package repost

import (
	"context"
	"errors"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type Args = sanction.RepostScreenArgs

type Queue struct{ jobs jobs.Enqueuer }

func NewQueue(j jobs.Enqueuer) *Queue { return &Queue{jobs: j} }

func (q *Queue) OnProductContentChanged(ctx context.Context, e catalog.ProductContentChanged) error {
	return q.enqueue(ctx, Args{ContentKind: contentkind.Product, ContentID: e.ProductID.UUID()})
}

func (q *Queue) OnPostContentChanged(ctx context.Context, e social.PostContentChanged) error {
	return q.enqueue(ctx, Args{ContentKind: contentkind.Post, ContentID: e.PostID})
}

func (q *Queue) enqueue(ctx context.Context, args Args) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("moderation: screen job must be enqueued in the content write transaction")
	}
	return q.jobs.Enqueue(ctx, args, nil)
}
