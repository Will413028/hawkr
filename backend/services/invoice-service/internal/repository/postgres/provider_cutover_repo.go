package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/repository/postgres/gen"
)

type ProviderCutoverRepository struct {
	baseRepo
}

func NewProviderCutoverRepository(pool *pgxpool.Pool) *ProviderCutoverRepository {
	return &ProviderCutoverRepository{baseRepo: baseRepo{pool: pool}}
}

var _ domain.ProviderCutoverRepository = (*ProviderCutoverRepository)(nil)

func (r *ProviderCutoverRepository) CloseOpen(ctx context.Context, providerAccountID int64, now time.Time) (int64, error) {
	return r.q(ctx).CloseOpenProviderCutover(ctx, gen.CloseOpenProviderCutoverParams{
		ProviderAccountID: providerAccountID,
		Now:               tp(now),
	})
}

func (r *ProviderCutoverRepository) Create(ctx context.Context, in domain.NewProviderCutover) (domain.ProviderCutover, error) {
	row, err := r.q(ctx).InsertProviderCutover(ctx, gen.InsertProviderCutoverParams{
		ProviderAccountID:  in.ProviderAccountID,
		IssuerID:           in.IssuerID,
		AccountVersion:     in.AccountVersion,
		CutoverAt:          ts(in.CutoverAt),
		CreatedByAccountID: in.CreatedByAccountID,
		Reason:             nilIfBlank(in.Reason),
		Now:                ts(in.Now),
	})
	if err != nil {
		return domain.ProviderCutover{}, err
	}
	return toProviderCutover(row), nil
}

func (r *ProviderCutoverRepository) ListForAdmin(ctx context.Context, providerAccountID int64, page domain.Page) ([]domain.ProviderCutover, error) {
	rows, err := r.q(ctx).ListProviderCutoversForAdmin(ctx, gen.ListProviderCutoversForAdminParams{
		ProviderAccountID: providerAccountID,
		RowLimit:          page.Limit,
		RowOffset:         page.Offset,
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.ProviderCutover, 0, len(rows))
	for _, row := range rows {
		out = append(out, toProviderCutover(row))
	}
	return out, nil
}

func (r *ProviderCutoverRepository) CountForAdmin(ctx context.Context, providerAccountID int64) (int64, error) {
	return r.q(ctx).CountProviderCutoversForAdmin(ctx, providerAccountID)
}

func toProviderCutover(row gen.InvoiceProviderCutover) domain.ProviderCutover {
	return domain.ProviderCutover{
		ID:                 row.ID,
		ProviderAccountID:  row.ProviderAccountID,
		IssuerID:           row.IssuerID,
		AccountVersion:     row.AccountVersion,
		CutoverAt:          row.CutoverAt.Time,
		DeactivatedAt:      row.DeactivatedAt,
		Mode:               row.Mode,
		CreatedByAccountID: row.CreatedByAccountID,
		Reason:             row.Reason,
		CreatedAt:          row.CreatedAt.Time,
	}
}
