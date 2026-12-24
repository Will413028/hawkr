package reads

import (
	"uuid"

	. "github.com/go-jet/jet/v2/postgres"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/jet/table"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/visibility"
)

type PostDriftRow struct {
	ID         uuid.UUID `db:"id"`
	OldLike    int64     `db:"old_like"`
	OldComment int64     `db:"old_comment"`
	OldShare   int64     `db:"old_share"`
	NewLike    int64     `db:"new_like"`
	NewComment int64     `db:"new_comment"`
	NewShare   int64     `db:"new_share"`
}

type CommentDriftRow struct {
	ID       uuid.UUID `db:"id"`
	OldLike  int64     `db:"old_like"`
	OldReply int64     `db:"old_reply"`
	NewLike  int64     `db:"new_like"`
	NewReply int64     `db:"new_reply"`
}

type EntryDriftRow struct {
	ID       uuid.UUID `db:"id"`
	OldReply int64     `db:"old_reply"`
	NewReply int64     `db:"new_reply"`
}

func within(col ColumnString, after, upper uuid.UUID) BoolExpression {
	return col.GT(UUID(after)).AND(col.LT_EQ(UUID(upper)))
}

func grouped(key ColumnString, from ReadableTable, where BoolExpression, alias string) (SelectTable, ColumnString, ColumnInteger) {
	t := SELECT(key.AS("key"), COUNT(STAR).AS("n")).FROM(from).WHERE(where).GROUP_BY(key).AsTable(alias)
	return t, StringColumn("key").From(t), IntegerColumn("n").From(t)
}

func activeBuyer(buyerID ColumnInteger) BoolExpression {
	ia := table.InactiveAuthors.AS("ia")
	return NOT(EXISTS(SELECT(ia.BuyerID).FROM(ia).WHERE(ia.BuyerID.EQ(buyerID))))
}

func RecountPostStatsBatch(after, upper uuid.UUID) UpdateStatement {
	st, ps := table.PostStats, table.PostStats.AS("ps")
	l, sh := table.PostLikes.AS("l"), table.PostShares.AS("sh")
	c := visibility.CommentsOf("c", visibility.Anonymous)
	lk, lkKey, lkN := grouped(l.PostID, l, within(l.PostID, after, upper).AND(activeBuyer(l.BuyerID)), "lk")
	shs, shKey, shN := grouped(sh.PostID, sh, within(sh.PostID, after, upper).AND(activeBuyer(sh.BuyerID)), "shs")
	cc, ccKey, ccN := grouped(c.T.PostID, c.T, within(c.T.PostID, after, upper).AND(c.Counted()), "cc")
	v := SELECT(
		ps.PostID.AS("id"),
		ps.LikeCount.AS("old_like"), ps.CommentCount.AS("old_comment"), ps.ShareCount.AS("old_share"),
		COALESCE(lkN, Int(0)).AS("new_like"), COALESCE(ccN, Int(0)).AS("new_comment"), COALESCE(shN, Int(0)).AS("new_share"),
	).FROM(ps.
		LEFT_JOIN(lk, lkKey.EQ(ps.PostID)).
		LEFT_JOIN(shs, shKey.EQ(ps.PostID)).
		LEFT_JOIN(cc, ccKey.EQ(ps.PostID))).
		WHERE(within(ps.PostID, after, upper)).AsTable("v")
	vID := StringColumn("id").From(v)
	oldL, oldC, oldS := IntegerColumn("old_like").From(v), IntegerColumn("old_comment").From(v), IntegerColumn("old_share").From(v)
	newL, newC, newS := IntegerColumn("new_like").From(v), IntegerColumn("new_comment").From(v), IntegerColumn("new_share").From(v)
	return st.UPDATE(st.LikeCount, st.CommentCount, st.ShareCount).
		SET(newL, newC, newS).
		FROM(v).
		WHERE(st.PostID.EQ(vID).AND(oldL.NOT_EQ(newL).OR(oldC.NOT_EQ(newC)).OR(oldS.NOT_EQ(newS)))).
		RETURNING(
			st.PostID.AS("id"), oldL.AS("old_like"), oldC.AS("old_comment"), oldS.AS("old_share"),
			st.LikeCount.AS("new_like"), st.CommentCount.AS("new_comment"), st.ShareCount.AS("new_share"),
		)
}

func RecountCommentStatsBatch(after, upper uuid.UUID) UpdateStatement {
	st, cs := table.CommentStats, table.CommentStats.AS("cs")
	l := table.CommentLikes.AS("l")
	c := visibility.CommentsOf("c", visibility.Anonymous)
	lk, lkKey, lkN := grouped(l.CommentID, l, within(l.CommentID, after, upper).AND(l.ActorKind.NOT_EQ(NewEnumValue("BUYER")).OR(activeBuyer(l.ActorID))), "lk")
	rp, rpKey, rpN := grouped(c.T.ParentID, c.T, within(c.T.ParentID, after, upper).AND(c.Counted()), "rp")
	v := SELECT(
		cs.CommentID.AS("id"),
		cs.LikeCount.AS("old_like"), cs.ReplyCount.AS("old_reply"),
		COALESCE(lkN, Int(0)).AS("new_like"), COALESCE(rpN, Int(0)).AS("new_reply"),
	).FROM(cs.
		LEFT_JOIN(lk, lkKey.EQ(cs.CommentID)).
		LEFT_JOIN(rp, rpKey.EQ(cs.CommentID))).
		WHERE(within(cs.CommentID, after, upper)).AsTable("v")
	vID := StringColumn("id").From(v)
	oldL, oldR := IntegerColumn("old_like").From(v), IntegerColumn("old_reply").From(v)
	newL, newR := IntegerColumn("new_like").From(v), IntegerColumn("new_reply").From(v)
	return st.UPDATE(st.LikeCount, st.ReplyCount).
		SET(newL, newR).
		FROM(v).
		WHERE(st.CommentID.EQ(vID).AND(oldL.NOT_EQ(newL).OR(oldR.NOT_EQ(newR)))).
		RETURNING(
			st.CommentID.AS("id"), oldL.AS("old_like"), oldR.AS("old_reply"),
			st.LikeCount.AS("new_like"), st.ReplyCount.AS("new_reply"),
		)
}

func RecountForumEntryStatsBatch(after, upper uuid.UUID) UpdateStatement {
	st, es := table.ForumEntryStats, table.ForumEntryStats.AS("es")
	e := visibility.ForumEntriesOf("e", visibility.Anonymous)
	rp, rpKey, rpN := grouped(e.T.ParentID, e.T, within(e.T.ParentID, after, upper).AND(e.Counted()), "rp")
	v := SELECT(
		es.ForumEntryID.AS("id"), es.ReplyCount.AS("old_reply"), COALESCE(rpN, Int(0)).AS("new_reply"),
	).FROM(es.LEFT_JOIN(rp, rpKey.EQ(es.ForumEntryID))).
		WHERE(within(es.ForumEntryID, after, upper)).AsTable("v")
	vID := StringColumn("id").From(v)
	oldR, newR := IntegerColumn("old_reply").From(v), IntegerColumn("new_reply").From(v)
	return st.UPDATE(st.ReplyCount).
		SET(newR).
		FROM(v).
		WHERE(st.ForumEntryID.EQ(vID).AND(oldR.NOT_EQ(newR))).
		RETURNING(st.ForumEntryID.AS("id"), oldR.AS("old_reply"), st.ReplyCount.AS("new_reply"))
}
