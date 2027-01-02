package measure

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/ledger"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func errAppealUnavailable(l uitext.Locale, m sanction.Measure) error {
	us := m.AppealUnavailabilities(l)
	if len(us) == 0 {
		return fmt.Errorf("seller：措施 %s 沒有不能申覆的原因，卻被判定不能申覆", m.ID)
	}
	return apperr.ForUser(apperr.KindFailedPrecondition, us[0].Message)
}

func (s *Service) SubmitAppeal(ctx context.Context, in sanction.SubmitAppealInput) (sanction.Measure, error) {
	return s.submitRequest(ctx, requestSpec{
		kind: sanction.RequestKindAppeal,
		reasonInvalid: func(l uitext.Locale, n int) uitext.Message {
			return text.AppealReasonLength(l, text.AppealReasonLengthArgs{Max: n})
		},
		allowed:           sanction.Measure.CanAppeal,
		unavailable:       errAppealUnavailable,
		retiredMeansEnded: true,
	}, in)
}

type requestSpec struct {
	kind              sanction.RequestKind
	reasonInvalid     func(uitext.Locale, int) uitext.Message
	allowed           func(sanction.Measure) bool
	unavailable       func(uitext.Locale, sanction.Measure) error
	retiredMeansEnded bool
}

func (s *Service) submitRequest(ctx context.Context, spec requestSpec, in sanction.SubmitAppealInput) (sanction.Measure, error) {
	if err := sanction.NonNil(in.AccountID); err != nil {
		return sanction.Measure{}, err
	}
	if in.ExpectedVersion <= 0 {
		return sanction.Measure{}, errExpectedVersion()
	}
	reason, err := sanction.Required(in.Reason, 2000, "Reason", func(n int) uitext.Message { return spec.reasonInvalid(uitext.LocaleFrom(ctx), n) })
	if err != nil {
		return sanction.Measure{}, err
	}
	if err := sanction.CheckEvidenceTokens(uitext.LocaleFrom(ctx), in.EvidenceTokens); err != nil {
		return sanction.Measure{}, err
	}
	current, err := s.AccountMeasure(ctx, in.AccountID, in.MeasureID)
	if err != nil {
		return sanction.Measure{}, err
	}
	if current.SellerVersion() != in.ExpectedVersion {
		return sanction.Measure{}, errMeasureVersion()
	}
	if !spec.allowed(current) {
		return sanction.Measure{}, spec.unavailable(uitext.LocaleFrom(ctx), current)
	}
	var result sanction.Measure
	err = s.retryScope(ctx, func() error {
		return s.d.DB.InTx(ctx, func(ctx context.Context) error {
			q := store.New(s.d.DB.Conn(ctx))
			locked, row, err := s.lockForRequest(ctx, q, in.MeasureID)
			if err != nil {
				return err
			}
			now := s.now()
			fresh, err := s.readRow(ctx, q, row, detailList, now)
			if err != nil {
				return err
			}
			if fresh.SellerVersion() != in.ExpectedVersion {
				return errMeasureVersion()
			}
			if !spec.allowed(fresh) {
				return spec.unavailable(uitext.LocaleFrom(ctx), fresh)
			}
			if spec.retiredMeansEnded && locked.Retired() {
				closedByThis, err := s.closedByTermination(ctx, row)
				if err != nil {
					return err
				}
				if closedByThis {
					return apperr.ForUser(apperr.KindFailedPrecondition, text.AppealUnavailableWindowEnded(uitext.LocaleFrom(ctx)))
				}
			}
			evidence, err := sanction.ConfirmEvidence(ctx, s.d.Media, media.Uploader{AccountID: in.AccountID}, in.EvidenceTokens)
			if err != nil {
				return err
			}
			var cases []ids.CaseID
			if spec.kind == sanction.RequestKindAppeal {
				if cases, err = s.lockCasesOfMeasure(ctx, q, row.ID); err != nil {
					return err
				}
			}
			touched, err := q.TouchMeasure(ctx, store.TouchMeasureParams{ID: row.ID, ExpectedVersion: row.Version, Now: now})
			if err != nil {
				return err
			}
			if fresh.MootRemediation() != nil {
				if _, err := s.closeEndedRemediations(ctx, q, []store.ModerationMeasure{row}, now); err != nil {
					return err
				}
			}
			attached := make([]store.InsertRequestEvidenceParams, len(evidence))
			for i, e := range evidence {
				attached[i] = store.InsertRequestEvidenceParams{AssetID: e.AssetID, ObjectKey: e.ObjectKey}
			}
			request, err := ledger.AddRequest(ctx, q, ledger.Request{
				Row:      store.InsertMeasureRequestParams{ID: uuid.NewV7(), MeasureID: row.ID, Kind: string(spec.kind), Reason: reason, Revision: row.CurrentRevision, Now: now},
				Evidence: attached,
			})
			if err != nil {
				return err
			}
			if result, err = s.readRow(ctx, q, touched, detailList, now); err != nil {
				return err
			}
			if row.Kind == string(sanction.MeasureTermination) && spec.kind == sanction.RequestKindAppeal {
				if err := s.holdSubmittedAppeal(ctx, row.ID, locked.AccountID, request.ID); err != nil {
					return err
				}
			}
			if err := s.retain.CasesUnderAppeal(ctx, cases); err != nil {
				return err
			}
			return events.Publish(ctx, s.d.Events, sanction.MeasureRequestSubmitted{
				EventID: uuid.NewV7(), OccurredAt: now, MeasureID: row.ID, RequestID: request.ID, Kind: spec.kind,
				StoreID: *row.StoreID, AccountID: locked.AccountID,
			})
		})
	})
	if err != nil {
		return sanction.Measure{}, err
	}
	return result, nil
}

func (s *Service) lockCasesOfMeasure(ctx context.Context, q *store.Queries, measureID ids.MeasureID) ([]ids.CaseID, error) {
	idList, err := s.retain.CasesAffectedByAppealOf(ctx, []ids.MeasureID{measureID})
	if err != nil || len(idList) == 0 {
		return nil, err
	}
	locked, err := q.LockCasesByID(ctx, ids.UUIDs(idList))
	if err != nil {
		return nil, fmt.Errorf("moderation：鎖措施 %s 的案件：%w", measureID, err)
	}
	return locked, nil
}

func (s *Service) closedByTermination(ctx context.Context, m store.ModerationMeasure) (bool, error) {
	if m.Kind != string(sanction.MeasureTermination) {
		return false, nil
	}
	return s.d.Stores.ClosedByTermination(ctx, *m.StoreID, m.ID)
}

func (s *Service) lockForRequest(ctx context.Context, q *store.Queries, measureID ids.MeasureID) (seller.StoreStanding, store.ModerationMeasure, error) {
	current, err := q.MeasureByID(ctx, measureID)
	if errors.Is(err, pgx.ErrNoRows) {
		return seller.StoreStanding{}, current, errMeasureNotFound(ctx)
	}
	if err != nil {
		return seller.StoreStanding{}, current, err
	}
	accounts := []ids.AccountID{current.AccountID}
	if current.Kind == string(sanction.MeasureTermination) {
		linked, err := q.LinkedMeasureAccounts(ctx, []uuid.UUID{measureID.UUID()})
		if err != nil {
			return seller.StoreStanding{}, current, err
		}
		accounts = append(accounts, linked...)
	}
	s.hooks.preRead()
	if current.Kind == string(sanction.MeasureTermination) {
		for _, id := range sortedUniqueAccounts(accounts) {
			if _, err := s.d.Identity.LockAccount(ctx, id); err != nil {
				return seller.StoreStanding{}, current, err
			}
		}
	}
	if err := s.d.Stores.LockAccountStores(ctx, accounts); err != nil {
		return seller.StoreStanding{}, current, err
	}
	row, err := q.MeasureByID(ctx, measureID)
	if err != nil {
		return seller.StoreStanding{}, row, err
	}
	if row.Kind == string(sanction.MeasureTermination) {
		linked, err := q.LinkedMeasureAccounts(ctx, []uuid.UUID{measureID.UUID()})
		if err != nil {
			return seller.StoreStanding{}, row, err
		}
		for _, id := range linked {
			if !slices.Contains(accounts, id) {
				return seller.StoreStanding{}, row, errScopeChanged
			}
		}
	}
	locked, err := s.d.Stores.StoreStanding(ctx, *row.StoreID)
	if err != nil {
		return seller.StoreStanding{}, row, err
	}
	s.hooks.locked()
	return locked, row, nil
}

func (s *Service) DecideAppeal(ctx context.Context, measureID ids.MeasureID, in sanction.DecideAppealInput) (sanction.Measure, error) {
	in, err := sanction.ValidateDecideAppeal(in)
	if err != nil {
		return sanction.Measure{}, err
	}
	if in.ExpectedVersion <= 0 {
		return sanction.Measure{}, errExpectedVersion()
	}
	if in.Outcome != sanction.RequestAccepted {
		if err := s.refuseCorrection(in.Correction); err != nil {
			return sanction.Measure{}, err
		}
	}
	var result sanction.Measure
	err = s.retryScope(ctx, func() error {
		var lift *liftPlan
		if in.Outcome == sanction.RequestAccepted {
			var err error
			if lift, err = s.prepareMeasureLift(ctx, sanction.CorrectionAppealAccepted, &in.AdminID, in.Correction, measureID, in.RevokeFindings); err != nil {
				return err
			}
		}
		return s.d.DB.InTx(ctx, func(ctx context.Context) error {
			q := store.New(s.d.DB.Conn(ctx))
			now := s.now()
			scope, row, err := s.lockForRevoke(ctx, q, measureID, in.RevokeFindings, lift.also())
			if err != nil {
				return err
			}
			if row.Version != in.ExpectedVersion {
				return errMeasureVersion()
			}
			current, err := s.readRow(ctx, q, row, detailList, now)
			if err != nil {
				return err
			}
			if !current.CanDecideAppeal() || current.Appeal().ID != in.RequestID {
				return apperr.ForUser(apperr.KindFailedPrecondition, text.MeasureNoPendingAppeal())
			}
			if in.RevokeFindings && !current.CanRevokeFindings() {
				return apperr.ForUser(apperr.KindInvalidInput, text.MeasureNoRevocableFinding()).On("RevokeFindings")
			}
			plan, err := s.planRevoke(ctx, q, scope, row, now)
			if err != nil {
				return err
			}
			appeal := current.Appeal()
			var decided store.ModerationMeasureRequest
			decide := func(ctx context.Context) error {
				var err error
				decided, err = q.DecideRequest(ctx, store.DecideRequestParams{ID: appeal.ID, State: string(in.Outcome), Reason: in.Reason, AdminID: in.AdminID.UUID(), Now: now})
				if errors.Is(err, pgx.ErrNoRows) {
					return apperr.ForUser(apperr.KindFailedPrecondition, text.MeasureNoPendingAppeal())
				}
				if err != nil {
					return err
				}
				if row.Kind != string(sanction.MeasureTermination) {
					return nil
				}
				return s.releaseClosedAppeal(ctx, decided.ID)
			}
			var suspension sanction.SuspensionAfter
			var after store.ModerationMeasure
			if in.Outcome == sanction.RequestAccepted {
				wasInForce, err := ActiveMeasureIDs(ctx, q, row.AccountID, now)
				if err != nil {
					return err
				}
				adminID := in.AdminID
				if err := s.applyLift(ctx, q, lift, scope.lockedAccounts); err != nil {
					return err
				}
				plan.replacement = lift.replacing()
				if after, err = s.revoke(ctx, q, plan, row, sanction.MeasureActor{AdminID: &adminID}, sanction.RevokeAppealAccepted, now, nil, ownRows{request: decide}); err != nil {
					return err
				}
				if err := s.recordCorrection(ctx, q, lift, now); err != nil {
					return err
				}
				if suspension, err = suspensionAfter(ctx, q, row.AccountID, wasInForce, []ids.MeasureID{row.ID}, row.ID, now); err != nil {
					return err
				}
			} else {
				cases, err := s.lockCasesOfMeasure(ctx, q, row.ID)
				if err != nil {
					return err
				}
				after, err = q.TouchMeasure(ctx, store.TouchMeasureParams{ID: row.ID, ExpectedVersion: row.Version, Now: now})
				if errors.Is(err, pgx.ErrNoRows) {
					return errMeasureVersion()
				}
				if err != nil {
					return err
				}
				if err := decide(ctx); err != nil {
					return err
				}
				if err := s.retain.CasesSettled(ctx, cases); err != nil {
					return err
				}
			}
			if result, err = s.readRow(ctx, q, after, detailAdmin, now); err != nil {
				return err
			}
			if err := events.Publish(ctx, s.d.Events, sanction.MeasureRequestDecided{
				EventID: uuid.NewV7(), OccurredAt: now, MeasureID: row.ID, RequestID: decided.ID, Kind: sanction.RequestKind(decided.Kind),
				StoreID: *row.StoreID, AccountID: row.AccountID, Outcome: in.Outcome, Suspension: suspension,
			}); err != nil {
				return err
			}
			return s.audit(ctx, in.AdminID, in.Action, row.ID, map[string]any{"outcome": string(in.Outcome), "revoke_findings": in.RevokeFindings})
		})
	})
	return result, err
}
