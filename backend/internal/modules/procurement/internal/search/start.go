package search

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/run"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type StartInput struct {
	BuyerID         ids.BuyerID
	RequestID       ids.ProcurementRequestID
	ClientRequestID uuid.UUID
}

type Started struct {
	RunID          ids.AgentRunID
	CandidateSetID ids.CandidateSetID
	Status         string
}

type Starter struct {
	Submitter run.Submitter
}

func (s Starter) Start(ctx context.Context, in StartInput) (Started, error) {
	runID, err := s.Submitter.Submit(ctx, run.SubmitInput{
		BuyerID: in.BuyerID, RequestID: in.RequestID, RunType: run.RunTypeCandidateSearch, ClientRequestID: in.ClientRequestID,
		CheckRequest: func(ctx context.Context, q *store.Queries) error {
			return s.check(ctx, q, in)
		},
		PrepareCandidateSet: func(ctx context.Context, q *store.Queries) (ids.CandidateSetID, error) {
			return s.prepare(ctx, q, in)
		},
	})
	if err != nil {
		return Started{}, err
	}
	r, err := store.New(s.Submitter.DB.Conn(ctx)).GetRunForBuyer(ctx, store.GetRunForBuyerParams{ID: runID, BuyerID: in.BuyerID})
	if err != nil {
		return Started{}, fmt.Errorf("search：讀取 run：%w", err)
	}
	if r.CandidateSetID == nil {
		return Started{}, fmt.Errorf("search：run %s 沒有 candidate_set_id", r.ID)
	}
	return Started{RunID: r.ID, CandidateSetID: *r.CandidateSetID, Status: r.Status}, nil
}

func (s Starter) check(ctx context.Context, q *store.Queries, in StartInput) error {
	buyer := in.BuyerID
	req, err := q.GetRequestForBuyer(ctx, store.GetRequestForBuyerParams{ID: in.RequestID, BuyerID: &buyer})
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ForUser(apperr.KindNotFound, proctext.ErrorRequestNotFound(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return fmt.Errorf("search：讀取需求：%w", err)
	}
	if _, err := q.GetConversationByRequest(ctx, store.GetConversationByRequestParams{RequestID: in.RequestID, BuyerID: in.BuyerID}); errors.Is(err, pgx.ErrNoRows) {
		return apperr.ForUser(apperr.KindNotFound, proctext.ErrorRequestNotFound(uitext.LocaleFrom(ctx)))
	} else if err != nil {
		return fmt.Errorf("search：讀取對話：%w", err)
	}
	if !slices.Contains(searchable, req.Status) {
		return notReady()
	}
	return nil
}

func (s Starter) prepare(ctx context.Context, q *store.Queries, in StartInput) (ids.CandidateSetID, error) {
	buyer := in.BuyerID
	rev, err := q.GetActiveRevision(ctx, store.GetActiveRevisionParams{RequestID: in.RequestID, BuyerID: &buyer})
	if err != nil {
		return ids.CandidateSetID{}, fmt.Errorf("search：讀取現行版本：%w", err)
	}
	if _, err := queryOf(rev); err != nil {
		return ids.CandidateSetID{}, notReady()
	}
	if slots.FromRevision(rev).Destination == nil {
		return ids.CandidateSetID{}, notReady()
	}
	id := ids.New[ids.CandidateSetID](uuid.NewV7)
	if err := q.InsertCandidateSet(ctx, store.InsertCandidateSetParams{ID: id, RequestID: in.RequestID, RequestRevisionID: rev.ID, BuyerID: in.BuyerID.UUID(), Now: s.Submitter.Ledger.Now()}); err != nil {
		return ids.CandidateSetID{}, fmt.Errorf("search：建立候選集：%w", err)
	}
	return id, nil
}

func notReady() error {
	return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "requirement is not ready for candidate search").WithReason(apperr.ReasonRequirementNotReady)
}
