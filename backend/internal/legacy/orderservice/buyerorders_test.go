package orderservice

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"

	orderpb "github.com/Will413028/hawkr/backend/internal/legacy/gen/order"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/order/orderconnect"
)

type fakeBuyerOrders struct {
	orderconnect.OrderServiceClient
	rfq  *orderpb.CreateRfqOrderResponse
	err  error
	seen *seenBuyerCalls
}

type seenBuyerCalls struct {
	rfq *orderpb.CreateRfqOrderRequest
}

func (f fakeBuyerOrders) CreateRfqOrder(_ context.Context, req *connect.Request[orderpb.CreateRfqOrderRequest]) (*connect.Response[orderpb.CreateRfqOrderResponse], error) {
	f.seen.rfq = req.Msg
	if f.err != nil {
		return nil, f.err
	}
	return connect.NewResponse(f.rfq), nil
}

func rfqCommand() RfqOrderCommand {
	return RfqOrderCommand{AcceptanceID: 99, BuyerID: 7, StoreID: 5, TotalAmount: 1100, ShippingFee: 100, UnitPrice: 1000, SkuName: "高麗菜 12.5 公斤", Lane: "PLATFORM"}
}

func TestCreateRfqOrder(t *testing.T) {
	seen := &seenBuyerCalls{}
	f := fakeBuyerOrders{seen: seen, rfq: &orderpb.CreateRfqOrderResponse{Data: &orderpb.CreateRfqOrderData{OrderNo: "O9", PaymentDeadline: "2026-11-20T10:00:00Z", Replayed: true}}}
	got, err := (&Client{rpc: f}).CreateRfqOrder(context.Background(), rfqCommand())
	if err != nil {
		t.Fatal(err)
	}
	if got.OrderNo != "O9" || !got.Replayed || got.PaymentDeadline.IsZero() || got.Code != 0 {
		t.Fatalf("result = %+v", got)
	}
	r := seen.rfq
	if r.GetAcceptanceId() != "99" || r.GetBuyerId() != 7 || r.GetStoreId() != "5" || r.GetTotalAmount() != "1100" || r.GetShippingFee() != "100" ||
		r.GetUnitPrice() != "1000" || r.GetSkuName() != "高麗菜 12.5 公斤" || r.GetLane() != "PLATFORM" || r.GetSkuId() != "" || r.GetDeliveryTemp() != "" {
		t.Fatalf("request = %v", r)
	}
}

func TestCreateRfqOrderKeepsRejectionCodeAndRejectsBadInput(t *testing.T) {
	f := fakeBuyerOrders{seen: &seenBuyerCalls{}, rfq: &orderpb.CreateRfqOrderResponse{Code: 4001, Message: "rejected"}}
	got, err := (&Client{rpc: f}).CreateRfqOrder(context.Background(), rfqCommand())
	if err != nil || got.Code != 4001 || got.Message != "rejected" || got.OrderNo != "" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	f.rfq = &orderpb.CreateRfqOrderResponse{Data: &orderpb.CreateRfqOrderData{OrderNo: "O9", PaymentDeadline: "tomorrow"}}
	if _, err := (&Client{rpc: f}).CreateRfqOrder(context.Background(), rfqCommand()); err == nil {
		t.Error("bad deadline accepted")
	}
	f.rfq = &orderpb.CreateRfqOrderResponse{}
	if _, err := (&Client{rpc: f}).CreateRfqOrder(context.Background(), rfqCommand()); err == nil {
		t.Error("success without order number accepted")
	}
	f.err = errors.New("offline")
	if _, err := (&Client{rpc: f}).CreateRfqOrder(context.Background(), rfqCommand()); err == nil {
		t.Error("transport error swallowed")
	}
	for name, mutate := range map[string]func(*RfqOrderCommand){
		"acceptance": func(c *RfqOrderCommand) { c.AcceptanceID = 0 },
		"buyer":      func(c *RfqOrderCommand) { c.BuyerID = 0 },
		"store":      func(c *RfqOrderCommand) { c.StoreID = 0 },
		"sku name":   func(c *RfqOrderCommand) { c.SkuName = " " },
		"lane":       func(c *RfqOrderCommand) { c.Lane = "" },
	} {
		cmd := rfqCommand()
		mutate(&cmd)
		if _, err := (&Client{rpc: fakeBuyerOrders{seen: &seenBuyerCalls{}}}).CreateRfqOrder(context.Background(), cmd); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
