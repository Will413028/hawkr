package social

import (
	"context"

	"connectrpc.com/connect"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1alpha1/socialv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
)

func (h *App) CancelPostSchedule(ctx context.Context, req *connect.Request[pb.CancelPostScheduleRequest]) (*connect.Response[pb.CancelPostScheduleResponse], error) {
	id, err := rpc.ParseUUID("post_id", req.Msg.GetPostId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(req.Msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	requestID, err := httpdelegation.ParseRequestID(req.Msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	out, err := idempotentPostWrite(ctx, h, writeCall{
		procedure: socialv1alpha1connect.SocialAppServiceCancelPostScheduleProcedure, request: req.Msg,
		audit: moddelegation.DelegatedWrite{
			RequestID: requestID, ResourceID: id.String(), Version: &version,
			PayloadHash: moddelegation.DelegatedPayloadHash(moddelegation.AuditPostScheduleCancel, id, version),
		},
	}, func() *pb.CancelPostScheduleResponse { return &pb.CancelPostScheduleResponse{} },
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (writtenPost, error) {
			next, err := h.owner.CancelPostSchedule(ctx, st, id, version, actor)
			return writtenPost{store: st, version: next}, err
		},
		func(_ context.Context, v writtenPost) (*pb.CancelPostScheduleResponse, error) {
			return &pb.CancelPostScheduleResponse{Etag: rpc.Etag(v.version)}, nil
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}
