package moderation

import (
	"context"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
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
	prints := make([]contentaction.ImagePrint, len(content.Images))
	for i, image := range content.Images {
		prints[i] = contentaction.ImagePrint{AssetID: image.AssetID, Fingerprint: image.Fingerprint, Detectable: image.RepostDetectable}
	}
	cleared, err := h.sanctions.PriorClearanceTimes(ctx, content.StoreID, prints)
	if err != nil {
		return nil, err
	}
	out := &adminpb.GetTakedownImagesResponse{ContentIdentity: content.Identity}
	for _, image := range content.Images {
		if err := rpc.ObjectKey(image.ObjectKey); err != nil {
			return nil, err
		}
		item := &adminpb.TakedownImage{
			OriginalAssetId: image.AssetID.String(), Image: h.images.Image(image.ObjectKey), Alt: image.Alt, RepostDetectable: image.RepostDetectable,
		}
		if at, ok := cleared[image.AssetID]; ok {
			item.PreviousClearanceTime = timestamppb.New(at)
		}
		out.Images = append(out.Images, item)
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
			id, err := rpc.ParseEntityUUID[ids.AssetID](apperr.IndexedField(field, i), value)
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
