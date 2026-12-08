package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/go-pkg/database"
	"go.uber.org/zap"

	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

const correctionHoldLease = 60 * time.Second

type OrderSnapshotReviser interface {
	ReviseOrderInvoiceSnapshot(ctx context.Context, in domain.ReviseSnapshotInput) (int64, error)
}

type Correction struct {
	tx          database.TxManager
	corrections domain.CorrectionRequestRepository
	operations  domain.OperationRepository
	documents   domain.DocumentRepository
	adjustments domain.AdjustmentRepository
	orders      OrderSnapshotReviser
	audit       domain.AuditRepository
	log         *zap.Logger
	now         func() time.Time
	newID       func() int64
	maxAttempts int32
}

func NewCorrection(
	tx database.TxManager,
	corrections domain.CorrectionRequestRepository,
	operations domain.OperationRepository,
	documents domain.DocumentRepository,
	adjustments domain.AdjustmentRepository,
	orders OrderSnapshotReviser,
	audit domain.AuditRepository,
	log *zap.Logger,
	now func() time.Time,
	newID func() int64,
	maxAttempts int32,
) *Correction {
	return &Correction{tx: tx, corrections: corrections, operations: operations,
		documents: documents, adjustments: adjustments, orders: orders, audit: audit,
		log: orNop(log), now: now, newID: newID, maxAttempts: maxAttempts}
}

type ExecuteCorrectionInput struct {
	CorrectionID int64
	DocumentID   int64

	DocumentVersion int64

	OperationID int64

	OrderNo string

	ExpectedSnapshotVersion int64

	IssueAttemptSeq int32

	VoidReasonCode *string

	Facts CorrectionFacts

	Revised domain.ReviseDocumentSnapshot

	RevisedLines []domain.NewDocumentLine

	OrderRevision domain.ReviseSnapshotInput
}

type ExecuteCorrectionResult struct {
	CorrectionID int64

	Route CorrectionRoute

	RejectReason string

	NewSnapshotVersion int64
}

var ErrCorrectionDocumentInProgress = errors.New(
	"invoice: correction cannot proceed: document has an operation in flight (ISSUING/VOIDING)")

var ErrCorrectionSendInFlight = errors.New(
	"invoice: correction cannot proceed: issuance in flight (R03 hold lost, document not yet ISSUED)")

func (u *Correction) Execute(ctx context.Context, in ExecuteCorrectionInput) (ExecuteCorrectionResult, error) {
	decision := decideCorrectionRoute(in.Facts)

	switch decision.Route {
	case RouteReject:
		return u.reject(ctx, in.CorrectionID, decision.RejectReason)
	case RouteVoidAndReissue:
		return u.startVoidReissue(ctx, in)
	case RouteOperationInProgress:
		return ExecuteCorrectionResult{}, ErrCorrectionDocumentInProgress
	}

	at := u.now()
	held, err := u.operations.Hold(ctx, in.OperationID, at, at.Add(correctionHoldLease))
	if err != nil {
		return ExecuteCorrectionResult{}, fmt.Errorf("invoice: hold operation for correction: %w", err)
	}
	if !held {
		u.log.Info("invoice.correction.hold_lost",
			zap.Int64("correction_id", in.CorrectionID),
			zap.Int64("operation_id", in.OperationID),
			zap.String("reason", "operation 已離開 READY／RETRY_SCHEDULED，R03 不成立"))
		return ExecuteCorrectionResult{}, ErrCorrectionSendInFlight
	}

	nextVersion, err := u.orders.ReviseOrderInvoiceSnapshot(ctx, in.OrderRevision)
	if err != nil {
		return ExecuteCorrectionResult{}, fmt.Errorf("invoice: revise order snapshot: %w", err)
	}

	revised := in.Revised
	revised.ID = in.DocumentID
	revised.ExpectedVersion = in.DocumentVersion
	revised.SnapshotVersion = int32(nextVersion)
	revised.Now = at

	err = u.tx.WithTx(ctx, func(txCtx context.Context) error {
		if _, err := u.documents.DeleteLines(txCtx, in.DocumentID); err != nil {
			return fmt.Errorf("delete lines: %w", err)
		}
		if err := u.documents.InsertLines(txCtx, in.DocumentID, in.RevisedLines, at); err != nil {
			return fmt.Errorf("insert lines: %w", err)
		}
		ok, err := u.documents.ReviseSnapshot(txCtx, revised)
		if err != nil {
			return fmt.Errorf("revise document snapshot: %w", err)
		}
		if !ok {
			return errCorrectionDocumentDrift
		}
		if _, err := u.operations.ReleaseHold(txCtx, in.OperationID, at); err != nil {
			return fmt.Errorf("release hold: %w", err)
		}
		ok, err = u.corrections.MarkUpdatedBeforeIssue(txCtx, in.CorrectionID, at)
		if err != nil {
			return fmt.Errorf("mark updated before issue: %w", err)
		}
		if !ok {
			return errCorrectionStateDrift
		}
		return u.recordCorrectionTransition(txCtx, in.CorrectionID,
			codemeta.InvoiceCorrectionStatusRequested.Value,
			codemeta.InvoiceCorrectionStatusUpdatedBeforeIssue.Value, correctionReasonR03, at)
	})
	if err != nil {
		return ExecuteCorrectionResult{}, err
	}

	u.log.Info("invoice.correction.updated_before_issue",
		zap.Int64("correction_id", in.CorrectionID),
		zap.Int64("document_id", in.DocumentID),
		zap.Int64("snapshot_version", nextVersion))
	return ExecuteCorrectionResult{CorrectionID: in.CorrectionID,
		Route: RouteUpdateBeforeIssue, NewSnapshotVersion: nextVersion}, nil
}

func (u *Correction) reject(ctx context.Context, correctionID int64, reason string) (ExecuteCorrectionResult, error) {
	at := u.now()
	ok, err := u.corrections.Reject(ctx, domain.RejectCorrection{
		ID: correctionID, ReasonCode: reason, Now: at,
	})
	if err != nil {
		return ExecuteCorrectionResult{}, fmt.Errorf("invoice: reject correction: %w", err)
	}
	if !ok {
		return ExecuteCorrectionResult{}, errCorrectionStateDrift
	}
	if err := u.recordCorrectionTransition(ctx, correctionID,
		codemeta.InvoiceCorrectionStatusRequested.Value,
		codemeta.InvoiceCorrectionStatusRejected.Value, correctionReasonR05, at); err != nil {
		return ExecuteCorrectionResult{}, err
	}
	u.log.Info("invoice.correction.rejected",
		zap.Int64("correction_id", correctionID), zap.String("reason_code", reason))
	return ExecuteCorrectionResult{CorrectionID: correctionID, Route: RouteReject, RejectReason: reason}, nil
}

var (
	errCorrectionStateDrift    = errors.New("invoice: correction state drift (rows=0)")
	errCorrectionDocumentDrift = errors.New("invoice: correction document drift (rows=0)")
)

func (u *Correction) startVoidReissue(ctx context.Context, in ExecuteCorrectionInput) (ExecuteCorrectionResult, error) {
	at := u.now()
	adjustmentID := u.newID()
	correctionID := in.CorrectionID

	orig, err := u.documents.GetByID(ctx, in.DocumentID)
	if err != nil {
		return ExecuteCorrectionResult{}, fmt.Errorf("load original document: %w", err)
	}

	var result ExecuteCorrectionResult
	err = u.tx.WithTx(ctx, func(txCtx context.Context) error {
		adj, created, err := u.adjustments.Insert(txCtx, domain.NewAdjustment{
			ID:                  adjustmentID,
			DocumentID:          in.DocumentID,
			AdjustmentType:      codemeta.InvoiceAdjustmentTypeVoid.Value,
			Status:              codemeta.InvoiceAdjustmentStatusPending.Value,
			TriggerKind:         codemeta.InvoiceAdjustmentTriggerBuyerCorrection.Value,
			CorrectionRequestID: &correctionID,
			VoidReasonCode:      in.VoidReasonCode,
			Now:                 at,
		})
		if err != nil {
			return fmt.Errorf("insert void adjustment: %w", err)
		}
		if !created {
			u.log.Info("invoice.correction.void_adjustment_exists",
				zap.Int64("correction_id", correctionID),
				zap.Int64("adjustment_id", adj.ID))
			ok, err := u.corrections.StartVoidReissue(txCtx, correctionID, adj.ID, at)
			if err != nil {
				return fmt.Errorf("start void reissue (existing adjustment): %w", err)
			}
			if !ok {
				return errCorrectionStateDrift
			}
			result = ExecuteCorrectionResult{CorrectionID: correctionID, Route: RouteVoidAndReissue}
			return nil
		}

		key, ok := domain.OperationKeyFor(codemeta.InvoiceOperationTypeVoid.Value,
			in.DocumentID, adj.ID, in.IssueAttemptSeq, 0)
		if !ok {
			return fmt.Errorf("invoice: build void operation key for adjustment %d", adj.ID)
		}
		opID := u.newID()
		_, opCreated, err := u.operations.Create(txCtx, domain.NewOperation{
			ID:            opID,
			DocumentID:    in.DocumentID,
			AdjustmentID:  adj.ID,
			OperationType: codemeta.InvoiceOperationTypeVoid.Value,
			OperationKey:  key,
			MaxAttempts:   u.maxAttempts,
			NextAttemptAt: at,
			Now:           at,
		})
		if err != nil {
			return fmt.Errorf("create void operation: %w", err)
		}
		if !opCreated {
			if _, getErr := u.operations.GetByKey(txCtx, key); getErr != nil {
				u.log.Error("invoice.correction.void_operation_gate_held",
					zap.Int64("correction_id", correctionID), zap.Int64("adjustment_id", adj.ID),
					zap.String("operation_key", key), zap.Error(getErr))
				return fmt.Errorf(
					"invoice: void operation_key %s not inserted and not found for document %d "+
						"(I5 sequence gate held by another adjustment, or key lookup failed: %w)",
					key, in.DocumentID, getErr)
			}
			u.log.Info("invoice.correction.void_operation_exists",
				zap.Int64("correction_id", correctionID), zap.String("operation_key", key))
		} else {
			promoted, err := u.operations.Promote(txCtx,
				opID, codemeta.InvoiceOperationStatusReady.Value, at, at)
			if err != nil {
				return fmt.Errorf("promote void operation: %w", err)
			}
			if !promoted {
				return errCorrectionStateDrift
			}
		}

		nextSeq := in.IssueAttemptSeq + 1
		if nextSeq < 2 {
			nextSeq = 2
		}
		reissueDoc, reissueCreated, err := u.documents.Create(txCtx,
			buildReissueDocument(u.newID(), orig, in.Revised, in.RevisedLines, in.OrderNo, nextSeq, at))
		if err != nil {
			return fmt.Errorf("create reissue document: %w", err)
		}
		if reissueCreated {
			if err := u.documents.InsertLines(txCtx, reissueDoc.ID, in.RevisedLines, at); err != nil {
				return fmt.Errorf("insert reissue lines: %w", err)
			}
			rkey, ok := domain.OperationKeyFor(codemeta.InvoiceOperationTypeReissue.Value,
				reissueDoc.ID, 0, nextSeq, 0)
			if !ok {
				return fmt.Errorf("no operation_key rule for REISSUE")
			}
			if _, _, err := u.operations.Create(txCtx, domain.NewOperation{
				ID:                u.newID(),
				DocumentID:        reissueDoc.ID,
				OperationType:     codemeta.InvoiceOperationTypeReissue.Value,
				OperationKey:      rkey,
				ProviderRequestNo: derefString(reissueDoc.ProviderRequestNo),
				MaxAttempts:       u.maxAttempts,
				NextAttemptAt:     at,
				Now:               at,
			}); err != nil {
				return fmt.Errorf("create reissue operation: %w", err)
			}
		} else {
			u.log.Info("invoice.correction.reissue_document_exists",
				zap.Int64("correction_id", correctionID),
				zap.Int64("reissue_document_id", reissueDoc.ID))
		}

		ok2, err := u.corrections.StartVoidReissue(txCtx, correctionID, adj.ID, at)
		if err != nil {
			return fmt.Errorf("start void reissue: %w", err)
		}
		if !ok2 {
			return errCorrectionStateDrift
		}

		result = ExecuteCorrectionResult{CorrectionID: correctionID, Route: RouteVoidAndReissue}
		return nil
	})
	if err != nil {
		return ExecuteCorrectionResult{}, err
	}

	u.log.Info("invoice.correction.void_reissue_started",
		zap.Int64("correction_id", correctionID),
		zap.Int64("document_id", in.DocumentID))
	return result, nil
}

type SubmitCorrectionInput struct {
	DocumentID int64
	BuyerID    int64

	ExpectedSnapshotVersion int32

	BeforePayload []byte
	AfterPayload  []byte

	OperationID     int64
	IssueAttemptSeq int32
	VoidReasonCode  *string
	OrderNo         string
	Facts           CorrectionFacts
	Revised         domain.ReviseDocumentSnapshot
	RevisedLines    []domain.NewDocumentLine
	OrderRevision   domain.ReviseSnapshotInput
}

var ErrCorrectionAlreadyInProgress = errors.New("invoice: correction already in progress for this document")

var ErrCorrectionSnapshotStale = errors.New("invoice: correction expected snapshot version is stale")

func (u *Correction) Submit(ctx context.Context, in SubmitCorrectionInput) (ExecuteCorrectionResult, error) {
	at := u.now()
	correctionID := u.newID()

	if decideCorrectionRoute(in.Facts).Route == RouteOperationInProgress {
		u.log.Info("invoice.correction.document_in_progress",
			zap.Int64("document_id", in.DocumentID),
			zap.String("document_status", in.Facts.DocumentStatus),
			zap.String("action", "回 9351 請稍後再試；不建立 correction 請求"))
		return ExecuteCorrectionResult{}, ErrCorrectionDocumentInProgress
	}

	err := u.tx.WithTx(ctx, func(txCtx context.Context) error {
		doc, err := u.documents.LockForCorrection(txCtx, in.DocumentID)
		if err != nil {
			return fmt.Errorf("lock document for correction: %w", err)
		}
		if doc.SnapshotVersion != in.ExpectedSnapshotVersion {
			return fmt.Errorf("%w (expected=%d actual=%d)",
				ErrCorrectionSnapshotStale, in.ExpectedSnapshotVersion, doc.SnapshotVersion)
		}

		_, created, err := u.corrections.Insert(txCtx, domain.NewCorrectionRequest{
			ID:                      correctionID,
			DocumentID:              in.DocumentID,
			RequestedByBuyerID:      in.BuyerID,
			ExpectedSnapshotVersion: in.ExpectedSnapshotVersion,
			BeforePayload:           in.BeforePayload,
			AfterPayload:            in.AfterPayload,
			Now:                     at,
		})
		if err != nil {
			return fmt.Errorf("insert correction request: %w", err)
		}
		if !created {
			return ErrCorrectionAlreadyInProgress
		}
		return nil
	})
	if err != nil {
		return ExecuteCorrectionResult{}, err
	}

	u.log.Info("invoice.correction.requested",
		zap.Int64("correction_id", correctionID),
		zap.Int64("document_id", in.DocumentID))

	out, execErr := u.Execute(ctx, ExecuteCorrectionInput{
		CorrectionID:            correctionID,
		DocumentID:              in.DocumentID,
		DocumentVersion:         in.Revised.ExpectedVersion,
		OperationID:             in.OperationID,
		OrderNo:                 in.OrderNo,
		ExpectedSnapshotVersion: int64(in.ExpectedSnapshotVersion),
		IssueAttemptSeq:         in.IssueAttemptSeq,
		VoidReasonCode:          in.VoidReasonCode,
		Facts:                   in.Facts,
		Revised:                 in.Revised,
		RevisedLines:            in.RevisedLines,
		OrderRevision:           in.OrderRevision,
	})
	if execErr != nil {
		u.releaseGateAfterBranchFailure(ctx, correctionID, execErr)
		return ExecuteCorrectionResult{}, execErr
	}
	return out, nil
}

func (u *Correction) releaseGateAfterBranchFailure(ctx context.Context, correctionID int64, cause error) {
	ok, err := u.corrections.Reject(ctx, domain.RejectCorrection{
		ID:         correctionID,
		ReasonCode: codemeta.InvoiceCorrectionRejectReasonProviderUnavailable.Value,
		Now:        u.now(),
	})
	if err != nil || !ok {
		u.log.Error("invoice.correction.gate_stuck",
			zap.Int64("correction_id", correctionID),
			zap.Bool("reject_applied", ok),
			zap.NamedError("reject_error", err),
			zap.NamedError("original_cause", cause),
			zap.String("impact", "該 document 的序列閘門被 REQUESTED 佔住，買家無法再提出任何修改"))
		return
	}
	u.log.Warn("invoice.correction.gate_released",
		zap.Int64("correction_id", correctionID),
		zap.NamedError("cause", cause),
		zap.String("action", "分支執行失敗，已婉拒以釋放序列閘門；買家可再送一次"))
}

func buildReissueDocument(
	id int64, orig domain.Document, revised domain.ReviseDocumentSnapshot,
	lines []domain.NewDocumentLine, orderNo string, nextSeq int32, now time.Time,
) domain.NewDocument {
	carrierType := ""
	if revised.CarrierType != nil {
		carrierType = *revised.CarrierType
	}
	donationCode := ""
	if revised.DonationCode != nil {
		donationCode = *revised.DonationCode
	}
	originalID := orig.ID

	kind := codemeta.InvoiceDocumentKindB2c.Value
	if domain.IsB2B(revised.RecipientTaxID) {
		kind = codemeta.InvoiceDocumentKindB2b.Value
	}
	header := domain.BuildHeader(reissueHeaderLines(lines), revised.RecipientTaxID)

	invoiceDate := domain.InvoiceDateTaipei(now)
	var deadline *time.Time
	if d, ok := domain.StatutoryDeadline(invoiceDate, kind); ok {
		deadline = &d
	}

	return domain.NewDocument{
		ID:                  id,
		IssuerID:            orig.IssuerID,
		IssuerNameSnapshot:  orig.IssuerNameSnapshot,
		IssuerTaxIDSnapshot: derefString(orig.IssuerTaxIDSnapshot),
		SourceType:          orig.SourceType,
		SourceRef:           derefString(orig.SourceRef),
		TriggerType:         orig.TriggerType,

		RecipientType:  revised.RecipientType,
		RecipientRefID: revised.RecipientRefID,
		RecipientName:  revised.RecipientName,
		RecipientTaxID: revised.RecipientTaxID,
		RecipientEmail: revised.RecipientEmail,
		CarrierID1:     revised.CarrierID1,
		CarrierID2:     revised.CarrierID2,
		CarrierType:    carrierType,
		DonationCode:   donationCode,

		DocumentKind:    kind,
		FulfillmentMode: orig.FulfillmentMode,
		Status:          codemeta.InvoiceDocumentStatusPending.Value,

		SnapshotVersion:        orig.SnapshotVersion,
		IssueAttemptSeq:        nextSeq,
		ProviderAccountVersion: orig.ProviderAccountVersion,
		OriginalDocumentID:     &originalID,

		SalesAmount:        header.SalesAmount,
		FreeTaxSalesAmount: header.FreeTaxSalesAmount,
		ZeroTaxSalesAmount: header.ZeroTaxSalesAmount,
		TaxAmount:          header.TaxAmount,
		TotalAmount:        header.TotalAmount,
		TaxType:            int16(header.TaxType), //nolint:gosec // 值域由 CodeMeta 守
		TaxRateBps:         orig.TaxRateBps,

		Provider:          derefString(orig.Provider),
		ProviderRequestNo: domain.ProviderRequestNoForOrder(orderNo, orig.SnapshotVersion, nextSeq),

		InvoiceDateTaipei: &invoiceDate,
		TaxPeriodCode:     taxPeriodFor(kind, invoiceDate),

		IssueNotBefore:      now,
		PaidAt:              orig.PaidAt,
		StatutoryDeadlineAt: deadline,
		SourceSnapshot:      orig.SourceSnapshot,
		Now:                 now,
	}
}

func reissueHeaderLines(in []domain.NewDocumentLine) []domain.Line {
	out := make([]domain.Line, 0, len(in))
	for _, l := range in {
		out = append(out, domain.Line{
			LineSeq:     l.LineSeq,
			LineType:    l.LineType,
			Description: l.Description,
			Quantity:    l.Quantity,
			UnitPrice:   l.UnitPrice,
			NetAmount:   l.NetAmount,
			TaxCategory: domain.TaxCategory(l.TaxCategory),
		})
	}
	return out
}

const (
	correctionReasonR03 = "CORRECTION_R03_UPDATED_BEFORE_ISSUE"
	correctionReasonR05 = "CORRECTION_R05_REJECTED"
)

func (u *Correction) recordCorrectionTransition(
	ctx context.Context, correctionID int64, from, to, reasonCode string, now time.Time,
) error {
	if u.audit == nil || from == to {
		return nil
	}
	return appendStatusHistory(ctx, u.audit, subjectCorrectionRequest, correctionID,
		from, to, reasonCode, "", now)
}
