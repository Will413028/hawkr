package social

import (
	"testing"
	"time"

	"uuid"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestOwnerPostViewerCanCommentRequiresReadablePost(t *testing.T) {
	for _, c := range []struct {
		name       string
		unreadable bool
		want       bool
	}{{"店主的貼文公開可讀", false, true}, {"店主的貼文是草稿或已下架", true, false}} {
		t.Run(c.name, func(t *testing.T) {
			p := ownPost(idfixture.Store(5), social.StatusDraft)
			f := &fakeOwner{post: p}
			if c.unreadable {
				f.unreadable = map[uuid.UUID]bool{p.ID: true}
			}
			e := newAppEnvWith(t, &fakeWrites{}, f, &fakeStores{own: &seller.Store{StoreID: idfixture.Store(5)}})
			resp, err := e.client.GetMyPost(t.Context(), signedIn(&pb.GetMyPostRequest{PostId: p.ID.String()}))
			if err != nil {
				t.Fatal(err)
			}
			if got := resp.Msg.GetPost().GetViewerCanComment(); got != c.want {
				t.Errorf("viewer_can_comment = %v，預期 %v", got, c.want)
			}
		})
	}
}

func TestOwnerCommentViewerCanReplyRequiresReadablePost(t *testing.T) {
	at := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	open, closed := uuid.New(), uuid.New()
	mk := func(post uuid.UUID) social.Comment {
		return social.Comment{ID: uuid.New(), PostID: post, State: social.CommentVisible, Actor: social.Actor{Kind: social.ActorBuyer, ID: idfixture.Buyer(9).UUID()}, Body: "請問", CreatedAt: at, UpdatedAt: at, Version: 2}
	}
	f := &fakeOwner{comments: social.CommentPage{StoreID: idfixture.Store(5), Comments: []social.Comment{mk(open), mk(closed), mk(open)}}}
	f.unreadable = map[uuid.UUID]bool{closed: true}
	e := newAppEnvWith(t, &fakeWrites{}, f, &fakeStores{own: &seller.Store{StoreID: idfixture.Store(5)}})
	resp, err := e.client.ListStoreComments(t.Context(), signedIn(&pb.ListStoreCommentsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	got := resp.Msg.GetComments()
	if !got[0].GetViewerCanReply() || got[1].GetViewerCanReply() || !got[2].GetViewerCanReply() {
		t.Errorf("viewer_can_reply = %v %v %v，預期 true false true", got[0].GetViewerCanReply(), got[1].GetViewerCanReply(), got[2].GetViewerCanReply())
	}
	if got[0].GetViewerCanDelete() != true || got[1].GetViewerCanDelete() != true {
		t.Error("刪除不受貼文是否公開影響")
	}
}

func TestForumViewerHintsFollowForumReadability(t *testing.T) {
	now := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	e := social.ForumEntry{ID: uuid.New(), StoreID: idfixture.Store(5), State: social.CommentVisible, Actor: social.Actor{Kind: social.ActorBuyer, ID: idfixture.Buyer(8).UUID()}, Body: "x", CreatedAt: now, UpdatedAt: now}
	for _, c := range []struct {
		name   string
		store  *seller.Store
		closed bool
		want   bool
	}{
		{"買家，討論區可用", nil, false, true},
		{"買家，店家不可曝光", nil, true, false},
		{"店主，討論區可用", &seller.Store{StoreID: idfixture.Store(5)}, false, true},
		{"店主，店家不可曝光", &seller.Store{StoreID: idfixture.Store(5)}, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := &fakeReads{forum: social.ForumPage{Entries: []social.ForumEntry{e}}}
			r.forumClosed = c.closed
			h := newPublic(t, r, fakeBuyers{id: idfixture.Buyer(7).UUID()}, &fakeStores{own: c.store})
			resp, err := h.ListForumEntries(accessCtx("ListForumEntries", asBuyer(t.Context())), connect.NewRequest(&pb.ListForumEntriesRequest{StoreId: idfixture.Store(5).String()}))
			if err != nil {
				t.Fatal(err)
			}
			if resp.Msg.GetViewerCanComment() != c.want || resp.Msg.GetEntries()[0].GetViewerCanReply() != c.want {
				t.Errorf("viewer_can_comment=%v viewer_can_reply=%v，預期都是 %v", resp.Msg.GetViewerCanComment(), resp.Msg.GetEntries()[0].GetViewerCanReply(), c.want)
			}
		})
	}
	t.Run("被店家封鎖的買家", func(t *testing.T) {
		r := &fakeReads{}
		r.forumClosed = true
		h := newPublic(t, r, fakeBuyers{id: idfixture.Buyer(7).UUID()}, &fakeStores{blocking: map[ids.StoreID]bool{idfixture.Store(5): true}})
		resp, err := h.ListForumEntries(accessCtx("ListForumEntries", asBuyer(t.Context())), connect.NewRequest(&pb.ListForumEntriesRequest{StoreId: idfixture.Store(5).String()}))
		if err != nil || resp.Msg.GetViewerCanComment() {
			t.Errorf("err=%v can=%v", err, resp.Msg.GetViewerCanComment())
		}
	})
}
