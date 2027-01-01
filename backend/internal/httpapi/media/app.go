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
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Uploads interface {
	BeginUpload(ctx context.Context, uploader media.Uploader, in media.BeginInput) (media.BeginResult, error)
	CompleteUpload(ctx context.Context, uploader media.Uploader, token string) error
	GetUpload(ctx context.Context, uploader media.Uploader, token string) (media.UploadStatus, error)
	BeginSecureUpload(ctx context.Context, uploader media.Uploader, size int64) (media.SecureBeginResult, error)
}

var mediaUploadMethod = moddelegation.DelegatedMethod{
	Capability: moddelegation.CapabilityMediaUpload,
	Action:     moddelegation.AuditMediaUpload,
	Resource:   moddelegation.ResourceMedia,
}

var DelegatedDeclaration = httpdelegation.Declaration{
	Service: pb.File_hawkr_media_v1alpha1_media_proto.Services().ByName("MediaAppService"),
	Methods: map[string]moddelegation.DelegatedMethod{
		mediav1alpha1connect.MediaAppServiceBeginUploadProcedure:    mediaUploadMethod,
		mediav1alpha1connect.MediaAppServiceCompleteUploadProcedure: mediaUploadMethod,
		mediav1alpha1connect.MediaAppServiceGetUploadProcedure:      mediaUploadMethod,
	},
	NotDelegable: map[string]string{
		mediav1alpha1connect.MediaAppServiceBeginSecureUploadProcedure: "secure uploads carry identity and appeal documents, which a delegated operator never handles",
	},
}

type App struct {
	uploads Uploads
	caller  rpc.Caller
	runner  httpdelegation.ReadRunner
	log     *slog.Logger
}

var _ mediav1alpha1connect.MediaAppServiceHandler = (*App)(nil)

func NewApp(m *media.Module, caller rpc.Caller, runner httpdelegation.ReadRunner, log *slog.Logger) *App {
	if m == nil {
		return newApp(nil, caller, runner, log)
	}
	return newApp(m, caller, runner, log)
}

func newApp(uploads Uploads, caller rpc.Caller, runner httpdelegation.ReadRunner, log *slog.Logger) *App {
	required.Deps("media.newApp", map[string]bool{"Logger": log == nil})
	return &App{uploads: uploads, caller: caller, runner: runner, log: log}
}

func (h *App) withUploader(ctx context.Context, fn func(ctx context.Context, u media.Uploader, uploads Uploads) error) error {
	if c, err := httpdelegation.CallerFrom(ctx); err == nil {
		return httpdelegation.Read(ctx, h.runner, c, "", func(ctx context.Context, st seller.Store) error {
			if h.uploads == nil {
				return rpc.DeveloperError(connect.CodeUnavailable, "the media module is not wired")
			}
			return fn(ctx, media.Uploader{AdminID: c.Session.Actor.AdminID, Store: st.StoreID}, h.uploads)
		})
	}
	p, err := h.caller.Account(ctx)
	if err != nil {
		return err
	}
	if h.uploads == nil {
		return rpc.DeveloperError(connect.CodeUnavailable, "the media module is not wired")
	}
	return fn(ctx, media.Uploader{AccountID: p.AccountID}, h.uploads)
}

func (h *App) BeginUpload(ctx context.Context, req *connect.Request[pb.BeginUploadRequest]) (*connect.Response[pb.BeginUploadResponse], error) {
	var res media.BeginResult
	err := h.withUploader(ctx, func(ctx context.Context, u media.Uploader, uploads Uploads) error {
		var err error
		res, err = uploads.BeginUpload(ctx, u, media.BeginInput{Size: req.Msg.GetSize(), ContentType: req.Msg.GetContentType(), MD5: req.Msg.GetMd5()})
		return err
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.BeginUploadResponse{
		StagedToken:   res.Token,
		UploadUrl:     res.URL,
		UploadHeaders: res.Headers,
		ExpireTime:    timestamppb.New(res.ExpiresAt),
	}), nil
}

func (h *App) CompleteUpload(ctx context.Context, req *connect.Request[pb.CompleteUploadRequest]) (*connect.Response[pb.CompleteUploadResponse], error) {
	err := h.withUploader(ctx, func(ctx context.Context, u media.Uploader, uploads Uploads) error {
		return uploads.CompleteUpload(ctx, u, req.Msg.GetStagedToken())
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.CompleteUploadResponse{}), nil
}

func (h *App) GetUpload(ctx context.Context, req *connect.Request[pb.GetUploadRequest]) (*connect.Response[pb.GetUploadResponse], error) {
	var st media.UploadStatus
	err := h.withUploader(ctx, func(ctx context.Context, u media.Uploader, uploads Uploads) error {
		var err error
		st, err = uploads.GetUpload(ctx, u, req.Msg.GetStagedToken())
		return err
	})
	if err != nil {
		return nil, err
	}
	out := &pb.GetUploadResponse{State: rpc.EnumToProto[pb.UploadState](st.State), ExpireTime: timestamppb.New(st.ExpiresAt)}
	if st.RejectReason != "" {
		r := rpc.EnumToProto[pb.RejectReason](st.RejectReason)
		out.RejectReason = &r
	}
	return connect.NewResponse(out), nil
}

func (h *App) BeginSecureUpload(ctx context.Context, req *connect.Request[pb.BeginSecureUploadRequest]) (*connect.Response[pb.BeginSecureUploadResponse], error) {
	var res media.SecureBeginResult
	err := h.withUploader(ctx, func(ctx context.Context, u media.Uploader, uploads Uploads) error {
		var err error
		res, err = uploads.BeginSecureUpload(ctx, u, req.Msg.GetSize())
		return err
	})
	if errors.Is(err, media.ErrNoKeyring) {
		h.log.ErrorContext(ctx, "media.keyring_missing", "error", err)
		return nil, apperr.ForUser(apperr.KindUnavailable, text.CommonServiceUnavailable(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.BeginSecureUploadResponse{
		StagedToken: res.Token,
		ChunkSize:   int32(res.ChunkSize),  //nolint:gosec // SecureChunkSize 是 4 MiB
		ChunkCount:  int32(res.ChunkCount), //nolint:gosec // 段總數最多 MaxSecureUploadSize / SecureChunkSize
		ExpireTime:  timestamppb.New(res.ExpiresAt),
	}), nil
}
