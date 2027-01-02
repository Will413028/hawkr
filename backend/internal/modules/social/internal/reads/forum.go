package reads

import (
	"time"
	"uuid"

	. "github.com/go-jet/jet/v2/postgres"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/jet/table"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/visibility"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type EntryRow struct {
	ID         uuid.UUID
	StoreID    ids.StoreID
	ParentID   *uuid.UUID
	ReplyToID  *uuid.UUID
	State      string
	ActorKind  string
	ActorID    uuid.UUID
	Body       string
	CreatedAt  time.Time
	UpdatedAt  time.Time
	Version    int64
	ReplyCount int64
}

func ListTopLevelForumEntries(storeID ids.StoreID, now time.Time, v visibility.Viewer, pg CommentPage) SelectStatement {
	c := visibility.ForumEntriesOf("c", v)
	return topLevelForumEntries(visibility.StoreLiteral(storeID), now, v, afterComment(c.T.CreatedAt, c.T.ID, pg)).
		ORDER_BY(c.T.CreatedAt.ASC(), c.T.ID.ASC()).
		LIMIT(pg.Limit)
}

func GetForumThreadTop(storeID ids.StoreID, threadID uuid.UUID, now time.Time, v visibility.Viewer) SelectStatement {
	c := visibility.ForumEntriesOf("c", v)
	return topLevelForumEntries(visibility.StoreLiteral(storeID), now, v, c.T.ID.EQ(UUID(threadID)))
}

func ForumThreadsReadable(threadIDs []uuid.UUID, now time.Time) SelectStatement {
	v := visibility.Anonymous
	c := visibility.ForumEntriesOf("c", v)
	ids := make([]Expression, len(threadIDs))
	for i, id := range threadIDs {
		ids[i] = UUID(id)
	}
	return topLevelForumEntries(c.T.StoreID, now, v, c.T.ID.IN(ids...))
}

func topLevelForumEntries(storeID StringExpression, now time.Time, v visibility.Viewer, extra BoolExpression) SelectStatement {
	c := visibility.ForumEntriesOf("c", v)
	r := visibility.ForumEntriesOf("r", v)
	s := table.ForumEntryStats.AS("s")
	vis := LATERAL(SELECT(c.Counted().AS("visible"))).AS("v")
	visible := BoolColumn("visible").From(vis)
	state := stateOf(visible, c.Gone())
	hasVisibleReply := EXISTS(SELECT(r.T.ID).FROM(r.T).WHERE(r.Where(r.T.ParentID.EQ(c.T.ID), r.Counted())))
	return SELECT(
		c.T.ID.AS("id"), c.T.StoreID.AS("store_id"), c.T.ParentID.AS("parent_id"), c.T.ReplyToID.AS("reply_to_id"),
		state.AS("state"),
		masked(visible, c.T.ActorKind, String("")).AS("actor_kind"),
		masked(visible, c.T.ActorID, UUID(uuid.Nil())).AS("actor_id"),
		masked(visible, c.T.Body, String("")).AS("body"),
		c.T.CreatedAt.AS("created_at"), c.T.UpdatedAt.AS("updated_at"), c.T.Version.AS("version"), s.ReplyCount.AS("reply_count"),
	).
		FROM(c.T.INNER_JOIN(s, s.ForumEntryID.EQ(c.T.ID)).CROSS_JOIN(vis)).
		WHERE(c.Where(
			c.T.StoreID.EQ(storeID),
			c.T.ParentID.IS_NULL(),
			visibility.ReadableForum(now, v, storeID),
			visible.OR(hasVisibleReply),
			extra,
		))
}

func ListForumReplies(parentID uuid.UUID, now time.Time, v visibility.Viewer, pg CommentPage) SelectStatement {
	c := visibility.ForumEntriesOf("c", v)
	s := table.ForumEntryStats.AS("s")
	return SELECT(
		c.T.ID.AS("id"), c.T.StoreID.AS("store_id"), c.T.ParentID.AS("parent_id"), c.T.ReplyToID.AS("reply_to_id"),
		NewEnumValue(stateVisible).AS("state"),
		c.T.ActorKind.AS("actor_kind"), c.T.ActorID.AS("actor_id"), c.T.Body.AS("body"),
		c.T.CreatedAt.AS("created_at"), c.T.UpdatedAt.AS("updated_at"), c.T.Version.AS("version"), s.ReplyCount.AS("reply_count"),
	).
		FROM(c.T.INNER_JOIN(s, s.ForumEntryID.EQ(c.T.ID))).
		WHERE(c.Where(
			c.T.ParentID.EQ(UUID(parentID)),
			c.Counted(),
			visibility.ReadableForum(now, v, c.T.StoreID),
			c.Admits(UUID(parentID)),
			afterComment(c.T.CreatedAt, c.T.ID, pg),
		)).
		ORDER_BY(c.T.CreatedAt.ASC(), c.T.ID.ASC()).
		LIMIT(pg.Limit)
}

func ReadableForumEntry(id uuid.UUID, now time.Time, v visibility.Viewer) SelectStatement {
	e := visibility.ForumEntriesOf("e", v)
	return SELECT(e.T.StoreID.AS("store_id")).
		FROM(e.T).
		WHERE(e.Where(e.T.ID.EQ(UUID(id)), e.Counted(), visibility.ReadableForum(now, v, e.T.StoreID), e.ParentAdmitted()))
}

func ForumReplyTargetIsReadable(id uuid.UUID, storeID ids.StoreID, threadID uuid.UUID, v visibility.Viewer) SelectStatement {
	e := visibility.ForumEntriesOf("e", v)
	return SELECT(EXISTS(SELECT(e.T.ID).FROM(e.T).WHERE(
		e.Where(e.T.ID.EQ(UUID(id)), e.T.StoreID.EQ(visibility.StoreLiteral(storeID)), e.T.ThreadID.EQ(UUID(threadID)), e.Counted(), e.Admits(UUID(threadID))),
	)).AS("value"))
}

func ForumEntryIsHidden(id uuid.UUID) SelectStatement {
	return SELECT(visibility.ForumEntryHiddenBy(UUID(id)).AS("value"))
}

func ForumIsReadable(storeID ids.StoreID, now time.Time, v visibility.Viewer) SelectStatement {
	return SELECT(visibility.ReadableForum(now, v, visibility.StoreLiteral(storeID)).AS("value"))
}

func ForumEntryState(id uuid.UUID) SelectStatement {
	e := visibility.ForumEntriesOf("e", visibility.Anonymous)
	return SELECT(stateOf(e.Counted(), e.Gone()).AS("state")).FROM(e.T).WHERE(e.T.ID.EQ(UUID(id)))
}
