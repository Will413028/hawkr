package social

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"strconv"
	"strings"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1alpha1/socialv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
)

var DelegatedDeclaration = httpdelegation.Declaration{
	Service: pb.File_hawkr_social_v1alpha1_social_proto.Services().ByName("SocialDelegatedService"),
	Methods: map[string]moddelegation.DelegatedMethod{
		socialv1alpha1connect.SocialDelegatedServiceGetStoreSocialSummaryProcedure: postMethod(moddelegation.CapabilityPostsRead, moddelegation.AuditPostRead),
		socialv1alpha1connect.SocialDelegatedServiceListStorePostsProcedure:        postMethod(moddelegation.CapabilityPostsRead, moddelegation.AuditPostRead),
		socialv1alpha1connect.SocialDelegatedServiceGetStorePostProcedure:          postMethod(moddelegation.CapabilityPostsRead, moddelegation.AuditPostRead),
		socialv1alpha1connect.SocialDelegatedServiceCreateStorePostProcedure:       writeMethod(social.PostCreated{}),
		socialv1alpha1connect.SocialDelegatedServiceUpdateStorePostProcedure:       writeMethod(social.PostUpdated{}),
		socialv1alpha1connect.SocialDelegatedServicePublishStorePostProcedure:      writeMethod(social.PostPublished{}),
		socialv1alpha1connect.SocialDelegatedServiceUnpublishStorePostProcedure:    writeMethod(social.PostUnpublished{}),
		socialv1alpha1connect.SocialDelegatedServiceScheduleStorePostProcedure:     writeMethod(social.PostScheduled{}),
	},
}

var delegatedCreatePostPaths = func() rpc.FieldPaths {
	p := maps.Clone(createPostPaths)
	p["RequestID"] = "request_id"
	return p
}()

func writeMethod(e any) moddelegation.DelegatedMethod {
	w, ok := moddelegation.PostWriteFor(e)
	if !ok {
		panic(fmt.Sprintf("httpapi/social：%T 不是代行會稽核的貼文寫入事件", e))
	}
	return postMethod(w.Capability, w.Action)
}

func postMethod(c moddelegation.Capability, a moddelegation.AuditAction) moddelegation.DelegatedMethod {
	return moddelegation.DelegatedMethod{Capability: c, Action: a, Resource: moddelegation.ResourcePost}
}

type DelegationRunner = httpdelegation.Runner

type DelegatedPosts interface {
	Owner
}

type Delegated struct {
	*presenter
	runner DelegationRunner
	idem   rpc.IdempotencyStore
	posts  DelegatedPosts
}

var _ socialv1alpha1connect.SocialDelegatedServiceHandler = (*Delegated)(nil)

func NewDelegated(runner DelegationRunner, idem rpc.IdempotencyStore, posts DelegatedPosts, buyers Buyers, stores Stores, products Products, images rpc.Images, webOrigin rpc.WebOrigin, log *slog.Logger) (*Delegated, error) {
	if log == nil {
		return nil, fmt.Errorf("httpapi/social：需要 logger")
	}
	if webOrigin.IsZero() {
		return nil, fmt.Errorf("httpapi/social：貼文的單篇網址需要 WebOrigin")
	}
	if runner == nil || idem == nil {
		return nil, fmt.Errorf("httpapi/social：代行寫入需要 delegation 與冪等元件")
	}
	return &Delegated{presenter: &presenter{buyers: buyers, stores: stores, products: products, ownerView: true, images: images, webOrigin: webOrigin, log: log}, runner: runner, idem: idem, posts: posts}, nil
}

func postPreview(body string) string {
	b := strings.TrimSpace(body)
	if r := []rune(b); len(r) > 60 {
		return string(r[:60])
	}
	return b
}

type writtenPost struct {
	post      social.Post
	store     seller.Store
	publishAt *time.Time
}

func delegatedPostWrite[Resp proto.Message](ctx context.Context, h *Delegated, procedure string, req proto.Message, w moddelegation.DelegatedWrite, newResp func() Resp,
	do func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (social.Post, *time.Time, error),
	respond func(post *pb.Post, auditID string, publishAt *time.Time) Resp) (Resp, error) {
	var zero Resp
	c, err := httpdelegation.CallerFrom(ctx)
	if err != nil {
		return zero, err
	}
	return httpdelegation.IdempotentWrite(ctx, h.runner, h.idem, h.log, c,
		httpdelegation.Write[Resp]{Procedure: procedure, Request: req, Audit: w, New: newResp, ResourceOf: func(r Resp) string { return postIDOf(r) }},
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (writtenPost, error) {
			p, at, err := do(ctx, st, actor)
			return writtenPost{post: p, store: st, publishAt: at}, err
		},
		func(ctx context.Context, v writtenPost, res moddelegation.DelegatedWriteResult) (Resp, error) {
			out, err := h.ownPost(ctx, v.store, v.post)
			if err != nil {
				return zero, err
			}
			return respond(out, res.AuditLogID.String(), v.publishAt), nil
		})
}

func postIDOf(m proto.Message) string {
	r := m.ProtoReflect()
	f := r.Descriptor().Fields().ByName("post")
	if f == nil || !r.Has(f) {
		return ""
	}
	post, ok := r.Get(f).Message().Interface().(*pb.Post)
	if !ok {
		return ""
	}
	return post.GetId()
}

func (h *Delegated) GetStoreSocialSummary(ctx context.Context, _ *connect.Request[pb.SocialDelegatedServiceGetStoreSocialSummaryRequest]) (*connect.Response[pb.SocialDelegatedServiceGetStoreSocialSummaryResponse], error) {
	c, err := httpdelegation.CallerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out := &pb.SocialDelegatedServiceGetStoreSocialSummaryResponse{}
	err = h.runner.DelegatedRead(ctx, c, func(ctx context.Context, st seller.Store) error {
		s, err := h.posts.StoreSocialSummary(ctx, st)
		if err != nil {
			return err
		}
		out.ScheduledPostCount = s.Scheduled
		out.PostCounts = postStatusCounts(s)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *Delegated) ListStorePosts(ctx context.Context, req *connect.Request[pb.ListStorePostsRequest]) (*connect.Response[pb.ListStorePostsResponse], error) {
	msg := req.Msg
	status, err := postStatusFilter(msg.GetStatus())
	if err != nil {
		return nil, err
	}
	c, err := httpdelegation.CallerFrom(ctx)
	if err != nil {
		return nil, err
	}
	scope := rpc.FilterScope(socialv1alpha1connect.SocialDelegatedServiceListStorePostsProcedure, strconv.FormatInt(c.Session.Target.StoreID, 10), string(status))
	after, err := rpc.ValidCursor[createdPostCursor](scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	var cur *social.CreatedPostCursor
	if after != nil {
		cur = &social.CreatedPostCursor{CreatedAt: after.CreatedAt, ID: after.ID}
	}
	out := &pb.ListStorePostsResponse{}
	err = h.runner.DelegatedRead(ctx, c, func(ctx context.Context, st seller.Store) error {
		page, err := h.posts.ListMyPosts(ctx, st, status, cur, msg.GetPageSize())
		if err != nil {
			return err
		}
		if out.Posts, err = h.ownPosts(ctx, st, page.Posts); err != nil {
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

func (h *Delegated) GetStorePost(ctx context.Context, req *connect.Request[pb.GetStorePostRequest]) (*connect.Response[pb.GetStorePostResponse], error) {
	id, err := rpc.ParseUUID("post_id", req.Msg.GetPostId())
	if err != nil {
		return nil, err
	}
	c, err := httpdelegation.CallerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out := &pb.GetStorePostResponse{}
	err = h.runner.DelegatedRead(ctx, c, func(ctx context.Context, st seller.Store) error {
		p, err := h.posts.MyPost(ctx, st, id)
		if err != nil {
			return err
		}
		out.Post, err = h.ownPost(ctx, st, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *Delegated) CreateStorePost(ctx context.Context, req *connect.Request[pb.CreateStorePostRequest]) (*connect.Response[pb.CreateStorePostResponse], error) {
	msg := req.Msg
	requestID, err := httpdelegation.ParseRequestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	productID, err := optionalProductID("product_id", msg.ProductId)
	if err != nil {
		return nil, err
	}
	resp, err := delegatedPostWrite(ctx, h, socialv1alpha1connect.SocialDelegatedServiceCreateStorePostProcedure, msg, moddelegation.DelegatedWrite{
		RequestID: requestID, ResourceName: postPreview(msg.GetBody()),
		PayloadHash: moddelegation.DelegatedPayloadHash(moddelegation.AuditPostCreate, msg.GetBody(), msg.GetImageStagedToken(), productID, msg.GetHashtagInputs()),
	}, func() *pb.CreateStorePostResponse { return &pb.CreateStorePostResponse{} },
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (social.Post, *time.Time, error) {
			p, err := h.posts.CreatePost(ctx, st, social.CreatePostInput{Body: msg.GetBody(), ImageToken: msg.GetImageStagedToken(), ProductID: productID, Hashtags: msg.GetHashtagInputs()}, actor)
			return p, nil, rpc.WithFieldPaths(err, delegatedCreatePostPaths)
		},
		func(post *pb.Post, auditID string, _ *time.Time) *pb.CreateStorePostResponse {
			return &pb.CreateStorePostResponse{Post: post, AuditLogId: auditID}
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

func (h *Delegated) UpdateStorePost(ctx context.Context, req *connect.Request[pb.UpdateStorePostRequest]) (*connect.Response[pb.UpdateStorePostResponse], error) {
	requestID, err := httpdelegation.ParseRequestID(req.Msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	msg := req.Msg.GetPost()
	if !msg.ProtoReflect().IsValid() {
		return nil, rpc.RequiredField("post", "post 必填")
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
	resp, err := delegatedPostWrite(ctx, h, socialv1alpha1connect.SocialDelegatedServiceUpdateStorePostProcedure, req.Msg, moddelegation.DelegatedWrite{
		RequestID: requestID, ResourceID: id.String(), Version: &version,
		PayloadHash: moddelegation.DelegatedPayloadHash(moddelegation.AuditPostUpdate, in.PostID, in.Version, in.Body, in.ImageToken, in.ClearImage, in.SetProduct, in.ProductID, in.Hashtags),
	}, func() *pb.UpdateStorePostResponse { return &pb.UpdateStorePostResponse{} },
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (social.Post, *time.Time, error) {
			p, err := h.posts.UpdatePost(ctx, st, in, actor)
			return p, nil, rpc.WithFieldPaths(err, updatePostPaths)
		},
		func(post *pb.Post, auditID string, _ *time.Time) *pb.UpdateStorePostResponse {
			return &pb.UpdateStorePostResponse{Post: post, AuditLogId: auditID}
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

func transition[Resp proto.Message](ctx context.Context, h *Delegated, procedure string, req proto.Message, requestID, postID, etag string, action moddelegation.AuditAction, newResp func() Resp,
	do func(context.Context, seller.Store, uuid.UUID, int64, *delegatedactor.Actor) (social.Post, error), respond func(post *pb.Post, auditID string) Resp) (Resp, error) {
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
	return delegatedPostWrite(ctx, h, procedure, req, moddelegation.DelegatedWrite{
		RequestID: idRequest, ResourceID: id.String(), Version: &version, PayloadHash: moddelegation.DelegatedPayloadHash(action, id, version),
	}, newResp, func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (social.Post, *time.Time, error) {
		p, err := do(ctx, st, id, version, actor)
		return p, nil, err
	}, func(post *pb.Post, auditID string, _ *time.Time) Resp { return respond(post, auditID) })
}

func (h *Delegated) PublishStorePost(ctx context.Context, req *connect.Request[pb.PublishStorePostRequest]) (*connect.Response[pb.PublishStorePostResponse], error) {
	m := req.Msg
	out, err := transition(ctx, h, socialv1alpha1connect.SocialDelegatedServicePublishStorePostProcedure, m, m.GetRequestId(), m.GetPostId(), m.GetEtag(), moddelegation.AuditPostPublish,
		func() *pb.PublishStorePostResponse { return &pb.PublishStorePostResponse{} }, h.posts.PublishPost,
		func(post *pb.Post, auditID string) *pb.PublishStorePostResponse {
			return &pb.PublishStorePostResponse{Post: post, AuditLogId: auditID}
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *Delegated) UnpublishStorePost(ctx context.Context, req *connect.Request[pb.UnpublishStorePostRequest]) (*connect.Response[pb.UnpublishStorePostResponse], error) {
	m := req.Msg
	out, err := transition(ctx, h, socialv1alpha1connect.SocialDelegatedServiceUnpublishStorePostProcedure, m, m.GetRequestId(), m.GetPostId(), m.GetEtag(), moddelegation.AuditPostUnpublish,
		func() *pb.UnpublishStorePostResponse { return &pb.UnpublishStorePostResponse{} }, h.posts.UnpublishPost,
		func(post *pb.Post, auditID string) *pb.UnpublishStorePostResponse {
			return &pb.UnpublishStorePostResponse{Post: post, AuditLogId: auditID}
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *Delegated) ScheduleStorePost(ctx context.Context, req *connect.Request[pb.ScheduleStorePostRequest]) (*connect.Response[pb.ScheduleStorePostResponse], error) {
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
		return nil, rpc.RequiredField("publish_time", "publish_time 必填，而且必須是有效的時間")
	}
	publishAt := msg.GetPublishTime().AsTime()
	c, err := httpdelegation.CallerFrom(ctx)
	if err != nil {
		return nil, err
	}
	by := social.ScheduledBy{Kind: social.ScheduleByDelegation, Ref: strconv.FormatInt(c.Session.ID, 10)}
	resp, err := delegatedPostWrite(ctx, h, socialv1alpha1connect.SocialDelegatedServiceScheduleStorePostProcedure, msg, moddelegation.DelegatedWrite{
		RequestID: requestID, ResourceID: id.String(), Version: &version,
		PayloadHash: moddelegation.DelegatedPayloadHash(moddelegation.AuditPostSchedule, id, version, publishAt.UTC()),
	}, func() *pb.ScheduleStorePostResponse { return &pb.ScheduleStorePostResponse{} },
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (social.Post, *time.Time, error) {
			s, err := h.posts.SchedulePost(ctx, st, social.SchedulePostInput{PostID: id, Version: version, PublishAt: publishAt, By: by}, actor)
			sat := s.Schedule.PublishAt
			return s.Post, &sat, rpc.WithFieldPaths(err, schedulePostPaths)
		},
		func(post *pb.Post, auditID string, at *time.Time) *pb.ScheduleStorePostResponse {
			out := &pb.ScheduleStorePostResponse{Post: post, AuditLogId: auditID}
			if at != nil {
				out.PublishTime = timestamppb.New(*at)
			}
			return out
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}
