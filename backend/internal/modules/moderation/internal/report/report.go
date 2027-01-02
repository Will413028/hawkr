package report

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	moderationtext "github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/view"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const maxAttempts = 4

var errRetry = errors.New("moderation：並行競爭，重來")

type unreadableTarget struct{ error }

func (e unreadableTarget) Unwrap() error { return e.error }

type Reviews interface {
	ReviewForReport(ctx context.Context, id uuid.UUID, viewerBuyerID ids.BuyerID) (review.ReportedReview, error)
	LockReportEvidenceTarget(ctx context.Context, in review.ReportEvidenceInput) (review.EvidenceTarget, error)
	FreezeReportEvidence(ctx context.Context, target review.EvidenceTarget, caseID ids.CaseID) (review.EvidenceSnapshot, error)
}

type Chats interface {
	MessageForReport(ctx context.Context, messageID uuid.UUID, reporter im.Party, window int) (im.ReportedMessage, error)
	LockReportEvidenceTarget(ctx context.Context, in im.ReportEvidenceFreezeInput) (im.EvidenceTarget, error)
	FreezeReportEvidence(ctx context.Context, target im.EvidenceTarget, caseID ids.CaseID) (im.EvidenceSnapshot, error)
}

type Catalog interface {
	LockReportEvidenceTarget(ctx context.Context, in catalog.ReportEvidenceInput) (catalog.EvidenceTarget, error)
	FreezeReportEvidence(ctx context.Context, target catalog.EvidenceTarget, caseID ids.CaseID) (catalog.EvidenceSnapshot, error)
}

type Orders interface {
	ReportableOrder(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID, productID *ids.ProductID, orderNo string) error
}

type Deps struct {
	DB      *db.DB
	Catalog Catalog
	Orders  Orders
	Media   sanction.Media
	Events  *events.Bus
	Social  *social.Module
	Review  Reviews
	IM      Chats
	Seller  *seller.Module
	Buyer   *buyer.Module
	NewID   func() uuid.UUID
	Now     func() time.Time
}

type Service struct {
	d         Deps
	accountOf func(ctx context.Context, in model.SubmitInput) (ids.AccountID, error)
}

func New(d Deps) *Service {
	s := &Service{d: d}
	s.accountOf = s.reporterAccountID
	return s
}

func Validate(ctx context.Context, in model.SubmitInput) (model.SubmitInput, error) {
	l := uitext.LocaleFrom(ctx)
	if (!in.ReporterBuyerID.IsZero()) == (!in.ReporterStoreID.IsZero()) {
		fields := []string{"ReporterBuyerID", "ReporterStoreID"}
		return in, apperr.ForUser(apperr.KindInvalidInput, moderationtext.ReportReporterRequired(l)).On(fields...)
	}
	if !in.Target.Validate() || (!in.ReporterStoreID.IsZero() && in.Target.Kind != model.TargetChatMessage) {
		return in, apperr.ForUser(apperr.KindInvalidInput, moderationtext.ReportTargetInvalid(l)).On("Target")
	}
	if in.RequestID == nil {
		return in, apperr.ForUser(apperr.KindInvalidInput, moderationtext.ReportRequestIdRequired(l)).On("RequestID")
	}
	if !slices.Contains(policy.ReporterSelectableFor(contentkind.Kind(in.Target.Kind)), in.Category) {
		return in, apperr.ForUser(apperr.KindInvalidInput, moderationtext.ReportCategoryInvalid(l)).On("Category")
	}
	in.Description = trimtext.Trim(in.Description)
	if utf8.RuneCountInString(in.Description) > model.MaxDescriptionRunes {
		return in, apperr.ForUser(apperr.KindInvalidInput, moderationtext.ReportDescriptionTooLong(l, moderationtext.ReportDescriptionTooLongArgs{Max: model.MaxDescriptionRunes})).On("Description")
	}
	if in.Target.Kind.OwnsStoreReportFields() && in.Description == "" {
		return in, apperr.ForUser(apperr.KindInvalidInput, moderationtext.ReportDescriptionLength(l, moderationtext.ReportDescriptionLengthArgs{Max: model.MaxDescriptionRunes})).On("Description")
	}
	in.OrderNo = trimtext.Trim(in.OrderNo)
	if in.OrderNo != "" && !in.Target.Kind.OwnsStoreReportFields() {
		return in, apperr.ForUser(apperr.KindInvalidInput, moderationtext.ReportOrderNoNotAllowed(l)).On("OrderNo")
	}
	if utf8.RuneCountInString(in.OrderNo) > model.MaxOrderNoRunes {
		return in, apperr.ForUser(apperr.KindInvalidInput, moderationtext.ReportOrderNoTooLong(l, moderationtext.ReportOrderNoTooLongArgs{Max: model.MaxOrderNoRunes})).On("OrderNo")
	}
	if err := sanction.CheckEvidenceTokens(l, in.EvidenceTokens); err != nil {
		return in, err
	}
	return in, nil
}

func (s *Service) Submit(ctx context.Context, in model.SubmitInput) (model.SubmitResult, error) {
	in, err := Validate(ctx, in)
	if err != nil {
		return model.SubmitResult{}, err
	}
	for attempts := 0; attempts < maxAttempts; {
		var out model.SubmitResult
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			var err error
			out, err = s.attempt(ctx, in)
			return err
		})
		switch {
		case errors.Is(err, errRetry):
			attempts++
		default:
			return out, err
		}
	}
	return model.SubmitResult{}, fmt.Errorf("moderation：送出檢舉連續 %d 次遇到並行競爭", maxAttempts)
}

func (s *Service) reporterAccountID(ctx context.Context, in model.SubmitInput) (ids.AccountID, error) {
	if !in.ReporterStoreID.IsZero() {
		st, err := s.d.Seller.Store(ctx, in.ReporterStoreID)
		if err != nil {
			return ids.AccountID{}, err
		}
		return st.AccountID, nil
	}
	return s.d.Buyer.AccountIDByBuyerID(ctx, in.ReporterBuyerID)
}

func (s *Service) checkReporter(ctx context.Context, in model.SubmitInput) error {
	var err error
	if !in.ReporterStoreID.IsZero() {
		err = s.d.Seller.LockNotRetired(ctx, in.ReporterStoreID)
	} else {
		err = s.d.Buyer.RequireNotClosed(ctx, in.ReporterBuyerID)
	}
	if apperr.KindOf(err) == apperr.KindNotFound {
		return apperr.ForUser(apperr.KindNotFound, moderationtext.ReportReporterNotFound(uitext.LocaleFrom(ctx)))
	}
	return err
}

func (s *Service) attempt(ctx context.Context, in model.SubmitInput) (model.SubmitResult, error) {
	q := store.New(s.d.DB.Conn(ctx))
	hash := requestHash(in)
	first, err := q.ReportByRequest(ctx, store.ReportByRequestParams{ReporterBuyerID: buyerPtr(in), ReporterStoreID: storePtr(in), RequestID: *in.RequestID})
	switch {
	case err == nil:
		if !bytes.Equal(first.RequestHash, hash) {
			return model.SubmitResult{}, apperr.ForUser(apperr.KindInvalidInput, moderationtext.ReportRequestIdReused(uitext.LocaleFrom(ctx))).On("RequestID")
		}
		if err := s.checkReporter(ctx, in); err != nil {
			return model.SubmitResult{}, err
		}
		return s.result(ctx, q, first.ModerationReport, false, first.ModerationReportSubmission.Seq > 0)
	case !errors.Is(err, pgx.ErrNoRows):
		return model.SubmitResult{}, fmt.Errorf("moderation：查 request_id 的檢舉：%w", err)
	}
	existing, err := s.existingReport(ctx, q, in)
	switch {
	case in.ReportID != nil && (errors.Is(err, pgx.ErrNoRows) || (err == nil && existing.ID != *in.ReportID)):
		return model.SubmitResult{}, apperr.ForUser(apperr.KindFailedPrecondition, moderationtext.ReportSupplementClosed(uitext.LocaleFrom(ctx)))
	case err == nil:
		return s.supplement(ctx, q, in, existing, hash)
	case !errors.Is(err, pgx.ErrNoRows):
		return model.SubmitResult{}, fmt.Errorf("moderation：查既有的檢舉：%w", err)
	}
	return s.create(ctx, q, in, hash)
}

func (s *Service) existingReport(ctx context.Context, q *store.Queries, in model.SubmitInput) (store.ModerationReport, error) {
	return q.ExistingOpenReport(ctx, store.ExistingOpenReportParams{
		TargetKind: string(in.Target.Kind), ContentID: in.Target.ContentIDPtr(), BuyerID: in.Target.BuyerIDPtr(), StoreID: in.Target.StoreIDPtr(), ReporterBuyerID: buyerPtr(in), ReporterStoreID: storePtr(in),
	})
}

func (s *Service) recorded(ctx context.Context, q *store.Queries, in model.SubmitInput) (bool, error) {
	_, err := q.ReportByRequest(ctx, store.ReportByRequestParams{ReporterBuyerID: buyerPtr(in), ReporterStoreID: storePtr(in), RequestID: *in.RequestID})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("moderation：查 request_id 的檢舉：%w", err)
	}
	return true, nil
}

func (s *Service) CountsTowardReportLimit(ctx context.Context, in model.SubmitInput) (bool, error) {
	in, err := Validate(ctx, in)
	if err != nil {
		return false, err
	}
	q := store.New(s.d.DB.Conn(ctx))
	recorded, err := s.recorded(ctx, q, in)
	if err != nil || recorded {
		return false, err
	}
	report, err := s.existingReport(ctx, q, in)
	if errors.Is(err, pgx.ErrNoRows) {
		return in.ReportID == nil && in.Target.Kind.OwnsStoreReportFields(), nil
	}
	if err != nil {
		return false, fmt.Errorf("moderation：查既有的檢舉：%w", err)
	}
	if in.ReportID != nil && report.ID != *in.ReportID {
		return false, nil
	}
	last, err := q.LastSubmissionSeq(ctx, report.ID)
	if err != nil {
		return false, fmt.Errorf("moderation：讀取檢舉的補充：%w", err)
	}
	return last < model.MaxSupplements, nil
}

func (s *Service) replayFirst(ctx context.Context, q *store.Queries, in model.SubmitInput) error {
	recorded, err := s.recorded(ctx, q, in)
	if err == nil && recorded {
		return errRetry
	}
	return err
}

func (s *Service) create(ctx context.Context, q *store.Queries, in model.SubmitInput, hash []byte) (model.SubmitResult, error) {
	now := s.d.Now().UTC()
	if err := s.checkQuota(ctx, q, in, now); err != nil {
		if replay := s.replayFirst(ctx, q, in); replay != nil {
			return model.SubmitResult{}, replay
		}
		return model.SubmitResult{}, err
	}
	attachments, err := s.confirmAttachments(ctx, q, in)
	if err != nil {
		return model.SubmitResult{}, err
	}
	if err := s.checkReporter(ctx, in); err != nil {
		return model.SubmitResult{}, err
	}
	reportID := ids.New[ids.ReportID](s.d.NewID)
	var c store.ModerationCase
	var created bool
	capture := func(ctx context.Context, subject social.Actor) (ids.CaseID, error) {
		var err error
		c, created, err = s.openCase(ctx, q, in, subject, now)
		if err != nil {
			return ids.CaseID{}, err
		}
		if err := s.replayFirst(ctx, q, in); err != nil {
			return ids.CaseID{}, err
		}
		if _, err := s.bump(ctx, q, in, now); errors.Is(err, pgx.ErrNoRows) {
			return ids.CaseID{}, s.quotaExceeded(ctx, now)
		} else if err != nil {
			return ids.CaseID{}, fmt.Errorf("moderation：計每日檢舉數：%w", err)
		}
		return c.ID, nil
	}
	ownerKind, evidenceSnapshotID, names, err := s.freezeEvidence(ctx, in, now, capture)
	if err != nil {
		return model.SubmitResult{}, err
	}
	if err := s.checkOrder(ctx, in, c.SubjectStoreID); err != nil {
		return model.SubmitResult{}, err
	}
	if !created {
		if c, err = s.applySubmission(ctx, q, c, in.Category, now); err != nil {
			return model.SubmitResult{}, err
		}
	}
	row, err := q.InsertReport(ctx, store.InsertReportParams{
		ID: reportID, CaseID: c.ID, ReporterBuyerID: buyerPtr(in), ReporterStoreID: storePtr(in), CreatedAt: now,
		ProductName: names.product, StoreName: names.store,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.SubmitResult{}, errRetry
	}
	if err != nil {
		return model.SubmitResult{}, fmt.Errorf("moderation：寫入檢舉：%w", err)
	}
	owner := string(ownerKind)
	if err := s.addSubmission(ctx, q, in, row, c.ID, 0, &owner, &evidenceSnapshotID, attachments, hash, now); err != nil {
		return model.SubmitResult{}, err
	}
	return s.result(ctx, q, row, true, false)
}

func (s *Service) supplement(ctx context.Context, q *store.Queries, in model.SubmitInput, report store.ModerationReport, hash []byte) (model.SubmitResult, error) {
	now := s.d.Now().UTC()
	attachments, err := s.confirmAttachments(ctx, q, in)
	if err != nil {
		return model.SubmitResult{}, err
	}
	if err := s.checkReporter(ctx, in); err != nil {
		return model.SubmitResult{}, err
	}
	var c store.ModerationCase
	var locked bool
	var seq int16
	lockCase := func(ctx context.Context) (ids.CaseID, error) {
		var err error
		c, err = s.lockOpenCase(ctx, q, in.Target)
		if err != nil {
			return ids.CaseID{}, err
		}
		if c.ID != report.CaseID {
			return ids.CaseID{}, errRetry
		}
		if err := s.replayFirst(ctx, q, in); err != nil {
			return ids.CaseID{}, err
		}
		if seq, err = s.nextSeq(ctx, q, report.ID); err != nil {
			return ids.CaseID{}, err
		}
		locked = true
		return c.ID, nil
	}
	var ownerKind *string
	var snapshotID *uuid.UUID
	kind, id, _, err := s.freezeEvidence(ctx, in, now, func(ctx context.Context, _ social.Actor) (ids.CaseID, error) { return lockCase(ctx) })
	var unreadable unreadableTarget
	switch {
	case err == nil:
		owner := string(kind)
		ownerKind, snapshotID = &owner, &id
	case !errors.As(err, &unreadable):
		return model.SubmitResult{}, err
	}
	if !locked {
		if _, err := lockCase(ctx); err != nil {
			return model.SubmitResult{}, err
		}
	}
	if ownerKind == nil && len(attachments) > 0 {
		return model.SubmitResult{}, apperr.ForUser(apperr.KindFailedPrecondition, moderationtext.ReportAttachmentsNeedTarget(uitext.LocaleFrom(ctx))).On("EvidenceTokens")
	}
	if err := s.checkAttachmentLimit(ctx, q, report.ID, len(attachments)); err != nil {
		return model.SubmitResult{}, err
	}
	if err := s.checkOrder(ctx, in, c.SubjectStoreID); err != nil {
		return model.SubmitResult{}, err
	}
	if c, err = s.applySubmission(ctx, q, c, in.Category, now); err != nil {
		return model.SubmitResult{}, err
	}
	if err := q.ClearReportMarkOfKind(ctx, store.ClearReportMarkOfKindParams{ID: report.ID, Mark: string(model.MarkInsufficient)}); err != nil {
		return model.SubmitResult{}, fmt.Errorf("moderation：清除內容不足標記：%w", err)
	}
	report.Mark, report.MarkedAt, report.MarkedByAdminID = clearedMark(report)
	if err := s.addSubmission(ctx, q, in, report, c.ID, seq, ownerKind, snapshotID, attachments, hash, now); err != nil {
		return model.SubmitResult{}, err
	}
	return s.result(ctx, q, report, false, true)
}

func clearedMark(r store.ModerationReport) (*string, *time.Time, *ids.AdminID) {
	if r.Mark != nil && model.ReportMark(*r.Mark) == model.MarkInsufficient {
		return nil, nil, nil
	}
	return r.Mark, r.MarkedAt, r.MarkedByAdminID
}

func (s *Service) nextSeq(ctx context.Context, q *store.Queries, reportID ids.ReportID) (int16, error) {
	last, err := q.LastSubmissionSeq(ctx, reportID)
	if err != nil {
		return 0, fmt.Errorf("moderation：讀取檢舉的補充：%w", err)
	}
	if last >= model.MaxSupplements {
		return 0, apperr.ForUser(apperr.KindFailedPrecondition, moderationtext.ReportSupplementLimit(uitext.LocaleFrom(ctx), moderationtext.ReportSupplementLimitArgs{Max: model.MaxSupplements}))
	}
	return last + 1, nil
}

func (s *Service) applySubmission(ctx context.Context, q *store.Queries, c store.ModerationCase, category policy.Category, now time.Time) (store.ModerationCase, error) {
	clock, err := model.Clock{Severity: policy.Severity(c.Severity), SeveritySetAt: c.SeveritySetAt, DueAt: c.DueAt, PausedAt: c.PausedAt}.Submitted(category, now)
	if err != nil {
		return store.ModerationCase{}, err
	}
	row, err := q.ApplySubmission(ctx, store.ApplySubmissionParams{ID: c.ID, Severity: string(clock.Severity), DueAt: clock.DueAt, PausedAt: clock.PausedAt})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.ModerationCase{}, errRetry
	}
	if err != nil {
		return store.ModerationCase{}, fmt.Errorf("moderation：掛進案件 %s：%w", c.ID, err)
	}
	return row, nil
}

func (s *Service) addSubmission(ctx context.Context, q *store.Queries, in model.SubmitInput, report store.ModerationReport, caseID ids.CaseID, seq int16,
	ownerKind *string, snapshotID *uuid.UUID, attachments []sanction.Evidence, hash []byte, now time.Time,
) error {
	var desc, orderNo *string
	if in.Description != "" {
		desc = &in.Description
	}
	if in.OrderNo != "" {
		orderNo = &in.OrderNo
	}
	if _, err := q.InsertSubmission(ctx, store.InsertSubmissionParams{
		ReportID: report.ID, Seq: seq, Category: string(in.Category), Description: desc, OrderNo: orderNo,
		EvidenceOwnerKind: ownerKind, EvidenceSnapshotID: snapshotID, CreatedAt: now,
	}); err != nil {
		return fmt.Errorf("moderation：寫入檢舉的送出內容：%w", err)
	}
	for position, a := range attachments {
		if err := q.InsertSubmissionEvidence(ctx, store.InsertSubmissionEvidenceParams{
			ReportID: report.ID, SubmissionSeq: seq, Position: int16(position), AssetID: &a.AssetID, ObjectKey: &a.ObjectKey, //nolint:gosec // 位置最多 MaxEvidence
		}); err != nil {
			return fmt.Errorf("moderation：寫入檢舉附件：%w", err)
		}
	}
	if err := s.recordRequest(ctx, q, in, report.ID, seq, hash); err != nil {
		return err
	}
	return events.Publish(ctx, s.d.Events, model.ReportReceived{
		EventID: s.d.NewID(), OccurredAt: now, ReportID: report.ID, SubmissionSeq: int32(seq), CaseID: caseID, Target: in.Target,
		ReporterBuyerID: in.ReporterBuyerID, ReporterStoreID: in.ReporterStoreID, Category: in.Category,
	})
}

func (s *Service) result(ctx context.Context, q *store.Queries, r store.ModerationReport, created, supplemented bool) (model.SubmitResult, error) {
	row, err := q.GetCase(ctx, r.CaseID)
	if err != nil {
		return model.SubmitResult{}, fmt.Errorf("moderation：讀取案件 %s：%w", r.CaseID, err)
	}
	submissions, err := q.SubmissionsOfReports(ctx, []uuid.UUID{r.ID.UUID()})
	if err != nil {
		return model.SubmitResult{}, fmt.Errorf("moderation：讀取檢舉 %s 的送出內容：%w", r.ID, err)
	}
	return model.SubmitResult{Report: view.Report(r, submissions, row.Decision), Case: view.Case(row), Created: created, Supplemented: supplemented}, nil
}

func (s *Service) confirmAttachments(ctx context.Context, q *store.Queries, in model.SubmitInput) ([]sanction.Evidence, error) {
	if len(in.EvidenceTokens) == 0 {
		return nil, nil
	}
	accountID, err := s.accountOf(ctx, in)
	if err != nil {
		return nil, err
	}
	attachments, err := sanction.ConfirmEvidence(ctx, s.d.Media, media.Uploader{AccountID: accountID}, in.EvidenceTokens)
	if err != nil {
		if replay := s.replayFirst(ctx, q, in); replay != nil {
			return nil, replay
		}
		return nil, err
	}
	return attachments, nil
}

func (s *Service) checkAttachmentLimit(ctx context.Context, q *store.Queries, reportID ids.ReportID, adding int) error {
	if adding == 0 {
		return nil
	}
	if _, err := q.LockContentReport(ctx, reportID); err != nil {
		return fmt.Errorf("moderation：鎖檢舉 %s：%w", reportID, err)
	}
	count, err := q.CountReportAttachments(ctx, reportID)
	if err != nil {
		return fmt.Errorf("moderation：計算檢舉 %s 的附件：%w", reportID, err)
	}
	if count+int64(adding) > model.MaxReportAttachments {
		return apperr.ForUser(apperr.KindFailedPrecondition, moderationtext.ReportAttachmentLimit(uitext.LocaleFrom(ctx), moderationtext.ReportAttachmentLimitArgs{Max: model.MaxReportAttachments})).On("EvidenceTokens")
	}
	return nil
}

func (s *Service) checkOrder(ctx context.Context, in model.SubmitInput, storeID *ids.StoreID) error {
	if in.OrderNo == "" {
		return nil
	}
	if storeID == nil {
		return fmt.Errorf("moderation：%s 的案件沒有被檢舉的店家", in.Target.Kind)
	}
	var productID *ids.ProductID
	if id, ok := (contentkind.ContentRef{Kind: contentkind.Kind(in.Target.Kind), ID: in.Target.ContentID}).Product(); ok {
		productID = &id
	}
	return s.d.Orders.ReportableOrder(ctx, in.ReporterBuyerID, *storeID, productID, in.OrderNo)
}

func (s *Service) checkQuota(ctx context.Context, q *store.Queries, in model.SubmitInput, now time.Time) error {
	var count int32
	var err error
	if !in.ReporterStoreID.IsZero() {
		count, err = q.StoreDailyCount(ctx, store.StoreDailyCountParams{ReporterStoreID: &in.ReporterStoreID, Day: twtime.Day(now)})
	} else {
		count, err = q.BuyerDailyCount(ctx, store.BuyerDailyCountParams{ReporterBuyerID: &in.ReporterBuyerID, Day: twtime.Day(now)})
	}
	if err != nil {
		return fmt.Errorf("moderation：查每日檢舉額度：%w", err)
	}
	if count >= model.DailyReportLimit {
		return s.quotaExceeded(ctx, now)
	}
	return nil
}

func (s *Service) quotaExceeded(ctx context.Context, now time.Time) error {
	return apperr.ForUser(apperr.KindResourceExhausted, moderationtext.ReportDailyLimit(uitext.LocaleFrom(ctx), moderationtext.ReportDailyLimitArgs{Max: model.DailyReportLimit})).WithRetryAfter(twtime.Midnight(now).AddDate(0, 0, 1).Sub(now))
}

func buyerPtr(in model.SubmitInput) *ids.BuyerID {
	if !in.ReporterBuyerID.IsZero() {
		return &in.ReporterBuyerID
	}
	return nil
}

func storePtr(in model.SubmitInput) *ids.StoreID {
	if !in.ReporterStoreID.IsZero() {
		return &in.ReporterStoreID
	}
	return nil
}

func (s *Service) bump(ctx context.Context, q *store.Queries, in model.SubmitInput, now time.Time) (int32, error) {
	if !in.ReporterStoreID.IsZero() {
		return q.BumpStoreDailyCount(ctx, store.BumpStoreDailyCountParams{ReporterStoreID: &in.ReporterStoreID, Day: twtime.Day(now), DailyLimit: model.DailyReportLimit})
	}
	return q.BumpDailyCount(ctx, store.BumpDailyCountParams{ReporterBuyerID: &in.ReporterBuyerID, Day: twtime.Day(now), DailyLimit: model.DailyReportLimit})
}

func (s *Service) recordRequest(ctx context.Context, q *store.Queries, in model.SubmitInput, reportID ids.ReportID, seq int16, hash []byte) error {
	n, err := q.InsertReportRequest(ctx, store.InsertReportRequestParams{ReporterBuyerID: buyerPtr(in), ReporterStoreID: storePtr(in), RequestID: *in.RequestID, ReportID: reportID, SubmissionSeq: seq, RequestHash: hash})
	if err != nil {
		return fmt.Errorf("moderation：記下 request_id：%w", err)
	}
	if n == 0 {
		return errRetry
	}
	return nil
}

func requestHash(in model.SubmitInput) []byte {
	id := in.Target.ContentID.String()
	switch in.Target.Kind {
	case model.TargetBuyer:
		id = fmt.Sprint(in.Target.BuyerID)
	case model.TargetStore:
		id = fmt.Sprint(in.Target.StoreID)
	case model.TargetPost, model.TargetComment, model.TargetForumEntry, model.TargetReview, model.TargetChatMessage, model.TargetReviewReply, model.TargetProduct:
	}
	parts := []string{"report", string(in.Target.Kind), id, string(in.Category), in.Description, in.OrderNo}
	return idempotency.Hash(append(parts, in.EvidenceTokens...)...)
}

func (s *Service) MyReports(ctx context.Context, buyerID ids.BuyerID, after *model.ReportCursor, size int32) (model.ReportPage, error) {
	size, err := pagination.PageSize(size, model.DefaultPageSize, model.MaxPageSize)
	if err != nil {
		return model.ReportPage{}, err
	}
	at, id := after.Key()
	rows, err := store.New(s.d.DB.Conn(ctx)).ListReportsOfReporter(ctx, store.ListReportsOfReporterParams{
		ReporterBuyerID: &buyerID, AfterCreated: at, AfterID: id.UUID(), MaxRows: size + 1,
	})
	if err != nil {
		return model.ReportPage{}, fmt.Errorf("moderation：列出我的檢舉：%w", err)
	}
	rows, more := model.TrimPage(rows, size)
	items := make([]model.ReportItem, len(rows))
	for i, r := range rows {
		items[i] = reportItem(r.ModerationReport, r.ModerationReportSubmission, r.TargetKind, r.ContentID, r.SubjectBuyerID, r.SubjectStoreID, r.Decision, r.DecisionNote, r.ClosedAt)
	}
	return reportPage(items, rows, more, func(r store.ListReportsOfReporterRow) store.ModerationReport { return r.ModerationReport }), nil
}

func (s *Service) MyReport(ctx context.Context, buyerID ids.BuyerID, id ids.ReportID) (model.MyReport, error) {
	var out model.MyReport
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		row, err := q.ReportOfReporter(ctx, store.ReportOfReporterParams{ID: id, ReporterBuyerID: &buyerID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, moderationtext.ReportMyNotFound(uitext.LocaleFrom(ctx)))
		}
		if err != nil {
			return fmt.Errorf("moderation：讀取我的檢舉 %s：%w", id, err)
		}
		submissions, err := q.SubmissionsOfReports(ctx, []uuid.UUID{id.UUID()})
		if err != nil {
			return fmt.Errorf("moderation：讀取檢舉 %s 的送出內容：%w", id, err)
		}
		counts, err := q.AttachmentCountsOfReport(ctx, id)
		if err != nil {
			return fmt.Errorf("moderation：讀取檢舉 %s 的附件：%w", id, err)
		}
		item := reportItem(row.ModerationReport, submissions[0], row.TargetKind, row.ContentID, row.SubjectBuyerID, row.SubjectStoreID, row.Decision, row.DecisionNote, row.ClosedAt)
		item.Report = view.Report(row.ModerationReport, submissions, row.Decision)
		out = model.MyReport{Item: item, EvidenceCounts: make(map[int32]int32, len(counts)), CanSupplement: row.ClosedAt == nil && submissions[len(submissions)-1].Seq < model.MaxSupplements}
		for _, c := range counts {
			out.EvidenceCounts[int32(c.SubmissionSeq)] = c.Files
		}
		return nil
	})
	return out, err
}

func (s *Service) MyStoreReports(ctx context.Context, storeID ids.StoreID, after *model.ReportCursor, size int32) (model.ReportPage, error) {
	size, err := pagination.PageSize(size, model.DefaultPageSize, model.MaxPageSize)
	if err != nil {
		return model.ReportPage{}, err
	}
	at, id := after.Key()
	rows, err := store.New(s.d.DB.Conn(ctx)).ListReportsOfStoreReporter(ctx, store.ListReportsOfStoreReporterParams{
		ReporterStoreID: &storeID, AfterCreated: at, AfterID: id.UUID(), MaxRows: size + 1,
	})
	if err != nil {
		return model.ReportPage{}, fmt.Errorf("moderation：列出店家的檢舉：%w", err)
	}
	rows, more := model.TrimPage(rows, size)
	items := make([]model.ReportItem, len(rows))
	for i, r := range rows {
		items[i] = reportItem(r.ModerationReport, r.ModerationReportSubmission, r.TargetKind, r.ContentID, r.SubjectBuyerID, r.SubjectStoreID, r.Decision, r.DecisionNote, r.ClosedAt)
	}
	return reportPage(items, rows, more, func(r store.ListReportsOfStoreReporterRow) store.ModerationReport { return r.ModerationReport }), nil
}

func reportItem(r store.ModerationReport, first store.ModerationReportSubmission, targetKind string, contentID *uuid.UUID, buyerID *ids.BuyerID, storeID *ids.StoreID, decision, decisionNote *string, closedAt *time.Time) model.ReportItem {
	t := model.Target{Kind: model.TargetKind(targetKind)}
	if contentID != nil {
		t.ContentID = *contentID
	}
	if t.Kind == model.TargetStore && storeID != nil {
		t.StoreID = *storeID
	}
	if t.Kind == model.TargetBuyer && buyerID != nil {
		t.BuyerID = *buyerID
	}
	return model.ReportItem{
		Report: view.Report(r, []store.ModerationReportSubmission{first}, decision), Target: t, ClosedAt: closedAt,
		ProductName: deref(r.ProductName), StoreName: deref(r.StoreName), DecisionNote: deref(decisionNote),
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func reportPage[R any](items []model.ReportItem, rows []R, more bool, report func(R) store.ModerationReport) model.ReportPage {
	out := model.ReportPage{Items: items}
	if more {
		last := report(rows[len(rows)-1])
		out.Next = &model.ReportCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	return out
}

func (s *Service) openCase(ctx context.Context, q *store.Queries, in model.SubmitInput, subject social.Actor, now time.Time) (row store.ModerationCase, created bool, err error) {
	clock, err := model.OpenClock(in.Category, now)
	if err != nil {
		return store.ModerationCase{}, false, err
	}
	t := in.Target
	var subjectBuyer *ids.BuyerID
	var subjectStore *ids.StoreID
	switch subject.Kind {
	case social.ActorBuyer:
		if id, ok := subject.Buyer(); ok {
			subjectBuyer = &id
		}
	case social.ActorStore:
		if id, ok := subject.Store(); ok {
			subjectStore = &id
		}
	default:
		return store.ModerationCase{}, false, fmt.Errorf("moderation：案件的被檢舉方種類 %q 不認得", subject.Kind)
	}
	switch t.Kind {
	case model.TargetStore:
		row, err = q.InsertStoreCase(ctx, store.InsertStoreCaseParams{ID: ids.New[ids.CaseID](s.d.NewID), StoreID: subjectStore, Severity: string(clock.Severity), DueAt: clock.DueAt, OpenedAt: now})
	case model.TargetBuyer:
		row, err = q.InsertBuyerCase(ctx, store.InsertBuyerCaseParams{ID: ids.New[ids.CaseID](s.d.NewID), BuyerID: subjectBuyer, Severity: string(clock.Severity), DueAt: clock.DueAt, OpenedAt: now})
	case model.TargetPost, model.TargetComment, model.TargetForumEntry, model.TargetReview, model.TargetChatMessage, model.TargetReviewReply, model.TargetProduct:
		row, err = q.InsertContentCase(ctx, store.InsertContentCaseParams{
			ID: ids.New[ids.CaseID](s.d.NewID), TargetKind: string(t.Kind), ContentID: &t.ContentID, SubjectBuyerID: subjectBuyer, SubjectStoreID: subjectStore,
			Severity: string(clock.Severity), DueAt: clock.DueAt, OpenedAt: now,
		})
	}
	if err == nil {
		return row, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return store.ModerationCase{}, false, fmt.Errorf("moderation：開案：%w", err)
	}
	row, err = s.lockOpenCase(ctx, q, t)
	return row, false, err
}

func (s *Service) lockOpenCase(ctx context.Context, q *store.Queries, t model.Target) (store.ModerationCase, error) {
	row, err := q.OpenCaseByTarget(ctx, store.OpenCaseByTargetParams{TargetKind: string(t.Kind), ContentID: t.ContentIDPtr(), BuyerID: t.BuyerIDPtr(), StoreID: t.StoreIDPtr()})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.ModerationCase{}, errRetry
	}
	if err != nil {
		return store.ModerationCase{}, fmt.Errorf("moderation：讀進行中的案件：%w", err)
	}
	return row, nil
}

type subjectNames struct {
	product, store *string
}

func (s *Service) freezeEvidence(ctx context.Context, in model.SubmitInput, now time.Time, capture func(context.Context, social.Actor) (ids.CaseID, error)) (model.EvidenceOwner, uuid.UUID, subjectNames, error) {
	accountID, err := s.accountOf(ctx, in)
	if err != nil {
		return "", uuid.Nil(), subjectNames{}, err
	}
	missing := func() (model.EvidenceOwner, uuid.UUID, subjectNames, error) {
		return "", uuid.Nil(), subjectNames{}, unreadableTarget{apperr.ForUser(apperr.KindNotFound, moderationtext.ReportContentNotFound(uitext.LocaleFrom(ctx)))}
	}
	switch in.Target.Kind {
	case model.TargetBuyer:
		same, err := s.sameAccount(ctx, in, social.BuyerActor(in.Target.BuyerID))
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, err
		}
		if same {
			return "", uuid.Nil(), subjectNames{}, apperr.ForUser(apperr.KindInvalidInput, moderationtext.ReportSelfBuyer(uitext.LocaleFrom(ctx))).On("Target")
		}
		target, err := s.d.Buyer.LockReportEvidenceTarget(ctx, buyer.EvidenceFreezeInput{BuyerID: in.Target.BuyerID, AccountID: accountID, CapturedAt: now})
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, buyerEvidenceError(ctx, err)
		}
		caseID, err := capture(ctx, social.BuyerActor(in.Target.BuyerID))
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, buyerEvidenceError(ctx, err)
		}
		snap, err := s.d.Buyer.FreezeReportEvidence(ctx, target, caseID)
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, buyerEvidenceError(ctx, err)
		}
		return model.EvidenceBuyer, snap.ID, subjectNames{}, nil
	case model.TargetPost, model.TargetComment, model.TargetForumEntry:
		target, err := s.d.Social.LockReportEvidenceTarget(ctx, social.ReportEvidenceInput{
			Ref: social.EvidenceRef{Kind: contentkind.Kind(in.Target.Kind), ID: in.Target.ContentID}, AccountID: accountID, CapturedAt: now,
		})
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, reportEvidenceError(ctx, err)
		}
		owner, err := s.d.Social.ContentOwner(ctx, social.Target{Kind: social.TargetKind(in.Target.Kind), ID: in.Target.ContentID})
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, reportEvidenceError(ctx, err)
		}
		if !owner.Exists {
			return missing()
		}
		if err := s.notSelf(ctx, in, owner.Author); err != nil {
			return "", uuid.Nil(), subjectNames{}, err
		}
		caseID, err := capture(ctx, owner.Author)
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, reportEvidenceError(ctx, err)
		}
		snap, err := s.d.Social.FreezeReportEvidence(ctx, target, caseID)
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, reportEvidenceError(ctx, err)
		}
		return model.EvidenceSocial, snap.ID, subjectNames{}, nil
	case model.TargetReview, model.TargetReviewReply:
		reported, err := s.d.Review.ReviewForReport(ctx, in.Target.ContentID, in.ReporterBuyerID)
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, contentNotFound(ctx, err)
		}
		kind := contentkind.Kind("REVIEW")
		subject := social.BuyerActor(reported.BuyerID)
		if in.Target.Kind == model.TargetReview {
			if err := s.notSelf(ctx, in, subject); err != nil {
				return "", uuid.Nil(), subjectNames{}, err
			}
		} else {
			if reported.Reply == nil {
				return missing()
			}
			kind = contentkind.ReviewReply
			subject = social.StoreActor(reported.StoreID)
			if err := s.notSelf(ctx, in, subject); err != nil {
				return "", uuid.Nil(), subjectNames{}, err
			}
		}
		target, err := s.d.Review.LockReportEvidenceTarget(ctx, review.ReportEvidenceInput{AccountID: accountID, CapturedAt: now, Ref: review.EvidenceRef{Kind: kind, ID: in.Target.ContentID}})
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, reportEvidenceError(ctx, err)
		}
		caseID, err := capture(ctx, subject)
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, reportEvidenceError(ctx, err)
		}
		snap, err := s.d.Review.FreezeReportEvidence(ctx, target, caseID)
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, reportEvidenceError(ctx, err)
		}
		return model.EvidenceReview, snap.ID, subjectNames{}, nil
	case model.TargetChatMessage:
		party := im.Party{Kind: im.PartyBuyer, BuyerID: in.ReporterBuyerID}
		if !in.ReporterStoreID.IsZero() {
			st, err := s.d.Seller.Store(ctx, in.ReporterStoreID)
			if err != nil {
				return "", uuid.Nil(), subjectNames{}, contentNotFound(ctx, err)
			}
			party = im.Party{Kind: im.PartyStore, Store: &st}
		}
		reported, err := s.d.IM.MessageForReport(ctx, in.Target.ContentID, party, model.ChatContextWindow)
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, contentNotFound(ctx, err)
		}
		author := social.Actor{Kind: social.ActorBuyer, ID: reported.Message.SenderID}
		if reported.Message.SenderKind == im.PartyStore {
			author.Kind = social.ActorStore
		}
		if err := s.notSelf(ctx, in, author); err != nil {
			return "", uuid.Nil(), subjectNames{}, err
		}
		target, err := s.d.IM.LockReportEvidenceTarget(ctx, im.ReportEvidenceFreezeInput{
			MessageID: in.Target.ContentID, AccountID: accountID, CapturedAt: now, Reporter: party, Window: model.ChatContextWindow,
		})
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, reportEvidenceError(ctx, err)
		}
		caseID, err := capture(ctx, author)
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, reportEvidenceError(ctx, err)
		}
		snap, err := s.d.IM.FreezeReportEvidence(ctx, target, caseID)
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, reportEvidenceError(ctx, err)
		}
		return model.EvidenceIM, snap.ID, subjectNames{}, nil
	case model.TargetStore:
		target, err := s.d.Seller.LockReportEvidenceTarget(ctx, seller.EvidenceFreezeInput{StoreID: in.Target.StoreID, AccountID: accountID, CapturedAt: now})
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, reportEvidenceError(ctx, err)
		}
		subject := social.StoreActor(in.Target.StoreID)
		same, err := s.sameAccount(ctx, in, subject)
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, err
		}
		if same {
			return "", uuid.Nil(), subjectNames{}, apperr.ForUser(apperr.KindInvalidInput, moderationtext.ReportOwnStore(uitext.LocaleFrom(ctx))).On("Target")
		}
		caseID, err := capture(ctx, subject)
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, reportEvidenceError(ctx, err)
		}
		snap, err := s.d.Seller.FreezeReportEvidence(ctx, target, caseID)
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, reportEvidenceError(ctx, err)
		}
		return model.EvidenceSeller, snap.ID, subjectNames{store: &snap.Content.StoreName}, nil
	case model.TargetProduct:
		productID, ok := (contentkind.ContentRef{Kind: contentkind.Kind(in.Target.Kind), ID: in.Target.ContentID}).Product()
		if !ok {
			return "", uuid.Nil(), subjectNames{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "moderation: report target is not a product")
		}
		target, err := s.d.Catalog.LockReportEvidenceTarget(ctx, catalog.ReportEvidenceInput{ProductID: productID, AccountID: accountID, CapturedAt: now})
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, reportEvidenceError(ctx, err)
		}
		subject := social.StoreActor(target.StoreID())
		if err := s.notSelf(ctx, in, subject); err != nil {
			return "", uuid.Nil(), subjectNames{}, err
		}
		caseID, err := capture(ctx, subject)
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, reportEvidenceError(ctx, err)
		}
		snap, err := s.d.Catalog.FreezeReportEvidence(ctx, target, caseID)
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, reportEvidenceError(ctx, err)
		}
		storeID, _ := subject.Store()
		reportedStore, err := s.d.Seller.Store(ctx, storeID)
		if err != nil {
			return "", uuid.Nil(), subjectNames{}, contentNotFound(ctx, err)
		}
		return model.EvidenceCatalog, snap.ID, subjectNames{product: &snap.Content.Title, store: &reportedStore.StoreName}, nil
	default:
		return "", uuid.Nil(), subjectNames{}, apperr.ForUser(apperr.KindInvalidInput, moderationtext.ReportTargetInvalid(uitext.LocaleFrom(ctx))).On("Target")
	}
}

func buyerEvidenceError(ctx context.Context, err error) error {
	var image *buyer.EvidenceImageUnavailableError
	if errors.As(err, &image) {
		return apperr.ForUser(apperr.KindNotFound, moderationtext.ReportContentNotFound(uitext.LocaleFrom(ctx)))
	}
	if apperr.KindOf(err) == apperr.KindNotFound {
		return unreadableTarget{apperr.ForUser(apperr.KindNotFound, moderationtext.ReportBuyerNotFound(uitext.LocaleFrom(ctx)))}
	}
	return err
}

func reportEvidenceError(ctx context.Context, err error) error {
	var socialImage *social.EvidenceImageUnavailableError
	var imImage *im.EvidenceImageUnavailableError
	var buyerImage *buyer.EvidenceImageUnavailableError
	var sellerImage *seller.EvidenceImageUnavailableError
	var catalogImage *catalog.EvidenceImageUnavailableError
	if errors.As(err, &socialImage) || errors.As(err, &imImage) || errors.As(err, &buyerImage) || errors.As(err, &sellerImage) || errors.As(err, &catalogImage) {
		return apperr.ForUser(apperr.KindNotFound, moderationtext.ReportContentNotFound(uitext.LocaleFrom(ctx)))
	}
	return contentNotFound(ctx, err)
}

func (s *Service) notSelf(ctx context.Context, in model.SubmitInput, author social.Actor) error {
	same, err := s.sameAccount(ctx, in, author)
	if err != nil {
		return err
	}
	if same {
		return apperr.ForUser(apperr.KindInvalidInput, moderationtext.ReportSelfContent(uitext.LocaleFrom(ctx))).On("Target")
	}
	return nil
}

func contentNotFound(ctx context.Context, err error) error {
	if apperr.KindOf(err) == apperr.KindNotFound {
		return unreadableTarget{apperr.ForUser(apperr.KindNotFound, moderationtext.ReportContentNotFound(uitext.LocaleFrom(ctx)))}
	}
	return err
}

func (s *Service) sameAccount(ctx context.Context, in model.SubmitInput, author social.Actor) (bool, error) {
	reporter, err := s.accountOf(ctx, in)
	if err != nil {
		return false, err
	}
	buyerID, isBuyer := author.Buyer()
	storeID, isStore := author.Store()
	switch {
	case isBuyer:
		other, err := s.d.Buyer.AccountIDByBuyerID(ctx, buyerID)
		if apperr.KindOf(err) == apperr.KindNotFound {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return other == reporter, nil
	case isStore:
		st, err := s.d.Seller.Store(ctx, storeID)
		if apperr.KindOf(err) == apperr.KindNotFound {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return st.AccountID == reporter, nil
	}
	return false, nil
}
