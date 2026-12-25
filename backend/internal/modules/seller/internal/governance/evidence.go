package governance

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func errEvidenceNotFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, text.GovernanceEvidenceNotFound(uitext.LocaleFrom(ctx)))
}

func (s *Service) ReadEvidence(ctx context.Context, in model.ReadEvidenceInput) (model.FileContent, error) {
	if err := model.Positive(in.AdminID); err != nil {
		return model.FileContent{}, err
	}
	limit := model.MaxEvidence
	if in.Kind == model.EvidenceReport {
		limit = model.MaxReportEvidence
	}
	if in.Position < 0 || in.Position >= limit {
		return model.FileContent{}, errEvidenceNotFound(ctx)
	}
	var evidence model.Evidence
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		found, err := evidenceAt(ctx, q, in.Kind, in.RefID, in.Position)
		if err != nil {
			return err
		}
		evidence = found.Evidence
		if in.Kind == model.EvidenceInquiry {
			return q.InsertInquiryEvidenceAccess(ctx, store.InsertInquiryEvidenceAccessParams{
				AccessID: uuid.NewV7(), InquiryID: &in.RefID, Position: found.rowPosition, AdminID: in.AdminID, Now: s.d.Now().UTC(),
			})
		}
		access := store.InsertEvidenceAccessParams{
			AccessID: uuid.NewV7(), Position: found.rowPosition, AdminID: in.AdminID, Now: s.d.Now().UTC(),
		}
		if in.Kind == model.EvidenceReport {
			access.ReportID, access.SubmissionSeq = &in.RefID, &found.submissionSeq
		} else {
			access.RequestID = &in.RefID
		}
		return q.InsertEvidenceAccess(ctx, access)
	})
	if err != nil {
		return model.FileContent{}, err
	}
	return model.ReadSecure(ctx, s.d.Media, evidence.AssetID)
}

type evidenceRow struct {
	model.Evidence
	submissionSeq int16
	rowPosition   int32
}

func evidenceAt(ctx context.Context, q *store.Queries, kind model.EvidenceKind, refID uuid.UUID, n int) (evidenceRow, error) {
	switch kind {
	case model.EvidenceReport:
		rows, err := q.ReportEvidence(ctx, refID)
		if err != nil {
			return evidenceRow{}, err
		}
		if n < len(rows) {
			r := rows[n]
			return evidenceRow{Evidence: model.Evidence{AssetID: r.AssetID, ObjectKey: r.ObjectKey}, submissionSeq: r.SubmissionSeq, rowPosition: r.Position}, nil
		}
	case model.EvidenceRequest:
		rows, err := q.RequestEvidence(ctx, refID)
		if err != nil {
			return evidenceRow{}, err
		}
		for _, r := range rows {
			if int(r.Position) == n {
				return evidenceRow{Evidence: model.Evidence{AssetID: r.AssetID, ObjectKey: r.ObjectKey}, rowPosition: r.Position}, nil
			}
		}
	case model.EvidenceInquiry:
		rows, err := q.CaseInquiryEvidence(ctx, []uuid.UUID{refID})
		if err != nil {
			return evidenceRow{}, err
		}
		for _, r := range rows {
			if int(r.Position) == n {
				return evidenceRow{Evidence: model.Evidence{AssetID: r.AssetID, ObjectKey: r.ObjectKey}, rowPosition: r.Position}, nil
			}
		}
	}
	return evidenceRow{}, errEvidenceNotFound(ctx)
}
