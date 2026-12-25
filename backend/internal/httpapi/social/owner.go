package social

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1alpha1/socialv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Owner interface {
	CreatePost(ctx context.Context, store seller.Store, in social.CreatePostInput, actor *delegatedactor.Actor) (social.Post, error)
	UpdatePost(ctx context.Context, store seller.Store, in social.UpdatePostInput, actor *delegatedactor.Actor) (social.Post, error)
	PublishPost(ctx context.Context, store seller.Store, postID uuid.UUID, version int64, actor *delegatedactor.Actor) (social.Post, error)
	UnpublishPost(ctx context.Context, store seller.Store, postID uuid.UUID, version int64, actor *delegatedactor.Actor) (social.Post, error)
	DeleteOwnPost(ctx context.Context, store seller.Store, postID uuid.UUID, version int64, actor *delegatedactor.Actor) error
	SchedulePost(ctx context.Context, store seller.Store, in social.SchedulePostInput, actor *delegatedactor.Actor) (social.ScheduledPost, error)
	CancelPostSchedule(ctx context.Context, store seller.Store, postID uuid.UUID, version int64, actor *delegatedactor.Actor) (int64, error)
	MyPost(ctx context.Context, store seller.Store, id uuid.UUID) (social.Post, error)
	ListMyPosts(ctx context.Context, store seller.Store, status social.PostStatus, scheduled *bool, after *social.CreatedPostCursor, size int32) (social.CreatedPostPage, error)
	ListStoreComments(ctx context.Context, store seller.Store, postID *uuid.UUID, unreplied bool, after *social.CommentCursor, size int32) (social.CommentPage, error)
	StoreSocialSummary(ctx context.Context, store seller.Store) (social.StoreSummary, error)
}

var (
	createPostPaths = rpc.FieldPaths{"Body": "body", "ImageToken": "image_staged_token", "ProductID": "product_id", "PublishAt": "publish_time"}
	updatePostPaths = rpc.FieldPaths{
		"Body": "post.body", "ImageToken": "post.image_staged_token", "ClearImage": "post.image_staged_token", "ProductID": "post.product_id",
	}
	schedulePostPaths = rpc.FieldPaths{"PublishAt": "publish_time"}
)

var updatablePostFields = []string{"body", "image_staged_token", "product_id", "hashtag_inputs"}

func (h *App) store(ctx context.Context) (seller.Store, error) {
	p, err := rpc.RequireAccount(ctx)
	if err != nil {
		return seller.Store{}, err
	}
	return h.stores.CurrentStore(ctx, p.ID)
}

func postState(post social.Post) (pb.PostStatus, *timestamppb.Timestamp, *string) {
	var takedown *string
	if post.TakedownMeasureID != nil {
		id := post.TakedownMeasureID.String()
		takedown = &id
	}
	return rpc.EnumToProto[pb.PostStatus](post.Status), timestamppb.New(post.CreatedAt), takedown
}

func (p *presenter) ownPosts(ctx context.Context, st seller.Store, posts []social.Post, lookup productLookup) ([]*pb.Post, error) {
	out, err := p.toPosts(ctx, social.Caller{Store: &st}, posts, lookup)
	if err != nil {
		return nil, err
	}
	for i, post := range posts {
		out[i].Status, out[i].CreateTime, out[i].TakedownMeasureId = postState(post)
		out[i].Etag = rpc.Etag(post.Version)
		out[i].PendingSchedule = pendingSchedulePB(post.PendingSchedule)
	}
	return out, nil
}

func pendingSchedulePB(s *social.PendingSchedule) *pb.PostSchedule {
	if s == nil {
		return nil
	}
	return &pb.PostSchedule{PublishTime: timestamppb.New(s.PublishAt), ScheduledBy: rpc.EnumToProto[pb.ScheduleKind](s.By)}
}

func (p *presenter) ownPost(ctx context.Context, st seller.Store, post social.Post, lookup productLookup) (*pb.Post, error) {
	posts, err := p.ownPosts(ctx, st, []social.Post{post}, lookup)
	if err != nil {
		return nil, err
	}
	return posts[0], nil
}

func optionalProductID(path string, raw *string) (*uuid.UUID, error) {
	if raw == nil {
		return nil, nil
	}
	id, err := rpc.ParseUUID(path, *raw)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func postStatusFilter(s pb.PostStatus) (social.PostStatus, error) {
	if s == pb.PostStatus_POST_STATUS_UNSPECIFIED {
		return "", nil
	}
	status := rpc.EnumFromProto[social.PostStatus](s)
	if !slices.Contains(social.PostStatusValues(), status) {
		return "", rpc.DeveloperFieldError("status", "status is not a valid post status")
	}
	return status, nil
}

func updatePostInput(msg *pb.Post, mask *fieldmaskpb.FieldMask, id uuid.UUID, version int64) (social.UpdatePostInput, error) {
	paths, err := rpc.WritableFields(msg, mask)
	if err != nil {
		return social.UpdatePostInput{}, err
	}
	paths = slices.DeleteFunc(paths, func(p string) bool { return p == "etag" })
	for _, p := range paths {
		if !slices.Contains(updatablePostFields, p) {
			return social.UpdatePostInput{}, rpc.DeveloperFieldError("update_mask", "update_mask field "+p+" cannot be changed (changeable: body, image_staged_token, product_id, hashtag_inputs)")
		}
	}
	if len(paths) == 0 {
		return social.UpdatePostInput{}, rpc.DeveloperFieldError("update_mask", "update_mask must list at least one changeable field (body, image_staged_token, product_id, hashtag_inputs)")
	}
	has := func(p string) bool { return slices.Contains(paths, p) }
	var productID *uuid.UUID
	if has("product_id") {
		if productID, err = optionalProductID("post.product_id", msg.ProductId); err != nil {
			return social.UpdatePostInput{}, err
		}
	}
	in := social.UpdatePostInput{PostID: id, Version: version, SetProduct: has("product_id"), ProductID: productID}
	if has("body") {
		body := msg.GetBody()
		in.Body = &body
	}
	if has("image_staged_token") {
		if msg.GetImageStagedToken() == "" {
			in.ClearImage = true
		} else {
			in.ImageToken = msg.GetImageStagedToken()
		}
	}
	if has("hashtag_inputs") {
		tags := slices.Clone(msg.GetHashtagInputs())
		if tags == nil {
			tags = []string{}
		}
		in.Hashtags = &tags
	}
	return in, nil
}

type DelegationRunner = httpdelegation.Runner

type writtenPost struct {
	post      social.Post
	store     seller.Store
	publishAt *time.Time
	version   int64
}

type writeCall struct {
	procedure string
	method    *moddelegation.DelegatedMethod
	audit     moddelegation.DelegatedWrite
	request   proto.Message
}

func postPreview(body string) string {
	b := strings.TrimSpace(body)
	if r := []rune(b); len(r) > 60 {
		return string(r[:60])
	}
	return b
}

func delegatedCaller(ctx context.Context) (moddelegation.DelegatedCaller, bool) {
	c, err := httpdelegation.CallerFrom(ctx)
	return c, err == nil
}

func scheduledBy(ctx context.Context) social.ScheduledBy {
	if c, ok := delegatedCaller(ctx); ok {
		return social.ScheduledBy{Kind: social.ScheduleByDelegation, Ref: c.Session.ID.String()}
	}
	return social.ScheduledBy{Kind: social.ScheduleByOwner}
}

func (h *App) read(ctx context.Context, resourceID string, fn func(ctx context.Context, st seller.Store) error) error {
	if c, ok := delegatedCaller(ctx); ok {
		return httpdelegation.Read(ctx, h.runner, c, resourceID, fn)
	}
	st, err := h.store(ctx)
	if err != nil {
		return err
	}
	return fn(ctx, st)
}

func idempotentPostWrite[Resp proto.Message](ctx context.Context, h *App, wc writeCall, newResp func() Resp,
	do func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (writtenPost, error),
	respond func(ctx context.Context, v writtenPost) (Resp, error)) (Resp, error) {
	out, err := commitPostWrite(ctx, h, wc, newResp, do, respond)
	if err != nil {
		return out, err
	}
	if r, ok := any(out).(interface{ GetPost() *pb.Post }); ok {
		h.attachProduct(ctx, r.GetPost())
	}
	return out, nil
}

func commitPostWrite[Resp proto.Message](ctx context.Context, h *App, wc writeCall, newResp func() Resp,
	do func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (writtenPost, error),
	respond func(ctx context.Context, v writtenPost) (Resp, error)) (Resp, error) {
	if c, ok := delegatedCaller(ctx); ok {
		if wc.method != nil {
			c.Method = *wc.method
		}
		return httpdelegation.IdempotentWrite(ctx, h.runner, h.idem, h.log, c,
			httpdelegation.Write[Resp]{Procedure: wc.procedure, Request: wc.request, Audit: wc.audit, New: newResp},
			func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (Resp, error) {
				v, err := do(ctx, st, actor)
				if err != nil {
					var zero Resp
					return zero, err
				}
				return respond(ctx, v)
			})
	}
	var zero Resp
	hash, err := rpc.RequestHash(wc.request)
	if err != nil {
		return zero, err
	}
	st, err := h.store(ctx)
	if err != nil {
		return zero, err
	}
	key := idempotency.Key{StoreID: st.StoreID, Method: wc.procedure, RequestID: wc.audit.RequestID}
	out, _, err := rpc.Idempotent(ctx, h.idem, key, hash, newResp, func(ctx context.Context) (Resp, error) {
		v, err := do(ctx, st, nil)
		if err != nil {
			return zero, err
		}
		return respond(ctx, v)
	})
	return out, err
}

func (h *App) CreatePost(ctx context.Context, req *connect.Request[pb.CreatePostRequest]) (*connect.Response[pb.CreatePostResponse], error) {
	msg := req.Msg
	requestID, err := httpdelegation.ParseRequestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	productID, err := optionalProductID("product_id", msg.ProductId)
	if err != nil {
		return nil, err
	}
	var publishNow bool
	var publishAt *time.Time
	switch r := msg.GetRelease().(type) {
	case *pb.CreatePostRequest_PublishNow:
		publishNow = true
	case *pb.CreatePostRequest_PublishTime:
		if r.PublishTime == nil || r.PublishTime.CheckValid() != nil {
			return nil, rpc.DeveloperFieldError("publish_time", "publish_time must be a valid time")
		}
		at := r.PublishTime.AsTime()
		publishAt = &at
	}
	var method *moddelegation.DelegatedMethod
	if publishNow || publishAt != nil {
		method = &createAndPublish
	}
	by := scheduledBy(ctx)
	out, err := idempotentPostWrite(ctx, h, writeCall{
		procedure: socialv1alpha1connect.SocialAppServiceCreatePostProcedure, method: method, request: msg,
		audit: moddelegation.DelegatedWrite{
			RequestID: requestID, ResourceName: postPreview(msg.GetBody()),
		},
	}, func() *pb.CreatePostResponse { return &pb.CreatePostResponse{} },
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (writtenPost, error) {
			in := social.CreatePostInput{
				Body: msg.GetBody(), ImageToken: msg.GetImageStagedToken(), ProductID: productID, Hashtags: msg.GetHashtagInputs(), Publish: publishNow,
			}
			if publishAt != nil {
				in.Schedule = &social.ScheduleRequest{PublishAt: *publishAt, By: by}
			}
			p, err := h.owner.CreatePost(ctx, st, in, actor)
			return writtenPost{post: p, store: st}, rpc.WithFieldPaths(err, createPostPaths)
		},
		func(ctx context.Context, v writtenPost) (*pb.CreatePostResponse, error) {
			post, err := h.ownPost(ctx, v.store, v.post, productsAfterCommit)
			return &pb.CreatePostResponse{Post: post}, err
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) GetMyPost(ctx context.Context, req *connect.Request[pb.GetMyPostRequest]) (*connect.Response[pb.GetMyPostResponse], error) {
	id, err := rpc.ParseUUID("post_id", req.Msg.GetPostId())
	if err != nil {
		return nil, err
	}
	out := &pb.GetMyPostResponse{}
	err = h.read(ctx, id.String(), func(ctx context.Context, st seller.Store) error {
		p, err := h.owner.MyPost(ctx, st, id)
		if err != nil {
			return err
		}
		out.Post, err = h.ownPost(ctx, st, p, h.productsAlongside)
		return err
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) ListMyPosts(ctx context.Context, req *connect.Request[pb.ListMyPostsRequest]) (*connect.Response[pb.ListMyPostsResponse], error) {
	msg := req.Msg
	status, err := postStatusFilter(msg.GetStatus())
	if err != nil {
		return nil, err
	}
	out := &pb.ListMyPostsResponse{}
	err = h.read(ctx, "", func(ctx context.Context, st seller.Store) error {
		scope := rpc.FilterScope(socialv1alpha1connect.SocialAppServiceListMyPostsProcedure, strconv.FormatInt(st.StoreID, 10), string(status), optionalBoolKey(msg.HasPendingSchedule))
		after, err := rpc.ValidCursor[createdPostCursor](scope, msg.GetPageToken())
		if err != nil {
			return err
		}
		var cur *social.CreatedPostCursor
		if after != nil {
			cur = &social.CreatedPostCursor{CreatedAt: after.CreatedAt, ID: after.ID}
		}
		page, err := h.owner.ListMyPosts(ctx, st, status, msg.HasPendingSchedule, cur, msg.GetPageSize())
		if err != nil {
			return err
		}
		if out.Posts, err = h.ownPosts(ctx, st, page.Posts, h.productsAlongside); err != nil {
			return err
		}
		if page.Next != nil {
			out.NextPageToken = rpc.TokenFor(scope, createdPostCursor{CreatedAt: page.Next.CreatedAt, ID: page.Next.ID})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) UpdatePost(ctx context.Context, req *connect.Request[pb.UpdatePostRequest]) (*connect.Response[pb.UpdatePostResponse], error) {
	requestID, err := httpdelegation.ParseRequestID(req.Msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	msg := req.Msg.GetPost()
	if !msg.ProtoReflect().IsValid() {
		return nil, rpc.DeveloperFieldError("post", "post is required")
	}
	id, err := rpc.ParseUUID("post.id", msg.GetId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(msg.GetEtag(), "post.etag")
	if err != nil {
		return nil, err
	}
	in, err := updatePostInput(msg, req.Msg.GetUpdateMask(), id, version)
	if err != nil {
		return nil, err
	}
	out, err := idempotentPostWrite(ctx, h, writeCall{
		procedure: socialv1alpha1connect.SocialAppServiceUpdatePostProcedure, request: req.Msg,
		audit: moddelegation.DelegatedWrite{
			RequestID: requestID, ResourceID: id.String(), Version: &version,
		},
	}, func() *pb.UpdatePostResponse { return &pb.UpdatePostResponse{} },
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (writtenPost, error) {
			p, err := h.owner.UpdatePost(ctx, st, in, actor)
			return writtenPost{post: p, store: st}, rpc.WithFieldPaths(err, updatePostPaths)
		},
		func(ctx context.Context, v writtenPost) (*pb.UpdatePostResponse, error) {
			post, err := h.ownPost(ctx, v.store, v.post, productsAfterCommit)
			return &pb.UpdatePostResponse{Post: post}, err
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func transition[Resp proto.Message](ctx context.Context, h *App, procedure string, req proto.Message, requestID, postID, etag string, action moddelegation.AuditAction, newResp func() Resp,
	do func(context.Context, seller.Store, uuid.UUID, int64, *delegatedactor.Actor) (social.Post, error), respond func(post *pb.Post) Resp) (Resp, error) {
	var zero Resp
	idRequest, err := httpdelegation.ParseRequestID(requestID)
	if err != nil {
		return zero, err
	}
	id, err := rpc.ParseUUID("post_id", postID)
	if err != nil {
		return zero, err
	}
	version, err := rpc.RequiredVersionField(etag, "etag")
	if err != nil {
		return zero, err
	}
	return idempotentPostWrite(ctx, h, writeCall{
		procedure: procedure, request: req,
		audit: moddelegation.DelegatedWrite{RequestID: idRequest, ResourceID: id.String(), Version: &version},
	}, newResp,
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (writtenPost, error) {
			p, err := do(ctx, st, id, version, actor)
			return writtenPost{post: p, store: st}, err
		},
		func(ctx context.Context, v writtenPost) (Resp, error) {
			post, err := h.ownPost(ctx, v.store, v.post, productsAfterCommit)
			if err != nil {
				return zero, err
			}
			return respond(post), nil
		})
}

func (h *App) PublishPost(ctx context.Context, req *connect.Request[pb.PublishPostRequest]) (*connect.Response[pb.PublishPostResponse], error) {
	m := req.Msg
	out, err := transition(ctx, h, socialv1alpha1connect.SocialAppServicePublishPostProcedure, m, m.GetRequestId(), m.GetPostId(), m.GetEtag(), moddelegation.AuditPostPublish,
		func() *pb.PublishPostResponse { return &pb.PublishPostResponse{} }, h.owner.PublishPost,
		func(post *pb.Post) *pb.PublishPostResponse { return &pb.PublishPostResponse{Post: post} })
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) UnpublishPost(ctx context.Context, req *connect.Request[pb.UnpublishPostRequest]) (*connect.Response[pb.UnpublishPostResponse], error) {
	m := req.Msg
	out, err := transition(ctx, h, socialv1alpha1connect.SocialAppServiceUnpublishPostProcedure, m, m.GetRequestId(), m.GetPostId(), m.GetEtag(), moddelegation.AuditPostUnpublish,
		func() *pb.UnpublishPostResponse { return &pb.UnpublishPostResponse{} }, h.owner.UnpublishPost,
		func(post *pb.Post) *pb.UnpublishPostResponse { return &pb.UnpublishPostResponse{Post: post} })
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) DeletePost(ctx context.Context, req *connect.Request[pb.DeletePostRequest]) (*connect.Response[pb.DeletePostResponse], error) {
	msg := req.Msg
	id, err := rpc.ParseUUID("post_id", msg.GetPostId())
	if err != nil {
		return nil, err
	}
	versionOf := rpc.VersionFromEtag
	if _, delegated := delegatedCaller(ctx); delegated {
		versionOf = func(etag string) (int64, error) { return rpc.RequiredVersionField(etag, "etag") }
	}
	version, err := versionOf(msg.GetEtag())
	if err != nil {
		return nil, err
	}
	requestID, err := httpdelegation.ParseRequestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	audit := moddelegation.DelegatedWrite{RequestID: requestID, ResourceID: id.String()}
	if version != 0 {
		audit.Version = &version
	}
	out, err := idempotentPostWrite(ctx, h, writeCall{procedure: socialv1alpha1connect.SocialAppServiceDeletePostProcedure, request: msg, audit: audit},
		func() *pb.DeletePostResponse { return &pb.DeletePostResponse{} },
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (writtenPost, error) {
			return writtenPost{store: st}, h.owner.DeleteOwnPost(ctx, st, id, version, actor)
		},
		func(context.Context, writtenPost) (*pb.DeletePostResponse, error) {
			return &pb.DeletePostResponse{}, nil
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) SchedulePost(ctx context.Context, req *connect.Request[pb.SchedulePostRequest]) (*connect.Response[pb.SchedulePostResponse], error) {
	msg := req.Msg
	requestID, err := httpdelegation.ParseRequestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseUUID("post_id", msg.GetPostId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	if msg.GetPublishTime() == nil || msg.GetPublishTime().CheckValid() != nil {
		return nil, rpc.UserFieldError("publish_time", text.SocialPublishTimeRequired(uitext.LocaleFrom(ctx)))
	}
	publishAt := msg.GetPublishTime().AsTime()
	by := scheduledBy(ctx)
	out, err := idempotentPostWrite(ctx, h, writeCall{
		procedure: socialv1alpha1connect.SocialAppServiceSchedulePostProcedure, request: msg,
		audit: moddelegation.DelegatedWrite{
			RequestID: requestID, ResourceID: id.String(), Version: &version,
		},
	}, func() *pb.SchedulePostResponse { return &pb.SchedulePostResponse{} },
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (writtenPost, error) {
			s, err := h.owner.SchedulePost(ctx, st, social.SchedulePostInput{PostID: id, Version: version, PublishAt: publishAt, By: by}, actor)
			sat := s.Schedule.PublishAt
			return writtenPost{post: s.Post, store: st, publishAt: &sat}, rpc.WithFieldPaths(err, schedulePostPaths)
		},
		func(ctx context.Context, v writtenPost) (*pb.SchedulePostResponse, error) {
			post, err := h.ownPost(ctx, v.store, v.post, productsAfterCommit)
			resp := &pb.SchedulePostResponse{Post: post}
			if v.publishAt != nil {
				resp.PublishTime = timestamppb.New(*v.publishAt)
			}
			return resp, err
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) ListStoreComments(ctx context.Context, req *connect.Request[pb.ListStoreCommentsRequest]) (*connect.Response[pb.ListStoreCommentsResponse], error) {
	msg := req.Msg
	postID, err := optionalUUID("post_id", msg.PostId)
	if err != nil {
		return nil, err
	}
	st, err := h.store(ctx)
	if err != nil {
		return nil, err
	}
	scopePost := ""
	if postID != nil {
		scopePost = postID.String()
	}
	scope := rpc.FilterScope(socialv1alpha1connect.SocialAppServiceListStoreCommentsProcedure, strconv.FormatInt(st.StoreID, 10), scopePost, boolKey(msg.GetUnreplied()))
	after, err := rpc.ValidCursor[commentCursor](scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	var cur *social.CommentCursor
	if after != nil {
		cur = &social.CommentCursor{CreatedAt: after.CreatedAt, ID: after.ID}
	}
	page, err := h.owner.ListStoreComments(ctx, st, postID, msg.GetUnreplied(), cur, msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	comments, err := h.toComments(ctx, social.Caller{Store: &st}, page.StoreID, page.Comments)
	if err != nil {
		return nil, err
	}
	out := &pb.ListStoreCommentsResponse{Comments: comments}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, commentCursor{CreatedAt: page.Next.CreatedAt, ID: page.Next.ID})
	}
	return connect.NewResponse(out), nil
}

func optionalBoolKey(b *bool) string {
	if b == nil {
		return ""
	}
	return boolKey(*b)
}

func boolKey(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func (h *App) GetStoreSocialSummary(ctx context.Context, _ *connect.Request[pb.GetStoreSocialSummaryRequest]) (*connect.Response[pb.GetStoreSocialSummaryResponse], error) {
	out := &pb.GetStoreSocialSummaryResponse{}
	err := h.read(ctx, "", func(ctx context.Context, st seller.Store) error {
		s, err := h.owner.StoreSocialSummary(ctx, st)
		if err != nil {
			return err
		}
		out.PostCounts = postStatusCounts(s)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func postStatusCounts(s social.StoreSummary) []*pb.PostStatusCount {
	var out []*pb.PostStatusCount
	for _, status := range social.PostStatusValues() {
		out = append(out, &pb.PostStatusCount{Status: rpc.EnumToProto[pb.PostStatus](status), Count: s.Posts[status], ScheduledCount: s.Scheduled[status]})
	}
	return out
}
