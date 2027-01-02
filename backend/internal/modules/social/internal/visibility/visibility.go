package visibility

import (
	"time"

	. "github.com/go-jet/jet/v2/postgres"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/jet/table"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/pubsql"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Viewer struct {
	BuyerID ids.BuyerID

	SkipOwnBlocks bool
}

var Anonymous = Viewer{}

func StoreExposable(at time.Time, storeID StringExpression) BoolExpression {
	return pubsql.SellerExposableStoresHasStoreID(TimestampzT(at), storeID)
}

func (v Viewer) anonymous() bool { return v.BuyerID.IsZero() }

func and(parts ...BoolExpression) BoolExpression {
	var out BoolExpression
	for _, p := range parts {
		switch {
		case p == nil:
		case out == nil:
			out = p
		default:
			out = out.AND(p)
		}
	}
	if out == nil {
		return Bool(true)
	}
	return out
}

func buyerLiteral(id ids.BuyerID) StringExpression { return UUID(id) }

func StoreLiteral(id ids.StoreID) StringExpression { return UUID(id) }

func storeBlocked(blocker StringExpression, store StringExpression) BoolExpression {
	return pubsql.BuyerBlockedStoresHasBlockerBuyerID(blocker, StringColumn("store_id").EQ(store))
}

func buyerBlocked(blocker StringExpression, blocked StringExpression) BoolExpression {
	return pubsql.BuyerBlockedBuyersHasBlockerBuyerID(blocker, StringColumn("blocked_buyer_id").EQ(blocked))
}

func storeNotBlocked(v Viewer, storeID StringExpression) BoolExpression {
	if v.anonymous() || v.SkipOwnBlocks {
		return nil
	}
	return NOT(storeBlocked(buyerLiteral(v.BuyerID), storeID))
}

func authorAdmitted(v Viewer, kind ColumnString, id ColumnString) BoolExpression {
	if v.anonymous() {
		return nil
	}
	viewer := buyerLiteral(v.BuyerID)
	if v.SkipOwnBlocks {
		return kind.NOT_EQ(NewEnumValue("BUYER")).OR(NOT(buyerBlocked(id, viewer)))
	}
	return kind.NOT_EQ(NewEnumValue("BUYER")).OR(NOT(buyerBlocked(viewer, id)).AND(NOT(buyerBlocked(id, viewer))))
}

type Posts struct {
	T    *table.PostsTable
	cond BoolExpression
}

func PostPublished(p *table.PostsTable) BoolExpression {
	return p.Status.EQ(NewEnumValue("PUBLISHED")).AND(p.DeletedAt.IS_NULL())
}

func postNotTakenDown(p *table.PostsTable) BoolExpression {
	t := table.ContentTakedowns.AS("td")
	return NOT(EXISTS(SELECT(t.PostID).FROM(t).WHERE(t.PostID.EQ(p.ID))))
}

func postNotHeld(p *table.PostsTable) BoolExpression {
	h := table.MatchHolds.AS("mh")
	return NOT(EXISTS(SELECT(h.PostID).FROM(h).WHERE(h.PostID.EQ(p.ID))))
}

func ReadablePosts(alias string, at time.Time, v Viewer) Posts {
	p := table.Posts.AS(alias)
	return Posts{T: p, cond: and(PostPublished(p), postNotTakenDown(p), postNotHeld(p), StoreExposable(at, p.StoreID), storeNotBlocked(v, p.StoreID))}
}

func OwnerPosts(alias string, storeID ids.StoreID) Posts {
	p := table.Posts.AS(alias)
	return Posts{T: p, cond: p.StoreID.EQ(StoreLiteral(storeID)).AND(p.DeletedAt.IS_NULL())}
}

func (s Posts) Where(extra ...BoolExpression) BoolExpression {
	return and(append([]BoolExpression{s.cond}, extra...)...)
}

func (s Posts) Condition() BoolExpression { return s.cond }

func ReadableForum(at time.Time, v Viewer, storeID StringExpression) BoolExpression {
	return and(StoreExposable(at, storeID), storeNotBlocked(v, storeID))
}

func takenDown(target func(*table.ContentTakedownsTable) ColumnString, id StringExpression) BoolExpression {
	t := table.ContentTakedowns.AS("td")
	return EXISTS(SELECT(t.MeasureID).FROM(t).WHERE(target(t).EQ(id)))
}

func authorInactive(kind ColumnString, id ColumnString) BoolExpression {
	ia := table.InactiveAuthors.AS("ia")
	return EXISTS(SELECT(ia.BuyerID).FROM(ia).WHERE(ia.BuyerID.EQ(id).AND(kind.EQ(NewEnumValue("BUYER")))))
}

type Comments struct {
	T    *table.CommentsTable
	v    Viewer
	cond BoolExpression
}

func CommentsOf(alias string, v Viewer) Comments {
	t := table.Comments.AS(alias)
	return Comments{T: t, v: v, cond: authorAdmitted(v, t.ActorKind, t.ActorID)}
}

func (c Comments) Where(extra ...BoolExpression) BoolExpression {
	return and(append([]BoolExpression{c.cond}, extra...)...)
}

func (c Comments) Admits(id StringExpression) BoolExpression {
	if c.cond == nil {
		return nil
	}
	a := CommentsOf("pc", c.v)
	return EXISTS(SELECT(a.T.ID).FROM(a.T).WHERE(a.Where(a.T.ID.EQ(id))))
}

func (c Comments) ParentAdmitted() BoolExpression {
	adm := c.Admits(c.T.ParentID)
	if adm == nil {
		return nil
	}
	return c.T.ParentID.IS_NULL().OR(adm)
}

func CommentHiddenBy(id StringExpression) BoolExpression {
	return takenDown(func(t *table.ContentTakedownsTable) ColumnString { return t.CommentID }, id)
}

func ForumEntryHiddenBy(id StringExpression) BoolExpression {
	return takenDown(func(t *table.ContentTakedownsTable) ColumnString { return t.ForumEntryID }, id)
}

func (c Comments) Counted() BoolExpression { return c.T.Counted }

func (c Comments) Gone() BoolExpression {
	return c.T.DeletedAt.IS_NOT_NULL().OR(authorInactive(c.T.ActorKind, c.T.ActorID))
}

type ForumEntries struct {
	T    *table.ForumEntriesTable
	v    Viewer
	cond BoolExpression
}

func ForumEntriesOf(alias string, v Viewer) ForumEntries {
	t := table.ForumEntries.AS(alias)
	return ForumEntries{T: t, v: v, cond: authorAdmitted(v, t.ActorKind, t.ActorID)}
}

func (e ForumEntries) Where(extra ...BoolExpression) BoolExpression {
	return and(append([]BoolExpression{e.cond}, extra...)...)
}

func (e ForumEntries) Admits(id StringExpression) BoolExpression {
	if e.cond == nil {
		return nil
	}
	a := ForumEntriesOf("pe", e.v)
	return EXISTS(SELECT(a.T.ID).FROM(a.T).WHERE(a.Where(a.T.ID.EQ(id))))
}

func (e ForumEntries) ParentAdmitted() BoolExpression {
	adm := e.Admits(e.T.ParentID)
	if adm == nil {
		return nil
	}
	return e.T.ParentID.IS_NULL().OR(adm)
}

func (e ForumEntries) Counted() BoolExpression { return e.T.Counted }

func (e ForumEntries) Gone() BoolExpression {
	return e.T.DeletedAt.IS_NOT_NULL().OR(authorInactive(e.T.ActorKind, e.T.ActorID))
}
