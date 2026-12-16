package governance

import (
	"context"
	"errors"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
)

func (s *Service) Move(ctx context.Context, in model.MoveReportInput) (model.MoveReportResult, error) {
	if err := model.Positive(in.AdminID); err != nil {
		return model.MoveReportResult{}, err
	}
	if err := validAssessed(in.AssessedCategory); err != nil {
		return model.MoveReportResult{}, err
	}
	if err := validTarget(in.Target); err != nil {
		return model.MoveReportResult{}, err
	}
	var result model.MoveReportResult
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		found, err := q.ReportByID(ctx, in.ReportID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errReportNotFound()
		}
		if err != nil {
			return err
		}
		owner, err := stint.LockAccountOf(ctx, q, found.StoreID)
		if err != nil {
			return err
		}
		locked, err := lockReport(ctx, q, in.ReportID, in.ExpectedVersion)
		if err != nil {
			return err
		}
		category := string(in.AssessedCategory)
		var source *store.SellerCase
		var target *store.SellerCase
		if locked.CaseID != nil {
			ids := []uuid.UUID{*locked.CaseID}
			if open, err := q.OpenCaseOf(ctx, store.OpenCaseOfParams{StoreID: locked.StoreID, Category: category}); err == nil {
				ids = append(ids, open.ID)
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			rows, err := q.LockCases(ctx, ids)
			if err != nil {
				return err
			}
			for i := range rows {
				switch {
				case rows[i].ID == *locked.CaseID:
					source = &rows[i]
				case rows[i].Category == category && rows[i].ClosedAt == nil:
					target = &rows[i]
				}
			}
		}
		facts, err := reportFactsOf(ctx, q, locked, owner.Status == string(model.Closed))
		if err != nil {
			return err
		}
		if err := reportBlocked(facts.Availability().Move); err != nil {
			return err
		}
		if locked.AssessedCategory != nil && *locked.AssessedCategory == category {
			return invalidOn("AssessedCategory", text.MoveSameCategory())
		}
		now := s.now()
		toCase, created, err := joinCase(ctx, q, target, locked.StoreID, category, in.Target, in.AdminID, now)
		if err != nil {
			return err
		}
		updated, err := q.MoveReport(ctx, store.MoveReportParams{
			CaseID: toCase.ID, Category: category, Now: now, ID: locked.ID, ExpectedVersion: locked.Version,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return errReportVersion()
		}
		if err != nil {
			return err
		}
		if err := q.InsertReportCaseMove(ctx, store.InsertReportCaseMoveParams{
			ID: uuid.NewV7(), ReportID: locked.ID, StoreID: locked.StoreID, FromCaseID: source.ID, ToCaseID: toCase.ID, AdminID: in.AdminID, Now: now,
		}); err != nil {
			return err
		}
		_, closeErr := q.CloseEmptyCase(ctx, store.CloseEmptyCaseParams{Now: now, AdminID: in.AdminID, ID: source.ID})
		closed := closeErr == nil
		if closed {
			if err := withdrawOpenInquiry(ctx, q, source.ID, in.AdminID, now); err != nil {
				return err
			}
		}
		switch {
		case errors.Is(closeErr, pgx.ErrNoRows):
			if err := q.BumpCase(ctx, store.BumpCaseParams{ID: source.ID, Now: now}); err != nil {
				return err
			}
		case closeErr != nil:
			return closeErr
		}
		if !created {
			if err := q.BumpCase(ctx, store.BumpCaseParams{ID: toCase.ID, Now: now}); err != nil {
				return err
			}
		}
		view, err := readReport(ctx, q, updated.ID, now)
		if err != nil {
			return err
		}
		result = model.MoveReportResult{Report: view, SourceCaseClosed: closed}
		return nil
	})
	return result, err
}
