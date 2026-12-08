package usecase

import (
	"context"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/go-pkg/database"
	"github.com/Will413028/hawkr/go-pkg/timeutil"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"go.uber.org/zap"
)

type RefundAdjustmentInput struct {
	OrderNo   string
	RefundRef string

	RefundAmount int64

	CumulativeRefundAmount int64

	OrderTotalActualAmount int64
	OccurredAt             time.Time
}

type refundPlanKind int

const (
	refundPlanAllowance refundPlanKind = iota
	refundPlanVoid
	refundPlanRetryLater
	refundPlanSkip
)

type refundPlan struct {
	Kind        refundPlanKind
	Reason      string
	Disposition string
}

type refundFacts struct {
	Doc                    domain.Document
	RefundAmount           int64
	CumulativeRefundAmount int64

	IssueResultUnknown bool

	CorrectionInFlight bool

	AdjustmentInFlight bool

	Now time.Time
}

func planRefundAdjustment(f refundFacts) refundPlan {
	doc := f.Doc

	if doc.FulfillmentMode != codemeta.InvoiceFulfillmentModeAmegoAuto.Value {
		return refundPlan{Kind: refundPlanSkip,
			Disposition: codemeta.InvoiceInboxDispositionNotAmegoAuto.Value,
			Reason:      "fulfillment_mode=" + doc.FulfillmentMode + "，調整不由本服務執行"}
	}
	if doc.DocumentKind == codemeta.InvoiceDocumentKindReceipt.Value {
		return refundPlan{Kind: refundPlanSkip,
			Disposition: codemeta.InvoiceInboxDispositionNotAmegoAuto.Value,
			Reason:      "document_kind=RECEIPT，只重開或註記收據，不走發票調整"}
	}

	if f.CorrectionInFlight {
		return refundPlan{Kind: refundPlanRetryLater, Reason: "CORRECTION_IN_FLIGHT"}
	}

	if f.IssueResultUnknown {
		return refundPlan{Kind: refundPlanRetryLater, Reason: "ISSUE_RESULT_UNKNOWN"}
	}

	switch doc.Status {
	case codemeta.InvoiceDocumentStatusIssued.Value:
	case codemeta.InvoiceDocumentStatusPending.Value,
		codemeta.InvoiceDocumentStatusIssuing.Value,
		codemeta.InvoiceDocumentStatusIssueFailed.Value:
		return refundPlan{Kind: refundPlanRetryLater, Reason: "DOCUMENT_NOT_ISSUED_YET"}
	default:
		return refundPlan{Kind: refundPlanSkip,
			Disposition: codemeta.InvoiceInboxDispositionNoAdjustableDocument.Value,
			Reason:      "document.status=" + doc.Status + "，沒有可調整的發票；退款本身不受影響"}
	}

	if f.AdjustmentInFlight {
		return refundPlan{Kind: refundPlanRetryLater, Reason: "ADJUSTMENT_IN_FLIGHT"}
	}

	if f.Doc.AllowanceTotalAmount > 0 {
		return refundPlan{Kind: refundPlanAllowance, Reason: "HAS_EXISTING_ALLOWANCE"}
	}

	cumulative := f.CumulativeRefundAmount
	if own := doc.AllowanceTotalAmount + f.RefundAmount; own > cumulative {
		cumulative = own
	}
	if cumulative != doc.TotalAmount {
		return refundPlan{Kind: refundPlanAllowance, Reason: "PARTIAL_REFUND"}
	}

	if doc.TaxPeriodCode == nil || *doc.TaxPeriodCode == "" {
		return refundPlan{Kind: refundPlanAllowance, Reason: "NO_TAX_PERIOD_CODE"}
	}
	reported, err := domain.ReportedStatus(*doc.TaxPeriodCode, f.Now)
	if err != nil || reported != domain.ReportedStatusNotReported {
		return refundPlan{Kind: refundPlanAllowance, Reason: "REPORTED_STATUS_" + reported}
	}

	inWindow, err := domain.WithinVoidWindow(*doc.TaxPeriodCode, f.Now)
	if err != nil || !inWindow {
		return refundPlan{Kind: refundPlanAllowance, Reason: "PAST_VOID_LOCK"}
	}

	if doc.ProviderUploadStatus == nil || *doc.ProviderUploadStatus != amegoUploadCompleted {
		return refundPlan{Kind: refundPlanAllowance, Reason: "UPLOAD_NOT_COMPLETED"}
	}

	return refundPlan{Kind: refundPlanVoid, Reason: "FULL_REFUND_VOIDABLE"}
}

const amegoUploadCompleted int16 = 99

type RefundAdjustmentAdjustments interface {
	GetByRefund(ctx context.Context, documentID int64, refundNo string) (domain.Adjustment, bool, error)
	Insert(ctx context.Context, in domain.NewAdjustment) (domain.Adjustment, bool, error)
	InsertLines(ctx context.Context, adjustmentID int64, lines []domain.NewAdjustmentLine, now time.Time) error
	NextAllowanceNumber(ctx context.Context) (string, error)
}

type RefundAdjustmentDocuments interface {
	ListLines(ctx context.Context, documentID int64) ([]domain.DocumentLine, error)
}

type RefundAdjustmentOperations interface {
	ListByDocument(ctx context.Context, documentID int64) ([]domain.Operation, error)
	Create(ctx context.Context, in domain.NewOperation) (domain.Operation, bool, error)

	GetByKey(ctx context.Context, operationKey string) (domain.Operation, error)

	Promote(ctx context.Context, id int64, nextStatus string, nextAttemptAt, now time.Time) (bool, error)
}

type RefundAdjustment struct {
	tx          database.TxManager
	adjustments RefundAdjustmentAdjustments
	docs        RefundAdjustmentDocuments
	ops         RefundAdjustmentOperations
	audit       domain.AuditRepository
	newID       func() int64
	cfg         IssuanceConfig
	splitTax    bool
	log         *zap.Logger
	now         func() time.Time
}

func NewRefundAdjustment(
	tx database.TxManager,
	adjustments RefundAdjustmentAdjustments,
	docs RefundAdjustmentDocuments,
	ops RefundAdjustmentOperations,
	audit domain.AuditRepository,
	newID func() int64,
	cfg IssuanceConfig,
	splitTax bool,
	log *zap.Logger,
	now func() time.Time,
) *RefundAdjustment {
	return &RefundAdjustment{
		tx: tx, adjustments: adjustments, docs: docs, ops: ops, audit: audit,
		newID: newID, cfg: cfg, splitTax: splitTax, log: orNop(log), now: now,
	}
}

type RefundSkip struct {
	Disposition string

	Reason string
}

func (u *RefundAdjustment) Apply(
	ctx context.Context, in RefundAdjustmentInput, doc domain.Document,
) (*RefundSkip, error) {
	if in.RefundRef == "" {
		return nil, fmt.Errorf("invoice: refund adjustment requires refund_ref (order_no=%s)", in.OrderNo)
	}
	if existing, found, err := u.adjustments.GetByRefund(ctx, doc.ID, in.RefundRef); err != nil {
		return nil, err
	} else if found {
		u.log.Info("invoice.refund_adjustment.already_applied",
			zap.String("refund_ref", in.RefundRef), zap.Int64("adjustment_id", existing.ID),
			zap.String("status", existing.Status))
		return nil, nil
	}

	opsOnDoc, err := u.ops.ListByDocument(ctx, doc.ID)
	if err != nil {
		return nil, err
	}
	now := u.now()
	plan := planRefundAdjustment(refundFacts{
		Doc:                    doc,
		RefundAmount:           in.RefundAmount,
		CumulativeRefundAmount: in.CumulativeRefundAmount,
		IssueResultUnknown:     issueResultUnknown(doc, opsOnDoc),
		CorrectionInFlight:     correctionInFlight(opsOnDoc),
		AdjustmentInFlight:     adjustmentInFlight(opsOnDoc),
		Now:                    now,
	})

	u.log.Info("invoice.refund_adjustment.planned",
		zap.String("refund_ref", in.RefundRef), zap.Int64("document_id", doc.ID),
		zap.String("plan", plan.Reason), zap.Int("kind", int(plan.Kind)),
		zap.Int64("refund_amount", in.RefundAmount),
		zap.Int64("cumulative", in.CumulativeRefundAmount))

	switch plan.Kind {
	case refundPlanSkip:
		return &RefundSkip{Disposition: plan.Disposition, Reason: plan.Reason}, nil
	case refundPlanVoid:
		return nil, u.createVoid(ctx, in, doc, now)
	case refundPlanAllowance:
		return u.createAllowance(ctx, in, doc, now, codemeta.InvoiceAdjustmentStatusPending.Value)
	case refundPlanRetryLater:
		return nil, fmt.Errorf(
			"invoice: refund %s for document %d not adjustable yet (%s); will retry",
			in.RefundRef, doc.ID, plan.Reason)
	default:
		return nil, fmt.Errorf("invoice: unknown refund plan %d", plan.Kind)
	}
}

func issueResultUnknown(doc domain.Document, ops []domain.Operation) bool {
	if doc.Status != codemeta.InvoiceDocumentStatusIssuing.Value &&
		doc.Status != codemeta.InvoiceDocumentStatusIssueFailed.Value {
		return false
	}
	for _, op := range ops {
		if op.OperationType != codemeta.InvoiceOperationTypeIssue.Value {
			continue
		}
		switch op.Status {
		case codemeta.InvoiceOperationStatusWaitingConfirmation.Value,
			codemeta.InvoiceOperationStatusProviderStatusRecheck.Value,
			codemeta.InvoiceOperationStatusFailedUnknown.Value,
			codemeta.InvoiceOperationStatusCancelBlockedUnknown.Value:
			return true
		}
	}
	return false
}

func holdsSequenceGate(op domain.Operation) bool {
	switch op.Status {
	case codemeta.InvoiceOperationStatusSucceeded.Value,
		codemeta.InvoiceOperationStatusNotApplicable.Value,
		codemeta.InvoiceOperationStatusCancelledBeforeIssue.Value,
		codemeta.InvoiceOperationStatusResolvedExternally.Value,
		codemeta.InvoiceOperationStatusCancelledByAdmin.Value:
		return false
	default:
		return true
	}
}

func correctionInFlight(ops []domain.Operation) bool {
	for _, op := range ops {
		if op.OperationType != codemeta.InvoiceOperationTypeVoid.Value &&
			op.OperationType != codemeta.InvoiceOperationTypeReissue.Value {
			continue
		}
		if holdsSequenceGate(op) {
			return true
		}
	}
	return false
}

func adjustmentInFlight(ops []domain.Operation) bool {
	for _, op := range ops {
		if op.OperationType != codemeta.InvoiceOperationTypeAllowance.Value &&
			op.OperationType != codemeta.InvoiceOperationTypeVoidAllowance.Value {
			continue
		}
		if holdsSequenceGate(op) {
			return true
		}
	}
	return false
}

func (u *RefundAdjustment) createAllowance(
	ctx context.Context, in RefundAdjustmentInput, doc domain.Document, now time.Time, status string,
) (*RefundSkip, error) {
	if doc.ProviderInvoiceNo == nil || *doc.ProviderInvoiceNo == "" {
		return nil, fmt.Errorf(
			"invoice: document %d is %s but has no provider_invoice_no, cannot build allowance lines",
			doc.ID, doc.Status)
	}

	docLines, err := u.docs.ListLines(ctx, doc.ID)
	if err != nil {
		return nil, err
	}

	effective, clampedFrom := clampAllowanceToRemaining(doc, docLines, in.RefundAmount)
	if effective < clampedFrom {
		observeRefundExceedsInvoiced()
		u.log.Error("invoice.allowance.refund_exceeds_invoiced",
			zap.String("order_no", in.OrderNo),
			zap.String("refund_ref", in.RefundRef),
			zap.Int64("document_id", doc.ID),
			zap.Int64("issuer_id", doc.IssuerID),
			zap.Int64("refund_amount", in.RefundAmount),
			zap.Int64("cumulative_refund_amount", in.CumulativeRefundAmount),
			zap.Int64("invoiced_total", doc.TotalAmount),
			zap.Int64("already_allowanced", doc.AllowanceTotalAmount),
			zap.Int64("clamped_to", effective))
	}
	if effective <= 0 {
		return &RefundSkip{
			Disposition: codemeta.InvoiceInboxDispositionAllowanceCapReached.Value,
			Reason: fmt.Sprintf(
				"累計折讓已達發票金額（invoiced_total=%d、已折讓=%d），本筆退款 %d 無可折讓餘額；退款本身不受影響",
				doc.TotalAmount, doc.AllowanceTotalAmount, in.RefundAmount),
		}, nil
	}

	draft, err := domain.BuildAllowanceDraft(
		allowanceSourceLines(docLines), effective, domain.AllowanceContext{
			DocumentTotalAmount:    doc.TotalAmount,
			DocumentTaxAmount:      doc.TaxAmount,
			ExistingAllowanceTotal: doc.AllowanceTotalAmount,
			ProviderInvoiceNo:      *doc.ProviderInvoiceNo,
			InvoiceDateTaipeiYmd:   invoiceDateYmd(doc),
			B2CSplitTax:            u.splitTax,
		})
	if err != nil {
		return nil, fmt.Errorf("invoice: build allowance draft for document %d: %w", doc.ID, err)
	}
	if err := draft.Validate(); err != nil {
		return nil, fmt.Errorf("invoice: allowance draft invariant for document %d: %w", doc.ID, err)
	}

	allowanceNo, err := u.adjustments.NextAllowanceNumber(ctx)
	if err != nil {
		return nil, err
	}

	adjID := u.newID()
	taipeiDate := now.In(timeutil.LocationTaipei)
	refundNo := in.RefundRef
	netEx, tax, gross := draft.TotalAmount, draft.TaxAmount, draft.TotalAmount+draft.TaxAmount

	return nil, u.tx.WithTx(ctx, func(ctx context.Context) error {
		adj, inserted, err := u.adjustments.Insert(ctx, domain.NewAdjustment{
			ID:                  adjID,
			DocumentID:          doc.ID,
			AdjustmentType:      codemeta.InvoiceAdjustmentTypeAllowance.Value,
			Status:              status,
			TriggerKind:         codemeta.InvoiceAdjustmentTriggerOrderRefund.Value,
			RefundNo:            &refundNo,
			AllowanceNumber:     &allowanceNo,
			AllowanceDateTaipei: &taipeiDate,
			NetAmountExTax:      &netEx,
			TaxAmount:           &tax,
			GrossAmount:         &gross,
			Now:                 now,
		})
		if err != nil {
			return err
		}
		if !inserted {
			u.log.Info("invoice.refund_adjustment.insert_conflict",
				zap.String("refund_ref", in.RefundRef), zap.Int64("document_id", doc.ID))
			return nil
		}

		if err := u.adjustments.InsertLines(ctx, adj.ID,
			adjustmentLinesOf(draft, docLines, doc), now); err != nil {
			return err
		}
		if err := appendStatusHistory(ctx, u.audit, subjectAdjustment, adj.ID,
			"", status, "", "", now); err != nil {
			return err
		}
		return u.createOperation(ctx, doc.ID, adj.ID,
			codemeta.InvoiceOperationTypeAllowance.Value, now)
	})
}

func (u *RefundAdjustment) createVoid(
	ctx context.Context, in RefundAdjustmentInput, doc domain.Document, now time.Time,
) error {
	adjID := u.newID()
	refundNo := in.RefundRef
	reasonCode := codemeta.InvoiceAdjustmentTriggerOrderRefund.Value
	detail := fmt.Sprintf("訂單退款全額作廢（refund_ref=%s）", in.RefundRef)

	return u.tx.WithTx(ctx, func(ctx context.Context) error {
		adj, inserted, err := u.adjustments.Insert(ctx, domain.NewAdjustment{
			ID:               adjID,
			DocumentID:       doc.ID,
			AdjustmentType:   codemeta.InvoiceAdjustmentTypeVoid.Value,
			Status:           codemeta.InvoiceAdjustmentStatusPending.Value,
			TriggerKind:      codemeta.InvoiceAdjustmentTriggerOrderRefund.Value,
			RefundNo:         &refundNo,
			VoidReasonCode:   &reasonCode,
			VoidReasonDetail: &detail,
			Now:              now,
		})
		if err != nil {
			return err
		}
		if !inserted {
			u.log.Info("invoice.refund_adjustment.void_insert_conflict",
				zap.String("refund_ref", in.RefundRef), zap.Int64("document_id", doc.ID))
			return nil
		}
		if err := appendStatusHistoryDetail(ctx, u.audit, subjectAdjustment, adj.ID,
			"", codemeta.InvoiceAdjustmentStatusPending.Value, reasonCode, detail, "", now); err != nil {
			return err
		}
		return u.createOperation(ctx, doc.ID, adj.ID,
			codemeta.InvoiceOperationTypeVoid.Value, now)
	})
}

func (u *RefundAdjustment) createOperation(
	ctx context.Context, documentID, adjustmentID int64, opType string, now time.Time,
) error {
	key, ok := domain.OperationKeyFor(opType, documentID, adjustmentID, 0, 0)
	if !ok {
		return fmt.Errorf("invoice: no operation_key rule for %s", opType)
	}
	op, inserted, err := u.ops.Create(ctx, domain.NewOperation{
		ID:            u.newID(),
		DocumentID:    documentID,
		AdjustmentID:  adjustmentID,
		OperationType: opType,
		OperationKey:  key,
		MaxAttempts:   u.cfg.MaxAttempts,
		NextAttemptAt: now,
		Now:           now,
	})
	if err != nil {
		return err
	}
	if !inserted {
		existing, getErr := u.ops.GetByKey(ctx, key)
		if getErr == nil {
			u.log.Info("invoice.refund_adjustment.operation_exists",
				zap.Int64("document_id", documentID), zap.Int64("adjustment_id", adjustmentID),
				zap.String("operation_key", key), zap.Int64("operation_id", existing.ID),
				zap.String("operation_status", existing.Status))
			return nil
		}
		return fmt.Errorf(
			"invoice: operation_key %s not inserted and not found for document %d "+
				"(I5 sequence gate held by another adjustment, or key lookup failed: %v); will retry",
			key, documentID, getErr)
	}
	if err := appendStatusHistory(ctx, u.audit, subjectOperation, op.ID,
		"", op.Status, "", "", now); err != nil {
		return err
	}

	promoted, err := u.ops.Promote(ctx, op.ID, codemeta.InvoiceOperationStatusReady.Value, now, now)
	if err != nil {
		return err
	}
	if !promoted {
		return fmt.Errorf("invoice: operation %d could not be promoted to READY (rows=0)", op.ID)
	}
	return appendStatusHistory(ctx, u.audit, subjectOperation, op.ID,
		codemeta.InvoiceOperationStatusCreated.Value,
		codemeta.InvoiceOperationStatusReady.Value, "", "", now)
}

func allowanceSourceLines(in []domain.DocumentLine) []domain.Line {
	out := make([]domain.Line, 0, len(in))
	for _, l := range in {
		out = append(out, domain.Line{
			LineSeq:           l.LineSeq,
			LineType:          l.LineType,
			Description:       l.Description,
			TaxCategory:       domain.TaxCategory(l.TaxCategory),
			AllowanceableBase: l.AllowanceableBase,
			AllowancedAmount:  l.AllowancedAmount,
		})
	}
	return out
}

func adjustmentLinesOf(
	draft *domain.AllowanceDraft, docLines []domain.DocumentLine, doc domain.Document,
) []domain.NewAdjustmentLine {
	bySeq := make(map[int32]int64, len(docLines))
	for _, l := range docLines {
		bySeq[l.LineSeq] = l.ID
	}
	invoiceDate := time.Time{}
	if doc.InvoiceDateTaipei != nil {
		invoiceDate = *doc.InvoiceDateTaipei
	}
	out := make([]domain.NewAdjustmentLine, 0, len(draft.Lines))
	for i, l := range draft.Lines {
		var srcID *int64
		if id, ok := bySeq[l.SourceLineSeq]; ok {
			srcID = &id
		}
		out = append(out, domain.NewAdjustmentLine{
			LineSeq:             int32(i + 1),
			SourceLineID:        srcID,
			OriginalInvoiceNo:   l.OriginalInvoiceNumber,
			OriginalInvoiceDate: invoiceDate,
			OriginalDescription: l.OriginalDescription,
			Quantity:            l.Quantity,
			UnitPriceExTax:      l.UnitPrice,
			NetAmountExTax:      l.Amount,
			TaxAmount:           l.Tax,
			TaxCategory:         int16(l.TaxCategory),
		})
	}
	return out
}

func invoiceDateYmd(doc domain.Document) string {
	if doc.InvoiceDateTaipei == nil {
		return ""
	}
	return doc.InvoiceDateTaipei.In(timeutil.LocationTaipei).Format("20060102")
}
