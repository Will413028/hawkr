package rfq

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/candidate"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/search"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	ApprovalTTL = 24 * time.Hour

	MaxBuyerNoteRunes = 500

	DefaultResponseDays = 30
	MaxResponseDays     = 90
)

const (
	TargetRequestRevision     = "request_revision"
	TargetCandidateSet        = "candidate_set"
	TargetPublicationApproval = "publication_approval"
)

type Buyers interface {
	RequireUnrestricted(ctx context.Context, buyerID ids.BuyerID) error
}

type Service struct {
	Buyers Buyers
	DB     *db.DB
	Now    func() time.Time
	Events *events.Bus
	Blocks candidate.BlockedStores
	Open   candidate.OpenStores
}

const (
	msgCandidateSetStalePreview = "the candidate set is no longer valid"
	msgCandidateSetStaleExecute = "the candidate set is no longer valid for execution"
)

func audienceUnavailable() error {
	return versionConflict("a selected store can no longer receive rfqs", TargetCandidateSet)
}

func versionConflict(msg, target string) error {
	return apperr.DeveloperOnly(apperr.KindVersionConflict, msg).WithMetadata("conflictTarget", target)
}

func idempotencyMismatch() error {
	return apperr.DeveloperOnly(apperr.KindInvalidInput, "client_request_id was already used with different content").On("client_request_id")
}

func notReady(msg string) error {
	return apperr.DeveloperOnly(apperr.KindFailedPrecondition, msg).WithReason(apperr.ReasonRequirementNotReady)
}

func checkPublishable(req store.ProcurementRequest) error {
	if !search.Searchable(req.Status) {
		return notReady("request is not ready to publish an rfq")
	}
	return nil
}

func checkDestination(rev store.ProcurementRequestRevision) error {
	if slots.FromRevision(rev).Destination == nil {
		return notReady("request has no delivery address")
	}
	return nil
}

func conversationGone(l uitext.Locale) error {
	return apperr.ForUser(apperr.KindNotFound, proctext.ErrorRequestConversationNotFound(l))
}

func checkOwner(ctx context.Context, q *store.Queries, buyerID ids.BuyerID, requestID ids.ProcurementRequestID) (store.ProcurementRequest, error) {
	buyer := buyerID
	req, err := q.GetRequestForBuyer(ctx, store.GetRequestForBuyerParams{ID: requestID, BuyerID: &buyer})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.ProcurementRequest{}, apperr.ForUser(apperr.KindNotFound, proctext.ErrorRequestNotFound(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return store.ProcurementRequest{}, fmt.Errorf("rfq：讀取需求：%w", err)
	}
	if _, err := q.GetConversationByRequest(ctx, store.GetConversationByRequestParams{RequestID: requestID, BuyerID: buyerID}); errors.Is(err, pgx.ErrNoRows) {
		return store.ProcurementRequest{}, conversationGone(uitext.LocaleFrom(ctx))
	} else if err != nil {
		return store.ProcurementRequest{}, fmt.Errorf("rfq：讀取對話：%w", err)
	}
	return req, nil
}

func settle(req store.ProcurementRequest, active store.ProcurementRequestRevision, hasActive bool, expected ids.RequestRevisionID) (store.ProcurementRequest, store.ProcurementRequestRevision, error) {
	if !hasActive || active.ID != expected {
		return store.ProcurementRequest{}, store.ProcurementRequestRevision{}, versionConflict("the request revision changed", TargetRequestRevision)
	}
	if err := checkPublishable(req); err != nil {
		return store.ProcurementRequest{}, store.ProcurementRequestRevision{}, err
	}
	return req, active, nil
}

func readRequest(ctx context.Context, q *store.Queries, buyerID ids.BuyerID, requestID ids.ProcurementRequestID, expected ids.RequestRevisionID) (store.ProcurementRequest, store.ProcurementRequestRevision, error) {
	req, err := checkOwner(ctx, q, buyerID, requestID)
	if err != nil {
		return store.ProcurementRequest{}, store.ProcurementRequestRevision{}, err
	}
	buyer := buyerID
	active, err := q.GetActiveRevision(ctx, store.GetActiveRevisionParams{RequestID: requestID, BuyerID: &buyer})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return store.ProcurementRequest{}, store.ProcurementRequestRevision{}, fmt.Errorf("rfq：讀取現行版本：%w", err)
	}
	return settle(req, active, err == nil, expected)
}

func lockRequest(ctx context.Context, q *store.Queries, buyerID ids.BuyerID, requestID ids.ProcurementRequestID, expected ids.RequestRevisionID) (store.ProcurementRequest, store.ProcurementRequestRevision, error) {
	if _, err := checkOwner(ctx, q, buyerID, requestID); err != nil {
		return store.ProcurementRequest{}, store.ProcurementRequestRevision{}, err
	}
	buyer := buyerID
	active, err := q.LockActiveRevision(ctx, store.LockActiveRevisionParams{RequestID: requestID, BuyerID: &buyer})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return store.ProcurementRequest{}, store.ProcurementRequestRevision{}, fmt.Errorf("rfq：鎖現行版本：%w", err)
	}
	hasActive := err == nil
	req, err := q.LockRequestForBuyer(ctx, store.LockRequestForBuyerParams{ID: requestID, BuyerID: &buyer})
	if err != nil {
		return store.ProcurementRequest{}, store.ProcurementRequestRevision{}, fmt.Errorf("rfq：鎖需求：%w", err)
	}
	deleted, err := q.LockRequestConversationDeleted(ctx, requestID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return store.ProcurementRequest{}, store.ProcurementRequestRevision{}, fmt.Errorf("rfq：鎖對話列：%w", err)
	}
	if deleted || err != nil {
		return store.ProcurementRequest{}, store.ProcurementRequestRevision{}, conversationGone(uitext.LocaleFrom(ctx))
	}
	return settle(req, active, hasActive, expected)
}

func (s Service) checkStores(ctx context.Context, buyerID ids.BuyerID, storeIDs []ids.StoreID) error {
	if s.Blocks == nil || s.Open == nil {
		return errors.New("rfq：Service.Blocks 與 Service.Open 必填：發布要檢查封鎖與營業中")
	}
	blocked, err := s.Blocks.StoreIDsBlockingBuyer(ctx, buyerID, storeIDs)
	if err != nil {
		return fmt.Errorf("rfq：讀封鎖這位買家的店家：%w", err)
	}
	open, err := s.Open.OpenStoreIDs(ctx, storeIDs)
	if err != nil {
		return fmt.Errorf("rfq：讀營業中的店家：%w", err)
	}
	for _, id := range storeIDs {
		if _, isBlocked := blocked[id]; isBlocked {
			return audienceUnavailable()
		}
		if _, isOpen := open[id]; !isOpen {
			return audienceUnavailable()
		}
	}
	return nil
}
