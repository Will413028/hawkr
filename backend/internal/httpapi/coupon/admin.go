package coupon

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/coupon/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/coupon/v1/couponv1connect"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/coupon/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type AdminModule interface {
	AdminCreateCampaign(ctx context.Context, actor adminaudit.Actor, in coupon.CreateCampaignInput) (coupon.Campaign, error)
	AdminPublishCampaign(ctx context.Context, actor adminaudit.Actor, id ids.CampaignID) error
	AdminEndCampaign(ctx context.Context, actor adminaudit.Actor, in coupon.EndCampaignInput) (coupon.EndCampaignResult, error)
	AdminIssue(ctx context.Context, actor adminaudit.Actor, in coupon.IssueInput) (coupon.IssueResult, error)
	AdminVoidVoucher(ctx context.Context, actor adminaudit.Actor, in coupon.VoidVoucherInput) error
	AdminSetSellerQuota(ctx context.Context, actor adminaudit.Actor, storeID ids.StoreID, maxCount int32) error
	AdminGetSellerQuota(ctx context.Context, storeID ids.StoreID) (int32, error)
	AdminListCampaigns(ctx context.Context, in coupon.AdminListInput) (coupon.AdminCampaignPage, error)
	AdminGetCampaign(ctx context.Context, id ids.CampaignID) (coupon.CampaignDetail, error)
	ListVouchers(ctx context.Context, in coupon.VoucherListInput) (coupon.VoucherPage, error)
}

type Admin struct {
	m        AdminModule
	stores   storeCardSource
	images   rpc.Images
	log      *slog.Logger
	reasonOf func(error) coupon.Reason
}

var _ couponv1connect.CouponAdminServiceHandler = (*Admin)(nil)

func NewAdmin(m AdminModule, stores storeCardSource, images rpc.Images, log *slog.Logger) *Admin {
	return &Admin{m: m, stores: stores, images: images, log: log, reasonOf: coupon.ReasonOf}
}

func (h *Admin) storeCards(ctx context.Context, ids []ids.StoreID) map[ids.StoreID]*commonpb.StoreCard {
	return loadStoreCards(ctx, h.log, h.stores, h.images, ids)
}

var (
	adminCreatePaths = rpc.FieldPaths{
		"Title":             "campaign.title",
		"DiscountAmount":    "campaign.cash.amount",
		"DiscountPercent":   "campaign.percent.percent",
		"MaxDiscountAmount": "campaign.percent.max_amount",
		"DiscountType":      "campaign.cash",
		"ThresholdAmount":   "campaign.threshold_amount",
		"Currency":          "campaign.threshold_amount",
		"TargetType":        "campaign.target_type",
		"StartAt":           "campaign.start_time",
		"EndAt":             "campaign.end_time",
		"TotalLimit":        "campaign.total_issue_limit",
		"TargetBuyers":      "campaign.designated_buyer_ids",
		"TargetBuyers[]":    "campaign.designated_buyer_ids[]",
	}
	adminEndPaths   = rpc.FieldPaths{"Reason": "reason"}
	adminGrantPaths = rpc.FieldPaths{"BuyerIDs": "buyer_ids", "BuyerIDs[]": "buyer_ids[]"}
	adminVoidPaths  = rpc.FieldPaths{"Reason": "reason"}
	adminQuotaPaths = rpc.FieldPaths{"StoreID": "store_id", "MaxCount": "max_active_campaigns"}
	adminListPaths  = rpc.FieldPaths{"StoreID": "issuer.store_id"}
)

func (h *Admin) failure(err error, paths rpc.FieldPaths) error {
	return failure(h.reasonOf, err, paths)
}

func (h *Admin) actor(ctx context.Context, procedure string) (adminaudit.Actor, error) {
	admin, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return adminaudit.Actor{}, err
	}
	return adminaudit.Actor{AdminID: admin, Action: procedure}, nil
}

func (h *Admin) CreateCampaign(ctx context.Context, req *connect.Request[adminpb.CreateCampaignRequest]) (*connect.Response[adminpb.CreateCampaignResponse], error) {
	actor, err := h.actor(ctx, req.Spec().Procedure)
	if err != nil {
		return nil, err
	}
	in := req.Msg.GetCampaign()
	if in == nil {
		return nil, rpc.DeveloperFieldError("campaign", "campaign is required")
	}
	if len(in.GetDesignatedBuyerIds()) > coupon.MaxTargetBuyers {
		return nil, rpc.UserFieldError("campaign.designated_buyer_ids", text.CouponDesignatedMax(uitext.LocaleFrom(ctx), text.CouponDesignatedMaxArgs{Max: coupon.MaxTargetBuyers}))
	}
	buyers, err := parseBuyerIDs(in.GetDesignatedBuyerIds())
	if err != nil {
		return nil, err
	}
	spec, currency, err := adminSpecOf(ctx, in)
	if err != nil {
		return nil, err
	}
	create := coupon.CreateCampaignInput{
		CampaignSpec: spec, Currency: currency, TargetType: rpc.EnumFromProto[coupon.TargetType](in.GetTargetType()), TargetBuyers: buyers,
	}
	if in.TotalIssueLimit != nil {
		if in.GetTotalIssueLimit() < 1 {
			return nil, rpc.UserFieldError("campaign.total_issue_limit", text.CouponTotalLimitMin(uitext.LocaleFrom(ctx)))
		}
		create.TotalLimit = in.GetTotalIssueLimit()
	}
	c, err := h.m.AdminCreateCampaign(ctx, actor, create)
	if err != nil {
		return nil, h.failure(err, adminCreatePaths)
	}
	campaign, err := toAdminCampaign(c, false, nil)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.CreateCampaignResponse{Campaign: campaign}), nil
}

func adminSpecOf(ctx context.Context, in *adminpb.AdminCampaignInput) (coupon.CampaignSpec, string, error) {
	l := uitext.LocaleFrom(ctx)
	var cash *pb.CashDiscount
	var percent *pb.PercentDiscount
	switch d := in.GetDiscount().(type) {
	case *adminpb.AdminCampaignInput_Cash:
		cash = d.Cash
	case *adminpb.AdminCampaignInput_Percent:
		percent = d.Percent
	}
	spec, currency, err := discountSpec(ctx, in.GetTitle(), cash, percent, in.GetThresholdAmount())
	if err != nil {
		return spec, "", err
	}
	if in.GetStartTime() == nil {
		return spec, "", rpc.UserFieldError("campaign.start_time", text.CommonStartTimeRequired(l))
	}
	if in.GetEndTime() == nil {
		return spec, "", rpc.UserFieldError("campaign.end_time", text.CommonEndTimeRequired(l))
	}
	spec.StartAt, spec.EndAt = in.GetStartTime().AsTime(), in.GetEndTime().AsTime()
	return spec, currency, nil
}

func (h *Admin) PublishCampaign(ctx context.Context, req *connect.Request[adminpb.PublishCampaignRequest]) (*connect.Response[adminpb.PublishCampaignResponse], error) {
	actor, err := h.actor(ctx, req.Spec().Procedure)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.CampaignID]("campaign_id", req.Msg.GetCampaignId())
	if err != nil {
		return nil, err
	}
	if err := h.m.AdminPublishCampaign(ctx, actor, id); err != nil {
		return nil, h.failure(err, noFieldPaths)
	}
	d, err := h.m.AdminGetCampaign(ctx, id)
	if err != nil {
		return nil, h.failure(err, noFieldPaths)
	}
	cards := h.storeCards(ctx, campaignStoreIDs([]coupon.Campaign{d.Campaign}))
	campaign, err := toAdminCampaign(d.Campaign, d.Expired, cards)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.PublishCampaignResponse{Campaign: campaign}), nil
}

func (h *Admin) EndCampaign(ctx context.Context, req *connect.Request[adminpb.EndCampaignRequest]) (*connect.Response[adminpb.EndCampaignResponse], error) {
	actor, err := h.actor(ctx, req.Spec().Procedure)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.CampaignID]("campaign_id", req.Msg.GetCampaignId())
	if err != nil {
		return nil, err
	}
	res, err := h.m.AdminEndCampaign(ctx, actor, coupon.EndCampaignInput{CampaignID: id, Reason: req.Msg.GetReason()})
	if err != nil {
		return nil, h.failure(err, adminEndPaths)
	}
	d, err := h.m.AdminGetCampaign(ctx, id)
	if err != nil {
		return nil, h.failure(err, noFieldPaths)
	}
	cards := h.storeCards(ctx, campaignStoreIDs([]coupon.Campaign{d.Campaign}))
	campaign, err := toAdminCampaign(d.Campaign, d.Expired, cards)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.EndCampaignResponse{
		Campaign: campaign, VoidedVouchers: int32(min(res.Voided, 1<<31-1)), //nolint:gosec // 夾在 int32 範圍內
	}), nil
}

func (h *Admin) GrantVouchers(ctx context.Context, req *connect.Request[adminpb.GrantVouchersRequest]) (*connect.Response[adminpb.GrantVouchersResponse], error) {
	actor, err := h.actor(ctx, req.Spec().Procedure)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.CampaignID]("campaign_id", req.Msg.GetCampaignId())
	if err != nil {
		return nil, err
	}
	raw := req.Msg.GetBuyerIds()
	if len(raw) == 0 || len(raw) > coupon.MaxIssueRequestBuyers {
		return nil, rpc.UserFieldError("buyer_ids", text.CouponGrantBuyerCount(text.CouponGrantBuyerCountArgs{Ids: coupon.MaxIssueRequestBuyers, Buyers: coupon.MaxIssueBatch}))
	}
	buyers := make([]ids.BuyerID, len(raw))
	for i, r := range raw {
		if buyers[i], err = rpc.ParseEntityID[ids.BuyerID]("buyer_ids["+strconv.Itoa(i)+"]", r); err != nil {
			return nil, err
		}
	}
	res, err := h.m.AdminIssue(ctx, actor, coupon.IssueInput{CampaignID: id, BuyerIDs: buyers})
	if err != nil {
		return nil, h.failure(err, adminGrantPaths)
	}
	return connect.NewResponse(&adminpb.GrantVouchersResponse{Issued: int32(min(res.Issued, coupon.MaxIssueBatch)), AlreadyHeld: int32(min(res.AlreadyHeld, coupon.MaxIssueBatch))}), nil //nolint:gosec // 一次最多 MaxIssueBatch
}

func (h *Admin) VoidVoucher(ctx context.Context, req *connect.Request[adminpb.VoidVoucherRequest]) (*connect.Response[adminpb.VoidVoucherResponse], error) {
	actor, err := h.actor(ctx, req.Spec().Procedure)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.VoucherID]("voucher_id", req.Msg.GetVoucherId())
	if err != nil {
		return nil, err
	}
	reason := trimtext.Trim(req.Msg.GetReason())
	if reason == "" {
		return nil, rpc.UserFieldError("reason", text.CouponVoidReasonRequired())
	}
	if err := h.m.AdminVoidVoucher(ctx, actor, coupon.VoidVoucherInput{VoucherID: id, Reason: reason}); err != nil {
		return nil, h.failure(err, adminVoidPaths)
	}
	return connect.NewResponse(&adminpb.VoidVoucherResponse{}), nil
}

func (h *Admin) SetSellerQuota(ctx context.Context, req *connect.Request[adminpb.SetSellerQuotaRequest]) (*connect.Response[adminpb.SetSellerQuotaResponse], error) {
	actor, err := h.actor(ctx, req.Spec().Procedure)
	if err != nil {
		return nil, err
	}
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	if req.Msg.GetMaxActiveCampaigns() < 1 {
		return nil, rpc.UserFieldError("max_active_campaigns", text.CouponCampaignQuotaMin())
	}
	if err := h.m.AdminSetSellerQuota(ctx, actor, storeID, req.Msg.GetMaxActiveCampaigns()); err != nil {
		return nil, h.failure(err, adminQuotaPaths)
	}
	return connect.NewResponse(&adminpb.SetSellerQuotaResponse{}), nil
}

func (h *Admin) GetSellerQuota(ctx context.Context, req *connect.Request[adminpb.GetSellerQuotaRequest]) (*connect.Response[adminpb.GetSellerQuotaResponse], error) {
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	maxCount, err := h.m.AdminGetSellerQuota(ctx, storeID)
	if err != nil {
		return nil, h.failure(err, noFieldPaths)
	}
	return connect.NewResponse(&adminpb.GetSellerQuotaResponse{MaxActiveCampaigns: maxCount}), nil
}

func (h *Admin) ListCampaigns(ctx context.Context, req *connect.Request[adminpb.ListCampaignsRequest]) (*connect.Response[adminpb.ListCampaignsResponse], error) {
	msg := req.Msg
	const procedure = couponv1connect.CouponAdminServiceListCampaignsProcedure
	size, err := pageSize(msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	in := coupon.AdminListInput{Size: size}
	statusKey, issuerKey := "", ""
	if msg.Status != nil {
		in.Status = rpc.EnumFromProto[coupon.CampaignStatus](msg.GetStatus())
		if in.Status != coupon.StatusDraft && in.Status != coupon.StatusActive && in.Status != coupon.StatusEnded {
			return nil, rpc.DeveloperFieldError("status", "status must be a known campaign status")
		}
		statusKey = string(in.Status)
	}
	if msg.Issuer != nil {
		switch i := msg.GetIssuer().GetIssuer().(type) {
		case *adminpb.IssuerFilter_Platform:
			in.PlatformOnly, issuerKey = true, "platform"
		case *adminpb.IssuerFilter_StoreId:
			if in.StoreID, err = rpc.ParseEntityID[ids.StoreID]("issuer.store_id", i.StoreId); err != nil {
				return nil, err
			}
			issuerKey = "store:" + in.StoreID.String()
		default:
			return nil, rpc.DeveloperFieldError("issuer", "issuer must set exactly one of platform or store_id")
		}
	}
	scope := rpc.FilterScope(procedure, statusKey, issuerKey)
	if in.After, err = decodeCampaignCursor(scope, msg.GetPageToken()); err != nil {
		return nil, err
	}
	page, err := h.m.AdminListCampaigns(ctx, in)
	if err != nil {
		return nil, h.failure(err, adminListPaths)
	}
	campaigns := make([]coupon.Campaign, len(page.Campaigns))
	for i, c := range page.Campaigns {
		campaigns[i] = c.Campaign
	}
	cards := h.storeCards(ctx, campaignStoreIDs(campaigns))
	out := make([]*adminpb.AdminCampaign, len(page.Campaigns))
	for i, c := range page.Campaigns {
		if out[i], err = toAdminCampaign(c.Campaign, c.Expired, cards); err != nil {
			return nil, err
		}
	}
	return connect.NewResponse(&adminpb.ListCampaignsResponse{Campaigns: out, NextPageToken: nextCampaignToken(scope, page.Next)}), nil
}

func (h *Admin) GetCampaign(ctx context.Context, req *connect.Request[adminpb.GetCampaignRequest]) (*connect.Response[adminpb.GetCampaignResponse], error) {
	id, err := rpc.ParseEntityUUID[ids.CampaignID]("campaign_id", req.Msg.GetCampaignId())
	if err != nil {
		return nil, err
	}
	d, err := h.m.AdminGetCampaign(ctx, id)
	if err != nil {
		return nil, h.failure(err, noFieldPaths)
	}
	buyers := make([]string, len(d.TargetBuyers))
	for i, b := range d.TargetBuyers {
		buyers[i] = b.String()
	}
	cards := h.storeCards(ctx, campaignStoreIDs([]coupon.Campaign{d.Campaign}))
	campaign, err := toAdminCampaign(d.Campaign, d.Expired, cards)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.GetCampaignResponse{
		Campaign: campaign, DesignatedBuyerIds: buyers,
		AvailableCount: d.Available, LockedCount: d.Locked, RedeemedCount: d.Redeemed, VoidedCount: d.Voided,
	}), nil
}

func (h *Admin) ListBuyerVouchers(ctx context.Context, req *connect.Request[adminpb.ListBuyerVouchersRequest]) (*connect.Response[adminpb.ListBuyerVouchersResponse], error) {
	msg := req.Msg
	const procedure = couponv1connect.CouponAdminServiceListBuyerVouchersProcedure
	buyerID, err := rpc.ParseEntityID[ids.BuyerID]("buyer_id", msg.GetBuyerId())
	if err != nil {
		return nil, err
	}
	size, err := pageSize(msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	in := coupon.VoucherListInput{BuyerID: buyerID, Size: size}
	for _, s := range msg.GetStatuses() {
		v := rpc.EnumFromProto[coupon.VoucherStatus](s)
		if v != coupon.VoucherAvailable && v != coupon.VoucherLocked && v != coupon.VoucherRedeemed && v != coupon.VoucherVoided {
			return nil, rpc.DeveloperFieldError("statuses", "statuses must contain only known voucher statuses")
		}
		if !slices.Contains(in.Statuses, v) {
			in.Statuses = append(in.Statuses, v)
		}
	}
	slices.Sort(in.Statuses)
	statusKeys := make([]string, len(in.Statuses))
	for i, s := range in.Statuses {
		statusKeys[i] = string(s)
	}
	scope := rpc.FilterScope(procedure, buyerID.String(), fmt.Sprint(statusKeys))
	if in.After, err = decodeVoucherCursor(scope, msg.GetPageToken()); err != nil {
		return nil, err
	}
	page, err := h.m.ListVouchers(ctx, in)
	if err != nil {
		return nil, h.failure(err, noFieldPaths)
	}
	cards := h.storeCards(ctx, voucherStoreIDs(page.Vouchers))
	out := make([]*adminpb.AdminVoucher, len(page.Vouchers))
	for i, v := range page.Vouchers {
		if out[i], err = toAdminVoucher(v, cards); err != nil {
			return nil, err
		}
	}
	return connect.NewResponse(&adminpb.ListBuyerVouchersResponse{Vouchers: out, NextPageToken: nextVoucherToken(scope, page.Next)}), nil
}

func toAdminCampaign(c coupon.Campaign, expired bool, cards map[ids.StoreID]*commonpb.StoreCard) (*adminpb.AdminCampaign, error) {
	var card *commonpb.StoreCard
	if c.StoreID != nil {
		card = cards[*c.StoreID]
	}
	campaign, err := toSellerCampaign(c, expired, card)
	if err != nil {
		return nil, err
	}
	out := &adminpb.AdminCampaign{Campaign: campaign}
	switch {
	case c.IssuerAdminID != nil:
		out.Issuer = &adminpb.AdminCampaign_IssuerAdminId{IssuerAdminId: c.IssuerAdminID.String()}
	case c.IssuerStoreID != nil:
		out.Issuer = &adminpb.AdminCampaign_IssuerStoreId{IssuerStoreId: c.IssuerStoreID.String()}
	}
	return out, nil
}

func toAdminVoucher(v coupon.VoucherView, cards map[ids.StoreID]*commonpb.StoreCard) (*adminpb.AdminVoucher, error) {
	campaign, err := toCampaign(v.Campaign, cards)
	if err != nil {
		return nil, err
	}
	out := &adminpb.AdminVoucher{
		Id: v.Voucher.ID.String(), Campaign: campaign, BuyerId: v.Voucher.BuyerID.String(),
		Status: rpc.EnumToProto[pb.VoucherStatus](v.Voucher.Status), Origin: rpc.EnumToProto[pb.VoucherOrigin](v.Voucher.Origin),
		Expired: v.Expired, CreateTime: timestamppb.New(v.Voucher.CreatedAt),
	}
	if len(v.Voucher.OrderNos) > 0 {
		out.OrderNos = append([]string(nil), v.Voucher.OrderNos...)
	}
	if v.Voucher.LockedAt != nil {
		out.LockedTime = timestamppb.New(*v.Voucher.LockedAt)
	}
	if v.Voucher.RedeemedAt != nil {
		out.RedeemedTime = timestamppb.New(*v.Voucher.RedeemedAt)
	}
	if v.Voucher.VoidedAt != nil {
		out.VoidedTime = timestamppb.New(*v.Voucher.VoidedAt)
	}
	return out, nil
}
