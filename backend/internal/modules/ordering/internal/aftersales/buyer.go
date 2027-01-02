package aftersales

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type CreateReturnInput struct {
	Owner          model.Owner
	OrderNo        string
	Reason         model.ReturnReasonCode
	Description    string
	EvidenceTokens []string
	RequestID      uuid.UUID
}

type ReportNotReceivedInput struct {
	Owner       model.Owner
	OrderNo     string
	Description string
	RequestID   uuid.UUID
}

type ShipReturnInput struct {
	BuyerID     ids.BuyerID
	ReturnID    ids.ReturnRequestID
	Carrier     model.Carrier
	CarrierName string
	TrackingNo  string
}

func optionalText(l uitext.Locale, field, v string, limit int) (*string, error) {
	v = trimtext.Trim(v)
	if utf8.RuneCountInString(v) > limit {
		return nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingTextTooLong(l, text.OrderingTextTooLongArgs{Max: limit})).On(field)
	}
	if v == "" {
		return nil, nil
	}
	return &v, nil
}

func checkEvidenceTokens(l uitext.Locale, tokens []string) error {
	if len(tokens) > model.MaxAfterSaleEvidence {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("at most %d photos", model.MaxAfterSaleEvidence)).On("evidence_staged_tokens").
			WithReason(apperr.ReasonAfterSaleEvidenceLimit)
	}
	for i, token := range tokens {
		if trimtext.Trim(token) == "" || slices.Contains(tokens[:i], token) {
			return apperr.ForUser(apperr.KindInvalidInput, text.OrderingEvidencePhotoDuplicate(l)).On(apperr.IndexedField("evidence_staged_tokens", i))
		}
	}
	return nil
}

func (s *Service) confirmEvidence(ctx context.Context, accountID ids.AccountID, tokens []string) ([]media.ConfirmedAsset, error) {
	items := make([]media.ConfirmItem, len(tokens))
	for i, token := range tokens {
		items[i] = media.ConfirmItem{Field: apperr.IndexedField("evidence_staged_tokens", i), Token: token}
	}
	return media.ConfirmFields(ctx, s.d.Media, media.Uploader{AccountID: accountID}, items, media.VisibilitySecure)
}

func (s *Service) insertEvidence(ctx context.Context, returnID ids.ReturnRequestID, role model.EvidenceRole, assets []media.ConfirmedAsset) error {
	for _, a := range assets {
		if err := s.q(ctx).InsertAfterSaleEvidence(ctx, store.InsertAfterSaleEvidenceParams{
			ID: ids.New[ids.AfterSaleEvidenceID](s.d.NewID), ReturnRequestID: &returnID, AssetID: a.ID, Role: string(role),
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) acceptsAfterSale(ctx context.Context, o order) (int64, error) {
	if model.Status(o.Status) != model.StatusShipped || o.PayableAmount <= 0 || o.CompletionDueAt == nil || o.ShippedAt == nil {
		return 0, notAllowed()
	}
	q := s.q(ctx)
	open, err := q.HasOpenAfterSale(ctx, o.ID)
	if err != nil {
		return 0, err
	}
	if open != nil && *open {
		return 0, alreadyOpen()
	}
	money, err := q.GetOrderRefundable(ctx, o.ID)
	if err != nil {
		return 0, err
	}
	counts, err := q.CountReturnRequests(ctx, o.ID)
	if err != nil {
		return 0, err
	}
	if money.FullyRefunded || counts.Received > 0 {
		return 0, notAllowed()
	}
	return money.Refundable, nil
}

func found[I any](id I, err error) (I, bool, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		var zero I
		return zero, false, nil
	}
	return id, err == nil, err
}

func (s *Service) replayedReturn(ctx context.Context, orderID ids.OrderID, requestID uuid.UUID) (ids.ReturnRequestID, bool, error) {
	return found(s.q(ctx).GetReturnRequestByRequestID(ctx, store.GetReturnRequestByRequestIDParams{OrderID: orderID, RequestID: requestID}))
}

func (s *Service) replayedReport(ctx context.Context, orderID ids.OrderID, requestID uuid.UUID) (ids.NotReceivedReportID, bool, error) {
	return found(s.q(ctx).GetNotReceivedReportByRequestID(ctx, store.GetNotReceivedReportByRequestIDParams{OrderID: orderID, RequestID: requestID}))
}

func (s *Service) CreateReturnRequest(ctx context.Context, in CreateReturnInput) (ids.ReturnRequestID, error) {
	orderNo := trimtext.Trim(in.OrderNo)
	if in.Owner.BuyerID.IsZero() || orderNo == "" {
		return ids.ReturnRequestID{}, orderNotFound(ctx)
	}
	if !in.Reason.Valid() {
		return ids.ReturnRequestID{}, apperr.ForUser(apperr.KindInvalidInput, text.OrderingReturnReasonRequired(uitext.LocaleFrom(ctx))).On("reason")
	}
	if in.RequestID == (uuid.UUID{}) {
		return ids.ReturnRequestID{}, apperr.ForUser(apperr.KindInvalidInput, text.OrderingRequestIdRequired(uitext.LocaleFrom(ctx))).On("request_id")
	}
	description, err := optionalText(uitext.LocaleFrom(ctx), "description", in.Description, model.MaxCreateReturnRequestRequestDescriptionRunes)
	if err != nil {
		return ids.ReturnRequestID{}, err
	}
	if err := checkEvidenceTokens(uitext.LocaleFrom(ctx), in.EvidenceTokens); err != nil {
		return ids.ReturnRequestID{}, err
	}
	ref, err := s.orderRef(ctx, orderNo, buyerIs(in.Owner.BuyerID))
	if err != nil {
		return ids.ReturnRequestID{}, err
	}
	if id, ok, err := s.replayedReturn(ctx, ref.ID, in.RequestID); err != nil || ok {
		return id, err
	}
	var id ids.ReturnRequestID
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		assets, err := s.confirmEvidence(ctx, in.Owner.AccountID, in.EvidenceTokens)
		if err != nil {
			return err
		}
		o, err := s.lockOrder(ctx, ref.ID)
		if err != nil {
			return err
		}
		if _, ok, err := s.replayedReturn(ctx, o.ID, in.RequestID); err != nil {
			return err
		} else if ok {
			return errReplayed
		}
		refundable, err := s.acceptsAfterSale(ctx, o)
		if err != nil {
			return err
		}
		counts, err := s.q(ctx).CountReturnRequests(ctx, o.ID)
		if err != nil {
			return err
		}
		if counts.Total >= model.MaxReturnRequests {
			return limitReached()
		}
		now := s.now()
		due := now.Add(model.ReturnRespondWindow)
		id = ids.New[ids.ReturnRequestID](s.d.NewID)
		if err := s.q(ctx).InsertReturnRequest(ctx, store.InsertReturnRequestParams{
			ID: id, OrderID: o.ID, RequestID: in.RequestID, ReasonCode: string(in.Reason), Description: description,
			RequestedAt: now, RespondDueAt: due,
		}); err != nil {
			return err
		}
		if err := s.insertEvidence(ctx, id, model.EvidenceBuyerClaim, assets); err != nil {
			return err
		}
		facts := s.facts(o, id.UUID(), now)
		facts.Amount, facts.Reason, facts.DueAt = refundable, string(in.Reason), &due
		return publish(ctx, s, o, model.ReturnRequestOpened{AfterSaleFacts: facts})
	})
	if err != nil {
		if existing, ok, lookupErr := s.replayedReturn(ctx, ref.ID, in.RequestID); lookupErr == nil && ok {
			return existing, nil
		}
		return ids.ReturnRequestID{}, err
	}
	return id, nil
}

func (s *Service) ReportNotReceived(ctx context.Context, in ReportNotReceivedInput) (ids.NotReceivedReportID, error) {
	orderNo := trimtext.Trim(in.OrderNo)
	if in.Owner.BuyerID.IsZero() || orderNo == "" {
		return ids.NotReceivedReportID{}, orderNotFound(ctx)
	}
	if in.RequestID == (uuid.UUID{}) {
		return ids.NotReceivedReportID{}, apperr.ForUser(apperr.KindInvalidInput, text.OrderingRequestIdRequired(uitext.LocaleFrom(ctx))).On("request_id")
	}
	description, err := optionalText(uitext.LocaleFrom(ctx), "description", in.Description, model.MaxReportNotReceivedRequestDescriptionRunes)
	if err != nil {
		return ids.NotReceivedReportID{}, err
	}
	ref, err := s.orderRef(ctx, orderNo, buyerIs(in.Owner.BuyerID))
	if err != nil {
		return ids.NotReceivedReportID{}, err
	}
	var id ids.NotReceivedReportID
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		o, err := s.lockOrder(ctx, ref.ID)
		if err != nil {
			return err
		}
		if existing, ok, err := s.replayedReport(ctx, o.ID, in.RequestID); err != nil || ok {
			id = existing
			return err
		}
		refundable, err := s.acceptsAfterSale(ctx, o)
		if err != nil {
			return err
		}
		if o.ReceiptConfirmedAt != nil {
			return notAllowed()
		}
		reports, err := s.q(ctx).CountNotReceivedReports(ctx, o.ID)
		if err != nil {
			return err
		}
		if reports >= model.MaxNotReceivedReports {
			return limitReached()
		}
		reportable, err := s.transitEnd(ctx, o, *o.ShippedAt)
		if err != nil {
			return err
		}
		now := s.now()
		if now.Before(reportable) {
			return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the parcel is not overdue yet").
				WithReason(apperr.ReasonNotReceivedTooEarly).
				WithMetadata("reportableAt", reportable.UTC().Format(time.RFC3339))
		}
		due := now.Add(model.ReturnRespondWindow)
		id = ids.New[ids.NotReceivedReportID](s.d.NewID)
		if err := s.q(ctx).InsertNotReceivedReport(ctx, store.InsertNotReceivedReportParams{
			ID: id, OrderID: o.ID, RequestID: in.RequestID, Description: description, ReportedAt: now, RespondDueAt: due,
		}); err != nil {
			return err
		}
		facts := s.facts(o, id.UUID(), now)
		facts.Amount, facts.DueAt = refundable, &due
		return publish(ctx, s, o, model.NotReceivedOpened{AfterSaleFacts: facts})
	})
	if err != nil {
		return ids.NotReceivedReportID{}, err
	}
	return id, nil
}

func (s *Service) WithdrawAfterSale(ctx context.Context, buyerID ids.BuyerID, id uuid.UUID) error {
	ref, err := s.afterSaleRef(ctx, id, buyerIs(buyerID))
	if err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		o, err := s.lockOrder(ctx, ref.OrderID)
		if err != nil {
			return err
		}
		q := s.q(ctx)
		now := s.now()
		kind := model.AfterSaleReturn
		r, err := q.LockReturnRequest(ctx, ids.From[ids.ReturnRequestID](id))
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			report, err := s.lockReport(ctx, ids.From[ids.NotReceivedReportID](id))
			if err != nil {
				return err
			}
			if model.NotReceivedStatus(report.Status) == model.NotReceivedWithdrawn {
				return nil
			}
			if !model.NotReceivedStatus(report.Status).Open() || !now.Before(report.RespondDueAt) {
				return statusInvalid()
			}
			if err := changed(q.WithdrawNotReceivedReport(ctx, store.WithdrawNotReceivedReportParams{ID: ids.From[ids.NotReceivedReportID](id), At: &now})); err != nil {
				return err
			}
			kind = model.AfterSaleNotReceived
		case err != nil:
			return err
		default:
			if model.ReturnStatus(r.Status) == model.ReturnWithdrawn {
				return nil
			}
			if model.ReturnStatus(r.Status) != model.ReturnRequested || !now.Before(r.RespondDueAt) {
				return statusInvalid()
			}
			if err := changed(q.WithdrawReturnRequest(ctx, store.WithdrawReturnRequestParams{ID: ids.From[ids.ReturnRequestID](id), At: &now})); err != nil {
				return err
			}
		}
		if err := s.extendCompletion(ctx, o, model.CompletionAfterSaleClosed, now); err != nil {
			return err
		}
		facts, err := s.openFacts(ctx, o, id, now)
		if err != nil {
			return err
		}
		return publish(ctx, s, o, model.AfterSaleWithdrawn{AfterSaleFacts: facts, Type: kind})
	})
}

func returnShipment(l uitext.Locale, r store.LockReturnRequestRow, in ShipReturnInput) (store.ShipReturnRequestParams, error) {
	if r.ReturnCarrierCode == nil {
		details, err := model.NewCarrierDetails(l, in.Carrier, in.CarrierName, in.TrackingNo)
		if err != nil {
			return store.ShipReturnRequestParams{}, err
		}
		code := string(details.Carrier)
		return store.ShipReturnRequestParams{CarrierCode: &code, CarrierName: details.StoredName, TrackingNo: &details.TrackingNo}, nil
	}
	var given []string
	if in.Carrier != "" {
		given = append(given, "carrier")
	}
	if trimtext.Trim(in.CarrierName) != "" {
		given = append(given, "carrier_name")
	}
	if trimtext.Trim(in.TrackingNo) != "" {
		given = append(given, "tracking_no")
	}
	if len(given) > 0 {
		return store.ShipReturnRequestParams{}, apperr.ForUser(apperr.KindInvalidInput, text.OrderingReturnShipmentFixedByLabel(l)).On(given...)
	}
	return store.ShipReturnRequestParams{CarrierCode: r.ReturnCarrierCode, CarrierName: r.ReturnCarrierName, TrackingNo: r.ReturnTrackingNo}, nil
}

func (s *Service) ShipReturn(ctx context.Context, in ShipReturnInput) error {
	return s.onReturn(ctx, in.ReturnID, buyerIs(in.BuyerID), func(ctx context.Context, o order, r store.LockReturnRequestRow) error {
		if r.ShippedBackAt != nil {
			return nil
		}
		now := s.now()
		if model.ReturnStatus(r.Status) != model.ReturnApproved || r.ShipBackDueAt == nil || !now.Before(*r.ShipBackDueAt) {
			return statusInvalid()
		}
		params, err := returnShipment(uitext.LocaleFrom(ctx), r, in)
		if err != nil {
			return err
		}
		transit, err := s.transitEnd(ctx, o, now)
		if err != nil {
			return err
		}
		due := transit.Add(model.ReturnConfirmGrace)
		params.ID, params.ShippedBackAt, params.ConfirmDueAt = r.ID, &now, &due
		if err := changed(s.q(ctx).ShipReturnRequest(ctx, params)); err != nil {
			return err
		}
		facts, err := s.openFacts(ctx, o, r.ID.UUID(), now)
		if err != nil {
			return err
		}
		facts.Reason, facts.DueAt = r.ReasonCode, &due
		return publish(ctx, s, o, model.ReturnShipped{AfterSaleFacts: facts})
	})
}
