package governance

import (
	"context"
	"errors"
	"slices"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func errEvidenceNotFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, text.GovernanceEvidenceNotFound(uitext.LocaleFrom(ctx)))
}

func (s *Service) ReadEvidence(ctx context.Context, in sanction.ReadEvidenceInput) (sanction.FileContent, error) {
	if err := sanction.NonNil(in.AdminID); err != nil {
		return sanction.FileContent{}, err
	}
	if in.Position < 0 || in.Position >= sanction.MaxEvidence || in.SubmissionSeq < 0 || in.SubmissionSeq > model.MaxSupplements {
		return sanction.FileContent{}, errEvidenceNotFound(ctx)
	}
	var evidence sanction.Evidence
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		found, err := evidenceAt(ctx, q, in)
		if err != nil {
			return err
		}
		evidence = found.Evidence
		if in.Kind == sanction.EvidenceInquiry {
			return q.InsertInquiryEvidenceAccess(ctx, store.InsertInquiryEvidenceAccessParams{
				AccessID: uuid.NewV7(), InquiryID: ids.FromPtr[ids.CaseInquiryID](&in.RefID), Position: found.rowPosition, AdminID: in.AdminID, Now: s.d.Now().UTC(),
			})
		}
		access := store.InsertEvidenceAccessParams{
			AccessID: uuid.NewV7(), Position: found.rowPosition, AdminID: in.AdminID, Now: s.d.Now().UTC(),
		}
		if in.Kind == sanction.EvidenceReport {
			seq := int16(in.SubmissionSeq) //nolint:gosec // 上限已檢查
			access.ReportID, access.SubmissionSeq = ids.FromPtr[ids.ReportID](&in.RefID), &seq
		} else {
			access.RequestID = ids.FromPtr[ids.MeasureRequestID](&in.RefID)
		}
		return q.InsertEvidenceAccess(ctx, access)
	})
	if err != nil {
		return sanction.FileContent{}, err
	}
	content, err := s.readSecure(ctx, evidence.AssetID)
	if errors.Is(err, sanction.ErrFileMissing) {
		if _, gone := evidenceAt(ctx, store.New(s.d.DB.Conn(ctx)), in); gone != nil {
			return sanction.FileContent{}, gone
		}
	}
	return content, err
}

func (s *Service) readSecure(ctx context.Context, assetID ids.AssetID) (sanction.FileContent, error) {
	body, contentType, err := s.d.Media.ReadSecure(ctx, assetID)
	if err != nil {
		if errors.Is(err, media.ErrNotSecure) || apperr.KindOf(err) != apperr.KindNotFound {
			return sanction.FileContent{}, err
		}
		return sanction.FileContent{}, sanction.ErrFileMissing
	}
	return sanction.FileContent{Body: body, ContentType: contentType}, nil
}

func (s *Service) snapshotImageOwner(ctx context.Context, q *store.Queries, in sanction.ReadSnapshotImageInput) (string, error) {
	owner, err := q.SnapshotEvidenceOwner(ctx, in.SnapshotID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errEvidenceNotFound(ctx)
	}
	if err != nil {
		return "", err
	}
	ids, err := s.d.Snapshots.SnapshotImageIDs(ctx, owner, in.SnapshotID)
	if err != nil {
		return "", err
	}
	if !slices.Contains(ids, in.AssetID) {
		return "", errEvidenceNotFound(ctx)
	}
	return owner, nil
}

func (s *Service) ReadSnapshotImage(ctx context.Context, in sanction.ReadSnapshotImageInput) (sanction.FileContent, error) {
	if err := sanction.NonNil(in.AdminID); err != nil {
		return sanction.FileContent{}, err
	}
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		owner, err := s.snapshotImageOwner(ctx, q, in)
		if err != nil {
			return err
		}
		return q.InsertSnapshotImageAccess(ctx, store.InsertSnapshotImageAccessParams{
			AccessID: uuid.NewV7(), SnapshotOwnerKind: owner, SnapshotID: in.SnapshotID, AssetID: in.AssetID, AdminID: in.AdminID, Now: s.d.Now().UTC(),
		})
	})
	if err != nil {
		return sanction.FileContent{}, err
	}
	content, err := s.readSecure(ctx, in.AssetID)
	if !errors.Is(err, sanction.ErrFileMissing) {
		return content, err
	}
	if _, gone := s.snapshotImageOwner(ctx, store.New(s.d.DB.Conn(ctx)), in); gone != nil {
		return sanction.FileContent{}, gone
	}
	status, statusErr := s.d.Media.CopyStatus(ctx, in.AssetID)
	switch {
	case statusErr != nil && !errors.Is(statusErr, media.ErrAssetNotFound):
		return sanction.FileContent{}, statusErr
	case statusErr == nil && status == media.CopyPending:
		return sanction.FileContent{}, apperr.DeveloperOnly(apperr.KindUnavailable, "evidence image copy is still pending")
	}
	return sanction.FileContent{}, err
}

type evidenceRow struct {
	sanction.Evidence
	rowPosition int32
}

func evidenceAt(ctx context.Context, q *store.Queries, in sanction.ReadEvidenceInput) (evidenceRow, error) {
	n := in.Position
	switch in.Kind {
	case sanction.EvidenceReport:
		r, err := q.SubmissionEvidenceAt(ctx, store.SubmissionEvidenceAtParams{ReportID: ids.From[ids.ReportID](in.RefID), SubmissionSeq: int16(in.SubmissionSeq), Position: int16(n)}) //nolint:gosec // 上限已檢查
		if errors.Is(err, pgx.ErrNoRows) {
			break
		}
		if err != nil {
			return evidenceRow{}, err
		}
		if r.AssetID != nil && r.ObjectKey != nil {
			return evidenceRow{Evidence: sanction.Evidence{AssetID: *r.AssetID, ObjectKey: *r.ObjectKey}, rowPosition: int32(n)}, nil //nolint:gosec // 上限已檢查
		}
	case sanction.EvidenceRequest:
		rows, err := q.RequestEvidence(ctx, ids.From[ids.MeasureRequestID](in.RefID))
		if err != nil {
			return evidenceRow{}, err
		}
		for _, r := range rows {
			if int(r.Position) == n {
				return evidenceRow{Evidence: sanction.Evidence{AssetID: r.AssetID, ObjectKey: r.ObjectKey}, rowPosition: r.Position}, nil
			}
		}
	case sanction.EvidenceInquiry:
		rows, err := q.CaseInquiryEvidence(ctx, []uuid.UUID{in.RefID})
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
