package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/Will413028/hawkr/go-pkg/pgxutil"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/repository/postgres/gen"
)

type DocumentRepository struct {
	baseRepo
	ring *KeyRing
}

func NewDocumentRepository(pool *pgxpool.Pool, ring *KeyRing) *DocumentRepository {
	return &DocumentRepository{baseRepo: baseRepo{pool: pool}, ring: ring}
}

var _ domain.DocumentRepository = (*DocumentRepository)(nil)

func (r *DocumentRepository) ClaimNotificationResend(
	ctx context.Context, id int64, windowStart, now time.Time,
) (int32, bool, error) {
	seq, err := r.q(ctx).ClaimInvoiceNotificationResend(ctx, gen.ClaimInvoiceNotificationResendParams{
		Now:         tp(now),
		ID:          id,
		WindowStart: tp(windowStart),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return seq, true, nil
}

func (r *DocumentRepository) GetByID(ctx context.Context, id int64) (domain.Document, error) {
	row, err := r.q(ctx).GetInvoiceDocumentByID(ctx, id)
	if err != nil {
		return domain.Document{}, notFound(err, bizcode.InvoiceDocumentNotFound)
	}
	return toDocument(row)
}

func (r *DocumentRepository) GetBySourceRef(ctx context.Context, sourceRef string) (domain.Document, error) {
	row, err := r.q(ctx).GetInvoiceDocumentBySourceRef(ctx, sp(sourceRef))
	if err != nil {
		return domain.Document{}, notFound(err, bizcode.InvoiceDocumentNotFound)
	}
	return toDocument(row)
}

func (r *DocumentRepository) GetForBuyer(ctx context.Context, sourceRef string, buyerID int64) (domain.Document, error) {
	row, err := r.q(ctx).GetInvoiceDocumentForBuyer(ctx, gen.GetInvoiceDocumentForBuyerParams{
		SourceRef:      sp(sourceRef),
		RecipientRefID: &buyerID,
	})
	if err != nil {
		return domain.Document{}, notFound(err, bizcode.InvoiceDocumentNotFound)
	}
	return toDocument(row)
}

func (r *DocumentRepository) ListLines(ctx context.Context, documentID int64) ([]domain.DocumentLine, error) {
	rows, err := r.q(ctx).ListInvoiceDocumentLines(ctx, documentID)
	if err != nil {
		return nil, err
	}
	return toDocumentLines(rows)
}

func (r *DocumentRepository) FetchApproachingStatutoryDeadlines(ctx context.Context, threshold time.Time, limit int32) ([]domain.Document, error) {
	rows, err := r.q(ctx).FetchApproachingStatutoryDeadlines(ctx, gen.FetchApproachingStatutoryDeadlinesParams{
		Threshold: tp(threshold),
		RowLimit:  limit,
	})
	if err != nil {
		return nil, err
	}
	return toDocuments(rows)
}

func (r *DocumentRepository) FetchDuePdfFetches(ctx context.Context, now time.Time, limit int32) ([]domain.Document, error) {
	rows, err := r.q(ctx).FetchDuePdfFetches(ctx, gen.FetchDuePdfFetchesParams{
		Now:      tp(now),
		RowLimit: limit,
	})
	if err != nil {
		return nil, err
	}
	return toDocuments(rows)
}

func (r *DocumentRepository) ClaimPdfFetch(ctx context.Context, id int64, now, leaseUntil time.Time) (bool, error) {
	rows, err := r.q(ctx).ClaimPdfFetch(ctx, gen.ClaimPdfFetchParams{
		LeaseUntil:      tp(leaseUntil),
		Now:             ts(now),
		ID:              id,
		ClaimableBefore: tp(now),
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *DocumentRepository) MarkPdfFetchDone(ctx context.Context, id int64, objectKey string, now time.Time) error {
	_, err := r.q(ctx).MarkPdfFetchDone(ctx, gen.MarkPdfFetchDoneParams{
		PdfObjectKey: sp(objectKey),
		Now:          ts(now),
		ID:           id,
	})
	return err
}

func (r *DocumentRepository) MarkPdfFetchStopped(ctx context.Context, id int64, now time.Time) error {
	_, err := r.q(ctx).MarkPdfFetchStopped(ctx, gen.MarkPdfFetchStoppedParams{
		Now: ts(now),
		ID:  id,
	})
	return err
}

func (r *DocumentRepository) UpdatePdfFetchAttempt(ctx context.Context, id int64, nextAttemptAt, now time.Time) error {
	return r.q(ctx).UpdatePdfFetchAttempt(ctx, gen.UpdatePdfFetchAttemptParams{
		NextAttemptAt: tp(nextAttemptAt),
		Now:           ts(now),
		ID:            id,
	})
}

func (r *DocumentRepository) FetchDueUploadRechecks(ctx context.Context, now time.Time, limit int32) ([]domain.Document, error) {
	rows, err := r.q(ctx).FetchDueUploadRechecks(ctx, gen.FetchDueUploadRechecksParams{
		Now:      tp(now),
		RowLimit: limit,
	})
	if err != nil {
		return nil, err
	}
	return toDocuments(rows)
}

func (r *DocumentRepository) ClaimUploadRecheck(ctx context.Context, id int64, now, leaseUntil time.Time) (bool, error) {
	rows, err := r.q(ctx).ClaimUploadRecheck(ctx, gen.ClaimUploadRecheckParams{
		LeaseUntil:      tp(leaseUntil),
		Now:             ts(now),
		ID:              id,
		ClaimableBefore: tp(now),
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *DocumentRepository) RecordUploadRecheckResult(ctx context.Context, id int64, providerUploadStatus *int16, now time.Time, nextAt *time.Time) error {
	_, err := r.q(ctx).RecordUploadRecheckResult(ctx, gen.RecordUploadRecheckResultParams{
		ProviderUploadStatus: providerUploadStatus,
		Now:                  tp(now),
		UploadRecheckNextAt:  nextAt,
		ID:                   id,
	})
	return err
}

func (r *DocumentRepository) Create(ctx context.Context, in domain.NewDocument) (domain.Document, bool, error) {
	emailCT, err := r.ring.encryptOptional(in.RecipientEmail)
	if err != nil {
		return domain.Document{}, false, err
	}
	phoneCT, err := r.ring.encryptOptional(in.RecipientPhone)
	if err != nil {
		return domain.Document{}, false, err
	}
	carrier1CT, err := r.ring.encryptOptional(in.CarrierID1)
	if err != nil {
		return domain.Document{}, false, err
	}
	carrier2CT, err := r.ring.encryptOptional(in.CarrierID2)
	if err != nil {
		return domain.Document{}, false, err
	}

	row, err := r.q(ctx).InsertInvoiceDocument(ctx, gen.InsertInvoiceDocumentParams{
		ID:                          in.ID,
		IssuerID:                    in.IssuerID,
		IssuerNameSnapshot:          in.IssuerNameSnapshot,
		IssuerTaxIDSnapshot:         snp(in.IssuerTaxIDSnapshot),
		SourceType:                  in.SourceType,
		SourceRef:                   snp(in.SourceRef),
		TriggerType:                 in.TriggerType,
		RecipientType:               in.RecipientType,
		RecipientRefID:              in.RecipientRefID,
		RecipientName:               in.RecipientName,
		RecipientTaxID:              in.RecipientTaxID,
		RecipientEmailCiphertext:    emailCT,
		RecipientEmailHash:          r.ring.hashOptional(in.RecipientEmail),
		RecipientPhoneCiphertext:    phoneCT,
		CarrierType:                 snp(in.CarrierType),
		CarrierId1Ciphertext:        carrier1CT,
		CarrierId2Ciphertext:        carrier2CT,
		CarrierValueHash:            r.ring.hashOptional(in.CarrierID1),
		DonationCode:                snp(in.DonationCode),
		DocumentKind:                in.DocumentKind,
		FulfillmentMode:             in.FulfillmentMode,
		Status:                      in.Status,
		NotApplicableReason:         snp(in.NotApplicableReason),
		SnapshotVersion:             in.SnapshotVersion,
		IssueAttemptSeq:             in.IssueAttemptSeq,
		ProviderAccountVersion:      in.ProviderAccountVersion,
		OriginalDocumentID:          in.OriginalDocumentID,
		SalesAmount:                 in.SalesAmount,
		FreeTaxSalesAmount:          in.FreeTaxSalesAmount,
		ZeroTaxSalesAmount:          in.ZeroTaxSalesAmount,
		TaxAmount:                   in.TaxAmount,
		TotalAmount:                 in.TotalAmount,
		TaxType:                     in.TaxType,
		TaxRateBps:                  in.TaxRateBps,
		Provider:                    snp(in.Provider),
		ProviderRequestNo:           snp(in.ProviderRequestNo),
		ReceiptNo:                   snp(in.ReceiptNo),
		ReceiptAuthorizationVersion: snp(in.ReceiptAuthorizationVersion),
		InvoiceDateTaipei:           pgxutil.DateParam(in.InvoiceDateTaipei),
		TaxPeriodCode:               snp(in.TaxPeriodCode),
		IssueNotBefore:              ts(in.IssueNotBefore),
		PaidAt:                      in.PaidAt,
		StatutoryDeadlineAt:         in.StatutoryDeadlineAt,
		SourceSnapshot:              in.SourceSnapshot,
		Now:                         ts(in.Now),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Document{}, false, nil
	}
	if err != nil {
		return domain.Document{}, false, err
	}
	doc, err := toDocument(row)
	if err != nil {
		return domain.Document{}, false, err
	}
	return doc, true, nil
}

func (r *DocumentRepository) InsertLines(ctx context.Context, documentID int64, lines []domain.NewDocumentLine, now time.Time) error {
	if len(lines) == 0 {
		return nil
	}
	params := make([]gen.BulkInsertInvoiceDocumentLinesParams, 0, len(lines))
	for _, l := range lines {
		var skuID *uuid.UUID
		if l.SkuID != "" {
			u, err := uuid.Parse(l.SkuID)
			if err != nil {
				return fmt.Errorf("invoice line %d: sku_id %q is not a UUID: %w", l.LineSeq, l.SkuID, err)
			}
			skuID = &u
		}
		params = append(params, gen.BulkInsertInvoiceDocumentLinesParams{
			DocumentID:        documentID,
			LineSeq:           l.LineSeq,
			LineType:          l.LineType,
			OrderItemID:       inp(l.OrderItemID),
			SkuID:             skuID,
			Description:       l.Description,
			Unit:              snp(l.Unit),
			Quantity:          l.Quantity,
			UnitPrice:         l.UnitPrice,
			NetAmount:         l.NetAmount,
			TaxCategory:       l.TaxCategory,
			TaxRateBps:        l.TaxRateBps,
			Remark:            snp(l.Remark),
			AllocatedDiscount: l.AllocatedDiscount,
			AllowanceableBase: l.AllowanceableBase,
			CreatedAt:         ts(now),
		})
	}
	n, err := r.q(ctx).BulkInsertInvoiceDocumentLines(ctx, params)
	if err != nil {
		return err
	}
	if int(n) != len(lines) {
		return fmt.Errorf("invoice: bulk insert document lines wrote %d of %d rows (document_id=%d)", n, len(lines), documentID)
	}
	return nil
}

func (r *DocumentRepository) LockForCorrection(ctx context.Context, documentID int64) (domain.Document, error) {
	row, err := r.q(ctx).LockInvoiceDocumentForCorrection(ctx, documentID)
	if err != nil {
		return domain.Document{}, notFound(err, bizcode.InvoiceDocumentNotFound)
	}
	return toDocument(row)
}

func (r *DocumentRepository) DeleteLines(ctx context.Context, documentID int64) (int64, error) {
	return r.q(ctx).DeleteInvoiceDocumentLines(ctx, documentID)
}

func (r *DocumentRepository) ReviseSnapshot(ctx context.Context, in domain.ReviseDocumentSnapshot) (bool, error) {
	emailCT, err := r.ring.encryptOptional(in.RecipientEmail)
	if err != nil {
		return false, err
	}
	carrier1CT, err := r.ring.encryptOptional(in.CarrierID1)
	if err != nil {
		return false, err
	}
	carrier2CT, err := r.ring.encryptOptional(in.CarrierID2)
	if err != nil {
		return false, err
	}

	rows, err := r.q(ctx).ReviseInvoiceDocumentSnapshot(ctx, gen.ReviseInvoiceDocumentSnapshotParams{
		SnapshotVersion:          in.SnapshotVersion,
		DocumentKind:             in.DocumentKind,
		SalesAmount:              in.SalesAmount,
		FreeTaxSalesAmount:       in.FreeTaxSalesAmount,
		ZeroTaxSalesAmount:       in.ZeroTaxSalesAmount,
		TaxAmount:                in.TaxAmount,
		TotalAmount:              in.TotalAmount,
		StatutoryDeadlineAt:      in.StatutoryDeadline,
		RecipientType:            in.RecipientType,
		RecipientRefID:           in.RecipientRefID,
		RecipientName:            in.RecipientName,
		RecipientTaxID:           in.RecipientTaxID,
		RecipientEmailCiphertext: emailCT,
		RecipientEmailHash:       r.ring.hashOptional(in.RecipientEmail),
		CarrierType:              in.CarrierType,
		CarrierId1Ciphertext:     carrier1CT,
		CarrierId2Ciphertext:     carrier2CT,
		CarrierValueHash:         r.ring.hashOptional(in.CarrierID1),
		DonationCode:             in.DonationCode,
		Now:                      ts(in.Now),
		ID:                       in.ID,
		ExpectedVersion:          in.ExpectedVersion,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *DocumentRepository) NextReceiptNo(ctx context.Context) (string, error) {
	return r.q(ctx).NextReceiptNo(ctx)
}

func (r *DocumentRepository) MarkIssuing(ctx context.Context, id int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceDocumentIssuing(ctx, gen.MarkInvoiceDocumentIssuingParams{
		Now: ts(now),
		ID:  id,
	})
	return rows > 0, err
}

func (r *DocumentRepository) MarkIssued(ctx context.Context, in domain.MarkDocumentIssued) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceDocumentIssued(ctx, gen.MarkInvoiceDocumentIssuedParams{
		Provider:            snp(in.Provider),
		ProviderInvoiceNo:   snp(in.ProviderInvoiceNo),
		ProviderRandomCode:  snp(in.ProviderRandomCode),
		ProviderIssuedAt:    in.ProviderIssuedAt,
		InvoiceDateTaipei:   pgxutil.DateParam(in.InvoiceDateTaipei),
		TaxPeriodCode:       snp(in.TaxPeriodCode),
		PdfFetchNextAt:      in.PdfFetchNextAt,
		UploadRecheckNextAt: in.UploadRecheckNextAt,
		Now:                 ts(in.Now),
		ID:                  in.ID,
	})
	return rows > 0, err
}

func (r *DocumentRepository) MarkReceiptIssued(ctx context.Context, in domain.MarkReceiptIssued) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceDocumentReceiptIssued(ctx, gen.MarkInvoiceDocumentReceiptIssuedParams{
		ReceiptAuthorizationVersion: snp(in.AuthorizationVersion),
		PdfObjectKey:                snp(in.PdfObjectKey),
		ProviderIssuedAt:            &in.IssuedAt,
		Now:                         ts(in.Now),
		ID:                          in.ID,
	})
	return rows > 0, err
}

func (r *DocumentRepository) MarkIssueFailed(ctx context.Context, id int64, reasonCode string, now time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceDocumentIssueFailed(ctx, gen.MarkInvoiceDocumentIssueFailedParams{
		ManualReasonCode: nilIfBlank(reasonCode),
		Now:              ts(now),
		ID:               id,
	})
	return rows > 0, err
}

func (r *DocumentRepository) MarkPendingRetry(ctx context.Context, id int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceDocumentPendingRetry(ctx, gen.MarkInvoiceDocumentPendingRetryParams{
		Now: ts(now),
		ID:  id,
	})
	return rows > 0, err
}

func (r *DocumentRepository) MarkAwaitingManual(ctx context.Context, id int64, manualReasonCode string, now time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceDocumentAwaitingManual(ctx, gen.MarkInvoiceDocumentAwaitingManualParams{
		ManualReasonCode: snp(manualReasonCode),
		Now:              ts(now),
		ID:               id,
	})
	return rows > 0, err
}

func (r *DocumentRepository) WithDecryptedRecipient(ctx context.Context, id int64, fn func(domain.RecipientSecrets) error) error {
	row, err := r.q(ctx).GetInvoiceDocumentByID(ctx, id)
	if err != nil {
		return notFound(err, bizcode.InvoiceDocumentNotFound)
	}
	secrets, err := r.ring.openRecipient(row)
	if err != nil {
		return err
	}
	return fn(secrets)
}

func (r *DocumentRepository) ResumeFromManual(ctx context.Context, id, expectedVersion int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).ResumeInvoiceDocumentFromManual(ctx, gen.ResumeInvoiceDocumentFromManualParams{
		Now:             ts(now),
		ID:              id,
		ExpectedVersion: expectedVersion,
	})
	return rows > 0, err
}

func (r *DocumentRepository) MarkResolvedExternally(ctx context.Context, in domain.MarkDocumentResolvedExternally) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceDocumentResolvedExternally(ctx, gen.MarkInvoiceDocumentResolvedExternallyParams{
		ExternalInvoiceNo:   &in.ExternalInvoiceNo,
		ExternalInvoiceDate: dateParam(in.ExternalInvoiceDate),
		ExternalReportedAt:  tp(in.ExternalReportedAt),
		Now:                 ts(in.Now),
		ID:                  in.ID,
	})
	return rows > 0, err
}

func (r *DocumentRepository) GetByProviderRequestNo(ctx context.Context, providerRequestNo string) (domain.Document, error) {
	row, err := r.q(ctx).GetInvoiceDocumentByProviderRequestNo(ctx, &providerRequestNo)
	if err != nil {
		return domain.Document{}, notFound(err, bizcode.InvoiceDocumentNotFound)
	}
	return toDocument(row)
}

func (r *DocumentRepository) MarkVoiding(ctx context.Context, id int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceDocumentVoiding(ctx, gen.MarkInvoiceDocumentVoidingParams{
		Now: ts(now),
		ID:  id,
	})
	return rows > 0, err
}

func (r *DocumentRepository) MarkVoided(ctx context.Context, id int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceDocumentVoided(ctx, gen.MarkInvoiceDocumentVoidedParams{
		Now: &now,
		ID:  id,
	})
	return rows > 0, err
}

func (r *DocumentRepository) RestoreToIssued(ctx context.Context, id int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).RestoreInvoiceDocumentToIssued(ctx, gen.RestoreInvoiceDocumentToIssuedParams{
		Now: ts(now),
		ID:  id,
	})
	return rows > 0, err
}

func (r *DocumentRepository) MarkSuperseded(ctx context.Context, id, supersededBy int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceDocumentSuperseded(ctx, gen.MarkInvoiceDocumentSupersededParams{
		SupersededByID: &supersededBy,
		Now:            ts(now),
		ID:             id,
	})
	return rows > 0, err
}

func (r *DocumentRepository) CancelBeforeIssue(ctx context.Context, id int64, reasonCode, reason string, now time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceDocumentCancelledBeforeIssue(ctx, gen.MarkInvoiceDocumentCancelledBeforeIssueParams{
		CancelReasonCode: &reasonCode,
		CancelReason:     nilIfBlank(reason),
		Now:              ts(now),
		ID:               id,
	})
	return rows > 0, err
}

func (r *DocumentRepository) AddAllowanceTotal(
	ctx context.Context, documentID, delta int64, now time.Time,
) (bool, error) {
	rows, err := r.q(ctx).AddInvoiceDocumentAllowanceTotal(ctx, gen.AddInvoiceDocumentAllowanceTotalParams{
		ID: documentID, DeltaAmount: delta, Now: ts(now),
	})
	return rows > 0, err
}

func (r *DocumentRepository) AddLineAllowancedAmount(
	ctx context.Context, lineID, delta int64, _ time.Time,
) (bool, error) {
	rows, err := r.q(ctx).AddInvoiceDocumentLineAllowancedAmount(ctx,
		gen.AddInvoiceDocumentLineAllowancedAmountParams{ID: lineID, DeltaAmount: delta})
	return rows > 0, err
}
