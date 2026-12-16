package governance

import (
	"context"
	"errors"
	"slices"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func resultNote(note string) (*string, error) {
	trimmed := model.Text(note)
	if trimmed != nil && utf8.RuneCountInString(*trimmed) > model.NoteBodyMaxRunes {
		return nil, invalidOn("Note", text.ResolveNoteLength())
	}
	return trimmed, nil
}

func (s *Service) Resolve(ctx context.Context, in model.ResolveReportInput) (model.AdminReport, error) {
	if err := model.Positive(in.AdminID); err != nil {
		return model.AdminReport{}, err
	}
	if !slices.Contains(model.OutcomeValues(), in.Outcome) {
		return model.AdminReport{}, invalidOn("Outcome", text.ResolveOutcomeRequired())
	}
	note, err := resultNote(in.Note)
	if err != nil {
		return model.AdminReport{}, err
	}
	var result model.AdminReport
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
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
		if locked.CaseID != nil {
			if _, err := q.LockCase(ctx, *locked.CaseID); err != nil {
				return err
			}
		}
		facts, err := reportFactsOf(ctx, q, locked, owner.Status == string(model.Closed))
		if err != nil {
			return err
		}
		if err := reportBlocked(facts.Availability().Resolve[in.Outcome]); err != nil {
			return err
		}
		now := s.now()
		updated, err := q.ResolveReport(ctx, store.ResolveReportParams{
			Outcome: string(in.Outcome), Now: now, AdminID: in.AdminID, Note: note, ID: locked.ID, ExpectedVersion: locked.Version,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return errReportVersion()
		}
		if err != nil {
			return err
		}
		if locked.CaseID != nil {
			if err := q.BumpCase(ctx, store.BumpCaseParams{ID: *locked.CaseID, Now: now}); err != nil {
				return err
			}
		}
		if err := events.Publish(ctx, s.d.Events, model.ReportResolved{
			EventID: uuid.NewV7(), OccurredAt: now, ReportID: updated.ID, StoreID: updated.StoreID, ReporterBuyerID: updated.ReporterBuyerID,
			Outcome: in.Outcome, CaseID: updated.CaseID,
		}); err != nil {
			return err
		}
		result, err = readReport(ctx, q, updated.ID, now)
		return err
	})
	return result, err
}
