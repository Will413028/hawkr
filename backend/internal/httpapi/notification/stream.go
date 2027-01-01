package notification

import (
	"context"
	"errors"
	"fmt"
	"time"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/notification/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const streamLifetime = 15 * time.Minute

func (h *App) WatchNotifications(ctx context.Context, req *connect.Request[pb.WatchNotificationsRequest], st *connect.ServerStream[pb.WatchNotificationsResponse]) error {
	r, err := h.recipient(ctx, req.Msg.GetAudience())
	if err != nil {
		return err
	}
	params := notification.WatchParams{AccountID: r.AccountID, Audience: r.Audience, StoreID: r.StoreID}
	sub, err := h.notifications.Watch(ctx, params)
	if err != nil {
		return classifyEnd(uitext.LocaleFrom(ctx), err)
	}
	defer sub.Close()
	ctx, cancel := context.WithTimeout(ctx, h.lifetime())
	defer cancel()
	for {
		ev, err := sub.Next(ctx)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
				return nil
			}
			return classifyEnd(uitext.LocaleFrom(ctx), err)
		}
		out, err := toResponse(ev)
		if err != nil {
			return err
		}
		if err := st.Send(out); err != nil {
			return err
		}
	}
}

func classifyEnd(l uitext.Locale, err error) error {
	if errors.Is(err, notification.ErrClosed) {
		return rpc.PlannedEnd(apperr.WithCause(apperr.ForUser(apperr.KindUnavailable, text.CommonServerRestarting(l)), err))
	}
	return err
}

func toResponse(ev notification.StreamEvent) (*pb.WatchNotificationsResponse, error) {
	if ev.Inbox != nil {
		in := &pb.InboxSignal{UnreadCount: ev.Inbox.UnreadCount}
		if ev.Inbox.LatestItemID != nil {
			id := ev.Inbox.LatestItemID.String()
			in.LatestInboxItemId = &id
		}
		for _, id := range ev.Inbox.NewItemIDs {
			in.NewInboxItemIds = append(in.NewInboxItemIds, id.String())
		}
		in.NewItemsTruncated = ev.Inbox.NewItemsTruncated
		for _, h := range ev.Inbox.Hints {
			hint, err := hintToProto(h)
			if err != nil {
				return nil, err
			}
			in.StateRefreshHints = append(in.StateRefreshHints, hint)
		}
		return &pb.WatchNotificationsResponse{Event: &pb.WatchNotificationsResponse_Inbox{Inbox: in}}, nil
	}
	var change pb.SellerWorkspaceChange
	switch ev.Workspace {
	case notification.SellerOrderChanged:
		change = pb.SellerWorkspaceChange_SELLER_WORKSPACE_CHANGE_ORDER
	default:
		return nil, fmt.Errorf("httpapi/notification：不認得的賣家工作區變更 %d", int(ev.Workspace))
	}
	return &pb.WatchNotificationsResponse{Event: &pb.WatchNotificationsResponse_SellerWorkspace{SellerWorkspace: &pb.SellerWorkspaceSignal{Change: change}}}, nil
}

func hintToProto(h notification.StateHint) (pb.StateRefreshHint, error) {
	switch h {
	case notification.StateHintOrder:
		return pb.StateRefreshHint_STATE_REFRESH_HINT_ORDER, nil
	case notification.StateHintAfterSale:
		return pb.StateRefreshHint_STATE_REFRESH_HINT_AFTER_SALE, nil
	case notification.StateHintSellerStatus:
		return pb.StateRefreshHint_STATE_REFRESH_HINT_SELLER_STATUS, nil
	case notification.StateHintNone:
	}
	return 0, fmt.Errorf("httpapi/notification：不認得的狀態重讀提示 %q", h)
}
