package run

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	EventRunAccepted = "run_accepted"
	EventFinished    = "finished"
	EventTurnResult  = "turn_result"
)

const (
	FailureWorkerLost       = "WORKER_LOST"
	FailureSearchFailed     = "SEARCH_FAILED"
	FailureTurnPipelineErr  = "TURN_PIPELINE_ERROR"
	FailureModelUnavailable = "MODEL_UNAVAILABLE"

	FailureItemCategoryUnavailable = "ITEM_CATEGORY_UNAVAILABLE"

	FailureAnswerRejected   = "ANSWER_REJECTED"
	notifyChannel           = "procurement_run"
	protoStatusPrefix       = "RUN_STATUS_"
	protoFailureReasonPrefx = "RUN_FAILURE_REASON_"
)

const (
	RunTypeTurn            = "TURN"
	RunTypeCandidateSearch = "CANDIDATE_SEARCH"
	RunTypeResume          = "CLARIFICATION_RESUME"
)

func ChargesQuota(runType string) bool { return runType == RunTypeTurn }

func IsTerminalEvent(eventType string) bool {
	return eventType == EventFinished
}

type Event struct {
	Seq        int64
	Type       string
	Payload    []byte
	OccurredAt time.Time
}

func Cursor(seq int64) string {
	if seq <= 0 {
		return ""
	}
	return fmt.Sprintf("%d", seq)
}

type Ledger struct {
	DB  *db.DB
	Now func() time.Time
}

func (l Ledger) Append(ctx context.Context, runID ids.AgentRunID, eventType string, payload []byte) (int64, error) {
	if IsTerminalEvent(eventType) {
		return 0, fmt.Errorf("run：%s 事件只能隨終態轉換寫入", eventType)
	}
	var seq int64
	err := l.DB.InTx(ctx, func(ctx context.Context) error {
		var err error
		seq, err = l.append(ctx, runID, eventType, payload, activeStatuses())
		return err
	})
	return seq, err
}

func (l Ledger) append(ctx context.Context, runID ids.AgentRunID, eventType string, payload []byte, statuses []string) (int64, error) {
	q := store.New(l.DB.Conn(ctx))
	now := l.Now()
	seq, err := q.NextRunSeq(ctx, store.NextRunSeqParams{ID: runID, Now: now, Statuses: statuses})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, l.missingOrTerminal(ctx, q, runID)
	}
	if err != nil {
		return 0, fmt.Errorf("run：配發事件序號：%w", err)
	}
	if err := q.InsertRunEvent(ctx, store.InsertRunEventParams{RunID: runID, Seq: seq, EventType: eventType, Payload: payload, Now: now}); err != nil {
		return 0, fmt.Errorf("run：寫入事件：%w", err)
	}
	if err := q.NotifyRun(ctx, runID.String()); err != nil {
		return 0, fmt.Errorf("run：喚醒訂閱者：%w", err)
	}
	return seq, nil
}

func (l Ledger) missingOrTerminal(ctx context.Context, q *store.Queries, runID ids.AgentRunID) error {
	r, err := q.GetRun(ctx, runID)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ForUser(apperr.KindNotFound, proctext.ErrorRunNotFound(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return fmt.Errorf("run：讀取 run：%w", err)
	}
	if IsTerminal(r.Status) {
		return ErrRunTerminal
	}
	return fmt.Errorf("run：狀態 %s 不接受寫入", r.Status)
}

func (l Ledger) Transition(ctx context.Context, runID ids.AgentRunID, to, failureReason string) (store.ProcurementAgentRun, error) {
	if to == StatusWaitingForInput {
		return store.ProcurementAgentRun{}, fmt.Errorf("run：%s 只能經 Ledger.Interrupt 轉入", to)
	}
	return l.commitTransition(ctx, runID, to, failureReason, publicFrom(to))
}

func (l Ledger) commitTransition(ctx context.Context, runID ids.AgentRunID, to, failureReason string, from []string) (store.ProcurementAgentRun, error) {
	var out store.ProcurementAgentRun
	err := l.DB.InTx(ctx, func(ctx context.Context) error {
		if err := l.lockAskingOf(ctx, runID); err != nil {
			return err
		}
		r, err := l.transition(ctx, runID, to, failureReason, from)
		if err != nil {
			return err
		}
		out = r
		if r.InterruptID != nil && (to == StatusSucceeded || to == StatusWaitingForInput) {
			return l.commitAnswer(ctx, *r.InterruptID)
		}
		return nil
	})
	return out, err
}

func (l Ledger) LockAskingOf(ctx context.Context, runID ids.AgentRunID) error {
	return l.lockAskingOf(ctx, runID)
}

func (l Ledger) lockAskingOf(ctx context.Context, runID ids.AgentRunID) error {
	q := store.New(l.DB.Conn(ctx))
	r, err := q.GetRun(ctx, runID)
	if err != nil {
		return lockErr(uitext.LocaleFrom(ctx), err, "讀取 run")
	}
	if r.InterruptID == nil {
		return nil
	}
	irq, err := q.GetInterrupt(ctx, *r.InterruptID)
	if err != nil {
		return lockErr(uitext.LocaleFrom(ctx), err, "讀取被回答的中斷")
	}
	if _, err := q.LockRun(ctx, irq.RunID); err != nil {
		return lockErr(uitext.LocaleFrom(ctx), err, "鎖提問的 run")
	}
	if _, err := q.LockInterrupt(ctx, irq.ID); err != nil {
		return lockErr(uitext.LocaleFrom(ctx), err, "鎖被回答的中斷")
	}
	return nil
}

func (l Ledger) lockRun(ctx context.Context, runID ids.AgentRunID) (store.ProcurementAgentRun, error) {
	if err := l.lockAskingOf(ctx, runID); err != nil {
		return store.ProcurementAgentRun{}, err
	}
	r, err := store.New(l.DB.Conn(ctx)).LockRun(ctx, runID)
	if err != nil {
		return store.ProcurementAgentRun{}, lockErr(uitext.LocaleFrom(ctx), err, "鎖 run")
	}
	return r, nil
}

func lockErr(l uitext.Locale, err error, what string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ForUser(apperr.KindNotFound, proctext.ErrorRunNotFound(l))
	}
	return fmt.Errorf("run：%s：%w", what, err)
}

func (l Ledger) transition(ctx context.Context, runID ids.AgentRunID, to, failureReason string, from []string) (store.ProcurementAgentRun, error) {
	if err := checkTarget(to, failureReason); err != nil {
		return store.ProcurementAgentRun{}, err
	}
	var out store.ProcurementAgentRun
	err := l.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(l.DB.Conn(ctx))
		var reason *string
		if failureReason != "" {
			reason = &failureReason
		}
		terminal := IsTerminal(to)
		now := l.Now()
		r, err := q.TransitionRun(ctx, store.TransitionRunParams{
			ID: runID, ToStatus: to, FailureReason: reason, Terminal: terminal, FromStatuses: from, Now: now,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return l.rejectedTransition(ctx, q, runID, to)
		}
		if err != nil {
			return fmt.Errorf("run：轉換狀態：%w", err)
		}
		out = r
		if to == StatusCancelled {
			if _, err := q.CancelInterruptsOfRun(ctx, store.CancelInterruptsOfRunParams{RunID: runID, Now: &now}); err != nil {
				return fmt.Errorf("run：取消中斷：%w", err)
			}
		}
		if !terminal {
			return nil
		}
		payload, err := finishedPayload(to, failureReason)
		if err != nil {
			return err
		}
		_, err = l.append(ctx, runID, EventFinished, payload, []string{to})
		return err
	})
	return out, err
}

var ErrInterruptNotPending = errors.New("run：被回答的中斷已不在等待回答")

func (l Ledger) commitAnswer(ctx context.Context, interruptID ids.AgentInterruptID) error {
	q := store.New(l.DB.Conn(ctx))
	irq, err := q.GetInterrupt(ctx, interruptID)
	if err != nil {
		return fmt.Errorf("run：讀取被回答的中斷：%w", err)
	}
	if irq.Status != "PENDING" {
		return ErrInterruptNotPending
	}
	if _, err := l.transition(ctx, irq.RunID, StatusSucceeded, "", allowedFrom(StatusSucceeded)); err != nil {
		if errors.Is(err, ErrRunTerminal) {
			return ErrInterruptNotPending
		}
		return err
	}
	if _, err := q.ResolveInterrupt(ctx, store.ResolveInterruptParams{ID: interruptID, Now: ptr(l.Now())}); err != nil {
		return fmt.Errorf("run：中斷轉已解決：%w", err)
	}
	return nil
}

func (l Ledger) rejectedTransition(ctx context.Context, q *store.Queries, runID ids.AgentRunID, to string) error {
	r, err := q.LockRun(ctx, runID)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ForUser(apperr.KindNotFound, proctext.ErrorRunNotFound(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return fmt.Errorf("run：讀取 run：%w", err)
	}
	if IsTerminal(r.Status) {
		return ErrRunTerminal
	}
	return &InvalidTransitionError{From: r.Status, To: to}
}

func checkTarget(to, failureReason string) error {
	if _, known := edges[to]; !known || len(allowedFrom(to)) == 0 {
		return fmt.Errorf("run：%q 不是可轉入的狀態", to)
	}
	switch {
	case to == StatusFailed && !knownFailureReason(failureReason):
		return fmt.Errorf("run：FAILED 需要失敗原因，收到 %q", failureReason)
	case to != StatusFailed && failureReason != "":
		return fmt.Errorf("run：%s 不帶失敗原因", to)
	}
	return nil
}

func finishedPayload(status, failureReason string) ([]byte, error) {
	body := map[string]string{"status": protoStatusPrefix + status}
	if failureReason != "" {
		body["failureReason"] = protoFailureReasonPrefx + failureReason
	}
	return json.Marshal(map[string]any{EventFinished: body})
}

func ptr[T any](v T) *T { return &v }

func knownFailureReason(r string) bool {
	switch r {
	case FailureWorkerLost, FailureSearchFailed, FailureTurnPipelineErr, FailureModelUnavailable, FailureItemCategoryUnavailable, FailureAnswerRejected:
		return true
	}
	return false
}
