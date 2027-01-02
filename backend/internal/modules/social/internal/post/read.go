package post

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/hashtag"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/reads"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/visibility"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func toPost(p store.SocialPost, s store.SocialPostStat, tags []model.Hashtag) model.Post {
	out := model.Post{
		ID: p.ID, StoreID: p.StoreID, Body: p.Body, ProductID: p.ProductID, Status: model.PostStatus(p.Status),
		PublishedAt: p.PublishedAt, Version: p.Version, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt, Hashtags: tags,
		Stats: model.PostStats{Likes: s.LikeCount, Comments: s.CommentCount, Views: s.ViewCount, Shares: s.ShareCount},
	}
	if p.ImageKey != nil {
		out.ImageKey = *p.ImageKey
	}
	return out
}

type postRow struct {
	post  store.SocialPost
	stats store.SocialPostStat
}

func (s *Service) withTags(ctx context.Context, rows []postRow) ([]model.Post, error) {
	out := make([]model.Post, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.post.ID
	}
	tagRows, err := s.q(ctx).ListHashtagsOfPosts(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("social：讀取貼文標籤：%w", err)
	}
	byPost := make(map[uuid.UUID][]model.Hashtag, len(rows))
	for _, t := range tagRows {
		byPost[t.PostID] = append(byPost[t.PostID], model.Hashtag{Name: t.Name, Display: t.DisplayName})
	}
	for i, r := range rows {
		out[i] = toPost(r.post, r.stats, byPost[r.post.ID])
	}
	return out, nil
}

func (s *Service) Own(ctx context.Context, storeID ids.StoreID, id uuid.UUID) (model.Post, error) {
	row, err := s.q(ctx).GetPost(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && row.SocialPost.StoreID != storeID {
		return model.Post{}, notFound(ctx)
	}
	if err != nil {
		return model.Post{}, fmt.Errorf("social：讀取貼文 %s：%w", id, err)
	}
	posts, err := s.withTags(ctx, []postRow{{row.SocialPost, row.SocialPostStat}})
	if err != nil {
		return model.Post{}, err
	}
	if err := s.markTakedowns(ctx, posts); err != nil {
		return model.Post{}, err
	}
	if err := s.markReadable(ctx, posts); err != nil {
		return model.Post{}, err
	}
	if err := s.markPendingSchedules(ctx, posts); err != nil {
		return model.Post{}, err
	}
	return posts[0], nil
}

func (s *Service) markReadable(ctx context.Context, posts []model.Post) error {
	ids := make([]uuid.UUID, 0, len(posts))
	for _, p := range posts {
		if p.Status == model.StatusPublished {
			ids = append(ids, p.ID)
		}
	}
	readable, err := s.PublicIDs(ctx, ids)
	if err != nil {
		return err
	}
	for i := range posts {
		posts[i].Readable = readable[posts[i].ID]
	}
	return nil
}

func markPublic(posts []model.Post) {
	for i := range posts {
		posts[i].Readable = true
	}
}

func (s *Service) markTakedowns(ctx context.Context, posts []model.Post) error {
	if len(posts) == 0 {
		return nil
	}
	postIDs := make([]uuid.UUID, len(posts))
	for i, p := range posts {
		postIDs[i] = p.ID
	}
	rows, err := s.q(ctx).TakedownMeasuresOfPosts(ctx, postIDs)
	if err != nil {
		return fmt.Errorf("social：讀取貼文的下架措施：%w", err)
	}
	byPost := make(map[uuid.UUID]ids.MeasureID, len(rows))
	for _, r := range rows {
		byPost[*r.PostID] = r.MeasureID
	}
	for i := range posts {
		if m, ok := byPost[posts[i].ID]; ok {
			posts[i].TakedownMeasureID = &m
		}
	}
	return nil
}

func viewerOf(c model.Caller) visibility.Viewer { return visibility.Viewer{BuyerID: c.BuyerID} }

func (s *Service) Public(ctx context.Context, c model.Caller, id uuid.UUID) (model.Post, error) {
	row, err := reads.One[reads.PostRow](ctx, s.d.DB.Conn(ctx), reads.GetPublicPost(id, s.d.Now().UTC(), viewerOf(c)))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Post{}, notFound(ctx)
	}
	if err != nil {
		return model.Post{}, fmt.Errorf("social：讀取公開貼文 %s：%w", id, err)
	}
	posts, err := s.withTags(ctx, []postRow{{row.SocialPost, row.SocialPostStat}})
	if err != nil {
		return model.Post{}, err
	}
	markPublic(posts)
	return posts[0], nil
}

func (s *Service) PublicIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	if len(ids) == 0 {
		return map[uuid.UUID]bool{}, nil
	}
	rows, err := reads.Many[reads.IDRow](ctx, s.d.DB.Conn(ctx), reads.PublicPostIDs(ids, s.d.Now().UTC()))
	if err != nil {
		return nil, fmt.Errorf("social：批次讀取貼文的公開可讀性：%w", err)
	}
	out := make(map[uuid.UUID]bool, len(rows))
	for _, r := range rows {
		out[r.ID] = true
	}
	return out, nil
}

func page[R any](rows []R, size int32) ([]R, bool) {
	if len(rows) > int(size) {
		return rows[:size], true
	}
	return rows, false
}

func (s *Service) feedPage(ctx context.Context, rows []postRow, size int32, more bool) (model.PostPage, error) {
	posts, err := s.withTags(ctx, rows)
	if err != nil {
		return model.PostPage{}, err
	}
	markPublic(posts)
	out := model.PostPage{Posts: posts}
	if more {
		last := rows[len(rows)-1].post
		out.Next = &model.PostCursor{PublishedAt: *last.PublishedAt, ID: last.ID}
	}
	return out, nil
}

func (s *Service) ListFeed(ctx context.Context, c model.Caller, after *model.PostCursor, size int32) (model.PostPage, error) {
	size, err := pagination.PageSize(size, model.DefaultPageSize, model.MaxPageSize)
	if err != nil {
		return model.PostPage{}, err
	}
	at, id := after.Key()
	rows, err := reads.Many[reads.PostRow](ctx, s.d.DB.Conn(ctx), reads.ListFeedPosts(s.d.Now().UTC(), viewerOf(c), reads.PostPage{AfterPublished: at, AfterID: id, Limit: int64(size) + 1}))
	if err != nil {
		return model.PostPage{}, fmt.Errorf("social：列出動態牆：%w", err)
	}
	rows, more := page(rows, size)
	pr := make([]postRow, len(rows))
	for i, r := range rows {
		pr[i] = postRow{r.SocialPost, r.SocialPostStat}
	}
	return s.feedPage(ctx, pr, size, more)
}

func (s *Service) ListStore(ctx context.Context, c model.Caller, storeID ids.StoreID, after *model.PostCursor, size int32) (model.PostPage, error) {
	size, err := pagination.PageSize(size, model.DefaultPageSize, model.MaxPageSize)
	if err != nil {
		return model.PostPage{}, err
	}
	at, id := after.Key()
	rows, err := reads.Many[reads.PostRow](ctx, s.d.DB.Conn(ctx), reads.ListStorePublicPosts(storeID, s.d.Now().UTC(), viewerOf(c), reads.PostPage{AfterPublished: at, AfterID: id, Limit: int64(size) + 1}))
	if err != nil {
		return model.PostPage{}, fmt.Errorf("social：列出店家的貼文：%w", err)
	}
	rows, more := page(rows, size)
	pr := make([]postRow, len(rows))
	for i, r := range rows {
		pr[i] = postRow{r.SocialPost, r.SocialPostStat}
	}
	return s.feedPage(ctx, pr, size, more)
}

func (s *Service) ListByHashtag(ctx context.Context, c model.Caller, tag string, after *model.PostCursor, size int32) (model.PostPage, error) {
	size, err := pagination.PageSize(size, model.DefaultPageSize, model.MaxPageSize)
	if err != nil {
		return model.PostPage{}, err
	}
	name, _, ok := hashtag.Normalize(tag)
	if !ok {
		return model.PostPage{}, nil
	}
	if err := hashtag.ValidName(uitext.LocaleFrom(ctx), name); err != nil {
		return model.PostPage{}, err
	}
	at, id := after.Key()
	rows, err := reads.Many[reads.PostRow](ctx, s.d.DB.Conn(ctx), reads.ListHashtagPosts(name, s.d.Now().UTC(), viewerOf(c), reads.PostPage{AfterPublished: at, AfterID: id, Limit: int64(size) + 1}))
	if err != nil {
		return model.PostPage{}, fmt.Errorf("social：列出標籤的貼文：%w", err)
	}
	rows, more := page(rows, size)
	pr := make([]postRow, len(rows))
	for i, r := range rows {
		pr[i] = postRow{r.SocialPost, r.SocialPostStat}
	}
	return s.feedPage(ctx, pr, size, more)
}

func (s *Service) markPendingSchedules(ctx context.Context, posts []model.Post) error {
	if len(posts) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(posts))
	for i, p := range posts {
		ids[i] = p.ID
	}
	rows, err := s.q(ctx).PendingSchedulesOfPosts(ctx, ids)
	if err != nil {
		return fmt.Errorf("social：讀取貼文的待發布排程：%w", err)
	}
	byPost := make(map[uuid.UUID]*model.PendingSchedule, len(rows))
	for _, r := range rows {
		byPost[r.PostID] = &model.PendingSchedule{PublishAt: r.PublishAt, By: model.ScheduleKind(r.ScheduledByKind)}
	}
	for i := range posts {
		posts[i].PendingSchedule = byPost[posts[i].ID]
	}
	return nil
}

func (s *Service) ListOwn(ctx context.Context, storeID ids.StoreID, status model.PostStatus, scheduled *bool, after *model.CreatedPostCursor, size int32) (model.CreatedPostPage, error) {
	size, err := pagination.PageSize(size, model.DefaultPageSize, model.MaxPageSize)
	if err != nil {
		return model.CreatedPostPage{}, err
	}
	if status != "" && !validStatus(status) {
		return model.CreatedPostPage{}, errInvalidStatus(ctx)
	}
	at, id := after.Key()
	p := store.ListOwnPostsParams{StoreID: storeID, Status: string(status), Scheduled: scheduled, AfterCreated: at, AfterID: id, MaxRows: size + 1}
	rows, err := s.q(ctx).ListOwnPosts(ctx, p)
	if err != nil {
		return model.CreatedPostPage{}, fmt.Errorf("social：列出自己的貼文：%w", err)
	}
	rows, more := page(rows, size)
	pr := make([]postRow, len(rows))
	for i, r := range rows {
		pr[i] = postRow{r.SocialPost, r.SocialPostStat}
	}
	out, err := s.createdPage(ctx, pr, more)
	if err != nil {
		return model.CreatedPostPage{}, err
	}
	if err := s.markPendingSchedules(ctx, out.Posts); err != nil {
		return model.CreatedPostPage{}, err
	}
	return out, nil
}

func (s *Service) createdPage(ctx context.Context, rows []postRow, more bool) (model.CreatedPostPage, error) {
	posts, err := s.withTags(ctx, rows)
	if err != nil {
		return model.CreatedPostPage{}, err
	}
	if err := s.markTakedowns(ctx, posts); err != nil {
		return model.CreatedPostPage{}, err
	}
	if err := s.markReadable(ctx, posts); err != nil {
		return model.CreatedPostPage{}, err
	}
	out := model.CreatedPostPage{Posts: posts}
	if more {
		last := rows[len(rows)-1].post
		out.Next = &model.CreatedPostCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	return out, nil
}

func (s *Service) ListAdmin(ctx context.Context, f model.AdminPostFilter, after *model.CreatedPostCursor, size int32) (model.CreatedPostPage, error) {
	size, err := pagination.PageSize(size, model.DefaultPageSize, model.MaxPageSize)
	if err != nil {
		return model.CreatedPostPage{}, err
	}
	at, id := after.Key()
	rows, err := s.q(ctx).ListAdminPosts(ctx, store.ListAdminPostsParams{TakenDown: f.TakenDown, AfterCreated: at, AfterID: id, MaxRows: size + 1})
	if err != nil {
		return model.CreatedPostPage{}, fmt.Errorf("social：後台列出貼文：%w", err)
	}
	rows, more := page(rows, size)
	pr := make([]postRow, len(rows))
	for i, r := range rows {
		pr[i] = postRow{r.SocialPost, r.SocialPostStat}
	}
	return s.createdPage(ctx, pr, more)
}

func (s *Service) Top(ctx context.Context, c model.Caller, n int32) ([]model.Post, error) {
	if n < 0 {
		return nil, errNegative(ctx)
	}
	n = min(n, model.MaxTopPosts)
	rows, err := reads.Many[reads.PostRow](ctx, s.d.DB.Conn(ctx), reads.TopPosts(s.d.Now().UTC(), viewerOf(c), model.MaxTopPosts, int64(n)))
	if err != nil {
		return nil, fmt.Errorf("social：讀取熱門貼文：%w", err)
	}
	pr := make([]postRow, len(rows))
	for i, r := range rows {
		pr[i] = postRow{r.SocialPost, r.SocialPostStat}
	}
	posts, err := s.withTags(ctx, pr)
	if err != nil {
		return nil, err
	}
	markPublic(posts)
	return posts, nil
}

func (s *Service) SuggestHashtags(ctx context.Context, q string, contains bool, limit int32) ([]model.HashtagCount, error) {
	pattern, ok, err := hashtag.SearchPattern(uitext.LocaleFrom(ctx), q, contains)
	if err != nil || !ok {
		return nil, err
	}
	limit, err = pagination.PageSize(limit, 10, 20)
	if err != nil {
		return nil, err
	}
	rows, err := reads.Many[reads.HashtagCountRow](ctx, s.d.DB.Conn(ctx), reads.SuggestHashtags(pattern, s.d.Now().UTC(), int64(limit)))
	if err != nil {
		return nil, fmt.Errorf("social：標籤建議：%w", err)
	}
	out := make([]model.HashtagCount, len(rows))
	for i, r := range rows {
		out[i] = model.HashtagCount{Name: r.Name, Posts: r.PostCount}
	}
	return out, nil
}

func (s *Service) TrendingHashtags(ctx context.Context, from, to time.Time, limit int32) ([]model.HashtagCount, error) {
	if !from.Before(to) {
		return nil, errBadWindow(ctx)
	}
	if to.Sub(from) > model.MaxTrendingWindow {
		return nil, errWindowTooLong(ctx)
	}
	limit, err := pagination.PageSize(limit, 20, 50)
	if err != nil {
		return nil, err
	}
	rows, err := reads.Many[reads.HashtagCountRow](ctx, s.d.DB.Conn(ctx), reads.TrendingHashtags(from, to, s.d.Now().UTC(), int64(limit)))
	if err != nil {
		return nil, fmt.Errorf("social：熱門標籤：%w", err)
	}
	out := make([]model.HashtagCount, len(rows))
	for i, r := range rows {
		out[i] = model.HashtagCount{Name: r.Name, Posts: r.PostCount}
	}
	return out, nil
}
