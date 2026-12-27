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

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/measure"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/model"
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
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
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

type Deps struct {
	DB       *db.DB
	Events   *events.Bus
	Social   *social.Module
	Review   Reviews
	IM       Chats
	Seller   *seller.Module
	Measures *measure.Service
	Buyer    *buyer.Module
	Identity *identity.Module
	Audit    *adminaudit.Log
	Now      func() time.Time
	NewID    func() uuid.UUID
}

type Service struct {
	d    Deps
	pres *preservation.Registry
}

func New(d Deps) *Service { return &Service{d: d, pres: preservation.New(d.DB, d.Now)} }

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
	in.Text = trimtext.Trim(in.Text)
	switch in.Decision {
	case model.DecisionNoViolation:
		if in.Category != "" || in.Action != "" || in.Text != "" || in.Severity != "" {
			return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideNoViolationShape()).On("Decision")
		}
	case model.DecisionViolation:
		if !slices.Contains(model.Actions(), in.Action) {
			return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideActionInvalid()).On("Action")
		}
		if in.Action == model.ActionTakedown && !in.Category.Assessable() {
			return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideCategoryNotForAction()).On("Category")
		}
		if in.Action != model.ActionTakedown && !in.Action.BuyerContentCategoryAllowed(in.Category) {
			return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideCategoryNotForAction()).On("Category")
		}
		if in.Text == "" {
			return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideReasonRequired()).On("Text")
		}
		if utf8.RuneCountInString(in.Text) > model.MaxTextRunes {
			return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideReasonTooLong(text.DecideReasonTooLongArgs{Max: model.MaxTextRunes})).On("Text")
		}
		if in.Action == model.ActionTakedown {
			if !slices.Contains(sanction.SeverityValues(), sanction.Severity(in.Severity)) {
				return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideSeverityInvalid()).On("Severity")
			}
		} else if in.Severity != "" {
			return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideStoreOnlyTakedown()).On("Action")
		}
	default:
		return in, apperr.ForUser(apperr.KindInvalidInput, text.DecideDecisionInvalid()).On("Decision")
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
		if in.Decision == model.DecisionViolation {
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
			if err := s.apply(ctx, q, c, in, &res); err != nil {
				return err
			}
		}
		if err := res.lockCase(ctx); err != nil {
			return err
		}
		now := s.d.Now().UTC()
		if err := s.close(ctx, q, in, res.measureID, now); err != nil {
			return err
		}
		if err := s.publishClosed(ctx, c, in, now); err != nil {
			return err
		}
		if err := s.audit(ctx, c, in, res); err != nil {
			return err
		}
		if err := s.retainCaseEvidence(ctx, c.ID, now); err != nil {
			return err
		}
		out, err = view.Detail(ctx, q, in.CaseID)
		if err == nil && res.storeID > 0 {
			out.Case.StoreID = &res.storeID
		}
		return err
	})
	return out, err
}

func (s *Service) audit(ctx context.Context, c model.Case, in model.DecideInput, res applied) error {
	detail := map[string]any{"decision": string(in.Decision), "target_kind": string(c.Target.Kind), "version": in.Version}
	if in.Decision == model.DecisionViolation {
		detail["action"] = string(in.Action)
		detail["category"] = string(in.Category)
		if in.Action == model.ActionTakedown {
			detail["store_id"] = res.storeID
			detail["measure_id"] = res.measureID.String()
			detail["severity"] = in.Severity
		}
	}
	return s.d.Audit.Record(ctx, adminaudit.Entry{
		Actor: in.Actor, TargetType: "moderation_case", TargetID: in.CaseID.String(), Detail: detail,
	})
}

func (s *Service) close(ctx context.Context, q *store.Queries, in model.DecideInput, measureID *uuid.UUID, now time.Time) error {
	p := store.CloseCaseParams{
		ID: in.CaseID, Version: in.Version, Decision: ptr(string(in.Decision)), AdminID: &in.Actor.AdminID, ClosedAt: &now, MeasureID: measureID,
	}
	if in.Decision == model.DecisionViolation {
		p.DecisionCategory, p.DecisionAction = ptr(string(in.Category)), ptr(string(in.Action))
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

func (s *Service) publishClosed(ctx context.Context, c model.Case, in model.DecideInput, now time.Time) error {
	decision := string(in.Decision)
	e := model.CaseClosedEvent{
		EventID: s.d.NewID(), OccurredAt: now, CaseID: c.ID, TargetKind: c.Target.Kind, Outcome: model.OutcomeOf(&decision),
	}
	if in.Decision == model.DecisionViolation {
		category := policy.Category(in.Category)
		e.Category = &category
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
			return nil
		}
		return s.hide(ctx, c, in, ref)
	case model.ActionWarn:
		if author.Kind != social.ActorBuyer {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.DecideWarnNotBuyer())
		}
		_, err := s.d.Social.Warn(ctx, social.WarnInput{BuyerID: author.ID, Category: string(in.Category), Text: in.Text, SourceRef: ref, AdminID: in.Actor.AdminID})
		return err
	case model.ActionBan:
		if author.Kind != social.ActorBuyer {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.DecideBanNotBuyer())
		}
		accountID, err := s.d.Buyer.AccountIDByBuyerID(ctx, author.ID)
		if err != nil {
			return err
		}
		return s.suspend(ctx, identity.SuspendInput{AccountID: accountID, Category: in.Category, Reason: in.Text, SourceRef: ref})
	case model.ActionTakedown:
		return s.takedown(ctx, q, c, owner, in, res)
	}
	return apperr.ForUser(apperr.KindInvalidInput, text.DecideActionInvalid()).On("Action")
}

func (s *Service) suspend(ctx context.Context, in identity.SuspendInput) error {
	if _, err := s.d.Identity.LockAccount(ctx, in.AccountID); err != nil {
		return err
	}
	_, err := s.d.Seller.CurrentStore(ctx, in.AccountID)
	switch {
	case err == nil:
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "account owns a store and cannot be suspended").WithReason(apperr.ReasonAccountHasStore)
	case apperr.KindOf(err) != apperr.KindNotFound:
		return err
	}
	_, _, err = s.d.Identity.SuspendAccount(ctx, in)
	return err
}

func (s *Service) author(ctx context.Context, q *store.Queries, c model.Case, res *applied) (social.Actor, social.ContentOwner, error) {
	t := c.Target
	switch t.Kind {
	case model.TargetBuyer:
		return social.Actor{Kind: social.ActorBuyer, ID: t.BuyerID}, social.ContentOwner{}, nil
	case model.TargetReview, model.TargetChatMessage, model.TargetReviewReply:
		evidence, err := s.caseEvidence(ctx, q, c, res, text.DecideSnapshotMissing())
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
		evidence, err := s.caseEvidence(ctx, q, c, res, text.DecideSnapshotMissing())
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

func (s *Service) caseEvidence(ctx context.Context, q *store.Queries, c model.Case, res *applied, missing uitext.Message) (*caseEvidence, error) {
	if res.evidence != nil {
		return res.evidence, nil
	}
	reports, err := q.ReportsOfCase(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	if len(reports) == 0 {
		return nil, apperr.ForUser(apperr.KindFailedPrecondition, missing)
	}
	report := reports[len(reports)-1]
	e := &caseEvidence{ownerKind: report.EvidenceOwnerKind, snapshotID: report.EvidenceSnapshotID, kind: c.Target.Kind, contentID: c.Target.ContentID}
	switch report.EvidenceOwnerKind {
	case "SOCIAL":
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
	case "IM":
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
	case "REVIEW":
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
		return nil, fmt.Errorf("moderation：不認得的證據擁有模組 %q", report.EvidenceOwnerKind)
	}
	res.evidence = e
	return e, nil
}

func (s *Service) hide(ctx context.Context, c model.Case, in model.DecideInput, ref string) error {
	var err error
	switch c.Target.Kind {
	case model.TargetReview:
		_, err = s.d.Review.Hide(ctx, review.HideInput{ReviewID: c.Target.ContentID, Category: string(in.Category), Text: in.Text, SourceRef: ref, AdminID: in.Actor.AdminID})
		if apperr.KindOf(err) == apperr.KindNotFound {
			return nil
		}
	case model.TargetChatMessage:
		_, err = s.d.IM.Hide(ctx, im.HideInput{MessageID: c.Target.ContentID, Category: string(in.Category), Text: in.Text, SourceRef: ref, AdminID: in.Actor.AdminID})
		if apperr.KindOf(err) == apperr.KindNotFound {
			return nil
		}
	case model.TargetComment, model.TargetForumEntry:
		_, err = s.d.Social.Hide(ctx, social.HideInput{
			Target:   social.Target{Kind: social.TargetKind(c.Target.Kind), ID: c.Target.ContentID},
			Category: string(in.Category), Text: in.Text, SourceRef: ref, AdminID: in.Actor.AdminID,
		})
	case model.TargetPost, model.TargetBuyer, model.TargetReviewReply:
		return apperr.ForUser(apperr.KindInvalidInput, text.DecideActionNotForTarget()).On("Action")
	}
	return err
}

func CheckTakedownStore(owner social.ContentOwner, frozenStoreID int64) error {
	if frozenStoreID <= 0 || owner.Author.Kind != social.ActorStore || owner.Author.ID != frozenStoreID || owner.StoreID != frozenStoreID {
		return apperr.ForUser(apperr.KindFailedPrecondition, text.DecideTakedownWrongStore())
	}
	return nil
}

func (s *Service) takedown(ctx context.Context, q *store.Queries, c model.Case, owner social.ContentOwner, in model.DecideInput, res *applied) error {
	evidence, err := s.caseEvidence(ctx, q, c, res, text.DecideTakedownSnapshotMissing())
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
		return nil
	}
	ids, err := q.ReportIDsOfCase(ctx, store.ReportIDsOfCaseParams{CaseID: c.ID, MaxRows: model.MaxSourceReports})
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
	}, res.lockCase)
	if err != nil {
		return err
	}
	res.storeID, res.measureID, res.evidenceRef = storeID, &created.Measure.ID, evidenceRef
	return nil
}

func (s *Service) retainCaseEvidence(ctx context.Context, caseID uuid.UUID, at time.Time) error {
	until, found := retention.Until(retention.Applicable{Reason: retention.Appeal, From: at})
	if !found {
		return errors.New("moderation: case evidence retention has no applicable period")
	}
	holder := preservation.Holder{Kind: preservation.HolderReportCase, ID: caseID}
	for _, owner := range preservation.SnapshotOwners() {
		if err := s.pres.SetUntil(ctx, owner, holder, until); err != nil {
			return err
		}
	}
	return nil
}

func ValidateReverse(in model.ReverseInput) (model.ReverseInput, error) {
	switch {
	case in.CaseID == uuid.UUID{}:
		return in, apperr.ForUser(apperr.KindInvalidInput, text.ReverseCaseRequired()).On("CaseID")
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

func (s *Service) Reverse(ctx context.Context, in model.ReverseInput) (model.CaseDetail, error) {
	in, err := ValidateReverse(in)
	if err != nil {
		return model.CaseDetail{}, err
	}
	var out model.CaseDetail
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		row, err := q.GetCase(ctx, in.CaseID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, text.CaseNotFound())
		}
		if err != nil {
			return fmt.Errorf("moderation：讀取案件 %s：%w", in.CaseID, err)
		}
		c := view.Case(row)
		if c.ClosedAt == nil || c.Action == nil || *c.Action != model.ActionHide {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.ReverseNotHide())
		}
		if c.Reversal != nil {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.ReverseAlreadyReversed())
		}
		restored, err := s.restore(ctx, c, in)
		if err != nil {
			return err
		}
		now := s.d.Now().UTC()
		n, err := q.ReverseCase(ctx, store.ReverseCaseParams{ID: in.CaseID, ReversedAt: &now, AdminID: &in.Actor.AdminID, Reason: &in.Reason})
		if err != nil {
			return fmt.Errorf("moderation：撤銷案件 %s：%w", in.CaseID, err)
		}
		if n == 0 {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.ReverseAlreadyReversed())
		}
		if err := s.d.Audit.Record(ctx, adminaudit.Entry{
			Actor: in.Actor, TargetType: "moderation_case", TargetID: in.CaseID.String(),
			Detail: map[string]any{"reverse": string(model.ActionHide), "target_kind": string(c.Target.Kind), "restored": restored},
		}); err != nil {
			return err
		}
		out, err = view.Detail(ctx, q, in.CaseID)
		return err
	})
	return out, err
}

func (s *Service) restore(ctx context.Context, c model.Case, in model.ReverseInput) (bool, error) {
	ref := SourceRefPrefix + c.ID.String()
	var err error
	switch c.Target.Kind {
	case model.TargetReview:
		_, err = s.d.Review.Restore(ctx, review.RestoreInput{ReviewID: c.Target.ContentID, AdminID: in.Actor.AdminID, Reason: in.Reason, SourceRef: ref})
	case model.TargetChatMessage:
		_, err = s.d.IM.Restore(ctx, im.RestoreInput{MessageID: c.Target.ContentID, AdminID: in.Actor.AdminID, Reason: in.Reason, SourceRef: ref})
	case model.TargetComment, model.TargetForumEntry:
		_, err = s.d.Social.Restore(ctx, social.RestoreInput{
			Target: social.Target{Kind: social.TargetKind(c.Target.Kind), ID: c.Target.ContentID}, AdminID: in.Actor.AdminID, Reason: in.Reason, SourceRef: ref,
		})
	case model.TargetPost, model.TargetBuyer, model.TargetReviewReply:
		return false, apperr.ForUser(apperr.KindFailedPrecondition, text.ReverseNotHide())
	}
	if apperr.KindOf(err) == apperr.KindNotFound {
		return false, nil
	}
	return err == nil, err
}
