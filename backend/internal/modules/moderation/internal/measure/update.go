package measure

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/endnotice"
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

func (s *Service) Update(ctx context.Context, in sanction.UpdateMeasureInput) (sanction.Measure, error) {
	in.EndsAt = atMicrosecond(in.EndsAt)
	if err := sanction.NonNil(in.AdminID); err != nil {
		return sanction.Measure{}, err
	}
	if in.ExpectedVersion <= 0 {
		return sanction.Measure{}, errExpectedVersion()
	}
	var statement *string
	if in.Statement != nil {
		value, err := sanction.Required(*in.Statement, sanction.StatementMaxRunes, "Statement", func(n int) uitext.Message {
			return text.MeasureStatementLength(text.MeasureStatementLengthArgs{Max: n})
		})
		if err != nil {
			return sanction.Measure{}, err
		}
		statement = &value
	}
	var result sanction.Measure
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
		if current.Status != sanction.MeasureStatusEnforced {
			return errMeasureRevoked()
		}
		nextStatement, nextEnds := current.Statement, current.EndsAt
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
		case nextStatement != current.Statement && !current.CanUpdateStatement():
			return errActionUnavailable(current, sanction.MeasureActionUpdateStatement)
		case change == endsExtended && !current.CanExtend():
			return errActionUnavailable(current, sanction.MeasureActionExtend)
		case change == endsShortened && !current.CanShorten():
			return errActionUnavailable(current, sanction.MeasureActionShorten)
		case nextStatement == current.Statement && change == endsUnchanged:
			result, err = s.readRow(ctx, q, row, detailAdmin, now)
			return err
		}
		revision := row.CurrentRevision + 1
		if _, err := s.d.ContentMatch.UpdateMeasureEndsAt(ctx, row.ID, revision, nextEnds); err != nil {
			return err
		}
		if change != endsUnchanged {
			ending := row
			ending.EndsAt = nextEnds
			if err := s.writeRestriction(ctx, ending); err != nil {
				return err
			}
			if nextEnds != nil {
				if err := s.d.Stores.ScheduleRestrictionExpiry(ctx, row.ID, *nextEnds); err != nil {
					return err
				}
				if sanction.MeasureKind(row.Kind) == sanction.MeasureSuspension {
					if err := endnotice.Schedule(ctx, s.d.Jobs, row.ID, nextEnds); err != nil {
						return err
					}
				}
			}
			if err := s.d.Stores.RecomputeSuspension(ctx, locked.AccountID, now); err != nil {
				return err
			}
		}
		if err := events.Publish(ctx, s.d.Events, sanction.MeasureRevised{
			EventID: uuid.NewV7(), OccurredAt: now, MeasureID: row.ID, StoreID: *row.StoreID, AccountID: locked.AccountID,
			Revision: revision, EndsAt: nextEnds,
		}); err != nil {
			return err
		}
		updated, err := ledger.Revise(ctx, q, store.AdvanceMeasureRevisionParams{
			ID: row.ID, ExpectedVersion: in.ExpectedVersion, Statement: nextStatement, EndsAt: nextEnds, AdminID: ids.UUIDPtr(&in.AdminID), Now: now,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return errMeasureVersion()
		}
		if err != nil {
			return err
		}
		if result, err = s.readRow(ctx, q, updated, detailAdmin, now); err != nil {
			return err
		}
		return s.audit(ctx, in.AdminID, in.Action, row.ID, map[string]any{"revision": revision})
	})
	return result, err
}

func requestedEnds(current sanction.Measure, requested *time.Time, now time.Time) (*time.Time, error) {
	if len(current.ShortenUnavailableReasons()) > 0 {
		switch compareEnds(current.EndsAt, requested) {
		case endsExtended:
			return nil, errActionUnavailable(current, sanction.MeasureActionExtend)
		case endsShortened:
			return nil, errActionUnavailable(current, sanction.MeasureActionShorten)
		case endsUnchanged:
		}
		return current.EndsAt, nil
	}
	switch {
	case requested == nil && current.Basis == sanction.BasisViolation:
		return nil, apperr.ForUser(apperr.KindInvalidInput, text.MeasureViolationSuspensionNeedsEnd()).On("EndsAt")
	case requested != nil && !requested.After(now):
		return nil, apperr.ForUser(apperr.KindInvalidInput, text.MeasureEndsInPast()).On("EndsAt")
	}
	return requested, nil
}

func errMeasureRevoked() error {
	return apperr.ForUser(apperr.KindFailedPrecondition, sanction.ActionUnavailableText(sanction.ActionReasonRevoked, sanction.MeasureActionUpdateStatement))
}

func errActionUnavailable(m sanction.Measure, action sanction.MeasureAction) error {
	reasons := m.ActionUnavailableReasons(action)
	if len(reasons) == 0 {
		return apperr.ForUser(apperr.KindFailedPrecondition, text.MeasureActionUnavailable())
	}
	return apperr.ForUser(apperr.KindFailedPrecondition, sanction.ActionUnavailableText(reasons[0], action))
}

func (s *Service) End(ctx context.Context, in sanction.EndMeasureInput) (sanction.Measure, error) {
	if err := sanction.NonNil(in.AdminID); err != nil {
		return sanction.Measure{}, err
	}
	if in.ExpectedVersion <= 0 {
		return sanction.Measure{}, errExpectedVersion()
	}
	var result sanction.Measure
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
			return errActionUnavailable(current, sanction.MeasureActionEnd)
		}
		updated, err := s.endNow(ctx, q, locked, row, current.Statement, in.AdminID, ids.MeasureRequestID{}, now, ownRows{})
		if err != nil {
			return err
		}
		if result, err = s.readRow(ctx, q, updated, detailAdmin, now); err != nil {
			return err
		}
		return s.audit(ctx, in.AdminID, in.Action, row.ID, map[string]any{"version": in.ExpectedVersion})
	})
	return result, err
}

func (s *Service) endNow(ctx context.Context, q *store.Queries, locked seller.StoreStanding, row store.ModerationMeasure, statement string, adminID ids.AdminID, requestID ids.MeasureRequestID, now time.Time, rows ownRows) (store.ModerationMeasure, error) {
	if _, err := s.d.ContentMatch.EndMeasure(ctx, row.ID, now); err != nil {
		return store.ModerationMeasure{}, err
	}
	wasInForce, err := ActiveMeasureIDs(ctx, q, locked.AccountID, now)
	if err != nil {
		return store.ModerationMeasure{}, err
	}
	ending := row
	ending.EndsAt = &now
	if err := s.writeRestriction(ctx, ending); err != nil {
		return store.ModerationMeasure{}, err
	}
	if err := s.d.Stores.RecomputeSuspension(ctx, locked.AccountID, now); err != nil {
		return store.ModerationMeasure{}, err
	}
	if sanction.MeasureKind(row.Kind) == sanction.MeasureSuspension {
		if err := q.MarkEndNotified(ctx, store.MarkEndNotifiedParams{ID: row.ID, Now: now}); err != nil {
			return store.ModerationMeasure{}, err
		}
	}
	suspension, err := suspensionAfter(ctx, q, locked.AccountID, wasInForce, []ids.MeasureID{row.ID}, row.ID, now)
	if err != nil {
		return store.ModerationMeasure{}, err
	}
	if err := events.Publish(ctx, s.d.Events, sanction.MeasureEnded{
		EventID: uuid.NewV7(), OccurredAt: now, MeasureID: row.ID, StoreID: *row.StoreID, AccountID: locked.AccountID, RequestID: requestID,
		Suspension: suspension,
	}); err != nil {
		return store.ModerationMeasure{}, err
	}
	updated, err := ledger.Revise(ctx, q, store.AdvanceMeasureRevisionParams{
		ID: row.ID, ExpectedVersion: row.Version, Statement: statement, EndsAt: &now, AdminID: ids.UUIDPtr(&adminID), Now: now,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.ModerationMeasure{}, errMeasureVersion()
	}
	if err != nil {
		return store.ModerationMeasure{}, err
	}
	if err := runOwnRows(ctx, rows.request); err != nil {
		return store.ModerationMeasure{}, err
	}
	return updated, nil
}

func (s *Service) ScheduleReview(ctx context.Context, in sanction.ScheduleReviewInput) (sanction.Measure, error) {
	if err := sanction.NonNil(in.AdminID); err != nil {
		return sanction.Measure{}, err
	}
	if in.ExpectedVersion <= 0 {
		return sanction.Measure{}, errExpectedVersion()
	}
	note, err := sanction.Required(in.Note, 2000, "Note", func(int) uitext.Message { return text.NoteBodyLength() })
	if err != nil {
		return sanction.Measure{}, err
	}
	reviewBy := in.ReviewBy.UTC().Truncate(time.Microsecond)
	var result sanction.Measure
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		now := s.now()
		if !reviewBy.After(now) || reviewBy.After(now.Add(sanction.ReviewWindow)) {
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
		if result, err = s.readRow(ctx, q, updated, detailAdmin, now); err != nil {
			return err
		}
		return s.audit(ctx, in.AdminID, in.Action, in.MeasureID, map[string]any{"review_by": reviewBy})
	})
	return result, err
}
