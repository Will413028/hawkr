package measure

import (
	"context"
	"slices"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type listRow struct {
	row    store.ModerationMeasure
	sortAt time.Time
}

func (s *Service) page(ctx context.Context, q *store.Queries, rows []listRow, size int32, now time.Time) (sanction.MeasurePage, error) {
	var page sanction.MeasurePage
	more := len(rows) > int(size)
	if more {
		rows = rows[:size]
	}
	measures := make([]store.ModerationMeasure, len(rows))
	for i, r := range rows {
		measures[i] = r.row
	}
	items, err := s.hydrate(ctx, q, measures, detailList, now)
	if err != nil {
		return page, err
	}
	page.Items = items
	if more {
		last := rows[size-1]
		page.Next = &sanction.MeasureCursor{SortAt: last.sortAt, ID: last.row.ID}
	}
	return page, nil
}

func validState(state *sanction.MeasureState) (*string, error) {
	if state == nil {
		return nil, nil
	}
	if err := sanction.OneOf(*state, sanction.MeasureStateValues(), "State", apperr.DeveloperOnly(apperr.KindInvalidInput, "measure state is invalid")); err != nil {
		return nil, err
	}
	return (*string)(state), nil
}

func (s *Service) stateIDs(ctx context.Context, q *store.Queries, accountID ids.AccountID, state *string, force bool, now time.Time) (active []ids.MeasureID, scheduled []ids.MeasureID, err error) {
	if !force && (state == nil || (*state != string(sanction.StateActive) && *state != string(sanction.StateScheduled) && *state != string(sanction.StateEnded))) {
		return []ids.MeasureID{}, []ids.MeasureID{}, nil
	}
	if active, err = ActiveMeasureIDs(ctx, q, accountID, now); err != nil {
		return nil, nil, err
	}
	scheduled, err = ScheduledMeasureIDs(ctx, q, accountID, now)
	return active, scheduled, err
}

func (s *Service) AccountMeasures(ctx context.Context, in sanction.AccountMeasureListInput) (sanction.MeasurePage, error) {
	if err := sanction.NonNil(in.AccountID); err != nil {
		return sanction.MeasurePage{}, err
	}
	size, err := pageSize(in.PageSize)
	if err != nil {
		return sanction.MeasurePage{}, err
	}
	state, err := validState(in.State)
	if err != nil {
		return sanction.MeasurePage{}, err
	}
	var page sanction.MeasurePage
	err = s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		now := s.now()
		active, scheduled, err := s.stateIDs(ctx, q, in.AccountID, state, false, now)
		if err != nil {
			return err
		}
		params := store.AccountMeasuresParams{AccountID: in.AccountID, State: state, ActiveIds: ids.UUIDs(active), ScheduledIds: ids.UUIDs(scheduled), PageSize: size + 1}
		if in.After != nil {
			params.AfterAt, params.AfterID = &in.After.SortAt, ids.UUIDPtr(&in.After.ID)
		}
		rows, err := q.AccountMeasures(ctx, params)
		if err != nil {
			return err
		}
		list := make([]listRow, len(rows))
		for i, r := range rows {
			list[i] = listRow{row: r, sortAt: r.CreatedAt}
		}
		page, err = s.page(ctx, q, list, size, now)
		return err
	})
	return page, err
}

func (s *Service) AdminMeasures(ctx context.Context, in sanction.AdminMeasureListInput) (sanction.MeasurePage, error) {
	size, err := pageSize(in.PageSize)
	if err != nil {
		return sanction.MeasurePage{}, err
	}
	state, err := validState(in.State)
	if err != nil {
		return sanction.MeasurePage{}, err
	}
	var subject, basis, requestState, requestKind *string
	if in.SubjectKind != nil {
		if err := sanction.OneOf(*in.SubjectKind, sanction.SubjectKindValues(), "SubjectKind", apperr.DeveloperOnly(apperr.KindInvalidInput, "measure subject kind is invalid")); err != nil {
			return sanction.MeasurePage{}, err
		}
		subject = (*string)(in.SubjectKind)
	}
	if in.Basis != nil {
		if err := sanction.OneOf(*in.Basis, sanction.BasisValues(), "Basis", apperr.DeveloperOnly(apperr.KindInvalidInput, "measure basis is invalid")); err != nil {
			return sanction.MeasurePage{}, err
		}
		basis = (*string)(in.Basis)
	}
	if in.RequestState != nil {
		if err := sanction.OneOf(*in.RequestState, sanction.RequestStateValues(), "RequestState", apperr.DeveloperOnly(apperr.KindInvalidInput, "request state is invalid")); err != nil {
			return sanction.MeasurePage{}, err
		}
		requestState = (*string)(in.RequestState)
	}
	if in.RequestKind != nil {
		if err := sanction.OneOf(*in.RequestKind, sanction.RequestKindValues(), "RequestKind", apperr.DeveloperOnly(apperr.KindInvalidInput, "request kind is invalid")); err != nil {
			return sanction.MeasurePage{}, err
		}
		requestKind = (*string)(in.RequestKind)
	}
	var storeID *ids.StoreID
	var accountID *ids.AccountID
	if !in.StoreID.IsZero() {
		storeID = &in.StoreID
	}
	if !in.AccountID.IsZero() {
		accountID = &in.AccountID
	}
	inbox := requestState != nil && *requestState == string(sanction.RequestPending)
	var page sanction.MeasurePage
	err = s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		now := s.now()
		var after *time.Time
		var afterID *ids.MeasureID
		if in.After != nil {
			after, afterID = &in.After.SortAt, &in.After.ID
		}
		active, scheduled, err := s.stateIDs(ctx, q, in.AccountID, state, requestState != nil, now)
		if err != nil {
			return err
		}
		var list []listRow
		switch {
		case in.ReviewDue:
			rows, err := q.AdminMeasuresReviewDue(ctx, store.AdminMeasuresReviewDueParams{
				ActiveIds: ids.UUIDs(active), ScheduledIds: ids.UUIDs(scheduled), Now: now, StoreID: ids.UUIDPtr(storeID), AccountID: ids.UUIDPtr(accountID), BuyerID: db.NullID(in.BuyerID.UUID()), SubjectKind: subject, Basis: basis, RequestState: requestState, RequestKind: requestKind, State: state,
				SourceAuthorityOrderID: ids.UUIDPtr(in.SourceAuthorityOrderID), AfterAt: after, AfterID: ids.UUIDPtr(afterID), PageSize: size + 1,
			})
			if err != nil {
				return err
			}
			for _, r := range rows {
				list = append(list, listRow{row: r.ModerationMeasure, sortAt: *r.SortAt})
			}
		case inbox:
			rows, err := q.AdminMeasuresPendingRequests(ctx, store.AdminMeasuresPendingRequestsParams{
				StoreID: ids.UUIDPtr(storeID), AccountID: ids.UUIDPtr(accountID), BuyerID: db.NullID(in.BuyerID.UUID()), SubjectKind: subject, Now: now, Basis: basis, RequestKind: requestKind, State: state, ActiveIds: ids.UUIDs(active), ScheduledIds: ids.UUIDs(scheduled),
				SourceAuthorityOrderID: ids.UUIDPtr(in.SourceAuthorityOrderID), AfterAt: after, AfterID: ids.UUIDPtr(afterID), PageSize: size + 1,
			})
			if err != nil {
				return err
			}
			for _, r := range rows {
				list = append(list, listRow{row: r.ModerationMeasure, sortAt: r.SortAt})
			}
		default:
			rows, err := q.AdminMeasures(ctx, store.AdminMeasuresParams{
				StoreID: ids.UUIDPtr(storeID), AccountID: ids.UUIDPtr(accountID), BuyerID: db.NullID(in.BuyerID.UUID()), SubjectKind: subject, Now: now, Basis: basis, RequestState: requestState, RequestKind: requestKind, State: state, ActiveIds: ids.UUIDs(active), ScheduledIds: ids.UUIDs(scheduled),
				SourceAuthorityOrderID: ids.UUIDPtr(in.SourceAuthorityOrderID), AfterAt: after, AfterID: ids.UUIDPtr(afterID), PageSize: size + 1,
			})
			if err != nil {
				return err
			}
			for _, r := range rows {
				list = append(list, listRow{row: r, sortAt: r.CreatedAt})
			}
		}
		page, err = s.page(ctx, q, list, size, now)
		return err
	})
	return page, err
}

func (s *Service) StoreWithActive(ctx context.Context, storeID ids.StoreID) (sanction.StoreMeasures, error) {
	if err := sanction.Positive(storeID); err != nil {
		return sanction.StoreMeasures{}, err
	}
	var result sanction.StoreMeasures
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		now := s.now()
		var err error
		if result.Store, err = s.d.Stores.StoreView(ctx, storeID, now); err != nil {
			return err
		}
		idList := make([]ids.MeasureID, len(result.Store.EffectiveRestrictions()))
		for i, m := range result.Store.EffectiveRestrictions() {
			idList[i] = m.SourceID
		}
		rows, err := q.MeasuresByIDs(ctx, ids.UUIDs(idList))
		if err != nil {
			return err
		}
		if result.Active, err = s.hydrate(ctx, q, rows, detailList, now); err != nil {
			return err
		}
		latest, err := s.d.Stores.LatestStoreStanding(ctx, result.Store.AccountID)
		if err != nil {
			return err
		}
		result.Terminations = sanction.NewTerminationEffects(sanction.AvailableTerminationGrounds(seller.TerminationTarget{
			Closed: result.Store.Status == seller.Closed, LatestOfAccount: latest.StoreID == result.Store.StoreID,
		}), now)
		result.CreateMeasure = result.Store.ActionUnavailableReasons(seller.StoreActionCreateMeasure)
		slices.SortFunc(result.Active, func(a, b sanction.Measure) int {
			if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
				return c
			}
			return b.ID.Compare(a.ID)
		})
		return nil
	})
	return result, err
}
