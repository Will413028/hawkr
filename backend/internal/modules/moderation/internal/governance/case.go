package governance

import (
	"context"
	"errors"
	"slices"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func lockCase(ctx context.Context, q *store.Queries, caseID uuid.UUID, expected int64) (store.ModerationStoreCase, error) {
	row, err := q.LockCase(ctx, caseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, errCaseNotFound()
	}
	if err != nil {
		return row, err
	}
	if expected != 0 && row.Version != expected {
		return row, errCaseVersion()
	}
	return row, nil
}

func caseFactsOf(ctx context.Context, q *store.Queries, caseID uuid.UUID) (sanction.CaseFacts, error) {
	facts, err := caseFactsByIDs(ctx, q, []uuid.UUID{caseID})
	if err != nil {
		return sanction.CaseFacts{}, err
	}
	f, ok := facts[caseID]
	if !ok {
		return sanction.CaseFacts{}, errCaseNotFound()
	}
	return f, nil
}

func (s *Service) Decide(ctx context.Context, in sanction.DecideCaseInput) (sanction.AdminCase, error) {
	if err := sanction.Positive(in.AdminID); err != nil {
		return sanction.AdminCase{}, err
	}
	if !slices.Contains(sanction.DecisionValues(), in.Decision) {
		return sanction.AdminCase{}, invalidOn("Decision", text.DecideDecisionRequired())
	}
	note, err := resultNote(in.Note)
	if err != nil {
		return sanction.AdminCase{}, err
	}
	var result sanction.AdminCase
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		found, err := q.CaseByID(ctx, in.CaseID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errCaseNotFound()
		}
		if err != nil {
			return err
		}
		if _, err := s.d.Stores.LockStoreAccount(ctx, found.StoreID); err != nil {
			return err
		}
		members, err := q.CaseReportIDs(ctx, &in.CaseID)
		if err != nil {
			return err
		}
		if _, err := q.LockReports(ctx, members); err != nil {
			return err
		}
		locked, err := lockCase(ctx, q, in.CaseID, in.ExpectedVersion)
		if err != nil {
			return err
		}
		facts, err := caseFactsOf(ctx, q, locked.ID)
		if err != nil {
			return err
		}
		if err := caseBlocked(facts.Availability().Decide[in.Decision], sanction.CaseActionDecide); err != nil {
			return err
		}
		now := s.now()
		if _, err := q.DecideCase(ctx, store.DecideCaseParams{
			Now: now, AdminID: in.AdminID, Decision: string(in.Decision), Note: note, ID: locked.ID, ExpectedVersion: locked.Version,
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errCaseVersion()
			}
			return err
		}
		if err := withdrawOpenInquiry(ctx, q, locked.ID, in.AdminID, now); err != nil {
			return err
		}
		outcome := in.Decision.DefaultOutcome()
		resolved, err := q.ResolveCaseReports(ctx, store.ResolveCaseReportsParams{
			Outcome: string(outcome), Now: now, AdminID: in.AdminID, Note: note, CaseID: &locked.ID,
		})
		if err != nil {
			return err
		}
		caseID := locked.ID
		for _, r := range resolved {
			if err := events.Publish(ctx, s.d.Events, sanction.ReportResolved{
				EventID: uuid.NewV7(), OccurredAt: now, ReportID: r.ID, StoreID: r.StoreID, ReporterBuyerID: r.ReporterBuyerID, Outcome: outcome, CaseID: &caseID,
			}); err != nil {
				return err
			}
		}
		result, err = readCase(ctx, q, locked.ID, s.now())
		return err
	})
	return result, err
}

func (s *Service) ChangeSeverity(ctx context.Context, in sanction.ChangeCaseSeverityInput) (sanction.AdminCase, error) {
	if err := sanction.Positive(in.AdminID); err != nil {
		return sanction.AdminCase{}, err
	}
	if err := validSeverity(in.Severity); err != nil {
		return sanction.AdminCase{}, err
	}
	note, err := sanction.NoteBody(in.Note, "Note")
	if err != nil {
		return sanction.AdminCase{}, invalidOn("Note", text.SeverityNoteLength())
	}
	var result sanction.AdminCase
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		found, err := q.CaseByID(ctx, in.CaseID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errCaseNotFound()
		}
		if err != nil {
			return err
		}
		if _, err := s.d.Stores.LockStoreAccount(ctx, found.StoreID); err != nil {
			return err
		}
		locked, err := lockCase(ctx, q, in.CaseID, in.ExpectedVersion)
		if err != nil {
			return err
		}
		facts, err := caseFactsOf(ctx, q, locked.ID)
		if err != nil {
			return err
		}
		if err := caseBlocked(facts.Availability().ChangeSeverity, sanction.CaseActionChangeSeverity); err != nil {
			return err
		}
		if sanction.Severity(locked.Severity) == in.Severity {
			return invalidOn("Severity", text.SeverityUnchanged())
		}
		now := s.now()
		if _, err := q.ChangeCaseSeverity(ctx, store.ChangeCaseSeverityParams{
			Severity: string(in.Severity), Now: now, ID: locked.ID, ExpectedVersion: locked.Version,
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errCaseVersion()
			}
			return err
		}
		from, to := locked.Severity, string(in.Severity)
		if _, err := q.InsertGovernanceNote(ctx, store.InsertGovernanceNoteParams{
			NoteID: uuid.NewV7(), CaseID: &locked.ID, AdminID: in.AdminID, Body: note, SeverityFrom: &from, SeverityTo: &to, Now: now,
		}); err != nil {
			return err
		}
		result, err = readCase(ctx, q, locked.ID, s.now())
		return err
	})
	return result, err
}

func (s *Service) Case(ctx context.Context, caseID uuid.UUID) (sanction.AdminCase, error) {
	var out sanction.AdminCase
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		var err error
		out, err = readCase(ctx, store.New(s.d.DB.Conn(ctx)), caseID, s.now())
		return err
	})
	return out, err
}

func (s *Service) AdminCases(ctx context.Context, in sanction.CaseListInput) (sanction.AdminCasePage, error) {
	size, err := pageSize(in.PageSize)
	if err != nil {
		return sanction.AdminCasePage{}, err
	}
	if in.State != nil {
		if err := sanction.OneOf(*in.State, sanction.CaseStateValues(), "State", apperr.ForUser(apperr.KindInvalidInput, text.ListStateInvalid())); err != nil {
			return sanction.AdminCasePage{}, err
		}
	}
	if in.Category != nil {
		if err := sanction.OneOf(*in.Category, policy.StoreAssessable(), "Category", apperr.ForUser(apperr.KindInvalidInput, text.ListCategoryInvalid())); err != nil {
			return sanction.AdminCasePage{}, err
		}
	}
	if in.StoreID < 0 {
		return sanction.AdminCasePage{}, sanction.Positive(in.StoreID)
	}
	if in.AwaitingSeller && in.State != nil && *in.State == sanction.CaseStateClosed {
		return sanction.AdminCasePage{}, invalidOn("AwaitingSeller", text.CaseAwaitingSellerWithClosed())
	}
	params := store.AdminCasesParams{PageSize: size + 1, AwaitingSeller: in.AwaitingSeller}
	if in.State != nil {
		params.State = (*string)(in.State)
	}
	if in.Category != nil {
		params.Category = (*string)(in.Category)
	}
	if in.StoreID > 0 {
		params.StoreID = &in.StoreID
	}
	if in.After != nil {
		params.AfterOpenedAt, params.AfterID = &in.After.OpenedAt, &in.After.ID
	}
	var page sanction.AdminCasePage
	err = s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		found, err := q.AdminCases(ctx, params)
		if err != nil {
			return err
		}
		more := len(found) > int(size)
		if more {
			found = found[:size]
		}
		rows := make([]caseRow, len(found))
		for i, r := range found {
			rows[i] = caseRow{row: r.ModerationStoreCase, storeName: r.StoreName, storeClosed: r.StoreClosed, storePurged: r.StorePurged}
		}
		facts, err := caseFacts(ctx, q, rows)
		if err != nil {
			return err
		}
		now := s.now()
		if err := loadCaseDeadlines(ctx, q, now, facts); err != nil {
			return err
		}
		page.Items = adminCases(rows, facts, now)
		if more {
			last := page.Items[size-1]
			page.Next = &sanction.CaseCursor{OpenedAt: last.OpenedAt, ID: last.ID}
		}
		return nil
	})
	return page, err
}

func (s *Service) CreateCaseNote(ctx context.Context, in sanction.CreateCaseNoteInput) (sanction.GovernanceNote, error) {
	if err := sanction.Positive(in.AdminID); err != nil {
		return sanction.GovernanceNote{}, err
	}
	body, err := sanction.NoteBody(in.Body, "Body")
	if err != nil {
		return sanction.GovernanceNote{}, err
	}
	row, err := store.New(s.d.DB.Conn(ctx)).InsertGovernanceNote(ctx, store.InsertGovernanceNoteParams{
		NoteID: uuid.NewV7(), CaseID: &in.CaseID, AdminID: in.AdminID, Body: body, Now: s.now(),
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23503" && pg.ConstraintName == "governance_notes_case_id_fkey" {
		return sanction.GovernanceNote{}, errCaseNotFound()
	}
	if err != nil {
		return sanction.GovernanceNote{}, err
	}
	return toNote(row), nil
}

func (s *Service) CaseNotes(ctx context.Context, in sanction.CaseNoteListInput) (sanction.NotePage, error) {
	size, err := pageSize(in.PageSize)
	if err != nil {
		return sanction.NotePage{}, err
	}
	params := store.CaseNotesParams{CaseID: &in.CaseID, PageSize: size + 1}
	if in.After != nil {
		params.AfterCreatedAt, params.AfterID = &in.After.CreatedAt, &in.After.ID
	}
	var page sanction.NotePage
	err = s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if _, err := q.CaseByID(ctx, in.CaseID); errors.Is(err, pgx.ErrNoRows) {
			return errCaseNotFound()
		} else if err != nil {
			return err
		}
		rows, err := q.CaseNotes(ctx, params)
		if err != nil {
			return err
		}
		page.Items = make([]sanction.GovernanceNote, len(rows))
		for i, n := range rows {
			page.Items[i] = toNote(n)
		}
		return nil
	})
	if err != nil {
		return sanction.NotePage{}, err
	}
	if len(page.Items) > int(size) {
		page.Items = page.Items[:size]
		last := page.Items[size-1]
		page.Next = &sanction.NoteCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	return page, nil
}

func toNote(row store.ModerationGovernanceNote) sanction.GovernanceNote {
	n := sanction.GovernanceNote{ID: row.NoteID, AdminID: row.AdminID, Body: row.Body, CreatedAt: row.CreatedAt}
	if row.SeverityFrom != nil && row.SeverityTo != nil {
		n.SeverityChange = &sanction.SeverityChange{From: sanction.Severity(*row.SeverityFrom), To: sanction.Severity(*row.SeverityTo)}
	}
	return n
}
