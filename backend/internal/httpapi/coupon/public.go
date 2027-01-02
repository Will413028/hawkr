package coupon

import (
	"context"
	"fmt"
	"log/slog"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/coupon/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/coupon/v1/couponv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Public struct{ app *App }

var _ couponv1connect.CouponPublicServiceHandler = (*Public)(nil)

func NewPublic(m Module, caller rpc.Caller, stores Stores, spending Spending, images rpc.Images, log *slog.Logger) (*Public, error) {
	switch {
	case log == nil:
		return nil, fmt.Errorf("httpapi/coupon：需要 logger")
	case m == nil:
		return nil, fmt.Errorf("httpapi/coupon：需要 coupon 模組")
	case stores == nil:
		return nil, fmt.Errorf("httpapi/coupon：需要 Stores")
	case spending == nil:
		return nil, fmt.Errorf("httpapi/coupon：需要 Spending")
	}
	return &Public{app: &App{module: m, caller: caller, stores: stores, spending: spending, images: images, log: log, reasonOf: coupon.ReasonOf}}, nil
}

func (h *Public) viewerBuyerID(ctx context.Context) (ids.BuyerID, error) {
	p, ok, err := h.app.caller.Viewer(ctx)
	if err != nil || !ok {
		return ids.BuyerID{}, err
	}
	return h.app.caller.BuyerOf(ctx, p.AccountID)
}

func (h *Public) ListClaimableCampaigns(ctx context.Context, req *connect.Request[pb.ListClaimableCampaignsRequest]) (*connect.Response[pb.ListClaimableCampaignsResponse], error) {
	msg := req.Msg
	const procedure = couponv1connect.CouponPublicServiceListClaimableCampaignsProcedure
	size, err := pageSize(msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	in := coupon.ClaimableInput{Size: size}
	storeKey := ""
	if msg.StoreId != nil {
		if in.StoreID, err = rpc.ParseEntityID[ids.StoreID]("store_id", msg.GetStoreId()); err != nil {
			return nil, err
		}
		storeKey = in.StoreID.String()
	}
	if in.BuyerID, err = h.viewerBuyerID(ctx); err != nil {
		return nil, err
	}
	viewerKey := ""
	if !in.BuyerID.IsZero() {
		viewerKey = in.BuyerID.String()
	}
	scope := rpc.FilterScope(procedure, viewerKey, storeKey)
	if in.After, err = decodeCampaignCursor(scope, msg.GetPageToken()); err != nil {
		return nil, err
	}
	if !in.BuyerID.IsZero() {
		if in.Members, err = h.app.memberStores(ctx, in.BuyerID); err != nil {
			return nil, h.app.failure(err, noFieldPaths)
		}
	}
	page, err := h.app.module.ListClaimable(ctx, in)
	if err != nil {
		return nil, h.app.failure(err, noFieldPaths)
	}
	cards := h.app.storeCards(ctx, campaignStoreIDs(page.Campaigns))
	out := make([]*pb.Campaign, 0, len(page.Campaigns))
	for _, c := range page.Campaigns {
		campaign, err := toCampaign(c, cards)
		if err != nil {
			return nil, err
		}
		out = append(out, campaign)
	}
	return connect.NewResponse(&pb.ListClaimableCampaignsResponse{Campaigns: out, NextPageToken: nextCampaignToken(scope, page.Next)}), nil
}
