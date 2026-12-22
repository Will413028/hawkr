package quote

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/rfq"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

type AcceptInput struct {
	BuyerID                                int64
	RequestID, ClientRequestID, ResponseID uuid.UUID
	ExpectedVersion                        int32
	ExpectedSellerFacingHash               string
}

const acceptAttempts = 2

var errAcceptanceConflict = errors.New("quote：接受單撞到既有的接受單")

func (s Service) Accept(ctx context.Context, in AcceptInput) (model.Acceptance, error) {
	switch {
	case in.ExpectedVersion <= 0:
		return model.Acceptance{}, apperr.InvalidInputOn([]string{"expected_seller_response_version"}, "expected_seller_response_version 必須是正整數")
	case in.ExpectedSellerFacingHash == "":
		return model.Acceptance{}, apperr.InvalidInputOn([]string{"expected_seller_facing_hash"}, "expected_seller_facing_hash 不能是空的")
	case s.Buyers == nil || s.Stores == nil || s.Orders == nil:
		return model.Acceptance{}, errors.New("quote：Service.Buyers、Stores、Orders 必填：接受報價要在同一個 transaction 建單")
	}
	for range acceptAttempts {
		out, err := s.acceptOnce(ctx, in)
		if !errors.Is(err, errAcceptanceConflict) {
			return out, err
		}
		q := store.New(s.DB.Conn(ctx))
		if out, found, err := replay(ctx, q, in); err != nil || found {
			return out, err
		}
		if _, err := q.GetLiveAcceptance(ctx, store.GetLiveAcceptanceParams{RequestID: in.RequestID, BuyerID: &in.BuyerID}); err == nil {
			return model.Acceptance{}, liveCollision(ctx, q, in)
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return model.Acceptance{}, fmt.Errorf("quote：讀取進行中的成交：%w", err)
		}
	}
	return model.Acceptance{}, errAcceptanceConflict
}

func (s Service) acceptOnce(ctx context.Context, in AcceptInput) (model.Acceptance, error) {
	var out model.Acceptance
	err := s.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.DB.Conn(ctx))
		var err error
		var found bool
		if out, found, err = replay(ctx, q, in); err != nil || found {
			return err
		}
		probe, err := q.GetSellerResponseForBuyer(ctx, store.GetSellerResponseForBuyerParams{ID: in.ResponseID, RequestID: in.RequestID, BuyerID: &in.BuyerID})
		if err != nil {
			return owned(err, "則回價")
		}
		if err := s.lockParties(ctx, in.BuyerID, probe.StoreID); err != nil {
			return err
		}
		resp, err := q.LockSellerResponse(ctx, probe.ID)
		if err != nil {
			return fmt.Errorf("quote：鎖回價 %s：%w", probe.ID, err)
		}
		version, versionErr := q.GetSellerResponseVersion(ctx, store.GetSellerResponseVersionParams{SellerResponseID: resp.ID, Version: in.ExpectedVersion})
		if versionErr != nil && !errors.Is(versionErr, pgx.ErrNoRows) {
			return fmt.Errorf("quote：讀取回價 %s 的版本 %d：%w", resp.ID, in.ExpectedVersion, versionErr)
		}
		now := s.Now().UTC().Truncate(time.Microsecond)
		standing := StandingOf(resp, in.ExpectedVersion, version.ValidUntil, now)
		switch standing {
		case Replaced:
			return VersionConflict("the seller response was revised or withdrawn", TargetSellerResponse)
		case Declined:
			return apperr.FailedPrecondition("the seller declined this quote request").WithReason(apperr.ReasonRfqDeclinedBySeller)
		case Stands, Expired:
		}
		if versionErr != nil {
			return fmt.Errorf("quote：讀取回價 %s 的版本 %d：%w", resp.ID, in.ExpectedVersion, versionErr)
		}
		if standing == Expired {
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
		changed, published, current, err := lockAndCompareRequest(ctx, q, in, pub.ApprovalID)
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
		acceptanceID := uuid.NewV7()
		order, err := orderInput(ctx, q, in, published, *current)
		if err != nil {
			return err
		}
		order.AcceptanceID, order.BuyerID, order.StoreID = acceptanceID, in.BuyerID, resp.StoreID
		order.Currency, order.GoodsAmount, order.TaxAmount = version.Currency, version.GoodsAmount, version.TaxAmount
		order.ShippingAmount, order.DealPrice, order.HandlingDays = version.ShippingAmount, version.TotalAmount, version.HandlingDays
		order.Quantity, order.Unit, order.AcceptedAt = qt.OfferedQuantity, qt.OfferedQuantityUnit, now
		placed, err := s.Orders.CreateFromAcceptance(ctx, order)
		if err != nil {
			return err
		}
		n, err := q.InsertAcceptance(ctx, store.InsertAcceptanceParams{
			ID: acceptanceID, BuyerID: &in.BuyerID, RequestID: in.RequestID, PublicationID: pub.ID, SellerResponseID: resp.ID, SellerResponseVersion: version.Version,
			SellerResponsePayloadHash: payloadHash, SellerFacingHash: sellerHash, StoreID: resp.StoreID, Currency: version.Currency, GoodsAmount: version.GoodsAmount,
			ShippingAmount: version.ShippingAmount, TaxAmount: version.TaxAmount, AcceptedDealPrice: version.TotalAmount, ClientRequestID: in.ClientRequestID,
			OrderNo: placed.OrderNo, PaymentDeadline: placed.PaymentDueAt, Now: now,
		})
		if err != nil {
			return fmt.Errorf("quote：寫入接受單：%w", err)
		}
		if n == 0 {
			return errAcceptanceConflict
		}
		out = acceptanceOf(acceptanceID, resp.ID, version.Version, version.Currency, version.TotalAmount, now, placed.OrderNo, placed.PaymentDueAt)
		return nil
	})
	if err != nil {
		return model.Acceptance{}, err
	}
	return out, nil
}

func (s Service) lockParties(ctx context.Context, buyerID, storeID int64) error {
	if err := s.Buyers.LockActive(ctx, buyerID); err != nil {
		if unavailable(err) {
			return apperr.FailedPrecondition("the buyer cannot place orders").WithReason(apperr.ReasonRfqBuyerInactive)
		}
		return err
	}
	if err := s.Stores.LockOpen(ctx, storeID); err != nil {
		if unavailable(err) {
			return apperr.FailedPrecondition("the store is not open").WithReason(apperr.ReasonRfqStoreNotOpen)
		}
		return err
	}
	return nil
}

func unavailable(err error) bool {
	k := apperr.KindOf(err)
	return k == apperr.KindNotFound || k == apperr.KindFailedPrecondition
}

func orderInput(ctx context.Context, q *store.Queries, in AcceptInput, published, current store.ProcurementRequestRevision) (ordering.AcceptanceOrderInput, error) {
	var zero ordering.AcceptanceOrderInput
	if current.ShipToID == nil || current.RegionCode == nil || current.AdministrativeArea == nil || current.Locality == nil {
		return zero, fmt.Errorf("quote：需求版本 %s 沒有完整的收件地區", current.ID)
	}
	shipTo, err := q.GetShipTo(ctx, store.GetShipToParams{ID: *current.ShipToID, RequestID: in.RequestID, BuyerID: &in.BuyerID})
	if err != nil {
		return zero, fmt.Errorf("quote：讀取收件明細 %s：%w", *current.ShipToID, err)
	}
	if shipTo.ErasedAt != nil {
		return zero, apperr.FailedPrecondition("the delivery address of this request was erased")
	}
	if shipTo.ReceiverName == nil || shipTo.ReceiverPhone == nil || shipTo.PostalCode == nil || shipTo.AddressLine1 == nil {
		return zero, fmt.Errorf("quote：收件明細 %s 缺欄位", shipTo.ID)
	}
	lines := []string{*shipTo.AddressLine1}
	if shipTo.AddressLine2 != nil {
		lines = append(lines, *shipTo.AddressLine2)
	}
	title := published.ItemResolutionLabel
	if title == nil || *title == "" {
		title = published.Item
	}
	if title == nil {
		return zero, fmt.Errorf("quote：需求版本 %s 沒有品項", published.ID)
	}
	return ordering.AcceptanceOrderInput{
		ReceiverName: *shipTo.ReceiverName, ReceiverPhone: *shipTo.ReceiverPhone, ProductTitle: *title,
		Destination: postaladdr.Address{
			RegionCode: *current.RegionCode, PostalCode: *shipTo.PostalCode, AdministrativeArea: *current.AdministrativeArea, Locality: *current.Locality, Lines: lines,
		},
	}, nil
}

func acceptanceOf(id, responseID uuid.UUID, version int32, currency string, price int64, acceptedAt time.Time, orderNo string, deadline time.Time) model.Acceptance {
	out := model.Acceptance{
		ID: id, SellerResponseID: responseID, Version: version, Currency: currency, AcceptedDealPrice: price, AcceptedAt: acceptedAt, OrderNo: orderNo,
	}
	if price > 0 {
		out.PaymentDeadline = &deadline
	}
	return out
}

func (s Service) OnOrderCancelled(ctx context.Context, e ordering.OrderCancelled) error {
	if _, err := store.New(s.DB.Conn(ctx)).CancelAcceptanceByOrderNo(ctx, store.CancelAcceptanceByOrderNoParams{OrderNo: e.OrderNo, Now: s.Now()}); err != nil {
		return fmt.Errorf("quote：解除訂單 %s 的成交：%w", e.OrderNo, err)
	}
	return nil
}

func (s Service) OnOrderShipped(ctx context.Context, e ordering.OrderShipped) error {
	if _, err := store.New(s.DB.Conn(ctx)).MarkAcceptanceShipped(ctx, store.MarkAcceptanceShippedParams{OrderNo: e.OrderNo, ShippedAt: e.ShippedAt, Now: s.Now()}); err != nil {
		return fmt.Errorf("quote：記錄訂單 %s 的出貨：%w", e.OrderNo, err)
	}
	return nil
}

func lockAndCompareRequest(ctx context.Context, q *store.Queries, in AcceptInput, approvalID uuid.UUID) (bool, store.ProcurementRequestRevision, *store.ProcurementRequestRevision, error) {
	approval, published, err := publishedRequest(ctx, q, in.BuyerID, in.RequestID, approvalID)
	if err != nil {
		return false, published, nil, err
	}
	current, err := lockCurrentRevision(ctx, q, in)
	if err != nil {
		return false, published, nil, err
	}
	changed, err := rfq.RequestChanged(approval, published, current)
	return changed, published, current, err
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
	out := acceptanceOf(a.ID, a.SellerResponseID, a.SellerResponseVersion, a.Currency, a.AcceptedDealPrice, a.AcceptedAt, a.OrderNo, a.PaymentDeadline)
	out.Replayed = true
	return out, true, nil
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
	if err == nil {
		e = e.WithMetadata("orderNo", live.OrderNo)
	}
	return e
}
