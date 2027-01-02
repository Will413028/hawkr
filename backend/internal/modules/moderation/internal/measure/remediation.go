package measure

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func errRemediationUnavailable(l uitext.Locale, m sanction.Measure) error {
	us := m.RemediationUnavailabilities(l)
	if len(us) == 0 {
		return fmt.Errorf("seller：措施 %s 沒有不能請求解除的原因，卻被判定不能請求", m.ID)
	}
	return apperr.ForUser(apperr.KindFailedPrecondition, us[0].Message)
}

func (s *Service) RequestRemediation(ctx context.Context, in sanction.RequestRemediationInput) (sanction.Measure, error) {
	return s.submitRequest(ctx, requestSpec{
		kind: sanction.RequestKindRemediation,
		reasonInvalid: func(l uitext.Locale, n int) uitext.Message {
			return text.RemediationNoteLength(l, text.RemediationNoteLengthArgs{Max: n})
		},
		allowed:     sanction.Measure.CanRequestRemediation,
		unavailable: errRemediationUnavailable,
	}, sanction.SubmitAppealInput(in))
}

func (s *Service) DecideRemediation(ctx context.Context, in sanction.DecideRemediationInput) (sanction.Measure, error) {
	if err := sanction.NonNil(in.AdminID); err != nil {
		return sanction.Measure{}, err
	}
	if in.Outcome != sanction.RequestAccepted && in.Outcome != sanction.RequestRejected {
		return sanction.Measure{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "outcome must be accept or reject").On("Outcome")
	}
	if in.ExpectedVersion <= 0 {
		return sanction.Measure{}, errExpectedVersion()
	}
	reason, err := sanction.Required(in.Reason, 2000, "Reason", func(n int) uitext.Message {
		return text.MeasureRulingReasonLength(text.MeasureRulingReasonLengthArgs{Max: n})
	})
	if err != nil {
		return sanction.Measure{}, err
	}
	var result sanction.Measure
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		now := s.now()
		locked, row, err := s.lockMeasure(ctx, q, in.MeasureID)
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
		if !current.CanDecideRemediation() {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.MeasureNoPendingRemediation())
		}
		requestID := current.PendingRemediation().ID
		var decided store.ModerationMeasureRequest
		decide := func(ctx context.Context) error {
			var err error
			decided, err = q.DecideRequest(ctx, store.DecideRequestParams{
				ID: requestID, State: string(in.Outcome), Reason: reason, AdminID: in.AdminID.UUID(), Now: now,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.ForUser(apperr.KindFailedPrecondition, text.MeasureNoPendingRemediation())
			}
			return err
		}
		var after store.ModerationMeasure
		var suspension sanction.SuspensionAfter
		if in.Outcome == sanction.RequestAccepted {
			wasInForce, err := ActiveMeasureIDs(ctx, q, locked.AccountID, now)
			if err != nil {
				return err
			}
			if after, err = s.endNow(ctx, q, locked, row, current.Statement, in.AdminID, requestID, now, ownRows{request: decide}); err != nil {
				return err
			}
			if suspension, err = suspensionAfter(ctx, q, locked.AccountID, wasInForce, []ids.MeasureID{row.ID}, row.ID, now); err != nil {
				return err
			}
		} else {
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
		}
		if result, err = s.readRow(ctx, q, after, detailAdmin, now); err != nil {
			return err
		}
		if err := events.Publish(ctx, s.d.Events, sanction.MeasureRequestDecided{
			EventID: uuid.NewV7(), OccurredAt: now, MeasureID: row.ID, RequestID: decided.ID, Kind: sanction.RequestKind(decided.Kind),
			StoreID: *row.StoreID, AccountID: locked.AccountID, Outcome: in.Outcome, Suspension: suspension,
		}); err != nil {
			return err
		}
		return s.audit(ctx, in.AdminID, in.Action, row.ID, map[string]any{"outcome": string(in.Outcome)})
	})
	return result, err
}
