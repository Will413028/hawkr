package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	pkgmq "github.com/Will413028/hawkr/go-pkg/mq"
	"github.com/Will413028/hawkr/go-pkg/timeutil"
	"github.com/Will413028/hawkr/invoice-service/internal/client/amego"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/eventwire"
	"go.uber.org/zap"
)

func (u *Issuance) ClaimForSubmit(ctx context.Context, operationID int64) (bool, error) {
	now := u.now()
	return u.ClaimForSubmitAt(ctx, operationID, now, now.Add(u.cfg.IssueLease))
}

func (u *Issuance) ClaimForSubmitAt(ctx context.Context, operationID int64, now, leaseUntil time.Time) (bool, error) {
	claimed := false
	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		op, err := u.ops.GetByID(ctx, operationID)
		if err != nil {
			return err
		}
		ok, err := u.ops.Claim(ctx, operationID, now, leaseUntil)
		if err != nil || !ok {
			return err
		}
		if _, err := u.docs.MarkIssuing(ctx, op.DocumentID, now); err != nil {
			return err
		}
		if err := u.appendHistory(ctx, subjectOperation, op.ID, op.Status,
			codemeta.InvoiceOperationStatusSending.Value, "", "", now); err != nil {
			return err
		}
		claimed = true
		return nil
	})
	return claimed, err
}

func (u *Issuance) Submit(ctx context.Context, operationID int64) error {
	op, err := u.ops.GetByID(ctx, operationID)
	if err != nil {
		return err
	}
	if op.Status != codemeta.InvoiceOperationStatusSending.Value {
		return fmt.Errorf("invoice: operation %d is %s, expected SENDING (claim first)", op.ID, op.Status)
	}

	doc, err := u.docs.GetByID(ctx, op.DocumentID)
	if err != nil {
		return err
	}

	if doc.ProviderInvoiceNo != nil && *doc.ProviderInvoiceNo != "" {
		return u.settleIssued(ctx, doc, op, &amego.IssueResult{
			InvoiceNumber: *doc.ProviderInvoiceNo,
			RandomNumber:  derefString(doc.ProviderRandomCode),
		}, u.now())
	}

	if doc.FulfillmentMode == codemeta.InvoiceFulfillmentModePlatformReceipt.Value {
		return u.settleReceipt(ctx, doc, op, u.now())
	}

	if doc.FulfillmentMode != codemeta.InvoiceFulfillmentModeAmegoAuto.Value {
		return u.settlePermanent(ctx, doc, op, "", "", ErrUnexpectedIssueOperation.Error(), u.now())
	}

	lines, err := u.docs.ListLines(ctx, doc.ID)
	if err != nil {
		return err
	}

	var req amego.IssueRequest
	if err := u.docs.WithDecryptedRecipient(ctx, doc.ID, func(s domain.RecipientSecrets) error {
		var berr error
		req, berr = buildIssueRequest(doc, lines, s)
		return berr
	}); err != nil {
		return err
	}

	account, err := u.accounts.GetByIssuer(ctx, doc.IssuerID, providerAmego)
	if err != nil {
		return err
	}

	var result *amego.IssueResult
	var sendErr error
	auditCtx := amego.WithAuditContext(ctx, op.ID, int(op.AttemptCount)+1)
	var carrierRejected bool
	if err := u.accounts.WithDecryptedCredential(ctx, account.ID, func(providerTaxID, appKey string) error {
		cred := amego.Credential{IssuerID: doc.IssuerID, Invoice: providerTaxID, AppKey: appKey}
		if mobileBarcodeRejected(auditCtx, u.provider, cred, req) {
			carrierRejected = true
			return nil
		}
		result, sendErr = u.provider.IssueInvoice(auditCtx, cred, req)
		return nil
	}); err != nil {
		return err
	}

	now := u.now()
	if carrierRejected {
		return u.settleAwaitingManual(ctx, doc, op,
			codemeta.InvoiceManualReasonCarrierInvalid.Value, now)
	}
	if sendErr == nil {
		return u.settleIssued(ctx, doc, op, result, now)
	}
	return u.settleFailure(ctx, doc, op, sendErr, now)
}

func mobileBarcodeRejected(ctx context.Context, p ProviderClient, cred amego.Credential, req amego.IssueRequest) bool {
	if req.CarrierType != domain.AmegoCarrierMobileBarcode || req.CarrierID1 == "" {
		return false
	}
	err := p.VerifyMobileBarcode(ctx, cred, req.CarrierID1)
	if err == nil {
		return false
	}
	var ae *amego.APIError
	if !errors.As(err, &ae) {
		return false
	}
	return ae.Code == amegoCodeBarcodeMalformed || ae.Code == amegoCodeBarcodeNotFound
}

const (
	amegoCodeBarcodeMalformed = "9000112"
	amegoCodeBarcodeNotFound  = "9000113"
)

func (u *Issuance) SweepOverdueStatutoryDeadlines(ctx context.Context, now time.Time) (int, error) {
	rows, err := u.docs.FetchApproachingStatutoryDeadlines(ctx, now, statutorySweepBatch)
	if err != nil {
		return 0, err
	}
	swept := 0
	for _, d := range rows {
		if d.Status != codemeta.InvoiceDocumentStatusPending.Value &&
			d.Status != codemeta.InvoiceDocumentStatusIssueFailed.Value {
			continue
		}
		ok, merr := u.docs.MarkAwaitingManual(ctx, d.ID,
			codemeta.InvoiceManualReasonDeadlineMissed.Value, now)
		if merr != nil {
			return swept, merr
		}
		if !ok {
			continue
		}
		if err := u.appendHistory(ctx, subjectDocument, d.ID, d.Status,
			codemeta.InvoiceDocumentStatusAwaitingManual.Value,
			codemeta.InvoiceManualReasonDeadlineMissed.Value, "", now); err != nil {
			return swept, err
		}
		swept++
	}
	return swept, nil
}

const statutorySweepBatch int32 = 200

func (u *Issuance) settleFailure(ctx context.Context, doc domain.Document, op domain.Operation, sendErr error, now time.Time) error {
	var apiErr *amego.APIError
	if !errors.As(sendErr, &apiErr) {
		return u.settleUnknown(ctx, doc, op, "", sendErr.Error(), now)
	}

	switch apiErr.Class {
	case amego.ClassRetryable:
		return u.settleRetry(ctx, doc, op, apiErr, now)

	case amego.ClassReconcile:
		return u.settleUnknown(ctx, doc, op, apiErr.Code, apiErr.Error(), now)

	case amego.ClassManual:
		if apiErr.SellerActionRequired {
			return u.settleSellerAction(ctx, doc, op, apiErr, now)
		}
		return u.settlePermanent(ctx, doc, op, apiErr.Code, apiErr.Msg, apiErr.Error(), now)

	case amego.ClassPermanent:
		if apiErr.SellerActionRequired {
			return u.settleSellerAction(ctx, doc, op, apiErr, now)
		}
		return u.settlePermanent(ctx, doc, op, apiErr.Code, apiErr.Msg, apiErr.Error(), now)

	default:
		return u.settleUnknown(ctx, doc, op, apiErr.Code, apiErr.Error(), now)
	}
}

func (u *Issuance) settleIssued(ctx context.Context, doc domain.Document, op domain.Operation, res *amego.IssueResult, now time.Time) error {
	var issuedAt *time.Time
	if res.InvoiceTime > 0 {
		t := time.Unix(res.InvoiceTime, 0).UTC()
		issuedAt = &t
	}

	invoiceDate := doc.InvoiceDateTaipei
	taxPeriod := derefString(doc.TaxPeriodCode)

	var pdfNext *time.Time
	if doc.CarrierType == nil || *doc.CarrierType == "" {
		t := now
		pdfNext = &t
	}
	uploadNext := now

	issuer, err := u.issuers.GetByID(ctx, doc.IssuerID)
	if err != nil {
		return err
	}
	payload, err := u.issuedEventPayload(issuer, doc, res, issuedAt, now)
	if err != nil {
		return err
	}

	return u.tx.WithTx(ctx, func(ctx context.Context) error {
		if _, err := u.outbox.Insert(ctx, domain.NewOutboxEvent{
			AggregateType: outboxAggregateD,
			AggregateID:   doc.ID,
			EventType:     string(issuedEventType(doc.DocumentKind)),
			Exchange:      pkgmq.ExchangeInvoice,
			RoutingKey:    issuedRoutingKey(doc.DocumentKind),
			Payload:       payload,
			NextAttemptAt: now,
			Now:           now,
		}); err != nil {
			return err
		}

		ok, err := u.docs.MarkIssued(ctx, domain.MarkDocumentIssued{
			ID:                  doc.ID,
			Provider:            providerAmego,
			ProviderInvoiceNo:   res.InvoiceNumber,
			ProviderRandomCode:  res.RandomNumber,
			ProviderIssuedAt:    issuedAt,
			InvoiceDateTaipei:   invoiceDate,
			TaxPeriodCode:       taxPeriod,
			PdfFetchNextAt:      pdfNext,
			UploadRecheckNextAt: &uploadNext,
			Now:                 now,
		})
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("invoice: document %d could not enter ISSUED (rows=0, status=%s)", doc.ID, doc.Status)
		}
		if _, err := u.ops.MarkDone(ctx, op.ID, now); err != nil {
			return err
		}
		if err := u.appendHistory(ctx, subjectDocument, doc.ID,
			codemeta.InvoiceDocumentStatusIssuing.Value,
			codemeta.InvoiceDocumentStatusIssued.Value, "", "", now); err != nil {
			return err
		}
		if err := u.appendHistory(ctx, subjectOperation, op.ID,
			codemeta.InvoiceOperationStatusSending.Value,
			codemeta.InvoiceOperationStatusSucceeded.Value, "", "", now); err != nil {
			return err
		}
		return u.completeReissueIfAny(ctx, issuer, doc, res, now)
	})
}

func (u *Issuance) completeReissueIfAny(
	ctx context.Context, issuer domain.Issuer, doc domain.Document,
	res *amego.IssueResult, now time.Time,
) error {
	if doc.OriginalDocumentID == nil {
		return nil
	}
	originalID := *doc.OriginalDocumentID
	original, err := u.docs.GetByID(ctx, originalID)
	if err != nil {
		return err
	}
	superseded, err := u.docs.MarkSuperseded(ctx, originalID, doc.ID, now)
	if err != nil {
		return err
	}
	if !superseded {
		return fmt.Errorf(
			"invoice: original document %d could not enter SUPERSEDED (rows=0, snapshot status=%s)",
			originalID, original.Status)
	}
	if err := u.appendHistory(ctx, subjectDocument, originalID,
		original.Status,
		codemeta.InvoiceDocumentStatusSuperseded.Value, "", "", now); err != nil {
		return err
	}

	reissuedPayload, err := u.reissuedEventPayload(issuer, doc, original, res, now)
	if err != nil {
		return err
	}
	if _, err := u.outbox.Insert(ctx, domain.NewOutboxEvent{
		AggregateType: outboxAggregateD,
		AggregateID:   doc.ID,
		EventType:     string(pkgmq.EventTypeInvoiceReissued),
		Exchange:      pkgmq.ExchangeInvoice,
		RoutingKey:    pkgmq.RoutingKeyInvoiceReissued,
		Payload:       reissuedPayload,
		NextAttemptAt: now,
		Now:           now,
	}); err != nil {
		return err
	}

	corr, err := u.corrections.GetOpenByDocument(ctx, originalID)
	if err != nil {
		if !isBizCode(err, bizcode.InvoiceCorrectionNotAllowed) {
			return err
		}
		corr, err = u.corrections.GetReissueFailedByDocument(ctx, originalID)
		if err != nil {
			if isBizCode(err, bizcode.InvoiceCorrectionNotAllowed) {
				return nil
			}
			return err
		}
	}
	done, err := u.corrections.Complete(ctx, corr.ID, doc.ID, now)
	if err != nil {
		return err
	}
	if !done {
		return fmt.Errorf("invoice: correction %d could not enter COMPLETED (rows=0, status=%s)", corr.ID, corr.Status)
	}
	return u.appendHistory(ctx, subjectCorrectionRequest, corr.ID,
		corr.Status, codemeta.InvoiceCorrectionStatusCompleted.Value, "", "", now)
}

func (u *Issuance) settleRetry(ctx context.Context, doc domain.Document, op domain.Operation, apiErr *amego.APIError, now time.Time) error {
	newAttempt := op.AttemptCount + 1
	exhausted := newAttempt >= op.MaxAttempts
	delay := backoffFor(int(newAttempt), u.cfg.BaseBackoff, u.cfg.MaxBackoff)
	lastErr := apiErr.Error()

	return u.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := u.ops.UpdateAttempt(ctx, op.ID, newAttempt, now.Add(delay), &lastErr, now); err != nil {
			return err
		}
		if err := appendStatusHistoryDetail(ctx, u.audit, subjectOperation, op.ID,
			codemeta.InvoiceOperationStatusSending.Value,
			codemeta.InvoiceOperationStatusRetryScheduled.Value,
			codemeta.InvoiceManualReasonProviderRetryableError.Value,
			lastErr, "", now); err != nil {
			return err
		}
		if !exhausted {
			if _, err := u.docs.MarkPendingRetry(ctx, doc.ID, now); err != nil {
				return err
			}
			return appendStatusHistoryDetail(ctx, u.audit, subjectDocument, doc.ID,
				codemeta.InvoiceDocumentStatusIssuing.Value,
				codemeta.InvoiceDocumentStatusPending.Value,
				codemeta.InvoiceManualReasonProviderRetryableError.Value,
				lastErr, "", now)
		}

		ok, err := u.ops.MarkRetryExhausted(ctx, op.ID, lastErr, now)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("invoice: operation %d could not enter FAILED_RETRY_EXHAUSTED (rows=0)", op.ID)
		}
		if err := appendStatusHistoryDetail(ctx, u.audit, subjectOperation, op.ID,
			codemeta.InvoiceOperationStatusRetryScheduled.Value,
			codemeta.InvoiceOperationStatusFailedRetryExhausted.Value,
			codemeta.InvoiceManualReasonRetryBudgetExhausted.Value,
			lastErr, "", now); err != nil {
			return err
		}
		return u.failDocument(ctx, doc, op, failureClassRetryExhausted,
			codemeta.InvoiceManualReasonRetryBudgetExhausted.Value, apiErr.Code, lastErr, now)
	})
}

func (u *Issuance) settlePermanent(ctx context.Context, doc domain.Document, op domain.Operation, providerCode, providerMessage, lastError string, now time.Time) error {
	return u.tx.WithTx(ctx, func(ctx context.Context) error {
		ok, err := u.ops.MarkFailedWithProviderResult(ctx, domain.MarkOperationProviderResult{

			ID:              op.ID,
			ProviderCode:    providerCode,
			ProviderMessage: providerMessage,
			LastError:       lastError,
			Now:             now,
		})
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("invoice: operation %d could not enter FAILED_PERMANENT (rows=0)", op.ID)
		}
		if err := appendStatusHistoryDetail(ctx, u.audit, subjectOperation, op.ID,
			codemeta.InvoiceOperationStatusSending.Value,
			codemeta.InvoiceOperationStatusFailedPermanent.Value,
			codemeta.InvoiceManualReasonProviderRejectedPermanent.Value,
			lastError, "", now); err != nil {
			return err
		}
		return u.failDocument(ctx, doc, op, failureClassPermanent,
			codemeta.InvoiceManualReasonProviderRejectedPermanent.Value, providerCode, lastError, now)
	})
}

func (u *Issuance) settleSellerAction(ctx context.Context, doc domain.Document, op domain.Operation, apiErr *amego.APIError, now time.Time) error {
	return u.tx.WithTx(ctx, func(ctx context.Context) error {
		ok, err := u.ops.MarkSellerActionRequired(ctx, domain.MarkOperationProviderResult{
			ID:              op.ID,
			ProviderCode:    apiErr.Code,
			ProviderMessage: apiErr.Msg,
			LastError:       apiErr.Error(),
			Now:             now,
		})
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("invoice: operation %d could not enter SELLER_ACTION_REQUIRED (rows=0)", op.ID)
		}
		if err := appendStatusHistoryDetail(ctx, u.audit, subjectOperation, op.ID,
			codemeta.InvoiceOperationStatusSending.Value,
			codemeta.InvoiceOperationStatusSellerActionRequired.Value,
			codemeta.InvoiceManualReasonSellerTrackInsufficient.Value,
			apiErr.Error(), "", now); err != nil {
			return err
		}
		return u.failDocument(ctx, doc, op, failureClassPermanent,
			codemeta.InvoiceManualReasonSellerTrackInsufficient.Value, apiErr.Code, apiErr.Error(), now)
	})
}

func (u *Issuance) settleUnknown(ctx context.Context, doc domain.Document, op domain.Operation, providerCode, lastError string, now time.Time) error {
	_ = doc
	return u.tx.WithTx(ctx, func(ctx context.Context) error {
		ok, err := u.ops.MarkWaitingConfirmation(ctx, domain.MarkOperationUnknown{
			ID:            op.ID,
			NextAttemptAt: now.Add(u.cfg.RecheckBase),
			ProviderCode:  providerCode,
			LastError:     lastError,
			Now:           now,
		})
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("invoice: operation %d could not enter WAITING_CONFIRMATION (rows=0)", op.ID)
		}
		return appendStatusHistoryDetail(ctx, u.audit, subjectOperation, op.ID,
			codemeta.InvoiceOperationStatusSending.Value,
			codemeta.InvoiceOperationStatusWaitingConfirmation.Value,
			codemeta.InvoiceManualReasonProviderResultUnknown.Value,
			lastError, "", now)
	})
}

const (
	failureClassPermanent      = "PERMANENT"
	failureClassRetryExhausted = "RETRYABLE"
)

func (u *Issuance) failDocument(ctx context.Context, doc domain.Document, op domain.Operation, failureClass, reasonCode, providerCode, detail string, now time.Time) error {
	ok, err := u.docs.MarkIssueFailed(ctx, doc.ID, reasonCode, now)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("invoice: document %d could not enter ISSUE_FAILED (rows=0, status=%s)", doc.ID, doc.Status)
	}
	if err := appendStatusHistoryDetail(ctx, u.audit, subjectDocument, doc.ID,
		codemeta.InvoiceDocumentStatusIssuing.Value,
		codemeta.InvoiceDocumentStatusIssueFailed.Value, reasonCode, detail, "", now); err != nil {
		return err
	}
	issuer, err := u.issuers.GetByID(ctx, doc.IssuerID)
	if err != nil {
		return err
	}
	payload, err := u.failedEventPayload(issuer, doc, op, failureClass, reasonCode, providerCode, now)
	if err != nil {
		return err
	}
	if _, err = u.outbox.Insert(ctx, domain.NewOutboxEvent{
		AggregateType: outboxAggregateD,
		AggregateID:   doc.ID,
		EventType:     string(pkgmq.EventTypeInvoiceIssueFailed),
		Exchange:      pkgmq.ExchangeInvoice,
		RoutingKey:    pkgmq.RoutingKeyInvoiceIssueFailed,
		Payload:       payload,
		NextAttemptAt: now,
		Now:           now,
	}); err != nil {
		return err
	}
	return u.markReissueFailedIfAny(ctx, doc, now)
}

func (u *Issuance) markReissueFailedIfAny(ctx context.Context, doc domain.Document, now time.Time) error {
	if doc.OriginalDocumentID == nil {
		return nil
	}
	corr, err := u.corrections.GetOpenByDocument(ctx, *doc.OriginalDocumentID)
	if err != nil {
		if isBizCode(err, bizcode.InvoiceCorrectionNotAllowed) {
			return nil
		}
		return err
	}
	ok, err := u.corrections.MarkReissueFailed(ctx, corr.ID, now)
	if err != nil {
		return err
	}
	if !ok {
		u.log.Info("invoice.reissue.mark_failed_skipped",
			zap.Int64("correction_id", corr.ID), zap.String("status", corr.Status))
		return nil
	}
	u.log.Error("invoice.reissue.failed",
		zap.Int64("correction_id", corr.ID),
		zap.Int64("original_document_id", *doc.OriginalDocumentID),
		zap.Int64("reissue_document_id", doc.ID))
	return appendStatusHistory(ctx, u.audit, subjectCorrectionRequest, corr.ID,
		corr.Status, codemeta.InvoiceCorrectionStatusReissueFailed.Value, "", "", now)
}

func buildIssueRequest(doc domain.Document, lines []domain.DocumentLine, secrets domain.RecipientSecrets) (amego.IssueRequest, error) {
	items := make([]amego.IssueProductItem, 0, len(lines))
	for _, l := range lines {
		if l.NetAmount == 0 {
			continue
		}
		taxType, err := domain.TaxCategoryToAmego(domain.TaxCategory(l.TaxCategory))
		if err != nil {
			return amego.IssueRequest{}, err
		}
		items = append(items, amego.IssueProductItem{
			Description: l.Description,
			Quantity:    strconv.FormatInt(int64(l.Quantity), 10),
			UnitPrice:   strconv.FormatInt(l.UnitPrice, 10),
			Amount:      strconv.FormatInt(l.NetAmount, 10),
			Remark:      derefString(l.Remark),
			TaxType:     taxType,
		})
	}

	return amego.IssueRequest{
		OrderID:           derefString(doc.ProviderRequestNo),
		BuyerIdentifier:   doc.RecipientTaxID,
		BuyerName:         doc.RecipientName,
		BuyerEmailAddress: secrets.Email,
		CarrierType:       derefString(doc.CarrierType),
		CarrierID1:        secrets.CarrierID1,
		CarrierID2:        secrets.CarrierID2,
		NPOBAN:            derefString(doc.DonationCode),
		ProductItem:       items,

		SalesAmount:        strconv.FormatInt(doc.SalesAmount, 10),
		FreeTaxSalesAmount: strconv.FormatInt(doc.FreeTaxSalesAmount, 10),
		ZeroTaxSalesAmount: strconv.FormatInt(doc.ZeroTaxSalesAmount, 10),
		TaxAmount:          strconv.FormatInt(doc.TaxAmount, 10),
		TotalAmount:        strconv.FormatInt(doc.TotalAmount, 10),
		TaxType:            strconv.FormatInt(int64(doc.TaxType), 10),
		TaxRate:            domain.TaxRateLiteral,
		DetailVat:          strconv.Itoa(domain.DetailVatInclusive),
		DetailAmountRound:  strconv.Itoa(domain.DetailAmountRoundOn),
	}, nil
}

type issuedEvent struct {
	NotificationRefID string            `json:"notification_ref_id"`
	InvoiceDocumentID string            `json:"invoice_document_id"`
	OrderNo           string            `json:"order_no"`
	BuyerID           eventwire.BuyerID `json:"buyer_id"`
	StoreID           eventwire.StoreID `json:"store_id"`
	DocumentKind      string            `json:"document_kind"`
	InvoiceNo         string            `json:"invoice_no"`
	InvoiceDate       string            `json:"invoice_date"`
	TotalAmount       string            `json:"total_amount"`
	HasCarrier        bool              `json:"has_carrier"`
	HasBuyerTaxID     bool              `json:"has_buyer_tax_id"`
	OccurredAt        string            `json:"occurred_at"`
}

type reissuedEvent struct {
	NotificationRefID string            `json:"notification_ref_id"`
	InvoiceDocumentID string            `json:"invoice_document_id"`
	OrderNo           string            `json:"order_no"`
	BuyerID           eventwire.BuyerID `json:"buyer_id"`
	StoreID           eventwire.StoreID `json:"store_id"`
	VoidedDocumentID  string            `json:"voided_document_id"`
	VoidedInvoiceNo   string            `json:"voided_invoice_no"`
	NewInvoiceNo      string            `json:"new_invoice_no"`
	OccurredAt        string            `json:"occurred_at"`
}

type issueFailedEvent struct {
	NotificationRefID  string            `json:"notification_ref_id"`
	InvoiceDocumentID  string            `json:"invoice_document_id"`
	InvoiceOperationID string            `json:"invoice_operation_id"`
	OrderNo            string            `json:"order_no"`
	BuyerID            eventwire.BuyerID `json:"buyer_id"`
	StoreID            eventwire.StoreID `json:"store_id"`
	FailureClass       string            `json:"failure_class"`
	FailureReasonCode  string            `json:"failure_reason_code"`
	ProviderErrorCode  string            `json:"provider_error_code"`
	OccurredAt         string            `json:"occurred_at"`
}

func (u *Issuance) issuedEventPayload(issuer domain.Issuer, doc domain.Document, res *amego.IssueResult, issuedAt *time.Time, now time.Time) (json.RawMessage, error) {
	invoiceDate := ""
	if doc.InvoiceDateTaipei != nil {
		invoiceDate = doc.InvoiceDateTaipei.Format("2006-01-02")
	}
	_ = issuedAt
	return json.Marshal(issuedEvent{
		NotificationRefID: "INV:" + strconv.FormatInt(doc.ID, 10),
		InvoiceDocumentID: strconv.FormatInt(doc.ID, 10),
		OrderNo:           derefString(doc.SourceRef),
		BuyerID:           eventwire.BuyerIDOfDocument(doc),
		StoreID:           eventwire.StoreIDOf(issuer),
		DocumentKind:      doc.DocumentKind,
		InvoiceNo:         res.InvoiceNumber,
		InvoiceDate:       invoiceDate,
		TotalAmount:       strconv.FormatInt(doc.TotalAmount, 10),
		HasCarrier:        doc.CarrierType != nil && *doc.CarrierType != "",
		HasBuyerTaxID:     doc.RecipientTaxID != domain.B2CBuyerIdentifier,
		OccurredAt:        timeutil.FormatISO8601(now),
	})
}

func (u *Issuance) reissuedEventPayload(
	issuer domain.Issuer, doc, original domain.Document, res *amego.IssueResult, now time.Time,
) (json.RawMessage, error) {
	return json.Marshal(reissuedEvent{
		NotificationRefID: "INV:" + strconv.FormatInt(doc.ID, 10),
		InvoiceDocumentID: strconv.FormatInt(doc.ID, 10),
		OrderNo:           derefString(doc.SourceRef),
		BuyerID:           eventwire.BuyerIDOfDocument(doc),
		StoreID:           eventwire.StoreIDOf(issuer),
		VoidedDocumentID:  strconv.FormatInt(original.ID, 10),
		VoidedInvoiceNo:   derefString(original.ProviderInvoiceNo),
		NewInvoiceNo:      res.InvoiceNumber,
		OccurredAt:        timeutil.FormatISO8601(now),
	})
}

func (u *Issuance) failedEventPayload(issuer domain.Issuer, doc domain.Document, op domain.Operation, failureClass, reasonCode, providerCode string, now time.Time) (json.RawMessage, error) {
	return json.Marshal(issueFailedEvent{
		NotificationRefID:  fmt.Sprintf("INVOP:%d:%d", op.ID, op.AttemptCount),
		InvoiceDocumentID:  strconv.FormatInt(doc.ID, 10),
		InvoiceOperationID: strconv.FormatInt(op.ID, 10),
		OrderNo:            derefString(doc.SourceRef),
		BuyerID:            eventwire.BuyerIDOfDocument(doc),
		StoreID:            eventwire.StoreIDOf(issuer),
		FailureClass:       failureClass,
		FailureReasonCode:  reasonCode,
		ProviderErrorCode:  providerCode,
		OccurredAt:         timeutil.FormatISO8601(now),
	})
}

func issuedRoutingKey(documentKind string) string {
	if documentKind == codemeta.InvoiceDocumentKindReceipt.Value {
		return pkgmq.RoutingKeyInvoiceReceiptIssued
	}
	return pkgmq.RoutingKeyInvoiceIssued
}

func issuedEventType(documentKind string) pkgmq.EventType {
	if documentKind == codemeta.InvoiceDocumentKindReceipt.Value {
		return pkgmq.EventTypeInvoiceReceiptIssued
	}
	return pkgmq.EventTypeInvoiceIssued
}

func backoffFor(attempt int, base, max time.Duration) time.Duration {
	d := base
	for i := 0; i < attempt; i++ {
		d *= 2
		if d >= max {
			return max
		}
	}
	return d
}
