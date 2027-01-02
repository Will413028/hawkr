package run

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type RunArgs struct {
	RunID ids.AgentRunID `json:"runId"`
}

func (RunArgs) Kind() string { return "procurement.run" }

func (RunArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 1}
}

type JobQueue interface {
	EnqueueJob(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (jobID int64, err error)
	CancelJob(ctx context.Context, jobID int64) (state rivertype.JobState, found bool, err error)
}

const (
	DefaultMaxActiveRunsPerBuyer = 2
	DefaultMaxSubmitsPerMinute   = 10
	submitWindow                 = time.Minute
)

type Limits struct {
	MaxActiveRuns       int32
	MaxSubmitsPerMinute int32
}

func (l Limits) active() int32 {
	if l.MaxActiveRuns <= 0 {
		return DefaultMaxActiveRunsPerBuyer
	}
	return l.MaxActiveRuns
}

func (l Limits) perMinute() int32 {
	if l.MaxSubmitsPerMinute <= 0 {
		return DefaultMaxSubmitsPerMinute
	}
	return l.MaxSubmitsPerMinute
}

type SubmitInput struct {
	BuyerID         ids.BuyerID
	RequestID       ids.ProcurementRequestID
	ConversationID  *ids.ProcurementConversationID
	RunType         string
	ClientRequestID uuid.UUID
	Message         string

	OptionID string

	Locale uitext.Locale

	CheckRequest func(ctx context.Context, q *store.Queries) error

	PrepareCandidateSet func(ctx context.Context, q *store.Queries) (ids.CandidateSetID, error)
	QuotaLimit          int32
	PeriodStart         time.Time
	PeriodEnd           time.Time
}

type Submitter struct {
	DB     *db.DB
	Ledger Ledger
	Jobs   JobQueue
	Limits Limits
}

func (s Submitter) Submit(ctx context.Context, in SubmitInput) (ids.AgentRunID, error) {
	id := ids.New[ids.AgentRunID](uuid.NewV7)
	err := s.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.DB.Conn(ctx))
		if err := q.LockBuyerSubmits(ctx, in.BuyerID.UUID()); err != nil {
			return fmt.Errorf("run：鎖買家的送出：%w", err)
		}
		existing, err := q.GetRunByIdempotencyKey(ctx, store.GetRunByIdempotencyKeyParams{BuyerID: in.BuyerID, ClientRequestID: in.ClientRequestID})
		if err == nil {
			id, err = replay(ctx, q, existing, in)
			return err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("run：讀取重送的 run：%w", err)
		}
		deleted, err := q.RunKeyDeleted(ctx, store.RunKeyDeletedParams{BuyerID: in.BuyerID, ClientRequestID: in.ClientRequestID})
		if err != nil {
			return fmt.Errorf("run：讀取刪掉的送出鍵：%w", err)
		}
		if deleted {
			return apperr.ForUser(apperr.KindNotFound, proctext.ErrorConversationDeleted(uitext.LocaleFrom(ctx)))
		}
		now := s.Ledger.Now()
		if err := s.checkRequest(ctx, q, in); err != nil {
			return err
		}
		if err := s.checkLimits(ctx, q, in.BuyerID, &in.RequestID, now); err != nil {
			return err
		}
		candidateSetID, err := s.prepareCandidateSet(ctx, q, in)
		if err != nil {
			return err
		}
		var quotaStart *time.Time
		if ChargesQuota(in.RunType) {
			quotaStart = &in.PeriodStart
		}
		if _, err := s.insertRun(ctx, q, store.InsertRunParams{
			ID: id, BuyerID: in.BuyerID, RequestID: in.RequestID, ConversationID: in.ConversationID, CandidateSetID: candidateSetID,
			RunType: in.RunType, ClientRequestID: in.ClientRequestID, QuotaPeriodStart: quotaStart, Now: now,
		}); err != nil {
			return err
		}
		if quotaStart != nil {
			if _, err := q.ConsumeUsage(ctx, store.ConsumeUsageParams{BuyerID: in.BuyerID, PeriodStart: in.PeriodStart, Now: now, QuotaLimit: in.QuotaLimit}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return apperr.DeveloperOnly(apperr.KindResourceExhausted, "agent quota for the period is exhausted").
						WithReason(apperr.ReasonAgentMonthlyQuotaExceeded).
						WithMetadata("remaining", "0").
						WithMetadata("resetTime", in.PeriodEnd.UTC().Format(time.RFC3339))
				}
				return fmt.Errorf("run：扣額度：%w", err)
			}
		}
		if in.RunType == RunTypeTurn {
			if err := s.cancelSuperseded(ctx, q, in.BuyerID, in.RequestID); err != nil {
				return err
			}
		}
		return s.start(ctx, q, id, in, now)
	})
	if err != nil {
		return ids.AgentRunID{}, err
	}
	return id, nil
}

func (s Submitter) checkRequest(ctx context.Context, q *store.Queries, in SubmitInput) error {
	search := in.RunType == RunTypeCandidateSearch
	if search != (in.CheckRequest != nil) || search != (in.PrepareCandidateSet != nil) {
		return fmt.Errorf("run：%s 的送出與 CheckRequest、PrepareCandidateSet 不相符（只有 CANDIDATE_SEARCH 給，而且兩個都要給）", in.RunType)
	}
	if in.CheckRequest == nil {
		return nil
	}
	return in.CheckRequest(ctx, q)
}

func (s Submitter) prepareCandidateSet(ctx context.Context, q *store.Queries, in SubmitInput) (*ids.CandidateSetID, error) {
	if in.PrepareCandidateSet == nil {
		return nil, nil
	}
	id, err := in.PrepareCandidateSet(ctx, q)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func (s Submitter) insertRun(ctx context.Context, q *store.Queries, p store.InsertRunParams) (int64, error) {
	n, err := q.InsertRun(ctx, p)
	if err != nil {
		return 0, fmt.Errorf("run：建立 run：%w", err)
	}
	if n == 0 {
		return 0, fmt.Errorf("run：client_request_id 在買家的鎖之內仍衝突")
	}
	return n, nil
}

func (s Submitter) checkLimits(ctx context.Context, q *store.Queries, buyerID ids.BuyerID, requestID *ids.ProcurementRequestID, now time.Time) error {
	if requestID != nil {
		n, err := q.CountRequestActiveRuns(ctx, *requestID)
		if err != nil {
			return fmt.Errorf("run：數需求進行中的 run：%w", err)
		}
		if n > 0 {
			return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "request already has a run in progress").WithReason(apperr.ReasonProcurementRunInProgress)
		}
	}
	active, err := q.CountBuyerActiveRuns(ctx, buyerID)
	if err != nil {
		return fmt.Errorf("run：數進行中的 run：%w", err)
	}
	if active >= int64(s.Limits.active()) {
		return apperr.ForUser(apperr.KindResourceExhausted, proctext.ErrorTooManyRuns(uitext.LocaleFrom(ctx))).WithRetryAfter(5 * time.Second)
	}
	limit := s.Limits.perMinute()
	recent, err := q.OldestBuyerRunsSince(ctx, store.OldestBuyerRunsSinceParams{BuyerID: buyerID, Since: now.Add(-submitWindow), MaxRows: limit})
	if err != nil {
		return fmt.Errorf("run：數每分鐘的送出：%w", err)
	}
	if len(recent) >= int(limit) {
		wait := max(recent[len(recent)-1].Add(submitWindow).Sub(now), time.Second)
		return apperr.ForUser(apperr.KindResourceExhausted, proctext.ErrorSubmitTooFrequent(uitext.LocaleFrom(ctx))).WithRetryAfter(wait)
	}
	return nil
}

const (
	localeCodeZhTW = "ZH_TW"
	localeCodeEN   = "EN"
)

func LocaleCode(l uitext.Locale) (string, error) {
	switch l {
	case uitext.ZhTW:
		return localeCodeZhTW, nil
	case uitext.EN:
		return localeCodeEN, nil
	}
	return "", fmt.Errorf("run：不支援的語系 %q", l)
}

func LocaleOf(code string) (uitext.Locale, error) {
	switch code {
	case localeCodeZhTW:
		return uitext.ZhTW, nil
	case localeCodeEN:
		return uitext.EN, nil
	}
	return "", fmt.Errorf("run：未知的語系代碼 %q", code)
}

func HasInput(runType string) bool { return runType != RunTypeCandidateSearch }

func (s Submitter) start(ctx context.Context, q *store.Queries, id ids.AgentRunID, in SubmitInput, now time.Time) error {
	if HasInput(in.RunType) {
		code, err := LocaleCode(in.Locale)
		if err != nil {
			return err
		}
		var optionID *string
		if in.OptionID != "" {
			optionID = &in.OptionID
		}
		if err := q.InsertRunInput(ctx, store.InsertRunInputParams{RunID: id, BuyerMessage: in.Message, OptionID: optionID, Locale: code, Now: now}); err != nil {
			return fmt.Errorf("run：寫入輸入：%w", err)
		}
	}
	accepted, err := acceptedPayload(id, in.ConversationID)
	if err != nil {
		return err
	}
	if _, err := s.Ledger.Append(ctx, id, EventRunAccepted, accepted); err != nil {
		return err
	}
	jobID, err := s.Jobs.EnqueueJob(ctx, RunArgs{RunID: id}, nil)
	if err != nil {
		return err
	}
	if err := q.SetRunJob(ctx, store.SetRunJobParams{ID: id, JobID: &jobID}); err != nil {
		return fmt.Errorf("run：記下 job：%w", err)
	}
	return nil
}

func (s Submitter) cancelSuperseded(ctx context.Context, q *store.Queries, buyerID ids.BuyerID, requestID ids.ProcurementRequestID) error {
	waiting, err := q.ListWaitingRunIDs(ctx, store.ListWaitingRunIDsParams{BuyerID: buyerID, RequestID: requestID})
	if err != nil {
		return fmt.Errorf("run：列出等待輸入的 run：%w", err)
	}
	return cancelAll(ctx, waiting, func(ctx context.Context, id ids.AgentRunID) error {
		r, err := s.Ledger.lockRun(ctx, id)
		if apperr.KindOf(err) == apperr.KindNotFound || err == nil && r.Status != StatusWaitingForInput {
			return nil
		}
		if err != nil {
			return err
		}
		return cancelWaiting(ctx, s.DB, s.Ledger, s.Jobs, id)
	})
}

func cancelAll(ctx context.Context, runIDs []ids.AgentRunID, cancel func(context.Context, ids.AgentRunID) error) error {
	for _, id := range runIDs {
		if err := cancel(ctx, id); err != nil {
			return fmt.Errorf("run：取消被取代的 run %s：%w", id, err)
		}
	}
	return nil
}

func acceptedPayload(runID ids.AgentRunID, conversationID *ids.ProcurementConversationID) ([]byte, error) {
	body := map[string]string{"runId": runID.String()}
	if conversationID != nil {
		body["conversationId"] = conversationID.String()
	}
	b, err := json.Marshal(map[string]any{EventRunAccepted: body})
	if err != nil {
		return nil, fmt.Errorf("run：組 run_accepted 事件：%w", err)
	}
	return b, nil
}

func replay(ctx context.Context, q *store.Queries, r store.ProcurementAgentRun, in SubmitInput) (ids.AgentRunID, error) {
	if r.RequestID != in.RequestID || r.RunType != in.RunType {
		return ids.AgentRunID{}, errReplayMismatch()
	}
	if !HasInput(r.RunType) {
		return r.ID, nil
	}
	input, err := q.GetRunInput(ctx, store.GetRunInputParams{RunID: r.ID, BuyerID: in.BuyerID})
	if err != nil {
		return ids.AgentRunID{}, fmt.Errorf("run：讀取重送的輸入：%w", err)
	}
	if input.BuyerMessage != in.Message {
		return ids.AgentRunID{}, errReplayMismatch()
	}
	return r.ID, nil
}

func errReplayMismatch() error {
	return apperr.DeveloperOnly(apperr.KindInvalidInput, "client_request_id was already used with different content").On("client_request_id")
}
