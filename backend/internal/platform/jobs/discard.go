package jobs

import (
	"context"
	"errors"
	"log/slog"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Will413028/hawkr/backend/internal/platform/logging"
)

func jobContext(ctx context.Context, job *rivertype.JobRow) context.Context {
	return logging.WithJob(ctx, logging.Job{ID: job.ID, Kind: job.Kind, Attempt: job.Attempt})
}

type jobLogging struct {
	river.MiddlewareDefaults
	log *slog.Logger
}

func (m jobLogging) Work(ctx context.Context, job *rivertype.JobRow, doInner func(context.Context) error) error {
	ctx = jobContext(ctx, job)
	err := doInner(ctx)
	var cancelled *rivertype.JobCancelError
	if errors.As(err, &cancelled) {
		m.log.ErrorContext(ctx, "jobs.job_cancelled", "error", err)
	}
	return err
}

type discardHandler struct {
	log *slog.Logger
}

func (h discardHandler) HandleError(ctx context.Context, job *rivertype.JobRow, err error) *river.ErrorHandlerResult {
	h.report(jobContext(ctx, job), job, err)
	return nil
}

func (h discardHandler) HandlePanic(ctx context.Context, job *rivertype.JobRow, panicVal any, trace string) *river.ErrorHandlerResult {
	h.report(jobContext(ctx, job), job, panicVal, slog.String("stack", trace))
	return nil
}

func (h discardHandler) report(ctx context.Context, job *rivertype.JobRow, cause any, extra ...slog.Attr) {
	attrs := append([]slog.Attr{slog.Int("max_attempts", job.MaxAttempts), slog.Any("error", cause)}, extra...)
	if job.Attempt >= job.MaxAttempts {
		h.log.LogAttrs(ctx, slog.LevelError, "jobs.job_discarded", attrs...)
		return
	}
	h.log.LogAttrs(ctx, slog.LevelWarn, "jobs.job_failed", attrs...)
}
