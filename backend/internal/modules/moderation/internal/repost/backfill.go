package repost

import (
	"context"
	"errors"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

const backfillPageSize = 200

func (s *Service) Backfill(ctx context.Context, args sanction.RepostBackfillArgs) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errors.New("moderation: backfill must run outside a transaction")
	}
	scope, err := s.d.Samples.SampleScope(ctx, args.MeasureID)
	if err != nil || len(scope.Kinds) == 0 {
		return err
	}
	kind := args.ContentKind
	if kind == "" {
		kind = scope.Kinds[0]
	}
	owner, err := s.owner(kind)
	if err != nil {
		return err
	}
	ids, err := owner.ListScreenable(ctx, scope.AccountIDs, args.After, backfillPageSize)
	if err != nil {
		return err
	}
	var matched []uuid.UUID
	for _, id := range ids {
		hit, err := owner.MatchContent(ctx, contentkind.ContentRef{Kind: kind, ID: id}, args.MeasureID)
		if err != nil {
			return err
		}
		if hit.Found {
			matched = append(matched, id)
		}
	}
	next, more := nextPage(args, kind, scope.Kinds, ids)
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		for _, id := range matched {
			if err := s.d.Jobs.Enqueue(ctx, Args{ContentKind: kind, ContentID: id, MeasureID: args.MeasureID}, nil); err != nil {
				return err
			}
		}
		if !more {
			return nil
		}
		return s.d.Jobs.Enqueue(ctx, next, nil)
	})
}

func nextPage(args sanction.RepostBackfillArgs, kind contentkind.Kind, kinds []contentkind.Kind, ids []uuid.UUID) (sanction.RepostBackfillArgs, bool) {
	next := sanction.RepostBackfillArgs{MeasureID: args.MeasureID, ContentKind: kind}
	if len(ids) == backfillPageSize {
		next.After = ids[len(ids)-1]
		return next, true
	}
	after := slices.IndexFunc(kinds, func(k contentkind.Kind) bool { return k > kind })
	if after < 0 {
		return next, false
	}
	next.ContentKind = kinds[after]
	return next, true
}

type backfillWorker struct {
	river.WorkerDefaults[sanction.RepostBackfillArgs]
	service *Service
}

func (w *backfillWorker) Work(ctx context.Context, job *river.Job[sanction.RepostBackfillArgs]) error {
	err := w.service.Backfill(ctx, job.Args)
	if err != nil && isTerminal(err) {
		return river.JobCancel(err)
	}
	return err
}

func (w *backfillWorker) Timeout(*river.Job[sanction.RepostBackfillArgs]) time.Duration {
	return 5 * time.Minute
}
