package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Will413028/hawkr/go-pkg/pgxutil"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/repository/postgres/gen"
)

type AuditRepository struct {
	baseRepo
}

func NewAuditRepository(pool *pgxpool.Pool) *AuditRepository {
	return &AuditRepository{baseRepo: baseRepo{pool: pool}}
}

var _ domain.AuditRepository = (*AuditRepository)(nil)

func (r *AuditRepository) AppendStatusHistory(ctx context.Context, in domain.NewStatusHistoryEntry) error {
	return r.q(ctx).InsertInvoiceStatusHistory(ctx, gen.InsertInvoiceStatusHistoryParams{
		SubjectType:    in.SubjectType,
		SubjectID:      in.SubjectID,
		FromStatus:     in.FromStatus,
		ToStatus:       in.ToStatus,
		ReasonCode:     in.ReasonCode,
		ReasonDetail:   in.ReasonDetail,
		ActorType:      in.ActorType,
		ActorAccountID: in.ActorAccountID,
		CorrelationID:  in.CorrelationID,
		Now:            ts(in.Now),
	})
}

func (r *AuditRepository) ListStatusHistory(ctx context.Context, subjectType string, subjectID int64) ([]domain.StatusHistoryEntry, error) {
	rows, err := r.q(ctx).ListInvoiceStatusHistory(ctx, gen.ListInvoiceStatusHistoryParams{
		SubjectType: subjectType,
		SubjectID:   subjectID,
	})
	if err != nil {
		return nil, err
	}
	return toStatusHistoryEntrys(rows), nil
}

func (r *AuditRepository) AppendProviderAuditLog(ctx context.Context, in domain.NewProviderAuditLogEntry) error {
	return r.q(ctx).InsertInvoiceProviderAuditLog(ctx, gen.InsertInvoiceProviderAuditLogParams{
		OperationID:     in.OperationID,
		IssuerID:        in.IssuerID,
		Provider:        in.Provider,
		Endpoint:        in.Endpoint,
		AttemptSeq:      in.AttemptSeq,
		RequestMasked:   in.RequestMasked,
		ResponseMasked:  in.ResponseMasked,
		RawBodyHash:     in.RawBodyHash,
		HttpStatus:      in.HTTPStatus,
		ProviderCode:    in.ProviderCode,
		ProviderMessage: in.ProviderMessage,
		LatencyMs:       in.LatencyMs,
		ErrorKind:       in.ErrorKind,
		CorrelationID:   in.CorrelationID,
		Now:             ts(in.Now),
	})
}

func (r *AuditRepository) ListProviderAuditLogsByOperation(ctx context.Context, operationID int64) ([]domain.ProviderAuditLogEntry, error) {
	rows, err := r.q(ctx).ListInvoiceProviderAuditLogsByOperation(ctx, &operationID)
	if err != nil {
		return nil, err
	}
	return toProviderAuditLogEntrys(rows), nil
}

func (r *AuditRepository) LatestProviderCorrelationID(ctx context.Context, issuerID int64) (string, error) {
	v, err := r.q(ctx).GetLatestProviderAuditCorrelationByIssuer(ctx, issuerID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	if v == nil {
		return "", nil
	}
	return *v, nil
}

func (r *AuditRepository) AppendAdminAuditLog(ctx context.Context, in domain.NewAdminAuditLogEntry) (int64, error) {
	return r.q(ctx).InsertInvoiceAdminAuditLog(ctx, gen.InsertInvoiceAdminAuditLogParams{
		ActorAccountID:         in.ActorAccountID,
		Action:                 in.Action,
		ResourceType:           in.ResourceType,
		ResourceID:             in.ResourceID,
		BeforeState:            in.BeforeState,
		AfterState:             in.AfterState,
		ReasonCode:             in.ReasonCode,
		ReasonDetail:           in.ReasonDetail,
		ApprovalActorAccountID: in.ApprovalActorAccountID,
		TraceID:                in.TraceID,
		RequestID:              in.RequestID,
		CorrelationID:          in.CorrelationID,
		ClientIp:               in.ClientIP,
		UserAgent:              in.UserAgent,
		Now:                    ts(in.Now),
	})
}

func (r *AuditRepository) ListAdminAuditLogsByResource(ctx context.Context, resourceType string, resourceID int64, limit int32) ([]domain.AdminAuditLogEntry, error) {
	rows, err := r.q(ctx).ListInvoiceAdminAuditLogsByResource(ctx, gen.ListInvoiceAdminAuditLogsByResourceParams{
		ResourceType: resourceType,
		ResourceID:   resourceID,
		RowLimit:     limit,
	})
	if err != nil {
		return nil, err
	}
	return toAdminAuditLogEntrys(rows), nil
}

type BusinessDayRepository struct {
	baseRepo
}

func NewBusinessDayRepository(pool *pgxpool.Pool) *BusinessDayRepository {
	return &BusinessDayRepository{baseRepo: baseRepo{pool: pool}}
}

var _ domain.BusinessDayRepository = (*BusinessDayRepository)(nil)

func (r *BusinessDayRepository) DeleteAll(ctx context.Context) (int64, error) {
	return r.q(ctx).DeleteAllBusinessDays(ctx)
}

func (r *BusinessDayRepository) Insert(ctx context.Context, holidayDate, syncedAt time.Time) error {
	return r.q(ctx).InsertBusinessDay(ctx, gen.InsertBusinessDayParams{
		HolidayDate: dateParam(holidayDate),
		SyncedAt:    ts(syncedAt),
	})
}

func (r *BusinessDayRepository) SetCoverage(ctx context.Context, from, to, syncedAt time.Time) error {
	return r.q(ctx).UpsertBusinessDayCoverage(ctx, gen.UpsertBusinessDayCoverageParams{
		CoveredFrom: dateParam(from),
		CoveredTo:   dateParam(to),
		SyncedAt:    ts(syncedAt),
	})
}

func (r *BusinessDayRepository) Snapshot(ctx context.Context, from, to time.Time) ([]time.Time, *domain.BusinessDayCoverage, error) {
	rows, err := r.q(ctx).SnapshotBusinessDayMirror(ctx, gen.SnapshotBusinessDayMirrorParams{
		FromDate: dateParam(from),
		ToDate:   dateParam(to),
	})
	if err != nil {
		return nil, nil, err
	}
	holidays := make([]time.Time, 0, len(rows))
	var cov *domain.BusinessDayCoverage
	for _, row := range rows {
		if d := pgxutil.DateValue(row.HolidayDate); d != nil {
			holidays = append(holidays, *d)
		}
		if cov == nil {
			cf, ct := pgxutil.DateValue(row.CoveredFrom), pgxutil.DateValue(row.CoveredTo)
			if cf != nil && ct != nil && row.SyncedAt != nil {
				cov = &domain.BusinessDayCoverage{From: *cf, To: *ct, SyncedAt: *row.SyncedAt}
			}
		}
	}
	return holidays, cov, nil
}
