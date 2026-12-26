package measure

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/suspension"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func errExpectedVersion() error {
	return apperr.DeveloperOnly(apperr.KindInvalidInput, "expected version is required").On("ExpectedVersion")
}

type endsChange int

const (
	endsUnchanged endsChange = iota
	endsExtended
	endsShortened
)

func compareEnds(current, next *time.Time) endsChange {
	switch {
	case current == nil && next == nil:
		return endsUnchanged
	case next == nil:
		return endsExtended
	case current == nil:
		return endsShortened
	case next.After(*current):
		return endsExtended
	case next.Before(*current):
		return endsShortened
	}
	return endsUnchanged
}

func (s *Service) Update(ctx context.Context, in model.UpdateMeasureInput) (model.Measure, error) {
	in.EndsAt = atMicrosecond(in.EndsAt)
	if err := model.Positive(in.AdminID); err != nil {
		return model.Measure{}, err
	}
	if in.ExpectedVersion <= 0 {
		return model.Measure{}, errExpectedVersion()
	}
	var statement *string
	if in.StatementToSeller != nil {
		value, err := model.Required(*in.StatementToSeller, 2000, "StatementToSeller", func(n int) uitext.Message {
			return text.MeasureStatementLength(text.MeasureStatementLengthArgs{Max: n})
		})
		if err != nil {
			return model.Measure{}, err
		}
		statement = &value
	}
	var result model.Measure
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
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
		if current.Status != model.MeasureStatusEnforced {
			return errMeasureRevoked()
		}
		nextStatement, nextEnds := current.StatementToSeller, current.EndsAt
		if statement != nil {
			nextStatement = *statement
		}
		if in.ChangeEndsAt {
			if nextEnds, err = requestedEnds(current, in.EndsAt, now); err != nil {
				return err
			}
		}
		change := compareEnds(current.EndsAt, nextEnds)
		switch {
		case nextStatement != current.StatementToSeller && !current.CanUpdateStatement():
			return errActionUnavailable(current, model.MeasureActionUpdateStatement)
		case change == endsExtended && !current.CanExtend():
			return errActionUnavailable(current, model.MeasureActionExtend)
		case change == endsShortened && !current.CanShorten():
			return errActionUnavailable(current, model.MeasureActionShorten)
		case nextStatement == current.StatementToSeller && change == endsUnchanged:
			result, err = s.readRow(ctx, q, row, detailAdmin, now)
			return err
		}
		revision := row.CurrentRevision + 1
		if _, err := s.d.ContentMatch.UpdateMeasureEndsAt(ctx, s.d.DB.Conn(ctx), row.ID, revision, nextEnds); err != nil {
			return err
		}
		if change != endsUnchanged {
			ending := row
			ending.EndsAt = nextEnds
			if err := WriteRestriction(ctx, q, ending); err != nil {
				return err
			}
			if nextEnds != nil {
				if err := suspension.ScheduleExpiry(ctx, s.d.Jobs, row.ID, *nextEnds); err != nil {
					return err
				}
			}
			if err := s.d.Suspensions.Recompute(ctx, locked.AccountID, now); err != nil {
				return err
			}
		}
		if err := events.Publish(ctx, s.d.Events, model.MeasureRevised{
			EventID: uuid.NewV7(), OccurredAt: now, MeasureID: row.ID, StoreID: row.StoreID, AccountID: locked.AccountID,
			Revision: revision, EndsAt: nextEnds,
		}); err != nil {
			return err
		}
		updated, err := q.AdvanceMeasureRevision(ctx, store.AdvanceMeasureRevisionParams{
			ID: row.ID, ExpectedVersion: in.ExpectedVersion, StatementToSeller: nextStatement, EndsAt: nextEnds, AdminID: &in.AdminID, Now: now,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return errMeasureVersion()
		}
		if err != nil {
			return err
		}
		result, err = s.readRow(ctx, q, store.SellerMeasure(updated), detailAdmin, now)
		return err
	})
	return result, err
}

func requestedEnds(current model.Measure, requested *time.Time, now time.Time) (*time.Time, error) {
	if len(current.ShortenUnavailableReasons()) > 0 {
		switch compareEnds(current.EndsAt, requested) {
		case endsExtended:
			return nil, errActionUnavailable(current, model.MeasureActionExtend)
		case endsShortened:
			return nil, errActionUnavailable(current, model.MeasureActionShorten)
		case endsUnchanged:
		}
		return current.EndsAt, nil
	}
	switch {
	case requested == nil && current.Basis == model.BasisViolation:
		return nil, apperr.ForUser(apperr.KindInvalidInput, text.MeasureViolationSuspensionNeedsEnd()).On("EndsAt")
	case requested != nil && !requested.After(now):
		return nil, apperr.ForUser(apperr.KindInvalidInput, text.MeasureEndsInPast()).On("EndsAt")
	}
	return requested, nil
}

func errMeasureRevoked() error {
	return apperr.ForUser(apperr.KindFailedPrecondition, model.ActionUnavailableText(model.ActionReasonRevoked, model.MeasureActionUpdateStatement))
}

func errActionUnavailable(m model.Measure, action model.MeasureAction) error {
	reasons := m.ActionUnavailableReasons(action)
	if len(reasons) == 0 {
		return apperr.ForUser(apperr.KindFailedPrecondition, text.MeasureActionUnavailable())
	}
	return apperr.ForUser(apperr.KindFailedPrecondition, model.ActionUnavailableText(reasons[0], action))
}

func (s *Service) End(ctx context.Context, in model.EndMeasureInput) (model.Measure, error) {
	if err := model.Positive(in.AdminID); err != nil {
		return model.Measure{}, err
	}
	if in.ExpectedVersion <= 0 {
		return model.Measure{}, errExpectedVersion()
	}
	var result model.Measure
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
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
		if !current.CanEnd() {
			return errActionUnavailable(current, model.MeasureActionEnd)
		}
		updated, err := s.endNow(ctx, q, locked, row, current.StatementToSeller, in.AdminID, uuid.UUID{}, now)
		if err != nil {
			return err
		}
		result, err = s.readRow(ctx, q, updated, detailAdmin, now)
		return err
	})
	return result, err
}

func (s *Service) endNow(ctx context.Context, q *store.Queries, locked store.SellerStore, row store.SellerMeasure, statement string, adminID int64, requestID uuid.UUID, now time.Time) (store.SellerMeasure, error) {
	if _, err := s.d.ContentMatch.EndMeasure(ctx, s.d.DB.Conn(ctx), row.ID, now); err != nil {
		return store.SellerMeasure{}, err
	}
	ending := row
	ending.EndsAt = &now
	if err := WriteRestriction(ctx, q, ending); err != nil {
		return store.SellerMeasure{}, err
	}
	if err := s.d.Suspensions.Recompute(ctx, locked.AccountID, now); err != nil {
		return store.SellerMeasure{}, err
	}
	if err := events.Publish(ctx, s.d.Events, model.MeasureEnded{
		EventID: uuid.NewV7(), OccurredAt: now, MeasureID: row.ID, StoreID: row.StoreID, AccountID: locked.AccountID, RequestID: requestID,
	}); err != nil {
		return store.SellerMeasure{}, err
	}
	updated, err := q.AdvanceMeasureRevision(ctx, store.AdvanceMeasureRevisionParams{
		ID: row.ID, ExpectedVersion: row.Version, StatementToSeller: statement, EndsAt: &now, AdminID: &adminID, Now: now,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.SellerMeasure{}, errMeasureVersion()
	}
	if err != nil {
		return store.SellerMeasure{}, err
	}
	return store.SellerMeasure(updated), nil
}

func (s *Service) ScheduleReview(ctx context.Context, in model.ScheduleReviewInput) (model.Measure, error) {
	if err := model.Positive(in.AdminID); err != nil {
		return model.Measure{}, err
	}
	if in.ExpectedVersion <= 0 {
		return model.Measure{}, errExpectedVersion()
	}
	note, err := model.Required(in.Note, 2000, "Note", func(int) uitext.Message { return text.NoteBodyLength() })
	if err != nil {
		return model.Measure{}, err
	}
	reviewBy := in.ReviewBy.UTC().Truncate(time.Microsecond)
	var result model.Measure
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		now := s.now()
		if !reviewBy.After(now) || reviewBy.After(now.Add(model.ReviewWindow)) {
			return apperr.ForUser(apperr.KindInvalidInput, text.MeasureReviewByRange()).On("ReviewBy")
		}
		_, row, err := s.lockMeasure(ctx, q, in.MeasureID)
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
		if !current.CanScheduleReview() {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.MeasureReviewRescheduleRiskOnly())
		}
		updated, err := q.SetMeasureReview(ctx, store.SetMeasureReviewParams{ID: row.ID, ExpectedVersion: in.ExpectedVersion, ReviewBy: reviewBy, Now: now})
		if errors.Is(err, pgx.ErrNoRows) {
			return errMeasureVersion()
		}
		if err != nil {
			return err
		}
		if _, err := q.InsertGovernanceNote(ctx, store.InsertGovernanceNoteParams{
			NoteID: uuid.NewV7(), MeasureID: &row.ID, AdminID: in.AdminID, Body: note, Now: now,
		}); err != nil {
			return err
		}
		result, err = s.readRow(ctx, q, updated, detailAdmin, now)
		return err
	})
	return result, err
}
