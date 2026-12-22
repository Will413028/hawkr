package orderservice

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"
	"unicode/utf8"
	"uuid"

	"connectrpc.com/connect"

	orderpb "github.com/Will413028/hawkr/backend/internal/legacy/gen/order"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/order/orderconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/grpcclient"
)

const timeout = 5 * time.Second

type Client struct {
	rpc orderconnect.OrderServiceClient
}

func New(addr, secret string) (*Client, error) {
	if addr == "" {
		return nil, fmt.Errorf("orderservice：缺少位址")
	}
	return &Client{rpc: orderconnect.NewOrderServiceClient(grpcclient.HTTPClient(), "http://"+addr, connect.WithGRPC(), connect.WithInterceptors(grpcclient.Signer(secret, nil)))}, nil
}

var ErrOrderNotFound = errors.New("orderservice：訂單不存在")

const grpcNotFound = 404

const (
	maxReviewOrderNoRunes = 64
	maxReviewSkuNameRunes = 255
)

type ReviewOrder struct {
	OrderNo     string
	BuyerID     int64
	StoreID     int64
	Status      string
	CompletedAt time.Time
	Items       []ReviewOrderItem
}

type ReviewOrderItem struct {
	OrderItemID int64
	ProductID   uuid.UUID
	SkuName     string
	ImageKey    string
	Price       int64
}

func (c *Client) OrderForReview(ctx context.Context, orderNo string) (ReviewOrder, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	resp, err := c.rpc.GetOrderForReview(ctx, connect.NewRequest(&orderpb.GetOrderForReviewRequest{OrderNo: orderNo}))
	if err != nil {
		return ReviewOrder{}, fmt.Errorf("orderservice：GetOrderForReview：%w", err)
	}
	switch code := resp.Msg.GetCode(); {
	case code == grpcNotFound:
		return ReviewOrder{}, ErrOrderNotFound
	case code != 0:
		return ReviewOrder{}, fmt.Errorf("orderservice：GetOrderForReview code=%d", code)
	}
	data := resp.Msg.GetData()
	if data == nil {
		return ReviewOrder{}, fmt.Errorf("orderservice：GetOrderForReview 缺少 data")
	}
	buyerID, err := positiveID(data.GetBuyerId())
	if err != nil {
		return ReviewOrder{}, fmt.Errorf("orderservice：買家 ID 不合法: %q", data.GetBuyerId())
	}
	storeID, err := positiveID(data.GetStoreId())
	if err != nil {
		return ReviewOrder{}, err
	}
	completedAt, err := time.Parse(time.RFC3339Nano, data.GetCompletedAt())
	if err != nil {
		return ReviewOrder{}, fmt.Errorf("orderservice：完成時間不合法: %q", data.GetCompletedAt())
	}
	if data.GetOrderNo() == "" || data.GetStatus() == "" {
		return ReviewOrder{}, fmt.Errorf("orderservice：訂單號或狀態缺失")
	}
	if data.GetOrderNo() != orderNo {
		return ReviewOrder{}, fmt.Errorf("orderservice：回應的訂單號 %q 不是請求的 %q", data.GetOrderNo(), orderNo)
	}
	if utf8.RuneCountInString(data.GetOrderNo()) > maxReviewOrderNoRunes {
		return ReviewOrder{}, fmt.Errorf("orderservice：訂單號超過 %d 字元", maxReviewOrderNoRunes)
	}
	out := ReviewOrder{OrderNo: data.GetOrderNo(), BuyerID: buyerID, StoreID: storeID, Status: data.GetStatus(), CompletedAt: completedAt.UTC(), Items: make([]ReviewOrderItem, 0, len(resp.Msg.GetItems()))}
	for _, item := range resp.Msg.GetItems() {
		itemID, err := positiveID(item.GetOrderItemId())
		if err != nil {
			return ReviewOrder{}, fmt.Errorf("orderservice：訂單項目 ID 不合法: %q", item.GetOrderItemId())
		}
		productID, err := optionalUUID(item.GetProductId())
		if err != nil {
			return ReviewOrder{}, fmt.Errorf("orderservice：商品 ID 不合法: %q", item.GetProductId())
		}
		price, err := nonnegativeAmount(item.GetPrice())
		if err != nil {
			return ReviewOrder{}, err
		}
		if !utf8.ValidString(item.GetSkuName()) || utf8.RuneCountInString(item.GetSkuName()) > maxReviewSkuNameRunes {
			return ReviewOrder{}, fmt.Errorf("orderservice：訂單項目 %d 的規格名稱不合法", itemID)
		}
		if !utf8.ValidString(item.GetImageObjectKey()) {
			return ReviewOrder{}, fmt.Errorf("orderservice：訂單項目 %d 的商品圖鍵不合法", itemID)
		}
		out.Items = append(out.Items, ReviewOrderItem{OrderItemID: itemID, ProductID: productID, SkuName: item.GetSkuName(), ImageKey: item.GetImageObjectKey(), Price: price})
	}
	return out, nil
}

func optionalUUID(raw string) (uuid.UUID, error) {
	if raw == "" {
		return uuid.Nil(), nil
	}
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil() {
		return uuid.Nil(), fmt.Errorf("orderservice：不是合法的 UUID: %q", raw)
	}
	return id, nil
}

func positiveID(raw string) (int64, error) {
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("orderservice：店家 ID 不合法: %q", raw)
	}
	return v, nil
}

func nonnegativeAmount(raw string) (int64, error) {
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("orderservice：金額不合法: %q", raw)
	}
	return v, nil
}
