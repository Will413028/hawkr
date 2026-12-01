package coupon

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"google.golang.org/protobuf/types/known/timestamppb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/coupon/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func specOf(in *pb.CampaignInput) (coupon.CampaignSpec, error) {
	spec := coupon.CampaignSpec{Title: in.GetTitle(), ThresholdAmount: in.GetThresholdAmount()}
	switch d := in.GetDiscount().(type) {
	case *pb.CampaignInput_Cash:
		spec.DiscountType, spec.DiscountAmount = coupon.DiscountCash, d.Cash.GetAmount()
	case *pb.CampaignInput_Percent:
		spec.DiscountType, spec.DiscountPercent, spec.MaxDiscountAmount = coupon.DiscountPercent, d.Percent.GetPercent(), d.Percent.GetMaxAmount()
	default:
		return spec, rpc.RequiredField("campaign.cash", "cash 或 percent 必須設定其中一個")
	}
	if in.GetStartTime() == nil {
		return spec, rpc.RequiredField("campaign.start_time", "start_time 必填")
	}
	if in.GetEndTime() == nil {
		return spec, rpc.RequiredField("campaign.end_time", "end_time 必填")
	}
	spec.StartAt, spec.EndAt = in.GetStartTime().AsTime(), in.GetEndTime().AsTime()
	return spec, nil
}

func parseBuyerIDs(raw []string) ([]int64, error) {
	out := make([]int64, 0, len(raw))
	for i, r := range raw {
		id, err := rpc.ParseID("campaign.designated_buyer_ids["+strconv.Itoa(i)+"]", r)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

func voucherStoreIDs(vs []coupon.VoucherView) []int64 {
	var ids []int64
	for _, v := range vs {
		if v.Campaign.StoreID != nil && !slices.Contains(ids, *v.Campaign.StoreID) {
			ids = append(ids, *v.Campaign.StoreID)
		}
	}
	return ids
}

func campaignStoreIDs(cs []coupon.Campaign) []int64 {
	var ids []int64
	for _, c := range cs {
		if c.StoreID != nil && !slices.Contains(ids, *c.StoreID) {
			ids = append(ids, *c.StoreID)
		}
	}
	return ids
}

type storeCardSource interface {
	StoreCards(ctx context.Context, storeIDs []int64) ([]seller.StoreCard, error)
}

func loadStoreCards(ctx context.Context, stores storeCardSource, images rpc.Images, ids []int64) (map[int64]*commonpb.StoreCard, error) {
	out := make(map[int64]*commonpb.StoreCard, len(ids))
	for start := 0; start < len(ids); start += seller.MaxBatchSize {
		cards, err := stores.StoreCards(ctx, ids[start:min(start+seller.MaxBatchSize, len(ids))])
		if err != nil {
			return nil, err
		}
		for _, c := range cards {
			card, err := httpseller.ToStoreCard(images, c)
			if err != nil {
				return nil, err
			}
			out[c.StoreID] = card
		}
	}
	return out, nil
}

func (h *App) storeCards(ctx context.Context, ids []int64) (map[int64]*commonpb.StoreCard, error) {
	out, err := loadStoreCards(ctx, h.stores, h.images, ids)
	if err != nil {
		return nil, apperr.WithCause(apperr.Unavailable("暫時無法讀取店家"), err)
	}
	return out, nil
}

func (h *App) campaignHasPublicCard(ctx context.Context, c coupon.Campaign, cards map[int64]*commonpb.StoreCard) bool {
	if c.StoreID == nil || cards[*c.StoreID] != nil {
		return true
	}
	h.log.WarnContext(ctx, "coupon campaign store card is unavailable", "campaign_id", c.ID.String(), "store_id", *c.StoreID)
	return false
}

func (h *App) designated(ctx context.Context, ids []int64) ([]*pb.DesignatedBuyer, error) {
	displays := make(map[int64]buyer.Display, len(ids))
	for start := 0; start < len(ids); start += buyer.MaxBatchSize {
		rows, err := h.buyers.BatchDisplay(ctx, ids[start:min(start+buyer.MaxBatchSize, len(ids))])
		if err != nil {
			return nil, apperr.WithCause(apperr.Unavailable("暫時無法讀取買家"), err)
		}
		for _, d := range rows {
			displays[d.BuyerID] = d
		}
	}
	out := make([]*pb.DesignatedBuyer, len(ids))
	for i, id := range ids {
		d, ok := displays[id]
		if !ok {
			return nil, fmt.Errorf("httpapi/coupon：名單裡的買家 %d 在 buyer 模組沒有資料", id)
		}
		b := &pb.DesignatedBuyer{BuyerId: rpc.FormatID(id)}
		if !d.Deleted {
			b.Name = d.DisplayName
		}
		out[i] = b
	}
	return out, nil
}

func toCampaign(c coupon.Campaign, cards map[int64]*commonpb.StoreCard) *pb.Campaign {
	out := &pb.Campaign{
		Id: c.ID.String(), Title: c.Title, ThresholdAmount: c.ThresholdAmount,
		TargetType: rpc.EnumToProto[pb.TargetType](c.TargetType),
		StartTime:  timestamppb.New(c.StartAt), EndTime: timestamppb.New(c.EndAt),
	}
	switch c.DiscountType {
	case coupon.DiscountCash:
		out.Discount = &pb.Campaign_Cash{Cash: &pb.CashDiscount{Amount: c.DiscountAmount}}
	case coupon.DiscountPercent:
		out.Discount = &pb.Campaign_Percent{Percent: &pb.PercentDiscount{Percent: c.DiscountPercent, MaxAmount: c.MaxDiscountAmount}}
	}
	if c.StoreID != nil {
		card := cards[*c.StoreID]
		if card != nil {
			out.Store = card
		}
	}
	return out
}

func admissionStoreCard(images rpc.Images, state coupon.StoreState) (*commonpb.StoreCard, error) {
	if state.StoreID == 0 {
		return nil, nil
	}
	if state.Card == nil {
		return nil, fmt.Errorf("httpapi/coupon：店家 %d 的 admission state 缺少 StoreCard", state.StoreID)
	}
	return httpseller.ToStoreCard(images, *state.Card)
}

func (h *App) sellerResponseStoreCard(ctx context.Context, st seller.Store) (*commonpb.StoreCard, error) {
	cards, err := h.storeCards(ctx, []int64{st.StoreID})
	if err != nil {
		h.log.WarnContext(ctx, "coupon seller campaign store card read failed", "store_id", st.StoreID, "error", err)
		return nil, nil
	}
	if card := cards[st.StoreID]; card != nil {
		return card, nil
	}
	return nil, fmt.Errorf("httpapi/coupon：店家 %d 的限店活動沒有 StoreCard", st.StoreID)
}

func toVoucher(v coupon.VoucherView, cards map[int64]*commonpb.StoreCard, checkout bool) *pb.Voucher {
	out := &pb.Voucher{
		Id: v.Voucher.ID.String(), Campaign: toCampaign(v.Campaign, cards),
		Status: rpc.EnumToProto[pb.VoucherStatus](v.Voucher.Status), Origin: rpc.EnumToProto[pb.VoucherOrigin](v.Voucher.Origin),
		Expired: v.Expired, CreateTime: timestamppb.New(v.Voucher.CreatedAt),
	}
	if checkout {
		d := v.EstimatedDiscount
		out.EstimatedDiscount = &d
	}
	return out
}

func toSellerCampaign(c coupon.Campaign, expired bool, storeCard *commonpb.StoreCard) *pb.SellerCampaign {
	cards := map[int64]*commonpb.StoreCard{}
	if c.StoreID != nil && storeCard != nil {
		cards[*c.StoreID] = storeCard
	}
	out := &pb.SellerCampaign{
		Campaign: toCampaign(c, cards), Status: rpc.EnumToProto[pb.CampaignStatus](c.Status),
		Expired: expired, IssuedCount: c.IssuedCount, CreateTime: timestamppb.New(c.CreatedAt),
	}
	if c.TotalLimit != nil {
		l := *c.TotalLimit
		out.TotalIssueLimit = &l
	}
	if c.EndedAt != nil {
		out.EndedTime = timestamppb.New(*c.EndedAt)
	}
	return out
}
