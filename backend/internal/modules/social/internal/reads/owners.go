package reads

import (
	"time"
	"uuid"

	. "github.com/go-jet/jet/v2/postgres"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/visibility"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type OwnerRow struct {
	ActorKind string      `db:"actor_kind"`
	ActorID   uuid.UUID   `db:"actor_id"`
	StoreID   ids.StoreID `db:"store_id"`
	ExistsNow bool        `db:"exists_now"`
	Readable  bool        `db:"readable"`
}

type PostOwnerRow struct {
	StoreID   ids.StoreID `db:"store_id"`
	ExistsNow bool        `db:"exists_now"`
	Readable  bool        `db:"readable"`
}

func GetCommentOwner(id uuid.UUID, now time.Time) SelectStatement {
	c := visibility.CommentsOf("c", visibility.Anonymous)
	p := visibility.ReadablePosts("p", now, visibility.Anonymous)
	return SELECT(
		c.T.ActorKind.AS("actor_kind"), c.T.ActorID.AS("actor_id"), p.T.StoreID.AS("store_id"),
		c.T.DeletedAt.IS_NULL().AS("exists_now"),
		c.Counted().AND(p.Condition()).AS("readable"),
	).
		FROM(c.T.INNER_JOIN(p.T, p.T.ID.EQ(c.T.PostID))).
		WHERE(c.T.ID.EQ(UUID(id)))
}

func GetForumEntryOwner(id uuid.UUID, now time.Time) SelectStatement {
	e := visibility.ForumEntriesOf("e", visibility.Anonymous)
	return SELECT(
		e.T.ActorKind.AS("actor_kind"), e.T.ActorID.AS("actor_id"), e.T.StoreID.AS("store_id"),
		e.T.DeletedAt.IS_NULL().AS("exists_now"),
		e.Counted().AND(visibility.StoreExposable(now, e.T.StoreID)).AS("readable"),
	).
		FROM(e.T).
		WHERE(e.T.ID.EQ(UUID(id)))
}

func GetPostOwner(id uuid.UUID, now time.Time) SelectStatement {
	p := visibility.ReadablePosts("p", now, visibility.Anonymous)
	return SELECT(
		p.T.StoreID.AS("store_id"),
		p.T.DeletedAt.IS_NULL().AS("exists_now"),
		p.Condition().AS("readable"),
	).
		FROM(p.T).
		WHERE(p.T.ID.EQ(UUID(id)))
}
