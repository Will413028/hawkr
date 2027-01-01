package repost

import (
	"context"
	"errors"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

const rematchPageSize = 50

func (s *Service) Rematch(ctx context.Context, args sanction.ContentRematchArgs) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errors.New("moderation: rematch must run outside a transaction")
	}
	disabled, err := s.d.Measures.DisabledSamples(ctx, args.CorrectionID)
	if err != nil || len(disabled) == 0 {
		return err
	}
	contents, err := s.d.Samples.ContentsAffectedBy(ctx, disabled, contentkind.ContentRef{Kind: args.AfterKind, ID: args.AfterID}, rematchPageSize)
	if err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		for _, content := range contents {
			job := sanction.ContentReassessArgs{CorrectionID: args.CorrectionID, ContentKind: content.Kind, ContentID: content.ID}
			if err := s.d.Jobs.Enqueue(ctx, job, nil); err != nil {
				return err
			}
		}
		if len(contents) < rematchPageSize {
			return nil
		}
		last := contents[len(contents)-1]
		return s.d.Jobs.Enqueue(ctx, sanction.ContentRematchArgs{CorrectionID: args.CorrectionID, AfterKind: last.Kind, AfterID: last.ID}, nil)
	})
}

func (s *Service) Reassess(ctx context.Context, args sanction.ContentReassessArgs) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errors.New("moderation: reassess must run outside a transaction")
	}
	return s.d.Measures.ReassessContent(ctx, contentkind.ContentRef{Kind: args.ContentKind, ID: args.ContentID}, args.CorrectionID)
}

type rematchWorker struct {
	river.WorkerDefaults[sanction.ContentRematchArgs]
	service *Service
}

func (w *rematchWorker) Work(ctx context.Context, job *river.Job[sanction.ContentRematchArgs]) error {
	err := w.service.Rematch(ctx, job.Args)
	return w.service.outcome(ctx, err, job.Attempt >= job.MaxAttempts, func(err error) {
		w.service.d.Logger.ErrorContext(ctx, "moderation.repost_rematch_failing", "correction_id", job.Args.CorrectionID, "error", err)
	})
}

func (w *rematchWorker) Timeout(*river.Job[sanction.ContentRematchArgs]) time.Duration {
	return 2 * time.Minute
}

type reassessWorker struct {
	river.WorkerDefaults[sanction.ContentReassessArgs]
	service *Service
}

func (w *reassessWorker) Work(ctx context.Context, job *river.Job[sanction.ContentReassessArgs]) error {
	err := w.service.Reassess(ctx, job.Args)
	return w.service.outcome(ctx, err, job.Attempt >= job.MaxAttempts, func(err error) {
		w.service.d.Logger.ErrorContext(ctx, "moderation.repost_reassess_failing", "correction_id", job.Args.CorrectionID, "content_kind", job.Args.ContentKind, "content_id", job.Args.ContentID, "error", err)
	})
}

func (w *reassessWorker) Timeout(*river.Job[sanction.ContentReassessArgs]) time.Duration {
	return 2 * time.Minute
}
