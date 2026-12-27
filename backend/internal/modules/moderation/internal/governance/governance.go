package governance

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/retain"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Deps struct {
	DB     *db.DB
	Events *events.Bus
	Jobs   jobs.Enqueuer
	Media  seller.Media

	Identity Accounts
	Stores   *seller.Module
	Evidence OrderEvidence
	Now      func() time.Time
	Logger   *slog.Logger
}

type OrderEvidence interface {
	CaptureOrderEvidence(context.Context, contentaction.OrderCapture) error
	ExtendOrderEvidence(context.Context, contentaction.OrderHold) ([]uuid.UUID, error)
	ReleaseOrderEvidence(context.Context, uuid.UUID) error
}

type Service struct {
	d      Deps
	retain *retain.Retainer
}

func New(d Deps) *Service {
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	return &Service{d: d, retain: retain.New(d.DB, d.Now)}
}

func (s *Service) now() time.Time { return s.d.Now().UTC().Truncate(time.Microsecond) }

func pageSize(size int32) (int32, error) {
	return pagination.PageSize(size, sanction.ReportDefaultPageSize, sanction.ReportMaxPageSize)
}

func inquiryPageSize(size int32) (int32, error) { return pagination.PageSize(size, 50, 100) }

func errReportNotFound() error { return apperr.ForUser(apperr.KindNotFound, text.ReportNotFound()) }

func errCaseNotFound() error { return apperr.ForUser(apperr.KindNotFound, text.StoreCaseNotFound()) }

const (
	ConflictTargetKey    = "conflictTarget"
	ConflictTargetReport = "report"
	ConflictTargetCase   = "case"

	ConflictTargetTargetCase = "target_case"

	ConflictTargetCategoryCaseOpened = "category_case_opened"
)

func errReportVersion() error {
	return apperr.DeveloperOnly(apperr.KindVersionConflict, "report was modified").WithMetadata(ConflictTargetKey, ConflictTargetReport)
}

func errCaseVersion() error {
	return apperr.DeveloperOnly(apperr.KindVersionConflict, "case was modified").WithMetadata(ConflictTargetKey, ConflictTargetCase)
}

func errTargetCaseVersion() error {
	return apperr.DeveloperOnly(apperr.KindVersionConflict, "target case was modified").WithMetadata(ConflictTargetKey, ConflictTargetTargetCase)
}

func errCategoryCaseOpened() error {
	return apperr.DeveloperOnly(apperr.KindVersionConflict, "a case of this category was opened").WithMetadata(ConflictTargetKey, ConflictTargetCategoryCaseOpened)
}

func reportBlocked(blocks []sanction.ReportBlock) error {
	if len(blocks) == 0 {
		return nil
	}
	return apperr.ForUser(apperr.KindFailedPrecondition, blocks[0].Text())
}

func caseBlocked(blocks []sanction.CaseBlock, action sanction.CaseAction) error {
	if len(blocks) == 0 {
		return nil
	}
	return apperr.ForUser(apperr.KindFailedPrecondition, blocks[0].Text(action))
}

func invalidOn(field string, m uitext.Message) error {
	return apperr.ForUser(apperr.KindInvalidInput, m).On(field)
}

func toReport(row store.ModerationStoreReport) sanction.Report {
	r := sanction.Report{
		ID: row.ID, StoreID: row.StoreID, ProductID: row.ProductID, OrderNo: row.OrderNo,
		Category: policy.Category(row.Category), Description: row.Description, ReporterBuyerID: row.ReporterBuyerID,
		CaseID: row.CaseID, TriagedAt: row.TriagedAt, TriagedByAdminID: row.TriagedByAdminID,
		ResolvedAt: row.ResolvedAt, ResolvedByAdminID: row.ResolvedByAdminID, ResolutionNote: row.ResolutionNote,
		SupplementsSeenSeq: int(row.SupplementsSeenSeq), Version: row.Version, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	if row.AssessedCategory != nil {
		category := policy.Category(*row.AssessedCategory)
		r.AssessedCategory = &category
	}
	if row.Outcome != nil {
		outcome := sanction.Outcome(*row.Outcome)
		r.Outcome = &outcome
	}
	return r
}

type reportRow struct {
	report              store.ModerationStoreReport
	storeName           *string
	storeClosed         bool
	supplementCount     int32
	latestSupplementSeq int32
	latestSupplementAt  *time.Time
}

func timeOf(v any) *time.Time {
	if t, ok := v.(time.Time); ok {
		return &t
	}
	return nil
}

func (r reportRow) toReport() sanction.Report {
	out := toReport(r.report)
	out.StoreName, out.SupplementCount, out.LatestSupplementSeq, out.LatestSupplementAt = r.storeName, int(r.supplementCount), int(r.latestSupplementSeq), r.latestSupplementAt
	return out
}

func toCase(row store.ModerationStoreCase, storeName *string) sanction.Case {
	c := sanction.Case{
		ID: row.ID, StoreID: row.StoreID, StoreName: storeName, Category: policy.Category(row.Category), Severity: sanction.Severity(row.Severity),
		Version: row.Version, OpenedAt: row.OpenedAt, OpenedByAdminID: row.OpenedByAdminID, ClosedAt: row.ClosedAt, ClosedByAdminID: row.ClosedByAdminID,
		DecisionNote: row.DecisionNote, UpdatedAt: row.UpdatedAt,
	}
	if row.CloseReason != nil {
		reason := sanction.CaseCloseReason(*row.CloseReason)
		c.CloseReason = &reason
	}
	if row.Decision != nil {
		decision := sanction.Decision(*row.Decision)
		c.Decision = &decision
	}
	return c
}

type caseRow struct {
	row         store.ModerationStoreCase
	storeName   *string
	storeClosed bool
	storePurged bool
}

func caseFacts(ctx context.Context, q *store.Queries, rows []caseRow) (map[uuid.UUID]sanction.CaseFacts, error) {
	out := make(map[uuid.UUID]sanction.CaseFacts, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.row.ID
		out[r.row.ID] = sanction.CaseFacts{Case: toCase(r.row, r.storeName), StoreClosed: r.storeClosed, StorePurged: r.storePurged}
	}
	counts, err := q.CaseReportCounts(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, c := range counts {
		f := out[c.CaseID]
		f.Case.ReportCount, f.Case.UnresolvedReportCount, f.Case.UnseenSupplementReports = int(c.ReportCount), int(c.UnresolvedCount), int(c.UnseenSupplementReports)
		f.ActionTakenReports = int(c.ActionTakenCount)
		out[c.CaseID] = f
	}
	measures, err := q.CaseMeasureCounts(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, m := range measures {
		if m.CaseID == nil {
			continue
		}
		f := out[*m.CaseID]
		f.ResultingMeasures, f.UnrevokedMeasures = int(m.ResultingMeasures), int(m.UnrevokedMeasures)
		out[*m.CaseID] = f
	}
	open, err := q.OpenCaseInquiries(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, i := range open {
		f := out[i.CaseID]
		id := i.ID
		f.Case.OpenInquiryID = &id
		out[i.CaseID] = f
	}
	return out, nil
}

func caseFactsByIDs(ctx context.Context, q *store.Queries, ids []uuid.UUID) (map[uuid.UUID]sanction.CaseFacts, error) {
	if len(ids) == 0 {
		return map[uuid.UUID]sanction.CaseFacts{}, nil
	}
	rows, err := q.CasesByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	cases := make([]caseRow, len(rows))
	for i, r := range rows {
		cases[i] = caseRow{row: r.ModerationStoreCase, storeName: r.StoreName, storeClosed: r.StoreClosed, storePurged: r.StorePurged}
	}
	return caseFacts(ctx, q, cases)
}

func adminCases(rows []caseRow, facts map[uuid.UUID]sanction.CaseFacts, now time.Time) []sanction.AdminCase {
	out := make([]sanction.AdminCase, len(rows))
	for i, r := range rows {
		f := facts[r.row.ID]
		out[i] = sanction.AdminCase{Case: f.Case, Availability: f.Availability()}
	}
	return out
}

func adminReports(ctx context.Context, q *store.Queries, rows []reportRow, detail bool, now time.Time) ([]sanction.AdminReport, error) {
	reports := make([]sanction.Report, len(rows))
	reportIDs := make([]uuid.UUID, len(rows))
	var caseIDs []uuid.UUID
	for i, r := range rows {
		reports[i] = r.toReport()
		reportIDs[i] = r.report.ID
		if r.report.CaseID != nil && !slices.Contains(caseIDs, *r.report.CaseID) {
			caseIDs = append(caseIDs, *r.report.CaseID)
		}
	}
	cases, err := caseFactsByIDs(ctx, q, caseIDs)
	if err != nil {
		return nil, err
	}
	sources := map[uuid.UUID]bool{}
	if len(reportIDs) > 0 {
		ids, err := q.ReportFindingSources(ctx, reportIDs)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			sources[id] = true
		}
	}
	if detail {
		if err := loadReportDetail(ctx, q, reportIDs, reports); err != nil {
			return nil, err
		}
	}
	if err := loadTriageDeadlines(ctx, q, now, reportIDs, reports); err != nil {
		return nil, err
	}
	out := make([]sanction.AdminReport, len(rows))
	for i, row := range rows {
		r := reports[i]
		facts := sanction.ReportFacts{Report: r, StoreClosed: row.storeClosed, FindingSource: sources[r.ID]}
		if r.CaseID != nil {
			if c, ok := cases[*r.CaseID]; ok {
				facts.Case = &c
			}
		}
		out[i] = sanction.AdminReport{Report: r, Availability: facts.Availability()}
	}
	return out, nil
}

func loadTriageDeadlines(ctx context.Context, q *store.Queries, now time.Time, ids []uuid.UUID, reports []sanction.Report) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := q.ReviewReportTriageByIDs(ctx, store.ReviewReportTriageByIDsParams{At: now, Ids: ids})
	if err != nil {
		return err
	}
	byID := make(map[uuid.UUID]*seller.Deadline, len(rows))
	for _, r := range rows {
		byID[r.ReportID] = &seller.Deadline{Start: r.StartAt, Due: r.DueAt}
	}
	for i := range reports {
		reports[i].TriageDeadline = byID[reports[i].ID]
	}
	return nil
}

func loadCaseDeadlines(ctx context.Context, q *store.Queries, now time.Time, facts map[uuid.UUID]sanction.CaseFacts) error {
	if len(facts) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(facts))
	for id := range facts {
		ids = append(ids, id)
	}
	decide, err := q.ReviewCaseDecisionByIDs(ctx, store.ReviewCaseDecisionByIDsParams{At: now, Ids: ids})
	if err != nil {
		return err
	}
	for _, r := range decide {
		f := facts[r.CaseID]
		f.Case.DecideDeadline = &seller.Deadline{Start: r.StartAt, Due: r.DueAt}
		facts[r.CaseID] = f
	}
	return nil
}

func loadReportDetail(ctx context.Context, q *store.Queries, ids []uuid.UUID, reports []sanction.Report) error {
	if len(ids) == 0 {
		return nil
	}
	supplements, err := q.ReportSupplements(ctx, ids)
	if err != nil {
		return err
	}
	evidence, err := q.ReportEvidenceOf(ctx, ids)
	if err != nil {
		return err
	}
	byReport := make(map[uuid.UUID]int, len(ids))
	for i, id := range ids {
		byReport[id] = i
	}
	for _, row := range supplements {
		i := byReport[row.ReportID]
		supplement := sanction.Supplement{ID: row.ID, Description: row.Description, CreatedAt: row.CreatedAt}
		reports[i].Supplements = append(reports[i].Supplements, supplement)
	}
	for _, row := range evidence {
		i := byReport[row.ReportID]
		reports[i].Evidence = append(reports[i].Evidence, sanction.Evidence{
			AssetID: row.AssetID, ObjectKey: row.ObjectKey, Position: len(reports[i].Evidence), SupplementID: row.SupplementID,
		})
	}
	for i := range reports {
		r := &reports[i]
		index := make(map[uuid.UUID]int, len(r.Supplements))
		for j, supplement := range r.Supplements {
			index[supplement.ID] = j
		}
		for _, e := range r.Evidence {
			if e.SupplementID != nil {
				if j, ok := index[*e.SupplementID]; ok {
					r.Supplements[j].EvidencePositions = append(r.Supplements[j].EvidencePositions, e.Position)
				}
			}
		}
	}
	return nil
}

func lockReport(ctx context.Context, q *store.Queries, reportID uuid.UUID, expected int64) (store.ModerationStoreReport, error) {
	row, err := q.LockReport(ctx, reportID)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, errReportNotFound()
	}
	if err != nil {
		return row, err
	}
	if row.Version != expected {
		return row, errReportVersion()
	}
	return row, nil
}

func lockReportInCase(ctx context.Context, q *store.Queries, reportID uuid.UUID, expected int64, caseID *uuid.UUID) (store.ModerationStoreReport, error) {
	row, err := lockReport(ctx, q, reportID, expected)
	if err != nil {
		return row, err
	}
	if (row.CaseID == nil) != (caseID == nil) || (caseID != nil && *row.CaseID != *caseID) {
		return row, errReportVersion()
	}
	return row, nil
}

func readReport(ctx context.Context, q *store.Queries, reportID uuid.UUID, now time.Time) (sanction.AdminReport, error) {
	rows, err := q.ReportDetails(ctx, []uuid.UUID{reportID})
	if err != nil {
		return sanction.AdminReport{}, err
	}
	if len(rows) == 0 {
		return sanction.AdminReport{}, errReportNotFound()
	}
	d := rows[0]
	views, err := adminReports(ctx, q, []reportRow{{
		report: d.ModerationStoreReport, storeName: d.StoreName, storeClosed: d.StoreClosed, supplementCount: d.SupplementCount, latestSupplementSeq: d.LatestSupplementSeq, latestSupplementAt: timeOf(d.LatestSupplementAt),
	}}, true, now)
	if err != nil {
		return sanction.AdminReport{}, err
	}
	view := views[0]
	if len(view.Availability.Triage) == 0 || len(view.Availability.Move) == 0 {
		if view.Targets, err = triageTargets(ctx, q, view.Report, len(view.Availability.Triage) == 0); err != nil {
			return sanction.AdminReport{}, err
		}
	}
	return view, nil
}

func triageTargets(ctx context.Context, q *store.Queries, r sanction.Report, triage bool) ([]sanction.TriageTarget, error) {
	open, err := q.OpenCasesOfStore(ctx, r.StoreID)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(open))
	for i, c := range open {
		ids[i] = c.ID
	}
	facts, err := caseFactsByIDs(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	byCategory := make(map[string]sanction.Case, len(open))
	for _, c := range open {
		byCategory[c.Category] = facts[c.ID].Case
	}
	var out []sanction.TriageTarget
	for _, category := range policy.StoreAssessable() {
		if !triage && r.AssessedCategory != nil && *r.AssessedCategory == category {
			continue
		}
		target := sanction.TriageTarget{Category: category}
		if c, ok := byCategory[string(category)]; ok {
			target.Case = &c
		}
		out = append(out, target)
	}
	return out, nil
}

func readCase(ctx context.Context, q *store.Queries, caseID uuid.UUID, now time.Time) (sanction.AdminCase, error) {
	facts, err := caseFactsByIDs(ctx, q, []uuid.UUID{caseID})
	if err != nil {
		return sanction.AdminCase{}, err
	}
	f, ok := facts[caseID]
	if !ok {
		return sanction.AdminCase{}, errCaseNotFound()
	}
	if err := loadCaseDeadlines(ctx, q, now, facts); err != nil {
		return sanction.AdminCase{}, err
	}
	f = facts[caseID]
	moves, err := q.CaseMoves(ctx, caseID)
	if err != nil {
		return sanction.AdminCase{}, err
	}
	f.Case.Moves = make([]sanction.ReportMove, len(moves))
	for i, m := range moves {
		f.Case.Moves[i] = sanction.ReportMove{ReportID: m.ReportID, FromCaseID: m.FromCaseID, ToCaseID: m.ToCaseID, AdminID: m.AdminID, MovedAt: m.MovedAt}
	}
	return sanction.AdminCase{Case: f.Case, Availability: f.Availability()}, nil
}

func reportFactsOf(ctx context.Context, q *store.Queries, report store.ModerationStoreReport, storeClosed bool) (sanction.ReportFacts, error) {
	facts := sanction.ReportFacts{Report: toReport(report), StoreClosed: storeClosed}
	sources, err := q.ReportFindingSources(ctx, []uuid.UUID{report.ID})
	if err != nil {
		return facts, err
	}
	facts.FindingSource = len(sources) > 0
	if report.CaseID != nil {
		cases, err := caseFactsByIDs(ctx, q, []uuid.UUID{*report.CaseID})
		if err != nil {
			return facts, err
		}
		if c, ok := cases[*report.CaseID]; ok {
			facts.Case = &c
		}
	}
	return facts, nil
}

func validAssessed(category policy.Category) error {
	switch {
	case category == policy.Other:
		return invalidOn("AssessedCategory", text.TriageCategoryNotAssessable())
	case !category.Assessable():
		return invalidOn("AssessedCategory", text.TriageCategoryRequired())
	case !category.StoreAssessable():
		return invalidOn("AssessedCategory", text.TriageCategoryNotAssessable())
	}
	return nil
}

func validSeverity(severity sanction.Severity) error {
	if !slices.Contains(sanction.SeverityValues(), severity) {
		return invalidOn("Severity", text.SeverityRequired())
	}
	return nil
}
