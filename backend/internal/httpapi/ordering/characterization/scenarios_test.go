//go:build integration

package characterization

import (
	"context"
	"errors"
	"slices"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/genproto/googleapis/type/money"

	ch "github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1alpha1"
)

const (
	price = int64(500)
	stock = int32(3)
)

func twd(units int64) *money.Money { return &money.Money{CurrencyCode: "TWD", Units: units} }

func destination() *commonpb.PostalAddress {
	return &commonpb.PostalAddress{RegionCode: "TW", PostalCode: "106", AdministrativeArea: "63000", Locality: "63000030", AddressLines: []string{"信義路 1 號"}}
}

func reasonOf(err error) string {
	var ce *connect.Error
	if !errors.As(err, &ce) {
		return ""
	}
	for _, detail := range ce.Details() {
		if v, e := detail.Value(); e == nil {
			if info, ok := v.(*errdetails.ErrorInfo); ok {
				return info.GetReason()
			}
		}
	}
	return ""
}

func wantReason(t ch.T, err error, code connect.Code, reason string) {
	t.Helper()
	if connect.CodeOf(err) != code || reasonOf(err) != reason {
		t.Fatalf("err = %v（code %v、reason %q），預期 %v %q", err, connect.CodeOf(err), reasonOf(err), code, reason)
	}
}

func wantCode(t ch.T, err error, code connect.Code) {
	t.Helper()
	if connect.CodeOf(err) != code {
		t.Fatalf("err = %v，預期 %v", err, code)
	}
}

func call[Req, Res any](ctx context.Context, t ch.T, rpc func(context.Context, *connect.Request[Req]) (*connect.Response[Res], error), msg *Req) *Res {
	t.Helper()
	res, err := rpc(ctx, connect.NewRequest(msg))
	if err != nil {
		t.Fatalf("%T：%v", msg, err)
	}
	return res.Msg
}

func preview(ctx context.Context, d *connectDriver, p Product, quantity int32) (*connect.Response[pb.PreviewCheckoutResponse], error) {
	return d.Client(ch.Buyer).PreviewCheckout(ctx, connect.NewRequest(&pb.PreviewCheckoutRequest{
		Items:       []*pb.CheckoutItemInput{{SkuId: p.SkuID.String(), Quantity: quantity, ExpectedUnitPrice: twd(p.Price)}},
		Destination: destination(),
	}))
}

func checkout(ctx context.Context, t ch.T, d *connectDriver, p Product) string {
	t.Helper()
	res, err := preview(ctx, d, p, 1)
	if err != nil || len(res.Msg.GetStores()) != 1 || len(res.Msg.GetStores()[0].GetShippingOptions()) == 0 {
		t.Fatalf("結帳預覽：%v %v", res, err)
	}
	store := res.Msg.GetStores()[0]
	confirmed := call(ctx, t, d.Client(ch.Buyer).ConfirmCheckout, &pb.ConfirmCheckoutRequest{
		IdempotencyKey: uuid.New().String(),
		Items:          []*pb.CheckoutItemInput{{SkuId: p.SkuID.String(), Quantity: 1, ExpectedUnitPrice: twd(p.Price)}},
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    destination(),
		StoreSelections: []*pb.CheckoutStoreSelectionInput{{
			StoreId: p.StoreID, ShippingOptionHandle: store.GetShippingOptions()[0].GetHandle(), ExpectedShippingFee: store.GetShippingOptions()[0].GetAmount(),
		}},
	})
	if len(confirmed.GetOrders()) != 1 || confirmed.GetOrders()[0].GetStatus() != pb.OrderStatus_ORDER_STATUS_PENDING_PAYMENT {
		t.Fatalf("結帳結果：%v", confirmed)
	}
	return confirmed.GetOrders()[0].GetOrderNo()
}

func buyerOrder(ctx context.Context, t ch.T, d *connectDriver, orderNo string) *pb.BuyerOrder {
	t.Helper()
	return call(ctx, t, d.Client(ch.Buyer).GetOrder, &pb.GetOrderRequest{OrderNo: orderNo}).GetOrder()
}

func sellerOrder(ctx context.Context, t ch.T, d *connectDriver, orderNo string) *pb.SellerOrder {
	t.Helper()
	return call(ctx, t, d.Client(ch.Seller).GetSellerOrder, &pb.GetSellerOrderRequest{OrderNo: orderNo}).GetOrder()
}

func wantStatus(ctx context.Context, t ch.T, d *connectDriver, orderNo string, want pb.OrderStatus) {
	t.Helper()
	buyer, seller := buyerOrder(ctx, t, d, orderNo), sellerOrder(ctx, t, d, orderNo)
	if buyer.GetStatus() != want || seller.GetStatus() != want {
		t.Fatalf("訂單 %s：買家看到 %v、賣家看到 %v，預期 %v", orderNo, buyer.GetStatus(), seller.GetStatus(), want)
	}
}

func paid(ctx context.Context, t ch.T, d *connectDriver) (string, Product) {
	t.Helper()
	p := d.NewProduct(ctx, t, ch.Seller, price, stock)
	orderNo := checkout(ctx, t, d, p)
	d.Pay(ctx, t, ch.Buyer, orderNo)
	wantStatus(ctx, t, d, orderNo, pb.OrderStatus_ORDER_STATUS_PAID)
	return orderNo, p
}

func ship(ctx context.Context, t ch.T, d *connectDriver, orderNo string) {
	t.Helper()
	res := call(ctx, t, d.Client(ch.Seller).ShipOrder, &pb.ShipOrderRequest{OrderNo: orderNo, Carrier: pb.Carrier_CARRIER_BLACK_CAT, TrackingNo: "TRK-1", RequestId: uuid.New().String()})
	if res.GetStatus() != pb.OrderStatus_ORDER_STATUS_SHIPPED || res.GetCompletionDueAt() == nil {
		t.Fatalf("出貨回應：%v", res)
	}
}

func shipped(ctx context.Context, t ch.T, d *connectDriver) (string, Product) {
	t.Helper()
	orderNo, p := paid(ctx, t, d)
	ship(ctx, t, d, orderNo)
	return orderNo, p
}

func awaitRefunded(ctx context.Context, t ch.T, d *connectDriver, orderNo string, amount int64) {
	t.Helper()
	var last []*pb.OrderRefund
	eventually(t, "退款完成", func() bool {
		last = buyerOrder(ctx, t, d, orderNo).GetRefunds()
		return len(last) == 1 && last[0].GetState() == pb.OrderRefundState_ORDER_REFUND_STATE_REFUNDED
	})
	if last[0].GetAmount().GetUnits() != amount {
		t.Fatalf("退款金額 %v，預期 %d", last[0].GetAmount(), amount)
	}
}

func orderNos[T interface{ GetOrderNo() string }](list []T) []string {
	out := make([]string, len(list))
	for i, o := range list {
		out[i] = o.GetOrderNo()
	}
	return out
}

func requestReturn(ctx context.Context, t ch.T, d *connectDriver, orderNo string, reason pb.ReturnReason) string {
	t.Helper()
	res := call(ctx, t, d.Client(ch.Buyer).CreateReturnRequest, &pb.CreateReturnRequestRequest{OrderNo: orderNo, Reason: reason, Description: "尺寸不合", RequestId: uuid.New().String()})
	got := res.GetAfterSale()
	if got.GetReturnRequest().GetStatus() != pb.ReturnRequestStatus_RETURN_REQUEST_STATUS_REQUESTED || got.GetOrderNo() != orderNo {
		t.Fatalf("退貨申請回應：%v", got)
	}
	return got.GetId()
}

var scenarios = []ch.Scenario[*connectDriver]{
	{Name: "anonymous callers are rejected", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		c := d.Client(ch.Anonymous)
		_, err := c.ListOrders(ctx, connect.NewRequest(&pb.ListOrdersRequest{}))
		wantCode(t, err, connect.CodeUnauthenticated)
		_, err = c.GetOrder(ctx, connect.NewRequest(&pb.GetOrderRequest{OrderNo: "O1"}))
		wantCode(t, err, connect.CodeUnauthenticated)
		_, err = c.ListSellerOrders(ctx, connect.NewRequest(&pb.ListSellerOrdersRequest{}))
		wantCode(t, err, connect.CodeUnauthenticated)
	}},
	{Name: "checkout, payment, shipment, receipt confirmation and completion", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		p := d.NewProduct(ctx, t, ch.Seller, price, stock)
		orderNo := checkout(ctx, t, d, p)
		wantStatus(ctx, t, d, orderNo, pb.OrderStatus_ORDER_STATUS_PENDING_PAYMENT)
		if o := buyerOrder(ctx, t, d, orderNo); o.GetTimeline().GetPaymentDueAt() == nil || len(o.GetLines()) != 1 || o.GetLines()[0].GetSkuId() != p.SkuID.String() || o.GetStore().GetId() != p.StoreID {
			t.Fatalf("待付款訂單詳情：%v", o)
		}

		d.Pay(ctx, t, ch.Buyer, orderNo)
		wantStatus(ctx, t, d, orderNo, pb.OrderStatus_ORDER_STATUS_PAID)
		if o := sellerOrder(ctx, t, d, orderNo); o.GetTimeline().GetPaidAt() == nil || o.GetTimeline().GetHandlingDueAt() == nil || o.GetBuyer().GetBuyerId() != d.BuyerID(ch.Buyer) {
			t.Fatalf("已付款的賣家詳情：%v", o)
		}
		if counts := call(ctx, t, d.Client(ch.Seller).GetSellerOrderStatusCounts, &pb.GetSellerOrderStatusCountsRequest{}); counts.GetPendingShipment() != 1 {
			t.Fatalf("賣家待出貨數：%v", counts)
		}

		ship(ctx, t, d, orderNo)
		wantStatus(ctx, t, d, orderNo, pb.OrderStatus_ORDER_STATUS_SHIPPED)
		if o := buyerOrder(ctx, t, d, orderNo); len(o.GetShipments()) != 1 || o.GetShipments()[0].GetTrackingNo() != "TRK-1" {
			t.Fatalf("出貨後的買家詳情：%v", o)
		}

		received := call(ctx, t, d.Client(ch.Buyer).ConfirmReceipt, &pb.ConfirmReceiptRequest{OrderNo: orderNo})
		if received.GetReceiptConfirmedAt() == nil || received.GetStatus() != pb.OrderStatus_ORDER_STATUS_SHIPPED {
			t.Fatalf("確認收貨回應：%v", received)
		}
		d.Advance(8 * 24 * time.Hour)
		d.CompleteDueOrders(ctx, t)
		wantStatus(ctx, t, d, orderNo, pb.OrderStatus_ORDER_STATUS_COMPLETED)
		counts := call(ctx, t, d.Client(ch.Buyer).GetOrderStatusCounts, &pb.GetOrderStatusCountsRequest{})
		if counts.GetCompleted() != 1 || counts.GetPaid() != 0 || counts.GetShipped() != 0 {
			t.Fatalf("買家狀態數：%v", counts)
		}
	}},
	{Name: "unpaid orders are cancelled on timeout and the stock comes back", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		p := d.NewProduct(ctx, t, ch.Seller, price, 1)
		orderNo := checkout(ctx, t, d, p)
		_, err := preview(ctx, d, p, 1)
		wantReason(t, err, connect.CodeFailedPrecondition, "OUT_OF_STOCK")

		d.CancelExpiredPayments(ctx, t)
		wantStatus(ctx, t, d, orderNo, pb.OrderStatus_ORDER_STATUS_PENDING_PAYMENT)

		d.Advance(31 * time.Minute)
		d.CancelExpiredPayments(ctx, t)
		wantStatus(ctx, t, d, orderNo, pb.OrderStatus_ORDER_STATUS_CANCELLED)
		c := buyerOrder(ctx, t, d, orderNo).GetCancellation()
		if c.GetRole() != pb.OrderCancellationRole_ORDER_CANCELLATION_ROLE_SYSTEM || c.GetReason() != pb.OrderCancellationReason_ORDER_CANCELLATION_REASON_PAYMENT_TIMEOUT {
			t.Fatalf("取消紀錄：%v", c)
		}
		if _, err := preview(ctx, d, p, 1); err != nil {
			t.Fatalf("庫存應已歸還：%v", err)
		}
	}},
	{Name: "the buyer cancels a paid order and is refunded", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		orderNo, p := paid(ctx, t, d)
		res := call(ctx, t, d.Client(ch.Buyer).CancelOrder, &pb.CancelOrderRequest{OrderNo: orderNo})
		if res.GetStatus() != pb.OrderStatus_ORDER_STATUS_CANCELLED || !slices.Equal(res.GetCancelledOrderNos(), []string{orderNo}) {
			t.Fatalf("取消回應：%v", res)
		}
		wantStatus(ctx, t, d, orderNo, pb.OrderStatus_ORDER_STATUS_CANCELLED)
		if c := sellerOrder(ctx, t, d, orderNo).GetCancellation(); c.GetRole() != pb.OrderCancellationRole_ORDER_CANCELLATION_ROLE_BUYER {
			t.Fatalf("取消紀錄：%v", c)
		}
		awaitRefunded(ctx, t, d, orderNo, buyerOrder(ctx, t, d, orderNo).GetAmounts().GetPayableAmount().GetUnits())
		if _, err := preview(ctx, d, p, stock); err != nil {
			t.Fatalf("庫存應已歸還：%v", err)
		}
	}},
	{Name: "the seller cancels a paid order with a reason", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		orderNo, _ := paid(ctx, t, d)
		_, err := d.Client(ch.Seller).CancelSellerOrder(ctx, connect.NewRequest(&pb.CancelSellerOrderRequest{OrderNo: orderNo, Remark: " ", RequestId: uuid.New().String()}))
		wantReason(t, err, connect.CodeInvalidArgument, "CANCEL_REASON_REQUIRED")
		res := call(ctx, t, d.Client(ch.Seller).CancelSellerOrder, &pb.CancelSellerOrderRequest{OrderNo: orderNo, Remark: "缺貨", RequestId: uuid.New().String()})
		if res.GetStatus() != pb.OrderStatus_ORDER_STATUS_CANCELLED {
			t.Fatalf("取消回應：%v", res)
		}
		if c := buyerOrder(ctx, t, d, orderNo).GetCancellation(); c.GetRole() != pb.OrderCancellationRole_ORDER_CANCELLATION_ROLE_SELLER || c.GetRemark() != "缺貨" {
			t.Fatalf("取消紀錄：%v", c)
		}
		awaitRefunded(ctx, t, d, orderNo, buyerOrder(ctx, t, d, orderNo).GetAmounts().GetPayableAmount().GetUnits())
	}},
	{Name: "a shipped order cannot be cancelled", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		orderNo, _ := shipped(ctx, t, d)
		_, err := d.Client(ch.Seller).CancelSellerOrder(ctx, connect.NewRequest(&pb.CancelSellerOrderRequest{OrderNo: orderNo, Remark: "缺貨", RequestId: uuid.New().String()}))
		wantReason(t, err, connect.CodeFailedPrecondition, "ORDER_STATUS_INVALID")
		_, err = d.Client(ch.Buyer).CancelOrder(ctx, connect.NewRequest(&pb.CancelOrderRequest{OrderNo: orderNo}))
		wantReason(t, err, connect.CodeFailedPrecondition, "ORDER_STATUS_INVALID")
		wantStatus(ctx, t, d, orderNo, pb.OrderStatus_ORDER_STATUS_SHIPPED)
	}},
	{Name: "a return is approved, shipped back, received and refunded", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		orderNo, _ := shipped(ctx, t, d)
		id := requestReturn(ctx, t, d, orderNo, pb.ReturnReason_RETURN_REASON_CHANGE_OF_MIND)
		approved := call(ctx, t, d.Client(ch.Seller).ApproveReturnRequest, &pb.ApproveReturnRequestRequest{
			ReturnRequestId: id,
			ReturnAddress:   &pb.ReturnAddress{ReceiverName: "退貨窗口", ReceiverPhone: "0912345678", Address: destination()},
			ShippingPayer:   pb.ReturnShippingPayer_RETURN_SHIPPING_PAYER_BUYER,
		}).GetAfterSale().GetReturnRequest()
		if approved.GetStatus() != pb.ReturnRequestStatus_RETURN_REQUEST_STATUS_APPROVED || approved.GetShipBackDueAt() == nil {
			t.Fatalf("同意退貨：%v", approved)
		}
		back := call(ctx, t, d.Client(ch.Buyer).ShipReturn, &pb.ShipReturnRequest{ReturnRequestId: id, Carrier: pb.Carrier_CARRIER_BLACK_CAT, TrackingNo: "BACK-1"}).GetAfterSale().GetReturnRequest()
		if back.GetStatus() != pb.ReturnRequestStatus_RETURN_REQUEST_STATUS_SHIPPED_BACK || back.GetReturnTrackingNo() != "BACK-1" {
			t.Fatalf("寄回：%v", back)
		}
		payable := buyerOrder(ctx, t, d, orderNo).GetAmounts().GetPayableAmount()
		received := call(ctx, t, d.Client(ch.Seller).ConfirmReturnReceipt, &pb.ConfirmReturnReceiptRequest{ReturnRequestId: id, RefundAmount: payable}).GetAfterSale().GetReturnRequest()
		if received.GetStatus() != pb.ReturnRequestStatus_RETURN_REQUEST_STATUS_RECEIVED || received.GetRefundAmount().GetUnits() != payable.GetUnits() {
			t.Fatalf("收到退貨：%v", received)
		}
		awaitRefunded(ctx, t, d, orderNo, payable.GetUnits())
		list := call(ctx, t, d.Client(ch.Seller).ListSellerAfterSales, &pb.ListSellerAfterSalesRequest{}).GetAfterSales()
		if len(list) != 1 || list[0].GetSummary().GetId() != id || list[0].GetSummary().GetReturnStatus() != pb.ReturnRequestStatus_RETURN_REQUEST_STATUS_RECEIVED {
			t.Fatalf("賣家售後列表：%v", list)
		}
	}},
	{Name: "the seller rejects a return", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		orderNo, _ := shipped(ctx, t, d)
		id := requestReturn(ctx, t, d, orderNo, pb.ReturnReason_RETURN_REASON_CHANGE_OF_MIND)
		_, err := d.Client(ch.Buyer).CreateReturnRequest(ctx, connect.NewRequest(&pb.CreateReturnRequestRequest{OrderNo: orderNo, Reason: pb.ReturnReason_RETURN_REASON_CHANGE_OF_MIND, RequestId: uuid.New().String()}))
		wantReason(t, err, connect.CodeFailedPrecondition, "AFTER_SALE_ALREADY_OPEN")
		rejected := call(ctx, t, d.Client(ch.Seller).RejectReturnRequest, &pb.RejectReturnRequestRequest{ReturnRequestId: id, Reason: "超過約定"}).GetAfterSale().GetReturnRequest()
		if rejected.GetStatus() != pb.ReturnRequestStatus_RETURN_REQUEST_STATUS_REJECTED || rejected.GetRejectReason() != "超過約定" {
			t.Fatalf("拒絕退貨：%v", rejected)
		}
		got := call(ctx, t, d.Client(ch.Buyer).GetAfterSale, &pb.GetAfterSaleRequest{AfterSaleId: id}).GetAfterSale()
		if got.GetReturnRequest().GetRejectReason() != "超過約定" || len(buyerOrder(ctx, t, d, orderNo).GetRefunds()) != 0 {
			t.Fatalf("買家看到的拒絕：%v", got)
		}

		defective := requestReturn(ctx, t, d, orderNo, pb.ReturnReason_RETURN_REASON_DEFECTIVE)
		_, err = d.Client(ch.Seller).RejectReturnRequest(ctx, connect.NewRequest(&pb.RejectReturnRequestRequest{ReturnRequestId: defective, Reason: "不接受"}))
		wantReason(t, err, connect.CodeFailedPrecondition, "RETURN_REJECTION_NOT_ALLOWED")
	}},
	{Name: "a parcel reported as not received is refunded once the seller approves", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		orderNo, _ := shipped(ctx, t, d)
		_, err := d.Client(ch.Buyer).ReportNotReceived(ctx, connect.NewRequest(&pb.ReportNotReceivedRequest{OrderNo: orderNo, RequestId: uuid.New().String()}))
		wantReason(t, err, connect.CodeFailedPrecondition, "NOT_RECEIVED_TOO_EARLY")
		d.Advance(30 * 24 * time.Hour)
		report := call(ctx, t, d.Client(ch.Buyer).ReportNotReceived, &pb.ReportNotReceivedRequest{OrderNo: orderNo, Description: "沒收到", RequestId: uuid.New().String()}).GetAfterSale()
		if report.GetNotReceivedReport().GetStatus() != pb.NotReceivedReportStatus_NOT_RECEIVED_REPORT_STATUS_REPORTED {
			t.Fatalf("申報未收到：%v", report)
		}
		approved := call(ctx, t, d.Client(ch.Seller).ApproveNotReceivedReport, &pb.ApproveNotReceivedReportRequest{ReportId: report.GetId()}).GetAfterSale().GetNotReceivedReport()
		if approved.GetStatus() != pb.NotReceivedReportStatus_NOT_RECEIVED_REPORT_STATUS_APPROVED {
			t.Fatalf("同意未收到：%v", approved)
		}
		awaitRefunded(ctx, t, d, orderNo, buyerOrder(ctx, t, d, orderNo).GetAmounts().GetPayableAmount().GetUnits())
	}},
	{Name: "lists and details for the buyer and the seller", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		first, p := paid(ctx, t, d)
		second := checkout(ctx, t, d, p)

		mine := call(ctx, t, d.Client(ch.Buyer).ListOrders, &pb.ListOrdersRequest{PageSize: 1})
		older := call(ctx, t, d.Client(ch.Buyer).ListOrders, &pb.ListOrdersRequest{PageSize: 1, PageToken: mine.GetNextPageToken()})
		if !slices.Equal(orderNos(mine.GetOrders()), []string{second}) || !slices.Equal(orderNos(older.GetOrders()), []string{first}) || older.GetNextPageToken() != "" {
			t.Fatalf("買家列表：%v／%v", mine, older)
		}
		onlyPaid := call(ctx, t, d.Client(ch.Buyer).ListOrders, &pb.ListOrdersRequest{Statuses: []pb.OrderStatus{pb.OrderStatus_ORDER_STATUS_PAID}})
		if !slices.Equal(orderNos(onlyPaid.GetOrders()), []string{first}) {
			t.Fatalf("依狀態篩選：%v", onlyPaid)
		}

		sellerList := call(ctx, t, d.Client(ch.Seller).ListSellerOrders, &pb.ListSellerOrdersRequest{})
		if !slices.Equal(orderNos(sellerList.GetOrders()), []string{second, first}) || sellerList.GetOrders()[0].GetBuyer().GetBuyerId() != d.BuyerID(ch.Buyer) {
			t.Fatalf("賣家列表：%v", sellerList)
		}
		if got := sellerOrder(ctx, t, d, first); got.GetOrderNo() != first || len(got.GetLines()) != 1 {
			t.Fatalf("賣家詳情：%v", got)
		}
	}},
	{Name: "other buyers and sellers cannot read or change an order", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		orderNo, _ := paid(ctx, t, d)
		_, err := d.Client(ch.Buyer2).GetOrder(ctx, connect.NewRequest(&pb.GetOrderRequest{OrderNo: orderNo}))
		wantCode(t, err, connect.CodeNotFound)
		_, err = d.Client(ch.Buyer2).CancelOrder(ctx, connect.NewRequest(&pb.CancelOrderRequest{OrderNo: orderNo}))
		wantCode(t, err, connect.CodeNotFound)
		_, err = d.Client(ch.Seller2).GetSellerOrder(ctx, connect.NewRequest(&pb.GetSellerOrderRequest{OrderNo: orderNo}))
		wantCode(t, err, connect.CodeNotFound)
		_, err = d.Client(ch.Seller2).ShipOrder(ctx, connect.NewRequest(&pb.ShipOrderRequest{OrderNo: orderNo, Carrier: pb.Carrier_CARRIER_BLACK_CAT, TrackingNo: "X", RequestId: uuid.New().String()}))
		wantCode(t, err, connect.CodeNotFound)
		if got := call(ctx, t, d.Client(ch.Buyer2).ListOrders, &pb.ListOrdersRequest{}); len(got.GetOrders()) != 0 {
			t.Fatalf("別的買家看得到：%v", got)
		}
		if got := call(ctx, t, d.Client(ch.Seller2).ListSellerOrders, &pb.ListSellerOrdersRequest{}); len(got.GetOrders()) != 0 {
			t.Fatalf("別的賣家看得到：%v", got)
		}
		wantStatus(ctx, t, d, orderNo, pb.OrderStatus_ORDER_STATUS_PAID)
	}},
}
