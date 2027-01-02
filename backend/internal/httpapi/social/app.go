package social

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1/socialv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Writes interface {
	RecordShare(ctx context.Context, buyerID ids.BuyerID, postID uuid.UUID) (bool, error)
	LikePost(ctx context.Context, buyerID ids.BuyerID, postID uuid.UUID) (bool, error)
	UnlikePost(ctx context.Context, buyerID ids.BuyerID, postID uuid.UUID) (bool, error)
	LikeComment(ctx context.Context, c social.Caller, commentID uuid.UUID) (bool, error)
	UnlikeComment(ctx context.Context, c social.Caller, commentID uuid.UUID) (bool, error)
	CreateComment(ctx context.Context, c social.Caller, in social.CommentInput) (social.Comment, error)
	UpdateComment(ctx context.Context, c social.Caller, id uuid.UUID, version int64, body string) (social.Comment, error)
	DeleteComment(ctx context.Context, c social.Caller, id uuid.UUID, version int64) error
	CreateForumEntry(ctx context.Context, c social.Caller, in social.ForumInput) (social.ForumEntry, error)
	UpdateForumEntry(ctx context.Context, c social.Caller, id uuid.UUID, version int64, body string) (social.ForumEntry, error)
	DeleteForumEntry(ctx context.Context, c social.Caller, id uuid.UUID, version int64) error
}

type App struct {
	*presenter
	writes Writes
	owner  Owner
	runner DelegationRunner
	idem   rpc.IdempotencyStore
}

var _ socialv1connect.SocialAppServiceHandler = (*App)(nil)

func NewApp(writes Writes, owner Owner, runner DelegationRunner, idem rpc.IdempotencyStore, resolve rpc.Caller, buyers Buyers, stores Stores, products Products, images rpc.Images, webOrigin rpc.WebOrigin, log *slog.Logger) (*App, error) {
	return newApp(declarations, writes, owner, runner, idem, resolve, buyers, stores, products, images, webOrigin, log)
}

func newApp(table map[string]declaration, writes Writes, owner Owner, runner DelegationRunner, idem rpc.IdempotencyStore, resolve rpc.Caller, buyers Buyers, stores Stores, products Products, images rpc.Images, webOrigin rpc.WebOrigin, log *slog.Logger) (*App, error) {
	if log == nil {
		return nil, fmt.Errorf("httpapi/social：需要 logger")
	}
	if webOrigin.IsZero() {
		return nil, fmt.Errorf("httpapi/social：貼文的單篇網址需要 WebOrigin")
	}
	if runner == nil || idem == nil {
		return nil, fmt.Errorf("httpapi/social：貼文寫入需要 delegation 與冪等元件")
	}
	if err := rpc.CheckSellerDeclarations("httpapi/social", table, serviceDescriptor()); err != nil {
		return nil, err
	}
	return &App{runner: runner, idem: idem, presenter: &presenter{resolve: resolve, buyers: buyers, stores: stores, products: products, ownerView: true, images: images, webOrigin: webOrigin, log: log, liked: noViewerLikes}, writes: writes, owner: owner}, nil
}

func noViewerLikes(context.Context, ids.BuyerID, []uuid.UUID) (map[uuid.UUID]bool, error) {
	return nil, nil
}

var (
	createPaths        = rpc.FieldPaths{"Body": "body", "ReplyToID": "reply_to_id", "RequestID": "request_id"}
	updateCommentPaths = rpc.FieldPaths{"Body": "comment.body"}
	updateEntryPaths   = rpc.FieldPaths{"Body": "entry.body"}
)

func (h *App) account(ctx context.Context) (social.Caller, error) {
	buyerID, err := h.resolve.Buyer(ctx)
	if err != nil {
		return social.Caller{}, err
	}
	store, ok, err := h.resolve.OptionalStore(ctx)
	if err != nil {
		return social.Caller{}, err
	}
	c := social.Caller{BuyerID: buyerID}
	if ok {
		c.Store = &store
	}
	return c, nil
}

func optionalUUID(path string, raw *string) (*uuid.UUID, error) {
	if raw == nil {
		return nil, nil
	}
	id, err := rpc.ParseUUID(path, *raw)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func bodyUpdate(l uitext.Locale, field string, resource proto.Message, mask *fieldmaskpb.FieldMask, id, etag, body string) (uuid.UUID, int64, string, error) {
	if !resource.ProtoReflect().IsValid() {
		return uuid.UUID{}, 0, "", rpc.UserFieldError(field, text.CommonContentRequired(l))
	}
	uid, err := rpc.ParseUUID(field+".id", id)
	if err != nil {
		return uuid.UUID{}, 0, "", err
	}
	version, err := rpc.RequiredVersionField(etag, field+".etag")
	if err != nil {
		return uuid.UUID{}, 0, "", err
	}
	paths, err := rpc.WritableFields(resource, mask)
	if err != nil {
		return uuid.UUID{}, 0, "", err
	}
	if !slices.Contains(paths, "body") {
		return uuid.UUID{}, 0, "", rpc.DeveloperFieldError("update_mask", "update_mask must list body (the only field that can be changed)")
	}
	return uid, version, body, nil
}

func (h *App) SharePost(ctx context.Context, req *connect.Request[pb.SharePostRequest]) (*connect.Response[pb.SharePostResponse], error) {
	postID, err := rpc.ParseUUID("post_id", req.Msg.GetPostId())
	if err != nil {
		return nil, err
	}
	c, err := h.account(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := h.writes.RecordShare(ctx, c.BuyerID, postID); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.SharePostResponse{}), nil
}

func (h *App) LikePost(ctx context.Context, req *connect.Request[pb.LikePostRequest]) (*connect.Response[pb.LikePostResponse], error) {
	postID, err := rpc.ParseUUID("post_id", req.Msg.GetPostId())
	if err != nil {
		return nil, err
	}
	c, err := h.account(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := h.writes.LikePost(ctx, c.BuyerID, postID); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.LikePostResponse{}), nil
}

func (h *App) UnlikePost(ctx context.Context, req *connect.Request[pb.UnlikePostRequest]) (*connect.Response[pb.UnlikePostResponse], error) {
	postID, err := rpc.ParseUUID("post_id", req.Msg.GetPostId())
	if err != nil {
		return nil, err
	}
	c, err := h.account(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := h.writes.UnlikePost(ctx, c.BuyerID, postID); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.UnlikePostResponse{}), nil
}

func (h *App) LikeComment(ctx context.Context, req *connect.Request[pb.LikeCommentRequest]) (*connect.Response[pb.LikeCommentResponse], error) {
	id, err := rpc.ParseUUID("comment_id", req.Msg.GetCommentId())
	if err != nil {
		return nil, err
	}
	c, err := h.account(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := h.writes.LikeComment(ctx, c, id); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.LikeCommentResponse{}), nil
}

func (h *App) UnlikeComment(ctx context.Context, req *connect.Request[pb.UnlikeCommentRequest]) (*connect.Response[pb.UnlikeCommentResponse], error) {
	id, err := rpc.ParseUUID("comment_id", req.Msg.GetCommentId())
	if err != nil {
		return nil, err
	}
	c, err := h.account(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := h.writes.UnlikeComment(ctx, c, id); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.UnlikeCommentResponse{}), nil
}

func (h *App) CreateComment(ctx context.Context, req *connect.Request[pb.CreateCommentRequest]) (*connect.Response[pb.CreateCommentResponse], error) {
	msg := req.Msg
	postID, err := rpc.ParseUUID("post_id", msg.GetPostId())
	if err != nil {
		return nil, err
	}
	parentID, err := optionalUUID("parent_id", msg.ParentId)
	if err != nil {
		return nil, err
	}
	replyToID, err := optionalUUID("reply_to_id", msg.ReplyToId)
	if err != nil {
		return nil, err
	}
	reqID, err := rpc.ParseRequestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	c, err := h.account(ctx)
	if err != nil {
		return nil, err
	}
	created, err := h.writes.CreateComment(ctx, c, social.CommentInput{PostID: postID, Body: msg.GetBody(), ParentID: parentID, ReplyToID: replyToID, RequestID: reqID})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, createPaths)
	}
	comments, err := h.toComments(ctx, c, created.StoreID, []social.Comment{created})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.CreateCommentResponse{Comment: comments[0]}), nil
}

func (h *App) UpdateComment(ctx context.Context, req *connect.Request[pb.UpdateCommentRequest]) (*connect.Response[pb.UpdateCommentResponse], error) {
	msg := req.Msg.GetComment()
	id, version, body, err := bodyUpdate(uitext.LocaleFrom(ctx), "comment", msg, req.Msg.GetUpdateMask(), msg.GetId(), msg.GetEtag(), msg.GetBody())
	if err != nil {
		return nil, err
	}
	c, err := h.account(ctx)
	if err != nil {
		return nil, err
	}
	updated, err := h.writes.UpdateComment(ctx, c, id, version, body)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, updateCommentPaths)
	}
	comments, err := h.toComments(ctx, c, updated.StoreID, []social.Comment{updated})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.UpdateCommentResponse{Comment: comments[0]}), nil
}

func (h *App) DeleteComment(ctx context.Context, req *connect.Request[pb.DeleteCommentRequest]) (*connect.Response[pb.DeleteCommentResponse], error) {
	id, err := rpc.ParseUUID("comment_id", req.Msg.GetCommentId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.VersionFromEtag(req.Msg.GetEtag())
	if err != nil {
		return nil, err
	}
	c, err := h.account(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.writes.DeleteComment(ctx, c, id, version); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.DeleteCommentResponse{}), nil
}

func (h *App) CreateForumEntry(ctx context.Context, req *connect.Request[pb.CreateForumEntryRequest]) (*connect.Response[pb.CreateForumEntryResponse], error) {
	msg := req.Msg
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	parentID, err := optionalUUID("parent_id", msg.ParentId)
	if err != nil {
		return nil, err
	}
	replyToID, err := optionalUUID("reply_to_id", msg.ReplyToId)
	if err != nil {
		return nil, err
	}
	reqID, err := rpc.ParseRequestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	c, err := h.account(ctx)
	if err != nil {
		return nil, err
	}
	created, err := h.writes.CreateForumEntry(ctx, c, social.ForumInput{StoreID: storeID, Body: msg.GetBody(), ParentID: parentID, ReplyToID: replyToID, RequestID: reqID})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, createPaths)
	}
	viewer, err := h.forumPageState(ctx, c, storeID, []social.ForumEntry{created}, created.Readable)
	if err != nil {
		return nil, err
	}
	entries, err := h.toForumEntries(c, viewer, []social.ForumEntry{created})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.CreateForumEntryResponse{Entry: entries[0]}), nil
}

func (h *App) UpdateForumEntry(ctx context.Context, req *connect.Request[pb.UpdateForumEntryRequest]) (*connect.Response[pb.UpdateForumEntryResponse], error) {
	msg := req.Msg.GetEntry()
	id, version, body, err := bodyUpdate(uitext.LocaleFrom(ctx), "entry", msg, req.Msg.GetUpdateMask(), msg.GetId(), msg.GetEtag(), msg.GetBody())
	if err != nil {
		return nil, err
	}
	c, err := h.account(ctx)
	if err != nil {
		return nil, err
	}
	updated, err := h.writes.UpdateForumEntry(ctx, c, id, version, body)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, updateEntryPaths)
	}
	viewer, err := h.forumPageState(ctx, c, updated.StoreID, []social.ForumEntry{updated}, updated.Readable)
	if err != nil {
		return nil, err
	}
	entries, err := h.toForumEntries(c, viewer, []social.ForumEntry{updated})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.UpdateForumEntryResponse{Entry: entries[0]}), nil
}

func (h *App) DeleteForumEntry(ctx context.Context, req *connect.Request[pb.DeleteForumEntryRequest]) (*connect.Response[pb.DeleteForumEntryResponse], error) {
	id, err := rpc.ParseUUID("entry_id", req.Msg.GetEntryId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.VersionFromEtag(req.Msg.GetEtag())
	if err != nil {
		return nil, err
	}
	c, err := h.account(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.writes.DeleteForumEntry(ctx, c, id, version); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.DeleteForumEntryResponse{}), nil
}
