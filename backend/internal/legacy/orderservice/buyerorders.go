package orderservice

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect"

	orderpb "github.com/Will413028/hawkr/backend/internal/legacy/gen/order"
)

type RfqOrderCommand struct {
	AcceptanceID int64
	BuyerID      int64

	StoreID int64

	TotalAmount int64
	ShippingFee int64
	UnitPrice   int64

	SkuName string
	Lane    string
}

type RfqOrderResult struct {
	Code            int32
	Message         string
	OrderNo         string
	PaymentDeadline time.Time
	Replayed        bool
}

func (c *Client) CreateRfqOrder(ctx context.Context, cmd RfqOrderCommand) (RfqOrderResult, error) {
	if cmd.AcceptanceID <= 0 || cmd.BuyerID <= 0 || cmd.StoreID <= 0 || cmd.TotalAmount < 0 || cmd.ShippingFee < 0 || cmd.UnitPrice < 0 || strings.TrimSpace(cmd.SkuName) == "" || cmd.Lane == "" {
		return RfqOrderResult{}, fmt.Errorf("orderservice：CreateRfqOrder 命令不完整")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	resp, err := c.rpc.CreateRfqOrder(ctx, connect.NewRequest(&orderpb.CreateRfqOrderRequest{
		AcceptanceId: strconv.FormatInt(cmd.AcceptanceID, 10),
		BuyerId:      cmd.BuyerID,
		StoreId:      strconv.FormatInt(cmd.StoreID, 10),
		TotalAmount:  strconv.FormatInt(cmd.TotalAmount, 10),
		ShippingFee:  strconv.FormatInt(cmd.ShippingFee, 10),
		SkuName:      cmd.SkuName,
		UnitPrice:    strconv.FormatInt(cmd.UnitPrice, 10),
		Lane:         cmd.Lane,
	}))
	if err != nil {
		return RfqOrderResult{}, fmt.Errorf("orderservice：CreateRfqOrder：%w", err)
	}
	out := RfqOrderResult{Code: resp.Msg.GetCode(), Message: resp.Msg.GetMessage()}
	if out.Code != 0 {
		return out, nil
	}
	data := resp.Msg.GetData()
	if data.GetOrderNo() == "" {
		return RfqOrderResult{}, fmt.Errorf("orderservice：CreateRfqOrder 成功但沒有訂單號")
	}
	out.OrderNo, out.Replayed = data.GetOrderNo(), data.GetReplayed()
	if deadline := data.GetPaymentDeadline(); deadline != "" {
		parsed, err := time.Parse(time.RFC3339, deadline)
		if err != nil {
			return RfqOrderResult{}, fmt.Errorf("orderservice：付款期限不合法 %q：%w", deadline, err)
		}
		out.PaymentDeadline = parsed
	}
	return out, nil
}
