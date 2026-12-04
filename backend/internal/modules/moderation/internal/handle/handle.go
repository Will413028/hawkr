// Package handle 是案件的處理：管理員對一個進行中的案件下決定（違規加處置，或不違規），處置與結案在同一個 transaction（A7-D14、A7-D7 第 10 項）。
//
// 順序（單體規則 4，由下往上鎖列）：先讀案件與作者（不鎖）、再呼叫擁有處分的模組（social 的隱藏或警告、accountsuspension 的停權、seller 的內容下架措施，
// 每一次處理只走其中一條），moderation 自己的案件列最後才寫：結案 UPDATE 以 (id, version, closed_at IS NULL) 轉移，0 列就是已被結掉或版本過期，回
// VersionConflict，整個 transaction（含處置）回滾。案件結案是終態，不重開也不改判；更正在擁有處分的模組做。
package handle

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/accountsuspension"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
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

// SourceRefPrefix 是寫進各處分紀錄的來源參照的前綴，後面接案件 ID；其他模組把它當不透明的字串。
const SourceRefPrefix = "moderation:case:"

// Reviews 是處理案件用到的 review 方法（*review.Module）。
type Reviews interface {
	Hide(ctx context.Context, in review.HideInput) (review.Hide, error)
	Restore(ctx context.Context, in review.RestoreInput) (review.Hide, error)
	EvidenceSnapshotsByIDs(ctx context.Context, ids []uuid.UUID) ([]review.EvidenceSnapshot, error)
}

// Chats 是處理案件用到的 im 方法（*im.Module）。
type Chats interface {
	Hide(ctx context.Context, in im.HideInput) (im.Hide, error)
	Restore(ctx context.Context, in im.RestoreInput) (im.Hide, error)
	EvidenceSnapshotsByIDs(ctx context.Context, ids []uuid.UUID) ([]im.EvidenceSnapshot, error)
}

// Deps 是處理案件的依賴，全部必填。
type Deps struct {
	DB         *db.DB
	Events     *events.Bus
	Social     *social.Module
	Review     Reviews
	IM         Chats
	Seller     *seller.Module
	Buyer      *buyer.Module
	Suspension *accountsuspension.Module
	Audit      *adminaudit.Log
	Now        func() time.Time
	NewID      func() uuid.UUID
}

// Service 是案件處理的 use case。
type Service struct {
	d    Deps
	pres *preservation.Registry
}

// New 建立服務。
func New(d Deps) *Service { return &Service{d: d, pres: preservation.New(d.DB, d.Now)} }

// Validate 檢查輸入的形狀並正規化理由（去頭尾空白）；不查資料庫。
func Validate(in model.DecideInput) (model.DecideInput, error) {
	switch {
	case in.CaseID == uuid.UUID{}:
		return in, apperr.InvalidInputOn([]string{"CaseID"}, "%s", text.DecideCaseRequired())
	case in.Version < 1:
		return in, apperr.InvalidInputOn([]string{"Version"}, "%s", text.DecideVersionRequired())
	case in.Actor.AdminID <= 0:
		return in, errors.New("moderation：處理案件的 Actor.AdminID 不是正數，handler 沒有帶管理員")
	case in.Actor.Action == "":
		return in, errors.New("moderation：處理案件的 Actor.Action 空白，handler 沒有帶 procedure 名稱")
	}
	in.Text = trimtext.Trim(in.Text)
	switch in.Decision {
	case model.DecisionNoViolation:
		if in.Category != "" || in.Action != "" || in.Text != "" || in.Severity != "" {
			return in, apperr.InvalidInputOn([]string{"Decision"}, "%s", text.DecideNoViolationShape())
		}
	case model.DecisionViolation:
		if !slices.Contains(model.Actions(), in.Action) {
			return in, apperr.InvalidInputOn([]string{"Action"}, "%s", text.DecideActionInvalid())
		}
		if in.Action == model.ActionTakedown && !in.Category.Assessable() {
			return in, apperr.InvalidInputOn([]string{"Category"}, "%s", text.DecideCategoryNotForAction())
		}
		if in.Action != model.ActionTakedown && !in.Action.BuyerContentCategoryAllowed(in.Category) {
			return in, apperr.InvalidInputOn([]string{"Category"}, "%s", text.DecideCategoryNotForAction())
		}
		if in.Text == "" {
			return in, apperr.InvalidInputOn([]string{"Text"}, "%s", text.DecideReasonRequired())
		}
		if utf8.RuneCountInString(in.Text) > model.MaxTextRunes {
			return in, apperr.InvalidInputOn([]string{"Text"}, "%s", text.DecideReasonTooLong(text.DecideReasonTooLongArgs{Max: model.MaxTextRunes}))
		}
		if in.Action == model.ActionTakedown {
			if !slices.Contains(seller.SeverityValues(), seller.Severity(in.Severity)) {
				return in, apperr.InvalidInputOn([]string{"Severity"}, "%s", text.DecideSeverityInvalid())
			}
		} else if in.Severity != "" {
			return in, apperr.InvalidInputOn([]string{"Action"}, "%s", text.DecideStoreOnlyTakedown())
		}
	default:
		return in, apperr.InvalidInputOn([]string{"Decision"}, "%s", text.DecideDecisionInvalid())
	}
	return in, nil
}

// Decide 處理案件並結案。案件不存在回 NotFound；案件已結案或版本過期回 VersionConflict（處置整個回滾）；處置種類不適用於對象、作者種類
// 不符、內容不屬於指定的店家回 InvalidInput 或 FailedPrecondition，什麼都不寫；帳號擁有店家時停權回 ACCOUNT_HAS_STORE。
func (s *Service) Decide(ctx context.Context, in model.DecideInput) (model.CaseDetail, error) {
	in, err := Validate(in)
	if err != nil {
		return model.CaseDetail{}, err
	}
	var out model.CaseDetail
	var res applied
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		row, err := q.GetCase(ctx, in.CaseID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("%s", text.CaseNotFound())
		}
		if err != nil {
			return fmt.Errorf("moderation：讀取案件 %s：%w", in.CaseID, err)
		}
		c := view.Case(row)
		if c.ClosedAt != nil {
			return apperr.VersionConflict("%s", text.CaseClosed())
		}
		if in.Decision == model.DecisionViolation {
			if !in.Action.AllowedOn(c.Target.Kind) {
				return apperr.InvalidInputOn([]string{"Action"}, "%s", text.DecideActionNotForTarget())
			}
			var categoryAllowed bool
			if in.Action == model.ActionTakedown {
				categoryAllowed = in.Action.TakedownCategoryAllowed(in.Category, contentkind.Kind(c.Target.Kind))
			} else {
				categoryAllowed = in.Action.BuyerContentCategoryAllowed(in.Category)
			}
			if !categoryAllowed {
				return apperr.InvalidInputOn([]string{"Category"}, "%s", text.DecideCategoryNotForAction())
			}
			if err := s.apply(ctx, q, c, in, &res); err != nil {
				return err
			}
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
		return apperr.VersionConflict("%s", text.CaseStale())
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

type applied struct {
	storeID     int64
	measureID   *uuid.UUID
	evidenceRef *seller.EvidenceSnapshotRef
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
			return apperr.FailedPrecondition("%s", text.DecideHideStoreContent())
		}
		if !owner.Exists {
			return nil
		}
		return s.hide(ctx, c, in, ref)
	case model.ActionWarn:
		if author.Kind != social.ActorBuyer {
			return apperr.FailedPrecondition("%s", text.DecideWarnNotBuyer())
		}
		_, err := s.d.Social.Warn(ctx, social.WarnInput{BuyerID: author.ID, Category: string(in.Category), Text: in.Text, SourceRef: ref, AdminID: in.Actor.AdminID})
		return err
	case model.ActionBan:
		if author.Kind != social.ActorBuyer {
			return apperr.FailedPrecondition("%s", text.DecideBanNotBuyer())
		}
		accountID, err := s.d.Buyer.AccountIDByBuyerID(ctx, author.ID)
		if err != nil {
			return err
		}
		_, err = s.d.Suspension.Suspend(ctx, accountID, accountsuspension.Record{Category: in.Category, Reason: in.Text, SourceRef: ref})
		return err
	case model.ActionTakedown:
		return s.takedown(ctx, q, c, owner, in, res)
	}
	return apperr.InvalidInputOn([]string{"Action"}, "%s", text.DecideActionInvalid())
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
		return nil, apperr.FailedPrecondition("%s", missing)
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
			return nil, apperr.FailedPrecondition("%s", missing)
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
			return nil, apperr.FailedPrecondition("%s", missing)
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
			return nil, apperr.FailedPrecondition("%s", missing)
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
		return apperr.InvalidInputOn([]string{"Action"}, "%s", text.DecideActionNotForTarget())
	}
	return err
}

// CheckTakedownStore 檢查內容的作者與歸屬都是快照凍結的店家（內容還在時 owner 是 social 現在的答案，已刪除時是快照本身）。
func CheckTakedownStore(owner social.ContentOwner, frozenStoreID int64) error {
	if frozenStoreID <= 0 || owner.Author.Kind != social.ActorStore || owner.Author.ID != frozenStoreID || owner.StoreID != frozenStoreID {
		return apperr.FailedPrecondition("%s", text.DecideTakedownWrongStore())
	}
	return nil
}

func (s *Service) takedown(ctx context.Context, q *store.Queries, c model.Case, owner social.ContentOwner, in model.DecideInput, res *applied) error {
	evidence, err := s.caseEvidence(ctx, q, c, res, text.DecideTakedownSnapshotMissing())
	if err != nil {
		return err
	}
	if evidence.kind != c.Target.Kind || evidence.contentID != c.Target.ContentID {
		return apperr.FailedPrecondition("%s", text.DecideTakedownSnapshotMissing())
	}
	storeID := evidence.storeID
	if err := CheckTakedownStore(owner, storeID); err != nil {
		return err
	}
	ref := seller.ContentRef{Kind: seller.ContentKind(c.Target.Kind), ID: c.Target.ContentID}
	if existing, err := s.d.Seller.ActiveTakedownOfContent(ctx, ref); err != nil {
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
	ownerKind := seller.EvidenceOwnerKind(evidence.ownerKind)
	evidenceRef := &seller.EvidenceSnapshotRef{OwnerKind: ownerKind, SnapshotID: evidence.snapshotID}
	created, err := s.d.Seller.CreateMeasureInTx(ctx, seller.CreateMeasureInput{
		AdminID:           in.Actor.AdminID,
		StoreID:           storeID,
		Kind:              seller.MeasureContentTakedown,
		StatementToSeller: in.Text,
		Note:              "moderation 案件 " + c.ID.String() + "（" + strconv.FormatInt(total, 10) + " 筆來源檢舉）",
		Violation: &seller.ViolationBasis{Finding: &seller.NewFinding{
			Category: in.Category, Severity: seller.Severity(in.Severity), SourceModerationReportIDs: ids,
		}},
		Takedown: &seller.ContentTakedown{Contents: []seller.TakedownContent{{ContentRef: ref, EvidenceRef: evidenceRef}}},
	})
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
	for _, owner := range []preservation.Owner{preservation.OwnerSocial, preservation.OwnerIM, preservation.OwnerReview, preservation.OwnerBuyer, preservation.OwnerCatalog} {
		if err := s.pres.SetUntil(ctx, owner, holder, until); err != nil {
			return err
		}
	}
	return nil
}

// ValidateReverse 檢查撤銷輸入的形狀並正規化原因（去頭尾空白）；不查資料庫。
func ValidateReverse(in model.ReverseInput) (model.ReverseInput, error) {
	switch {
	case in.CaseID == uuid.UUID{}:
		return in, apperr.InvalidInputOn([]string{"CaseID"}, "%s", text.ReverseCaseRequired())
	case in.Actor.AdminID <= 0:
		return in, errors.New("moderation：撤銷隱藏的 Actor.AdminID 不是正數，handler 沒有帶管理員")
	case in.Actor.Action == "":
		return in, errors.New("moderation：撤銷隱藏的 Actor.Action 空白，handler 沒有帶 procedure 名稱")
	}
	in.Reason = trimtext.Trim(in.Reason)
	if n := utf8.RuneCountInString(in.Reason); n < 1 || n > model.MaxTextRunes {
		return in, apperr.InvalidInputOn([]string{"Reason"}, "%s", text.ReverseReasonRequired(text.ReverseReasonRequiredArgs{Max: model.MaxTextRunes}))
	}
	return in, nil
}

// Reverse 撤銷一個已結案的 HIDE 決定：案件維持結案、決定不改，撤銷記在案件上（reversed_*）；同 transaction 呼叫擁有內容的模組還原這個案件造成的隱藏
// （review、im、social 的 Restore，帶來源參照），並寫後台動作紀錄。順序同 Decide：先讀案件（不鎖）、再呼叫擁有內容的模組（鎖內容列）、最後寫 moderation 自己的列。
// 案件不存在回 NotFound；案件還在進行中、處置不是 HIDE 或已撤銷過回 FailedPrecondition；擁有者模組沒有未還原的隱藏、或未還原的隱藏不是這個案件造成的（冪等隱藏沿用別案的那一筆）時回它的 FailedPrecondition，什麼都不寫；內容已被清除時照常記下撤銷（稽核 detail 的 restored 為 false，實際還原了才是 true）。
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
			return apperr.NotFound("%s", text.CaseNotFound())
		}
		if err != nil {
			return fmt.Errorf("moderation：讀取案件 %s：%w", in.CaseID, err)
		}
		c := view.Case(row)
		if c.ClosedAt == nil || c.Action == nil || *c.Action != model.ActionHide {
			return apperr.FailedPrecondition("%s", text.ReverseNotHide())
		}
		if c.Reversal != nil {
			return apperr.FailedPrecondition("%s", text.ReverseAlreadyReversed())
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
			return apperr.FailedPrecondition("%s", text.ReverseAlreadyReversed())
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
		return false, apperr.FailedPrecondition("%s", text.ReverseNotHide())
	}
	if apperr.KindOf(err) == apperr.KindNotFound {
		return false, nil
	}
	return err == nil, err
}
