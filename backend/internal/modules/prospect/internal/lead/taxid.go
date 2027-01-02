package lead

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/prospect/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/prospect/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
)

func (s *Service) TaxIDMatches(ctx context.Context, pageSize int32, after *model.TaxIDMatchCursor) (model.TaxIDMatchPage, error) {
	size, err := pagination.PageSize(pageSize, 50, 200)
	if err != nil {
		return model.TaxIDMatchPage{}, err
	}
	var page model.TaxIDMatchPage
	err = s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		page, err = s.scanTaxIDMatches(ctx, int(size), after)
		return err
	})
	if err != nil {
		return model.TaxIDMatchPage{}, err
	}
	return page, nil
}

func (s *Service) scanTaxIDMatches(ctx context.Context, size int, after *model.TaxIDMatchCursor) (model.TaxIDMatchPage, error) {
	q := store.New(s.d.DB.Conn(ctx))
	var from store.ProspectsWithTaxIDParams
	if after != nil {
		from = store.ProspectsWithTaxIDParams{FromCreatedAt: &after.CreatedAt, FromID: ids.UUIDPtr(&after.ProspectID), IncludeFrom: true}
	}
	var items []model.TaxIDMatch
	var next *model.TaxIDMatchCursor
	for {
		limit := s.taxIDBatch
		from.RowLimit = limit + 1
		rows, err := q.ProspectsWithTaxID(ctx, from)
		if err != nil {
			return model.TaxIDMatchPage{}, err
		}
		more := len(rows) > int(limit)
		if more {
			rows = rows[:limit]
		}
		matches, err := s.matchStores(ctx, q, rows, after)
		if err != nil {
			return model.TaxIDMatchPage{}, err
		}
		items = append(items, matches...)
		if len(items) > size {
			items = items[:size]
			last := items[size-1]
			next = &model.TaxIDMatchCursor{CreatedAt: last.Prospect.CreatedAt, ProspectID: last.Prospect.ID, StoreID: last.StoreID}
			break
		}
		if !more {
			break
		}
		last := rows[len(rows)-1]
		from = store.ProspectsWithTaxIDParams{FromCreatedAt: &last.CreatedAt, FromID: ids.UUIDPtr(&last.ProspectID)}
	}
	return model.TaxIDMatchPage{Items: items, Next: next}, nil
}

func (s *Service) matchStores(ctx context.Context, q *store.Queries, rows []store.ProspectProspect, after *model.TaxIDMatchCursor) ([]model.TaxIDMatch, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	taxIDs := make([]string, len(rows))
	for i, row := range rows {
		taxIDs[i] = *row.TaxID
	}
	found, err := s.d.Stores.TaxIDStores(ctx, taxIDs)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	storeIDs := make([]ids.StoreID, len(found))
	byTaxID := map[string][]seller.TaxIDStore{}
	for i, st := range found {
		storeIDs[i] = st.StoreID
		byTaxID[st.TaxID] = append(byTaxID[st.TaxID], st)
	}
	claimedIDs, err := q.ClaimedStores(ctx, ids.UUIDs(storeIDs))
	if err != nil {
		return nil, err
	}
	claimed := make(map[ids.StoreID]bool, len(claimedIDs))
	for _, id := range claimedIDs {
		claimed[ids.From[ids.StoreID](id)] = true
	}
	var out []model.TaxIDMatch
	for _, row := range rows {
		for _, st := range byTaxID[*row.TaxID] {
			if claimed[st.StoreID] || (after != nil && row.ProspectID == after.ProspectID && st.StoreID.Compare(after.StoreID) <= 0) {
				continue
			}
			out = append(out, model.TaxIDMatch{
				Prospect: toProspect(row), StoreID: st.StoreID, StoreName: st.StoreName, CompanyName: st.CompanyName, KYCStatus: st.KYCStatus,
			})
		}
	}
	return out, nil
}
