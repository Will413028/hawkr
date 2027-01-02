package reads

import (
	"time"
	"uuid"

	. "github.com/go-jet/jet/v2/postgres"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/jet/table"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/visibility"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type PostRow struct {
	store.SocialPost
	store.SocialPostStat
}

type PostPage struct {
	AfterPublished time.Time
	AfterID        uuid.UUID
	Limit          int64
}

func postsWithStats(src visibility.Posts) SelectStatement {
	s := table.PostStats.AS("s")
	cols := project(plain(src.T.AllColumns), plain(s.AllColumns))
	return SELECT(cols[0], cols[1:]...).FROM(src.T.INNER_JOIN(s, s.PostID.EQ(src.T.ID)))
}

func afterPost(src visibility.Posts, pg PostPage) BoolExpression {
	return ROW(src.T.PublishedAt, src.T.ID).LT(ROW(TimestampzT(pg.AfterPublished), UUID(pg.AfterID)))
}

func newestFirst(src visibility.Posts) []OrderByClause {
	return []OrderByClause{src.T.PublishedAt.DESC(), src.T.ID.DESC()}
}

func GetPublicPost(id uuid.UUID, now time.Time, v visibility.Viewer) SelectStatement {
	src := visibility.ReadablePosts("p", now, v)
	return postsWithStats(src).WHERE(src.Where(src.T.ID.EQ(UUID(id))))
}

type BoolRow struct {
	Value bool `db:"value"`
}

func PostIsPublic(id uuid.UUID, now time.Time, v visibility.Viewer) SelectStatement {
	src := visibility.ReadablePosts("p", now, v)
	return SELECT(EXISTS(SELECT(src.T.ID).FROM(src.T).WHERE(src.Where(src.T.ID.EQ(UUID(id))))).AS("value"))
}

type IDRow struct {
	ID uuid.UUID `db:"id"`
}

func PublicPostIDs(ids []uuid.UUID, now time.Time) SelectStatement {
	src := visibility.ReadablePosts("p", now, visibility.Anonymous)
	in := make([]Expression, len(ids))
	for i, id := range ids {
		in[i] = UUID(id)
	}
	return SELECT(src.T.ID.AS("id")).FROM(src.T).WHERE(src.Where(src.T.ID.IN(in...)))
}

func ListFeedPosts(now time.Time, v visibility.Viewer, pg PostPage) SelectStatement {
	src := visibility.ReadablePosts("p", now, v)
	return postsWithStats(src).WHERE(src.Where(afterPost(src, pg))).ORDER_BY(newestFirst(src)...).LIMIT(pg.Limit)
}

func ListStorePublicPosts(storeID ids.StoreID, now time.Time, v visibility.Viewer, pg PostPage) SelectStatement {
	src := visibility.ReadablePosts("p", now, v)
	return postsWithStats(src).WHERE(src.Where(src.T.StoreID.EQ(visibility.StoreLiteral(storeID)), afterPost(src, pg))).ORDER_BY(newestFirst(src)...).LIMIT(pg.Limit)
}

func ListHashtagPosts(name string, now time.Time, v visibility.Viewer, pg PostPage) SelectStatement {
	src := visibility.ReadablePosts("p", now, v)
	h := table.PostHashtags.AS("h")
	s := table.PostStats.AS("s")
	cols := project(plain(src.T.AllColumns), plain(s.AllColumns))
	after := ROW(h.PublishedAt, h.PostID).LT(ROW(TimestampzT(pg.AfterPublished), UUID(pg.AfterID)))
	return SELECT(cols[0], cols[1:]...).
		FROM(h.INNER_JOIN(src.T, src.T.ID.EQ(h.PostID)).INNER_JOIN(s, s.PostID.EQ(src.T.ID))).
		WHERE(src.Where(h.Name.EQ(String(name)), h.PublishedAt.IS_NOT_NULL(), after)).
		ORDER_BY(h.PublishedAt.DESC(), h.PostID.DESC()).
		LIMIT(pg.Limit)
}

func TopPosts(now time.Time, v visibility.Viewer, sampleSize, limit int64) SelectStatement {
	inner := visibility.ReadablePosts("p0", now, v)
	latest := SELECT(inner.T.ID.AS("id")).FROM(inner.T).WHERE(inner.Where()).
		ORDER_BY(inner.T.PublishedAt.DESC(), inner.T.ID.DESC()).LIMIT(sampleSize).AsTable("latest")
	src := visibility.ReadablePosts("p", now, v)
	s := table.PostStats.AS("s")
	cols := project(plain(src.T.AllColumns), plain(s.AllColumns))
	return SELECT(cols[0], cols[1:]...).
		FROM(latest.INNER_JOIN(src.T, src.T.ID.EQ(StringColumn("id").From(latest))).INNER_JOIN(s, s.PostID.EQ(src.T.ID))).
		WHERE(src.Where()).
		ORDER_BY(s.ViewCount.DESC(), src.T.PublishedAt.DESC(), src.T.ID.DESC()).
		LIMIT(limit)
}

type HashtagCountRow struct {
	Name      string `db:"name"`
	PostCount int64  `db:"post_count"`
}

func hashtagCounts(now time.Time, limit int64, filter func(h *table.PostHashtagsTable, p *table.PostsTable) BoolExpression) SelectStatement {
	src := visibility.ReadablePosts("p", now, visibility.Anonymous)
	h := table.PostHashtags.AS("h")
	cnt := COUNT(STAR)
	return SELECT(h.Name.AS("name"), cnt.AS("post_count")).
		FROM(h.INNER_JOIN(src.T, src.T.ID.EQ(h.PostID))).
		WHERE(src.Where(filter(h, src.T))).
		GROUP_BY(h.Name).
		ORDER_BY(cnt.DESC(), h.Name.ASC()).
		LIMIT(limit)
}

func SuggestHashtags(pattern string, now time.Time, limit int64) SelectStatement {
	return hashtagCounts(now, limit, func(h *table.PostHashtagsTable, _ *table.PostsTable) BoolExpression {
		return h.Name.LIKE(String(pattern))
	})
}

func TrendingHashtags(start, end, now time.Time, limit int64) SelectStatement {
	return hashtagCounts(now, limit, func(_ *table.PostHashtagsTable, p *table.PostsTable) BoolExpression {
		return p.PublishedAt.GT_EQ(TimestampzT(start)).AND(p.PublishedAt.LT(TimestampzT(end)))
	})
}
