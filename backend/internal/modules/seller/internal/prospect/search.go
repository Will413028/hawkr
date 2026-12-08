package prospect

import (
	"context"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
)

const (
	defaultSearchLimit = 500
	maxSearchLimit     = 1000
)

func (s *Service) Search(ctx context.Context, in model.ProspectSearchInput) ([]model.ProspectSearchHit, error) {
	limit, err := pagination.PageSize(in.Limit, defaultSearchLimit, maxSearchLimit)
	if err != nil {
		return nil, err
	}
	categoryIDs := make([]string, 0, len(in.CategoryIDs))
	for _, id := range in.CategoryIDs {
		if id = strings.TrimSpace(id); id != "" {
			categoryIDs = append(categoryIDs, id)
		}
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).SearchProspects(ctx, store.SearchProspectsParams{
		Category: model.LikePattern(in.Category), Region: model.LikePattern(in.Region), Keywords: model.LikePattern(in.Keywords),
		CategoryIds: categoryIDs, RowLimit: limit,
	})
	if err != nil {
		return nil, err
	}
	hits := make([]model.ProspectSearchHit, len(rows))
	for i, row := range rows {
		hits[i] = model.ProspectSearchHit{
			Prospect: toProspect(row.SellerProspect), Website: row.PrimaryWebsite, HitCategory: row.HitCategory, HitRegion: row.HitRegion,
			HitKeywords: row.HitKeywords, HitCategoryIDs: row.HitCategoryIds,
		}
	}
	return hits, nil
}

func (s *Service) Contact(ctx context.Context, id int64) (model.ProspectContact, error) {
	if err := model.Positive(id); err != nil {
		return model.ProspectContact{}, err
	}
	row, err := store.New(s.d.DB.Conn(ctx)).ProspectContactForShare(ctx, id)
	if err != nil {
		return model.ProspectContact{}, notFound(err)
	}
	return model.ProspectContact{ProspectID: row.ProspectID, DisplayName: row.DisplayName, Email: row.PrimaryEmail, Status: model.ProspectStatus(row.Status)}, nil
}

func (s *Service) Duplicates(ctx context.Context, pageSize int32, after *model.DuplicateCursor) (model.DuplicatePage, error) {
	size, err := pagination.PageSize(pageSize, 50, 200)
	if err != nil {
		return model.DuplicatePage{}, err
	}
	params := store.DuplicateProspectPairsParams{PageSize: size + 1}
	if after != nil {
		params.AfterLeftID, params.AfterRightID = &after.LeftID, &after.RightID
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).DuplicateProspectPairs(ctx, params)
	if err != nil {
		return model.DuplicatePage{}, err
	}
	hasMore := len(rows) > int(size)
	if hasMore {
		rows = rows[:size]
	}
	page := model.DuplicatePage{Items: make([]model.DuplicatePair, len(rows))}
	for i, row := range rows {
		page.Items[i] = model.DuplicatePair{Left: toProspect(row.SellerProspect), Right: toProspect(row.SellerProspect_2), MatchedOn: reasonsOf(row.MatchedOn)}
	}
	if hasMore {
		last := page.Items[len(page.Items)-1]
		page.Next = &model.DuplicateCursor{LeftID: last.Left.ID, RightID: last.Right.ID}
	}
	return page, nil
}

func (s *Service) TaxIDMatches(ctx context.Context, pageSize int32, after *model.TaxIDMatchCursor) (model.TaxIDMatchPage, error) {
	size, err := pagination.PageSize(pageSize, 50, 200)
	if err != nil {
		return model.TaxIDMatchPage{}, err
	}
	params := store.ProspectTaxIDMatchesParams{PageSize: size + 1}
	if after != nil {
		params.AfterProspectID, params.AfterStoreID = &after.ProspectID, &after.StoreID
	}
	q := store.New(s.d.DB.Conn(ctx))
	rows, err := q.ProspectTaxIDMatches(ctx, params)
	if err != nil {
		return model.TaxIDMatchPage{}, err
	}
	hasMore := len(rows) > int(size)
	if hasMore {
		rows = rows[:size]
	}
	ids := make([]int64, len(rows))
	for i, row := range rows {
		ids[i] = row.ProspectID
	}
	prospects, err := q.ProspectsByIDs(ctx, ids)
	if err != nil {
		return model.TaxIDMatchPage{}, err
	}
	byID := make(map[int64]model.Prospect, len(prospects))
	for _, row := range prospects {
		byID[row.ProspectID] = toProspect(row)
	}
	page := model.TaxIDMatchPage{Items: make([]model.TaxIDMatch, len(rows))}
	for i, row := range rows {
		page.Items[i] = model.TaxIDMatch{
			Prospect: byID[row.ProspectID], StoreID: row.StoreID, StoreName: row.StoreName, CompanyName: row.CompanyName,
			KYCStatus: model.KYCStatus(row.KycStatus),
		}
	}
	if hasMore {
		last := rows[len(rows)-1]
		page.Next = &model.TaxIDMatchCursor{ProspectID: last.ProspectID, StoreID: last.StoreID}
	}
	return page, nil
}

func reasonsOf(in []string) []model.MatchReason {
	out := make([]model.MatchReason, len(in))
	for i, s := range in {
		out[i] = model.MatchReason(s)
	}
	return out
}
