package social

import (
	"context"
	"fmt"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/social/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/social/v1alpha1/socialv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
)

type AdminPosts interface {
	ListAdminPosts(ctx context.Context, f social.AdminPostFilter, after *social.CreatedPostCursor, size int32) (social.CreatedPostPage, error)
}

type OpenReportCounts interface {
	OpenReportCounts(ctx context.Context, postIDs []uuid.UUID) (map[uuid.UUID]int64, error)
}

type Admin struct {
	posts   AdminPosts
	reports OpenReportCounts
	images  rpc.Images
}

var _ socialv1alpha1connect.SocialAdminServiceHandler = (*Admin)(nil)

func NewAdmin(posts AdminPosts, reports OpenReportCounts, images rpc.Images) (*Admin, error) {
	if posts == nil || reports == nil {
		return nil, fmt.Errorf("httpapi/social：SocialAdminService 需要貼文與檢舉數的來源")
	}
	if images.IsZero() {
		return nil, fmt.Errorf("httpapi/social：SocialAdminService 需要媒體網域")
	}
	return &Admin{posts: posts, reports: reports, images: images}, nil
}

func (h *Admin) ListPosts(ctx context.Context, req *connect.Request[adminpb.ListPostsRequest]) (*connect.Response[adminpb.ListPostsResponse], error) {
	msg := req.Msg
	filter := social.AdminPostFilter{TakenDown: msg.GetTakenDownOnly()}
	scope := rpc.FilterScope(socialv1alpha1connect.SocialAdminServiceListPostsProcedure, fmt.Sprint(filter.TakenDown))
	after, err := rpc.ValidCursor[createdPostCursor](scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	var cur *social.CreatedPostCursor
	if after != nil {
		cur = &social.CreatedPostCursor{CreatedAt: after.CreatedAt, ID: after.ID}
	}
	page, err := h.posts.ListAdminPosts(ctx, filter, cur, msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(page.Posts))
	for i, p := range page.Posts {
		ids[i] = p.ID
	}
	counts, err := h.reports.OpenReportCounts(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := &adminpb.ListPostsResponse{Posts: make([]*adminpb.AdminPost, len(page.Posts))}
	for i, p := range page.Posts {
		item := &adminpb.AdminPost{
			Id:              p.ID.String(),
			StoreId:         rpc.FormatID(p.StoreID),
			Body:            p.Body,
			UpdateTime:      timestamppb.New(p.UpdatedAt),
			OpenReportCount: counts[p.ID],
		}
		item.Status, item.CreateTime, item.TakedownMeasureId = postState(p)
		if p.PublishedAt != nil {
			item.PublishTime = timestamppb.New(*p.PublishedAt)
		}
		if item.Image, item.ProductId, err = imageAndProduct(h.images, p); err != nil {
			return nil, err
		}
		out.Posts[i] = item
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, createdPostCursor{CreatedAt: page.Next.CreatedAt, ID: page.Next.ID})
	}
	return connect.NewResponse(out), nil
}
