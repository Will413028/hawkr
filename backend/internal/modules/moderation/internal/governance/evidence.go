package governance

import (
	"context"
	"errors"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func errEvidenceNotFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, text.GovernanceEvidenceNotFound(uitext.LocaleFrom(ctx)))
}

func (s *Service) ReadEvidence(ctx context.Context, in sanction.ReadEvidenceInput) (seller.FileContent, error) {
	if err := sanction.Positive(in.AdminID); err != nil {
		return seller.FileContent{}, err
	}
	limit := sanction.MaxEvidence
	if in.Kind == sanction.EvidenceReport {
		limit = sanction.MaxReportEvidence
	}
	if in.Position < 0 || in.Position >= limit {
		return seller.FileContent{}, errEvidenceNotFound(ctx)
	}
	var evidence sanction.Evidence
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		found, err := evidenceAt(ctx, q, in.Kind, in.RefID, in.Position)
		if err != nil {
			return err
		}
		evidence = found.Evidence
		if in.Kind == sanction.EvidenceInquiry {
			return q.InsertInquiryEvidenceAccess(ctx, store.InsertInquiryEvidenceAccessParams{
				AccessID: uuid.NewV7(), InquiryID: &in.RefID, Position: found.rowPosition, AdminID: in.AdminID, Now: s.d.Now().UTC(),
			})
		}
		access := store.InsertEvidenceAccessParams{
			AccessID: uuid.NewV7(), Position: found.rowPosition, AdminID: in.AdminID, Now: s.d.Now().UTC(),
		}
		if in.Kind == sanction.EvidenceReport {
			access.ReportID, access.SubmissionSeq = &in.RefID, &found.submissionSeq
		} else {
			access.RequestID = &in.RefID
		}
		return q.InsertEvidenceAccess(ctx, access)
	})
	if err != nil {
		return seller.FileContent{}, err
	}
	body, contentType, err := s.d.Media.ReadSecure(ctx, evidence.AssetID)
	if err != nil {
		if errors.Is(err, media.ErrNotSecure) || apperr.KindOf(err) != apperr.KindNotFound {
			return seller.FileContent{}, err
		}
		return seller.FileContent{}, seller.ErrFileMissing
	}
	return seller.FileContent{Body: body, ContentType: contentType}, nil
}

type evidenceRow struct {
	sanction.Evidence
	submissionSeq int16
	rowPosition   int32
}

func evidenceAt(ctx context.Context, q *store.Queries, kind sanction.EvidenceKind, refID uuid.UUID, n int) (evidenceRow, error) {
	switch kind {
	case sanction.EvidenceReport:
		rows, err := q.ReportEvidence(ctx, refID)
		if err != nil {
			return evidenceRow{}, err
		}
		if n < len(rows) {
			r := rows[n]
			return evidenceRow{Evidence: sanction.Evidence{AssetID: r.AssetID, ObjectKey: r.ObjectKey}, submissionSeq: r.SubmissionSeq, rowPosition: r.Position}, nil
		}
	case sanction.EvidenceRequest:
		rows, err := q.RequestEvidence(ctx, refID)
		if err != nil {
			return evidenceRow{}, err
		}
		for _, r := range rows {
			if int(r.Position) == n {
				return evidenceRow{Evidence: sanction.Evidence{AssetID: r.AssetID, ObjectKey: r.ObjectKey}, rowPosition: r.Position}, nil
			}
		}
	case sanction.EvidenceInquiry:
		rows, err := q.CaseInquiryEvidence(ctx, []uuid.UUID{refID})
		if err != nil {
			return evidenceRow{}, err
		}
		for _, r := range rows {
			if int(r.Position) == n {
				return evidenceRow{Evidence: sanction.Evidence{AssetID: r.AssetID, ObjectKey: r.ObjectKey}, rowPosition: r.Position}, nil
			}
		}
	}
	return evidenceRow{}, errEvidenceNotFound(ctx)
}
