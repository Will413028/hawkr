package jobs

import (
	"context"
	"log/slog"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
)

const pagesStep = "pages"

func WorkPages[C any](ctx context.Context, log *slog.Logger, job *rivertype.JobRow, page func(ctx context.Context, cursor C) (next *C, err error)) error {
	river.ResumableStepCursor(ctx, pagesStep, nil, func(ctx context.Context, cursor C) error {
		next, err := page(ctx, cursor)
		if next == nil {
			return err
		}
		if err != nil {
			log.ErrorContext(ctx, "jobs.page_failed", "job_kind", job.Kind, "job_id", job.ID, "error", err)
		}
		if err := river.ResumableSetCursor(ctx, *next); err != nil {
			return err
		}
		return river.JobSnooze(0)
	})
	return nil
}
