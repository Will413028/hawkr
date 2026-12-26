package governance

import (
	"context"
	"errors"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
)

func (s *Service) Move(ctx context.Context, in sanction.MoveReportInput) (sanction.MoveReportResult, error) {
	if err := sanction.Positive(in.AdminID); err != nil {
		return sanction.MoveReportResult{}, err
	}
	if err := validAssessed(in.AssessedCategory); err != nil {
		return sanction.MoveReportResult{}, err
	}
	if err := validTarget(in.Target); err != nil {
		return sanction.MoveReportResult{}, err
	}
	var result sanction.MoveReportResult
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		found, err := q.ReportByID(ctx, in.ReportID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errReportNotFound()
		}
		if err != nil {
			return err
		}
		owner, err := s.d.Stores.LockStoreAccount(ctx, found.StoreID)
		if err != nil {
			return err
		}
		locked, err := lockReport(ctx, q, in.ReportID, in.ExpectedVersion)
		if err != nil {
			return err
		}
		category := string(in.AssessedCategory)
		var source *store.ModerationStoreCase
		var target *store.ModerationStoreCase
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
		facts, err := reportFactsOf(ctx, q, locked, owner.Closed)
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
		result = sanction.MoveReportResult{Report: view, SourceCaseClosed: closed}
		return nil
	})
	return result, err
}
