package lead

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/prospect/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/prospect/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
)

func (s *Service) Duplicates(ctx context.Context, pageSize int32, after *model.DuplicateCursor) (model.DuplicatePage, error) {
	size, err := pagination.PageSize(pageSize, 50, 200)
	if err != nil {
		return model.DuplicatePage{}, err
	}
	params := store.DuplicateProspectPairsParams{PageSize: size + 1}
	if after != nil {
		params.AfterLeftCreatedAt, params.AfterLeftID = &after.LeftCreatedAt, ids.UUIDPtr(&after.LeftID)
		params.AfterRightCreatedAt, params.AfterRightID = &after.RightCreatedAt, ids.UUIDPtr(&after.RightID)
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
		page.Items[i] = model.DuplicatePair{Left: toProspect(row.ProspectProspect), Right: toProspect(row.ProspectProspect_2), MatchedOn: reasonsOf(row.MatchedOn)}
	}
	if hasMore {
		last := page.Items[len(page.Items)-1]
		page.Next = &model.DuplicateCursor{LeftCreatedAt: last.Left.CreatedAt, LeftID: last.Left.ID, RightCreatedAt: last.Right.CreatedAt, RightID: last.Right.ID}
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
