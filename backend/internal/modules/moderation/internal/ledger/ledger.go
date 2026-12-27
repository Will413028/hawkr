package ledger

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
)

func AddMeasure(ctx context.Context, q *store.Queries, p store.InsertMeasureParams) (store.ModerationMeasure, error) {
	switch {
	case p.RequestID == nil:
		row, err := q.InsertMeasure(ctx, p)
		return store.ModerationMeasure(row), err
	case p.AdminID != nil:
		row, err := q.InsertMeasureWithAdminRequest(ctx, store.InsertMeasureWithAdminRequestParams(p))
		return store.ModerationMeasure(row), err
	default:
		row, err := q.InsertMeasureWithSystemRequest(ctx, store.InsertMeasureWithSystemRequestParams(p))
		return store.ModerationMeasure(row), err
	}
}

func Revise(ctx context.Context, q *store.Queries, p store.AdvanceMeasureRevisionParams) (store.ModerationMeasure, error) {
	row, err := q.AdvanceMeasureRevision(ctx, p)
	return store.ModerationMeasure(row), err
}

type Finding struct {
	Violation           store.InsertViolationParams
	ReportIDs           []uuid.UUID
	ModerationReportIDs []uuid.UUID
	AuthorityOrderIDs   []uuid.UUID
}

func AddFinding(ctx context.Context, q *store.Queries, f Finding) (store.ModerationViolation, error) {
	row, err := q.InsertViolation(ctx, f.Violation)
	if err != nil {
		return row, err
	}
	if len(f.ReportIDs) > 0 {
		if err := q.InsertFindingReports(ctx, store.InsertFindingReportsParams{ViolationID: row.ID, ReportIds: f.ReportIDs}); err != nil {
			return row, err
		}
	}
	if len(f.ModerationReportIDs) > 0 {
		if err := q.InsertFindingModerationReports(ctx, store.InsertFindingModerationReportsParams{ViolationID: row.ID, ReportIds: f.ModerationReportIDs}); err != nil {
			return row, err
		}
	}
	if len(f.AuthorityOrderIDs) > 0 {
		err = q.InsertFindingAuthorityOrders(ctx, store.InsertFindingAuthorityOrdersParams{ViolationID: row.ID, OrderIds: f.AuthorityOrderIDs})
	}
	return row, err
}

func Cite(ctx context.Context, q *store.Queries, measureID uuid.UUID, violationIDs ...uuid.UUID) error {
	for _, id := range violationIDs {
		if err := q.InsertMeasureFinding(ctx, store.InsertMeasureFindingParams{MeasureID: measureID, ViolationID: id}); err != nil {
			return err
		}
	}
	return nil
}

type CaseLink struct {
	CaseID    uuid.UUID
	MeasureID uuid.UUID
	Relation  model.CaseRelation
	AdminID   int64
	At        time.Time
}

func LinkCase(ctx context.Context, q *store.Queries, l CaseLink) error {
	return q.InsertCaseMeasure(ctx, store.InsertCaseMeasureParams{
		CaseID: l.CaseID, MeasureID: l.MeasureID, Relation: string(l.Relation), AdminID: l.AdminID, LinkedAt: l.At,
	})
}

type Request struct {
	Row      store.InsertMeasureRequestParams
	Evidence []store.InsertRequestEvidenceParams
}

func AddRequest(ctx context.Context, q *store.Queries, r Request) (store.ModerationMeasureRequest, error) {
	row, err := q.InsertMeasureRequest(ctx, r.Row)
	if err != nil {
		return row, err
	}
	for i, e := range r.Evidence {
		e.RequestID, e.Position = row.ID, int32(i) //nolint:gosec // 佐證最多 MaxEvidence 張
		if err := q.InsertRequestEvidence(ctx, e); err != nil {
			return row, err
		}
	}
	return row, nil
}
