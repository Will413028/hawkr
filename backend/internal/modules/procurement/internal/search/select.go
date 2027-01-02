package search

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type SelectInput struct {
	BuyerID        ids.BuyerID
	RequestID      ids.ProcurementRequestID
	CandidateSetID ids.CandidateSetID
	CandidateID    ids.CandidateID
	Selected       bool
}

type Selector struct {
	DB  *db.DB
	Now func() time.Time
}

func (s Selector) Select(ctx context.Context, in SelectInput) error {
	return s.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.DB.Conn(ctx))
		buyer := in.BuyerID
		req, err := q.LockRequestForBuyer(ctx, store.LockRequestForBuyerParams{ID: in.RequestID, BuyerID: &buyer})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, proctext.ErrorRequestNotFound(uitext.LocaleFrom(ctx)))
		}
		if err != nil {
			return fmt.Errorf("search：鎖需求：%w", err)
		}
		if _, err := q.GetConversationByRequest(ctx, store.GetConversationByRequestParams{RequestID: in.RequestID, BuyerID: in.BuyerID}); errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, proctext.ErrorRequestConversationNotFound(uitext.LocaleFrom(ctx)))
		} else if err != nil {
			return fmt.Errorf("search：讀取對話：%w", err)
		}
		if _, err := q.GetCandidateSetForBuyer(ctx, store.GetCandidateSetForBuyerParams{ID: in.CandidateSetID, RequestID: in.RequestID, BuyerID: in.BuyerID.UUID()}); errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, proctext.ErrorCandidateSetNotFound(uitext.LocaleFrom(ctx)))
		} else if err != nil {
			return fmt.Errorf("search：讀取候選集：%w", err)
		}
		effective, err := IsEffective(ctx, q, req, in.BuyerID, in.CandidateSetID)
		if err != nil {
			return err
		}
		if !effective {
			return apperr.DeveloperOnly(apperr.KindVersionConflict, "the candidate set is no longer valid").WithMetadata("conflictTarget", "candidate_set")
		}
		n, err := q.SetCandidateSelected(ctx, store.SetCandidateSelectedParams{
			ID: in.CandidateID, Selected: in.Selected, Now: s.Now(), CandidateSetID: in.CandidateSetID, RequestID: in.RequestID, BuyerID: in.BuyerID.UUID(),
		})
		if err != nil {
			return fmt.Errorf("search：設定勾選：%w", err)
		}
		if n == 0 {
			return apperr.ForUser(apperr.KindNotFound, proctext.ErrorCandidateNotFound(uitext.LocaleFrom(ctx)))
		}
		return nil
	})
}

func IsEffective(ctx context.Context, q *store.Queries, req store.ProcurementRequest, buyerID ids.BuyerID, setID ids.CandidateSetID) (bool, error) {
	latest, err := q.GetLatestSucceededSearchSet(ctx, store.GetLatestSucceededSearchSetParams{RequestID: req.ID, BuyerID: buyerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("search：讀取最新的候選集：%w", err)
	}
	return req.Status == statusMatching && latest != nil && *latest == setID, nil
}
