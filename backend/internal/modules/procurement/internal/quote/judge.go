package quote

import (
	"context"
	"errors"
	"fmt"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/rfq"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type judgeInput struct {
	BuyerID               int64
	RequestID, ResponseID uuid.UUID
	Version               int32
	SellerFacingHash      *string
	Now                   time.Time
}

type judgement struct {
	response       store.ProcurementSellerResponse
	version        store.ProcurementSellerResponseVersion
	hasVersion     bool
	publication    store.ProcurementRfqPublication
	published      store.ProcurementRequestRevision
	sellerHash     string
	liveAcceptance bool
	acceptability  string
	refusal        error
}

func (j *judgement) refuse(acceptability string, err error) {
	j.acceptability, j.refusal = acceptability, err
}

func (s Service) judge(ctx context.Context, q *store.Queries, in judgeInput) (judgement, error) {
	j := judgement{acceptability: model.AcceptabilityAcceptable}
	probe, err := q.GetSellerResponseForBuyer(ctx, store.GetSellerResponseForBuyerParams{ID: in.ResponseID, RequestID: in.RequestID, BuyerID: &in.BuyerID})
	if err != nil {
		return j, owned(err, proctext.ErrorQuoteNotFound(uitext.LocaleFrom(ctx)))
	}
	parties := s.lockParties(ctx, in.BuyerID, probe.StoreID)
	if parties != nil && apperr.KindOf(parties) != apperr.KindFailedPrecondition {
		return j, parties
	}
	if j.response, err = q.LockSellerResponse(ctx, probe.ID); err != nil {
		return j, fmt.Errorf("quote：鎖回價 %s：%w", probe.ID, err)
	}
	j.version, err = q.GetSellerResponseVersion(ctx, store.GetSellerResponseVersionParams{SellerResponseID: j.response.ID, Version: in.Version})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return j, fmt.Errorf("quote：讀取回價 %s 的版本 %d：%w", j.response.ID, in.Version, err)
	}
	j.hasVersion = err == nil
	if j.publication, err = q.GetPublication(ctx, store.GetPublicationParams{ID: j.response.PublicationID, BuyerID: &in.BuyerID}); err != nil {
		return j, fmt.Errorf("quote：讀取回價 %s 的發布：%w", j.response.ID, err)
	}
	if j.sellerHash, err = rfq.SellerFacingHash(ctx, q, in.BuyerID, in.RequestID, j.publication.ApprovalID); err != nil {
		return j, err
	}
	changed, published, err := lockAndCompareRequest(ctx, q, in.BuyerID, in.RequestID, j.publication.ApprovalID)
	if err != nil {
		return j, err
	}
	j.published = published
	if err := lockLiveConversation(ctx, q, in.RequestID); err != nil {
		return j, err
	}
	standing := StandingOf(j.response, in.Version, j.version.ValidUntil, in.Now)
	if !j.hasVersion && standing != Replaced && standing != Declined {
		return j, fmt.Errorf("quote：回價 %s 沒有版本 %d", j.response.ID, in.Version)
	}
	withdrawn := j.response.WithdrawnVersion != nil && *j.response.WithdrawnVersion == in.Version
	settled := Acceptability(standing, withdrawn, false, false)
	switch {
	case parties != nil:
		j.refuse(model.AcceptabilityIneligible, parties)
	case standing == Replaced:
		j.refuse(settled, VersionConflict("the seller response was revised or withdrawn", TargetSellerResponse))
	case standing == Declined:
		j.refuse(settled, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the seller declined this quote request").WithReason(apperr.ReasonRfqDeclinedBySeller))
	case standing == Expired:
		j.refuse(settled, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "seller response version is past valid_until").WithReason(apperr.ReasonRfqResponseExpired))
	case in.SellerFacingHash != nil && *in.SellerFacingHash != j.sellerHash:
		j.refuse(model.AcceptabilityRequestChanged, VersionConflict("the seller quoted against a different publication", TargetPublication))
	default:
		_, err := q.GetLiveAcceptance(ctx, store.GetLiveAcceptanceParams{RequestID: in.RequestID, BuyerID: &in.BuyerID})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return j, fmt.Errorf("quote：讀取進行中的成交：%w", err)
		}
		j.liveAcceptance = err == nil
		acceptability := Acceptability(standing, withdrawn, changed, j.liveAcceptance)
		switch {
		case j.liveAcceptance:
			j.refuse(acceptability, nil)
		case changed:
			j.refuse(acceptability, VersionConflict("the request changed after it was published", TargetPublication))
		}
	}
	return j, nil
}
