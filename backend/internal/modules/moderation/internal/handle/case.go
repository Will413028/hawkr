package handle

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/view"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
)

func requireActor(actor adminaudit.Actor) error {
	switch {
	case actor.AdminID.IsZero():
		return errors.New("moderation：Actor.AdminID 不是正數，handler 沒有帶管理員")
	case actor.Action == "":
		return errors.New("moderation：Actor.Action 空白，handler 沒有帶 procedure 名稱")
	}
	return nil
}

func lockOpenCase(ctx context.Context, q *store.Queries, id ids.CaseID, version int64) (store.ModerationCase, error) {
	row, err := q.LockCaseByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, apperr.ForUser(apperr.KindNotFound, text.CaseNotFound())
	}
	if err != nil {
		return row, fmt.Errorf("moderation：鎖案件 %s：%w", id, err)
	}
	if row.Version != version || row.ClosedAt != nil {
		return row, errCaseModified()
	}
	return row, nil
}

func (s *Service) MarkReport(ctx context.Context, in model.MarkReportInput) (model.CaseDetail, error) {
	if err := requireActor(in.Actor); err != nil {
		return model.CaseDetail{}, err
	}
	if in.Mark != nil && !slices.Contains(model.ReportMarks(), *in.Mark) {
		return model.CaseDetail{}, apperr.ForUser(apperr.KindInvalidInput, text.CaseReportMarkInvalid()).On("Mark")
	}
	var target model.ReportMark
	if in.Mark != nil {
		target = *in.Mark
	}
	var out model.CaseDetail
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		caseID, err := q.CaseOfReport(ctx, in.ReportID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, text.CaseReportNotFound()).On("ReportID")
		}
		if err != nil {
			return fmt.Errorf("moderation：讀取檢舉 %s：%w", in.ReportID, err)
		}
		if _, err := lockOpenCase(ctx, q, caseID, in.Version); err != nil {
			return err
		}
		current, err := q.LockReportMark(ctx, in.ReportID)
		if err != nil {
			return fmt.Errorf("moderation：鎖檢舉 %s：%w", in.ReportID, err)
		}
		var mark model.ReportMark
		if current.Mark != nil {
			mark = model.ReportMark(*current.Mark)
		}
		if mark != target {
			p, now := store.SetReportMarkParams{ID: in.ReportID}, s.d.Now().UTC()
			if target != "" {
				value := string(target)
				p.Mark, p.MarkedAt, p.AdminID = &value, &now, &in.Actor.AdminID
			}
			if err := q.SetReportMark(ctx, p); err != nil {
				return fmt.Errorf("moderation：標記檢舉 %s：%w", in.ReportID, err)
			}
			if err := q.BumpCaseVersion(ctx, caseID); err != nil {
				return fmt.Errorf("moderation：前進案件版本：%w", err)
			}
			if err := s.d.Audit.Record(ctx, adminaudit.Entry{
				Actor: in.Actor, TargetType: "moderation_case", TargetID: caseID.String(),
				Detail: map[string]any{"report_id": in.ReportID.String(), "mark": string(target), "version": in.Version},
			}); err != nil {
				return err
			}
			if target == model.MarkInsufficient {
				if err := s.publishInsufficient(ctx, in.ReportID, current, now); err != nil {
					return err
				}
			}
		}
		out, err = s.detail(ctx, q, caseID)
		return err
	})
	return out, err
}

func (s *Service) publishInsufficient(ctx context.Context, reportID ids.ReportID, report store.LockReportMarkRow, now time.Time) error {
	e := model.ReportMarkedInsufficient{EventID: s.d.NewID(), OccurredAt: now, ReportID: reportID, SubmissionSeq: int32(report.LatestSeq)}
	if report.ReporterBuyerID != nil {
		e.ReporterBuyerID = *report.ReporterBuyerID
	}
	if report.ReporterStoreID != nil {
		e.ReporterStoreID = *report.ReporterStoreID
	}
	return events.Publish(ctx, s.d.Events, e)
}

func (s *Service) detail(ctx context.Context, q *store.Queries, caseID ids.CaseID) (model.CaseDetail, error) {
	out, err := view.Detail(ctx, q, caseID)
	if err != nil {
		return model.CaseDetail{}, err
	}
	out.Findings, out.Measures, err = view.Records(ctx, q, caseID, s.d.Now().UTC())
	return out, err
}

func (s *Service) ChangeSeverity(ctx context.Context, in model.ChangeSeverityInput) (model.Case, error) {
	if err := requireActor(in.Actor); err != nil {
		return model.Case{}, err
	}
	if _, ok := in.Severity.ResponseLimit(); !ok {
		return model.Case{}, apperr.ForUser(apperr.KindInvalidInput, text.DecideSeverityInvalid()).On("Severity")
	}
	note, err := sanction.NoteBody(in.Note, "Note")
	if err != nil {
		return model.Case{}, apperr.ForUser(apperr.KindInvalidInput, text.SeverityNoteLength()).On("Note")
	}
	var out model.Case
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		row, err := lockOpenCase(ctx, q, in.CaseID, in.Version)
		if err != nil {
			return err
		}
		from, to := row.Severity, string(in.Severity)
		if from == to {
			return apperr.ForUser(apperr.KindInvalidInput, text.SeverityUnchanged()).On("Severity")
		}
		now := s.d.Now().UTC()
		clock, err := view.Clock(row).SeverityChanged(in.Severity, now)
		if err != nil {
			return err
		}
		if _, err := q.SetCaseClock(ctx, view.ClockParams(row.ID, clock)); err != nil {
			return fmt.Errorf("moderation：改案件 %s 的嚴重度：%w", in.CaseID, err)
		}
		if _, err := q.InsertGovernanceNote(ctx, store.InsertGovernanceNoteParams{
			NoteID: s.d.NewID(), CaseID: &in.CaseID, AdminID: in.Actor.AdminID, Body: note, SeverityFrom: &from, SeverityTo: &to, Now: now,
		}); err != nil {
			return fmt.Errorf("moderation：寫改嚴重度的註記：%w", err)
		}
		if err := s.d.Audit.Record(ctx, adminaudit.Entry{
			Actor: in.Actor, TargetType: "moderation_case", TargetID: in.CaseID.String(),
			Detail: map[string]any{"from": from, "to": to, "version": in.Version},
		}); err != nil {
			return err
		}
		out, err = view.Summary(ctx, q, in.CaseID)
		return err
	})
	return out, err
}

func (s *Service) CreateCaseNote(ctx context.Context, in sanction.CreateCaseNoteInput) (sanction.GovernanceNote, error) {
	actor := adminaudit.Actor{AdminID: in.AdminID, Action: in.Action}
	if err := requireActor(actor); err != nil {
		return sanction.GovernanceNote{}, err
	}
	body, err := sanction.NoteBody(in.Body, "Body")
	if err != nil {
		return sanction.GovernanceNote{}, err
	}
	var out sanction.GovernanceNote
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		row, err := store.New(s.d.DB.Conn(ctx)).InsertGovernanceNote(ctx, store.InsertGovernanceNoteParams{
			NoteID: s.d.NewID(), CaseID: &in.CaseID, AdminID: in.AdminID, Body: body, Now: s.d.Now().UTC(),
		})
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23503" && pg.ConstraintName == "governance_notes_case_id_fkey" {
			return apperr.ForUser(apperr.KindNotFound, text.CaseNotFound()).On("CaseID")
		}
		if err != nil {
			return fmt.Errorf("moderation：寫案件 %s 的註記：%w", in.CaseID, err)
		}
		out = view.Note(row)
		return s.d.Audit.Record(ctx, adminaudit.Entry{
			Actor: actor, TargetType: "moderation_case", TargetID: in.CaseID.String(), Detail: map[string]any{"note_id": row.NoteID.String()},
		})
	})
	return out, err
}

func (s *Service) CaseNotes(ctx context.Context, in sanction.CaseNoteListInput) (sanction.NotePage, error) {
	size, err := pagination.PageSize(in.PageSize, sanction.ListDefaultPageSize, sanction.ListMaxPageSize)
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
		if _, err := q.GetCase(ctx, in.CaseID); errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, text.CaseNotFound())
		} else if err != nil {
			return err
		}
		rows, err := q.CaseNotes(ctx, params)
		if err != nil {
			return err
		}
		rows, more := model.TrimPage(rows, size)
		page = sanction.NotePage{Items: make([]sanction.GovernanceNote, len(rows))}
		for i, row := range rows {
			page.Items[i] = view.Note(row)
		}
		if more {
			last := page.Items[len(page.Items)-1]
			page.Next = &sanction.NoteCursor{CreatedAt: last.CreatedAt, ID: last.ID}
		}
		return nil
	})
	return page, err
}
