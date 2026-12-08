package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/Will413028/hawkr/go-pkg/pgxutil"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/repository/postgres/gen"
)

type AdjustmentRepository struct {
	baseRepo
}

func NewAdjustmentRepository(pool *pgxpool.Pool) *AdjustmentRepository {
	return &AdjustmentRepository{baseRepo: baseRepo{pool: pool}}
}

var _ domain.AdjustmentRepository = (*AdjustmentRepository)(nil)

func (r *AdjustmentRepository) GetByID(ctx context.Context, id int64) (domain.Adjustment, error) {
	row, err := r.q(ctx).GetInvoiceAdjustmentByID(ctx, id)
	if err != nil {
		return domain.Adjustment{}, notFound(err, bizcode.InvoiceDocumentNotFound)
	}
	return toAdjustment(row), nil
}

func (r *AdjustmentRepository) ListByDocument(ctx context.Context, documentID int64) ([]domain.Adjustment, error) {
	rows, err := r.q(ctx).ListInvoiceAdjustmentsByDocument(ctx, documentID)
	if err != nil {
		return nil, err
	}
	return toAdjustments(rows), nil
}

func (r *AdjustmentRepository) ListStaleBlocked(ctx context.Context, staleBefore time.Time, limit int32) ([]domain.Adjustment, error) {
	rows, err := r.q(ctx).ListStaleBlockedAdjustments(ctx, gen.ListStaleBlockedAdjustmentsParams{
		StaleBefore: ts(staleBefore),
		RowLimit:    limit,
	})
	if err != nil {
		return nil, err
	}
	return toAdjustments(rows), nil
}

func (r *AdjustmentRepository) ListLines(ctx context.Context, adjustmentID int64) ([]domain.AdjustmentLine, error) {
	rows, err := r.q(ctx).ListInvoiceAdjustmentLines(ctx, adjustmentID)
	if err != nil {
		return nil, err
	}
	return toAdjustmentLines(rows)
}

type CorrectionRequestRepository struct {
	baseRepo
}

func NewCorrectionRequestRepository(pool *pgxpool.Pool) *CorrectionRequestRepository {
	return &CorrectionRequestRepository{baseRepo: baseRepo{pool: pool}}
}

var _ domain.CorrectionRequestRepository = (*CorrectionRequestRepository)(nil)

func (r *AdjustmentRepository) Insert(ctx context.Context, in domain.NewAdjustment) (domain.Adjustment, bool, error) {
	params := gen.InsertInvoiceAdjustmentParams{
		ID:                  in.ID,
		DocumentID:          in.DocumentID,
		AdjustmentType:      in.AdjustmentType,
		Status:              in.Status,
		TriggerKind:         in.TriggerKind,
		RefundNo:            in.RefundNo,
		CorrectionRequestID: in.CorrectionRequestID,
		AllowanceNumber:     in.AllowanceNumber,
		NetAmountExTax:      in.NetAmountExTax,
		TaxAmount:           in.TaxAmount,
		GrossAmount:         in.GrossAmount,
		VoidReasonCode:      in.VoidReasonCode,
		VoidReasonDetail:    in.VoidReasonDetail,
		Now:                 ts(in.Now),
	}
	if in.AllowanceDateTaipei != nil {
		params.AllowanceDateTaipei = dateParam(*in.AllowanceDateTaipei)
	}

	row, err := r.q(ctx).InsertInvoiceAdjustment(ctx, params)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Adjustment{}, false, nil
	}
	if err != nil {
		return domain.Adjustment{}, false, err
	}
	return toAdjustment(row), true, nil
}

func (r *CorrectionRequestRepository) GetByID(ctx context.Context, id int64) (domain.CorrectionRequest, error) {
	row, err := r.q(ctx).GetInvoiceCorrectionRequestByID(ctx, id)
	if err != nil {
		return domain.CorrectionRequest{}, notFound(err, bizcode.InvoiceCorrectionNotAllowed)
	}
	return toCorrectionRequest(row), nil
}

func (r *CorrectionRequestRepository) GetOpenByDocument(ctx context.Context, documentID int64) (domain.CorrectionRequest, error) {
	row, err := r.q(ctx).GetOpenCorrectionRequestByDocument(ctx, documentID)
	if err != nil {
		return domain.CorrectionRequest{}, notFound(err, bizcode.InvoiceCorrectionNotAllowed)
	}
	return toCorrectionRequest(row), nil
}

func (r *CorrectionRequestRepository) GetLatestByOrder(ctx context.Context, orderNo string, buyerID int64) (domain.CorrectionRequest, error) {
	row, err := r.q(ctx).GetLatestCorrectionRequestByOrder(ctx, gen.GetLatestCorrectionRequestByOrderParams{
		SourceRef: orderNo,
		BuyerID:   buyerID,
	})
	if err != nil {
		return domain.CorrectionRequest{}, notFound(err, bizcode.InvoiceCorrectionNotAllowed)
	}
	return toCorrectionRequest(row), nil
}

func (r *CorrectionRequestRepository) Insert(ctx context.Context, in domain.NewCorrectionRequest) (domain.CorrectionRequest, bool, error) {
	row, err := r.q(ctx).InsertInvoiceCorrectionRequest(ctx, gen.InsertInvoiceCorrectionRequestParams{
		ID:                      in.ID,
		DocumentID:              in.DocumentID,
		RequestedByBuyerID:      in.RequestedByBuyerID,
		ExpectedSnapshotVersion: in.ExpectedSnapshotVersion,
		BeforePayload:           in.BeforePayload,
		AfterPayload:            in.AfterPayload,
		Now:                     ts(in.Now),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CorrectionRequest{}, false, nil
	}
	if err != nil {
		return domain.CorrectionRequest{}, false, err
	}
	return toCorrectionRequest(row), true, nil
}

func (r *CorrectionRequestRepository) Reject(ctx context.Context, in domain.RejectCorrection) (bool, error) {
	code := in.ReasonCode
	rows, err := r.q(ctx).RejectInvoiceCorrectionRequest(ctx, gen.RejectInvoiceCorrectionRequestParams{
		RejectReasonCode:   &code,
		RejectReasonDetail: in.ReasonDetail,
		Now:                ts(in.Now),
		ID:                 in.ID,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *CorrectionRequestRepository) MarkUpdatedBeforeIssue(ctx context.Context, id int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceCorrectionUpdatedBeforeIssue(ctx,
		gen.MarkInvoiceCorrectionUpdatedBeforeIssueParams{Now: &now, ID: id})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *CorrectionRequestRepository) StartVoidReissue(ctx context.Context, id, voidAdjustmentID int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).StartInvoiceCorrectionVoidReissue(ctx, gen.StartInvoiceCorrectionVoidReissueParams{
		VoidAdjustmentID: &voidAdjustmentID,
		Now:              ts(now),
		ID:               id,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

type ComplaintRepository struct {
	baseRepo
}

func NewComplaintRepository(pool *pgxpool.Pool) *ComplaintRepository {
	return &ComplaintRepository{baseRepo: baseRepo{pool: pool}}
}

var _ domain.ComplaintRepository = (*ComplaintRepository)(nil)

func (r *ComplaintRepository) Create(ctx context.Context, in domain.NewComplaint) (domain.Complaint, bool, error) {
	row, err := r.q(ctx).InsertInvoiceComplaint(ctx, gen.InsertInvoiceComplaintParams{
		ID:                 in.ID,
		DocumentID:         in.DocumentID,
		IssuerID:           in.IssuerID,
		OrderNo:            snp(in.OrderNo),
		ComplainantBuyerID: in.ComplainantBuyerID,
		ReasonCode:         in.ReasonCode,
		Description:        snp(in.Description),
		SlaDueAt:           ts(in.SlaDueAt),
		Now:                ts(in.Now),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Complaint{}, false, nil
	}
	if err != nil {
		return domain.Complaint{}, false, err
	}
	return toComplaint(row), true, nil
}

func (r *ComplaintRepository) CountWithdrawnByDocument(ctx context.Context, documentID int64) (int64, error) {
	return r.q(ctx).CountWithdrawnComplaintsByDocument(ctx, documentID)
}

func (r *ComplaintRepository) EscalateByBuyer(ctx context.Context, id, buyerID, expectedVersion int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).EscalateInvoiceComplaintByBuyer(ctx, gen.EscalateInvoiceComplaintByBuyerParams{
		Now:                ts(now),
		ID:                 id,
		ComplainantBuyerID: buyerID,
		ExpectedVersion:    expectedVersion,
	})
	return rows == 1, err
}

func (r *ComplaintRepository) Withdraw(ctx context.Context, id, buyerID, expectedVersion int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).WithdrawInvoiceComplaint(ctx, gen.WithdrawInvoiceComplaintParams{
		Now:                ts(now),
		ID:                 id,
		ComplainantBuyerID: buyerID,
		ExpectedVersion:    expectedVersion,
	})
	return rows == 1, err
}

func (r *ComplaintRepository) Reopen(ctx context.Context, id, buyerID, expectedVersion int64, slaDueAt, now time.Time) (bool, error) {
	rows, err := r.q(ctx).ReopenInvoiceComplaint(ctx, gen.ReopenInvoiceComplaintParams{
		SlaDueAt:           ts(slaDueAt),
		Now:                ts(now),
		ID:                 id,
		ComplainantBuyerID: buyerID,
		ExpectedVersion:    expectedVersion,
	})
	return rows == 1, err
}

func (r *ComplaintRepository) AppendEvent(ctx context.Context, in domain.NewComplaintEvent) (domain.ComplaintEvent, error) {
	var actorID *int64
	if in.ActorAccountID != 0 {
		actorID = &in.ActorAccountID
	}
	row, err := r.q(ctx).InsertInvoiceComplaintEvent(ctx, gen.InsertInvoiceComplaintEventParams{
		ComplaintID:          in.ComplaintID,
		EventType:            in.EventType,
		Action:               snp(in.Action),
		ActorType:            in.ActorType,
		ActorAccountID:       actorID,
		Message:              snp(in.Message),
		AttachmentObjectKeys: json.RawMessage(`[]`),
		Now:                  ts(in.Now),
	})
	if err != nil {
		return domain.ComplaintEvent{}, err
	}
	return toComplaintEvent(row), nil
}

func (r *ComplaintRepository) GetByID(ctx context.Context, id int64) (domain.Complaint, error) {
	row, err := r.q(ctx).GetInvoiceComplaintByID(ctx, id)
	if err != nil {
		return domain.Complaint{}, notFound(err, bizcode.InvoiceComplaintNotFound)
	}
	return toComplaint(row), nil
}

func (r *ComplaintRepository) GetForBuyer(ctx context.Context, id, buyerID int64) (domain.Complaint, error) {
	row, err := r.q(ctx).GetInvoiceComplaintForBuyer(ctx, gen.GetInvoiceComplaintForBuyerParams{
		ID:                 id,
		ComplainantBuyerID: buyerID,
	})
	if err != nil {
		return domain.Complaint{}, notFound(err, bizcode.InvoiceComplaintNotFound)
	}
	return toComplaint(row), nil
}

func (r *ComplaintRepository) ListEvents(ctx context.Context, complaintID int64) ([]domain.ComplaintEvent, error) {
	rows, err := r.q(ctx).ListInvoiceComplaintEvents(ctx, complaintID)
	if err != nil {
		return nil, err
	}
	return toComplaintEvents(rows), nil
}

func (r *ComplaintRepository) CountConfirmedViolationOrders(ctx context.Context, issuerID int64, windowStart time.Time) (int64, error) {
	return r.q(ctx).CountConfirmedViolationOrders(ctx, gen.CountConfirmedViolationOrdersParams{
		IssuerID:    issuerID,
		WindowStart: tp(windowStart),
	})
}

func (r *ComplaintRepository) MarkOverdue(ctx context.Context, now time.Time, limit int32) ([]domain.Complaint, error) {
	rows, err := r.q(ctx).MarkOverdueComplaints(ctx, gen.MarkOverdueComplaintsParams{
		Now:      tp(now),
		RowLimit: limit,
	})
	if err != nil {
		return nil, err
	}
	return toComplaints(rows), nil
}

func (r *ComplaintRepository) EscalateOverdue(ctx context.Context, now, escalateBefore time.Time, limit int32) ([]domain.Complaint, error) {
	rows, err := r.q(ctx).EscalateOverdueComplaints(ctx, gen.EscalateOverdueComplaintsParams{
		Now:            ts(now),
		EscalateBefore: tp(escalateBefore),
		RowLimit:       limit,
	})
	if err != nil {
		return nil, err
	}
	return toComplaints(rows), nil
}

func (r *ComplaintRepository) ResolveExpiredBuyerReviews(ctx context.Context, now, reopenAllowedAfter time.Time, resolutionCode string, limit int32) ([]domain.Complaint, error) {
	rows, err := r.q(ctx).ResolveExpiredBuyerReviews(ctx, gen.ResolveExpiredBuyerReviewsParams{
		Now:                tp(now),
		ReopenAllowedAfter: tp(reopenAllowedAfter),
		ResolutionCode:     sp(resolutionCode),
		RowLimit:           limit,
	})
	if err != nil {
		return nil, err
	}
	return toComplaints(rows), nil
}

func (r *ComplaintRepository) DecideEscalated(ctx context.Context, in domain.DecideComplaint) (bool, error) {
	rows, err := r.q(ctx).DecideEscalatedInvoiceComplaint(ctx, gen.DecideEscalatedInvoiceComplaintParams{
		NextStatus:         in.NextStatus,
		Now:                tp(in.Now),
		ResolutionCode:     snp(in.ResolutionCode),
		ResolutionNote:     snp(in.ResolutionNote),
		ReopenAllowedAfter: in.ReopenAllowedAfter,
		DecidedByAccountID: &in.DecidedByAccountID,
		ID:                 in.ID,
		ExpectedVersion:    in.ExpectedVersion,
	})
	return rows > 0, err
}

func (r *ComplaintRepository) ReturnToSeller(ctx context.Context, id, expectedVersion int64, slaDueAt, now time.Time) (bool, error) {
	rows, err := r.q(ctx).ReturnInvoiceComplaintToSeller(ctx, gen.ReturnInvoiceComplaintToSellerParams{
		SlaDueAt:        ts(slaDueAt),
		Now:             ts(now),
		ID:              id,
		ExpectedVersion: expectedVersion,
	})
	return rows > 0, err
}

func (r *ComplaintRepository) MarkSellerResponded(ctx context.Context, id, storeID, expectedVersion int64, buyerReviewDueAt, now time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceComplaintSellerResponded(ctx, gen.MarkInvoiceComplaintSellerRespondedParams{
		BuyerReviewDueAt: tp(buyerReviewDueAt),
		Now:              ts(now),
		ID:               id,
		ExpectedVersion:  expectedVersion,
		StoreID:          storeID,
	})
	return rows == 1, err
}

func (r *ComplaintRepository) EscalateBySeller(ctx context.Context, id, storeID, expectedVersion int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).EscalateInvoiceComplaintBySeller(ctx, gen.EscalateInvoiceComplaintBySellerParams{
		Now:             ts(now),
		ID:              id,
		ExpectedVersion: expectedVersion,
		StoreID:         storeID,
	})
	return rows == 1, err
}

func (r *CorrectionRequestRepository) MarkReissueFailed(ctx context.Context, id int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceCorrectionReissueFailed(ctx, gen.MarkInvoiceCorrectionReissueFailedParams{
		Now: ts(now),
		ID:  id,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *CorrectionRequestRepository) GetReissueFailedByDocument(ctx context.Context, documentID int64) (domain.CorrectionRequest, error) {
	row, err := r.q(ctx).GetReissueFailedCorrectionByDocument(ctx, documentID)
	if err != nil {
		return domain.CorrectionRequest{}, notFound(err, bizcode.InvoiceCorrectionNotAllowed)
	}
	return toCorrectionRequest(row), nil
}

func (r *CorrectionRequestRepository) RetryReissue(ctx context.Context, id, expectedVersion int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).RetryInvoiceCorrectionReissue(ctx, gen.RetryInvoiceCorrectionReissueParams{
		Now:             ts(now),
		ID:              id,
		ExpectedVersion: expectedVersion,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *CorrectionRequestRepository) Complete(ctx context.Context, id, reissuedDocumentID int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).CompleteInvoiceCorrectionRequest(ctx, gen.CompleteInvoiceCorrectionRequestParams{
		ReissuedDocumentID: &reissuedDocumentID,
		Now:                &now,
		ID:                 id,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *AdjustmentRepository) InsertLines(
	ctx context.Context, adjustmentID int64, lines []domain.NewAdjustmentLine, now time.Time,
) error {
	q := r.q(ctx)
	for _, l := range lines {
		if _, err := q.InsertInvoiceAdjustmentLine(ctx, gen.InsertInvoiceAdjustmentLineParams{
			AdjustmentID:        adjustmentID,
			LineSeq:             l.LineSeq,
			SourceLineID:        l.SourceLineID,
			OriginalInvoiceNo:   l.OriginalInvoiceNo,
			OriginalInvoiceDate: pgxutil.DateParam(&l.OriginalInvoiceDate),
			OriginalDescription: l.OriginalDescription,
			Quantity:            l.Quantity,
			UnitPriceExTax:      l.UnitPriceExTax,
			NetAmountExTax:      l.NetAmountExTax,
			TaxAmount:           l.TaxAmount,
			TaxCategory:         l.TaxCategory,
			Now:                 ts(now),
		}); err != nil {
			return err
		}
	}
	return nil
}

func (r *AdjustmentRepository) NextAllowanceNumber(ctx context.Context) (string, error) {
	return r.q(ctx).NextAllowanceNumber(ctx)
}

func (r *AdjustmentRepository) MarkSending(ctx context.Context, id int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceAdjustmentSending(ctx, gen.MarkInvoiceAdjustmentSendingParams{
		ID: id, Now: ts(now),
	})
	return rows > 0, err
}

func (r *AdjustmentRepository) MarkCompleted(ctx context.Context, in domain.MarkAdjustmentCompleted) (bool, error) {
	now := in.Now
	rows, err := r.q(ctx).MarkInvoiceAdjustmentCompleted(ctx, gen.MarkInvoiceAdjustmentCompletedParams{
		ID:                      in.ID,
		Now:                     &now,
		ProviderUploadStatus:    in.ProviderUploadStatus,
		ProviderUploadCheckedAt: in.ProviderUploadCheckedAt,
	})
	return rows > 0, err
}

func (r *AdjustmentRepository) MarkFailedPermanent(
	ctx context.Context, id int64, reasonCode string, now time.Time,
) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceAdjustmentFailedPermanent(ctx, gen.MarkInvoiceAdjustmentFailedPermanentParams{
		ID: id, BlockedReasonCode: &reasonCode, Now: ts(now),
	})
	return rows > 0, err
}

func (r *AdjustmentRepository) Reschedule(ctx context.Context, id int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).RescheduleInvoiceAdjustment(ctx, gen.RescheduleInvoiceAdjustmentParams{
		ID: id, Now: ts(now),
	})
	return rows > 0, err
}

func (r *AdjustmentRepository) MarkWaitingConfirmation(ctx context.Context, id int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceAdjustmentWaitingConfirmation(ctx,
		gen.MarkInvoiceAdjustmentWaitingConfirmationParams{ID: id, Now: ts(now)})
	return rows > 0, err
}

func (r *AdjustmentRepository) MarkFailedUnknown(ctx context.Context, id int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceAdjustmentFailedUnknown(ctx,
		gen.MarkInvoiceAdjustmentFailedUnknownParams{ID: id, Now: ts(now)})
	return rows > 0, err
}

func (r *AdjustmentRepository) GetByRefund(
	ctx context.Context, documentID int64, refundNo string,
) (domain.Adjustment, bool, error) {
	row, err := r.q(ctx).GetInvoiceAdjustmentByRefund(ctx, gen.GetInvoiceAdjustmentByRefundParams{
		DocumentID: documentID, RefundNo: &refundNo,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Adjustment{}, false, nil
		}
		return domain.Adjustment{}, false, err
	}
	return toAdjustment(row), true, nil
}

func (r *AdjustmentRepository) CancelUnsentForIssuer(
	ctx context.Context, issuerID int64, cancelReasonCode string, now time.Time,
) (int64, error) {
	return r.q(ctx).CancelUnsentAdjustmentsForIssuer(ctx, gen.CancelUnsentAdjustmentsForIssuerParams{
		IssuerID: issuerID, CancelReasonCode: &cancelReasonCode, Now: ts(now),
	})
}

func (r *AdjustmentRepository) AdminRetry(
	ctx context.Context, id int64, expectedVersion int64, now time.Time,
) (bool, error) {
	rows, err := r.q(ctx).AdminRetryInvoiceAdjustment(ctx, gen.AdminRetryInvoiceAdjustmentParams{
		ID: id, ExpectedVersion: expectedVersion, Now: ts(now),
	})
	return rows > 0, err
}

func (r *AdjustmentRepository) AdminCancel(
	ctx context.Context, id int64, expectedVersion int64, cancelReasonCode string, now time.Time,
) (bool, error) {
	rows, err := r.q(ctx).AdminCancelInvoiceAdjustment(ctx, gen.AdminCancelInvoiceAdjustmentParams{
		ID: id, ExpectedVersion: expectedVersion, CancelReasonCode: &cancelReasonCode, Now: ts(now),
	})
	return rows > 0, err
}
