package view

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func Case(r store.ModerationCase) model.Case {
	t := model.Target{Kind: model.TargetKind(r.TargetKind)}
	if r.ContentID != nil {
		t.ContentID = *r.ContentID
	}
	if t.Kind == model.TargetBuyer && r.SubjectBuyerID != nil {
		t.BuyerID = *r.SubjectBuyerID
	}
	if t.Kind == model.TargetStore && r.SubjectStoreID != nil {
		t.StoreID = *r.SubjectStoreID
	}
	c := model.Case{
		ID: r.ID, Target: t, Version: r.Version, OpenedAt: r.OpenedAt, DecidedByAdmin: r.DecidedByAdminID, ClosedAt: r.ClosedAt,
		Severity: policy.Severity(r.Severity), SeveritySetAt: r.SeveritySetAt, DueAt: r.DueAt, PausedAt: r.PausedAt,
	}
	c.SubjectStoreID, c.SubjectBuyerID = deref(r.SubjectStoreID), deref(r.SubjectBuyerID)
	if r.Decision != nil {
		d := model.Decision(*r.Decision)
		c.Decision = &d
	}
	if r.DecisionNote != nil {
		c.DecisionNote = *r.DecisionNote
	}
	return c
}

func Report(r store.ModerationReport, submissions []store.ModerationReportSubmission, decision *string) model.Report {
	out := model.Report{
		ID: r.ID, CaseID: r.CaseID, ReporterBuyerID: deref(r.ReporterBuyerID), ReporterStoreID: deref(r.ReporterStoreID),
		CreatedAt: r.CreatedAt, Submissions: make([]model.Submission, len(submissions)),
		MarkedAt: r.MarkedAt, MarkedByAdmin: deref(r.MarkedByAdminID),
	}
	if r.Mark != nil {
		out.Mark = model.ReportMark(*r.Mark)
	}
	out.Outcome = model.OutcomeFor(out.Mark, decision)
	for i, sub := range submissions {
		out.Submissions[i] = Submission(sub)
	}
	if len(out.Submissions) > 0 {
		first := out.Submissions[0]
		out.Category, out.Description = first.Category, first.Description
		out.EvidenceOwnerKind, out.EvidenceSnapshotID = first.EvidenceOwnerKind, first.EvidenceSnapshotID
	}
	return out
}

func Submission(r store.ModerationReportSubmission) model.Submission {
	out := model.Submission{Seq: int32(r.Seq), Category: policy.Category(r.Category), CreatedAt: r.CreatedAt}
	if r.Description != nil {
		out.Description = *r.Description
	}
	if r.OrderNo != nil {
		out.OrderNo = *r.OrderNo
	}
	if r.EvidenceOwnerKind != nil && r.EvidenceSnapshotID != nil {
		out.EvidenceOwnerKind, out.EvidenceSnapshotID = *r.EvidenceOwnerKind, *r.EvidenceSnapshotID
	}
	return out
}

func Clock(r store.ModerationCase) model.Clock {
	return model.Clock{Severity: policy.Severity(r.Severity), SeveritySetAt: r.SeveritySetAt, DueAt: r.DueAt, PausedAt: r.PausedAt}
}

func ClockParams(id uuid.UUID, c model.Clock) store.SetCaseClockParams {
	return store.SetCaseClockParams{ID: id, Severity: string(c.Severity), SeveritySetAt: c.SeveritySetAt, DueAt: c.DueAt, PausedAt: c.PausedAt}
}

func Note(r store.ModerationGovernanceNote) sanction.GovernanceNote {
	n := sanction.GovernanceNote{ID: r.NoteID, AdminID: r.AdminID, Body: r.Body, CreatedAt: r.CreatedAt}
	if r.SeverityFrom != nil && r.SeverityTo != nil {
		n.SeverityChange = &sanction.SeverityChange{From: sanction.Severity(*r.SeverityFrom), To: sanction.Severity(*r.SeverityTo)}
	}
	return n
}

func Summary(ctx context.Context, q *store.Queries, id uuid.UUID) (model.Case, error) {
	row, err := q.GetCase(ctx, id)
	if err != nil {
		return model.Case{}, err
	}
	cases := []model.Case{Case(row)}
	if err := Annotate(ctx, q, cases); err != nil {
		return model.Case{}, err
	}
	return cases[0], nil
}

func Annotate(ctx context.Context, q *store.Queries, cases []model.Case) error {
	if len(cases) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(cases))
	for i, c := range cases {
		ids[i] = c.ID
	}
	counts, err := q.ReportCountsOfCases(ctx, ids)
	if err != nil {
		return fmt.Errorf("moderation：讀取案件的檢舉數：%w", err)
	}
	byCase := make(map[uuid.UUID]int64, len(counts))
	for _, c := range counts {
		byCase[c.CaseID] = c.Reports
	}
	flags, err := q.CaseFlags(ctx, ids)
	if err != nil {
		return fmt.Errorf("moderation：讀取案件的詢問與店家狀態：%w", err)
	}
	flagged := make(map[uuid.UUID]store.CaseFlagsRow, len(flags))
	for _, f := range flags {
		flagged[f.ID] = f
	}
	summaries, err := q.SubmissionSummariesOfCases(ctx, ids)
	if err != nil {
		return fmt.Errorf("moderation：讀取案件的類別與補充數：%w", err)
	}
	summarised := make(map[uuid.UUID]store.SubmissionSummariesOfCasesRow, len(summaries))
	for _, s := range summaries {
		summarised[s.CaseID] = s
	}
	latest, err := q.LatestEvidenceReportsOfCases(ctx, ids)
	if err != nil {
		return fmt.Errorf("moderation：讀取案件的快照：%w", err)
	}
	evidence := make(map[uuid.UUID]store.LatestEvidenceReportsOfCasesRow, len(latest))
	for _, row := range latest {
		evidence[row.CaseID] = row
	}
	for i := range cases {
		c := &cases[i]
		c.ReportCount = byCase[c.ID]
		c.SupplementCount = summarised[c.ID].Supplements
		c.Categories = categoriesOf(summarised[c.ID].Categories)
		c.AwaitingSeller, c.StorePurged = flagged[c.ID].AwaitingSeller, flagged[c.ID].StorePurged
		if row, ok := evidence[c.ID]; ok {
			c.EvidenceOwnerKind, c.EvidenceSnapshotID = Evidence(row)
		}
	}
	return nil
}

func categoriesOf(raw []string) []policy.Category {
	out := make([]policy.Category, len(raw))
	for i, c := range raw {
		out[i] = policy.Category(c)
	}
	return out
}

func Detail(ctx context.Context, q *store.Queries, id uuid.UUID) (model.CaseDetail, error) {
	summary, err := Summary(ctx, q, id)
	if err != nil {
		return model.CaseDetail{}, err
	}
	return model.CaseDetail{Case: summary}, nil
}

func reportsWithSubmissions(ctx context.Context, q *store.Queries, rows []store.ModerationReport, decision *string) ([]model.Report, error) {
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	submissions, err := q.SubmissionsOfReports(ctx, ids)
	if err != nil {
		return nil, err
	}
	files, err := q.EvidenceOfReports(ctx, ids)
	if err != nil {
		return nil, err
	}
	byReport := make(map[uuid.UUID][]store.ModerationReportSubmission, len(rows))
	for _, sub := range submissions {
		byReport[sub.ReportID] = append(byReport[sub.ReportID], sub)
	}
	out := make([]model.Report, 0, len(rows))
	for _, r := range rows {
		report := Report(r, byReport[r.ID], decision)
		for i := range report.Submissions {
			sub := &report.Submissions[i]
			for _, f := range files {
				if f.ReportID == r.ID && int32(f.SubmissionSeq) == sub.Seq {
					sub.Files = append(sub.Files, model.SubmissionFile{Position: int32(f.Position), Cleared: f.ClearedAt != nil})
				}
			}
		}
		out = append(out, report)
	}
	return out, nil
}

func snapshotsOfCase(ctx context.Context, q *store.Queries, caseID uuid.UUID) ([]model.CaseSnapshot, error) {
	rows, err := q.LatestSubmissionsOfCaseSnapshots(ctx, caseID)
	if err != nil {
		return nil, fmt.Errorf("moderation：讀取案件的快照清單：%w", err)
	}
	out := make([]model.CaseSnapshot, 0, len(rows))
	for _, row := range rows {
		owner, id := Evidence(store.LatestEvidenceReportsOfCasesRow{EvidenceOwnerKind: row.EvidenceOwnerKind, EvidenceSnapshotID: row.EvidenceSnapshotID})
		out = append(out, model.CaseSnapshot{
			OwnerKind: owner, SnapshotID: id, ReportID: row.ReportID, Seq: int32(row.Seq), CreatedAt: row.CreatedAt,
			ReporterBuyerID: deref(row.ReporterBuyerID), ReporterStoreID: deref(row.ReporterStoreID),
		})
	}
	slices.SortStableFunc(out, func(a, b model.CaseSnapshot) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out, nil
}

func Evidence(r store.LatestEvidenceReportsOfCasesRow) (string, uuid.UUID) {
	if r.EvidenceOwnerKind == nil || r.EvidenceSnapshotID == nil {
		return "", uuid.Nil()
	}
	return *r.EvidenceOwnerKind, *r.EvidenceSnapshotID
}

func Records(ctx context.Context, q *store.Queries, caseID uuid.UUID, now time.Time) ([]model.CaseFinding, []model.CaseMeasure, error) {
	violations, err := q.CaseFindings(ctx, caseID)
	if err != nil {
		return nil, nil, fmt.Errorf("moderation：讀取案件 %s 的認定：%w", caseID, err)
	}
	findings := make([]model.CaseFinding, len(violations))
	for i, v := range violations {
		findings[i] = model.CaseFinding{
			ID: v.ID, Category: policy.Category(v.Category), Severity: v.Severity, Enforced: v.Status == string(sanction.ViolationStatusEnforced),
			CreatedAt: v.CreatedAt, MeasureID: v.OriginMeasureID, Hidden: v.HideID != nil,
		}
		if v.RevokeNote != nil {
			findings[i].RevokeNote = *v.RevokeNote
		}
	}
	if err := hideAppeals(ctx, q, caseID, now, findings); err != nil {
		return nil, nil, err
	}
	rows, err := q.CaseMeasuresOf(ctx, caseID)
	if err != nil {
		return nil, nil, fmt.Errorf("moderation：讀取案件 %s 的處分：%w", caseID, err)
	}
	measures := make([]model.CaseMeasure, len(rows))
	for i, m := range rows {
		measures[i] = model.CaseMeasure{
			MeasureID: m.ID, Relation: model.CaseRelation(m.Relation), Kind: m.Kind, EndsAt: m.EndsAt,
			State: string(measureState(m.Status, m.Kind, m.StartsAt, m.EndsAt, now)), StoreID: deref(m.StoreID), BuyerID: deref(m.BuyerID),
		}
		if m.LeadCategory != nil {
			measures[i].Category = policy.Category(*m.LeadCategory)
		}
	}
	return findings, measures, nil
}

func Request(r store.ModerationMeasureRequest) sanction.MeasureRequest {
	out := sanction.MeasureRequest{
		ID: r.ID, Kind: sanction.RequestKind(r.Kind), State: sanction.RequestState(r.State), Reason: r.Reason, SubmittedAt: r.SubmittedAt,
		DecidedAt: r.DecidedAt, DecisionReason: r.DecisionReason,
	}
	if r.Revision != nil {
		out.Revision = *r.Revision
	}
	if r.CloseCause != nil {
		cause := sanction.RequestCloseCause(*r.CloseCause)
		out.CloseCause = &cause
		if cause == sanction.CloseCauseEnded && r.DecidedByAdminID == nil {
			systemCause := sanction.MeasureSystemCauseAccountDeleted
			out.Decider = &sanction.MeasureActor{SystemCause: &systemCause}
		}
	}
	if r.DecidedByAdminID != nil {
		out.Decider = &sanction.MeasureActor{AdminID: r.DecidedByAdminID}
	}
	return out
}

func hideAppeals(ctx context.Context, q *store.Queries, caseID uuid.UUID, now time.Time, findings []model.CaseFinding) error {
	rows, err := q.HideAppealsOfCase(ctx, &caseID)
	if err != nil {
		return fmt.Errorf("moderation：讀取案件 %s 的隱藏申覆：%w", caseID, err)
	}
	var pending []uuid.UUID
	for _, r := range rows {
		if r.State == string(sanction.RequestPending) {
			pending = append(pending, r.ID)
		}
	}
	due := map[uuid.UUID]*seller.Deadline{}
	if len(pending) > 0 {
		deadlines, err := q.ReviewMeasureAppealByIDs(ctx, store.ReviewMeasureAppealByIDsParams{At: now, Ids: pending})
		if err != nil {
			return fmt.Errorf("moderation：讀申覆的裁定期限：%w", err)
		}
		for _, d := range deadlines {
			due[d.RequestID] = &seller.Deadline{Start: d.StartAt, Due: d.DueAt}
		}
	}
	for _, r := range rows {
		for i := range findings {
			if r.HideViolationID != nil && findings[i].ID == *r.HideViolationID {
				appeal := Request(r)
				appeal.DecideDeadline = due[r.ID]
				findings[i].Appeal = &appeal
			}
		}
	}
	return nil
}

func measureState(status, kind string, startsAt time.Time, endsAt *time.Time, now time.Time) sanction.MeasureState {
	switch {
	case status == string(sanction.MeasureStatusRevoked):
		return sanction.StateRevoked
	case kind == string(sanction.MeasureWarning) || kind == string(sanction.MeasureContentTakedown):
		return sanction.StateIssued
	case endsAt != nil && !endsAt.After(now):
		return sanction.StateEnded
	case startsAt.After(now):
		return sanction.StateScheduled
	}
	return sanction.StateActive
}

type Reader struct {
	DB  *db.DB
	Now func() time.Time
}

func (r Reader) Case(ctx context.Context, id uuid.UUID) (model.CaseDetail, error) {
	var d model.CaseDetail
	err := r.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(r.DB.Conn(ctx))
		var err error
		if d, err = Detail(ctx, q, id); err != nil {
			return err
		}
		if d.Snapshots, err = snapshotsOfCase(ctx, q, id); err != nil {
			return err
		}
		d.Findings, d.Measures, err = Records(ctx, q, id, r.Now().UTC())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.CaseDetail{}, apperr.ForUser(apperr.KindNotFound, text.CaseNotFound())
	}
	return d, err
}

func (r Reader) CaseReports(ctx context.Context, in model.CaseReportListInput) (model.CaseReportPage, error) {
	size, err := pagination.PageSize(in.PageSize, model.CaseReportDefaultPageSize, model.CaseReportMaxPageSize)
	if err != nil {
		return model.CaseReportPage{}, err
	}
	params := store.CaseReportsPageParams{CaseID: in.CaseID, MaxRows: size + 1}
	if in.After != nil {
		params.AfterCreatedAt, params.AfterID = &in.After.CreatedAt, &in.After.ID
	}
	var page model.CaseReportPage
	err = r.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(r.DB.Conn(ctx))
		summary, err := Summary(ctx, q, in.CaseID)
		if err != nil {
			return err
		}
		rows, err := q.CaseReportsPage(ctx, params)
		if err != nil {
			return err
		}
		rows, more := model.TrimPage(rows, size)
		var decision *string
		if summary.Decision != nil {
			value := string(*summary.Decision)
			decision = &value
		}
		items, err := reportsWithSubmissions(ctx, q, rows, decision)
		if err != nil {
			return err
		}
		page = model.CaseReportPage{Case: summary, Items: items}
		if more {
			last := items[len(items)-1]
			page.Next = &model.ReportCursor{CreatedAt: last.CreatedAt, ID: last.ID}
		}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.CaseReportPage{}, apperr.ForUser(apperr.KindNotFound, text.CaseNotFound())
	}
	return page, err
}

func (r Reader) Cases(ctx context.Context, f model.CaseFilter, after *model.CaseCursor, size int32) (model.CasePage, error) {
	params, order, err := caseListParams(f, after)
	if err != nil {
		return model.CasePage{}, err
	}
	size, err = pagination.PageSize(size, model.DefaultPageSize, model.MaxPageSize)
	if err != nil {
		return model.CasePage{}, err
	}
	params.MaxRows = size + 1
	var out model.CasePage
	err = r.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(r.DB.Conn(ctx))
		var rows []store.ModerationCase
		var err error
		if order == model.CaseOrderDueTime {
			rows, err = q.ListOpenCasesByDue(ctx, store.ListOpenCasesByDueParams{
				TargetKinds: params.TargetKinds, StoreID: params.StoreID, BuyerID: params.BuyerID, AwaitingSeller: params.AwaitingSeller,
				Severities: params.Severities, Categories: params.Categories, AfterAt: params.AfterAt, AfterID: params.AfterID, MaxRows: params.MaxRows,
			})
		} else {
			rows, err = q.ListCasesByOpened(ctx, params)
		}
		if err != nil {
			return fmt.Errorf("moderation：列出案件：%w", err)
		}
		rows, more := model.TrimPage(rows, size)
		out = model.CasePage{Cases: make([]model.Case, len(rows))}
		for i, row := range rows {
			out.Cases[i] = Case(row)
		}
		if err := Annotate(ctx, q, out.Cases); err != nil {
			return err
		}
		if more {
			last := rows[len(rows)-1]
			out.Next = &model.CaseCursor{At: last.OpenedAt, ID: last.ID}
			if order == model.CaseOrderDueTime {
				out.Next.At = last.DueAt
			}
		}
		return nil
	})
	return out, err
}

func caseListParams(f model.CaseFilter, after *model.CaseCursor) (store.ListCasesByOpenedParams, model.CaseOrder, error) {
	var p store.ListCasesByOpenedParams
	if f.State != "" && !slices.Contains(model.CaseStates(), f.State) {
		return p, "", apperr.ForUser(apperr.KindInvalidInput, text.CaseListStateInvalid()).On("State")
	}
	p.TargetKinds = make([]string, len(f.TargetKinds))
	for i, k := range f.TargetKinds {
		if !k.Valid() {
			return p, "", apperr.ForUser(apperr.KindInvalidInput, text.CaseListKindInvalid()).On("TargetKinds")
		}
		p.TargetKinds[i] = string(k)
	}
	order := f.Order
	if order == "" {
		order = model.CaseOrderCreateTime
	}
	if !slices.Contains(model.CaseOrders(), order) {
		return p, "", apperr.ForUser(apperr.KindInvalidInput, text.CaseListOrderInvalid()).On("Order")
	}
	if order == model.CaseOrderDueTime && f.State != model.CaseOpen {
		return p, "", apperr.DeveloperOnly(apperr.KindInvalidInput, "due time order lists open cases only").On("Order")
	}
	p.Severities = make([]string, len(f.Severities))
	for i, s := range f.Severities {
		if !slices.Contains(policy.SeverityValues(), s) {
			return p, "", apperr.DeveloperOnly(apperr.KindInvalidInput, "severity is invalid").On("Severities")
		}
		p.Severities[i] = string(s)
	}
	categories, err := categoryParams(f.Categories)
	if err != nil {
		return p, "", err
	}
	p.Categories = categories
	p.State, p.StoreID, p.BuyerID, p.AwaitingSeller = string(f.State), f.StoreID, f.BuyerID, f.AwaitingSeller
	switch {
	case after != nil:
		p.AfterAt, p.AfterID = after.At, after.ID
	case order == model.CaseOrderCreateTime:
		p.AfterAt, p.AfterID = (*model.ReportCursor)(nil).Key()
	}
	return p, order, nil
}

func categoryParams(categories []policy.Category) ([]string, error) {
	out := make([]string, len(categories))
	for i, c := range categories {
		if !slices.Contains(policy.Values(), c) {
			return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "category is invalid").On("Categories")
		}
		out[i] = string(c)
	}
	return out, nil
}

func (r Reader) ReportEntries(ctx context.Context, f model.ReportEntryFilter, after *model.ReportCursor, size int32) (model.ReportEntryPage, error) {
	params, err := reportEntryParams(f, after)
	if err != nil {
		return model.ReportEntryPage{}, err
	}
	size, err = pagination.PageSize(size, model.DefaultPageSize, model.MaxPageSize)
	if err != nil {
		return model.ReportEntryPage{}, err
	}
	params.MaxRows = size + 1
	var out model.ReportEntryPage
	err = r.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(r.DB.Conn(ctx))
		rows, err := q.ListReportEntries(ctx, params)
		if err != nil {
			return fmt.Errorf("moderation：列出檢舉：%w", err)
		}
		rows, more := model.TrimPage(rows, size)
		if out.Items, err = reportEntries(ctx, q, rows); err != nil {
			return err
		}
		if more {
			last := rows[len(rows)-1]
			out.Next = &model.ReportCursor{CreatedAt: last.CreatedAt, ID: last.ID}
		}
		return nil
	})
	return out, err
}

func reportEntryParams(f model.ReportEntryFilter, after *model.ReportCursor) (store.ListReportEntriesParams, error) {
	var p store.ListReportEntriesParams
	if f.State != "" && !slices.Contains(model.CaseStates(), f.State) {
		return p, apperr.ForUser(apperr.KindInvalidInput, text.CaseListStateInvalid()).On("State")
	}
	p.State = string(f.State)
	p.TargetKinds = make([]string, len(f.TargetKinds))
	for i, k := range f.TargetKinds {
		if !k.Valid() {
			return p, apperr.ForUser(apperr.KindInvalidInput, text.CaseListKindInvalid()).On("TargetKinds")
		}
		p.TargetKinds[i] = string(k)
	}
	p.Marks = make([]string, len(f.Marks))
	for i, m := range f.Marks {
		if !slices.Contains(model.ReportMarks(), m) {
			return p, apperr.DeveloperOnly(apperr.KindInvalidInput, "report mark is invalid").On("Marks")
		}
		p.Marks[i] = string(m)
	}
	categories, err := categoryParams(f.Categories)
	if err != nil {
		return p, err
	}
	p.Categories = categories
	p.AfterAt, p.AfterID = after.Key()
	return p, nil
}

func reportEntries(ctx context.Context, q *store.Queries, rows []store.ListReportEntriesRow) ([]model.ReportEntry, error) {
	out := make([]model.ReportEntry, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids, caseIDs := make([]uuid.UUID, len(rows)), make([]uuid.UUID, len(rows))
	for i, row := range rows {
		ids[i], caseIDs[i] = row.ID, row.CaseID
	}
	submissions, err := q.SubmissionsOfReports(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("moderation：讀取檢舉的送出：%w", err)
	}
	categories := make(map[uuid.UUID][]policy.Category, len(rows))
	for _, s := range submissions {
		if c := policy.Category(s.Category); !slices.Contains(categories[s.ReportID], c) {
			categories[s.ReportID] = append(categories[s.ReportID], c)
		}
	}
	latest, err := q.LatestEvidenceReportsOfCases(ctx, caseIDs)
	if err != nil {
		return nil, fmt.Errorf("moderation：讀取案件的快照：%w", err)
	}
	evidence := make(map[uuid.UUID]store.LatestEvidenceReportsOfCasesRow, len(latest))
	for _, row := range latest {
		evidence[row.CaseID] = row
	}
	for i, row := range rows {
		target := Case(store.ModerationCase{
			TargetKind: row.TargetKind, ContentID: row.ContentID, SubjectBuyerID: row.SubjectBuyerID, SubjectStoreID: row.SubjectStoreID,
		}).Target
		out[i] = model.ReportEntry{ID: row.ID, CaseID: row.CaseID, Target: target, Categories: categories[row.ID], CreatedAt: row.CreatedAt}
		if row.Mark != nil {
			out[i].Mark = model.ReportMark(*row.Mark)
		}
		out[i].Outcome = model.OutcomeFor(out[i].Mark, row.Decision)
		if e, ok := evidence[row.CaseID]; ok {
			out[i].EvidenceOwnerKind, out[i].EvidenceSnapshotID = Evidence(e)
		}
	}
	return out, nil
}

func (r Reader) OpenReportCounts(ctx context.Context, postIDs []uuid.UUID) (map[uuid.UUID]int64, error) {
	out := make(map[uuid.UUID]int64, len(postIDs))
	if len(postIDs) == 0 {
		return out, nil
	}
	rows, err := store.New(r.DB.Conn(ctx)).OpenReportCountsOfPosts(ctx, postIDs)
	if err != nil {
		return nil, fmt.Errorf("moderation：計算貼文的進行中檢舉數：%w", err)
	}
	for _, row := range rows {
		out[*row.PostID] = row.Reports
	}
	return out, nil
}

func deref(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func (r Reader) CaseReporters(ctx context.Context, caseID uuid.UUID, side model.ReporterSide, afterID int64, size int32) (model.ReporterPage, error) {
	size, err := pagination.PageSize(size, model.DefaultPageSize, model.MaxPageSize)
	if err != nil {
		return model.ReporterPage{}, err
	}
	q := store.New(r.DB.Conn(ctx))
	var rows []store.BuyerReportersOfCaseRow
	switch side {
	case model.ReporterSideBuyer:
		rows, err = q.BuyerReportersOfCase(ctx, store.BuyerReportersOfCaseParams{CaseID: caseID, AfterID: afterID, MaxRows: size + 1})
	case model.ReporterSideStore:
		var stores []store.StoreReportersOfCaseRow
		stores, err = q.StoreReportersOfCase(ctx, store.StoreReportersOfCaseParams{CaseID: caseID, AfterID: afterID, MaxRows: size + 1})
		for _, s := range stores {
			rows = append(rows, store.BuyerReportersOfCaseRow(s))
		}
	default:
		return model.ReporterPage{}, fmt.Errorf("moderation：檢舉人的一邊 %q 不是 BUYER 或 STORE", side)
	}
	if err != nil {
		return model.ReporterPage{}, fmt.Errorf("moderation：列出案件 %s 的檢舉人：%w", caseID, err)
	}
	rows, more := model.TrimPage(rows, size)
	out := model.ReporterPage{Items: make([]model.Reporter, len(rows))}
	for i, row := range rows {
		out.Items[i] = model.Reporter{ReportID: row.ID}
		if row.Mark != nil {
			out.Items[i].Mark = model.ReportMark(*row.Mark)
		}
		if side == model.ReporterSideBuyer {
			out.Items[i].BuyerID = row.ReporterID
		} else {
			out.Items[i].StoreID = row.ReporterID
		}
	}
	if more {
		out.Next = rows[len(rows)-1].ReporterID
	}
	return out, nil
}
