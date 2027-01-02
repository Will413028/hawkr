package run

import (
	"context"
	"fmt"

	"github.com/riverqueue/river/rivertype"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	DispositionRequested        = "REQUESTED"
	DispositionAlreadyCancelled = "ALREADY_CANCELLED"
	DispositionAlreadyTerminal  = "ALREADY_TERMINAL"
)

type Canceller struct {
	DB     *db.DB
	Ledger Ledger
	Jobs   JobQueue
}

type CancelOutcome struct {
	Status      string
	Disposition string
}

func (c Canceller) Cancel(ctx context.Context, buyerID ids.BuyerID, runID ids.AgentRunID) (CancelOutcome, error) {
	var out CancelOutcome
	err := c.DB.InTx(ctx, func(ctx context.Context) error {
		var err error
		out, err = c.cancelLocked(ctx, buyerID, runID)
		return err
	})
	return out, err
}

func (c Canceller) CancelAllOfRequest(ctx context.Context, buyerID ids.BuyerID, requestID ids.ProcurementRequestID) error {
	ids, err := store.New(c.DB.Conn(ctx)).ListUnfinishedRunIDsByRequest(ctx, store.ListUnfinishedRunIDsByRequestParams{RequestID: requestID, BuyerID: buyerID})
	if err != nil {
		return fmt.Errorf("run：列出需求還沒結束的 run：%w", err)
	}
	for _, id := range ids {
		if _, err := c.cancelLocked(ctx, buyerID, id); err != nil {
			return fmt.Errorf("run：取消 run %s：%w", id, err)
		}
	}
	return nil
}

func (c Canceller) CancelAllOfBuyer(ctx context.Context, buyerID ids.BuyerID) error {
	ids, err := store.New(c.DB.Conn(ctx)).ListBuyerUnfinishedRunIDs(ctx, buyerID)
	if err != nil {
		return fmt.Errorf("run：列出買家還沒結束的 run：%w", err)
	}
	for _, id := range ids {
		if _, err := c.cancelLocked(ctx, buyerID, id); err != nil {
			return fmt.Errorf("run：取消 run %s：%w", id, err)
		}
	}
	return nil
}

func (c Canceller) cancelLocked(ctx context.Context, buyerID ids.BuyerID, runID ids.AgentRunID) (CancelOutcome, error) {
	r, err := c.Ledger.lockRun(ctx, runID)
	if err != nil {
		return CancelOutcome{}, err
	}
	if r.BuyerID != buyerID {
		return CancelOutcome{}, apperr.ForUser(apperr.KindNotFound, proctext.ErrorRunNotFound(uitext.LocaleFrom(ctx)))
	}
	var out CancelOutcome
	switch r.Status {
	case StatusCancelled:
		out = CancelOutcome{Status: r.Status, Disposition: DispositionAlreadyCancelled}
	case StatusWaitingForInput:
		if err := cancelWaiting(ctx, c.DB, c.Ledger, c.Jobs, r.ID); err != nil {
			return CancelOutcome{}, err
		}
		out = CancelOutcome{Status: StatusCancelled, Disposition: DispositionRequested}
	case StatusQueued, StatusRunning, StatusCancelRequested:
		if err := c.request(ctx, r, &out); err != nil {
			return CancelOutcome{}, err
		}
	default:
		out = CancelOutcome{Status: r.Status, Disposition: DispositionAlreadyTerminal}
	}
	return out, nil
}

func (c Canceller) request(ctx context.Context, r store.ProcurementAgentRun, out *CancelOutcome) error {
	status, err := requestCancel(ctx, c.Ledger, c.Jobs, r)
	if err != nil {
		return err
	}
	*out = CancelOutcome{Status: status, Disposition: DispositionRequested}
	return nil
}

func requestCancel(ctx context.Context, l Ledger, jobs JobQueue, r store.ProcurementAgentRun) (string, error) {
	if r.JobID == nil {
		return "", fmt.Errorf("run：%s 沒有 job，無法取消", r.ID)
	}
	state, found, err := jobs.CancelJob(ctx, *r.JobID)
	if err != nil {
		return "", err
	}
	if !found {
		o := decide(r, "", false)
		if err := l.converge(ctx, r.ID, o); err != nil {
			return "", err
		}
		if o.action == actionCancel {
			return StatusCancelled, nil
		}
		return StatusFailed, nil
	}
	if r.Status != StatusCancelRequested {
		if _, err := l.Transition(ctx, r.ID, StatusCancelRequested, ""); err != nil {
			return "", err
		}
	}
	if jobCancelledBeforeStart(state) {
		if _, err := l.Transition(ctx, r.ID, StatusCancelled, ""); err != nil {
			return "", err
		}
		return StatusCancelled, nil
	}
	return StatusCancelRequested, nil
}

func cancelWaiting(ctx context.Context, d *db.DB, l Ledger, jobs JobQueue, runID ids.AgentRunID) error {
	if _, err := l.Transition(ctx, runID, StatusCancelled, ""); err != nil {
		return err
	}
	answers, err := store.New(d.Conn(ctx)).LockInProgressAnswerRuns(ctx, runID)
	if err != nil {
		return fmt.Errorf("run：列出進行中的回答 run：%w", err)
	}
	for _, a := range answers {
		if _, err := requestCancel(ctx, l, jobs, a); err != nil {
			return fmt.Errorf("run：取消回答 run %s：%w", a.ID, err)
		}
	}
	return nil
}

func jobCancelledBeforeStart(state rivertype.JobState) bool {
	return state == rivertype.JobStateCancelled
}
