package reads

import (
	"time"
	"uuid"

	. "github.com/go-jet/jet/v2/postgres"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/visibility"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type PostNoticeRow struct {
	ID          uuid.UUID   `db:"id"`
	StoreID     ids.StoreID `db:"store_id"`
	PublishedAt time.Time   `db:"published_at"`
}

type NoticePage struct {
	AfterPublished time.Time
	AfterID        uuid.UUID
	Limit          int64
}

func awaitingNotice(src visibility.Posts, since time.Time, extra BoolExpression) BoolExpression {
	return src.Where(src.T.FollowersNotifiedAt.IS_NULL(), src.T.PublishedAt.GT(TimestampzT(since)), extra)
}

func noticeColumns(src visibility.Posts) SelectStatement {
	return SELECT(src.T.ID.AS("id"), src.T.StoreID.AS("store_id"), src.T.PublishedAt.AS("published_at")).FROM(src.T)
}

func ListPostsAwaitingNotice(now, since time.Time, pg NoticePage) SelectStatement {
	src := visibility.ReadablePosts("p", now, visibility.Anonymous)
	after := ROW(src.T.PublishedAt, src.T.ID).GT(ROW(TimestampzT(pg.AfterPublished), UUID(pg.AfterID)))
	return noticeColumns(src).WHERE(awaitingNotice(src, since, after)).
		ORDER_BY(src.T.PublishedAt.ASC(), src.T.ID.ASC()).LIMIT(pg.Limit)
}

func PostAwaitingNotice(id uuid.UUID, now, since time.Time) SelectStatement {
	src := visibility.ReadablePosts("p", now, visibility.Anonymous)
	return noticeColumns(src).WHERE(awaitingNotice(src, since, src.T.ID.EQ(UUID(id))))
}
