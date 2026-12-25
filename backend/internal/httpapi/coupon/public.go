package coupon

import (
	"context"
	"fmt"
	"log/slog"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/coupon/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/coupon/v1alpha1/couponv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
)

type Public struct{ app *App }

var _ couponv1alpha1connect.CouponPublicServiceHandler = (*Public)(nil)

func NewPublic(m Module, buyers Buyers, stores Stores, spending Spending, images rpc.Images, log *slog.Logger) (*Public, error) {
	switch {
	case log == nil:
		return nil, fmt.Errorf("httpapi/coupon：需要 logger")
	case m == nil:
		return nil, fmt.Errorf("httpapi/coupon：需要 coupon 模組")
	case buyers == nil:
		return nil, fmt.Errorf("httpapi/coupon：需要 Buyers")
	case stores == nil:
		return nil, fmt.Errorf("httpapi/coupon：需要 Stores")
	case spending == nil:
		return nil, fmt.Errorf("httpapi/coupon：需要 Spending")
	}
	return &Public{app: &App{module: m, buyers: buyers, stores: stores, spending: spending, images: images, log: log, reasonOf: coupon.ReasonOf}}, nil
}

func (h *Public) viewerBuyerID(ctx context.Context) (int64, error) {
	if p, ok := rpc.PrincipalFrom(ctx); !ok || p.Kind != identity.PrincipalAccount {
		return 0, nil
	}
	return h.app.buyerID(ctx)
}

func (h *Public) ListClaimableCampaigns(ctx context.Context, req *connect.Request[pb.ListClaimableCampaignsRequest]) (*connect.Response[pb.ListClaimableCampaignsResponse], error) {
	msg := req.Msg
	const procedure = couponv1alpha1connect.CouponPublicServiceListClaimableCampaignsProcedure
	size, err := pageSize(msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	in := coupon.ClaimableInput{Size: size}
	storeKey := ""
	if msg.StoreId != nil {
		if in.StoreID, err = rpc.ParseID("store_id", msg.GetStoreId()); err != nil {
			return nil, err
		}
		storeKey = rpc.FormatID(in.StoreID)
	}
	if in.BuyerID, err = h.viewerBuyerID(ctx); err != nil {
		return nil, err
	}
	viewerKey := ""
	if in.BuyerID > 0 {
		viewerKey = rpc.FormatID(in.BuyerID)
	}
	scope := rpc.FilterScope(procedure, viewerKey, storeKey)
	if in.After, err = decodeCursor(scope, msg.GetPageToken()); err != nil {
		return nil, err
	}
	if in.BuyerID > 0 {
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
	return connect.NewResponse(&pb.ListClaimableCampaignsResponse{Campaigns: out, NextPageToken: nextToken(scope, page.Next)}), nil
}
