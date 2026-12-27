package governance

import (
	"context"
	"errors"
	"slices"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func resultNote(note string) (*string, error) {
	trimmed := sanction.Text(note)
	if trimmed != nil && utf8.RuneCountInString(*trimmed) > sanction.NoteBodyMaxRunes {
		return nil, invalidOn("Note", text.ResolveNoteLength())
	}
	return trimmed, nil
}

func (s *Service) Resolve(ctx context.Context, in sanction.ResolveReportInput) (sanction.AdminReport, error) {
	if err := sanction.Positive(in.AdminID); err != nil {
		return sanction.AdminReport{}, err
	}
	if !slices.Contains(sanction.OutcomeValues(), in.Outcome) {
		return sanction.AdminReport{}, invalidOn("Outcome", text.ResolveOutcomeRequired())
	}
	note, err := resultNote(in.Note)
	if err != nil {
		return sanction.AdminReport{}, err
	}
	var result sanction.AdminReport
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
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
		current, err := q.ReportByID(ctx, in.ReportID)
		if err != nil {
			return err
		}
		if current.CaseID != nil {
			if _, err := q.LockCase(ctx, *current.CaseID); err != nil {
				return err
			}
		}
		locked, err := lockReportInCase(ctx, q, in.ReportID, in.ExpectedVersion, current.CaseID)
		if err != nil {
			return err
		}
		facts, err := reportFactsOf(ctx, q, locked, owner.Closed)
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
		if err := events.Publish(ctx, s.d.Events, sanction.ReportResolved{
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
