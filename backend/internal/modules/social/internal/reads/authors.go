package reads

import (
	"time"

	"uuid"

	. "github.com/go-jet/jet/v2/postgres"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/visibility"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type AuthorRow struct {
	ActorKind string      `db:"actor_kind"`
	ActorID   uuid.UUID   `db:"actor_id"`
	StoreID   ids.StoreID `db:"store_id"`
}

func ReadableCommentAuthor(id uuid.UUID, now time.Time, buyerID ids.BuyerID) SelectStatement {
	v := visibility.Viewer{BuyerID: buyerID, SkipOwnBlocks: true}
	c := visibility.CommentsOf("c", v)
	p := visibility.ReadablePosts("p", now, v)
	return SELECT(c.T.ActorKind.AS("actor_kind"), c.T.ActorID.AS("actor_id"), p.T.StoreID.AS("store_id")).
		FROM(c.T.INNER_JOIN(p.T, p.T.ID.EQ(c.T.PostID))).
		WHERE(c.Where(c.T.ID.EQ(UUID(id)), c.Counted(), p.Where(), c.ParentAdmitted()))
}

func OwnerCommentAuthor(id uuid.UUID, storeID ids.StoreID) SelectStatement {
	c := visibility.CommentsOf("c", visibility.Anonymous)
	p := visibility.OwnerPosts("p", storeID)
	return SELECT(c.T.ActorKind.AS("actor_kind"), c.T.ActorID.AS("actor_id"), p.T.StoreID.AS("store_id")).
		FROM(c.T.INNER_JOIN(p.T, p.T.ID.EQ(c.T.PostID))).
		WHERE(c.Where(c.T.ID.EQ(UUID(id)), c.Counted(), p.Where()))
}

func ReadableForumEntryAuthor(id uuid.UUID, now time.Time, buyerID ids.BuyerID) SelectStatement {
	v := visibility.Viewer{BuyerID: buyerID, SkipOwnBlocks: true}
	e := visibility.ForumEntriesOf("e", v)
	return SELECT(e.T.ActorKind.AS("actor_kind"), e.T.ActorID.AS("actor_id"), e.T.StoreID.AS("store_id")).
		FROM(e.T).
		WHERE(e.Where(e.T.ID.EQ(UUID(id)), e.Counted(), visibility.ReadableForum(now, v, e.T.StoreID), e.ParentAdmitted()))
}

func OwnerForumEntryAuthor(id uuid.UUID, storeID ids.StoreID) SelectStatement {
	e := visibility.ForumEntriesOf("e", visibility.Anonymous)
	return SELECT(e.T.ActorKind.AS("actor_kind"), e.T.ActorID.AS("actor_id"), e.T.StoreID.AS("store_id")).
		FROM(e.T).
		WHERE(e.Where(e.T.ID.EQ(UUID(id)), e.T.StoreID.EQ(visibility.StoreLiteral(storeID)), e.Counted()))
}
