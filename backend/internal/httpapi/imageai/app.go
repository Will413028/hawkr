package imageai

import (
	"context"
	"log/slog"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/imageai/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/imageai/v1/imageaiv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

type Module interface {
	Transform(ctx context.Context, in imageai.TransformInput) (imageai.TransformOutput, error)
	ListStyles(ctx context.Context, category imageai.StyleCategory) (imageai.StyleList, error)
	CurrentUsage(ctx context.Context, storeID ids.StoreID) (imageai.Usage, error)
}

type App struct {
	m      Module
	caller rpc.Caller
	images rpc.Images
	log    *slog.Logger
}

var _ imageaiv1connect.ImageAiAppServiceHandler = (*App)(nil)

func NewApp(m Module, caller rpc.Caller, images rpc.Images, log *slog.Logger) *App {
	required.Deps("imageai.NewApp", map[string]bool{"Logger": log == nil})
	return &App{m: m, caller: caller, images: images, log: log}
}

var (
	transformPaths = rpc.FieldPaths{"Image": "image_data", "MimeType": "mime_type", "Prompt": "prompt"}
	listPaths      = rpc.FieldPaths{"Category": "category"}
)

func (h *App) store(ctx context.Context) (ids.StoreID, error) {
	st, err := h.caller.Store(ctx)
	if err != nil {
		if apperr.KindOf(err) == apperr.KindNotFound {
			return ids.StoreID{}, rpc.CommonFailure(ctx, connect.CodePermissionDenied)
		}
		return ids.StoreID{}, err
	}
	return st.StoreID, nil
}

func (h *App) TransformImage(ctx context.Context, req *connect.Request[pb.TransformImageRequest]) (*connect.Response[pb.TransformImageResponse], error) {
	storeID, err := h.store(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	out, err := h.m.Transform(ctx, imageai.TransformInput{
		StoreID: storeID, Image: msg.GetImageData(), MimeType: msg.GetMimeType(), Prompt: msg.GetPrompt(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, transformPaths)
	}
	return connect.NewResponse(&pb.TransformImageResponse{
		ImageData: out.Image, MimeType: out.MimeType, WeeklyUsage: out.Usage.Used, WeeklyLimit: out.Usage.Limit,
	}), nil
}

func (h *App) ListAiStyles(ctx context.Context, req *connect.Request[pb.ListAiStylesRequest]) (*connect.Response[pb.ListAiStylesResponse], error) {
	storeID, err := h.store(ctx)
	if err != nil {
		return nil, err
	}
	category := imageai.CategoryProduct
	if req.Msg.Category != nil {
		category = rpc.EnumFromProto[imageai.StyleCategory](req.Msg.GetCategory())
	}
	list, err := h.m.ListStyles(ctx, category)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, listPaths)
	}
	usage, err := h.m.CurrentUsage(ctx, storeID)
	if err != nil {
		return nil, err
	}
	styles := make([]*pb.AiStyle, 0, len(list.Styles))
	for _, s := range list.Styles {
		if err := rpc.ObjectKey(s.ThumbnailKey); err != nil {
			return nil, err
		}
		styles = append(styles, &pb.AiStyle{
			Id: s.ID.String(), Name: s.Name, Label: s.Label, Prompt: s.Prompt,
			Thumbnail: h.images.Image(s.ThumbnailKey), DisplayOrder: s.DisplayOrder,
		})
	}
	return connect.NewResponse(&pb.ListAiStylesResponse{
		DefaultPrompt: list.DefaultPrompt, WeeklyUsage: usage.Used, WeeklyLimit: usage.Limit, Styles: styles,
	}), nil
}
