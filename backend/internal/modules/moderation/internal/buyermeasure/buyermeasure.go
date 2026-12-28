package buyermeasure

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/endnotice"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/ledger"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/retain"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const statementMaxRunes = 2000

type Buyers interface {
	AccountIDByBuyerID(ctx context.Context, buyerID int64) (int64, error)
	LockNotClosed(ctx context.Context, buyerID int64) error
	LockAnyStint(ctx context.Context, buyerID int64) error
	LockExisting(ctx context.Context, buyerIDs []int64) ([]int64, error)
	RestrictBuyer(ctx context.Context, in buyer.RestrictInput) error
	RescheduleRestriction(ctx context.Context, buyerID int64, measureID uuid.UUID, endsAt *time.Time) error
	LiftRestriction(ctx context.Context, buyerID int64, measureID uuid.UUID, at time.Time) error
}

type Accounts interface {
	Account(ctx context.Context, id int64) (identity.Account, error)
	LockAccount(ctx context.Context, accountID int64) (bool, error)
	SuspendAccount(ctx context.Context, in identity.SuspendInput) error
	RescheduleSuspension(ctx context.Context, accountID int64, measureID uuid.UUID, endsAt *time.Time) error
	UnsuspendAccount(ctx context.Context, accountID int64, measureID uuid.UUID, at time.Time) error
}

type Stores interface {
	CurrentStore(ctx context.Context, accountID int64) (seller.Store, error)
}

type Content interface {
	ApplyTakedown(context.Context, contentaction.Takedown) (map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef, error)
	ReleaseBuyerTakedown(context.Context, contentaction.Release) (bool, error)
}

type Deps struct {
	DB       *db.DB
	Content  Content
	Events   *events.Bus
	Buyers   Buyers
	Accounts Accounts
	Stores   Stores
	Jobs     jobs.Enqueuer
	Retain   *retain.Retainer
	Audit    *adminaudit.Log
	Now      func() time.Time
}

const statusEnforced = string(sanction.MeasureStatusEnforced)

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func (s *Service) now() time.Time { return s.d.Now().UTC().Truncate(time.Microsecond) }

func atMicrosecond(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.UTC().Truncate(time.Microsecond)
	return &v
}

func checkActor(a adminaudit.Actor) error {
	if a.AdminID <= 0 || a.Action == "" {
		return errors.New("moderation：買家措施的 Actor 沒有管理員或 procedure 名稱")
	}
	return nil
}

func checkPeriod(ctx context.Context, kind Kind, p Period) error {
	if !kind.HasPeriod() {
		if p.EndsAt != nil || p.UntilLifted {
			return apperr.ForUser(apperr.KindInvalidInput, text.ActionUnavailableKindHasNoEndTime()).On("EndsAt")
		}
		return nil
	}
	if (p.EndsAt != nil) == p.UntilLifted {
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureBuyerPeriodRequired()).On("EndsAt")
	}
	return nil
}

func checkFuture(endsAt *time.Time, now time.Time) error {
	if endsAt != nil && !endsAt.After(now) {
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureEndsInPast()).On("EndsAt")
	}
	return nil
}

func validateCreate(ctx context.Context, in *CreateInput) error {
	if err := checkActor(in.Actor); err != nil {
		return err
	}
	if err := sanction.Positive(in.BuyerID); err != nil {
		return err
	}
	if !in.Kind.creatable(in.Content, in.CaseID) {
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureKindInvalid()).On("Kind")
	}
	if !model.ActionWarn.BuyerContentCategoryAllowed(in.Category) {
		return apperr.ForUser(apperr.KindInvalidInput, text.DecideCategoryNotForAction()).On("Category")
	}
	if !slices.Contains(sanction.SeverityValues(), sanction.Severity(in.Severity)) {
		return apperr.ForUser(apperr.KindInvalidInput, text.DecideSeverityInvalid()).On("Severity")
	}
	var err error
	if in.Statement, err = sanction.Required(in.Statement, statementMaxRunes, "Statement", func(n int) uitext.Message {
		return text.MeasureBuyerStatementLength(text.MeasureBuyerStatementLengthArgs{Max: n})
	}); err != nil {
		return err
	}
	in.Period.EndsAt = atMicrosecond(in.Period.EndsAt)
	return checkPeriod(ctx, in.Kind, in.Period)
}

func requestHash(in CreateInput) []byte {
	var endsAt, caseID string
	if in.Period.EndsAt != nil {
		endsAt = in.Period.EndsAt.UTC().Format(time.RFC3339Nano)
	}
	if in.CaseID != nil {
		caseID = in.CaseID.String()
	}
	return idempotency.Hash("buyer", strconv.FormatInt(in.BuyerID, 10), string(in.Kind), string(in.Category), in.Severity, in.Statement,
		endsAt, strconv.FormatBool(in.Period.UntilLifted), caseID)
}

func (s *Service) Create(ctx context.Context, in CreateInput) (CreateResult, error) {
	if in.CaseID != nil {
		return CreateResult{}, errCaseNeedsLock()
	}
	return s.createAudited(ctx, in, nil)
}

func (s *Service) CreateForCase(ctx context.Context, in CreateInput, ownRows func(context.Context) error) (CreateResult, error) {
	if in.CaseID == nil || ownRows == nil {
		return CreateResult{}, errCaseNeedsLock()
	}
	return s.createAudited(ctx, in, ownRows)
}

func errCaseNeedsLock() error {
	return errors.New("moderation：帶案件的措施要經過鎖住案件的路徑")
}

func (s *Service) createAudited(ctx context.Context, in CreateInput, ownRows func(context.Context) error) (CreateResult, error) {
	if err := validateCreate(ctx, &in); err != nil {
		return CreateResult{}, err
	}
	var out CreateResult
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		var err error
		var linked *uuid.UUID
		out, linked, err = s.create(ctx, in, ownRows)
		if err != nil || out.Replayed {
			return err
		}
		detail := map[string]any{"buyer_id": in.BuyerID, "kind": string(in.Kind)}
		if in.CaseID != nil {
			detail["case_id"] = in.CaseID.String()
		}
		if linked != nil {
			detail["linked_case_id"] = linked.String()
		}
		return s.audit(ctx, in.Actor, out.Measure.ID, detail)
	})
	return out, err
}

func (s *Service) CreateInTx(ctx context.Context, in CreateInput, ownRows func(context.Context) error) (CreateResult, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return CreateResult{}, errors.New("moderation：CreateInTx 必須在呼叫方的 transaction 內呼叫")
	}
	if in.RequestID != nil {
		return CreateResult{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "request_id is not accepted when creating inside the caller transaction").On("RequestID")
	}
	if err := validateCreate(ctx, &in); err != nil {
		return CreateResult{}, err
	}
	if in.CaseID == nil || ownRows == nil {
		return CreateResult{}, errCaseNeedsLock()
	}
	out, _, err := s.create(ctx, in, ownRows)
	return out, err
}

func (s *Service) create(ctx context.Context, in CreateInput, ownRows func(context.Context) error) (CreateResult, *uuid.UUID, error) {
	q := s.q(ctx)
	accountID, err := s.d.Buyers.AccountIDByBuyerID(ctx, in.BuyerID)
	if err != nil {
		return CreateResult{}, nil, err
	}
	deleted, err := s.d.Accounts.LockAccount(ctx, accountID)
	if err != nil {
		return CreateResult{}, nil, err
	}
	var hash []byte
	if in.RequestID != nil {
		hash = requestHash(in)
		row, err := q.MeasureByAdminRequest(ctx, store.MeasureByAdminRequestParams{AdminID: &in.Actor.AdminID, RequestID: in.RequestID})
		switch {
		case err == nil:
			if !bytes.Equal(row.RequestHash, hash) {
				return CreateResult{}, nil, errRequestReused()
			}
			m, err := s.read(ctx, row.ID)
			return CreateResult{Measure: m, Replayed: true}, nil, err
		case !errors.Is(err, pgx.ErrNoRows):
			return CreateResult{}, nil, err
		}
	}
	if deleted && !in.Kind.recordOnly() {
		return CreateResult{}, nil, errAccountDeleted(ctx)
	}
	lockBuyer := s.d.Buyers.LockNotClosed
	if in.Kind.recordOnly() {
		lockBuyer = s.d.Buyers.LockAnyStint
	}
	if err := lockBuyer(ctx, in.BuyerID); err != nil {
		return CreateResult{}, nil, err
	}
	if in.Kind == Suspension {
		if err := s.refuseStoreOwner(ctx, accountID); err != nil {
			return CreateResult{}, nil, err
		}
	}
	now := s.now()
	if err := checkFuture(in.Period.EndsAt, now); err != nil {
		return CreateResult{}, nil, err
	}
	measureID, findingID := uuid.NewV7(), uuid.NewV7()
	switch in.Kind {
	case Restriction:
		err = s.d.Buyers.RestrictBuyer(ctx, buyer.RestrictInput{MeasureID: measureID, BuyerID: in.BuyerID, At: now, EndsAt: in.Period.EndsAt})
	case Suspension:
		err = s.d.Accounts.SuspendAccount(ctx, identity.SuspendInput{MeasureID: measureID, AccountID: accountID, At: now, EndsAt: in.Period.EndsAt})
	case Takedown:
		err = s.applyTakedown(ctx, in, measureID, accountID, now)
	case Warning:
	}
	if err != nil {
		return CreateResult{}, nil, err
	}
	if ownRows != nil {
		if err := ownRows(ctx); err != nil {
			return CreateResult{}, nil, err
		}
	}
	var linked *uuid.UUID
	if in.CaseID == nil {
		id, err := q.LockOpenBuyerCase(ctx, &in.BuyerID)
		switch {
		case err == nil:
			linked = &id
			if err := q.BumpCaseVersion(ctx, id); err != nil {
				return CreateResult{}, nil, fmt.Errorf("moderation：前進案件版本：%w", err)
			}
		case !errors.Is(err, pgx.ErrNoRows):
			return CreateResult{}, nil, fmt.Errorf("moderation：鎖買家的進行中案件：%w", err)
		}
	}
	if _, err := ledger.AddFinding(ctx, q, ledger.Finding{Violation: store.InsertViolationParams{
		ID: findingID, BuyerID: &in.BuyerID, AccountID: accountID, CaseID: in.CaseID, Category: string(in.Category), Severity: in.Severity,
		OriginMeasureID: measureID, AdminID: in.Actor.AdminID, Now: now,
	}}); err != nil {
		return CreateResult{}, nil, fmt.Errorf("moderation：寫入買家認定：%w", err)
	}
	row, err := ledger.AddMeasure(ctx, q, store.InsertMeasureParams{
		ID: measureID, AccountID: accountID, BuyerID: &in.BuyerID, Kind: string(in.Kind), Basis: string(sanction.BasisViolation),
		LeadFindingID: &findingID, Statement: in.Statement, StartsAt: now, EndsAt: in.Period.EndsAt, RequestID: in.RequestID, RequestHash: hash,
		AdminID: &in.Actor.AdminID, AutomatedDecision: string(sanction.AutomatedDecisionNot), Now: now,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return CreateResult{}, nil, errRequestReused()
	}
	if err != nil {
		return CreateResult{}, nil, fmt.Errorf("moderation：寫入買家措施：%w", err)
	}
	if err := ledger.Cite(ctx, q, measureID, findingID); err != nil {
		return CreateResult{}, nil, fmt.Errorf("moderation：寫入措施的認定：%w", err)
	}
	var contentKind contentkind.Kind
	if in.Content != nil {
		contentKind = in.Content.Kind
		if err := q.InsertMeasureContents(ctx, contentParams(measureID, *in.Content)); err != nil {
			return CreateResult{}, nil, fmt.Errorf("moderation：寫入下架的內容：%w", err)
		}
	}
	if err := s.linkCase(ctx, q, in, measureID, linked, now); err != nil {
		return CreateResult{}, nil, err
	}
	if err := endnotice.Schedule(ctx, s.d.Jobs, measureID, in.Period.EndsAt); err != nil {
		return CreateResult{}, nil, err
	}
	if deleted {
		return CreateResult{Measure: measureOf(row, in.Category)}, linked, nil
	}
	other, err := s.otherActive(ctx, in.BuyerID, measureID, now)
	if err != nil {
		return CreateResult{}, nil, err
	}
	if err := events.Publish(ctx, s.d.Events, BuyerMeasureCreated{
		EventID: uuid.NewV7(), OccurredAt: now, MeasureID: measureID, BuyerID: in.BuyerID, AccountID: accountID, Kind: in.Kind,
		Category: in.Category, EndsAt: in.Period.EndsAt, OtherActive: other, AppealDeadline: appealDeadline(now, now, false), ContentKind: contentKind,
	}); err != nil {
		return CreateResult{}, nil, err
	}
	return CreateResult{Measure: measureOf(row, in.Category)}, linked, nil
}

func (s *Service) applyTakedown(ctx context.Context, in CreateInput, measureID uuid.UUID, accountID int64, now time.Time) error {
	ref := in.Content.ContentRef
	snapshots := map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef{}
	if in.Content.EvidenceRef != nil {
		snapshots[ref] = *in.Content.EvidenceRef
	}
	_, err := s.d.Content.ApplyTakedown(ctx, contentaction.Takedown{
		MeasureID: measureID, BuyerID: in.BuyerID, AccountID: accountID, PrimaryCategory: in.Category, OccurredAt: now,
		Contents: []contentkind.ContentRef{ref}, EvidenceSnapshots: snapshots,
	})
	return err
}

func contentParams(measureID uuid.UUID, c sanction.TakedownContent) store.InsertMeasureContentsParams {
	var ref contentkind.EvidenceSnapshotRef
	if c.EvidenceRef != nil {
		ref = *c.EvidenceRef
	}
	return store.InsertMeasureContentsParams{
		MeasureID: measureID, Kinds: []string{string(c.Kind)}, Ids: []uuid.UUID{c.ID},
		EvidenceOwnerKinds: []string{string(ref.OwnerKind)}, EvidenceSnapshotIds: []uuid.UUID{ref.SnapshotID},
	}
}

func (s *Service) releaseContent(ctx context.Context, measureID uuid.UUID) (contentkind.Kind, bool, error) {
	rows, err := s.q(ctx).MeasureContentRefs(ctx, measureID)
	if err != nil {
		return "", false, fmt.Errorf("moderation：讀取下架的內容：%w", err)
	}
	if len(rows) == 0 {
		return "", false, fmt.Errorf("moderation：內容下架 %s 沒有內容", measureID)
	}
	release := contentaction.Release{MeasureID: measureID}
	for _, r := range rows {
		release.Contents = append(release.Contents, contentkind.ContentRef{Kind: contentkind.Kind(r.ContentKind), ID: r.ContentID})
	}
	visible, err := s.d.Content.ReleaseBuyerTakedown(ctx, release)
	if err != nil {
		return "", false, err
	}
	return release.Contents[0].Kind, visible, nil
}

func (s *Service) linkCase(ctx context.Context, q *store.Queries, in CreateInput, measureID uuid.UUID, linked *uuid.UUID, now time.Time) error {
	link := ledger.CaseLink{MeasureID: measureID, AdminID: in.Actor.AdminID, At: now}
	switch {
	case in.CaseID != nil:
		link.CaseID, link.Relation = *in.CaseID, model.RelationCreated
	case linked != nil:
		link.CaseID, link.Relation = *linked, model.RelationLinked
	default:
		return nil
	}
	if err := ledger.LinkCase(ctx, q, link); err != nil {
		return fmt.Errorf("moderation：寫入案件的處分關聯：%w", err)
	}
	return nil
}

func (s *Service) refuseStoreOwner(ctx context.Context, accountID int64) error {
	_, err := s.d.Stores.CurrentStore(ctx, accountID)
	switch {
	case err == nil:
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "account owns a store and cannot be suspended; restrict the buyer instead").
			WithReason(apperr.ReasonAccountHasStore)
	case apperr.KindOf(err) != apperr.KindNotFound:
		return err
	}
	return nil
}

func (s *Service) otherActive(ctx context.Context, buyerID int64, measureID uuid.UUID, now time.Time) (bool, error) {
	other, err := s.q(ctx).BuyerHasOtherActiveMeasure(ctx, store.BuyerHasOtherActiveMeasureParams{BuyerID: &buyerID, MeasureID: measureID, Now: now})
	if err != nil {
		return false, fmt.Errorf("moderation：讀取其他生效中的買家措施：%w", err)
	}
	return other, nil
}

type locked struct {
	row     store.ModerationMeasure
	deleted bool
}

func (s *Service) lockForChange(ctx context.Context, measureID uuid.UUID, version int64) (locked, error) {
	q := s.q(ctx)
	row, err := q.BuyerMeasureByID(ctx, measureID)
	if errors.Is(err, pgx.ErrNoRows) {
		return locked{}, errNotFound(ctx)
	}
	if err != nil {
		return locked{}, err
	}
	deleted, err := s.d.Accounts.LockAccount(ctx, row.AccountID)
	if err != nil {
		return locked{}, err
	}
	if row, err = q.BuyerMeasureByID(ctx, measureID); err != nil {
		return locked{}, err
	}
	if row.Version != version {
		return locked{}, errVersion()
	}
	return locked{row: row, deleted: deleted}, nil
}

func (s *Service) Update(ctx context.Context, in UpdateInput) (Measure, error) {
	if err := checkActor(in.Actor); err != nil {
		return Measure{}, err
	}
	if in.ExpectedVersion <= 0 {
		return Measure{}, errExpectedVersion()
	}
	in.Period.EndsAt = atMicrosecond(in.Period.EndsAt)
	var out Measure
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		l, err := s.lockForChange(ctx, in.MeasureID, in.ExpectedVersion)
		if err != nil {
			return err
		}
		row := l.row
		kind, buyerID := Kind(row.Kind), *row.BuyerID
		now := s.now()
		if reasons := viewOf(row, now).ExtendUnavailableReasons(); len(reasons) > 0 {
			if reasons[0] == sanction.ActionReasonNotActive {
				return apperr.ForUser(apperr.KindFailedPrecondition, text.MeasureBuyerEnded())
			}
			return apperr.ForUser(apperr.KindFailedPrecondition, sanction.ActionUnavailableText(reasons[0], sanction.MeasureActionExtend))
		}
		if err := checkPeriod(ctx, kind, in.Period); err != nil {
			return err
		}
		if err := checkFuture(in.Period.EndsAt, now); err != nil {
			return err
		}
		if sameEnd(row.EndsAt, in.Period.EndsAt) {
			out, err = s.read(ctx, row.ID)
			return err
		}
		if l.deleted {
			return errAccountDeleted(ctx)
		}
		if err := s.d.Buyers.LockNotClosed(ctx, buyerID); err != nil {
			return err
		}
		if kind == Restriction {
			err = s.d.Buyers.RescheduleRestriction(ctx, buyerID, row.ID, in.Period.EndsAt)
		} else {
			err = s.d.Accounts.RescheduleSuspension(ctx, row.AccountID, row.ID, in.Period.EndsAt)
		}
		if err != nil {
			return err
		}
		updated, err := ledger.Revise(ctx, s.q(ctx), store.AdvanceMeasureRevisionParams{
			ID: row.ID, ExpectedVersion: row.Version, Statement: row.Statement, EndsAt: in.Period.EndsAt, AdminID: &in.Actor.AdminID, Now: now,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersion()
		}
		if err != nil {
			return fmt.Errorf("moderation：改買家措施期限：%w", err)
		}
		if err := endnotice.Schedule(ctx, s.d.Jobs, row.ID, in.Period.EndsAt); err != nil {
			return err
		}
		other, err := s.otherActive(ctx, buyerID, row.ID, now)
		if err != nil {
			return err
		}
		deadline, err := s.openAppealDeadline(ctx, row.ID, row.CreatedAt, now)
		if err != nil {
			return err
		}
		if err := events.Publish(ctx, s.d.Events, BuyerMeasureRevised{
			EventID: uuid.NewV7(), OccurredAt: now, MeasureID: row.ID, BuyerID: buyerID, AccountID: row.AccountID, Kind: kind,
			Revision: updated.CurrentRevision, EndsAt: in.Period.EndsAt, OtherActive: other, AppealDeadline: deadline,
		}); err != nil {
			return err
		}
		if out, err = s.read(ctx, row.ID); err != nil {
			return err
		}
		return s.audit(ctx, in.Actor, row.ID, map[string]any{"revision": updated.CurrentRevision})
	})
	return out, err
}

func sameEnd(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

func (s *Service) Revoke(ctx context.Context, in RevokeInput) (Measure, error) {
	if err := checkActor(in.Actor); err != nil {
		return Measure{}, err
	}
	if in.ExpectedVersion <= 0 {
		return Measure{}, errExpectedVersion()
	}
	if err := sanction.OneOf(in.Reason, sanction.ManualRevokeReasonValues(), "Reason", apperr.ForUser(apperr.KindInvalidInput, text.MeasureRevokeReasonInvalid())); err != nil {
		return Measure{}, err
	}
	var out Measure
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		l, err := s.lockForChange(ctx, in.MeasureID, in.ExpectedVersion)
		if err != nil {
			return err
		}
		row := l.row
		if err := s.revokeLocked(ctx, l, in.Reason, in.Actor.AdminID, nil); err != nil {
			return err
		}
		if out, err = s.read(ctx, row.ID); err != nil {
			return err
		}
		return s.audit(ctx, in.Actor, row.ID, map[string]any{"reason": string(in.Reason)})
	})
	return out, err
}

func (s *Service) revokeLocked(ctx context.Context, l locked, reason sanction.RevokeReason, adminID int64, decide func(context.Context) error) error {
	row := l.row
	kind, buyerID := Kind(row.Kind), *row.BuyerID
	if reasons := viewOf(row, s.now()).RevokeUnavailableReasons(); len(reasons) > 0 {
		return apperr.ForUser(apperr.KindFailedPrecondition, sanction.ActionUnavailableText(reasons[0], sanction.MeasureActionRevoke))
	}
	if _, err := s.d.Buyers.LockExisting(ctx, []int64{buyerID}); err != nil {
		return err
	}
	now := s.now()
	var err error
	var contentKind contentkind.Kind
	var contentVisible bool
	switch kind {
	case Takedown:
		contentKind, contentVisible, err = s.releaseContent(ctx, row.ID)
	case Restriction:
		err = s.d.Buyers.LiftRestriction(ctx, buyerID, row.ID, now)
	case Suspension:
		err = s.d.Accounts.UnsuspendAccount(ctx, row.AccountID, row.ID, now)
	case Warning:
	}
	if err != nil {
		return err
	}
	cases, err := s.lockAppealCases(ctx, []uuid.UUID{row.ID})
	if err != nil {
		return err
	}
	q := s.q(ctx)
	findings, err := q.BuyerMeasureViolations(ctx, row.ID)
	if err != nil {
		return err
	}
	ids := make([]uuid.UUID, len(findings))
	for i, f := range findings {
		ids[i] = f.ID
	}
	if _, err := q.RevokeViolations(ctx, store.RevokeViolationsParams{Ids: ids, Reason: string(reason), AdminID: &adminID, Now: now}); err != nil {
		return fmt.Errorf("moderation：撤銷買家認定：%w", err)
	}
	if _, err := q.RevokeMeasure(ctx, store.RevokeMeasureParams{
		ID: row.ID, ExpectedVersion: row.Version, Reason: string(reason), AdminID: &adminID, Now: now,
	}); errors.Is(err, pgx.ErrNoRows) {
		return errVersion()
	} else if err != nil {
		return fmt.Errorf("moderation：撤銷買家措施：%w", err)
	}
	if decide != nil {
		if err := decide(ctx); err != nil {
			return err
		}
	}
	closed, err := q.CloseRequests(ctx, store.CloseRequestsParams{MeasureIds: []uuid.UUID{row.ID}, AdminID: &adminID, Now: now})
	if err != nil {
		return fmt.Errorf("moderation：關閉待決的申覆：%w", err)
	}
	if decide != nil || len(closed) > 0 {
		if err := s.d.Retain.CasesSettled(ctx, cases); err != nil {
			return err
		}
	}
	if l.deleted {
		return nil
	}
	other, err := s.otherActive(ctx, buyerID, row.ID, now)
	if err != nil {
		return err
	}
	return events.Publish(ctx, s.d.Events, BuyerMeasureEnded{
		EventID: uuid.NewV7(), OccurredAt: now, MeasureID: row.ID, BuyerID: buyerID, AccountID: row.AccountID, Kind: kind,
		Cause: EndRevoked, Reason: reason, OtherActive: other, ContentKind: contentKind, ContentVisible: contentVisible,
	})
}

func (s *Service) Measure(ctx context.Context, measureID uuid.UUID) (Measure, error) {
	var out Measure
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.read(ctx, measureID)
		return err
	})
	return out, err
}

func (s *Service) read(ctx context.Context, measureID uuid.UUID) (Measure, error) {
	q := s.q(ctx)
	row, err := q.BuyerMeasureByID(ctx, measureID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Measure{}, errNotFound(ctx)
	}
	if err != nil {
		return Measure{}, err
	}
	findings, err := q.BuyerMeasureViolations(ctx, measureID)
	if err != nil {
		return Measure{}, err
	}
	if len(findings) == 0 {
		return Measure{}, fmt.Errorf("moderation：買家措施 %s 沒有認定", measureID)
	}
	return measureOf(row, policy.Category(findings[0].Category)), nil
}

func measureOf(row store.ModerationMeasure, category policy.Category) Measure {
	return Measure{
		ID: row.ID, BuyerID: *row.BuyerID, AccountID: row.AccountID, Kind: Kind(row.Kind), Category: category, Statement: row.Statement,
		Status: sanction.MeasureStatus(row.Status), Version: row.Version, StartsAt: row.StartsAt, EndsAt: row.EndsAt, RevokedAt: row.RevokedAt,
	}
}

func (s *Service) audit(ctx context.Context, actor adminaudit.Actor, measureID uuid.UUID, detail map[string]any) error {
	return s.d.Audit.Record(ctx, adminaudit.Entry{Actor: actor, TargetType: "measure", TargetID: measureID.String(), Detail: detail})
}

func errNotFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, text.MeasureNotFound(uitext.LocaleFrom(ctx)))
}

func errVersion() error {
	return apperr.DeveloperOnly(apperr.KindVersionConflict, "measure was modified")
}

func errExpectedVersion() error {
	return apperr.DeveloperOnly(apperr.KindInvalidInput, "expected version is required").On("ExpectedVersion")
}

func errRequestReused() error {
	return apperr.DeveloperOnly(apperr.KindInvalidInput, "request_id was already used for a different request").On("RequestID")
}

func errAccountDeleted(ctx context.Context) error {
	return apperr.ForUser(apperr.KindFailedPrecondition, text.MeasureBuyerAccountDeleted())
}
