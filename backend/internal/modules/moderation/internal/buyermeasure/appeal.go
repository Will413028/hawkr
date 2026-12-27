package buyermeasure

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type SubmitAppealInput struct {
	AccountID     int64
	BuyerID       int64
	EnforcementID uuid.UUID
	Reason        string
	RequestID     uuid.UUID
}

type RestoreHidden func(ctx context.Context, caseID, violationID uuid.UUID, adminID int64, reason string) error

const appealReasonMaxRunes = 2000

type AppealSubject struct {
	Hide      bool
	Buyer     bool
	MeasureID uuid.UUID
}

func (s *Service) AppealSubject(ctx context.Context, requestID uuid.UUID) (AppealSubject, error) {
	var out AppealSubject
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		request, err := s.q(ctx).RequestByID(ctx, requestID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoPendingAppeal()
		}
		if err != nil {
			return err
		}
		if request.Kind != string(sanction.RequestKindAppeal) {
			return errNoPendingAppeal()
		}
		if request.MeasureID == nil {
			out = AppealSubject{Hide: true}
			return nil
		}
		out = AppealSubject{Buyer: request.BuyerID != nil, MeasureID: *request.MeasureID}
		return nil
	})
	return out, err
}

func ErrRevokeFindingsFixed() error {
	return apperr.ForUser(apperr.KindInvalidInput, text.MeasureBuyerRevokeFindingsFixed()).On("RevokeFindings")
}

func (s *Service) lockAppealCases(ctx context.Context, measureIDs, violationIDs []uuid.UUID) ([]uuid.UUID, error) {
	q := s.q(ctx)
	var ids []uuid.UUID
	if len(measureIDs) > 0 {
		cases, err := s.d.Retain.CasesAffectedByAppealOf(ctx, measureIDs)
		if err != nil {
			return nil, err
		}
		ids = append(ids, cases...)
	}
	if len(violationIDs) > 0 {
		cases, err := q.CasesOfViolations(ctx, violationIDs)
		if err != nil {
			return nil, err
		}
		ids = append(ids, cases...)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	locked, err := q.LockCasesByID(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("moderation：鎖申覆相關的案件：%w", err)
	}
	return locked, nil
}

func (s *Service) SubmitAppeal(ctx context.Context, in SubmitAppealInput) (Enforcement, error) {
	if err := sanction.Positive(in.AccountID, in.BuyerID); err != nil {
		return Enforcement{}, err
	}
	l := uitext.LocaleFrom(ctx)
	if in.RequestID == (uuid.UUID{}) {
		return Enforcement{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "request_id is required").On("RequestID")
	}
	reason, err := sanction.Required(in.Reason, appealReasonMaxRunes, "Reason", func(n int) uitext.Message {
		return text.AppealReasonLength(l, text.AppealReasonLengthArgs{Max: n})
	})
	if err != nil {
		return Enforcement{}, err
	}
	var out Enforcement
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		deleted, err := s.d.Accounts.LockAccount(ctx, in.AccountID)
		if err != nil {
			return err
		}
		if deleted {
			return errEnforcementNotFound(ctx)
		}
		if _, err := s.d.Buyers.LockExisting(ctx, []int64{in.BuyerID}); err != nil {
			return err
		}
		q := s.q(ctx)
		existing, err := q.RequestByBuyerRequestID(ctx, store.RequestByBuyerRequestIDParams{BuyerID: in.BuyerID, RequestID: in.RequestID})
		switch {
		case err == nil:
			if !requestTargets(existing, in.EnforcementID) || existing.Reason != reason {
				return errRequestReused()
			}
			out, err = s.enforcement(ctx, in.BuyerID, in.EnforcementID)
			return err
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		target, err := s.enforcement(ctx, in.BuyerID, in.EnforcementID)
		if err != nil {
			return err
		}
		var cases []uuid.UUID
		if target.Hidden == nil {
			if cases, err = s.lockAppealCases(ctx, []uuid.UUID{target.ID}, nil); err != nil {
				return err
			}
			if _, err := q.BuyerMeasureForUpdate(ctx, target.ID); err != nil {
				return err
			}
		} else {
			if cases, err = s.lockAppealCases(ctx, nil, []uuid.UUID{target.ID}); err != nil {
				return err
			}
			if _, err := q.ViolationForUpdate(ctx, target.ID); err != nil {
				return err
			}
		}
		if target, err = s.enforcement(ctx, in.BuyerID, in.EnforcementID); err != nil {
			return err
		}
		if err := appealRefusal(l, target); err != nil {
			return err
		}
		now := s.now()
		if target.Hidden == nil {
			row, err := q.BuyerMeasureByID(ctx, target.ID)
			if err != nil {
				return err
			}
			if _, err := q.TouchMeasure(ctx, store.TouchMeasureParams{ID: row.ID, ExpectedVersion: row.Version, Now: now}); err != nil {
				return fmt.Errorf("moderation：前進措施版本：%w", err)
			}
			if _, err := q.InsertMeasureRequest(ctx, store.InsertMeasureRequestParams{
				ID: uuid.NewV7(), BuyerID: &in.BuyerID, RequestID: &in.RequestID, Kind: string(sanction.RequestKindAppeal), Reason: reason,
				Revision: row.CurrentRevision, Now: now, MeasureID: row.ID,
			}); err != nil {
				return fmt.Errorf("moderation：寫入申覆：%w", err)
			}
		} else if _, err := q.InsertHideAppeal(ctx, store.InsertHideAppealParams{
			ID: uuid.NewV7(), ViolationID: target.ID, BuyerID: in.BuyerID, RequestID: in.RequestID, Reason: reason, Now: now,
		}); err != nil {
			return fmt.Errorf("moderation：寫入隱藏的申覆：%w", err)
		}
		if err := s.d.Retain.CasesUnderAppeal(ctx, cases); err != nil {
			return err
		}
		out, err = s.enforcement(ctx, in.BuyerID, in.EnforcementID)
		return err
	})
	return out, err
}

func requestTargets(r store.ModerationMeasureRequest, enforcementID uuid.UUID) bool {
	return (r.MeasureID != nil && *r.MeasureID == enforcementID) || (r.HideViolationID != nil && *r.HideViolationID == enforcementID)
}

func appealRefusal(l uitext.Locale, e Enforcement) error {
	var message uitext.Message
	switch {
	case e.State == EnforcementRevoked:
		message = text.BuyerAppealRevoked(l)
	case e.Appeal != nil:
		message = text.BuyerAppealAlreadyAppealed(l)
	case !e.CanAppeal:
		message = text.BuyerAppealWindowEnded(l)
	default:
		return nil
	}
	return apperr.ForUser(apperr.KindFailedPrecondition, message)
}

func (s *Service) pendingAppeal(ctx context.Context, requestID uuid.UUID) (store.ModerationMeasureRequest, error) {
	request, err := s.q(ctx).RequestByID(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return request, errNoPendingAppeal()
	}
	if err != nil {
		return request, err
	}
	if request.Kind != string(sanction.RequestKindAppeal) || request.State != string(sanction.RequestPending) {
		return request, errNoPendingAppeal()
	}
	return request, nil
}

func (s *Service) decideRequest(ctx context.Context, in sanction.DecideAppealInput) error {
	_, err := s.q(ctx).DecideRequest(ctx, store.DecideRequestParams{
		ID: in.RequestID, State: string(in.Outcome), Reason: in.Reason, AdminID: in.AdminID, Now: s.now(),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return errNoPendingAppeal()
	}
	return err
}

func (s *Service) publishDecided(ctx context.Context, e EnforcementAppealDecided) error {
	other, err := s.otherActive(ctx, e.BuyerID, e.EnforcementID, e.OccurredAt)
	if err != nil {
		return err
	}
	e.OtherActive = other
	return events.Publish(ctx, s.d.Events, e)
}

func (s *Service) DecideAppeal(ctx context.Context, in sanction.DecideAppealInput) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		request, err := s.pendingAppeal(ctx, in.RequestID)
		if err != nil {
			return err
		}
		if request.MeasureID == nil {
			return errNoPendingAppeal()
		}
		l, err := s.lockForChange(ctx, *request.MeasureID, in.ExpectedVersion)
		if err != nil {
			return err
		}
		if l.deleted {
			return errAccountDeleted(ctx)
		}
		if _, err := s.pendingAppeal(ctx, in.RequestID); err != nil {
			return err
		}
		row := l.row
		if in.Outcome == sanction.RequestAccepted {
			if err := s.revokeLocked(ctx, l, sanction.RevokeAppealAccepted, in.AdminID, func(ctx context.Context) error {
				return s.decideRequest(ctx, in)
			}); err != nil {
				return err
			}
		} else {
			if _, err := s.d.Buyers.LockExisting(ctx, []int64{*row.BuyerID}); err != nil {
				return err
			}
			cases, err := s.lockAppealCases(ctx, []uuid.UUID{row.ID}, nil)
			if err != nil {
				return err
			}
			now := s.now()
			if _, err := s.q(ctx).TouchMeasure(ctx, store.TouchMeasureParams{ID: row.ID, ExpectedVersion: row.Version, Now: now}); errors.Is(err, pgx.ErrNoRows) {
				return errVersion()
			} else if err != nil {
				return err
			}
			if err := s.decideRequest(ctx, in); err != nil {
				return err
			}
			if err := s.d.Retain.CasesSettled(ctx, cases); err != nil {
				return err
			}
		}
		if err := s.publishDecided(ctx, EnforcementAppealDecided{
			EventID: uuid.NewV7(), OccurredAt: s.now(), RequestID: in.RequestID, EnforcementID: row.ID, BuyerID: *row.BuyerID,
			AccountID: row.AccountID, Kind: EnforcementKind(row.Kind), Outcome: in.Outcome,
		}); err != nil {
			return err
		}
		return s.audit(ctx, adminaudit.Actor{AdminID: in.AdminID, Action: in.Action}, row.ID, map[string]any{"outcome": string(in.Outcome)})
	})
}

func (s *Service) DecideHideAppeal(ctx context.Context, in sanction.DecideAppealInput, restore RestoreHidden) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		request, err := s.pendingAppeal(ctx, in.RequestID)
		if err != nil {
			return err
		}
		if request.HideViolationID == nil {
			return errNoPendingAppeal()
		}
		q := s.q(ctx)
		finding, err := q.ViolationForHide(ctx, *request.HideViolationID)
		if err != nil {
			return fmt.Errorf("moderation：讀取認定 %s：%w", *request.HideViolationID, err)
		}
		deleted, err := s.d.Accounts.LockAccount(ctx, finding.AccountID)
		if err != nil {
			return err
		}
		if deleted {
			return errAccountDeleted(ctx)
		}
		if _, err := s.d.Buyers.LockExisting(ctx, []int64{*finding.BuyerID}); err != nil {
			return err
		}
		if _, err := s.pendingAppeal(ctx, in.RequestID); err != nil {
			return err
		}
		if finding.CaseID == nil {
			return fmt.Errorf("moderation：隱藏的認定 %s 沒有案件", finding.ID)
		}
		if in.Outcome == sanction.RequestAccepted {
			if err := restore(ctx, *finding.CaseID, finding.ID, in.AdminID, text.BuyerAppealHideRestored(uitext.ZhTW).String()); err != nil {
				return err
			}
		}
		cases, err := s.lockAppealCases(ctx, nil, []uuid.UUID{finding.ID})
		if err != nil {
			return err
		}
		locked, err := q.ViolationForUpdate(ctx, finding.ID)
		if err != nil {
			return err
		}
		now := s.now()
		if in.Outcome == sanction.RequestAccepted {
			if locked.Status != string(sanction.ViolationStatusEnforced) {
				return errNoPendingAppeal()
			}
			if _, err := q.RevokeViolations(ctx, store.RevokeViolationsParams{
				Ids: []uuid.UUID{locked.ID}, Reason: string(sanction.RevokeAppealAccepted), AdminID: &in.AdminID, Now: now,
			}); err != nil {
				return fmt.Errorf("moderation：撤銷認定 %s：%w", locked.ID, err)
			}
		}
		if err := s.decideRequest(ctx, in); err != nil {
			return err
		}
		if err := s.d.Retain.CasesSettled(ctx, cases); err != nil {
			return err
		}
		if err := s.publishDecided(ctx, EnforcementAppealDecided{
			EventID: uuid.NewV7(), OccurredAt: now, RequestID: in.RequestID, EnforcementID: finding.ID, BuyerID: *finding.BuyerID,
			AccountID: finding.AccountID, Kind: EnforcementHiddenContent, Outcome: in.Outcome,
		}); err != nil {
			return err
		}
		return s.d.Audit.Record(ctx, adminaudit.Entry{
			Actor: adminaudit.Actor{AdminID: in.AdminID, Action: in.Action}, TargetType: "moderation_case", TargetID: finding.CaseID.String(),
			Detail: map[string]any{"hide_appeal": finding.ID.String(), "outcome": string(in.Outcome)},
		})
	})
}

func errNoPendingAppeal() error {
	return apperr.ForUser(apperr.KindFailedPrecondition, text.MeasureNoPendingAppeal())
}

func appealDeadline(createdAt, now time.Time, appealed bool) *time.Time {
	deadline := sanction.AppealDeadline("", createdAt, createdAt)
	if appealed || !now.Before(deadline) {
		return nil
	}
	return &deadline
}

func (s *Service) openAppealDeadline(ctx context.Context, measureID uuid.UUID, createdAt, now time.Time) (*time.Time, error) {
	requests, err := s.q(ctx).RequestsByMeasures(ctx, []uuid.UUID{measureID})
	if err != nil {
		return nil, fmt.Errorf("moderation：讀取措施 %s 的申覆：%w", measureID, err)
	}
	appealed := slices.ContainsFunc(requests, func(r store.ModerationMeasureRequest) bool {
		return r.Kind == string(sanction.RequestKindAppeal)
	})
	return appealDeadline(createdAt, now, appealed), nil
}
