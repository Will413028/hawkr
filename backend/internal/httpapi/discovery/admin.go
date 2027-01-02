package discovery

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"connectrpc.com/connect"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/discovery/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/discovery/v1/discoveryv1connect"
	discoverypb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/discovery/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type AdminModule interface {
	HomeLayout(ctx context.Context) (discovery.HomeLayout, error)
	ReplaceHomeLayout(ctx context.Context, actor adminaudit.Actor, expectedVersion int64, blocks []discovery.HomeBlockInput) (discovery.HomeLayout, error)
}

type Admin struct{ m AdminModule }

var _ discoveryv1connect.DiscoveryAdminServiceHandler = (*Admin)(nil)

func NewAdmin(m AdminModule) (*Admin, error) {
	if m == nil {
		return nil, fmt.Errorf("httpapi/discovery：需要 discovery 模組")
	}
	return &Admin{m: m}, nil
}

func (h *Admin) GetHomeLayout(ctx context.Context, _ *connect.Request[adminpb.GetHomeLayoutRequest]) (*connect.Response[adminpb.GetHomeLayoutResponse], error) {
	if _, err := rpc.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	layout, err := h.m.HomeLayout(ctx)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.GetHomeLayoutResponse{Blocks: adminHomeBlocks(layout.Blocks), Etag: rpc.Etag(layout.Version)}), nil
}

func (h *Admin) ReplaceHomeLayout(ctx context.Context, req *connect.Request[adminpb.ReplaceHomeLayoutRequest]) (*connect.Response[adminpb.ReplaceHomeLayoutResponse], error) {
	admin, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(req.Msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	if len(req.Msg.GetBlocks()) > discovery.MaxHomeBlocks {
		return nil, rpc.UserFieldError("blocks", text.DiscoveryBlocksMax(text.DiscoveryBlocksMaxArgs{Max: discovery.MaxHomeBlocks}))
	}
	blocks := make([]discovery.HomeBlockInput, len(req.Msg.GetBlocks()))
	for i, block := range req.Msg.GetBlocks() {
		if block == nil {
			return nil, mapBlockFieldError(fmt.Sprintf("blocks[%d]", i), rpc.DeveloperFieldError(fmt.Sprintf("blocks[%d]", i), "block is required"))
		}
		var collectionID *ids.CollectionID
		if block.CollectionId != nil {
			path := fmt.Sprintf("blocks[%d].collection_id", i)
			id, err := rpc.ParseEntityUUID[ids.CollectionID](path, block.GetCollectionId())
			if err != nil {
				return nil, mapBlockFieldError(path, err)
			}
			collectionID = &id
		}
		blocks[i] = discovery.HomeBlockInput{
			Kind: rpc.EnumFromProto[discovery.HomeBlockKind](block.GetKind()), CollectionID: collectionID,
			TitleZhTW: block.GetTitleZhTw(), TitleEn: block.GetTitleEn(), IntroZhTW: block.GetIntroZhTw(), IntroEn: block.GetIntroEn(),
		}
	}
	layout, err := h.m.ReplaceHomeLayout(ctx, adminaudit.Actor{AdminID: admin, Action: req.Spec().Procedure}, version, blocks)
	if err != nil {
		var input *discovery.LayoutInputError
		if errors.As(err, &input) {
			path := input.Field
			if input.Index >= 0 {
				path = fmt.Sprintf("blocks[%d].%s", input.Index, input.Field)
			}
			return nil, mapBlockFieldError(path, rpc.UserFieldError(path, layoutSentence(input.Problem)))
		}
		if errors.Is(err, discovery.ErrHomeLayoutVersionConflict) {
			return nil, apperr.DeveloperOnly(apperr.KindVersionConflict, "the home block was modified")
		}
		return nil, err
	}
	return connect.NewResponse(&adminpb.ReplaceHomeLayoutResponse{Blocks: adminHomeBlocks(layout.Blocks), Etag: rpc.Etag(layout.Version)}), nil
}

func layoutSentence(p discovery.LayoutProblem) uitext.Message {
	switch p {
	case discovery.LayoutTooManyBlocks:
		return text.DiscoveryBlocksMax(text.DiscoveryBlocksMaxArgs{Max: discovery.MaxHomeBlocks})
	case discovery.LayoutKindInvalid:
		return text.DiscoveryBlockKindInvalid()
	case discovery.LayoutCollectionRequired:
		return text.DiscoveryCollectionRequired()
	case discovery.LayoutCollectionNotFound:
		return text.DiscoveryCollectionNotFound()
	case discovery.LayoutCollectionNotAllowed:
		return text.DiscoveryCollectionNotAllowed()
	case discovery.LayoutTitleRequired:
		return text.DiscoveryTitleRequired()
	case discovery.LayoutTextTooLong:
		return text.DiscoveryTextTooLong(text.DiscoveryTextTooLongArgs{Max: discovery.MaxHomeBlockTextRunes})
	}
	panic("httpapi/discovery: unknown layout problem " + string(p))
}

func mapBlockFieldError(path string, err error) error {
	index := strings.IndexByte(path, '[')
	if index < 0 {
		return err
	}
	close := strings.IndexByte(path[index:], ']')
	if close < 0 {
		return err
	}
	close += index
	pattern := path[:index] + "[]" + path[close+1:]
	return rpc.WithFieldPaths(err, rpc.FieldPaths{pattern: pattern})
}

func adminHomeBlocks(blocks []discovery.HomeBlock) []*adminpb.HomeBlock {
	out := make([]*adminpb.HomeBlock, len(blocks))
	for i, block := range blocks {
		item := &adminpb.HomeBlock{
			Position: block.Position, Kind: rpc.EnumToProto[discoverypb.HomeBlockKind](block.Kind),
			TitleZhTw: block.TitleZhTW, TitleEn: block.TitleEn, IntroZhTw: block.IntroZhTW, IntroEn: block.IntroEn,
		}
		if block.CollectionID != nil {
			id := block.CollectionID.String()
			item.CollectionId = &id
		}
		out[i] = item
	}
	return out
}
