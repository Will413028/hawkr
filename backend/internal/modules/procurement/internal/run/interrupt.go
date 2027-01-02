package run

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type InterruptInput struct {
	RunID ids.AgentRunID

	ID              ids.AgentInterruptID
	Payload         []byte
	FactsAsOf       *time.Time
	TurnResultEvent []byte
}

func (l Ledger) Interrupt(ctx context.Context, in InterruptInput) (ids.AgentInterruptID, error) {
	id := in.ID
	if id.IsZero() {
		return ids.AgentInterruptID{}, fmt.Errorf("run：中斷 ID 必填")
	}
	err := l.DB.InTx(ctx, func(ctx context.Context) error {
		if err := l.lockAskingOf(ctx, in.RunID); err != nil {
			return err
		}
		r, err := store.New(l.DB.Conn(ctx)).LockRun(ctx, in.RunID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.DeveloperOnly(apperr.KindNotFound, "run not found")
		}
		if err != nil {
			return fmt.Errorf("run：鎖 run：%w", err)
		}
		if IsTerminal(r.Status) {
			return ErrRunTerminal
		}
		if r.Status != StatusRunning {
			return &InvalidTransitionError{From: r.Status, To: StatusWaitingForInput}
		}
		if len(in.TurnResultEvent) > 0 {
			if _, err := l.append(ctx, in.RunID, EventTurnResult, in.TurnResultEvent, []string{StatusRunning}); err != nil {
				return err
			}
		}
		if _, err := l.commitTransition(ctx, in.RunID, StatusWaitingForInput, "", allowedFrom(StatusWaitingForInput)); err != nil {
			return err
		}
		if err := store.New(l.DB.Conn(ctx)).InsertInterrupt(ctx, store.InsertInterruptParams{
			ID: id, RunID: in.RunID, Payload: in.Payload, FactsAsOf: in.FactsAsOf, Now: l.Now(),
		}); err != nil {
			return fmt.Errorf("run：寫入中斷：%w", err)
		}
		return nil
	})
	return id, err
}

type OpenInterrupt struct {
	store.ProcurementAgentRunInterrupt
	Processing bool
}

func (l Ledger) OpenInterruptForRun(ctx context.Context, buyerID ids.BuyerID, runID ids.AgentRunID) (OpenInterrupt, bool, error) {
	i, err := store.New(l.DB.Conn(ctx)).GetOpenInterruptForRun(ctx, store.GetOpenInterruptForRunParams{RunID: runID, BuyerID: buyerID})
	return foundInterrupt(openInterruptFrom(i.ID, i.RunID, i.RequestID, i.InterruptKind, i.Status, i.Payload, i.FactsAsOf, i.CreatedAt, i.ClosedAt, i.Processing), err)
}

func (l Ledger) OpenInterruptForRequest(ctx context.Context, buyerID ids.BuyerID, requestID ids.ProcurementRequestID) (OpenInterrupt, bool, error) {
	i, err := store.New(l.DB.Conn(ctx)).GetOpenInterruptForRequest(ctx, store.GetOpenInterruptForRequestParams{RequestID: requestID, BuyerID: buyerID})
	return foundInterrupt(openInterruptFrom(i.ID, i.RunID, i.RequestID, i.InterruptKind, i.Status, i.Payload, i.FactsAsOf, i.CreatedAt, i.ClosedAt, i.Processing), err)
}

func foundInterrupt(i OpenInterrupt, err error) (OpenInterrupt, bool, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return OpenInterrupt{}, false, nil
	}
	if err != nil {
		return OpenInterrupt{}, false, fmt.Errorf("run：讀取中斷：%w", err)
	}
	return i, true, nil
}

func openInterruptFrom(id ids.AgentInterruptID, runID ids.AgentRunID, requestID ids.ProcurementRequestID, kind, status string, payload []byte, factsAsOf *time.Time, createdAt time.Time, closedAt *time.Time, processing bool) OpenInterrupt {
	return OpenInterrupt{
		ProcurementAgentRunInterrupt: store.ProcurementAgentRunInterrupt{
			ID: id, RunID: runID, RequestID: requestID, InterruptKind: kind, Status: status, Payload: payload,
			FactsAsOf: factsAsOf, CreatedAt: createdAt, ClosedAt: closedAt,
		},
		Processing: processing,
	}
}
