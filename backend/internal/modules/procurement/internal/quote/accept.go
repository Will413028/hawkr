package quote

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/rfq"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

type AcceptInput struct {
	BuyerID                                int64
	RequestID, ClientRequestID, ResponseID uuid.UUID
	ExpectedVersion                        int32
	ExpectedSellerFacingHash               string
}

func (s Service) Accept(ctx context.Context, in AcceptInput) (model.Acceptance, error) {
	switch {
	case in.ExpectedVersion <= 0:
		return model.Acceptance{}, apperr.InvalidInputOn([]string{"expected_seller_response_version"}, "expected_seller_response_version 必須是正整數")
	case in.ExpectedSellerFacingHash == "":
		return model.Acceptance{}, apperr.InvalidInputOn([]string{"expected_seller_facing_hash"}, "expected_seller_facing_hash 不能是空的")
	case s.Jobs == nil:
		return model.Acceptance{}, errors.New("quote：Service.Jobs 必填：接受報價要在同一個 transaction 排入建單的 job")
	}
	var out model.Acceptance
	err := s.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.DB.Conn(ctx))
		var err error
		var found bool
		if out, found, err = replay(ctx, q, in); err != nil || found {
			return err
		}
		resp, err := q.LockSellerResponseForBuyer(ctx, store.LockSellerResponseForBuyerParams{ID: in.ResponseID, RequestID: in.RequestID, BuyerID: &in.BuyerID})
		if err != nil {
			return owned(err, "則回價")
		}
		if resp.LatestVersion != in.ExpectedVersion || (resp.WithdrawnVersion != nil && *resp.WithdrawnVersion == in.ExpectedVersion) {
			return VersionConflict("the seller response was revised or withdrawn", TargetSellerResponse)
		}
		if resp.WriteClosedAt != nil {
			return apperr.FailedPrecondition("the seller declined this quote request").WithReason(apperr.ReasonRfqDeclinedBySeller)
		}
		version, err := q.GetSellerResponseVersion(ctx, store.GetSellerResponseVersionParams{SellerResponseID: resp.ID, Version: in.ExpectedVersion})
		if err != nil {
			return fmt.Errorf("quote：讀取回價 %s 的版本 %d：%w", resp.ID, in.ExpectedVersion, err)
		}
		now := s.Now()
		if now.After(version.ValidUntil) {
			return apperr.FailedPrecondition("seller response version is past valid_until").WithReason(apperr.ReasonRfqResponseExpired)
		}
		pub, err := q.GetPublication(ctx, store.GetPublicationParams{ID: resp.PublicationID, BuyerID: &in.BuyerID})
		if err != nil {
			return fmt.Errorf("quote：讀取回價 %s 的發布：%w", resp.ID, err)
		}
		sellerHash, err := rfq.SellerFacingHash(ctx, q, in.BuyerID, in.RequestID, pub.ApprovalID)
		if err != nil {
			return err
		}
		if in.ExpectedSellerFacingHash != sellerHash {
			return VersionConflict("the seller quoted against a different publication", TargetPublication)
		}
		if _, err := q.GetLiveAcceptance(ctx, store.GetLiveAcceptanceParams{RequestID: in.RequestID, BuyerID: &in.BuyerID}); err == nil {
			out, err = replayOrCollide(ctx, q, in)
			return err
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("quote：讀取進行中的成交：%w", err)
		}
		changed, err := lockAndCompareRequest(ctx, q, in, pub.ApprovalID)
		if err != nil {
			return err
		}
		if changed {
			return VersionConflict("the request changed after it was published", TargetPublication)
		}
		qt, err := QuoteOf(version)
		if err != nil {
			return err
		}
		payloadHash, err := PayloadHash(qt)
		if err != nil {
			return err
		}
		acceptance := store.InsertAcceptanceParams{
			ID: uuid.NewV7(), BuyerID: &in.BuyerID, RequestID: in.RequestID, PublicationID: pub.ID, SellerResponseID: resp.ID, SellerResponseVersion: version.Version,
			SellerResponsePayloadHash: payloadHash, SellerFacingHash: sellerHash, StoreID: resp.StoreID, Currency: version.Currency, GoodsAmount: version.GoodsAmount,
			ShippingAmount: version.ShippingAmount, TaxAmount: version.TaxAmount, AcceptedDealPrice: version.TotalAmount, ClientRequestID: in.ClientRequestID, Now: now,
		}
		n, err := q.InsertAcceptance(ctx, acceptance)
		if err != nil {
			return fmt.Errorf("quote：寫入接受單：%w", err)
		}
		if n == 0 {
			out, err = replayOrCollide(ctx, q, in)
			return err
		}
		jobID, err := s.Jobs.EnqueueJob(ctx, OrderProvisioningArgs{AcceptanceID: acceptance.ID}, &river.InsertOpts{MaxAttempts: OrderMaxAttempts})
		if err != nil {
			return err
		}
		if err := q.SetAcceptanceOrderJob(ctx, store.SetAcceptanceOrderJobParams{ID: acceptance.ID, JobID: &jobID}); err != nil {
			return fmt.Errorf("quote：記下建單 job：%w", err)
		}
		out = model.Acceptance{
			ID: acceptance.ID, SellerResponseID: resp.ID, Version: version.Version, Currency: version.Currency, AcceptedDealPrice: version.TotalAmount, AcceptedAt: now,
			Provisioning: model.ProvisioningCreating,
		}
		return nil
	})
	return out, err
}

func lockAndCompareRequest(ctx context.Context, q *store.Queries, in AcceptInput, approvalID uuid.UUID) (bool, error) {
	approval, published, err := publishedRequest(ctx, q, in.BuyerID, in.RequestID, approvalID)
	if err != nil {
		return false, err
	}
	current, err := lockCurrentRevision(ctx, q, in)
	if err != nil {
		return false, err
	}
	return rfq.RequestChanged(approval, published, current)
}

const lockRevisionAttempts = 2

func lockCurrentRevision(ctx context.Context, q *store.Queries, in AcceptInput) (*store.ProcurementRequestRevision, error) {
	for range lockRevisionAttempts {
		active, err := q.LockActiveRevision(ctx, store.LockActiveRevisionParams{RequestID: in.RequestID, BuyerID: &in.BuyerID})
		if err == nil {
			return &active, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("quote：鎖現行版本：%w", err)
		}
	}
	return nil, nil
}

func replay(ctx context.Context, q *store.Queries, in AcceptInput) (model.Acceptance, bool, error) {
	a, err := q.GetAcceptanceByClientRequest(ctx, store.GetAcceptanceByClientRequestParams{BuyerID: &in.BuyerID, ClientRequestID: in.ClientRequestID})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Acceptance{}, false, nil
	}
	if err != nil {
		return model.Acceptance{}, false, fmt.Errorf("quote：讀取接受單的冪等鍵：%w", err)
	}
	if a.RequestID != in.RequestID || a.SellerResponseID != in.ResponseID || a.SellerResponseVersion != in.ExpectedVersion || a.SellerFacingHash != in.ExpectedSellerFacingHash {
		return model.Acceptance{}, false, IdempotencyMismatch()
	}
	return model.Acceptance{
		ID: a.ID, SellerResponseID: a.SellerResponseID, Version: a.SellerResponseVersion, Currency: a.Currency, AcceptedDealPrice: a.AcceptedDealPrice, AcceptedAt: a.AcceptedAt,
		Provisioning: a.OrderProvisioningState, OrderNo: a.OrderNo, PaymentDeadline: a.PaymentDeadline, Replayed: true,
	}, true, nil
}

func replayOrCollide(ctx context.Context, q *store.Queries, in AcceptInput) (model.Acceptance, error) {
	out, found, err := replay(ctx, q, in)
	if err != nil || found {
		return out, err
	}
	return model.Acceptance{}, liveCollision(ctx, q, in)
}

func liveCollision(ctx context.Context, q *store.Queries, in AcceptInput) error {
	e := apperr.FailedPrecondition("request already has an active acceptance").WithReason(apperr.ReasonRfqCheckoutAlreadyActive)
	live, err := q.GetLiveAcceptance(ctx, store.GetLiveAcceptanceParams{RequestID: in.RequestID, BuyerID: &in.BuyerID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("quote：讀取進行中的成交：%w", err)
	}
	if err == nil && live.OrderNo != nil {
		e = e.WithMetadata("orderNo", *live.OrderNo)
	}
	return e
}
