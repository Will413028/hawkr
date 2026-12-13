package media

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/media/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/media/v1alpha1/mediav1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

var mediaUploadMethod = moddelegation.DelegatedMethod{
	Capability: moddelegation.CapabilityMediaUpload,
	Action:     moddelegation.AuditMediaUpload,
	Resource:   moddelegation.ResourceMedia,
}

var DelegatedDeclaration = httpdelegation.Declaration{
	Service: pb.File_hawkr_media_v1alpha1_media_proto.Services().ByName("MediaDelegatedService"),
	Methods: map[string]moddelegation.DelegatedMethod{
		mediav1alpha1connect.MediaDelegatedServiceBeginSecureUploadProcedure: mediaUploadMethod,
		mediav1alpha1connect.MediaDelegatedServiceBeginUploadProcedure:       mediaUploadMethod,
		mediav1alpha1connect.MediaDelegatedServiceCompleteUploadProcedure:    mediaUploadMethod,
		mediav1alpha1connect.MediaDelegatedServiceGetUploadProcedure:         mediaUploadMethod,
	},
}

type DelegationReader interface {
	DelegatedRead(ctx context.Context, c moddelegation.DelegatedCaller, resourceID string, read func(ctx context.Context, st seller.Store) error) error
}

type DelegatedUploads interface {
	BeginUpload(ctx context.Context, uploader media.Uploader, in media.BeginInput) (media.BeginResult, error)
	CompleteUpload(ctx context.Context, uploader media.Uploader, token string) error
	GetUpload(ctx context.Context, uploader media.Uploader, token string) (media.UploadStatus, error)
	BeginSecureUpload(ctx context.Context, uploader media.Uploader, size int64) (media.SecureBeginResult, error)
}

type Delegated struct {
	runner  DelegationReader
	uploads DelegatedUploads
	log     *slog.Logger
}

var _ mediav1alpha1connect.MediaDelegatedServiceHandler = (*Delegated)(nil)

func NewDelegated(runner DelegationReader, uploads DelegatedUploads, log *slog.Logger) *Delegated {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Delegated{runner: runner, uploads: uploads, log: log}
}

func (h *Delegated) BeginSecureUpload(ctx context.Context, req *connect.Request[pb.MediaDelegatedServiceBeginSecureUploadRequest]) (*connect.Response[pb.MediaDelegatedServiceBeginSecureUploadResponse], error) {
	c, err := httpdelegation.CallerFrom(ctx)
	if err != nil {
		return nil, err
	}
	var res media.SecureBeginResult
	err = h.runner.DelegatedRead(ctx, c, "", func(ctx context.Context, st seller.Store) error {
		if h.uploads == nil {
			return rpc.Error(connect.CodeUnavailable, "media 模組尚未接上")
		}
		var err error
		res, err = h.uploads.BeginSecureUpload(ctx, media.Uploader{ID: c.Session.Actor.AdminID, Admin: true, Store: st.StoreID}, req.Msg.GetSize())
		return err
	})
	if errors.Is(err, media.ErrNoKeyring) {
		h.log.ErrorContext(ctx, "media：機敏上傳需要 KEK 但模組沒有設定", "error", err)
		return nil, apperr.Unavailable("服務暫時無法使用")
	}
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.MediaDelegatedServiceBeginSecureUploadResponse{
		StagedToken: res.Token,
		ChunkSize:   int32(res.ChunkSize),  //nolint:gosec // SecureChunkSize 是 4 MiB
		ChunkCount:  int32(res.ChunkCount), //nolint:gosec // 段總數最多 MaxSecureUploadSize / SecureChunkSize
		ExpireTime:  timestamppb.New(res.ExpiresAt),
	}), nil
}

func (h *Delegated) withUploader(ctx context.Context, fn func(ctx context.Context, u media.Uploader) error) error {
	c, err := httpdelegation.CallerFrom(ctx)
	if err != nil {
		return err
	}
	return h.runner.DelegatedRead(ctx, c, "", func(ctx context.Context, st seller.Store) error {
		if h.uploads == nil {
			return rpc.Error(connect.CodeUnavailable, "media 模組尚未接上")
		}
		return fn(ctx, media.Uploader{ID: c.Session.Actor.AdminID, Admin: true, Store: st.StoreID})
	})
}

func (h *Delegated) BeginUpload(ctx context.Context, req *connect.Request[pb.MediaDelegatedServiceBeginUploadRequest]) (*connect.Response[pb.MediaDelegatedServiceBeginUploadResponse], error) {
	var res media.BeginResult
	err := h.withUploader(ctx, func(ctx context.Context, u media.Uploader) error {
		var err error
		res, err = h.uploads.BeginUpload(ctx, u, media.BeginInput{Size: req.Msg.GetSize(), ContentType: req.Msg.GetContentType(), MD5: req.Msg.GetMd5()})
		return err
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.MediaDelegatedServiceBeginUploadResponse{
		StagedToken:   res.Token,
		UploadUrl:     res.URL,
		UploadHeaders: res.Headers,
		ExpireTime:    timestamppb.New(res.ExpiresAt),
	}), nil
}

func (h *Delegated) CompleteUpload(ctx context.Context, req *connect.Request[pb.MediaDelegatedServiceCompleteUploadRequest]) (*connect.Response[pb.MediaDelegatedServiceCompleteUploadResponse], error) {
	err := h.withUploader(ctx, func(ctx context.Context, u media.Uploader) error {
		return h.uploads.CompleteUpload(ctx, u, req.Msg.GetStagedToken())
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.MediaDelegatedServiceCompleteUploadResponse{}), nil
}

func (h *Delegated) GetUpload(ctx context.Context, req *connect.Request[pb.MediaDelegatedServiceGetUploadRequest]) (*connect.Response[pb.MediaDelegatedServiceGetUploadResponse], error) {
	var st media.UploadStatus
	err := h.withUploader(ctx, func(ctx context.Context, u media.Uploader) error {
		var err error
		st, err = h.uploads.GetUpload(ctx, u, req.Msg.GetStagedToken())
		return err
	})
	if err != nil {
		return nil, err
	}
	out := &pb.MediaDelegatedServiceGetUploadResponse{State: rpc.EnumToProto[pb.UploadState](st.State), ExpireTime: timestamppb.New(st.ExpiresAt)}
	if st.RejectReason != "" {
		r := rpc.EnumToProto[pb.RejectReason](st.RejectReason)
		out.RejectReason = &r
	}
	return connect.NewResponse(out), nil
}
