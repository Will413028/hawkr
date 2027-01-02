package buyermeasure

import (
	"context"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
)

type EnforcedCursor struct {
	StartsAt time.Time
	BuyerID  ids.BuyerID
}

func (c EnforcedCursor) Valid() bool { return !c.BuyerID.IsZero() && !c.StartsAt.IsZero() }

type EnforcedMeasure struct {
	ID       ids.MeasureID
	Kind     Kind
	StartsAt time.Time
	EndsAt   *time.Time
}

type EnforcedBuyer struct {
	BuyerID   ids.BuyerID
	AccountID ids.AccountID
	Measures  []EnforcedMeasure
}

type EnforcedPage struct {
	Items []EnforcedBuyer
	Total int64
	Next  *EnforcedCursor
}

type EnforcedFilter struct{ Kinds []Kind }

func (s *Service) EnforcedBuyers(ctx context.Context, f EnforcedFilter, after *EnforcedCursor, size int32) (EnforcedPage, error) {
	kinds := f.Kinds
	if len(kinds) == 0 {
		kinds = []Kind{Restriction, Suspension}
	}
	params := make([]string, len(kinds))
	for i, k := range kinds {
		if !k.HasPeriod() {
			return EnforcedPage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "only restrictions and account suspensions are listed").On("Kinds")
		}
		params[i] = string(k)
	}
	slices.Sort(params)
	size, err := pagination.PageSize(size, enforcedDefaultPageSize, enforcedMaxPageSize)
	if err != nil {
		return EnforcedPage{}, err
	}
	query := store.ListEnforcedBuyersParams{Kinds: params, HasCursor: after != nil, MaxRows: size + 1}
	if after != nil {
		query.BeforeStartsAt, query.BeforeBuyerID = after.StartsAt, after.BuyerID.UUID()
	}
	var out EnforcedPage
	err = s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		now := s.now()
		query.Now = now
		rows, err := q.ListEnforcedBuyers(ctx, query)
		if err != nil {
			return fmt.Errorf("moderation：列出受限與停權中的買家：%w", err)
		}
		if out.Total, err = q.CountEnforcedBuyers(ctx, store.CountEnforcedBuyersParams{Kinds: params, Now: now}); err != nil {
			return fmt.Errorf("moderation：計算受限與停權中的買家：%w", err)
		}
		more := len(rows) > int(size)
		if more {
			rows = rows[:size]
		}
		out.Items = make([]EnforcedBuyer, len(rows))
		buyerIDs := make([]ids.BuyerID, len(rows))
		at := make(map[uuid.UUID]int, len(rows))
		for i, r := range rows {
			out.Items[i] = EnforcedBuyer{BuyerID: ids.From[ids.BuyerID](r.BuyerID), AccountID: ids.From[ids.AccountID](r.AccountID)}
			buyerIDs[i], at[r.BuyerID] = out.Items[i].BuyerID, i
		}
		measures, err := q.ActiveMeasuresOfBuyers(ctx, store.ActiveMeasuresOfBuyersParams{BuyerIds: ids.UUIDs(buyerIDs), Now: now})
		if err != nil {
			return fmt.Errorf("moderation：讀取買家生效中的措施：%w", err)
		}
		for _, m := range measures {
			i := at[m.BuyerID]
			out.Items[i].Measures = append(out.Items[i].Measures, EnforcedMeasure{ID: m.ID, Kind: Kind(m.Kind), StartsAt: m.StartsAt, EndsAt: m.EndsAt})
		}
		if more {
			last := rows[len(rows)-1]
			out.Next = &EnforcedCursor{StartsAt: last.LatestStartsAt, BuyerID: ids.From[ids.BuyerID](last.BuyerID)}
		}
		return nil
	})
	return out, err
}

const (
	enforcedDefaultPageSize = 20
	enforcedMaxPageSize     = 100
)

func (s *Service) CreatableKinds(ctx context.Context, buyerID ids.BuyerID) ([]Kind, error) {
	accountID, err := s.d.Buyers.AccountIDByBuyerID(ctx, buyerID)
	if err != nil {
		return nil, err
	}
	account, err := s.d.Accounts.Account(ctx, accountID)
	if err != nil {
		return nil, err
	}
	kinds := []Kind{Warning}
	if account.Deleted {
		return kinds, nil
	}
	kinds = append(kinds, Restriction)
	switch _, err := s.d.Stores.CurrentStore(ctx, accountID); {
	case apperr.KindOf(err) == apperr.KindNotFound:
		kinds = append(kinds, Suspension)
	case err != nil:
		return nil, err
	}
	return kinds, nil
}

func (s *Service) LiveAccountID(ctx context.Context, buyerID ids.BuyerID) (ids.AccountID, error) {
	accountID, err := s.d.Buyers.AccountIDByBuyerID(ctx, buyerID)
	if apperr.KindOf(err) == apperr.KindNotFound {
		return ids.AccountID{}, nil
	}
	if err != nil {
		return ids.AccountID{}, err
	}
	account, err := s.d.Accounts.Account(ctx, accountID)
	if apperr.KindOf(err) == apperr.KindNotFound || err == nil && account.Deleted {
		return ids.AccountID{}, nil
	}
	if err != nil {
		return ids.AccountID{}, err
	}
	return accountID, nil
}
