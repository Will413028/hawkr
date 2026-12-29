package moderation

import (
	"context"

	"connectrpc.com/connect"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
)

var takedownImagesPaths = rpc.FieldPaths{"Content": "content"}

func (h *Admin) GetTakedownImages(ctx context.Context, req *connect.Request[adminpb.GetTakedownImagesRequest]) (*connect.Response[adminpb.GetTakedownImagesResponse], error) {
	if _, err := rpc.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	id, err := rpc.ParseUUID("content.id", req.Msg.GetContent().GetId())
	if err != nil {
		return nil, err
	}
	content, err := h.sanctions.TakedownImages(ctx, contentkind.ContentRef{Kind: rpc.EnumFromProto[contentkind.Kind](req.Msg.GetContent().GetKind()), ID: id})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, takedownImagesPaths)
	}
	out := &adminpb.GetTakedownImagesResponse{ContentIdentity: content.Identity}
	for _, image := range content.Images {
		if err := rpc.ObjectKey(image.ObjectKey); err != nil {
			return nil, err
		}
		out.Images = append(out.Images, &adminpb.TakedownImage{
			OriginalAssetId: image.AssetID.String(), Image: h.images.Image(image.ObjectKey), Alt: image.Alt, RepostDetectable: image.RepostDetectable,
		})
	}
	return connect.NewResponse(out), nil
}

func imageChoice(field string, selection *adminpb.ViolatingImageSelection) (*moderation.ImageChoice, error) {
	switch choice := selection.GetChoice().(type) {
	case *adminpb.ViolatingImageSelection_None:
		return &moderation.ImageChoice{}, nil
	case *adminpb.ViolatingImageSelection_Images:
		field += ".images.original_asset_ids"
		raw := choice.Images.GetOriginalAssetIds()
		if len(raw) == 0 {
			return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "choose at least one image, or none").On(field)
		}
		out := &moderation.ImageChoice{}
		for i, value := range raw {
			id, err := rpc.ParseUUID(apperr.IndexedField(field, i), value)
			if err != nil {
				return nil, err
			}
			out.AssetIDs = append(out.AssetIDs, id)
		}
		return out, nil
	default:
		return nil, nil
	}
}
