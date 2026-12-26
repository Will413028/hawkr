package governance

import (
	"context"
	"errors"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func validateSubmit(l uitext.Locale, in *sanction.SubmitReportInput) (store.InsertStoreReportParams, error) {
	params := store.InsertStoreReportParams{StoreID: in.StoreID, Category: string(in.Category)}
	if err := sanction.Positive(in.StoreID); err != nil {
		return params, err
	}
	if err := sanction.OneOf(in.Category, policy.ReporterSelectable(), "Category", apperr.ForUser(apperr.KindInvalidInput, text.StoreReportCategoryInvalid(l))); err != nil {
		return params, err
	}
	var err error
	if params.Description, err = sanction.Required(in.Description, 2000, "Description", func(n int) uitext.Message {
		return text.ReportDescriptionLength(l, text.ReportDescriptionLengthArgs{Max: n})
	}); err != nil {
		return params, err
	}
	if params.ProductID, err = sanction.Optional(in.ProductID, 64, "ProductID", func(n int) uitext.Message {
		return text.ReportProductIdTooLong(l, text.ReportProductIdTooLongArgs{Max: n})
	}); err != nil {
		return params, err
	}
	if params.OrderNo, err = sanction.Optional(in.OrderNo, 64, "OrderNo", func(n int) uitext.Message { return text.ReportOrderNoTooLong(l, text.ReportOrderNoTooLongArgs{Max: n}) }); err != nil {
		return params, err
	}
	if err := sanction.CheckEvidenceTokens(l, in.EvidenceTokens); err != nil {
		return params, err
	}
	if in.ReporterBuyerID <= 0 {
		return params, apperr.DeveloperOnly(apperr.KindInvalidInput, "ids must be positive").On("ReporterBuyerID")
	}
	if len(in.EvidenceTokens) > 0 && in.AccountID <= 0 {
		return params, apperr.DeveloperOnly(apperr.KindInvalidInput, "an uploader is required with evidence").On("AccountID")
	}
	params.ReporterBuyerID = in.ReporterBuyerID
	return params, nil
}

func (s *Service) Submit(ctx context.Context, in sanction.SubmitReportInput) (sanction.SubmitReportResult, error) {
	params, err := validateSubmit(uitext.LocaleFrom(ctx), &in)
	if err != nil {
		return sanction.SubmitReportResult{}, err
	}
	now := s.now()
	target, err := s.d.Stores.StoreStanding(ctx, in.StoreID)
	if err != nil {
		return sanction.SubmitReportResult{}, seller.StoreError(ctx, err)
	}
	if in.AccountID > 0 && target.AccountID == in.AccountID {
		return sanction.SubmitReportResult{}, invalidOn("StoreID", text.ReportOwnStore(uitext.LocaleFrom(ctx)))
	}
	params.ID, params.Now = uuid.NewV7(), now
	var result sanction.SubmitReportResult
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		evidence, err := sanction.ConfirmEvidence(ctx, s.d.Media, media.Uploader{ID: in.AccountID}, in.EvidenceTokens)
		if err != nil {
			return err
		}
		result, err = s.submit(ctx, store.New(s.d.DB.Conn(ctx)), params, in, evidence, now)
		return err
	})
	if err != nil {
		return sanction.SubmitReportResult{}, err
	}
	return result, nil
}

const submitAttempts = 2

func (s *Service) submit(ctx context.Context, q *store.Queries, params store.InsertStoreReportParams, in sanction.SubmitReportInput, evidence []sanction.Evidence, now time.Time) (sanction.SubmitReportResult, error) {
	for range submitAttempts {
		row, err := q.InsertStoreReport(ctx, params)
		if err == nil {
			return s.created(ctx, q, row, evidence, now)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return sanction.SubmitReportResult{}, err
		}
		existing, err := s.duplicate(ctx, q, params, now)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return sanction.SubmitReportResult{}, err
		}
		locked, err := q.LockReport(ctx, existing.ID)
		if err != nil {
			return sanction.SubmitReportResult{}, err
		}
		if locked.Outcome != nil {
			continue
		}
		return s.supplement(ctx, q, locked, params, evidence, now)
	}
	return sanction.SubmitReportResult{}, apperr.ForUser(apperr.KindUnavailable, text.ReportSubmitConflict(uitext.LocaleFrom(ctx)))
}

func (s *Service) created(ctx context.Context, q *store.Queries, row store.ModerationStoreReport, evidence []sanction.Evidence, now time.Time) (sanction.SubmitReportResult, error) {
	if err := s.writeEvidence(ctx, q, row.ID, nil, 0, evidence); err != nil {
		return sanction.SubmitReportResult{}, err
	}
	report := toReport(row)
	report.Evidence = evidence
	if err := events.Publish(ctx, s.d.Events, sanction.StoreReportReceived{
		EventID: uuid.NewV7(), OccurredAt: now, ReportID: row.ID, StoreID: row.StoreID, ReporterBuyerID: row.ReporterBuyerID,
		Category: report.Category,
	}); err != nil {
		return sanction.SubmitReportResult{}, err
	}
	return sanction.SubmitReportResult{ReportID: row.ID, Report: &report}, nil
}

func (s *Service) supplement(ctx context.Context, q *store.Queries, locked store.ModerationStoreReport, params store.InsertStoreReportParams, evidence []sanction.Evidence, now time.Time) (sanction.SubmitReportResult, error) {
	if err := s.appendSupplement(ctx, q, locked, params.Description, evidence, now); err != nil {
		return sanction.SubmitReportResult{}, err
	}
	row, err := q.ReportByID(ctx, locked.ID)
	if err != nil {
		return sanction.SubmitReportResult{}, err
	}
	report := toReport(row)
	count, err := q.SupplementCount(ctx, locked.ID)
	if err != nil {
		return sanction.SubmitReportResult{}, err
	}
	report.SupplementCount = int(count)
	return sanction.SubmitReportResult{ReportID: locked.ID, Supplemented: true, Report: &report, Notice: text.ReportDuplicateSupplemented(uitext.LocaleFrom(ctx))}, nil
}

func supplementBlockError(ctx context.Context, b sanction.SupplementBlock) error {
	switch b {
	case sanction.SupplementBlockedByOutcome:
		return apperr.ForUser(apperr.KindFailedPrecondition, text.ReportSupplementClosed(uitext.LocaleFrom(ctx)))
	case sanction.SupplementBlockedByLimit:
		return apperr.ForUser(apperr.KindFailedPrecondition, text.ReportSupplementLimit(uitext.LocaleFrom(ctx), text.ReportSupplementLimitArgs{Max: sanction.MaxSupplements}))
	case sanction.SupplementAllowed:
	}
	return nil
}

func (s *Service) appendSupplement(ctx context.Context, q *store.Queries, locked store.ModerationStoreReport, description string, evidence []sanction.Evidence, now time.Time) error {
	count, err := q.SupplementCount(ctx, locked.ID)
	if err != nil {
		return err
	}
	received := sanction.StoreReportReceived{
		EventID: uuid.NewV7(), OccurredAt: now, ReportID: locked.ID, StoreID: locked.StoreID, ReporterBuyerID: locked.ReporterBuyerID,
		Category: policy.Category(locked.Category),
	}
	if err := supplementBlockError(ctx, sanction.SupplementBlockOf(locked.Outcome != nil, int(count))); err != nil {
		return err
	}
	supplementID := uuid.NewV7()
	seq := int16(count) + 1 //nolint:gosec // count < MaxSupplements
	if _, err := q.InsertReportSupplement(ctx, store.InsertReportSupplementParams{
		ID: supplementID, ReportID: locked.ID, Seq: seq, Description: description, Now: now,
	}); err != nil {
		return err
	}
	if err := s.writeEvidence(ctx, q, locked.ID, &supplementID, seq, evidence); err != nil {
		return err
	}
	if err := q.BumpReportVersion(ctx, store.BumpReportVersionParams{ID: locked.ID, Now: now}); err != nil {
		return err
	}
	received.SupplementID = &supplementID
	return events.Publish(ctx, s.d.Events, received)
}

func (s *Service) AddSupplement(ctx context.Context, in sanction.AddSupplementInput) (sanction.Report, error) {
	if in.BuyerID <= 0 {
		return sanction.Report{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "ids must be positive").On("BuyerID")
	}
	description, err := sanction.Required(in.Description, 2000, "Description", func(n int) uitext.Message {
		return text.ReportSupplementLength(uitext.LocaleFrom(ctx), text.ReportSupplementLengthArgs{Max: n})
	})
	if err != nil {
		return sanction.Report{}, err
	}
	if err := sanction.CheckEvidenceTokens(uitext.LocaleFrom(ctx), in.EvidenceTokens); err != nil {
		return sanction.Report{}, err
	}
	if len(in.EvidenceTokens) > 0 && in.AccountID <= 0 {
		return sanction.Report{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "an uploader is required with evidence").On("AccountID")
	}
	owned, err := store.New(s.d.DB.Conn(ctx)).ReportByID(ctx, in.ReportID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && owned.ReporterBuyerID != in.BuyerID) {
		return sanction.Report{}, errMyReportNotFound(ctx)
	}
	if err != nil {
		return sanction.Report{}, err
	}
	count, err := store.New(s.d.DB.Conn(ctx)).SupplementCount(ctx, in.ReportID)
	if err != nil {
		return sanction.Report{}, err
	}
	if err := supplementBlockError(ctx, sanction.SupplementBlockOf(owned.Outcome != nil, int(count))); err != nil {
		return sanction.Report{}, err
	}
	now := s.now()
	var out sanction.Report
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		locked, err := q.LockReport(ctx, in.ReportID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && locked.ReporterBuyerID != in.BuyerID) {
			return errMyReportNotFound(ctx)
		}
		if err != nil {
			return err
		}
		evidence, err := sanction.ConfirmEvidence(ctx, s.d.Media, media.Uploader{ID: in.AccountID}, in.EvidenceTokens)
		if err != nil {
			return err
		}
		if err := s.appendSupplement(ctx, q, locked, description, evidence, now); err != nil {
			return err
		}
		out, err = loadBuyerReport(ctx, q, in.ReportID)
		return err
	})
	return out, err
}

func errMyReportNotFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, text.ReportMyNotFound(uitext.LocaleFrom(ctx)))
}

func (s *Service) BuyerReport(ctx context.Context, buyerID int64, reportID uuid.UUID) (sanction.Report, error) {
	if err := sanction.Positive(buyerID); err != nil {
		return sanction.Report{}, err
	}
	var out sanction.Report
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		row, err := q.ReportByID(ctx, reportID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.ReporterBuyerID != buyerID) {
			return errMyReportNotFound(ctx)
		}
		if err != nil {
			return err
		}
		out, err = loadBuyerReport(ctx, q, reportID)
		return err
	})
	return out, err
}

func loadBuyerReport(ctx context.Context, q *store.Queries, reportID uuid.UUID) (sanction.Report, error) {
	row, err := q.ReportByID(ctx, reportID)
	if err != nil {
		return sanction.Report{}, err
	}
	reports := []sanction.Report{toReport(row)}
	if err := loadReportDetail(ctx, q, []uuid.UUID{reportID}, reports); err != nil {
		return sanction.Report{}, err
	}
	reports[0].SupplementCount = len(reports[0].Supplements)
	return reports[0], nil
}

func (s *Service) writeEvidence(ctx context.Context, q *store.Queries, reportID uuid.UUID, supplementID *uuid.UUID, submissionSeq int16, evidence []sanction.Evidence) error {
	for i, e := range evidence {
		if err := q.InsertReportEvidence(ctx, store.InsertReportEvidenceParams{
			ReportID: reportID, SubmissionSeq: submissionSeq, Position: int32(i), SupplementID: supplementID, AssetID: e.AssetID, ObjectKey: e.ObjectKey, //nolint:gosec // 位置最多 MaxEvidence
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) duplicate(ctx context.Context, q *store.Queries, params store.InsertStoreReportParams, now time.Time) (store.ModerationStoreReport, error) {
	return q.DuplicateBuyerReport(ctx, store.DuplicateBuyerReportParams{
		BuyerID: params.ReporterBuyerID, StoreID: params.StoreID, Category: params.Category, Now: now,
	})
}

func (s *Service) Report(ctx context.Context, reportID uuid.UUID) (sanction.AdminReport, error) {
	var out sanction.AdminReport
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		var err error
		out, err = readReport(ctx, store.New(s.d.DB.Conn(ctx)), reportID, s.now())
		return err
	})
	return out, err
}

func (s *Service) AdminReports(ctx context.Context, in sanction.ReportListInput) (sanction.AdminReportPage, error) {
	size, err := pageSize(in.PageSize)
	if err != nil {
		return sanction.AdminReportPage{}, err
	}
	if in.State != nil {
		if err := sanction.OneOf(*in.State, sanction.ReportStateValues(), "State", apperr.ForUser(apperr.KindInvalidInput, text.ListStateInvalid())); err != nil {
			return sanction.AdminReportPage{}, err
		}
	}
	if in.Category != nil {
		if err := sanction.OneOf(*in.Category, reportFilterCategories(), "Category", apperr.ForUser(apperr.KindInvalidInput, text.ListCategoryInvalid())); err != nil {
			return sanction.AdminReportPage{}, err
		}
	}
	if in.StoreID < 0 {
		return sanction.AdminReportPage{}, sanction.Positive(in.StoreID)
	}
	var state, category *string
	if in.State != nil {
		state = (*string)(in.State)
	}
	if in.Category != nil {
		category = (*string)(in.Category)
	}
	var storeID *int64
	if in.StoreID > 0 {
		storeID = &in.StoreID
	}
	var page sanction.AdminReportPage
	err = s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		var rows []reportRow
		if in.OldestFirst() {
			params := store.AdminReportsQueueParams{State: state, Category: category, StoreID: storeID, CaseID: in.CaseID, CitableAsSource: in.CitableAsSource, PageSize: size + 1}
			if in.After != nil {
				params.AfterCreatedAt, params.AfterID = &in.After.CreatedAt, &in.After.ID
			}
			found, err := q.AdminReportsQueue(ctx, params)
			if err != nil {
				return err
			}
			for _, r := range found {
				rows = append(rows, reportRow{report: r.ModerationStoreReport, storeName: r.StoreName, storeClosed: r.StoreClosed, supplementCount: r.SupplementCount, latestSupplementSeq: r.LatestSupplementSeq, latestSupplementAt: timeOf(r.LatestSupplementAt)})
			}
		} else {
			params := store.AdminReportsParams{State: state, Category: category, StoreID: storeID, CaseID: in.CaseID, CitableAsSource: in.CitableAsSource, PageSize: size + 1}
			if in.After != nil {
				params.AfterCreatedAt, params.AfterID = &in.After.CreatedAt, &in.After.ID
			}
			found, err := q.AdminReports(ctx, params)
			if err != nil {
				return err
			}
			for _, r := range found {
				rows = append(rows, reportRow{report: r.ModerationStoreReport, storeName: r.StoreName, storeClosed: r.StoreClosed, supplementCount: r.SupplementCount, latestSupplementSeq: r.LatestSupplementSeq, latestSupplementAt: timeOf(r.LatestSupplementAt)})
			}
		}
		more := len(rows) > int(size)
		if more {
			rows = rows[:size]
		}
		page.Items, err = adminReports(ctx, q, rows, false, s.now())
		if err != nil {
			return err
		}
		if more {
			last := page.Items[size-1]
			page.Next = &sanction.ReportCursor{CreatedAt: last.CreatedAt, ID: last.ID}
		}
		return nil
	})
	return page, err
}

func (s *Service) BuyerReports(ctx context.Context, in sanction.BuyerReportListInput) (sanction.ReportPage, error) {
	if err := sanction.Positive(in.BuyerID); err != nil {
		return sanction.ReportPage{}, err
	}
	size, err := pageSize(in.PageSize)
	if err != nil {
		return sanction.ReportPage{}, err
	}
	params := store.BuyerReportsParams{BuyerID: in.BuyerID, PageSize: size + 1}
	if in.After != nil {
		params.AfterCreatedAt, params.AfterID = &in.After.CreatedAt, &in.After.ID
	}
	q := store.New(s.d.DB.Conn(ctx))
	rows, err := q.BuyerReports(ctx, params)
	if err != nil {
		return sanction.ReportPage{}, err
	}
	more := len(rows) > int(size)
	if more {
		rows = rows[:size]
	}
	ids := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	counts, err := q.SupplementCounts(ctx, ids)
	if err != nil {
		return sanction.ReportPage{}, err
	}
	byReport := make(map[uuid.UUID]int, len(counts))
	for _, c := range counts {
		byReport[c.ReportID] = int(c.SupplementCount)
	}
	page := sanction.ReportPage{Items: make([]sanction.Report, 0, len(rows))}
	for _, row := range rows {
		r := toReport(row)
		r.SupplementCount = byReport[row.ID]
		page.Items = append(page.Items, r)
	}
	if more {
		last := page.Items[size-1]
		page.Next = &sanction.ReportCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	return page, nil
}

func reportFilterCategories() []policy.Category {
	return slices.DeleteFunc(policy.Values(), policy.Category.Community)
}
