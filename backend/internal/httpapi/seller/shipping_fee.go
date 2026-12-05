package seller

import (
	"context"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
)

var shippingFeePaths = rpc.FieldPaths{
	"FlatFee": "settings.flat_fee", "FreeShippingThreshold": "settings.free_shipping_threshold",
	"HandlingDays": "settings.handling_days", "ExpectedVersion": "settings.etag",
}

func toShippingFee(s model.ShippingFeeSettings) *pb.ShippingFeeSettings {
	flatFee := s.Rule.FlatFee
	return &pb.ShippingFeeSettings{
		FlatFee: &flatFee, FreeShippingThreshold: s.Rule.FreeShippingThreshold, HandlingDays: s.Rule.HandlingDays,
		Etag: rpc.Etag(s.Version), CreateTime: timestamppb.New(s.CreatedAt), UpdateTime: timestamppb.New(s.UpdatedAt),
	}
}

func (h *App) GetMyShippingFee(ctx context.Context, _ *connect.Request[pb.GetMyShippingFeeRequest]) (*connect.Response[pb.GetMyShippingFeeResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	settings, err := h.m.ShippingFee(ctx, current.StoreID)
	if err != nil {
		return nil, err
	}
	out := &pb.GetMyShippingFeeResponse{}
	if settings != nil {
		out.Settings = toShippingFee(*settings)
	}
	return connect.NewResponse(out), nil
}

func (h *App) SaveMyShippingFee(ctx context.Context, req *connect.Request[pb.SaveMyShippingFeeRequest]) (*connect.Response[pb.SaveMyShippingFeeResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg.GetSettings()
	if msg == nil {
		return nil, rpc.RequiredField("settings", "settings 必填")
	}
	if msg.FlatFee == nil {
		return nil, rpc.RequiredField("settings.flat_fee", "settings.flat_fee 必填（0 是合法的運費）")
	}
	version, err := rpc.VersionFromEtag(msg.GetEtag())
	if err != nil {
		return nil, err
	}
	saved, err := h.m.SaveShippingFee(ctx, model.SaveShippingFeeInput{
		StoreID: current.StoreID, ExpectedVersion: version,
		Rule: model.ShippingFeeRule{
			FlatFee: msg.GetFlatFee(), FreeShippingThreshold: msg.FreeShippingThreshold, HandlingDays: msg.GetHandlingDays(),
		},
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, shippingFeePaths)
	}
	return connect.NewResponse(&pb.SaveMyShippingFeeResponse{Settings: toShippingFee(saved)}), nil
}
