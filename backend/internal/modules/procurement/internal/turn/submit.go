package turn

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/run"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const MaxMessageRunes = 2000

type Quota struct {
	Limit                  int32
	PeriodStart, PeriodEnd time.Time
}

type QuotaSource interface {
	TurnQuota(ctx context.Context, buyerID ids.BuyerID) (Quota, error)
}

type Buyers interface {
	RequireNotClosed(ctx context.Context, buyerID ids.BuyerID) error
}

type SubmitInput struct {
	BuyerID         ids.BuyerID
	RequestID       *ids.ProcurementRequestID
	Message         string
	ClientRequestID uuid.UUID
	Locale          uitext.Locale
}

type Submitted struct {
	RequestID      ids.ProcurementRequestID
	ConversationID ids.ProcurementConversationID
	RunID          ids.AgentRunID
}

type Submitter struct {
	Submitter run.Submitter
	Quota     QuotaSource
	Buyers    Buyers
}

func (s Submitter) Submit(ctx context.Context, in SubmitInput) (Submitted, error) {
	msg := trimtext.Trim(in.Message)
	switch {
	case msg == "":
		return Submitted{}, apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorMessageEmpty(in.Locale)).On("Message")
	case utf8.RuneCountInString(msg) > MaxMessageRunes:
		return Submitted{}, apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorMessageTooLong(in.Locale, proctext.ErrorMessageTooLongArgs{Max: MaxMessageRunes})).On("Message")
	}
	var out Submitted
	err := s.Submitter.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.Buyers.RequireNotClosed(ctx, in.BuyerID); err != nil {
			return err
		}
		q := store.New(s.Submitter.DB.Conn(ctx))
		if err := q.LockBuyerSubmits(ctx, in.BuyerID.UUID()); err != nil {
			return fmt.Errorf("turn：鎖買家的送出：%w", err)
		}
		requestID, conversationID, replayed, err := s.resolve(ctx, q, in)
		if err != nil {
			return err
		}
		var quota Quota
		if !replayed {
			if quota, err = s.Quota.TurnQuota(ctx, in.BuyerID); err != nil {
				return fmt.Errorf("turn：讀取買家額度：%w", err)
			}
		}
		runID, err := s.Submitter.Submit(ctx, run.SubmitInput{
			BuyerID: in.BuyerID, RequestID: requestID, ConversationID: &conversationID, RunType: run.RunTypeTurn,
			ClientRequestID: in.ClientRequestID, Message: msg, Locale: in.Locale,
			QuotaLimit: quota.Limit, PeriodStart: quota.PeriodStart, PeriodEnd: quota.PeriodEnd,
		})
		if err != nil {
			return err
		}
		out = Submitted{RequestID: requestID, ConversationID: conversationID, RunID: runID}
		return nil
	})
	if err != nil {
		return Submitted{}, err
	}
	return out, nil
}

func (s Submitter) resolve(ctx context.Context, q *store.Queries, in SubmitInput) (ids.ProcurementRequestID, ids.ProcurementConversationID, bool, error) {
	first, err := q.GetRunByIdempotencyKey(ctx, store.GetRunByIdempotencyKeyParams{BuyerID: in.BuyerID, ClientRequestID: in.ClientRequestID})
	switch {
	case err == nil && first.ConversationID != nil && (in.RequestID == nil || *in.RequestID == first.RequestID):
		if _, err := q.GetConversationForBuyer(ctx, store.GetConversationForBuyerParams{ID: *first.ConversationID, BuyerID: in.BuyerID}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ids.ProcurementRequestID{}, ids.ProcurementConversationID{}, false, apperr.ForUser(apperr.KindNotFound, proctext.ErrorRequestConversationNotFound(in.Locale))
			}
			return ids.ProcurementRequestID{}, ids.ProcurementConversationID{}, false, fmt.Errorf("turn：讀取重送的對話：%w", err)
		}
		return first.RequestID, *first.ConversationID, true, nil
	case err != nil && !errors.Is(err, pgx.ErrNoRows):
		return ids.ProcurementRequestID{}, ids.ProcurementConversationID{}, false, fmt.Errorf("turn：讀取重送的 run：%w", err)
	}
	if in.RequestID == nil {
		rid, cid, err := s.create(ctx, q, in.BuyerID)
		return rid, cid, false, err
	}
	if _, err := q.GetRequestForBuyer(ctx, store.GetRequestForBuyerParams{ID: *in.RequestID, BuyerID: &in.BuyerID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ids.ProcurementRequestID{}, ids.ProcurementConversationID{}, false, apperr.ForUser(apperr.KindNotFound, proctext.ErrorRequestNotFound(in.Locale))
		}
		return ids.ProcurementRequestID{}, ids.ProcurementConversationID{}, false, fmt.Errorf("turn：讀取需求：%w", err)
	}
	conv, err := q.GetConversationByRequest(ctx, store.GetConversationByRequestParams{RequestID: *in.RequestID, BuyerID: in.BuyerID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ids.ProcurementRequestID{}, ids.ProcurementConversationID{}, false, apperr.ForUser(apperr.KindNotFound, proctext.ErrorRequestConversationNotFound(in.Locale))
		}
		return ids.ProcurementRequestID{}, ids.ProcurementConversationID{}, false, fmt.Errorf("turn：讀取對話：%w", err)
	}
	return *in.RequestID, conv.ID, false, nil
}

func (s Submitter) create(ctx context.Context, q *store.Queries, buyerID ids.BuyerID) (ids.ProcurementRequestID, ids.ProcurementConversationID, error) {
	now := s.Submitter.Ledger.Now()
	requestID := ids.New[ids.ProcurementRequestID](uuid.NewV7)
	conversationID := ids.New[ids.ProcurementConversationID](uuid.NewV7)
	if err := q.InsertRequest(ctx, store.InsertRequestParams{ID: requestID, BuyerID: &buyerID, Now: now}); err != nil {
		return ids.ProcurementRequestID{}, ids.ProcurementConversationID{}, fmt.Errorf("turn：建立需求：%w", err)
	}
	if err := q.InsertConversation(ctx, store.InsertConversationParams{ID: conversationID, BuyerID: buyerID, RequestID: requestID, Now: now}); err != nil {
		return ids.ProcurementRequestID{}, ids.ProcurementConversationID{}, fmt.Errorf("turn：建立對話：%w", err)
	}
	return requestID, conversationID, nil
}
