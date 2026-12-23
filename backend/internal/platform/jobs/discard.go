package jobs

import (
	"context"
	"log/slog"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
)

type discardHandler struct {
	log *slog.Logger
}

func (h discardHandler) HandleError(ctx context.Context, job *rivertype.JobRow, err error) *river.ErrorHandlerResult {
	h.report(ctx, job, err)
	return nil
}

func (h discardHandler) HandlePanic(ctx context.Context, job *rivertype.JobRow, panicVal any, _ string) *river.ErrorHandlerResult {
	h.report(ctx, job, panicVal)
	return nil
}

func (h discardHandler) report(ctx context.Context, job *rivertype.JobRow, cause any) {
	if job.Attempt < job.MaxAttempts {
		return
	}
	h.log.ErrorContext(ctx, "jobs.job_discarded",
		"job_kind", job.Kind,
		"job_id", job.ID,
		"attempt", job.Attempt,
		"max_attempts", job.MaxAttempts,
		"error", cause,
	)
}
