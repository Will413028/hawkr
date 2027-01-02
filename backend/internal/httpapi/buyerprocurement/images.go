package buyerprocurement

import (
	"context"
	"fmt"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/procurementwire"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (h *App) fillReferenceImages(ctx context.Context, buyerID ids.BuyerID, slots *pb.Slots) error {
	if len(slots.GetReferenceImages()) == 0 {
		return nil
	}
	imageIDs := make([]ids.ReferenceImageID, len(slots.ReferenceImages))
	for i, image := range slots.ReferenceImages {
		id, err := ids.Parse[ids.ReferenceImageID](image.GetReferenceImageId())
		if err != nil {
			return fmt.Errorf("buyerprocurement：參考圖 ID %q 不合法：%w", image.GetReferenceImageId(), err)
		}
		imageIDs[i] = id
	}
	refs, err := h.m.ReferenceImages(ctx, buyerID, imageIDs)
	if err != nil {
		return err
	}
	slots.ReferenceImages = procurementwire.ReferenceImages(refs, h.images)
	return nil
}

func (h *App) turnResult(ctx context.Context, buyerID ids.BuyerID, raw []byte) (*pb.TurnResult, error) {
	out, err := turnResultToProto(raw)
	if err != nil {
		return nil, err
	}
	if err := h.fillReferenceImages(ctx, buyerID, out.GetSlots()); err != nil {
		return nil, err
	}
	return out, nil
}

func referenceImageInputs(list *pb.ReferenceImageList) (*[]procurement.ReferenceImageInput, error) {
	if list == nil {
		return nil, nil
	}
	out := make([]procurement.ReferenceImageInput, len(list.GetImages()))
	for i, image := range list.GetImages() {
		switch source := image.GetSource().(type) {
		case *pb.ReferenceImageInput_ReferenceImageId:
			id, err := rpc.ParseEntityUUID[ids.ReferenceImageID](fmt.Sprintf("reference_images.images[%d].reference_image_id", i), source.ReferenceImageId)
			if err != nil {
				return nil, err
			}
			out[i].ID = id
		case *pb.ReferenceImageInput_StagedToken:
			out[i].StagedToken = source.StagedToken
		}
	}
	return &out, nil
}
