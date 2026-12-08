package usecase

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

const (
	sellerExternalEvidenceMax = 5
)

var (
	ErrExternalEvidenceTooMany = errors.New("invoice: evidence_asset_keys exceeds 5 items")
	ErrExternalEvidenceInvalid = errors.New("invoice: evidence_asset_keys must be media object keys, not URLs")
)

type SellerJob struct {
	jobs *AdminJob
	ops  domain.OperationRepository
	docs domain.DocumentRepository
}

func NewSellerJob(jobs *AdminJob, ops domain.OperationRepository, docs domain.DocumentRepository) *SellerJob {
	return &SellerJob{jobs: jobs, ops: ops, docs: docs}
}

type ReportExternalIssuanceInput struct {
	StoreID           int64
	JobID             int64
	InvoiceNo         string
	InvoiceDate       string
	EvidenceAssetKeys []string
	Note              string
	ExpectedVersion   int64
	IdempotencyKey    string
}

func (u *SellerJob) ReportExternalIssuance(ctx context.Context, in ReportExternalIssuanceInput) (domain.OperationView, error) {
	if !externalInvoiceNoPattern.MatchString(in.InvoiceNo) {
		return domain.OperationView{}, ErrExternalInvoiceNoInvalid
	}
	invoiceDate, err := time.Parse(time.DateOnly, in.InvoiceDate)
	if err != nil {
		return domain.OperationView{}, ErrExternalInvoiceDateInvalid
	}
	if utf8.RuneCountInString(in.Note) > adminNoteMaxRunes {
		return domain.OperationView{}, ErrJobNoteTooLong
	}
	if err := validateEvidenceAssetKeys(in.EvidenceAssetKeys); err != nil {
		return domain.OperationView{}, err
	}

	var out domain.OperationView
	err = u.jobs.tx.WithTx(ctx, func(ctx context.Context) error {
		view, err := u.ops.GetViewForSeller(ctx, in.JobID, in.StoreID)
		if err != nil {
			return err
		}
		op := view.Operation
		if op.Version != in.ExpectedVersion {
			return jobBiz(bizcode.InvoiceJobVersionConflict)
		}
		doc, err := u.docs.GetByID(ctx, op.DocumentID)
		if err != nil {
			return err
		}
		if !canReportExternalIssuance(op, doc) {
			return jobBiz(bizcode.InvoiceExternalIssuanceNotAllowed)
		}
		if invoiceDate.Before(domain.InvoiceDateTaipei(doc.IssueNotBefore)) {
			return ErrExternalInvoiceDateTooEarly
		}

		now := u.jobs.now()
		if rerr := u.jobs.resolveExternally(ctx, op, doc, externalIssuance{
			InvoiceNo:      in.InvoiceNo,
			InvoiceDate:    invoiceDate,
			TotalAmount:    doc.TotalAmount,
			Note:           externalNoteWithEvidence(in.Note, in.EvidenceAssetKeys),
			ActorType:      providerActorSeller,
			ActorAccountID: in.StoreID,
			Now:            now,
		}); rerr != nil {
			return rerr
		}

		updated, err := u.ops.GetViewForSeller(ctx, in.JobID, in.StoreID)
		if err != nil {
			return err
		}
		out = updated
		return nil
	})
	if err != nil {
		return domain.OperationView{}, err
	}
	return out, nil
}

func validateEvidenceAssetKeys(keys []string) error {
	if len(keys) > sellerExternalEvidenceMax {
		return ErrExternalEvidenceTooMany
	}
	for _, k := range keys {
		if k == "" ||
			strings.HasPrefix(k, "http://") || strings.HasPrefix(k, "https://") ||
			strings.HasPrefix(k, "/") || strings.Contains(k, "..") {
			return ErrExternalEvidenceInvalid
		}
	}
	return nil
}

func externalNoteWithEvidence(note string, keys []string) string {
	if len(keys) == 0 {
		return note
	}
	joined := "evidence=" + strings.Join(keys, ",")
	if note == "" {
		return joined
	}
	return note + " / " + joined
}
