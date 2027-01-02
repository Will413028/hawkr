//go:build integration

package refusal_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1/socialv1connect"
	httpsocial "github.com/Will413028/hawkr/backend/internal/httpapi/social"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const socialApp = "social.v1.SocialAppService"

type socialProducts struct{ catalog *catalog.Module }

func (p socialProducts) Cards(ctx context.Context, idList []ids.ProductID, includeInactive bool) (map[ids.ProductID]httpsocial.ProductInfo, error) {
	items, err := p.catalog.ProductCards(ctx, time.Now(), idList, includeInactive)
	if err != nil {
		return nil, err
	}
	out := make(map[ids.ProductID]httpsocial.ProductInfo, len(items))
	for id, item := range items {
		out[id] = httpsocial.ProductInfo{
			ID: item.ID, StoreID: item.StoreID, Name: item.Title, ImageKey: item.CoverKey,
			MinPrice: item.MinPrice, MaxPrice: item.MaxPrice, Currency: item.Currency,
			Available: item.Visible && item.Status == catalog.StatusActive && item.TotalStock > 0,
		}
	}
	return out, nil
}

func socialCases() map[string]caseSetup {
	return map[string]caseSetup{
		key(socialApp, "CancelPostSchedule", "post_id"):         cancelScheduleCase,
		key(socialApp, "CreatePost", "image_staged_token"):      createPostImageCase,
		key(socialApp, "CreatePost", "product_id"):              createPostProductCase,
		key(socialApp, "DeleteComment", "comment_id"):           deleteCommentCase,
		key(socialApp, "DeleteForumEntry", "entry_id"):          deleteForumEntryCase,
		key(socialApp, "DeletePost", "post_id"):                 deletePostCase,
		key(socialApp, "GetMyPost", "post_id"):                  getMyPostCase,
		key(socialApp, "ListStoreComments", "post_id"):          listStoreCommentsCase,
		key(socialApp, "PublishPost", "post_id"):                publishPostCase,
		key(socialApp, "SchedulePost", "post_id"):               schedulePostCase,
		key(socialApp, "UnpublishPost", "post_id"):              unpublishPostCase,
		key(socialApp, "UpdateComment", "comment.id"):           updateCommentCase,
		key(socialApp, "UpdateForumEntry", "entry.id"):          updateForumEntryCase,
		key(socialApp, "UpdatePost", "post.id"):                 updatePostCase,
		key(socialApp, "UpdatePost", "post.image_staged_token"): updatePostImageCase,
		key(socialApp, "UpdatePost", "post.product_id"):         updatePostProductCase,
	}
}

func (w *world) social() socialv1connect.SocialAppServiceClient {
	return socialv1connect.NewSocialAppServiceClient(w.http, w.base)
}

func wantCode(t *testing.T, err error, code connect.Code) {
	t.Helper()
	if err == nil || connect.CodeOf(err) != code {
		t.Errorf("公開狀態要回 %v，得到 %v", code, err)
	}
}

type post struct{ id, etag, body string }

func (w *world) imageToken(t *testing.T, a actor) string {
	t.Helper()
	return w.uploads.Public(t, media.Uploader{AccountID: a.account}, "post-"+nonce()).Token
}

func (w *world) createPost(who actor, req *pb.CreatePostRequest) (*connect.Response[pb.CreatePostResponse], error) {
	req.RequestId = newUUID()
	return w.social().CreatePost(context.Background(), as(who, req))
}

func (w *world) newPost(t *testing.T, seller actor, shape func(*pb.CreatePostRequest)) post {
	t.Helper()
	req := &pb.CreatePostRequest{Body: "貼文" + nonce(), ImageStagedToken: w.imageToken(t, seller)}
	if shape != nil {
		shape(req)
	}
	body := req.Body
	res, err := w.createPost(seller, req)
	created := ok(t, res, err).GetPost()
	return post{id: created.GetId(), etag: created.GetEtag(), body: body}
}

func (w *world) draft(t *testing.T, seller actor) post {
	t.Helper()
	return w.newPost(t, seller, nil)
}

func (w *world) livePost(t *testing.T, seller actor) post {
	t.Helper()
	return w.newPost(t, seller, func(r *pb.CreatePostRequest) {
		r.Release = &pb.CreatePostRequest_PublishNow{PublishNow: &pb.PublishNow{}}
	})
}

func (w *world) scheduledDraft(t *testing.T, seller actor) post {
	t.Helper()
	return w.newPost(t, seller, func(r *pb.CreatePostRequest) {
		r.Release = &pb.CreatePostRequest_PublishTime{PublishTime: timestamppb.New(time.Now().Add(time.Hour))}
	})
}

func (w *world) unpublish(who actor, id, etag string) (*connect.Response[pb.UnpublishPostResponse], error) {
	return w.social().UnpublishPost(context.Background(), as(who, &pb.UnpublishPostRequest{PostId: id, Etag: etag, RequestId: newUUID()}))
}

func (w *world) publish(who actor, id, etag string) (*connect.Response[pb.PublishPostResponse], error) {
	return w.social().PublishPost(context.Background(), as(who, &pb.PublishPostRequest{PostId: id, Etag: etag, RequestId: newUUID()}))
}

func (w *world) unpublishedPost(t *testing.T, seller actor) post {
	t.Helper()
	p := w.livePost(t, seller)
	res, err := w.unpublish(seller, p.id, p.etag)
	p.etag = ok(t, res, err).GetPost().GetEtag()
	return p
}

func (w *world) postsOf(storeID ids.StoreID) func(t *testing.T) string {
	mine := "(SELECT id FROM social.posts WHERE store_id = $1)"
	return w.snapshot(
		from("social.posts WHERE store_id = $1", storeID),
		from("social.post_schedules WHERE store_id = $1", storeID),
		from("social.comments WHERE post_id IN "+mine, storeID),
		from("social.forum_entries WHERE store_id = $1", storeID),
	)
}

type postCall func(who actor, id, etag string) (proto.Message, error)

func (w *world) postProbe(a, b actor, target post, call postCall) probe {
	return probe{
		target: target.id, absent: newUUID(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return call(b, sent, target.etag) },
		owner: func(t *testing.T) {
			_, err := call(a, target.id, target.etag)
			succeeds(t, err)
		},
		snapshot: w.postsOf(a.store),
		secrets:  []string{target.body},
	}
}

func (w *world) postStateCase(t *testing.T, hidden, public func(t *testing.T, seller actor) post, call postCall) probe {
	t.Helper()
	a, b := w.merchant(t), w.merchant(t)
	shown := public(t, a)
	p := w.postProbe(a, b, hidden(t, a), call)
	p.public = func(*testing.T) (proto.Message, error) { return call(b, shown.id, shown.etag) }
	return p
}

func cancelScheduleCase(t *testing.T, w *world) probe {
	return w.postStateCase(t, w.scheduledDraft, w.livePost, func(who actor, id, etag string) (proto.Message, error) {
		return reply(w.social().CancelPostSchedule(context.Background(), as(who, &pb.CancelPostScheduleRequest{PostId: id, Etag: etag, RequestId: newUUID()})))
	})
}

func deletePostCase(t *testing.T, w *world) probe {
	return w.postStateCase(t, w.draft, w.livePost, func(who actor, id, etag string) (proto.Message, error) {
		return reply(w.social().DeletePost(context.Background(), as(who, &pb.DeletePostRequest{PostId: id, Etag: etag, RequestId: newUUID()})))
	})
}

func publishPostCase(t *testing.T, w *world) probe {
	return w.postStateCase(t, w.draft, w.livePost, func(who actor, id, etag string) (proto.Message, error) {
		return reply(w.publish(who, id, etag))
	})
}

func schedulePostCase(t *testing.T, w *world) probe {
	at := timestamppb.New(time.Now().Add(time.Hour))
	return w.postStateCase(t, w.draft, w.livePost, func(who actor, id, etag string) (proto.Message, error) {
		return reply(w.social().SchedulePost(context.Background(), as(who, &pb.SchedulePostRequest{PostId: id, Etag: etag, PublishTime: at, RequestId: newUUID()})))
	})
}

func unpublishPostCase(t *testing.T, w *world) probe {
	return w.postStateCase(t, w.unpublishedPost, w.livePost, func(who actor, id, etag string) (proto.Message, error) {
		return reply(w.unpublish(who, id, etag))
	})
}

func (w *world) updatePost(who actor, msg *pb.Post, path string) (*connect.Response[pb.UpdatePostResponse], error) {
	return w.social().UpdatePost(context.Background(), as(who, &pb.UpdatePostRequest{Post: msg, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{path}}, RequestId: newUUID()}))
}

func updatePostCase(t *testing.T, w *world) probe {
	return w.postStateCase(t, w.draft, w.livePost, func(who actor, id, etag string) (proto.Message, error) {
		return reply(w.updatePost(who, &pb.Post{Id: id, Etag: etag, Body: "改過的內容"}, "body"))
	})
}

func getMyPostCase(t *testing.T, w *world) probe {
	a, b := w.merchant(t), w.merchant(t)
	return w.postProbe(a, b, w.livePost(t, a), func(who actor, id, _ string) (proto.Message, error) {
		return reply(w.social().GetMyPost(context.Background(), as(who, &pb.GetMyPostRequest{PostId: id})))
	})
}

type comment struct{ id, etag, body string }

func (w *world) comment(t *testing.T, author actor, postID string) comment {
	t.Helper()
	body := "留言" + nonce()
	res, err := w.social().CreateComment(context.Background(), as(author, &pb.CreateCommentRequest{PostId: postID, Body: body, RequestId: newUUID()}))
	created := ok(t, res, err).GetComment()
	return comment{id: created.GetId(), etag: created.GetEtag(), body: body}
}

func listStoreCommentsCase(t *testing.T, w *world) probe {
	a, b, author := w.merchant(t), w.merchant(t), w.customer(t)
	p := w.livePost(t, a)
	c := w.comment(t, author, p.id)
	list := func(who actor, id string) (*connect.Response[pb.ListStoreCommentsResponse], error) {
		return w.social().ListStoreComments(context.Background(), as(who, &pb.ListStoreCommentsRequest{PostId: &id}))
	}
	return probe{
		target: p.id, absent: newUUID(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return reply(list(b, sent)) },
		owner: func(t *testing.T) {
			res, err := list(a, p.id)
			ok(t, res, err)
		},
		snapshot: w.postsOf(a.store),
		secrets:  []string{c.body, p.body},
	}
}

func createPostImageCase(t *testing.T, w *world) probe {
	a, b := w.merchant(t), w.merchant(t)
	token := w.imageToken(t, a)
	create := func(who actor, sent string) (proto.Message, error) {
		return reply(w.createPost(who, &pb.CreatePostRequest{Body: "新貼文", ImageStagedToken: sent}))
	}
	return probe{
		target: token, absent: unknownToken(token),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return create(b, sent) },
		owner: func(t *testing.T) {
			_, err := create(a, token)
			succeeds(t, err)
		},
		snapshot: w.snapshot(
			from("social.posts WHERE store_id = $1", a.store),
			from("social.posts WHERE store_id = $1", b.store),
		),
	}
}

func updatePostImageCase(t *testing.T, w *world) probe {
	a, b := w.merchant(t), w.merchant(t)
	mine, theirs := w.draft(t, a), w.draft(t, b)
	token := w.imageToken(t, a)
	update := func(who actor, p post, sent string) (proto.Message, error) {
		return reply(w.updatePost(who, &pb.Post{Id: p.id, Etag: p.etag, ImageStagedToken: sent}, "image_staged_token"))
	}
	return probe{
		target: token, absent: unknownToken(token),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return update(b, theirs, sent) },
		owner: func(t *testing.T) {
			_, err := update(a, mine, token)
			succeeds(t, err)
		},
		snapshot: w.snapshot(
			from("social.posts WHERE store_id = $1", a.store),
			from("social.posts WHERE store_id = $1", b.store),
		),
	}
}

func (w *world) productStateCase(t *testing.T, a, b actor, call func(who actor, p post, productID string) (proto.Message, error), mine, theirs post) probe {
	t.Helper()
	listed := w.product(t, a)
	w.activate(t, a, listed.ID)
	_, err := call(b, theirs, listed.ID.String())
	wantCode(t, err, connect.CodeInvalidArgument)
	unlisted := w.product(t, a)
	return probe{
		target: unlisted.ID.String(), absent: newUUID(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return call(b, theirs, sent) },
		owner: func(t *testing.T) {
			w.activate(t, a, unlisted.ID)
			_, err := call(a, mine, unlisted.ID.String())
			succeeds(t, err)
		},
		snapshot: w.snapshot(
			from("social.posts WHERE store_id = $1", a.store),
			from("social.posts WHERE store_id = $1", b.store),
			from("catalog.products WHERE store_id = $1", a.store),
		),
		secrets: []string{unlisted.Title},
	}
}

func createPostProductCase(t *testing.T, w *world) probe {
	a, b := w.merchant(t), w.merchant(t)
	return w.productStateCase(t, a, b, func(who actor, _ post, productID string) (proto.Message, error) {
		return reply(w.createPost(who, &pb.CreatePostRequest{Body: "商品貼文", ProductId: &productID}))
	}, post{}, post{})
}

func updatePostProductCase(t *testing.T, w *world) probe {
	a, b := w.merchant(t), w.merchant(t)
	mine, theirs := w.draft(t, a), w.draft(t, b)
	return w.productStateCase(t, a, b, func(who actor, p post, productID string) (proto.Message, error) {
		return reply(w.updatePost(who, &pb.Post{Id: p.id, Etag: p.etag, ProductId: &productID}, "product_id"))
	}, mine, theirs)
}

func (w *world) deleteComment(who actor, id, etag string) (*connect.Response[pb.DeleteCommentResponse], error) {
	return w.social().DeleteComment(context.Background(), as(who, &pb.DeleteCommentRequest{CommentId: id, Etag: etag}))
}

func (w *world) updateComment(who actor, id, etag string) (*connect.Response[pb.UpdateCommentResponse], error) {
	return w.social().UpdateComment(context.Background(), as(who, &pb.UpdateCommentRequest{
		Comment: &pb.Comment{Id: id, Etag: etag, Body: "改過的留言"}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"body"}},
	}))
}

type commentStage struct {
	a, b, author actor
	hiddenPost   post
	shown, gone  comment
}

func (w *world) commentStage(t *testing.T) commentStage {
	t.Helper()
	s := commentStage{a: w.merchant(t), b: w.customer(t), author: w.customer(t)}
	s.shown = w.comment(t, s.author, w.livePost(t, s.a).id)
	s.hiddenPost = w.livePost(t, s.a)
	s.gone = w.comment(t, s.author, s.hiddenPost.id)
	res, err := w.unpublish(s.a, s.hiddenPost.id, s.hiddenPost.etag)
	s.hiddenPost.etag = ok(t, res, err).GetPost().GetEtag()
	return s
}

func (w *world) commentProbe(s commentStage, call func(who actor, id string) (proto.Message, error), owner func(t *testing.T)) probe {
	return probe{
		target: s.gone.id, absent: newUUID(),
		as:       func(_ *testing.T, sent string) (proto.Message, error) { return call(s.b, sent) },
		owner:    owner,
		snapshot: w.postsOf(s.a.store),
		secrets:  []string{s.gone.body},
	}
}

func deleteCommentCase(t *testing.T, w *world) probe {
	s := w.commentStage(t)
	p := w.commentProbe(s, func(who actor, id string) (proto.Message, error) {
		return reply(w.deleteComment(who, id, s.gone.etag))
	}, func(t *testing.T) {
		res, err := w.deleteComment(s.author, s.gone.id, s.gone.etag)
		ok(t, res, err)
	})
	p.public = func(*testing.T) (proto.Message, error) {
		return reply(w.deleteComment(s.b, s.shown.id, s.shown.etag))
	}
	return p
}

func updateCommentCase(t *testing.T, w *world) probe {
	s := w.commentStage(t)
	p := w.commentProbe(s, func(who actor, id string) (proto.Message, error) {
		return reply(w.updateComment(who, id, s.gone.etag))
	}, func(t *testing.T) {
		published, err := w.publish(s.a, s.hiddenPost.id, s.hiddenPost.etag)
		ok(t, published, err)
		res, err := w.updateComment(s.author, s.gone.id, s.gone.etag)
		ok(t, res, err)
	})
	p.public = func(*testing.T) (proto.Message, error) {
		return reply(w.updateComment(s.b, s.shown.id, s.shown.etag))
	}
	return p
}

type forumStage struct {
	a, b, author actor
	shown, gone  comment
}

func (w *world) forumEntry(t *testing.T, author actor, storeID ids.StoreID) comment {
	t.Helper()
	body := "討論" + nonce()
	res, err := w.social().CreateForumEntry(context.Background(), as(author, &pb.CreateForumEntryRequest{StoreId: storeID.String(), Body: body, RequestId: newUUID()}))
	created := ok(t, res, err).GetEntry()
	return comment{id: created.GetId(), etag: created.GetEtag(), body: body}
}

func (w *world) forumStage(t *testing.T) forumStage {
	t.Helper()
	s := forumStage{a: w.merchant(t), b: w.customer(t), author: w.customer(t)}
	s.shown, s.gone = w.forumEntry(t, s.author, s.a.store), w.forumEntry(t, s.author, s.a.store)
	err := w.d.InTx(context.Background(), func(ctx context.Context) error {
		_, err := w.stack.Social.ApplyTakedown(ctx, contentaction.Takedown{
			MeasureID: ids.New[ids.MeasureID](uuid.NewV7), BuyerID: s.author.buyer, OccurredAt: time.Now(),
			Contents: []contentkind.ContentRef{{Kind: contentkind.ForumEntry, ID: parsed(t, s.gone.id)}},
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (w *world) forumProbe(s forumStage, call func(who actor, id string) (proto.Message, error), owner func(t *testing.T)) probe {
	return probe{
		target: s.gone.id, absent: newUUID(),
		as:       func(_ *testing.T, sent string) (proto.Message, error) { return call(s.b, sent) },
		owner:    owner,
		snapshot: w.postsOf(s.a.store),
		secrets:  []string{s.gone.body},
	}
}

func deleteForumEntryCase(t *testing.T, w *world) probe {
	s := w.forumStage(t)
	remove := func(who actor, id, etag string) (*connect.Response[pb.DeleteForumEntryResponse], error) {
		return w.social().DeleteForumEntry(context.Background(), as(who, &pb.DeleteForumEntryRequest{EntryId: id, Etag: etag}))
	}
	p := w.forumProbe(s, func(who actor, id string) (proto.Message, error) {
		return reply(remove(who, id, s.gone.etag))
	}, func(t *testing.T) {
		res, err := remove(s.author, s.gone.id, s.gone.etag)
		ok(t, res, err)
	})
	p.public = func(*testing.T) (proto.Message, error) {
		return reply(remove(s.b, s.shown.id, s.shown.etag))
	}
	return p
}

func updateForumEntryCase(t *testing.T, w *world) probe {
	s := w.forumStage(t)
	update := func(who actor, id, etag string) (*connect.Response[pb.UpdateForumEntryResponse], error) {
		return w.social().UpdateForumEntry(context.Background(), as(who, &pb.UpdateForumEntryRequest{
			Entry: &pb.ForumEntry{Id: id, Etag: etag, Body: "改過的討論"}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"body"}},
		}))
	}
	p := w.forumProbe(s, func(who actor, id string) (proto.Message, error) {
		return reply(update(who, id, s.gone.etag))
	}, func(t *testing.T) {
		w.exec(t, "DELETE FROM social.content_takedowns WHERE forum_entry_id = $1", s.gone.id)
		res, err := update(s.author, s.gone.id, s.gone.etag)
		ok(t, res, err)
	})
	p.public = func(*testing.T) (proto.Message, error) {
		return reply(update(s.b, s.shown.id, s.shown.etag))
	}
	return p
}
