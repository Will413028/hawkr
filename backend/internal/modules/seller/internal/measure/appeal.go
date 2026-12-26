package measure

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func errAppealUnavailable(l uitext.Locale, m model.Measure) error {
	us := m.AppealUnavailabilities(l)
	if len(us) == 0 {
		return fmt.Errorf("seller：措施 %s 沒有不能申覆的原因，卻被判定不能申覆", m.ID)
	}
	return apperr.ForUser(apperr.KindFailedPrecondition, us[0].Message)
}

func (s *Service) SubmitAppeal(ctx context.Context, in model.SubmitAppealInput) (model.Measure, error) {
	return s.submitRequest(ctx, requestSpec{
		kind: model.RequestKindAppeal,
		reasonInvalid: func(l uitext.Locale, n int) uitext.Message {
			return text.AppealReasonLength(l, text.AppealReasonLengthArgs{Max: n})
		},
		allowed:           model.Measure.CanAppeal,
		unavailable:       errAppealUnavailable,
		retiredMeansEnded: true,
	}, in)
}

type requestSpec struct {
	kind              model.RequestKind
	reasonInvalid     func(uitext.Locale, int) uitext.Message
	allowed           func(model.Measure) bool
	unavailable       func(uitext.Locale, model.Measure) error
	retiredMeansEnded bool
}

func (s *Service) submitRequest(ctx context.Context, spec requestSpec, in model.SubmitAppealInput) (model.Measure, error) {
	if err := model.Positive(in.AccountID); err != nil {
		return model.Measure{}, err
	}
	if in.ExpectedVersion <= 0 {
		return model.Measure{}, errExpectedVersion()
	}
	reason, err := model.Required(in.Reason, 2000, "Reason", func(n int) uitext.Message { return spec.reasonInvalid(uitext.LocaleFrom(ctx), n) })
	if err != nil {
		return model.Measure{}, err
	}
	if err := model.CheckEvidenceTokens(uitext.LocaleFrom(ctx), in.EvidenceTokens); err != nil {
		return model.Measure{}, err
	}
	current, err := s.AccountMeasure(ctx, in.AccountID, in.MeasureID)
	if err != nil {
		return model.Measure{}, err
	}
	if current.SellerVersion() != in.ExpectedVersion {
		return model.Measure{}, errMeasureVersion()
	}
	if !spec.allowed(current) {
		return model.Measure{}, spec.unavailable(uitext.LocaleFrom(ctx), current)
	}
	var result model.Measure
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
			if spec.retiredMeansEnded && locked.RetiredAt != nil {
				closedByThis, err := s.closedByTermination(ctx, q, row)
				if err != nil {
					return err
				}
				if closedByThis {
					return apperr.ForUser(apperr.KindFailedPrecondition, text.AppealUnavailableWindowEnded(uitext.LocaleFrom(ctx)))
				}
			}
			if fresh.MootRemediation() != nil {
				if _, err := s.closeEndedRemediations(ctx, q, []store.SellerMeasure{row}, now); err != nil {
					return err
				}
			}
			request, err := q.InsertMeasureRequest(ctx, store.InsertMeasureRequestParams{
				ID: uuid.NewV7(), MeasureID: row.ID, Kind: string(spec.kind), Reason: reason, Revision: row.CurrentRevision, Now: now,
			})
			if err != nil {
				return err
			}
			evidence, err := model.ConfirmEvidence(ctx, s.d.Media, media.Uploader{ID: in.AccountID}, in.EvidenceTokens)
			if err != nil {
				return err
			}
			for i, e := range evidence {
				if err := q.InsertRequestEvidence(ctx, store.InsertRequestEvidenceParams{
					RequestID: request.ID, Position: int32(i), AssetID: e.AssetID, ObjectKey: e.ObjectKey, //nolint:gosec // 佐證最多 MaxEvidence 張
				}); err != nil {
					return err
				}
			}
			touched, err := q.TouchMeasure(ctx, store.TouchMeasureParams{ID: row.ID, ExpectedVersion: row.Version, Now: now})
			if err != nil {
				return err
			}
			if result, err = s.readRow(ctx, q, touched, detailList, now); err != nil {
				return err
			}
			if row.Kind == string(model.MeasureTermination) && spec.kind == model.RequestKindAppeal {
				if err := s.holdSubmittedAppeal(ctx, row.ID, locked.AccountID, request.ID); err != nil {
					return err
				}
			}
			return events.Publish(ctx, s.d.Events, model.MeasureRequestSubmitted{
				EventID: uuid.NewV7(), OccurredAt: now, MeasureID: row.ID, RequestID: request.ID, Kind: spec.kind,
				StoreID: row.StoreID, AccountID: locked.AccountID,
			})
		})
	})
	if err != nil {
		return model.Measure{}, err
	}
	return result, nil
}

func (s *Service) closedByTermination(ctx context.Context, q *store.Queries, m store.SellerMeasure) (bool, error) {
	if m.Kind != string(model.MeasureTermination) {
		return false, nil
	}
	reasons, err := q.CurrentStoreClosureReasons(ctx, []int64{m.StoreID})
	if err != nil {
		return false, err
	}
	for _, r := range reasons {
		if r.Kind == string(model.ClosedByTermination) && r.SourceID == m.ID {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) lockForRequest(ctx context.Context, q *store.Queries, measureID uuid.UUID) (store.SellerStore, store.SellerMeasure, error) {
	current, err := q.MeasureByID(ctx, measureID)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.SellerStore{}, current, errMeasureNotFound(ctx)
	}
	if err != nil {
		return store.SellerStore{}, current, err
	}
	accounts := []int64{current.AccountID}
	if current.Kind == string(model.MeasureTermination) {
		linked, err := q.LinkedMeasureAccounts(ctx, []uuid.UUID{measureID})
		if err != nil {
			return store.SellerStore{}, current, err
		}
		accounts = append(accounts, linked...)
	}
	s.hooks.preRead()
	if current.Kind == string(model.MeasureTermination) {
		for _, id := range sortedUniqueAccounts(accounts) {
			if _, err := s.d.Identity.LockAccount(ctx, id); err != nil {
				return store.SellerStore{}, current, err
			}
		}
	}
	if err := stint.LockAccounts(ctx, q, accounts); err != nil {
		return store.SellerStore{}, current, err
	}
	row, err := q.LockMeasure(ctx, measureID)
	if err != nil {
		return store.SellerStore{}, row, err
	}
	if row.Kind == string(model.MeasureTermination) {
		linked, err := q.LinkedMeasureAccounts(ctx, []uuid.UUID{measureID})
		if err != nil {
			return store.SellerStore{}, row, err
		}
		for _, id := range linked {
			if !slices.Contains(accounts, id) {
				return store.SellerStore{}, row, errScopeChanged
			}
		}
	}
	locked, err := q.StoreByID(ctx, row.StoreID)
	if err != nil {
		return store.SellerStore{}, row, model.Error(ctx, err)
	}
	s.hooks.locked()
	return locked, row, nil
}

func (s *Service) DecideAppeal(ctx context.Context, in model.DecideAppealInput) (model.Measure, error) {
	if err := model.Positive(in.AdminID); err != nil {
		return model.Measure{}, err
	}
	if in.Outcome != model.RequestAccepted && in.Outcome != model.RequestRejected {
		return model.Measure{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "outcome must be accept or reject").On("Outcome")
	}
	if in.ExpectedVersion <= 0 {
		return model.Measure{}, errExpectedVersion()
	}
	reason, err := model.Required(in.Reason, 2000, "Reason", func(n int) uitext.Message {
		return text.MeasureRulingReasonLength(text.MeasureRulingReasonLengthArgs{Max: n})
	})
	if err != nil {
		return model.Measure{}, err
	}
	if in.RevokeFindings && in.Outcome != model.RequestAccepted {
		return model.Measure{}, apperr.ForUser(apperr.KindInvalidInput, text.MeasureRevokeFindingsAcceptOnly()).On("RevokeFindings")
	}
	var result model.Measure
	err = s.retryScope(ctx, func() error {
		return s.d.DB.InTx(ctx, func(ctx context.Context) error {
			q := store.New(s.d.DB.Conn(ctx))
			now := s.now()
			scope, row, err := s.lockForRevoke(ctx, q, in.MeasureID, in.RevokeFindings, lockAlso{})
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
			if !current.CanDecideAppeal() {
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
			var decided store.SellerMeasureRequest
			decide := func(ctx context.Context) error {
				var err error
				decided, err = q.DecideRequest(ctx, store.DecideRequestParams{ID: appeal.ID, State: string(in.Outcome), Reason: reason, AdminID: in.AdminID, Now: now})
				if errors.Is(err, pgx.ErrNoRows) {
					return apperr.ForUser(apperr.KindFailedPrecondition, text.MeasureNoPendingAppeal())
				}
				if err != nil {
					return err
				}
				if row.Kind != string(model.MeasureTermination) {
					return nil
				}
				return s.releaseClosedAppeal(ctx, decided.ID)
			}
			var after store.SellerMeasure
			if in.Outcome == model.RequestAccepted {
				adminID := in.AdminID
				if after, err = s.revoke(ctx, q, plan, row, model.MeasureActor{AdminID: &adminID}, model.RevokeAppealAccepted, now, nil, decide); err != nil {
					return err
				}
			} else {
				if err := decide(ctx); err != nil {
					return err
				}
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
				StoreID: row.StoreID, AccountID: row.AccountID, Outcome: in.Outcome,
			})
		})
	})
	return result, err
}
