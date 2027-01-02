package search

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/reply"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/run"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Reader struct{ DB *db.DB }

func (g Reader) Get(ctx context.Context, buyerID ids.BuyerID, requestID ids.ProcurementRequestID, runID ids.AgentRunID, locale uitext.Locale) (model.CandidateSearch, error) {
	var out model.CandidateSearch
	err := g.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		var err error
		out, err = g.read(ctx, buyerID, requestID, runID, locale)
		return err
	})
	return out, err
}

func (g Reader) read(ctx context.Context, buyerID ids.BuyerID, requestID ids.ProcurementRequestID, runID ids.AgentRunID, locale uitext.Locale) (model.CandidateSearch, error) {
	q := store.New(g.DB.Conn(ctx))
	if _, err := q.GetConversationByRequest(ctx, store.GetConversationByRequestParams{RequestID: requestID, BuyerID: buyerID}); errors.Is(err, pgx.ErrNoRows) {
		return model.CandidateSearch{}, notFound(uitext.LocaleFrom(ctx))
	} else if err != nil {
		return model.CandidateSearch{}, fmt.Errorf("search：讀取對話：%w", err)
	}
	r, err := q.GetRunForBuyer(ctx, store.GetRunForBuyerParams{ID: runID, BuyerID: buyerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.CandidateSearch{}, notFound(uitext.LocaleFrom(ctx))
	}
	if err != nil {
		return model.CandidateSearch{}, fmt.Errorf("search：讀取 run：%w", err)
	}
	if r.RunType != run.RunTypeCandidateSearch || r.RequestID != requestID {
		return model.CandidateSearch{}, notFound(uitext.LocaleFrom(ctx))
	}
	if r.CandidateSetID == nil {
		return model.CandidateSearch{}, fmt.Errorf("search：搜尋 run %s 沒有 candidate_set_id", r.ID)
	}
	out := model.CandidateSearch{RequestID: requestID, RunID: r.ID, CandidateSetID: *r.CandidateSetID, Status: r.Status}
	switch r.Status {
	case run.StatusFailed:
		if r.FailureReason == nil {
			return model.CandidateSearch{}, fmt.Errorf("search：失敗的 run %s 沒有失敗原因", r.ID)
		}
		out.FailureReason = *r.FailureReason
		return out, nil
	case run.StatusSucceeded:
	default:
		return out, nil
	}
	if r.CompletedAt == nil {
		return model.CandidateSearch{}, fmt.Errorf("search：成功的 run %s 沒有完成時間", r.ID)
	}
	owner := buyerID
	rev, err := q.GetActiveRevision(ctx, store.GetActiveRevisionParams{RequestID: requestID, BuyerID: &owner})
	if err != nil {
		return model.CandidateSearch{}, fmt.Errorf("search：讀取現行版本：%w", err)
	}
	matched, unverifiable := reply.CandidateFacts(locale, slots.FromRevision(rev))
	rows, err := q.ListCandidates(ctx, store.ListCandidatesParams{CandidateSetID: *r.CandidateSetID, BuyerID: buyerID.UUID()})
	if err != nil {
		return model.CandidateSearch{}, fmt.Errorf("search：讀取候選：%w", err)
	}
	for _, c := range rows {
		out.Candidates = append(out.Candidates, model.Candidate{
			ID: c.ID, StoreID: c.StoreID, Rank: int(c.Rank), MatchedFacts: matched, UnverifiableFacts: unverifiable,
			FactsAsOf: *r.CompletedAt, Selected: c.Selected,
		})
	}
	return out, nil
}

func notFound(l uitext.Locale) error {
	return apperr.ForUser(apperr.KindNotFound, proctext.ErrorCandidateSearchNotFound(l))
}
