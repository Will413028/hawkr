package quote

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/rfq"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type AcceptInput struct {
	BuyerID                                int64
	RequestID, ClientRequestID, ResponseID uuid.UUID
	ExpectedVersion                        int32
	ExpectedSellerFacingHash               string
	Recipient                              ordering.ShippingRecipient
}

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
	recipient, err := ordering.NormalizeRecipient(uitext.LocaleFrom(ctx), in.Recipient)
	if err != nil {
		return model.Acceptance{}, err
	}
	in.Recipient = recipient
	hash := requestHash(in)
	out, err := s.acceptOnce(ctx, in, hash)
	if !errors.Is(err, errAcceptanceConflict) {
		return out, err
	}
	if out, found, err := replay(ctx, store.New(s.DB.Conn(ctx)), in, hash); err != nil || found {
		return out, err
	}
	return model.Acceptance{}, errAcceptanceConflict
}

func requestHash(in AcceptInput) []byte {
	h := idempotency.New()
	h.Put(in.RequestID.String(), in.ResponseID.String(), strconv.Itoa(int(in.ExpectedVersion)), in.ExpectedSellerFacingHash)
	r := in.Recipient
	h.Put(r.ReceiverName, r.ReceiverPhone, r.Destination.RegionCode, r.Destination.PostalCode, r.Destination.AdministrativeArea, r.Destination.Locality)
	h.Put(strconv.Itoa(len(r.Destination.Lines)))
	h.Put(r.Destination.Lines...)
	return h.Sum()
}

func (s Service) acceptOnce(ctx context.Context, in AcceptInput, hash []byte) (model.Acceptance, error) {
	var out model.Acceptance
	err := s.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.DB.Conn(ctx))
		var err error
		var found bool
		if out, found, err = replay(ctx, q, in, hash); err != nil || found {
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
		changed, published, err := lockAndCompareRequest(ctx, q, in, pub.ApprovalID)
		if err != nil {
			return err
		}
		if err := lockLiveConversation(ctx, q, in.RequestID); err != nil {
			return err
		}
		if _, err := q.GetLiveAcceptance(ctx, store.GetLiveAcceptanceParams{RequestID: in.RequestID, BuyerID: &in.BuyerID}); err == nil {
			out, err = replayOrCollide(ctx, q, in, hash)
			return err
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("quote：讀取進行中的成交：%w", err)
		}
		if changed {
			return VersionConflict("the request changed after it was published", TargetPublication)
		}
		if !sameArea(published, in.Recipient) {
			return apperr.FailedPrecondition("the delivery address is outside the area the rfq was published for").WithReason(apperr.ReasonRfqDestinationMismatch)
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
		order, err := orderInput(published, in.Recipient)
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
			ShippingAmount: version.ShippingAmount, TaxAmount: version.TaxAmount, AcceptedDealPrice: version.TotalAmount, ClientRequestID: in.ClientRequestID, RequestHash: hash,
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

func sameArea(published store.ProcurementRequestRevision, r ordering.ShippingRecipient) bool {
	area := slots.FromRevision(published).Destination
	d := r.Destination
	return area != nil && area.RegionCode == d.RegionCode && area.AdministrativeArea == d.AdministrativeArea && area.Locality == d.Locality
}

func orderInput(published store.ProcurementRequestRevision, recipient ordering.ShippingRecipient) (ordering.AcceptanceOrderInput, error) {
	title := published.ItemResolutionLabel
	if title == nil || *title == "" {
		title = published.Item
	}
	if title == nil {
		return ordering.AcceptanceOrderInput{}, fmt.Errorf("quote：需求版本 %s 沒有品項", published.ID)
	}
	return ordering.AcceptanceOrderInput{Recipient: recipient, ProductTitle: *title}, nil
}

func lockLiveConversation(ctx context.Context, q *store.Queries, requestID uuid.UUID) error {
	deleted, err := q.LockRequestConversationDeleted(ctx, requestID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("quote：鎖需求 %s 的對話列：%w", requestID, err)
	}
	if deleted || err != nil {
		return apperr.NotFound("找不到這張需求的對話")
	}
	return nil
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

func lockAndCompareRequest(ctx context.Context, q *store.Queries, in AcceptInput, approvalID uuid.UUID) (bool, store.ProcurementRequestRevision, error) {
	approval, published, err := publishedRequest(ctx, q, in.BuyerID, in.RequestID, approvalID)
	if err != nil {
		return false, published, err
	}
	current, err := lockCurrentRevision(ctx, q, in)
	if err != nil {
		return false, published, err
	}
	changed, err := rfq.RequestChanged(approval, published, current)
	return changed, published, err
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

func replay(ctx context.Context, q *store.Queries, in AcceptInput, hash []byte) (model.Acceptance, bool, error) {
	a, err := q.GetAcceptanceByClientRequest(ctx, store.GetAcceptanceByClientRequestParams{BuyerID: &in.BuyerID, ClientRequestID: in.ClientRequestID})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Acceptance{}, false, nil
	}
	if err != nil {
		return model.Acceptance{}, false, fmt.Errorf("quote：讀取接受單的冪等鍵：%w", err)
	}
	if !bytes.Equal(a.RequestHash, hash) {
		return model.Acceptance{}, false, IdempotencyMismatch()
	}
	out := acceptanceOf(a.ID, a.SellerResponseID, a.SellerResponseVersion, a.Currency, a.AcceptedDealPrice, a.AcceptedAt, a.OrderNo, a.PaymentDeadline)
	out.Replayed = true
	return out, true, nil
}

func replayOrCollide(ctx context.Context, q *store.Queries, in AcceptInput, hash []byte) (model.Acceptance, error) {
	out, found, err := replay(ctx, q, in, hash)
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
