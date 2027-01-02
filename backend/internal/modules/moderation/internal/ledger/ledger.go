package ledger

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func AddMeasure(ctx context.Context, q *store.Queries, p store.InsertMeasureParams) (store.ModerationMeasure, error) {
	switch {
	case p.RequestID == nil:
		row, err := q.InsertMeasure(ctx, p)
		return measureOf(row), err
	case p.AdminID != nil:
		row, err := q.InsertMeasureWithAdminRequest(ctx, store.InsertMeasureWithAdminRequestParams(p))
		return measureOf(store.InsertMeasureRow(row)), err
	default:
		row, err := q.InsertMeasureWithSystemRequest(ctx, store.InsertMeasureWithSystemRequestParams(p))
		return measureOf(store.InsertMeasureRow(row)), err
	}
}

func Revise(ctx context.Context, q *store.Queries, p store.AdvanceMeasureRevisionParams) (store.ModerationMeasure, error) {
	row, err := q.AdvanceMeasureRevision(ctx, p)
	return measureOf(store.InsertMeasureRow(row)), err
}

type Finding struct {
	Violation         store.InsertViolationParams
	AuthorityOrderIDs []ids.AuthorityOrderID
}

func AddFinding(ctx context.Context, q *store.Queries, f Finding) (store.ModerationViolation, error) {
	row, err := q.InsertViolation(ctx, f.Violation)
	if err != nil {
		return row, err
	}
	if len(f.AuthorityOrderIDs) > 0 {
		err = q.InsertFindingAuthorityOrders(ctx, store.InsertFindingAuthorityOrdersParams{ViolationID: row.ID, OrderIds: ids.UUIDs(f.AuthorityOrderIDs)})
	}
	return row, err
}

func Cite(ctx context.Context, q *store.Queries, measureID ids.MeasureID, violationIDs ...uuid.UUID) error {
	for _, id := range violationIDs {
		if err := q.InsertMeasureFinding(ctx, store.InsertMeasureFindingParams{MeasureID: measureID, ViolationID: id}); err != nil {
			return err
		}
	}
	return nil
}

type CaseLink struct {
	CaseID    ids.CaseID
	MeasureID ids.MeasureID
	Relation  model.CaseRelation
	AdminID   ids.AdminID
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

func measureOf(row store.InsertMeasureRow) store.ModerationMeasure {
	return store.ModerationMeasure{
		ID:                          ids.From[ids.MeasureID](row.ID),
		AccountID:                   ids.From[ids.AccountID](row.AccountID),
		StoreID:                     ids.FromPtr[ids.StoreID](row.StoreID),
		BuyerID:                     ids.FromPtr[ids.BuyerID](row.BuyerID),
		Kind:                        row.Kind,
		Basis:                       row.Basis,
		RiskGround:                  row.RiskGround,
		LeadFindingID:               row.LeadFindingID,
		ReviewBy:                    row.ReviewBy,
		Statement:                   row.Statement,
		StartsAt:                    row.StartsAt,
		EndsAt:                      row.EndsAt,
		TerminationGround:           row.TerminationGround,
		DerivedFromMeasureID:        ids.FromPtr[ids.MeasureID](row.DerivedFromMeasureID),
		Derivation:                  row.Derivation,
		Status:                      row.Status,
		Version:                     row.Version,
		CurrentRevision:             row.CurrentRevision,
		RequestID:                   row.RequestID,
		RequestHash:                 row.RequestHash,
		CreatedByAdminID:            ids.FromPtr[ids.AdminID](row.CreatedByAdminID),
		SystemCause:                 row.SystemCause,
		AutomatedDetection:          row.AutomatedDetection,
		AutomatedDecision:           row.AutomatedDecision,
		CreatedAt:                   row.CreatedAt,
		UpdatedAt:                   row.UpdatedAt,
		RevokedReason:               row.RevokedReason,
		RevokedByAdminID:            ids.FromPtr[ids.AdminID](row.RevokedByAdminID),
		RevokedBySystemCause:        row.RevokedBySystemCause,
		RevokedAt:                   row.RevokedAt,
		RevokedCascadeFromMeasureID: ids.FromPtr[ids.MeasureID](row.RevokedCascadeFromMeasureID),
		SourceAuthorityOrderID:      ids.FromPtr[ids.AuthorityOrderID](row.SourceAuthorityOrderID),
		CancelUnshippedOrders:       row.CancelUnshippedOrders,
		EndNotifiedAt:               row.EndNotifiedAt,
	}
}
