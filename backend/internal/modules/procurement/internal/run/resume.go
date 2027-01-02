package run

import (
	"context"
	"errors"
	"fmt"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type ResumeInput struct {
	BuyerID         ids.BuyerID
	InterruptID     ids.AgentInterruptID
	ClientRequestID uuid.UUID

	Message  string
	OptionID string
	Locale   uitext.Locale
}

func (s Submitter) Resume(ctx context.Context, in ResumeInput) (ids.AgentRunID, error) {
	var answerID ids.AgentRunID
	err := s.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.DB.Conn(ctx))
		if err := q.LockBuyerSubmits(ctx, in.BuyerID.UUID()); err != nil {
			return fmt.Errorf("run：鎖買家的送出：%w", err)
		}
		existing, err := q.GetRunByIdempotencyKey(ctx, store.GetRunByIdempotencyKeyParams{BuyerID: in.BuyerID, ClientRequestID: in.ClientRequestID})
		if err == nil {
			answerID, err = replayResume(ctx, q, existing, in)
			return err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("run：讀取重送的 run：%w", err)
		}
		irq, err := q.GetInterruptForBuyer(ctx, store.GetInterruptForBuyerParams{ID: in.InterruptID, BuyerID: in.BuyerID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, proctext.ErrorInterruptNotFound(uitext.LocaleFrom(ctx)))
		}
		if err != nil {
			return fmt.Errorf("run：讀取中斷：%w", err)
		}
		asking, err := q.LockRun(ctx, irq.RunID)
		if err != nil {
			return fmt.Errorf("run：鎖提問的 run：%w", err)
		}
		irq, err = q.LockInterrupt(ctx, irq.ID)
		if err != nil {
			return fmt.Errorf("run：鎖中斷：%w", err)
		}
		if irq.Status == "RESOLVED" {
			return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "interrupt is already resolved").WithReason(apperr.ReasonApprovalAlreadyResolved)
		}
		if irq.Status != "PENDING" || asking.Status != StatusWaitingForInput {
			return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "run is not waiting for input").WithReason(apperr.ReasonRunNotActive)
		}
		now := s.Ledger.Now()
		if err := s.checkLimits(ctx, q, in.BuyerID, &asking.RequestID, now); err != nil {
			return err
		}
		answerID = ids.New[ids.AgentRunID](uuid.NewV7)
		if _, err := s.insertRun(ctx, q, store.InsertRunParams{
			ID: answerID, BuyerID: in.BuyerID, RequestID: asking.RequestID, ConversationID: asking.ConversationID, InterruptID: &irq.ID,
			RunType: RunTypeResume, ClientRequestID: in.ClientRequestID, Now: now,
		}); err != nil {
			return err
		}
		return s.start(ctx, q, answerID, SubmitInput{RunType: RunTypeResume, Message: in.Message, OptionID: in.OptionID, Locale: in.Locale, ConversationID: asking.ConversationID}, now)
	})
	if err != nil {
		return ids.AgentRunID{}, err
	}
	return answerID, nil
}

func replayResume(ctx context.Context, q *store.Queries, r store.ProcurementAgentRun, in ResumeInput) (ids.AgentRunID, error) {
	if r.RunType != RunTypeResume || r.InterruptID == nil || *r.InterruptID != in.InterruptID {
		return ids.AgentRunID{}, errReplayMismatch()
	}
	input, err := q.GetRunInput(ctx, store.GetRunInputParams{RunID: r.ID, BuyerID: in.BuyerID})
	if err != nil {
		return ids.AgentRunID{}, fmt.Errorf("run：讀取重送的輸入：%w", err)
	}
	if input.BuyerMessage != in.Message || !sameOption(input.OptionID, in.OptionID) {
		return ids.AgentRunID{}, errReplayMismatch()
	}
	return r.ID, nil
}

func sameOption(stored *string, option string) bool {
	if stored == nil {
		return option == ""
	}
	return *stored == option
}
