package aftersales

import (
	"context"
	"errors"
	"strconv"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type ReturnLabelInput struct {
	StagedToken string
	Carrier     model.Carrier
	CarrierName string
	TrackingNo  string
}

type ApproveReturnInput struct {
	StoreID   ids.StoreID
	AccountID ids.AccountID
	ReturnID  ids.ReturnRequestID
	Address   model.ShippingRecipient
	Payer     model.ReturnShippingPayer
	Label     *ReturnLabelInput
}

type ConfirmReturnInput struct {
	StoreID        ids.StoreID
	AccountID      ids.AccountID
	ReturnID       ids.ReturnRequestID
	Currency       string
	Amount         int64
	Reason         string
	EvidenceTokens []string
}

type SellerRefundInput struct {
	StoreID  ids.StoreID
	OrderNo  string
	Currency string
	Amount   int64
	Reason   string
	Actor    *delegatedactor.Actor
}

func requiredText(l uitext.Locale, field, v string, limit int) (string, error) {
	v = trimtext.Trim(v)
	if n := utf8.RuneCountInString(v); n < 1 || n > limit {
		return "", apperr.ForUser(apperr.KindInvalidInput, text.OrderingTextRequired(l, text.OrderingTextRequiredArgs{Max: limit})).On(field)
	}
	return v, nil
}

func amountExceeded(currency string, limit int64) error {
	return apperr.DeveloperOnly(apperr.KindInvalidInput, "refund exceeds the refundable amount").On("refund_amount").
		WithReason(apperr.ReasonRefundAmountExceeded).
		WithMetadata("maxAmountMinor", strconv.FormatInt(limit, 10)).
		WithMetadata("currency", currency)
}

func optional(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func returnSnapshot(o order, a model.ShippingRecipient, payer model.ReturnShippingPayer) store.ApproveReturnRequestParams {
	line1, line2 := a.AddressLines()
	p := string(payer)
	return store.ApproveReturnRequestParams{
		ReceiverName: optional(a.ReceiverName), ReceiverPhone: optional(a.ReceiverPhone),
		RegionCode: optional(a.Destination.RegionCode), PostalCode: optional(a.Destination.PostalCode),
		AdministrativeArea: optional(a.Destination.AdministrativeArea), Locality: optional(a.Destination.Locality),
		AddressLine1: &line1, AddressLine2: line2, ShippingPayer: &p,
	}
}

func (s *Service) approve(ctx context.Context, o order, r store.LockReturnRequestRow, params store.ApproveReturnRequestParams, respondedBySeller bool) error {
	now := s.now()
	due := now.Add(model.ShipBackWindow)
	params.ID, params.ShipBackDueAt = r.ID, &due
	if respondedBySeller {
		params.RespondedAt = &now
	}
	if err := changed(s.q(ctx).ApproveReturnRequest(ctx, params)); err != nil {
		return err
	}
	facts, err := s.openFacts(ctx, o, r.ID.UUID(), now)
	if err != nil {
		return err
	}
	facts.Reason, facts.DueAt, facts.Auto = r.ReasonCode, &due, !respondedBySeller
	return publish(ctx, s, o, model.ReturnRequestApproved{AfterSaleFacts: facts, HasReturnLabel: params.CarrierCode != nil})
}

type receipt struct {
	amount          int64
	shortReason     string
	by              model.ReturnReceivedBy
	sellerResponded bool
}

func (s *Service) receive(ctx context.Context, o order, r store.LockReturnRequestRow, in receipt) error {
	now := s.now()
	by := string(in.by)
	params := store.ReceiveReturnRequestParams{
		ID: r.ID, FromStatus: r.Status, At: &now, RefundAmount: &in.amount, ShortRefundReason: optional(in.shortReason), ReceivedBy: &by,
	}
	if in.sellerResponded {
		params.RespondedAt = &now
	}
	if err := changed(s.q(ctx).ReceiveReturnRequest(ctx, params)); err != nil {
		return err
	}
	if err := s.extendCompletion(ctx, o, model.CompletionAfterSaleClosed, now); err != nil {
		return err
	}
	if err := s.enqueueRefund(ctx, o, in.amount, model.ReturnRefundKey(r.ID)); err != nil {
		return err
	}
	facts := s.facts(o, r.ID.UUID(), now)
	facts.Amount, facts.Reason, facts.Auto = in.amount, in.shortReason, in.by == model.ReceivedByDeadline
	return publish(ctx, s, o, model.ReturnReceiptConfirmed{AfterSaleFacts: facts, ShippedBack: r.ShippedBackAt != nil})
}

func (s *Service) refundable(ctx context.Context, o order) (int64, error) {
	money, err := s.q(ctx).GetOrderRefundable(ctx, o.ID)
	return money.Refundable, err
}

func approvedBySeller(r store.LockReturnRequestRow) bool {
	return r.RespondedAt != nil && model.ReturnStatus(r.Status) != model.ReturnRejected && r.ShipBackDueAt != nil
}

func underReturnLabel(err error) error {
	var e *apperr.Error
	if !errors.As(err, &e) {
		return err
	}
	violations := e.FieldViolations()
	for i := range violations {
		violations[i].Field = "return_label." + violations[i].Field
	}
	return e.ForwardAsInvalidInput(violations...)
}

func returnShippingPayer(l uitext.Locale, reason model.ReturnReasonCode, chosen model.ReturnShippingPayer) (model.ReturnShippingPayer, error) {
	if reason.SellerPaysShipping() {
		if chosen == model.ShippingPaidByBuyer {
			return "", apperr.ForUser(apperr.KindInvalidInput, text.OrderingReturnShippingSellerPays(l)).On("shipping_payer")
		}
		return model.ShippingPaidBySeller, nil
	}
	if chosen != model.ShippingPaidByBuyer && chosen != model.ShippingPaidBySeller {
		return "", apperr.ForUser(apperr.KindInvalidInput, text.OrderingReturnShippingPayerRequired(l)).On("shipping_payer")
	}
	return chosen, nil
}

func checkReturnLabelPresence(l uitext.Locale, payer model.ReturnShippingPayer, label *ReturnLabelInput) error {
	if payer == model.ShippingPaidBySeller && label == nil {
		return apperr.ForUser(apperr.KindInvalidInput, text.OrderingReturnLabelRequired(l)).On("return_label")
	}
	if payer == model.ShippingPaidByBuyer && label != nil {
		return apperr.ForUser(apperr.KindInvalidInput, text.OrderingReturnLabelNotAllowed(l)).On("return_label")
	}
	return nil
}

func (s *Service) ApproveReturnRequest(ctx context.Context, in ApproveReturnInput) error {
	var details model.CarrierDetails
	if in.Label != nil {
		var err error
		if details, err = model.NewCarrierDetails(uitext.LocaleFrom(ctx), in.Label.Carrier, in.Label.CarrierName, in.Label.TrackingNo); err != nil {
			return underReturnLabel(err)
		}
	}
	ref, err := s.afterSaleRef(ctx, in.ReturnID.UUID(), storeIs(in.StoreID))
	if err != nil {
		return err
	}
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		var assets []media.ConfirmedAsset
		if in.Label != nil {
			var err error
			assets, err = media.ConfirmFields(ctx, s.d.Media, media.Uploader{AccountID: in.AccountID},
				[]media.ConfirmItem{{Field: "return_label.staged_token", Token: in.Label.StagedToken}}, media.VisibilitySecure)
			if err != nil {
				return err
			}
		}
		o, err := s.lockOrder(ctx, ref.OrderID)
		if err != nil {
			return err
		}
		r, err := s.lockReturn(ctx, in.ReturnID)
		if err != nil {
			return err
		}
		if approvedBySeller(r) {
			return errReplayed
		}
		if model.ReturnStatus(r.Status) != model.ReturnRequested || !s.now().Before(r.RespondDueAt) {
			return statusInvalid()
		}
		payer, err := returnShippingPayer(uitext.LocaleFrom(ctx), model.ReturnReasonCode(r.ReasonCode), in.Payer)
		if err != nil {
			return err
		}
		if err := checkReturnLabelPresence(uitext.LocaleFrom(ctx), payer, in.Label); err != nil {
			return err
		}
		address, err := s.d.Normalize(uitext.LocaleFrom(ctx), in.Address)
		if err != nil {
			return err
		}
		params := returnSnapshot(o, address, payer)
		if in.Label != nil {
			code := string(details.Carrier)
			params.CarrierCode, params.CarrierName, params.TrackingNo = &code, details.StoredName, &details.TrackingNo
			if err := s.insertEvidence(ctx, r.ID, model.EvidenceReturnLabel, assets); err != nil {
				return err
			}
		}
		return s.approve(ctx, o, r, params, true)
	})
	if err == nil {
		return nil
	}
	if r, lookupErr := s.q(ctx).LockReturnRequest(ctx, in.ReturnID); lookupErr == nil && approvedBySeller(r) {
		return nil
	}
	return err
}

func (s *Service) RejectReturnRequest(ctx context.Context, storeID ids.StoreID, id ids.ReturnRequestID, reason string) error {
	reason, err := requiredText(uitext.LocaleFrom(ctx), "reason", reason, model.MaxRejectReturnRequestRequestReasonRunes)
	if err != nil {
		return err
	}
	return s.onReturn(ctx, id, storeIs(storeID), func(ctx context.Context, o order, r store.LockReturnRequestRow) error {
		if model.ReturnStatus(r.Status) == model.ReturnRejected {
			return nil
		}
		now := s.now()
		if model.ReturnStatus(r.Status) != model.ReturnRequested || !now.Before(r.RespondDueAt) {
			return statusInvalid()
		}
		if !model.ReturnReasonCode(r.ReasonCode).Rejectable() {
			return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "this return reason cannot be rejected").WithReason(apperr.ReasonReturnRejectionNotAllowed)
		}
		if err := changed(s.q(ctx).RejectReturnRequest(ctx, store.RejectReturnRequestParams{ID: id, At: &now, RejectReason: &reason})); err != nil {
			return err
		}
		if err := s.extendCompletion(ctx, o, model.CompletionAfterSaleClosed, now); err != nil {
			return err
		}
		facts, err := s.openFacts(ctx, o, id.UUID(), now)
		if err != nil {
			return err
		}
		facts.Reason = reason
		return publish(ctx, s, o, model.ReturnRequestRejected{AfterSaleFacts: facts})
	})
}

func (s *Service) RefundReturnWithoutShipping(ctx context.Context, storeID ids.StoreID, id ids.ReturnRequestID) error {
	return s.onReturn(ctx, id, storeIs(storeID), func(ctx context.Context, o order, r store.LockReturnRequestRow) error {
		status := model.ReturnStatus(r.Status)
		if status == model.ReturnReceived && r.ShippedBackAt == nil && receivedBy(r) == model.ReceivedBySeller {
			return nil
		}
		if status != model.ReturnRequested || !s.now().Before(r.RespondDueAt) {
			return statusInvalid()
		}
		amount, err := s.refundable(ctx, o)
		if err != nil {
			return err
		}
		return s.receive(ctx, o, r, receipt{amount: amount, by: model.ReceivedBySeller, sellerResponded: true})
	})
}

func receivedBy(r store.LockReturnRequestRow) model.ReturnReceivedBy {
	if r.ReceivedBy == nil {
		return ""
	}
	return model.ReturnReceivedBy(*r.ReceivedBy)
}

func confirmedBySeller(r store.LockReturnRequestRow) bool {
	return model.ReturnStatus(r.Status) == model.ReturnReceived && r.ShippedBackAt != nil && receivedBy(r) == model.ReceivedBySeller
}

func (s *Service) ConfirmReturnReceipt(ctx context.Context, in ConfirmReturnInput) error {
	reason := trimtext.Trim(in.Reason)
	if utf8.RuneCountInString(reason) > model.MaxConfirmReturnReceiptRequestShortRefundReasonRunes {
		return apperr.ForUser(apperr.KindInvalidInput, text.OrderingTextTooLong(uitext.LocaleFrom(ctx), text.OrderingTextTooLongArgs{Max: model.MaxConfirmReturnReceiptRequestShortRefundReasonRunes})).On("short_refund_reason")
	}
	if err := checkEvidenceTokens(uitext.LocaleFrom(ctx), in.EvidenceTokens); err != nil {
		return err
	}
	ref, err := s.afterSaleRef(ctx, in.ReturnID.UUID(), storeIs(in.StoreID))
	if err != nil {
		return err
	}
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		assets, err := s.confirmEvidence(ctx, in.AccountID, in.EvidenceTokens)
		if err != nil {
			return err
		}
		o, err := s.lockOrder(ctx, ref.OrderID)
		if err != nil {
			return err
		}
		r, err := s.lockReturn(ctx, in.ReturnID)
		if err != nil {
			return err
		}
		if confirmedBySeller(r) {
			return errReplayed
		}
		if model.ReturnStatus(r.Status) != model.ReturnShippedBack || r.ConfirmDueAt == nil || !s.now().Before(*r.ConfirmDueAt) {
			return statusInvalid()
		}
		if in.Currency != o.Currency {
			return apperr.ForUser(apperr.KindInvalidInput, text.OrderingRefundCurrencyMismatch(uitext.LocaleFrom(ctx))).On("refund_amount")
		}
		limit, err := s.refundable(ctx, o)
		if err != nil {
			return err
		}
		if err := checkReturnRefund(uitext.LocaleFrom(ctx), o.Currency, in.Amount, limit, reason, assets); err != nil {
			return err
		}
		if err := s.insertEvidence(ctx, r.ID, model.EvidenceSellerInspection, assets); err != nil {
			return err
		}
		return s.receive(ctx, o, r, receipt{amount: in.Amount, shortReason: reason, by: model.ReceivedBySeller})
	})
	if err == nil {
		return nil
	}
	if r, lookupErr := s.q(ctx).LockReturnRequest(ctx, in.ReturnID); lookupErr == nil && confirmedBySeller(r) {
		return nil
	}
	return err
}

func checkReturnRefund(l uitext.Locale, currency string, amount, limit int64, reason string, assets []media.ConfirmedAsset) error {
	if amount > limit {
		return amountExceeded(currency, limit)
	}
	if minimum := model.MinimumReturnRefund(limit); amount < minimum {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "refund is below the floor").On("refund_amount").
			WithReason(apperr.ReasonRefundAmountTooLow).
			WithMetadata("minAmountMinor", strconv.FormatInt(minimum, 10)).
			WithMetadata("currency", currency)
	}
	if amount == limit {
		if reason != "" || len(assets) > 0 {
			return apperr.ForUser(apperr.KindInvalidInput, text.OrderingFullRefundTakesNoDeduction(l)).On("short_refund_reason")
		}
		return nil
	}
	if reason == "" {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "a deduction needs a reason").On("short_refund_reason").WithReason(apperr.ReasonRefundShortReasonRequired)
	}
	if len(assets) == 0 {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "a deduction needs a photo").On("evidence_staged_tokens").WithReason(apperr.ReasonAfterSaleEvidenceRequired)
	}
	return nil
}

func (s *Service) ExtendReturnConfirmation(ctx context.Context, storeID ids.StoreID, id ids.ReturnRequestID) error {
	return s.onReturn(ctx, id, storeIs(storeID), func(ctx context.Context, o order, r store.LockReturnRequestRow) error {
		if r.ConfirmExtendedAt != nil {
			return nil
		}
		now := s.now()
		if model.ReturnStatus(r.Status) != model.ReturnShippedBack || r.ConfirmDueAt == nil || !now.Before(*r.ConfirmDueAt) {
			return statusInvalid()
		}
		due := r.ConfirmDueAt.Add(model.ReturnConfirmExtended)
		if err := changed(s.q(ctx).ExtendReturnConfirmation(ctx, store.ExtendReturnConfirmationParams{ID: id, ConfirmDueAt: &due, ExtendedAt: &now})); err != nil {
			return err
		}
		facts, err := s.openFacts(ctx, o, id.UUID(), now)
		if err != nil {
			return err
		}
		facts.Reason, facts.DueAt = r.ReasonCode, &due
		return publish(ctx, s, o, model.ReturnConfirmationDelayed{AfterSaleFacts: facts})
	})
}

func (s *Service) approveReport(ctx context.Context, o order, id ids.NotReceivedReportID, bySeller bool) error {
	now := s.now()
	amount, err := s.refundable(ctx, o)
	if err != nil {
		return err
	}
	params := store.ApproveNotReceivedReportParams{ID: id, At: &now, RefundAmount: &amount}
	if bySeller {
		params.RespondedAt = &now
	}
	if err := changed(s.q(ctx).ApproveNotReceivedReport(ctx, params)); err != nil {
		return err
	}
	if err := s.extendCompletion(ctx, o, model.CompletionAfterSaleClosed, now); err != nil {
		return err
	}
	if err := s.enqueueRefund(ctx, o, amount, model.NotReceivedRefundKey(id)); err != nil {
		return err
	}
	facts := s.facts(o, id.UUID(), now)
	facts.Amount, facts.Auto = amount, !bySeller
	return publish(ctx, s, o, model.NotReceivedReportApproved{AfterSaleFacts: facts})
}

func (s *Service) ApproveNotReceivedReport(ctx context.Context, storeID ids.StoreID, id ids.NotReceivedReportID) error {
	return s.onReport(ctx, id, storeIs(storeID), func(ctx context.Context, o order, r store.LockNotReceivedReportRow) error {
		status := model.NotReceivedStatus(r.Status)
		if status == model.NotReceivedApproved && r.RespondedAt != nil {
			return nil
		}
		if !status.Open() || !s.now().Before(r.RespondDueAt) {
			return statusInvalid()
		}
		return s.approveReport(ctx, o, id, true)
	})
}

func (s *Service) RejectNotReceivedReport(ctx context.Context, storeID ids.StoreID, id ids.NotReceivedReportID, reason string) error {
	reason, err := requiredText(uitext.LocaleFrom(ctx), "reason", reason, model.MaxRejectNotReceivedReportRequestReasonRunes)
	if err != nil {
		return err
	}
	return s.onReport(ctx, id, storeIs(storeID), func(ctx context.Context, o order, r store.LockNotReceivedReportRow) error {
		status := model.NotReceivedStatus(r.Status)
		if status == model.NotReceivedRejected {
			return nil
		}
		now := s.now()
		if !status.Open() || !now.Before(r.RespondDueAt) {
			return statusInvalid()
		}
		if err := changed(s.q(ctx).RejectNotReceivedReport(ctx, store.RejectNotReceivedReportParams{ID: id, At: &now, RejectReason: &reason})); err != nil {
			return err
		}
		if err := s.extendCompletion(ctx, o, model.CompletionNotReceivedRejected, now); err != nil {
			return err
		}
		facts, err := s.openFacts(ctx, o, id.UUID(), now)
		if err != nil {
			return err
		}
		facts.Reason = reason
		return publish(ctx, s, o, model.NotReceivedReportRejected{AfterSaleFacts: facts})
	})
}

func (s *Service) RefundSellerOrder(ctx context.Context, in SellerRefundInput) (model.SellerRefund, error) {
	orderNo := trimtext.Trim(in.OrderNo)
	if in.StoreID.IsZero() || orderNo == "" {
		return model.SellerRefund{}, orderNotFound(ctx)
	}
	reason, err := requiredText(uitext.LocaleFrom(ctx), "reason", in.Reason, model.MaxRefundSellerOrderRequestReasonRunes)
	if err != nil {
		return model.SellerRefund{}, err
	}
	if in.Amount <= 0 {
		return model.SellerRefund{}, apperr.ForUser(apperr.KindInvalidInput, text.OrderingRefundAmountNotPositive(uitext.LocaleFrom(ctx))).On("amount")
	}
	ref, err := s.orderRef(ctx, orderNo, storeIs(in.StoreID))
	if err != nil {
		return model.SellerRefund{}, err
	}
	var out model.SellerRefund
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		o, err := s.lockOrder(ctx, ref.ID)
		if err != nil {
			return err
		}
		q := s.q(ctx)
		if model.Status(o.Status) != model.StatusShipped {
			return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "only a shipped, unfinished order can be refunded").WithReason(apperr.ReasonOrderStatusInvalid)
		}
		open, err := q.HasOpenAfterSale(ctx, o.ID)
		if err != nil {
			return err
		}
		if open != nil && *open {
			return alreadyOpen()
		}
		if in.Currency != o.Currency {
			return apperr.ForUser(apperr.KindInvalidInput, text.OrderingRefundCurrencyMismatch(uitext.LocaleFrom(ctx))).On("amount")
		}
		limit, err := s.refundable(ctx, o)
		if err != nil {
			return err
		}
		if in.Amount > limit {
			return amountExceeded(o.Currency, limit)
		}
		now := s.now()
		out = model.SellerRefund{ID: ids.New[ids.SellerRefundID](s.d.NewID), Amount: in.Amount, Reason: reason, CreatedAt: now}
		if err := q.InsertSellerRefund(ctx, store.InsertSellerRefundParams{
			ID: out.ID, OrderID: o.ID, Amount: in.Amount, Reason: reason, CreatedAt: now,
		}); err != nil {
			return err
		}
		if err := s.enqueueRefund(ctx, o, in.Amount, model.SellerRefundKey(out.ID)); err != nil {
			return err
		}
		facts := s.facts(o, out.ID.UUID(), now)
		facts.Amount, facts.Reason = in.Amount, reason
		return publish(ctx, s, o, model.SellerRefundIssued{AfterSaleFacts: facts, Actor: in.Actor})
	})
	if err != nil {
		return model.SellerRefund{}, err
	}
	return out, nil
}
