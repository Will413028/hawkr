package measure

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func errRemediationUnavailable(l uitext.Locale, m model.Measure) error {
	us := m.RemediationUnavailabilities(l)
	if len(us) == 0 {
		return fmt.Errorf("seller：措施 %s 沒有不能請求解除的原因，卻被判定不能請求", m.ID)
	}
	return apperr.FailedPrecondition("%s", us[0].Message)
}

func (s *Service) RequestRemediation(ctx context.Context, in model.RequestRemediationInput) (model.Measure, error) {
	return s.submitRequest(ctx, requestSpec{
		kind:        model.RequestKindRemediation,
		reasonLabel: "改善說明",
		allowed:     model.Measure.CanRequestRemediation,
		unavailable: errRemediationUnavailable,
	}, model.SubmitAppealInput(in))
}

func (s *Service) DecideRemediation(ctx context.Context, in model.DecideRemediationInput) (model.Measure, error) {
	if err := model.Positive(in.AdminID); err != nil {
		return model.Measure{}, err
	}
	if in.Outcome != model.RequestAccepted && in.Outcome != model.RequestRejected {
		return model.Measure{}, apperr.InvalidInputOn([]string{"Outcome"}, "裁定只能是接受或駁回")
	}
	if in.ExpectedVersion <= 0 {
		return model.Measure{}, errExpectedVersion()
	}
	reason, err := model.Required(in.Reason, 2000, "Reason", "裁定理由")
	if err != nil {
		return model.Measure{}, err
	}
	var result model.Measure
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
			return apperr.FailedPrecondition("沒有可以裁定的解除請求")
		}
		decided, err := q.DecideRequest(ctx, store.DecideRequestParams{
			ID: current.PendingRemediation().ID, State: string(in.Outcome), Reason: reason, AdminID: in.AdminID, Now: now,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.FailedPrecondition("沒有可以裁定的解除請求")
		}
		if err != nil {
			return err
		}
		var after store.SellerMeasure
		if in.Outcome == model.RequestAccepted {
			if after, err = s.endNow(ctx, q, locked, row, current.StatementToSeller, in.AdminID, decided.ID, now); err != nil {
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
		}
		if result, err = s.readRow(ctx, q, after, detailAdmin, now); err != nil {
			return err
		}
		return events.Publish(ctx, s.d.Events, model.MeasureRequestDecided{
			EventID: uuid.NewV7(), OccurredAt: now, MeasureID: row.ID, RequestID: decided.ID, Kind: model.RequestKind(decided.Kind),
			StoreID: row.StoreID, AccountID: locked.AccountID, Outcome: in.Outcome,
		})
	})
	return result, err
}
