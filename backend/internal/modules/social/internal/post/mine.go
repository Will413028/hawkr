package post

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (s *Service) Mine(ctx context.Context, st seller.Store, id uuid.UUID) (model.Post, error) {
	if err := seller.Authorize(uitext.LocaleFrom(ctx), st, model.StoreReadCapability); err != nil {
		return model.Post{}, err
	}
	return s.Own(ctx, st.StoreID, id)
}

func (s *Service) ListMine(ctx context.Context, st seller.Store, status model.PostStatus, scheduled *bool, after *model.CreatedPostCursor, size int32) (model.CreatedPostPage, error) {
	if err := seller.Authorize(uitext.LocaleFrom(ctx), st, model.StoreReadCapability); err != nil {
		return model.CreatedPostPage{}, err
	}
	return s.ListOwn(ctx, st.StoreID, status, scheduled, after, size)
}

func (s *Service) Summary(ctx context.Context, st seller.Store) (model.StoreSummary, error) {
	if err := seller.Authorize(uitext.LocaleFrom(ctx), st, model.StoreReadCapability); err != nil {
		return model.StoreSummary{}, err
	}
	out := model.StoreSummary{Posts: map[model.PostStatus]int64{}, Scheduled: map[model.PostStatus]int64{}}
	for _, status := range model.PostStatusValues() {
		out.Posts[status], out.Scheduled[status] = 0, 0
	}
	rows, err := s.q(ctx).CountStorePostsByStatus(ctx, st.StoreID)
	if err != nil {
		return out, fmt.Errorf("social：計算貼文篇數：%w", err)
	}
	for _, r := range rows {
		status := model.PostStatus(r.Status)
		if !validStatus(status) {
			return out, fmt.Errorf("social：貼文 status %q 不在值域內", r.Status)
		}
		out.Posts[status], out.Scheduled[status] = r.Posts, r.Scheduled
	}
	return out, nil
}
