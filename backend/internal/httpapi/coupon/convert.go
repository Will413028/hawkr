package coupon

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"uuid"

	moneypb "google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/coupon/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func specOf(ctx context.Context, in *pb.CampaignInput) (coupon.CampaignSpec, string, error) {
	l := uitext.LocaleFrom(ctx)
	var cash *pb.CashDiscount
	var percent *pb.PercentDiscount
	switch d := in.GetDiscount().(type) {
	case *pb.CampaignInput_Cash:
		cash = d.Cash
	case *pb.CampaignInput_Percent:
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

func requireSameCurrency(threshold, discount string) error {
	if threshold != discount {
		return rpc.DeveloperFieldError("campaign.threshold_amount", "campaign.threshold_amount must use the same currency as the discount amount")
	}
	return nil
}

func discountSpec(ctx context.Context, title string, cash *pb.CashDiscount, percent *pb.PercentDiscount, threshold *moneypb.Money) (coupon.CampaignSpec, string, error) {
	spec := coupon.CampaignSpec{Title: title}
	var currency string
	var err error
	switch {
	case cash != nil:
		spec.DiscountType = coupon.DiscountCash
		currency, spec.DiscountAmount, err = rpc.ParseMoney(ctx, "campaign.cash.amount", cash.GetAmount())
	case percent != nil:
		spec.DiscountType, spec.DiscountPercent = coupon.DiscountPercent, percent.GetPercent()
		currency, spec.MaxDiscountAmount, err = rpc.ParseMoney(ctx, "campaign.percent.max_amount", percent.GetMaxAmount())
	default:
		return spec, "", rpc.DeveloperFieldError("campaign.cash", "exactly one of cash or percent is required")
	}
	if err != nil {
		return spec, "", err
	}
	thresholdCurrency, minor, err := rpc.ParseMoney(ctx, "campaign.threshold_amount", threshold)
	if err != nil {
		return spec, "", err
	}
	if err := requireSameCurrency(thresholdCurrency, currency); err != nil {
		return spec, "", err
	}
	spec.ThresholdAmount = minor
	return spec, currency, nil
}

func parseBuyerIDs(raw []string) ([]ids.BuyerID, error) {
	out := make([]ids.BuyerID, 0, len(raw))
	for i, r := range raw {
		id, err := rpc.ParseEntityID[ids.BuyerID]("campaign.designated_buyer_ids["+strconv.Itoa(i)+"]", r)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

func voucherStoreIDs(vs []coupon.VoucherView) []uuid.UUID {
	var ids []uuid.UUID
	for _, v := range vs {
		if v.Campaign.StoreID != nil && !slices.Contains(ids, *v.Campaign.StoreID) {
			ids = append(ids, *v.Campaign.StoreID)
		}
	}
	return ids
}

func campaignStoreIDs(cs []coupon.Campaign) []uuid.UUID {
	var ids []uuid.UUID
	for _, c := range cs {
		if c.StoreID != nil && !slices.Contains(ids, *c.StoreID) {
			ids = append(ids, *c.StoreID)
		}
	}
	return ids
}

type storeCardSource interface {
	StoreCards(ctx context.Context, storeIDs []uuid.UUID) ([]seller.StoreCard, error)
}

func optionalStoreCard(images rpc.Images, storeID uuid.UUID, card *seller.StoreCard, failed map[uuid.UUID]string) *commonpb.StoreCard {
	if card == nil {
		failed[storeID] = "store card missing"
		return nil
	}
	out, err := httpseller.ToStoreCard(images, *card)
	if err != nil {
		failed[storeID] = err.Error()
		return nil
	}
	return out
}

func logStoreCardFailures(ctx context.Context, log *slog.Logger, ids []uuid.UUID, failed map[uuid.UUID]string) {
	if len(failed) == 0 {
		return
	}
	failedIDs := make([]uuid.UUID, 0, len(failed))
	reasons := make([]string, 0, len(failed))
	for _, id := range ids {
		if reason, ok := failed[id]; ok {
			failedIDs = append(failedIDs, id)
			reasons = append(reasons, reason)
		}
	}
	log.WarnContext(ctx, "coupon.store_card_unavailable", "store_ids", failedIDs, "error", strings.Join(reasons, "; "))
}

func loadStoreCards(ctx context.Context, log *slog.Logger, stores storeCardSource, images rpc.Images, ids []uuid.UUID) map[uuid.UUID]*commonpb.StoreCard {
	out := make(map[uuid.UUID]*commonpb.StoreCard, len(ids))
	failed := make(map[uuid.UUID]string)
	for start := 0; start < len(ids); start += seller.MaxBatchSize {
		batch := ids[start:min(start+seller.MaxBatchSize, len(ids))]
		cards, err := stores.StoreCards(ctx, batch)
		if err != nil {
			for _, id := range batch {
				failed[id] = err.Error()
			}
			continue
		}
		for _, c := range cards {
			if card := optionalStoreCard(images, c.StoreID, &c, failed); card != nil {
				out[c.StoreID] = card
			}
		}
	}
	for _, id := range ids {
		if out[id] == nil {
			if _, ok := failed[id]; !ok {
				failed[id] = "store card missing"
			}
		}
	}
	logStoreCardFailures(ctx, log, ids, failed)
	return out
}

func (h *App) storeCards(ctx context.Context, ids []uuid.UUID) map[uuid.UUID]*commonpb.StoreCard {
	return loadStoreCards(ctx, h.log, h.stores, h.images, ids)
}

func (h *App) designated(ctx context.Context, buyerIDs []ids.BuyerID) ([]*pb.DesignatedBuyer, error) {
	displays := make(map[ids.BuyerID]buyer.Display, len(buyerIDs))
	for start := 0; start < len(buyerIDs); start += buyer.MaxBatchSize {
		rows, err := h.buyers.BatchDisplay(ctx, buyerIDs[start:min(start+buyer.MaxBatchSize, len(buyerIDs))])
		if err != nil {
			return nil, apperr.WithCause(apperr.ForUser(apperr.KindUnavailable, text.CommonBuyersUnavailable(uitext.LocaleFrom(ctx))), err)
		}
		for _, d := range rows {
			displays[d.BuyerID] = d
		}
	}
	out := make([]*pb.DesignatedBuyer, 0, len(buyerIDs))
	for _, id := range buyerIDs {
		d, ok := displays[id]
		if !ok {
			return nil, fmt.Errorf("httpapi/coupon：名單裡的買家 %s 在 buyer 模組沒有資料", id)
		}
		if d.Deleted {
			continue
		}
		out = append(out, &pb.DesignatedBuyer{BuyerId: id.String(), Name: d.DisplayName})
	}
	return out, nil
}

func toCampaign(c coupon.Campaign, cards map[uuid.UUID]*commonpb.StoreCard) (*pb.Campaign, error) {
	amounts := rpc.NewAmounts(c.Currency)
	out := &pb.Campaign{
		Id: c.ID.String(), Title: c.Title, ThresholdAmount: amounts.Of(c.ThresholdAmount),
		TargetType: rpc.EnumToProto[pb.TargetType](c.TargetType),
		StartTime:  timestamppb.New(c.StartAt), EndTime: timestamppb.New(c.EndAt),
	}
	switch c.DiscountType {
	case coupon.DiscountCash:
		out.Discount = &pb.Campaign_Cash{Cash: &pb.CashDiscount{Amount: amounts.Of(c.DiscountAmount)}}
	case coupon.DiscountPercent:
		out.Discount = &pb.Campaign_Percent{Percent: &pb.PercentDiscount{Percent: c.DiscountPercent, MaxAmount: amounts.Of(c.MaxDiscountAmount)}}
	}
	if err := amounts.Err(); err != nil {
		return nil, err
	}
	if c.StoreID != nil {
		out.StoreId = c.StoreID.String()
		card := cards[*c.StoreID]
		if card != nil {
			out.Store = card
		}
	}
	return out, nil
}

func (h *App) sellerResponseStoreCard(ctx context.Context, st seller.Store) *commonpb.StoreCard {
	return h.storeCards(ctx, []uuid.UUID{st.StoreID})[st.StoreID]
}

func toVoucher(v coupon.VoucherView, cards map[uuid.UUID]*commonpb.StoreCard, checkout bool) (*pb.Voucher, error) {
	campaign, err := toCampaign(v.Campaign, cards)
	if err != nil {
		return nil, err
	}
	out := &pb.Voucher{
		Id: v.Voucher.ID.String(), Campaign: campaign,
		Status: rpc.EnumToProto[pb.VoucherStatus](v.Voucher.Status), Origin: rpc.EnumToProto[pb.VoucherOrigin](v.Voucher.Origin),
		Expired: v.Expired, CreateTime: timestamppb.New(v.Voucher.CreatedAt),
	}
	if checkout {
		amounts := rpc.NewAmounts(v.Campaign.Currency)
		out.EstimatedDiscount = amounts.Of(v.EstimatedDiscount)
		if err := amounts.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func toSellerCampaign(c coupon.Campaign, expired bool, storeCard *commonpb.StoreCard) (*pb.SellerCampaign, error) {
	cards := map[uuid.UUID]*commonpb.StoreCard{}
	if c.StoreID != nil && storeCard != nil {
		cards[*c.StoreID] = storeCard
	}
	campaign, err := toCampaign(c, cards)
	if err != nil {
		return nil, err
	}
	out := &pb.SellerCampaign{
		Campaign: campaign, Status: rpc.EnumToProto[pb.CampaignStatus](c.Status),
		Expired: expired, IssuedCount: c.IssuedCount, CreateTime: timestamppb.New(c.CreatedAt),
	}
	if c.TotalLimit != nil {
		l := *c.TotalLimit
		out.TotalIssueLimit = &l
	}
	if c.EndedAt != nil {
		out.EndedTime = timestamppb.New(*c.EndedAt)
	}
	return out, nil
}
