package governance

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
)

func (s *Service) MarkSupplementsSeen(ctx context.Context, in model.MarkSupplementsSeenInput) (model.AdminReport, error) {
	var result model.AdminReport
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if _, err := lockReport(ctx, q, in.ReportID, in.ExpectedVersion); err != nil {
			return err
		}
		_, err := q.MarkReportSupplementsSeen(ctx, in.ReportID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		result, err = readReport(ctx, q, in.ReportID, s.now())
		return err
	})
	return result, err
}
