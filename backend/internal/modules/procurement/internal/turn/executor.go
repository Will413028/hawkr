package turn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/extract"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/run"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	sourceLLMExtract = "LLM_EXTRACT"
	sourceAnswer     = "ANSWER"
)

type SlotExtractor interface {
	Extract(ctx context.Context, message string, known slots.Set) (slots.Patch, error)
}

type Executor struct {
	DB        *db.DB
	Ledger    run.Ledger
	Extractor SlotExtractor
	Resolver  Resolver
	Now       func() time.Time
	Logger    *slog.Logger
}

var _ run.Executor = Executor{}

type turnIDs struct {
	request      ids.ProcurementRequestID
	conversation ids.ProcurementConversationID
	revision     ids.RequestRevisionID
	turn         ids.TurnID
	run          ids.AgentRunID
}

type loaded struct {
	run            store.ProcurementAgentRun
	buyerID        *ids.BuyerID
	message        string
	optionID       string
	source         string
	locale         uitext.Locale
	conversationID ids.ProcurementConversationID
	prior          priorState
	active         *store.ProcurementRequestRevision
	request        store.ProcurementRequest
}

func (e Executor) Execute(ctx context.Context, r store.ProcurementAgentRun) error {
	ld, err := e.load(ctx, r)
	if err != nil {
		return err
	}
	patch, err := e.Extractor.Extract(ctx, ld.message, ld.prior.current)
	if err != nil {
		return classifyExtractErr(ctx, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	now := e.Now()
	d, err := decide(ctx, e.Resolver, ld.locale, now, ld.prior, patch)
	if err != nil {
		return err
	}
	return e.commit(ctx, ld, d, now)
}

func classifyExtractErr(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var ee *extract.Error
	if errors.As(err, &ee) && ee.Unavailable {
		return &run.FailureError{Reason: run.FailureModelUnavailable, Err: err}
	}
	return &run.FailureError{Reason: run.FailureTurnPipelineErr, Err: err}
}

func (e Executor) load(ctx context.Context, r store.ProcurementAgentRun) (loaded, error) {
	if r.ConversationID == nil {
		return loaded{}, fmt.Errorf("turn：run %s 沒有 conversation_id", r.ID)
	}
	buyer := r.BuyerID
	q := store.New(e.DB.Conn(ctx))
	ld := loaded{run: r, buyerID: &buyer, conversationID: *r.ConversationID}

	in, err := q.GetRunInput(ctx, store.GetRunInputParams{RunID: r.ID, BuyerID: r.BuyerID})
	if err != nil {
		return loaded{}, fmt.Errorf("turn：讀取輸入：%w", err)
	}
	if ld.locale, err = run.LocaleOf(in.Locale); err != nil {
		return loaded{}, err
	}
	ld.message = in.BuyerMessage
	if in.OptionID != nil {
		ld.optionID = *in.OptionID
	}

	if ld.request, err = q.GetRequestForBuyer(ctx, store.GetRequestForBuyerParams{ID: r.RequestID, BuyerID: ld.buyerID}); err != nil {
		return loaded{}, fmt.Errorf("turn：讀取需求：%w", err)
	}
	if _, err := q.GetConversationForBuyer(ctx, store.GetConversationForBuyerParams{ID: ld.conversationID, BuyerID: r.BuyerID}); err != nil {
		return loaded{}, fmt.Errorf("turn：讀取對話：%w", err)
	}
	rev, err := q.GetActiveRevision(ctx, store.GetActiveRevisionParams{RequestID: r.RequestID, BuyerID: ld.buyerID})
	switch {
	case err == nil:
		ld.active = &rev
	case !errors.Is(err, pgx.ErrNoRows):
		return loaded{}, fmt.Errorf("turn：讀取現行版本：%w", err)
	}
	if ld.prior, err = loadPrior(ctx, q, ld.request, ld.active, r.BuyerID, e.Now()); err != nil {
		return loaded{}, err
	}
	return ld, nil
}

func loadPrior(ctx context.Context, q *store.Queries, req store.ProcurementRequest, active *store.ProcurementRequestRevision, buyerID ids.BuyerID, now time.Time) (priorState, error) {
	prior := priorState{requestOf: req.Status}
	buyer := &buyerID
	prev, err := q.GetLatestTurnByRequest(ctx, store.GetLatestTurnByRequestParams{RequestID: req.ID, BuyerID: buyerID})
	switch {
	case err == nil:
		pt := &prevTurn{optionalStreak: int(prev.OptionalStreak)}
		for _, k := range prev.SkippedSlots {
			pt.skipped = append(pt.skipped, model.SlotKey(k))
		}
		prior.prevTurn = pt
	case !errors.Is(err, pgx.ErrNoRows):
		return priorState{}, fmt.Errorf("turn：讀取上一輪：%w", err)
	}
	if active == nil {
		return prior, nil
	}
	prior.current = slots.FromRevision(*active)
	if prior.current.UnitMentioned, err = q.UnitWasMentioned(ctx, store.UnitWasMentionedParams{RequestID: req.ID, BuyerID: buyerID.UUID()}); err != nil {
		return priorState{}, fmt.Errorf("turn：讀取是否提過單位：%w", err)
	}
	appr, err := q.GetLatestPendingApprovalByRequest(ctx, store.GetLatestPendingApprovalByRequestParams{RequestID: req.ID, BuyerID: buyer, Now: now})
	switch {
	case err == nil:
		prior.approval = &approvalState{onCurrentRevision: appr.RequestRevisionID == active.ID}
	case !errors.Is(err, pgx.ErrNoRows):
		return priorState{}, fmt.Errorf("turn：讀取發布核准：%w", err)
	}
	return prior, nil
}

func (e Executor) commit(ctx context.Context, ld loaded, d decision, now time.Time) error {
	id := turnIDs{request: ld.run.RequestID, conversation: ld.conversationID, revision: ids.New[ids.RequestRevisionID](uuid.NewV7), turn: ids.New[ids.TurnID](uuid.NewV7), run: ld.run.ID}
	var interruptID ids.AgentInterruptID
	if d.interrupt != nil {
		interruptID = ids.New[ids.AgentInterruptID](uuid.NewV7)
	}
	tr, err := turnResultWire(d, id, now, interruptID)
	if err != nil {
		return err
	}
	stored, err := json.Marshal(tr)
	if err != nil {
		return fmt.Errorf("turn：組 turn_result：%w", err)
	}
	event, err := turnResultEventOf(tr)
	if err != nil {
		return err
	}
	var payload []byte
	if d.interrupt != nil {
		if payload, err = json.Marshal(d.interrupt); err != nil {
			return fmt.Errorf("turn：組中斷 payload：%w", err)
		}
	}
	source := ld.source
	if source == "" {
		source = sourceLLMExtract
	}
	return e.DB.InTx(ctx, func(ctx context.Context) error {
		if stopped, err := e.Ledger.StopIfRequesterClosed(ctx, ld.run.ID); err != nil || stopped {
			return err
		}
		if err := e.Ledger.LockAskingOf(ctx, ld.run.ID); err != nil {
			return err
		}
		q := store.New(e.DB.Conn(ctx))
		cur, err := q.LockRun(ctx, ld.run.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("turn：run %s 已不存在", ld.run.ID)
		}
		if err != nil {
			return fmt.Errorf("turn：鎖 run：%w", err)
		}
		switch {
		case run.IsTerminal(cur.Status):
			return run.ErrRunTerminal
		case cur.Status != run.StatusRunning:
			return &run.InvalidTransitionError{From: cur.Status, To: run.StatusSucceeded}
		}

		var parent *ids.RequestRevisionID
		if ld.active != nil {
			parent = &ld.active.ID
		}
		if err := writeTurn(ctx, q, turnWrite{
			ids: id, buyerID: ld.run.BuyerID, parent: parent, d: d, source: source, message: ld.message,
			clientRequestID: ld.run.ClientRequestID, fromStatus: ld.request.Status, result: stored, now: now,
		}); err != nil {
			return err
		}

		if d.interrupt != nil {
			_, err := e.Ledger.Interrupt(ctx, run.InterruptInput{RunID: ld.run.ID, ID: interruptID, Payload: payload, TurnResultEvent: event})
			return err
		}
		if _, err := e.Ledger.Append(ctx, ld.run.ID, run.EventTurnResult, event); err != nil {
			return err
		}
		_, err = e.Ledger.Transition(ctx, ld.run.ID, run.StatusSucceeded, "")
		return err
	})
}

func nonNil(in []recordedJSON) []recordedJSON {
	if in == nil {
		return []recordedJSON{}
	}
	return in
}
