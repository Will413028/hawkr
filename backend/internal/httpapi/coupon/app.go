package coupon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"connectrpc.com/connect"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/coupon/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/coupon/v1/couponv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Module interface {
	ListVouchers(ctx context.Context, in coupon.VoucherListInput) (coupon.VoucherPage, error)
	ListClaimable(ctx context.Context, in coupon.ClaimableInput) (coupon.CampaignPage, error)
	GetVoucher(ctx context.Context, buyerID ids.BuyerID, id ids.VoucherID) (coupon.VoucherView, error)
	Claim(ctx context.Context, campaignID ids.CampaignID, buyerID ids.BuyerID, members coupon.MemberStores) (coupon.ClaimResult, error)
	CreateCampaign(ctx context.Context, in coupon.CreateCampaignInput) (coupon.Campaign, error)
	ListSellerCampaigns(ctx context.Context, in coupon.SellerListInput) (coupon.SellerCampaignPage, error)
	GetSellerCampaign(ctx context.Context, storeID ids.StoreID, id ids.CampaignID) (coupon.CampaignDetail, error)
	EndCampaign(ctx context.Context, in coupon.EndCampaignInput) (coupon.EndCampaignResult, error)
}

type Buyers interface {
	BatchDisplay(ctx context.Context, buyerIDs []ids.BuyerID) ([]buyer.Display, error)
}

type Customers interface {
	CustomersAmong(ctx context.Context, storeID ids.StoreID, buyerIDs []ids.BuyerID) (map[ids.BuyerID]bool, error)
}

type Spending interface {
	StoresWithSpending(ctx context.Context, buyerID ids.BuyerID) ([]ids.StoreID, error)
}

type Stores interface {
	StoreCards(ctx context.Context, storeIDs []ids.StoreID) ([]seller.StoreCard, error)
}

type App struct {
	module    Module
	buyers    Buyers
	customers Customers
	stores    Stores
	spending  Spending
	images    rpc.Images
	log       *slog.Logger
	reasonOf  func(error) coupon.Reason
	caller    rpc.Caller
}

var _ couponv1connect.CouponAppServiceHandler = (*App)(nil)

func NewApp(m Module, caller rpc.Caller, buyers Buyers, customers Customers, stores Stores, spending Spending, images rpc.Images, log *slog.Logger) (*App, error) {
	return newApp(declarations, m, caller, buyers, customers, stores, spending, images, log)
}

func newApp(table map[string]rpc.SellerAccess, m Module, caller rpc.Caller, buyers Buyers, customers Customers, stores Stores, spending Spending, images rpc.Images, log *slog.Logger) (*App, error) {
	switch {
	case log == nil:
		return nil, fmt.Errorf("httpapi/coupon：需要 logger")
	case m == nil:
		return nil, fmt.Errorf("httpapi/coupon：需要 coupon 模組")
	case buyers == nil:
		return nil, fmt.Errorf("httpapi/coupon：需要 Buyers")
	case customers == nil:
		return nil, fmt.Errorf("httpapi/coupon：需要 Customers")
	case stores == nil:
		return nil, fmt.Errorf("httpapi/coupon：需要 Stores")
	case spending == nil:
		return nil, fmt.Errorf("httpapi/coupon：需要 Spending")
	}
	if err := rpc.CheckSellerDeclarations("httpapi/coupon", table, serviceDescriptor()); err != nil {
		return nil, err
	}
	return &App{module: m, caller: caller, buyers: buyers, customers: customers, stores: stores, spending: spending, images: images, log: log, reasonOf: coupon.ReasonOf}, nil
}

func (h *App) memberStores(ctx context.Context, buyerID ids.BuyerID) (coupon.MemberStores, error) {
	stores, err := h.spending.StoresWithSpending(ctx, buyerID)
	if err != nil {
		return coupon.MemberStores{}, err
	}
	return coupon.NewMemberStores(buyerID, stores), nil
}

var reasons = map[coupon.Reason]apperr.Reason{
	coupon.ReasonCampaignNotActive: apperr.ReasonCouponCampaignNotActive,
	coupon.ReasonOutsideWindow:     apperr.ReasonCouponOutsideWindow,
	coupon.ReasonNotEligible:       apperr.ReasonCouponNotEligible,
	coupon.ReasonStoreSuspended:    apperr.ReasonCouponStoreSuspended,
	coupon.ReasonIssueLimitReached: apperr.ReasonCouponIssueLimitReached,
	coupon.ReasonQuotaExceeded:     apperr.ReasonCouponQuotaExceeded,
	coupon.ReasonStoreNotFound:     apperr.ReasonCouponStoreNotFound,
	coupon.ReasonStoreNotPublic:    apperr.ReasonCouponStoreNotPublic,
}

func (h *App) failure(err error, paths rpc.FieldPaths) error {
	return failure(h.reasonOf, err, paths)
}

func failure(reasonOf func(error) coupon.Reason, err error, paths rpc.FieldPaths) error {
	if err == nil {
		return nil
	}
	var ae *apperr.Error
	if r, ok := reasons[reasonOf(err)]; ok && errors.As(err, &ae) {
		_ = ae.WithReason(r)
	}
	return rpc.WithFieldPaths(err, paths)
}

var (
	noFieldPaths = rpc.FieldPaths{}
	createPaths  = rpc.FieldPaths{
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
		"StoreID":           "campaign.target_type",
		"TargetBuyers":      "campaign.designated_buyer_ids",
		"TargetBuyers[]":    "campaign.designated_buyer_ids[]",
	}
)

func (h *App) requireCustomers(ctx context.Context, storeID ids.StoreID, raw []string, ids []ids.BuyerID) error {
	have, err := h.customers.CustomersAmong(ctx, storeID, ids)
	if err != nil {
		return err
	}
	for i, id := range ids {
		if !have[id] {
			return rpc.WithFieldPaths(apperr.ForUser(apperr.KindInvalidInput, text.CouponCustomersOnly(uitext.LocaleFrom(ctx), text.CouponCustomersOnlyArgs{Buyer: raw[i]})).On(apperr.IndexedField("TargetBuyers", i)), createPaths)
		}
	}
	return nil
}

type voucherCursor struct {
	At time.Time     `json:"a"`
	ID ids.VoucherID `json:"i"`
}

func (c voucherCursor) Valid() bool { return !c.ID.IsZero() && !c.At.IsZero() }

func decodeVoucherCursor(scope, token string) (*coupon.VoucherCursor, error) {
	c, err := rpc.ValidCursor[voucherCursor](scope, token)
	if err != nil || c == nil {
		return nil, err
	}
	return &coupon.VoucherCursor{At: c.At, ID: c.ID}, nil
}

func nextVoucherToken(scope string, next *coupon.VoucherCursor) string {
	if next == nil {
		return ""
	}
	return rpc.TokenFor(scope, voucherCursor{At: next.At, ID: next.ID})
}

type campaignCursor struct {
	At time.Time      `json:"a"`
	ID ids.CampaignID `json:"i"`
}

func (c campaignCursor) Valid() bool { return !c.ID.IsZero() && !c.At.IsZero() }

func decodeCampaignCursor(scope, token string) (*coupon.CampaignCursor, error) {
	c, err := rpc.ValidCursor[campaignCursor](scope, token)
	if err != nil || c == nil {
		return nil, err
	}
	return &coupon.CampaignCursor{At: c.At, ID: c.ID}, nil
}

func nextCampaignToken(scope string, next *coupon.CampaignCursor) string {
	if next == nil {
		return ""
	}
	return rpc.TokenFor(scope, campaignCursor{At: next.At, ID: next.ID})
}

func pageSize(n int32) (int32, error) {
	if n < 0 {
		return 0, rpc.DeveloperFieldError("page_size", "page_size must not be negative")
	}
	return n, nil
}

func parseCheckout(ctx context.Context, co *pb.Checkout) (coupon.Checkout, string, error) {
	stores := co.GetStores()
	if len(stores) == 0 || len(stores) > coupon.MaxCheckoutStores {
		return coupon.Checkout{}, "", rpc.DeveloperFieldError("checkout.stores", fmt.Sprintf("stores needs 1 to %d entries", coupon.MaxCheckoutStores))
	}
	out := coupon.Checkout{Stores: make([]coupon.StoreAmount, 0, len(stores))}
	seen := make(map[ids.StoreID]struct{}, len(stores))
	var total int64
	for i, st := range stores {
		idPath := fmt.Sprintf("checkout.stores[%d].store_id", i)
		amountPath := fmt.Sprintf("checkout.stores[%d].order_amount", i)
		storeID, err := rpc.ParseEntityID[ids.StoreID](idPath, st.GetStoreId())
		if err != nil {
			return coupon.Checkout{}, "", err
		}
		if _, dup := seen[storeID]; dup {
			return coupon.Checkout{}, "", rpc.DeveloperFieldError(idPath, "store_id must not repeat in stores")
		}
		seen[storeID] = struct{}{}
		currency, amount, err := rpc.ParseMoney(ctx, amountPath, st.GetOrderAmount())
		if err != nil {
			return coupon.Checkout{}, "", err
		}
		if i > 0 && currency != out.OrderCurrency {
			return coupon.Checkout{}, "", rpc.DeveloperFieldError(amountPath, "all stores must use the same currency")
		}
		if amount < 1 || amount > coupon.MaxOrderAmount-total {
			return coupon.Checkout{}, "", rpc.DeveloperFieldError(amountPath, "order_amount must be greater than 0 and the total across stores must not exceed the limit")
		}
		total += amount
		out.OrderCurrency = currency
		out.Stores = append(out.Stores, coupon.StoreAmount{StoreID: storeID, Amount: amount})
	}
	slices.SortFunc(out.Stores, func(a, b coupon.StoreAmount) int { return a.StoreID.Compare(b.StoreID) })
	key := out.OrderCurrency
	for _, st := range out.Stores {
		key += fmt.Sprintf("/%s:%d", st.StoreID, st.Amount)
	}
	return out, key, nil
}

func (h *App) ListMyVouchers(ctx context.Context, req *connect.Request[pb.ListMyVouchersRequest]) (*connect.Response[pb.ListMyVouchersResponse], error) {
	msg := req.Msg
	const procedure = couponv1connect.CouponAppServiceListMyVouchersProcedure
	size, err := pageSize(msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	in := coupon.VoucherListInput{Size: size}
	statusKeys := make([]string, 0, len(msg.GetStatuses()))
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
	for _, s := range in.Statuses {
		statusKeys = append(statusKeys, string(s))
	}
	checkoutKey := ""
	if msg.Checkout != nil {
		checkout, key, err := parseCheckout(ctx, msg.GetCheckout())
		if err != nil {
			return nil, err
		}
		if len(in.Statuses) > 1 || (len(in.Statuses) == 1 && in.Statuses[0] != coupon.VoucherAvailable) {
			return nil, rpc.DeveloperFieldError("statuses", "statuses must be empty or contain only AVAILABLE when checkout is set")
		}
		in.Checkout, checkoutKey = &checkout, key
	}
	if in.BuyerID, err = h.caller.Buyer(ctx); err != nil {
		return nil, err
	}
	scope := rpc.FilterScope(procedure, in.BuyerID.String(), fmt.Sprint(statusKeys), checkoutKey)
	if in.After, err = decodeVoucherCursor(scope, msg.GetPageToken()); err != nil {
		return nil, err
	}
	if in.Checkout != nil {
		if in.Checkout.Members, err = h.memberStores(ctx, in.BuyerID); err != nil {
			return nil, h.failure(err, noFieldPaths)
		}
	}
	page, err := h.module.ListVouchers(ctx, in)
	if err != nil {
		return nil, h.failure(err, noFieldPaths)
	}
	cards := h.storeCards(ctx, voucherStoreIDs(page.Vouchers))
	out := make([]*pb.Voucher, 0, len(page.Vouchers))
	for _, v := range page.Vouchers {
		voucher, err := toVoucher(v, cards, in.Checkout != nil)
		if err != nil {
			return nil, err
		}
		out = append(out, voucher)
	}
	return connect.NewResponse(&pb.ListMyVouchersResponse{Vouchers: out, NextPageToken: nextVoucherToken(scope, page.Next)}), nil
}

func (h *App) ClaimCoupon(ctx context.Context, req *connect.Request[pb.ClaimCouponRequest]) (*connect.Response[pb.ClaimCouponResponse], error) {
	id, err := rpc.ParseEntityUUID[ids.CampaignID]("campaign_id", req.Msg.GetCampaignId())
	if err != nil {
		return nil, err
	}
	buyerID, err := h.caller.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	members, err := h.memberStores(ctx, buyerID)
	if err != nil {
		return nil, h.failure(err, noFieldPaths)
	}
	res, err := h.module.Claim(ctx, id, buyerID, members)
	if err != nil {
		return nil, h.failure(err, noFieldPaths)
	}
	view, err := h.module.GetVoucher(ctx, buyerID, res.Voucher.ID)
	if err != nil {
		return nil, h.failure(err, noFieldPaths)
	}
	cards := map[ids.StoreID]*commonpb.StoreCard{}
	if view.Campaign.StoreID != nil {
		cards = h.storeCards(ctx, []ids.StoreID{*view.Campaign.StoreID})
	}
	voucher, err := toVoucher(view, cards, false)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.ClaimCouponResponse{Voucher: voucher}), nil
}

func (h *App) CreateCampaign(ctx context.Context, req *connect.Request[pb.CreateCampaignRequest]) (*connect.Response[pb.CreateCampaignResponse], error) {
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
	spec, currency, err := specOf(ctx, in)
	if err != nil {
		return nil, err
	}
	st, err := h.caller.Store(ctx)
	if err != nil {
		return nil, err
	}
	if len(buyers) > 0 {
		own, err := h.caller.Buyer(ctx)
		if err != nil {
			return nil, err
		}
		if slices.Contains(buyers, own) {
			return nil, rpc.UserFieldError("campaign.designated_buyer_ids", text.CouponDesignatedSelf(uitext.LocaleFrom(ctx)))
		}
		if err := h.requireCustomers(ctx, st.StoreID, in.GetDesignatedBuyerIds(), buyers); err != nil {
			return nil, err
		}
	}
	create := coupon.CreateCampaignInput{
		CampaignSpec: spec, Currency: currency, TargetType: rpc.EnumFromProto[coupon.TargetType](in.GetTargetType()),
		Issuer: coupon.Issuer{StoreID: st.StoreID}, TargetBuyers: buyers,
	}
	if in.TotalIssueLimit != nil {
		if in.GetTotalIssueLimit() < 1 {
			return nil, rpc.UserFieldError("campaign.total_issue_limit", text.CouponTotalLimitMin(uitext.LocaleFrom(ctx)))
		}
		create.TotalLimit = in.GetTotalIssueLimit()
	}
	c, err := h.module.CreateCampaign(ctx, create)
	if err != nil {
		return nil, h.failure(err, createPaths)
	}
	var storeCard *commonpb.StoreCard
	if !create.Issuer.StoreID.IsZero() {
		storeCard = h.sellerResponseStoreCard(ctx, st)
	}
	campaign, err := toSellerCampaign(c, false, storeCard)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.CreateCampaignResponse{Campaign: campaign}), nil
}

func (h *App) ListCampaigns(ctx context.Context, req *connect.Request[pb.ListCampaignsRequest]) (*connect.Response[pb.ListCampaignsResponse], error) {
	msg := req.Msg
	const procedure = couponv1connect.CouponAppServiceListCampaignsProcedure
	size, err := pageSize(msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	in := coupon.SellerListInput{Size: size}
	statusKey := ""
	if msg.Status != nil {
		in.Status = rpc.EnumFromProto[coupon.CampaignStatus](msg.GetStatus())
		if in.Status != coupon.StatusDraft && in.Status != coupon.StatusActive && in.Status != coupon.StatusEnded {
			return nil, rpc.DeveloperFieldError("status", "status must be a known campaign status")
		}
		statusKey = string(in.Status)
	}
	st, err := h.caller.Store(ctx)
	if err != nil {
		return nil, err
	}
	storeCard := h.sellerResponseStoreCard(ctx, st)
	in.StoreID = st.StoreID
	scope := rpc.FilterScope(procedure, st.StoreID.String(), statusKey)
	if in.After, err = decodeCampaignCursor(scope, msg.GetPageToken()); err != nil {
		return nil, err
	}
	page, err := h.module.ListSellerCampaigns(ctx, in)
	if err != nil {
		return nil, h.failure(err, noFieldPaths)
	}
	out := make([]*pb.SellerCampaign, len(page.Campaigns))
	for i, c := range page.Campaigns {
		if out[i], err = toSellerCampaign(c.Campaign, c.Expired, storeCard); err != nil {
			return nil, err
		}
	}
	return connect.NewResponse(&pb.ListCampaignsResponse{
		Campaigns: out, NextPageToken: nextCampaignToken(scope, page.Next), MaxActiveCampaigns: page.MaxActive, ActiveCampaigns: page.CurrentActive,
	}), nil
}

func (h *App) GetCampaign(ctx context.Context, req *connect.Request[pb.GetCampaignRequest]) (*connect.Response[pb.GetCampaignResponse], error) {
	id, err := rpc.ParseEntityUUID[ids.CampaignID]("campaign_id", req.Msg.GetCampaignId())
	if err != nil {
		return nil, err
	}
	st, err := h.caller.Store(ctx)
	if err != nil {
		return nil, err
	}
	storeCard := h.sellerResponseStoreCard(ctx, st)
	d, err := h.module.GetSellerCampaign(ctx, st.StoreID, id)
	if err != nil {
		return nil, h.failure(err, noFieldPaths)
	}
	buyers, err := h.designated(ctx, d.TargetBuyers)
	if err != nil {
		return nil, err
	}
	campaign, err := toSellerCampaign(d.Campaign, d.Expired, storeCard)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetCampaignResponse{
		Campaign: campaign, DesignatedBuyers: buyers,
		AvailableCount: d.Available, LockedCount: d.Locked, RedeemedCount: d.Redeemed, VoidedCount: d.Voided,
	}), nil
}

func (h *App) EndCampaign(ctx context.Context, req *connect.Request[pb.EndCampaignRequest]) (*connect.Response[pb.EndCampaignResponse], error) {
	id, err := rpc.ParseEntityUUID[ids.CampaignID]("campaign_id", req.Msg.GetCampaignId())
	if err != nil {
		return nil, err
	}
	st, err := h.caller.Store(ctx)
	if err != nil {
		return nil, err
	}
	res, err := h.module.EndCampaign(ctx, coupon.EndCampaignInput{CampaignID: id, StoreID: st.StoreID})
	if err != nil {
		return nil, h.failure(err, noFieldPaths)
	}
	d, err := h.module.GetSellerCampaign(ctx, st.StoreID, id)
	if err != nil {
		return nil, h.failure(err, noFieldPaths)
	}
	storeCard := h.sellerResponseStoreCard(ctx, st)
	campaign, err := toSellerCampaign(d.Campaign, d.Expired, storeCard)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.EndCampaignResponse{Campaign: campaign, VoidedVouchers: int32(min(res.Voided, 1<<31-1))}), nil //nolint:gosec // 夾在 int32 範圍內
}
