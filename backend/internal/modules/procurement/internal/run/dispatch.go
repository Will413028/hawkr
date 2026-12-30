package run

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type Executor interface {
	Execute(ctx context.Context, run store.ProcurementAgentRun) error
}

const RunTimeoutLimit = 2 * time.Minute

type Dispatcher struct {
	DB        *db.DB
	Ledger    Ledger
	Executors map[string]Executor
	Logger    *slog.Logger
}

type runWorker struct {
	river.WorkerDefaults[RunArgs]
	d Dispatcher
}

func (w *runWorker) Work(ctx context.Context, job *river.Job[RunArgs]) error {
	return w.d.Run(ctx, job.Args)
}

func (w *runWorker) Timeout(*river.Job[RunArgs]) time.Duration { return RunTimeoutLimit }

func (d Dispatcher) AddWorker(workers *river.Workers) { river.AddWorker(workers, &runWorker{d: d}) }

func (d Dispatcher) Run(ctx context.Context, args RunArgs) error {
	run, err := d.Ledger.Transition(ctx, args.RunID, StatusRunning, "")
	if claimed, err := claimResult(err); err != nil || !claimed {
		return err
	}
	stopped, err := d.Ledger.StopIfRequesterClosed(ctx, run.ID)
	if err != nil {
		return d.settleFailure(context.WithoutCancel(ctx), run, ctx.Err(), err)
	}
	if stopped {
		return nil
	}
	executor, ok := d.Executors[run.RunType]
	if !ok {
		d.logger().ErrorContext(ctx, "procurement：這個 run 類型沒有登記執行者，標為失敗", "run_id", run.ID.String(), "run_type", run.RunType)
		return d.settleFailure(context.WithoutCancel(ctx), run, nil, nil)
	}
	execErr := executor.Execute(ctx, run)
	if execErr == nil || errors.Is(execErr, ErrRunTerminal) {
		return nil
	}
	return d.settleFailure(context.WithoutCancel(ctx), run, ctx.Err(), execErr)
}

func claimResult(err error) (claimed bool, ret error) {
	var invalid *InvalidTransitionError
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, ErrRunTerminal), errors.As(err, &invalid), apperr.KindOf(err) == apperr.KindNotFound:
		return false, nil
	default:
		return false, fmt.Errorf("run：領取：%w", err)
	}
}

func settleOutcome(status, runType string, jobCtxErr, execErr error) outcome {
	switch {
	case status == StatusCancelRequested:
		return outcome{action: actionCancel}
	case jobCtxErr != nil:
		return outcome{action: actionFail, reason: FailureWorkerLost, refund: true}
	default:
		return outcome{action: actionFail, reason: failureReasonOf(execErr, runType), refund: true}
	}
}

type FailureError struct {
	Reason string
	Err    error
}

func (e *FailureError) Error() string { return fmt.Sprintf("run：%s：%v", e.Reason, e.Err) }
func (e *FailureError) Unwrap() error { return e.Err }

func failureReasonOf(execErr error, runType string) string {
	var f *FailureError
	if errors.As(execErr, &f) && knownFailureReason(f.Reason) {
		return f.Reason
	}
	return failureFor(runType)
}

func (d Dispatcher) settleFailure(ctx context.Context, run store.ProcurementAgentRun, jobCtxErr, execErr error) error {
	return d.DB.InTx(ctx, func(ctx context.Context) error {
		cur, err := d.Ledger.lockRun(ctx, run.ID)
		if apperr.KindOf(err) == apperr.KindNotFound {
			return nil
		}
		if err != nil {
			return err
		}
		err = d.Ledger.converge(ctx, run.ID, settleOutcome(cur.Status, run.RunType, jobCtxErr, execErr))
		if errors.Is(err, ErrRunTerminal) {
			return nil
		}
		return err
	})
}

func failureFor(runType string) string {
	if runType == RunTypeCandidateSearch {
		return FailureSearchFailed
	}
	return FailureTurnPipelineErr
}

func (d Dispatcher) logger() *slog.Logger {
	if d.Logger == nil {
		return slog.Default()
	}
	return d.Logger
}
