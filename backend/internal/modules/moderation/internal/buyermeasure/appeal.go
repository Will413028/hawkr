package buyermeasure

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"cmp"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type SubmitAppealInput struct {
	AccountID     ids.AccountID
	BuyerID       ids.BuyerID
	EnforcementID ids.MeasureID
	Reason        string
	RequestID     uuid.UUID
}

const appealReasonMaxRunes = 2000

type AppealSubject struct {
	Buyer     bool
	MeasureID ids.MeasureID
}

func (s *Service) AppealSubject(ctx context.Context, requestID ids.MeasureRequestID) (AppealSubject, error) {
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
		out = AppealSubject{Buyer: request.BuyerID != nil, MeasureID: request.MeasureID}
		return nil
	})
	return out, err
}

func ErrRevokeFindingsFixed() error {
	return apperr.ForUser(apperr.KindInvalidInput, text.MeasureBuyerRevokeFindingsFixed()).On("RevokeFindings")
}

func (s *Service) lockAppealCases(ctx context.Context, measureIDs []ids.MeasureID) ([]ids.CaseID, error) {
	if len(measureIDs) == 0 {
		return nil, nil
	}
	caseIDs, err := s.d.Retain.CasesAffectedByAppealOf(ctx, measureIDs)
	if err != nil {
		return nil, err
	}
	if len(caseIDs) == 0 {
		return nil, nil
	}
	locked, err := s.q(ctx).LockCasesByID(ctx, ids.UUIDs(caseIDs))
	if err != nil {
		return nil, fmt.Errorf("moderation：鎖申覆相關的案件：%w", err)
	}
	return locked, nil
}

func (s *Service) SubmitAppeal(ctx context.Context, in SubmitAppealInput) (Enforcement, error) {
	if err := cmp.Or(sanction.Positive(in.BuyerID), sanction.NonNil(in.AccountID)); err != nil {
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
		q := s.q(ctx)
		existing, err := q.RequestByBuyerRequestID(ctx, store.RequestByBuyerRequestIDParams{BuyerID: in.BuyerID.UUID(), RequestID: in.RequestID})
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
		cases, err := s.lockAppealCases(ctx, []ids.MeasureID{target.ID})
		if err != nil {
			return err
		}
		if _, err := q.BuyerMeasureForUpdate(ctx, target.ID); err != nil {
			return err
		}
		if target, err = s.enforcement(ctx, in.BuyerID, in.EnforcementID); err != nil {
			return err
		}
		if err := appealRefusal(l, target); err != nil {
			return err
		}
		now := s.now()
		row, err := q.BuyerMeasureByID(ctx, target.ID)
		if err != nil {
			return err
		}
		if _, err := q.TouchMeasure(ctx, store.TouchMeasureParams{ID: row.ID, ExpectedVersion: row.Version, Now: now}); err != nil {
			return fmt.Errorf("moderation：前進措施版本：%w", err)
		}
		if _, err := q.InsertMeasureRequest(ctx, store.InsertMeasureRequestParams{
			ID: uuid.NewV7(), BuyerID: new(in.BuyerID.UUID()), RequestID: &in.RequestID, Kind: string(sanction.RequestKindAppeal), Reason: reason,
			Revision: row.CurrentRevision, Now: now, MeasureID: row.ID,
		}); err != nil {
			return fmt.Errorf("moderation：寫入申覆：%w", err)
		}
		if err := s.d.Retain.CasesUnderAppeal(ctx, cases); err != nil {
			return err
		}
		out, err = s.enforcement(ctx, in.BuyerID, in.EnforcementID)
		return err
	})
	return out, err
}

func requestTargets(r store.ModerationMeasureRequest, enforcementID ids.MeasureID) bool {
	return r.MeasureID == enforcementID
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

func (s *Service) pendingAppeal(ctx context.Context, requestID ids.MeasureRequestID) (store.ModerationMeasureRequest, error) {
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
		ID: in.RequestID, State: string(in.Outcome), Reason: in.Reason, AdminID: in.AdminID.UUID(), Now: s.now(),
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
		l, err := s.lockForChange(ctx, request.MeasureID, in.ExpectedVersion)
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
			cases, err := s.lockAppealCases(ctx, []ids.MeasureID{row.ID})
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
			AccountID: row.AccountID, Kind: enforcementKind(Kind(row.Kind)), Outcome: in.Outcome,
		}); err != nil {
			return err
		}
		return s.audit(ctx, adminaudit.Actor{AdminID: in.AdminID, Action: in.Action}, row.ID, map[string]any{"outcome": string(in.Outcome)})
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

func (s *Service) openAppealDeadline(ctx context.Context, measureID ids.MeasureID, createdAt, now time.Time) (*time.Time, error) {
	requests, err := s.q(ctx).RequestsByMeasures(ctx, []uuid.UUID{measureID.UUID()})
	if err != nil {
		return nil, fmt.Errorf("moderation：讀取措施 %s 的申覆：%w", measureID, err)
	}
	appealed := slices.ContainsFunc(requests, func(r store.ModerationMeasureRequest) bool {
		return r.Kind == string(sanction.RequestKindAppeal)
	})
	return appealDeadline(createdAt, now, appealed), nil
}
