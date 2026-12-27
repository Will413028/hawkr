package handle

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/buyermeasure"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/ledger"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/measure"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/retain"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/view"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const SourceRefPrefix = "moderation:case:"

type Reviews interface {
	Hide(ctx context.Context, in review.HideInput) (review.Hide, error)
	Restore(ctx context.Context, in review.RestoreInput) (review.Hide, error)
	EvidenceSnapshotsByIDs(ctx context.Context, ids []uuid.UUID) ([]review.EvidenceSnapshot, error)
}

type Chats interface {
	Hide(ctx context.Context, in im.HideInput) (im.Hide, error)
	Restore(ctx context.Context, in im.RestoreInput) (im.Hide, error)
	EvidenceSnapshotsByIDs(ctx context.Context, ids []uuid.UUID) ([]im.EvidenceSnapshot, error)
}

type Catalog interface {
	GetEvidenceSnapshot(ctx context.Context, snapshotID uuid.UUID) (catalog.EvidenceSnapshot, error)
}

type Buyers interface {
	AccountIDByBuyerID(ctx context.Context, buyerID int64) (int64, error)
}

type Deps struct {
	Catalog       Catalog
	Buyers        Buyers
	DB            *db.DB
	Events        *events.Bus
	Social        *social.Module
	Review        Reviews
	IM            Chats
	Seller        *seller.Module
	Measures      *measure.Service
	BuyerMeasures *buyermeasure.Service
	Retain        *retain.Retainer
	Audit         *adminaudit.Log
	Now           func() time.Time
	NewID         func() uuid.UUID
}

type Service struct {
	d Deps
}

func New(d Deps) *Service { return &Service{d: d} }

func Validate(in model.DecideInput) (model.DecideInput, error) {
	switch {
	case in.CaseID == uuid.UUID{}:
		return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideCaseRequired()).On("CaseID")
	case in.Version < 1:
		return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideVersionRequired()).On("Version")
	case in.Actor.AdminID <= 0:
		return in, errors.New("moderation：處理案件的 Actor.AdminID 不是正數，handler 沒有帶管理員")
	case in.Actor.Action == "":
		return in, errors.New("moderation：處理案件的 Actor.Action 空白，handler 沒有帶 procedure 名稱")
	}
	in.Text, in.Note = trimtext.Trim(in.Text), trimtext.Trim(in.Note)
	if utf8.RuneCountInString(in.Note) > model.MaxDecisionNoteRunes {
		return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideNoteTooLong(text.DecideNoteTooLongArgs{Max: model.MaxDecisionNoteRunes})).On("Note")
	}
	untouched := in.Category == "" && in.Severity == "" && in.Text == "" && in.EndsAt == nil && !in.UntilLifted && in.Submission == nil
	switch in.Decision {
	case model.DecisionNoViolation:
		if in.Action != "" || !untouched {
			return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideNoViolationShape()).On("Decision")
		}
	case model.DecisionViolation:
		if in.Action == "" {
			if !untouched {
				return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideActionShape()).On("Action")
			}
			return in, nil
		}
		return validateAction(in)
	default:
		return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideDecisionInvalid()).On("Decision")
	}
	return in, nil
}

func validateAction(in model.DecideInput) (model.DecideInput, error) {
	if !slices.Contains(model.Actions(), in.Action) {
		return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideActionInvalid()).On("Action")
	}
	if in.Action == model.ActionTakedown && !in.Category.Assessable() {
		return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideCategoryNotForAction()).On("Category")
	}
	if in.Action != model.ActionTakedown && !in.Action.BuyerContentCategoryAllowed(in.Category) {
		return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideCategoryNotForAction()).On("Category")
	}
	if in.Submission != nil && in.Action != model.ActionTakedown {
		return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideSubmissionNotForAction()).On("Submission")
	}
	if in.Text == "" {
		return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideReasonRequired()).On("Text")
	}
	if utf8.RuneCountInString(in.Text) > model.MaxTextRunes {
		return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideReasonTooLong(text.DecideReasonTooLongArgs{Max: model.MaxTextRunes})).On("Text")
	}
	if !slices.Contains(sanction.SeverityValues(), sanction.Severity(in.Severity)) {
		return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideSeverityInvalid()).On("Severity")
	}
	switch {
	case in.Action.HasPeriod():
		if (in.EndsAt != nil) == in.UntilLifted {
			return in, apperr.ForUser(apperr.KindInvalidInput, text.MeasureBuyerPeriodRequired()).On("EndsAt")
		}
	case in.EndsAt != nil || in.UntilLifted:
		return in, apperr.ForUser(apperr.KindInvalidInput, text.DecidePeriodNotAllowed()).On("EndsAt")
	}
	return in, nil
}

func (s *Service) Decide(ctx context.Context, in model.DecideInput) (model.CaseDetail, error) {
	in, err := Validate(in)
	if err != nil {
		return model.CaseDetail{}, err
	}
	var out model.CaseDetail
	var res applied
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		res = applied{lockCase: s.caseLock(q, in)}
		row, err := q.GetCase(ctx, in.CaseID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, text.CaseNotFound())
		}
		if err != nil {
			return fmt.Errorf("moderation：讀取案件 %s：%w", in.CaseID, err)
		}
		c := view.Case(row)
		if c.ClosedAt != nil {
			return apperr.DeveloperOnly(apperr.KindVersionConflict, "the case is already closed")
		}
		if in.Action != "" {
			if !in.Action.AllowedOn(c.Target.Kind) {
				return apperr.ForUser(apperr.KindInvalidInput, text.DecideActionNotForTarget()).On("Action")
			}
			var categoryAllowed bool
			if in.Action == model.ActionTakedown {
				categoryAllowed = in.Action.TakedownCategoryAllowed(in.Category, contentkind.Kind(c.Target.Kind))
			} else {
				categoryAllowed = in.Action.BuyerContentCategoryAllowed(in.Category)
			}
			if !categoryAllowed {
				return apperr.ForUser(apperr.KindInvalidInput, text.DecideCategoryNotForAction()).On("Category")
			}
			if c.Target.Kind.TakedownNeedsSubmission() && in.Submission == nil {
				return apperr.ForUser(apperr.KindInvalidInput, text.DecideSubmissionRequired()).On("Submission")
			}
			if !c.Target.Kind.TakedownNeedsSubmission() && in.Submission != nil {
				return apperr.ForUser(apperr.KindInvalidInput, text.DecideSubmissionNotForAction()).On("Submission")
			}
			if err := s.apply(ctx, q, c, in, &res); err != nil {
				return err
			}
		}
		if err := res.lockCase(ctx); err != nil {
			return err
		}
		now := s.d.Now().UTC()
		findings, measures, err := view.Records(ctx, q, c.ID, now)
		if err != nil {
			return err
		}
		if err := checkConclusion(in.Decision, findings, measures); err != nil {
			return err
		}
		if err := s.close(ctx, q, in, now); err != nil {
			return err
		}
		if err := s.publishClosed(ctx, c, in, findings, measures, now); err != nil {
			return err
		}
		if err := s.audit(ctx, c, in, res); err != nil {
			return err
		}
		if err := s.d.Retain.CasesSettled(ctx, []uuid.UUID{c.ID}, now); err != nil {
			return err
		}
		if out, err = view.Detail(ctx, q, in.CaseID); err != nil {
			return err
		}
		out.Findings, out.Measures = findings, measures
		return nil
	})
	return out, err
}

func checkConclusion(decision model.Decision, findings []model.CaseFinding, measures []model.CaseMeasure) error {
	if decision == model.DecisionNoViolation {
		for _, m := range measures {
			if m.Relation == model.RelationCreated && inEffect(m) {
				return apperr.ForUser(apperr.KindFailedPrecondition, text.DecideNoViolationHasMeasure()).On("Decision")
			}
		}
		return nil
	}
	if len(violationCategories(findings, measures)) == 0 {
		return apperr.ForUser(apperr.KindFailedPrecondition, text.DecideViolationNeedsRecord()).On("Decision")
	}
	return nil
}

func inEffect(m model.CaseMeasure) bool {
	return m.State != string(sanction.StateRevoked) && m.State != string(sanction.StateEnded)
}

func violationCategories(findings []model.CaseFinding, measures []model.CaseMeasure) []policy.Category {
	found := map[policy.Category]bool{}
	for _, f := range findings {
		if f.Enforced {
			found[f.Category] = true
		}
	}
	for _, m := range measures {
		if (m.Relation == model.RelationCreated || m.Relation == model.RelationReused) && inEffect(m) && m.Category != "" {
			found[m.Category] = true
		}
	}
	return slices.DeleteFunc(policy.Values(), func(c policy.Category) bool { return !found[c] })
}

func (s *Service) audit(ctx context.Context, c model.Case, in model.DecideInput, res applied) error {
	detail := map[string]any{"decision": string(in.Decision), "target_kind": string(c.Target.Kind), "version": in.Version}
	if in.Action != "" {
		detail["action"] = string(in.Action)
		detail["category"] = string(in.Category)
		detail["severity"] = in.Severity
		if in.Action == model.ActionTakedown {
			detail["store_id"] = res.storeID
		}
		if in.Submission != nil {
			detail["report_id"] = in.Submission.ReportID.String()
			detail["submission_seq"] = in.Submission.Seq
		}
		if res.measureID != nil {
			detail["measure_id"] = res.measureID.String()
		}
		if res.violationID != nil {
			detail["violation_id"] = res.violationID.String()
		}
	}
	return s.d.Audit.Record(ctx, adminaudit.Entry{
		Actor: in.Actor, TargetType: "moderation_case", TargetID: in.CaseID.String(), Detail: detail,
	})
}

func (s *Service) close(ctx context.Context, q *store.Queries, in model.DecideInput, now time.Time) error {
	p := store.CloseCaseParams{
		ID: in.CaseID, Version: in.Version, Decision: ptr(string(in.Decision)), AdminID: &in.Actor.AdminID, ClosedAt: &now,
	}
	if in.Note != "" {
		p.Note = &in.Note
	}
	n, err := q.CloseCase(ctx, p)
	if err != nil {
		return fmt.Errorf("moderation：結案 %s：%w", in.CaseID, err)
	}
	if n == 0 {
		return errCaseModified()
	}
	return nil
}

func (s *Service) publishClosed(ctx context.Context, c model.Case, in model.DecideInput, findings []model.CaseFinding, measures []model.CaseMeasure, now time.Time) error {
	decision := string(in.Decision)
	e := model.CaseClosedEvent{
		EventID: s.d.NewID(), OccurredAt: now, CaseID: c.ID, TargetKind: c.Target.Kind, Outcome: model.OutcomeOf(&decision),
	}
	if in.Decision == model.DecisionViolation {
		e.Categories = violationCategories(findings, measures)
	}
	return events.Publish(ctx, s.d.Events, e)
}

func ptr[T any](v T) *T { return &v }

func (s *Service) caseLock(q *store.Queries, in model.DecideInput) func(context.Context) error {
	locked := false
	return func(ctx context.Context) error {
		if locked {
			return nil
		}
		row, err := q.LockContentCase(ctx, in.CaseID)
		if err != nil {
			return fmt.Errorf("moderation：鎖案件 %s：%w", in.CaseID, err)
		}
		if row.Version != in.Version || row.ClosedAt != nil {
			return errCaseModified()
		}
		if _, err := q.WithdrawOpenCaseInquiry(ctx, store.WithdrawOpenCaseInquiryParams{
			Now: s.d.Now().UTC(), AdminID: in.Actor.AdminID, CaseID: in.CaseID,
		}); err != nil {
			return fmt.Errorf("moderation：撤回案件 %s 的詢問：%w", in.CaseID, err)
		}
		locked = true
		return nil
	}
}

func errCaseModified() error {
	return apperr.DeveloperOnly(apperr.KindVersionConflict, "the case was modified since it was read")
}

type applied struct {
	lockCase    func(context.Context) error
	storeID     int64
	measureID   *uuid.UUID
	violationID *uuid.UUID
	evidenceRef *contentkind.EvidenceSnapshotRef
	evidence    *caseEvidence
}

type caseEvidence struct {
	ownerKind  string
	snapshotID uuid.UUID
	kind       model.TargetKind
	contentID  uuid.UUID
	storeID    int64
	author     social.Actor
}

func (s *Service) apply(ctx context.Context, q *store.Queries, c model.Case, in model.DecideInput, res *applied) error {
	ref := SourceRefPrefix + c.ID.String()
	author, owner, err := s.author(ctx, q, c, res)
	if err != nil {
		return err
	}
	switch in.Action {
	case model.ActionHide:
		if author.Kind != social.ActorBuyer {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.DecideHideStoreContent())
		}
		if !owner.Exists {
			return errContentGone()
		}
		finding := newHideFinding(s.d.Now().UTC())
		hidden, err := s.hide(ctx, c, in, ref, finding)
		if err != nil {
			return err
		}
		return s.hideFinding(ctx, q, c, in, author.ID, hidden, finding, res)
	case model.ActionWarn:
		if author.Kind != social.ActorBuyer {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.DecideWarnNotBuyer())
		}
		return s.buyerMeasure(ctx, c, in, author.ID, buyermeasure.Warning, res)
	case model.ActionRestrict:
		if author.Kind != social.ActorBuyer {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.DecideRestrictNotBuyer())
		}
		return s.buyerMeasure(ctx, c, in, author.ID, buyermeasure.Restriction, res)
	case model.ActionBan:
		if author.Kind != social.ActorBuyer {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.DecideBanNotBuyer())
		}
		return s.buyerMeasure(ctx, c, in, author.ID, buyermeasure.Suspension, res)
	case model.ActionTakedown:
		return s.takedown(ctx, q, c, owner, in, res)
	}
	return apperr.ForUser(apperr.KindInvalidInput, text.DecideActionInvalid()).On("Action")
}

func errContentGone() error {
	return apperr.ForUser(apperr.KindFailedPrecondition, text.DecideContentGone()).On("Action")
}

func (s *Service) buyerMeasure(ctx context.Context, c model.Case, in model.DecideInput, buyerID int64, kind buyermeasure.Kind, res *applied) error {
	created, err := s.d.BuyerMeasures.CreateInTx(ctx, buyermeasure.CreateInput{
		Actor: in.Actor, BuyerID: buyerID, Kind: kind, Category: in.Category, Severity: in.Severity, Statement: in.Text,
		Period: buyermeasure.Period{EndsAt: in.EndsAt, UntilLifted: in.UntilLifted}, CaseID: &c.ID,
	}, res.lockCase)
	if err != nil {
		return err
	}
	res.measureID = &created.Measure.ID
	return nil
}

type pendingFinding struct {
	id  uuid.UUID
	now time.Time
}

func newHideFinding(now time.Time) pendingFinding {
	return pendingFinding{id: uuid.NewV7(), now: now}
}

func (f pendingFinding) appealDeadline() time.Time { return f.now.Add(sanction.AppealWindow) }

func (s *Service) hideFinding(ctx context.Context, q *store.Queries, c model.Case, in model.DecideInput, buyerID int64, hidden hidden, finding pendingFinding, res *applied) error {
	accountID, err := s.d.Buyers.AccountIDByBuyerID(ctx, buyerID)
	if err != nil {
		return err
	}
	if err := res.lockCase(ctx); err != nil {
		return err
	}
	row, err := ledger.AddFinding(ctx, q, ledger.Finding{Violation: store.InsertViolationParams{
		ID: finding.id, BuyerID: &buyerID, AccountID: accountID, CaseID: &c.ID, Category: string(in.Category), Severity: in.Severity,
		HideOwnerKind: &hidden.owner, HideID: &hidden.id, AdminID: in.Actor.AdminID, Now: finding.now,
	}})
	if err != nil {
		return fmt.Errorf("moderation：寫入隱藏的認定：%w", err)
	}
	res.violationID = &row.ID
	return nil
}

func (s *Service) author(ctx context.Context, q *store.Queries, c model.Case, res *applied) (social.Actor, social.ContentOwner, error) {
	t := c.Target
	switch t.Kind {
	case model.TargetBuyer:
		return social.Actor{Kind: social.ActorBuyer, ID: t.BuyerID}, social.ContentOwner{}, nil
	case model.TargetProduct, model.TargetStore:
		subject := social.Actor{Kind: social.ActorStore, ID: c.SubjectStoreID}
		return subject, social.ContentOwner{Author: subject, StoreID: c.SubjectStoreID, Exists: true}, nil
	case model.TargetReview, model.TargetChatMessage, model.TargetReviewReply:
		evidence, err := s.caseEvidence(ctx, q, c, res, text.DecideSnapshotMissing(), nil)
		if err != nil {
			return social.Actor{}, social.ContentOwner{}, err
		}
		if evidence.kind != t.Kind || evidence.contentID != t.ContentID {
			return social.Actor{}, social.ContentOwner{}, fmt.Errorf("moderation：案件 %s 的證據種類或對象不符", c.ID)
		}
		return evidence.author, social.ContentOwner{Author: evidence.author, StoreID: evidence.storeID, Exists: true}, nil
	case model.TargetPost, model.TargetComment, model.TargetForumEntry:
		owner, err := s.d.Social.ContentOwner(ctx, social.Target{Kind: social.TargetKind(t.Kind), ID: t.ContentID})
		if err != nil {
			return social.Actor{}, social.ContentOwner{}, err
		}
		if owner.Exists {
			return owner.Author, owner, nil
		}
		evidence, err := s.caseEvidence(ctx, q, c, res, text.DecideSnapshotMissing(), nil)
		if err != nil {
			return social.Actor{}, social.ContentOwner{}, err
		}
		if evidence.kind != t.Kind || evidence.contentID != t.ContentID {
			return social.Actor{}, social.ContentOwner{}, fmt.Errorf("moderation：案件 %s 的證據種類或對象不符", c.ID)
		}
		return evidence.author, social.ContentOwner{Author: evidence.author, StoreID: evidence.storeID}, nil
	}
	return social.Actor{}, social.ContentOwner{}, fmt.Errorf("moderation：不認得的對象種類 %q", t.Kind)
}

func (s *Service) caseEvidence(ctx context.Context, q *store.Queries, c model.Case, res *applied, missing uitext.Message, picked *model.SubmissionRef) (*caseEvidence, error) {
	if res.evidence != nil {
		return res.evidence, nil
	}
	ownerKind, snapshotID, err := s.evidenceRef(ctx, q, c.ID, missing, picked)
	if err != nil {
		return nil, err
	}
	e := &caseEvidence{ownerKind: ownerKind, snapshotID: snapshotID, kind: c.Target.Kind, contentID: c.Target.ContentID}
	switch model.EvidenceOwner(ownerKind) {
	case model.EvidenceCatalog:
		row, err := s.d.Catalog.GetEvidenceSnapshot(ctx, e.snapshotID)
		if err != nil {
			return nil, err
		}
		e.kind, e.contentID, e.storeID = model.TargetProduct, row.ProductID, row.StoreID
		e.author = social.Actor{Kind: social.ActorStore, ID: row.StoreID}
	case model.EvidenceSeller:
		rows, err := s.d.Seller.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{e.snapshotID})
		if err != nil {
			return nil, err
		}
		if len(rows) != 1 {
			return nil, apperr.ForUser(apperr.KindFailedPrecondition, missing)
		}
		e.kind, e.contentID, e.storeID = model.TargetStore, uuid.Nil(), rows[0].StoreID
		e.author = social.Actor{Kind: social.ActorStore, ID: rows[0].StoreID}
	case model.EvidenceBuyer:
		return nil, fmt.Errorf("moderation：案件 %s 的對象沒有用到買家快照", c.ID)
	case model.EvidenceSocial:
		rows, err := s.d.Social.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{e.snapshotID})
		if err != nil {
			return nil, err
		}
		if len(rows) != 1 {
			return nil, apperr.ForUser(apperr.KindFailedPrecondition, missing)
		}
		row := rows[0]
		e.kind, e.contentID, e.storeID = model.TargetKind(row.Kind), row.ContentID, row.StoreID
		e.author = social.Actor{Kind: social.ActorKind(row.AuthorKind), ID: row.AuthorID}
	case model.EvidenceIM:
		rows, err := s.d.IM.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{e.snapshotID})
		if err != nil {
			return nil, err
		}
		if len(rows) != 1 {
			return nil, apperr.ForUser(apperr.KindFailedPrecondition, missing)
		}
		row := rows[0]
		e.kind, e.contentID, e.storeID = model.TargetKind(row.Kind), row.ContentID, row.StoreID
		e.author = social.Actor{Kind: social.ActorKind(row.AuthorKind), ID: row.AuthorID}
	case model.EvidenceReview:
		rows, err := s.d.Review.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{e.snapshotID})
		if err != nil {
			return nil, err
		}
		if len(rows) != 1 {
			return nil, apperr.ForUser(apperr.KindFailedPrecondition, missing)
		}
		row := rows[0]
		e.kind, e.contentID, e.storeID = model.TargetKind(row.Kind), row.ContentID, row.StoreID
		e.author = social.Actor{Kind: social.ActorKind(row.AuthorKind), ID: row.AuthorID}
	default:
		return nil, fmt.Errorf("moderation：不認得的證據擁有模組 %q", ownerKind)
	}
	res.evidence = e
	return e, nil
}

func (s *Service) evidenceRef(ctx context.Context, q *store.Queries, caseID uuid.UUID, missing uitext.Message, picked *model.SubmissionRef) (string, uuid.UUID, error) {
	if picked != nil {
		row, err := q.SubmissionOfCase(ctx, store.SubmissionOfCaseParams{CaseID: caseID, ReportID: picked.ReportID, Seq: int16(picked.Seq)}) //nolint:gosec // 超出範圍的序號查不到
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (row.EvidenceOwnerKind == nil || row.EvidenceSnapshotID == nil)) {
			return "", uuid.Nil(), apperr.ForUser(apperr.KindFailedPrecondition, text.DecideSubmissionNotInCase()).On("Submission")
		}
		if err != nil {
			return "", uuid.Nil(), fmt.Errorf("moderation：讀取指定的送出：%w", err)
		}
		return *row.EvidenceOwnerKind, *row.EvidenceSnapshotID, nil
	}
	latest, err := q.LatestEvidenceReportsOfCases(ctx, []uuid.UUID{caseID})
	if err != nil {
		return "", uuid.Nil(), err
	}
	if len(latest) == 0 {
		return "", uuid.Nil(), apperr.ForUser(apperr.KindFailedPrecondition, missing)
	}
	ownerKind, snapshotID := view.Evidence(latest[0])
	return ownerKind, snapshotID, nil
}

type hidden struct {
	owner string
	id    uuid.UUID
}

func (s *Service) hide(ctx context.Context, c model.Case, in model.DecideInput, ref string, finding pendingFinding) (hidden, error) {
	var out hidden
	var created bool
	var err error
	switch c.Target.Kind {
	case model.TargetReview:
		var h review.Hide
		h, err = s.d.Review.Hide(ctx, review.HideInput{ReviewID: c.Target.ContentID, Category: string(in.Category), Text: in.Text, SourceRef: ref, AdminID: in.Actor.AdminID,
			EnforcementID: finding.id, AppealDeadline: finding.appealDeadline(),
		})
		out, created = hidden{owner: "REVIEW", id: h.ID}, h.Created
	case model.TargetChatMessage:
		var h im.Hide
		h, err = s.d.IM.Hide(ctx, im.HideInput{MessageID: c.Target.ContentID, Category: string(in.Category), Text: in.Text, SourceRef: ref, AdminID: in.Actor.AdminID,
			EnforcementID: finding.id, AppealDeadline: finding.appealDeadline(),
		})
		out, created = hidden{owner: "IM", id: h.ID}, h.Created
	case model.TargetComment, model.TargetForumEntry:
		var h social.Hide
		h, err = s.d.Social.Hide(ctx, social.HideInput{
			Target:   social.Target{Kind: social.TargetKind(c.Target.Kind), ID: c.Target.ContentID},
			Category: string(in.Category), Text: in.Text, SourceRef: ref, AdminID: in.Actor.AdminID,
			EnforcementID: finding.id, AppealDeadline: finding.appealDeadline(),
		})
		out, created = hidden{owner: "SOCIAL", id: h.ID}, h.Created
	case model.TargetPost, model.TargetBuyer, model.TargetReviewReply, model.TargetProduct, model.TargetStore:
		return out, apperr.ForUser(apperr.KindInvalidInput, text.DecideActionNotForTarget()).On("Action")
	}
	if apperr.KindOf(err) == apperr.KindNotFound {
		return out, errContentGone()
	}
	if err != nil {
		return out, err
	}
	if !created {
		return out, apperr.ForUser(apperr.KindFailedPrecondition, text.DecideAlreadyHidden()).On("Action")
	}
	return out, nil
}

func CheckTakedownStore(owner social.ContentOwner, frozenStoreID int64) error {
	if frozenStoreID <= 0 || owner.Author.Kind != social.ActorStore || owner.Author.ID != frozenStoreID || owner.StoreID != frozenStoreID {
		return apperr.ForUser(apperr.KindFailedPrecondition, text.DecideTakedownWrongStore())
	}
	return nil
}

func (s *Service) takedown(ctx context.Context, q *store.Queries, c model.Case, owner social.ContentOwner, in model.DecideInput, res *applied) error {
	evidence, err := s.caseEvidence(ctx, q, c, res, text.DecideTakedownSnapshotMissing(), in.Submission)
	if err != nil {
		return err
	}
	if evidence.kind != c.Target.Kind || evidence.contentID != c.Target.ContentID {
		return apperr.ForUser(apperr.KindFailedPrecondition, text.DecideTakedownSnapshotMissing())
	}
	storeID := evidence.storeID
	if err := CheckTakedownStore(owner, storeID); err != nil {
		return err
	}
	ref := contentkind.ContentRef{Kind: contentkind.Kind(c.Target.Kind), ID: c.Target.ContentID}
	if existing, err := s.d.Measures.ActiveTakedownOfContent(ctx, ref); err != nil {
		return err
	} else if existing != nil {
		res.storeID, res.measureID = storeID, existing
		if err := res.lockCase(ctx); err != nil {
			return err
		}
		return ledger.LinkCase(ctx, q, ledger.CaseLink{CaseID: c.ID, MeasureID: *existing, Relation: model.RelationReused, AdminID: in.Actor.AdminID, At: s.d.Now().UTC()})
	}
	var chosen *uuid.UUID
	if in.Submission != nil {
		chosen = &in.Submission.ReportID
	}
	ids, err := q.ReportIDsOfCase(ctx, store.ReportIDsOfCaseParams{CaseID: c.ID, RequiredID: chosen, MaxRows: model.MaxSourceReports})
	if err != nil {
		return fmt.Errorf("moderation：讀取案件的檢舉：%w", err)
	}
	total, err := q.CountReportsOfCase(ctx, c.ID)
	if err != nil {
		return fmt.Errorf("moderation：計算案件的檢舉數：%w", err)
	}
	ownerKind := contentkind.EvidenceOwnerKind(evidence.ownerKind)
	evidenceRef := &contentkind.EvidenceSnapshotRef{OwnerKind: ownerKind, SnapshotID: evidence.snapshotID}
	created, err := s.d.Measures.CreateInTx(ctx, sanction.CreateMeasureInput{
		AdminID:   in.Actor.AdminID,
		StoreID:   storeID,
		Kind:      sanction.MeasureContentTakedown,
		Statement: in.Text,
		Note:      "moderation 案件 " + c.ID.String() + "（" + strconv.FormatInt(total, 10) + " 筆來源檢舉）",
		Violation: &sanction.ViolationBasis{Finding: &sanction.NewFinding{
			Category: in.Category, Severity: sanction.Severity(in.Severity), SourceModerationReportIDs: ids,
		}},
		Takedown: &sanction.ContentTakedown{Contents: []sanction.TakedownContent{{ContentRef: ref, EvidenceRef: evidenceRef}}},
		CaseID:   &c.ID,
	}, res.lockCase)
	if err != nil {
		return err
	}
	res.storeID, res.measureID, res.evidenceRef = storeID, &created.Measure.ID, evidenceRef
	return nil
}

func ValidateRevokeHide(in model.RevokeHideInput) (model.RevokeHideInput, error) {
	switch {
	case in.ViolationID == uuid.UUID{}:
		return in, apperr.ForUser(apperr.KindInvalidInput, text.RevokeHideViolationRequired()).On("ViolationID")
	case in.Actor.AdminID <= 0:
		return in, errors.New("moderation：撤銷隱藏的 Actor.AdminID 不是正數，handler 沒有帶管理員")
	case in.Actor.Action == "":
		return in, errors.New("moderation：撤銷隱藏的 Actor.Action 空白，handler 沒有帶 procedure 名稱")
	}
	in.Reason = trimtext.Trim(in.Reason)
	if n := utf8.RuneCountInString(in.Reason); n < 1 || n > model.MaxTextRunes {
		return in, apperr.ForUser(apperr.KindInvalidInput, text.ReverseReasonRequired(text.ReverseReasonRequiredArgs{Max: model.MaxTextRunes})).On("Reason")
	}
	return in, nil
}

func (s *Service) RevokeHide(ctx context.Context, in model.RevokeHideInput) (model.CaseDetail, error) {
	in, err := ValidateRevokeHide(in)
	if err != nil {
		return model.CaseDetail{}, err
	}
	var out model.CaseDetail
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		finding, err := q.ViolationForHide(ctx, in.ViolationID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, text.RevokeHideViolationNotFound())
		}
		if err != nil {
			return fmt.Errorf("moderation：讀取認定 %s：%w", in.ViolationID, err)
		}
		if finding.HideID == nil || finding.CaseID == nil {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.RevokeHideNotHide())
		}
		if finding.Status != string(sanction.ViolationStatusEnforced) {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.RevokeHideAlreadyRevoked())
		}
		row, err := q.GetCase(ctx, *finding.CaseID)
		if err != nil {
			return fmt.Errorf("moderation：讀取案件 %s：%w", *finding.CaseID, err)
		}
		c := view.Case(row)
		restored, err := s.restore(ctx, c, in, "")
		if err != nil {
			return err
		}
		if _, err := q.LockCasesByID(ctx, []uuid.UUID{c.ID}); err != nil {
			return fmt.Errorf("moderation：鎖案件 %s：%w", c.ID, err)
		}
		now := s.d.Now().UTC()
		revoked, err := q.RevokeViolations(ctx, store.RevokeViolationsParams{
			Ids: []uuid.UUID{in.ViolationID}, Reason: string(sanction.RevokeAdminCorrection), AdminID: &in.Actor.AdminID, Now: now, Note: &in.Reason,
		})
		if err != nil {
			return fmt.Errorf("moderation：撤銷認定 %s：%w", in.ViolationID, err)
		}
		if len(revoked) == 0 {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.RevokeHideAlreadyRevoked())
		}
		closed, err := q.CloseHideRequests(ctx, store.CloseHideRequestsParams{ViolationID: in.ViolationID, AdminID: &in.Actor.AdminID, Now: now})
		if err != nil {
			return fmt.Errorf("moderation：關閉待決的申覆：%w", err)
		}
		if len(closed) > 0 {
			if err := s.d.Retain.CasesSettled(ctx, []uuid.UUID{c.ID}, now); err != nil {
				return err
			}
		}
		if err := s.d.Audit.Record(ctx, adminaudit.Entry{
			Actor: in.Actor, TargetType: "moderation_case", TargetID: c.ID.String(),
			Detail: map[string]any{"revoke_hide": in.ViolationID.String(), "target_kind": string(c.Target.Kind), "restored": restored},
		}); err != nil {
			return err
		}
		if out, err = view.Detail(ctx, q, c.ID); err != nil {
			return err
		}
		out.Findings, out.Measures, err = view.Records(ctx, q, c.ID, now)
		return err
	})
	return out, err
}

func (s *Service) restore(ctx context.Context, c model.Case, in model.RevokeHideInput, cause policy.RestoreCause) (bool, error) {
	ref := SourceRefPrefix + c.ID.String()
	var err error
	switch c.Target.Kind {
	case model.TargetReview:
		_, err = s.d.Review.Restore(ctx, review.RestoreInput{ReviewID: c.Target.ContentID, AdminID: in.Actor.AdminID, Reason: in.Reason, SourceRef: ref, Cause: cause, EnforcementID: in.ViolationID})
	case model.TargetChatMessage:
		_, err = s.d.IM.Restore(ctx, im.RestoreInput{MessageID: c.Target.ContentID, AdminID: in.Actor.AdminID, Reason: in.Reason, SourceRef: ref, Cause: cause, EnforcementID: in.ViolationID})
	case model.TargetComment, model.TargetForumEntry:
		_, err = s.d.Social.Restore(ctx, social.RestoreInput{
			Target: social.Target{Kind: social.TargetKind(c.Target.Kind), ID: c.Target.ContentID}, AdminID: in.Actor.AdminID, Reason: in.Reason, SourceRef: ref, Cause: cause, EnforcementID: in.ViolationID,
		})
	case model.TargetPost, model.TargetBuyer, model.TargetReviewReply, model.TargetProduct, model.TargetStore:
		return false, apperr.ForUser(apperr.KindFailedPrecondition, text.RevokeHideNotHide())
	}
	if apperr.KindOf(err) == apperr.KindNotFound {
		return false, nil
	}
	return err == nil, err
}

func (s *Service) RestoreHidden(ctx context.Context, caseID, violationID uuid.UUID, adminID int64, reason string) error {
	row, err := store.New(s.d.DB.Conn(ctx)).GetCase(ctx, caseID)
	if err != nil {
		return fmt.Errorf("moderation：讀取案件 %s：%w", caseID, err)
	}
	_, err = s.restore(ctx, view.Case(row), model.RevokeHideInput{ViolationID: violationID, Actor: adminaudit.Actor{AdminID: adminID}, Reason: reason}, policy.RestoreAppealAccepted)
	return err
}

func (s *Service) CaseSubject(ctx context.Context, caseID uuid.UUID) (social.Actor, error) {
	q := store.New(s.d.DB.Conn(ctx))
	row, err := q.GetCase(ctx, caseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return social.Actor{}, apperr.ForUser(apperr.KindNotFound, text.CaseNotFound()).On("CaseID")
	}
	if err != nil {
		return social.Actor{}, fmt.Errorf("moderation：讀取案件 %s：%w", caseID, err)
	}
	author, _, err := s.author(ctx, q, view.Case(row), &applied{})
	return author, err
}

func (s *Service) LockCaseForMeasure(caseID uuid.UUID) func(context.Context) error {
	return func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		closedAt, err := q.LockCaseForMeasure(ctx, caseID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, text.CaseNotFound()).On("CaseID")
		}
		if err != nil {
			return fmt.Errorf("moderation：鎖案件 %s：%w", caseID, err)
		}
		if closedAt != nil {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.CaseMeasureCaseClosed()).On("CaseID")
		}
		if err := q.BumpCaseVersion(ctx, caseID); err != nil {
			return fmt.Errorf("moderation：前進案件版本：%w", err)
		}
		return nil
	}
}

func CheckCaseSubject(author social.Actor, kind social.ActorKind, id int64) error {
	if author.Kind != kind || author.ID != id {
		return apperr.ForUser(apperr.KindInvalidInput, text.CaseMeasureSubjectMismatch()).On("CaseID")
	}
	return nil
}
