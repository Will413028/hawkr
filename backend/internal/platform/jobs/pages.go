package jobs

import (
	"context"
	"log/slog"

	"github.com/riverqueue/river"
)

const pagesStep = "pages"

func WorkPages[C any](ctx context.Context, log *slog.Logger, page func(ctx context.Context, cursor C) (next *C, err error)) error {
	river.ResumableStepCursor(ctx, pagesStep, nil, func(ctx context.Context, cursor C) error {
		next, err := page(ctx, cursor)
		if next == nil {
			return err
		}
		if err != nil {
			log.WarnContext(ctx, "jobs.page_failed", "error", err)
		}
		if err := river.ResumableSetCursor(ctx, *next); err != nil {
			return err
		}
		return river.JobSnooze(0)
	})
	return nil
}
