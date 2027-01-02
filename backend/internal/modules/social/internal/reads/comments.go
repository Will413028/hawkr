package reads

import (
	"time"
	"uuid"

	. "github.com/go-jet/jet/v2/postgres"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/jet/table"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/visibility"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const (
	stateVisible = "VISIBLE"
	stateDeleted = "DELETED"
	stateHidden  = "HIDDEN"
)

type CommentRow struct {
	ID         uuid.UUID
	PostID     uuid.UUID
	ParentID   *uuid.UUID
	ReplyToID  *uuid.UUID
	State      string
	ActorKind  string
	ActorID    uuid.UUID
	Body       string
	CreatedAt  time.Time
	UpdatedAt  time.Time
	Version    int64
	LikeCount  int64
	ReplyCount int64
}

type CommentPage struct {
	AfterCreated time.Time
	AfterID      uuid.UUID
	Limit        int64
}

func afterComment(created ColumnTimestampz, id ColumnString, pg CommentPage) BoolExpression {
	return ROW(created, id).GT(ROW(TimestampzT(pg.AfterCreated), UUID(pg.AfterID)))
}

func stateOf(visible, gone BoolExpression) Expression {
	return CASE().
		WHEN(visible).THEN(NewEnumValue(stateVisible)).
		WHEN(gone).THEN(NewEnumValue(stateDeleted)).
		ELSE(NewEnumValue(stateHidden))
}

type StateRow struct {
	State string `db:"state"`
}

func CommentState(id uuid.UUID) SelectStatement {
	c := visibility.CommentsOf("c", visibility.Anonymous)
	return SELECT(stateOf(c.Counted(), c.Gone()).AS("state")).FROM(c.T).WHERE(c.T.ID.EQ(UUID(id)))
}

func masked(visible BoolExpression, col Expression, empty Expression) Expression {
	return COALESCE(CASE().WHEN(visible).THEN(col), empty)
}

func topLevelList(v visibility.Viewer, pg CommentPage, scope func(c visibility.Comments) []BoolExpression, shown func(c, r visibility.Comments, visible BoolExpression) BoolExpression) SelectStatement {
	c := visibility.CommentsOf("c", v)
	r := visibility.CommentsOf("r", v)
	s := table.CommentStats.AS("s")
	vis := LATERAL(SELECT(c.Counted().AS("visible"))).AS("v")
	visible := BoolColumn("visible").From(vis)
	state := stateOf(visible, c.Gone())
	conds := scope(c)
	conds = append(conds, shown(c, r, visible), afterComment(c.T.CreatedAt, c.T.ID, pg))
	return SELECT(
		c.T.ID.AS("id"), c.T.PostID.AS("post_id"), c.T.ParentID.AS("parent_id"), c.T.ReplyToID.AS("reply_to_id"),
		state.AS("state"),
		masked(visible, c.T.ActorKind, String("")).AS("actor_kind"),
		masked(visible, c.T.ActorID, UUID(uuid.Nil())).AS("actor_id"),
		masked(visible, c.T.Body, String("")).AS("body"),
		c.T.CreatedAt.AS("created_at"), c.T.UpdatedAt.AS("updated_at"), c.T.Version.AS("version"), s.LikeCount.AS("like_count"), s.ReplyCount.AS("reply_count"),
	).
		FROM(c.T.INNER_JOIN(s, s.CommentID.EQ(c.T.ID)).CROSS_JOIN(vis)).
		WHERE(c.Where(conds...)).
		ORDER_BY(c.T.CreatedAt.ASC(), c.T.ID.ASC()).
		LIMIT(pg.Limit)
}

func withVisibleReply(c, r visibility.Comments, visible BoolExpression) BoolExpression {
	hasVisibleReply := EXISTS(SELECT(r.T.ID).FROM(r.T).WHERE(r.Where(r.T.ParentID.EQ(c.T.ID), r.Counted())))
	return visible.OR(hasVisibleReply)
}

func topLevelComments(postID uuid.UUID, v visibility.Viewer, pg CommentPage, container BoolExpression) SelectStatement {
	return topLevelList(v, pg, func(c visibility.Comments) []BoolExpression {
		return []BoolExpression{c.T.PostID.EQ(UUID(postID)), c.T.ParentID.IS_NULL(), container}
	}, withVisibleReply)
}

func storeScope(storeID ids.StoreID, postID *uuid.UUID) func(c visibility.Comments) []BoolExpression {
	return func(c visibility.Comments) []BoolExpression {
		p := visibility.OwnerPosts("cp", storeID)
		match := []BoolExpression{p.T.ID.EQ(c.T.PostID)}
		if postID != nil {
			match = append(match, p.T.ID.EQ(UUID(*postID)))
		}
		return []BoolExpression{c.T.ParentID.IS_NULL(), EXISTS(SELECT(p.T.ID).FROM(p.T).WHERE(p.Where(match...)))}
	}
}

func ListStoreTopLevelComments(storeID ids.StoreID, postID *uuid.UUID, pg CommentPage) SelectStatement {
	return topLevelList(visibility.Anonymous, pg, storeScope(storeID, postID), withVisibleReply)
}

func ListStoreUnrepliedComments(storeID ids.StoreID, postID *uuid.UUID, pg CommentPage) SelectStatement {
	shown := func(c, _ visibility.Comments, visible BoolExpression) BoolExpression {
		authoredByStore := c.T.ActorKind.EQ(NewEnumValue("STORE")).AND(c.T.ActorID.EQ(visibility.StoreLiteral(storeID)))
		sr := visibility.CommentsOf("sr", visibility.Anonymous)
		storeReplied := EXISTS(SELECT(sr.T.ID).FROM(sr.T).WHERE(sr.Where(
			sr.T.ParentID.EQ(c.T.ID), sr.Counted(), sr.T.ActorKind.EQ(NewEnumValue("STORE")), sr.T.ActorID.EQ(visibility.StoreLiteral(storeID)),
		)))
		return visible.AND(NOT(authoredByStore)).AND(NOT(storeReplied))
	}
	return topLevelList(visibility.Anonymous, pg, storeScope(storeID, postID), shown)
}

func postContainer(src visibility.Posts, postID uuid.UUID) BoolExpression {
	return EXISTS(SELECT(src.T.ID).FROM(src.T).WHERE(src.Where(src.T.ID.EQ(UUID(postID)))))
}

func ListTopLevelComments(postID uuid.UUID, now time.Time, v visibility.Viewer, pg CommentPage) SelectStatement {
	return topLevelComments(postID, v, pg, postContainer(visibility.ReadablePosts("cp", now, v), postID))
}

func ListOwnerTopLevelComments(postID uuid.UUID, storeID ids.StoreID, pg CommentPage) SelectStatement {
	return topLevelComments(postID, visibility.Anonymous, pg, postContainer(visibility.OwnerPosts("cp", storeID), postID))
}

func replies(parentID uuid.UUID, v visibility.Viewer, pg CommentPage, post visibility.Posts) SelectStatement {
	c := visibility.CommentsOf("c", v)
	s := table.CommentStats.AS("s")
	return SELECT(
		c.T.ID.AS("id"), c.T.PostID.AS("post_id"), c.T.ParentID.AS("parent_id"), c.T.ReplyToID.AS("reply_to_id"),
		NewEnumValue(stateVisible).AS("state"),
		c.T.ActorKind.AS("actor_kind"), c.T.ActorID.AS("actor_id"), c.T.Body.AS("body"),
		c.T.CreatedAt.AS("created_at"), c.T.UpdatedAt.AS("updated_at"), c.T.Version.AS("version"), s.LikeCount.AS("like_count"), s.ReplyCount.AS("reply_count"),
	).
		FROM(c.T.INNER_JOIN(post.T, post.T.ID.EQ(c.T.PostID)).INNER_JOIN(s, s.CommentID.EQ(c.T.ID))).
		WHERE(c.Where(
			c.T.ParentID.EQ(UUID(parentID)),
			c.Counted(),
			post.Where(),
			c.Admits(UUID(parentID)),
			afterComment(c.T.CreatedAt, c.T.ID, pg),
		)).
		ORDER_BY(c.T.CreatedAt.ASC(), c.T.ID.ASC()).
		LIMIT(pg.Limit)
}

func ListReplies(parentID uuid.UUID, now time.Time, v visibility.Viewer, pg CommentPage) SelectStatement {
	return replies(parentID, v, pg, visibility.ReadablePosts("p", now, v))
}

func ListOwnerReplies(parentID uuid.UUID, storeID ids.StoreID, pg CommentPage) SelectStatement {
	return replies(parentID, visibility.Anonymous, pg, visibility.OwnerPosts("p", storeID))
}

type StoreIDRow struct {
	StoreID ids.StoreID `db:"store_id"`
}

func ReadableCommentPost(id uuid.UUID, now time.Time, v visibility.Viewer) SelectStatement {
	c := visibility.CommentsOf("c", v)
	p := visibility.ReadablePosts("p", now, v)
	return SELECT(p.T.StoreID.AS("store_id")).
		FROM(c.T.INNER_JOIN(p.T, p.T.ID.EQ(c.T.PostID))).
		WHERE(c.Where(c.T.ID.EQ(UUID(id)), c.Counted(), p.Where(), c.ParentAdmitted()))
}

func ReplyTargetIsReadable(id, postID, threadID uuid.UUID, v visibility.Viewer) SelectStatement {
	c := visibility.CommentsOf("c", v)
	return SELECT(EXISTS(SELECT(c.T.ID).FROM(c.T).WHERE(
		c.Where(c.T.ID.EQ(UUID(id)), c.T.PostID.EQ(UUID(postID)), c.T.ThreadID.EQ(UUID(threadID)), c.Counted(), c.Admits(UUID(threadID))),
	)).AS("value"))
}

func CommentThreadIsListed(postID, id uuid.UUID, v visibility.Viewer) SelectStatement {
	c := visibility.CommentsOf("c", v)
	r := visibility.CommentsOf("r", v)
	return SELECT(EXISTS(SELECT(c.T.ID).FROM(c.T).WHERE(
		c.Where(c.T.ID.EQ(UUID(id)), c.T.PostID.EQ(UUID(postID)), c.T.ParentID.IS_NULL(), withVisibleReply(c, r, c.Counted())),
	)).AS("value"))
}

func CommentIsHidden(id uuid.UUID) SelectStatement {
	return SELECT(visibility.CommentHiddenBy(UUID(id)).AS("value"))
}
