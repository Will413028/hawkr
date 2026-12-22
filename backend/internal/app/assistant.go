package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

type assistantOrderReads interface {
	BuyerOrders(ctx context.Context, buyerID int64, statuses []ordering.Status, page, size int) ([]ordering.BuyerOrderSummary, error)
	BuyerOrder(ctx context.Context, buyerID int64, orderNo string) (ordering.BuyerOrderDetail, error)
}

type assistantStores interface {
	StoreCards(ctx context.Context, storeIDs []int64) ([]seller.StoreCard, error)
}

type assistantOrders struct {
	orders assistantOrderReads
	stores assistantStores
}

var _ assistant.OrderReader = assistantOrders{}

func (a assistantOrders) storeNames(ctx context.Context, storeIDs []int64) (map[int64]string, error) {
	names := make(map[int64]string, len(storeIDs))
	if len(storeIDs) == 0 {
		return names, nil
	}
	cards, err := a.stores.StoreCards(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	for _, c := range cards {
		if c.Name != nil {
			names[c.StoreID] = *c.Name
		}
	}
	return names, nil
}

func orderStatusFilter(raw string) []ordering.Status {
	var out []ordering.Status
	for part := range strings.SplitSeq(raw, ",") {
		if code := strings.TrimSpace(part); code != "" {
			out = append(out, ordering.Status(code))
		}
	}
	return out
}

func (a assistantOrders) MyOrders(ctx context.Context, buyerID int64, statusFilter string, page, pageSize int) ([]assistant.BuyerOrder, error) {
	rows, err := a.orders.BuyerOrders(ctx, buyerID, orderStatusFilter(statusFilter), page, pageSize)
	if err != nil {
		return nil, err
	}
	storeIDs := make([]int64, 0, len(rows))
	for _, r := range rows {
		storeIDs = append(storeIDs, r.StoreID)
	}
	names, err := a.storeNames(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	out := make([]assistant.BuyerOrder, 0, len(rows))
	for _, r := range rows {
		out = append(out, assistant.BuyerOrder{OrderNo: r.OrderNo, Status: string(r.Status), SellerName: names[r.StoreID], Amount: r.PayableAmount, CreateTime: r.PlacedAt, ItemCount: r.ItemCount})
	}
	return out, nil
}

func (a assistantOrders) OrderDetail(ctx context.Context, buyerID int64, orderNo string) (assistant.BuyerOrderDetail, error) {
	d, err := a.orders.BuyerOrder(ctx, buyerID, orderNo)
	if err != nil {
		if errors.Is(err, ordering.ErrOrderNotFound) {
			return assistant.BuyerOrderDetail{}, fmt.Errorf("%w: %w", assistant.ErrOrderNotFound, err)
		}
		return assistant.BuyerOrderDetail{}, err
	}
	names, err := a.storeNames(ctx, []int64{d.StoreID})
	if err != nil {
		return assistant.BuyerOrderDetail{}, err
	}
	return assistant.BuyerOrderDetail{
		OrderNo: d.OrderNo, Status: string(d.Status), SellerName: names[d.StoreID], ShippingMethod: d.ShippingOptionName,
		RecipientName: d.ReceiverName, Amount: d.PayableAmount, CreateTime: d.PlacedAt, ShippingFee: d.ShippingFee,
	}, nil
}
