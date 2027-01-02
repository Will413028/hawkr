//go:build integration

package refusal_test

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	moneypb "google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1/orderingv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/httpapitest"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/orderfixture"
)

const orderingApp = "ordering.v1.OrderingAppService"

func orderingCases() map[string]caseSetup {
	orderNoField := func(method string) string { return key(orderingApp, method, "order_no") }
	return map[string]caseSetup{
		orderNoField("CancelOrder"):                                           cancelOrderCase,
		orderNoField("CancelSellerOrder"):                                     cancelSellerOrderCase,
		orderNoField("ConfirmReceipt"):                                        confirmReceiptCase,
		orderNoField("CreateReturnRequest"):                                   createReturnOrderCase,
		orderNoField("GetOrder"):                                              getOrderCase,
		orderNoField("GetSellerOrder"):                                        getSellerOrderCase,
		orderNoField("RefundSellerOrder"):                                     refundSellerOrderCase,
		orderNoField("ReportNotReceived"):                                     reportNotReceivedCase,
		orderNoField("RevealRecipientContact"):                                revealRecipientContactCase,
		orderNoField("ShipOrder"):                                             shipOrderCase,
		key(orderingApp, "ApproveNotReceivedReport", "report_id"):             approveNotReceivedCase,
		key(orderingApp, "ApproveReturnRequest", "return_label.staged_token"): approveReturnLabelCase,
		key(orderingApp, "ApproveReturnRequest", "return_request_id"):         approveReturnCase,
		key(orderingApp, "ConfirmCheckout", "voucher_id"):                     confirmCheckoutCase,
		key(orderingApp, "ConfirmReturnReceipt", "evidence_staged_tokens"):    confirmReturnEvidenceCase,
		key(orderingApp, "ConfirmReturnReceipt", "return_request_id"):         confirmReturnCase,
		key(orderingApp, "CreateReturnRequest", "evidence_staged_tokens"):     createReturnEvidenceCase,
		key(orderingApp, "ExtendReturnConfirmation", "return_request_id"):     extendReturnCase,
		key(orderingApp, "GetAfterSale", "after_sale_id"):                     getAfterSaleCase,
		key(orderingApp, "GetSellerAfterSale", "after_sale_id"):               getSellerAfterSaleCase,
		key(orderingApp, "ListSellerOrders", "buyer_id"):                      listSellerOrdersCase,
		key(orderingApp, "PreviewCheckout", "voucher_id"):                     previewCheckoutCase,
		key(orderingApp, "RefundReturnWithoutShipping", "return_request_id"):  refundWithoutShippingCase,
		key(orderingApp, "RejectNotReceivedReport", "report_id"):              rejectNotReceivedCase,
		key(orderingApp, "RejectReturnRequest", "return_request_id"):          rejectReturnCase,
		key(orderingApp, "ShipReturn", "return_request_id"):                   shipReturnCase,
		key(orderingApp, "WithdrawAfterSale", "after_sale_id"):                withdrawAfterSaleCase,
		"GET /api/files/app/after_sale_evidence/{evidence} evidence":          evidenceFileCase,
	}
}

func (w *world) ordering() orderingv1connect.OrderingAppServiceClient {
	return orderingv1connect.NewOrderingAppServiceClient(w.http, w.base)
}

type placed struct {
	id, orderNo, receiver string
}

func (w *world) order(t *testing.T, buyer, seller actor, status string) placed {
	t.Helper()
	at := time.Now().Add(-10 * 24 * time.Hour)
	if status == "PENDING_PAYMENT" {
		at = time.Now().Add(time.Hour)
	}
	id, err := orderfixture.Insert(context.Background(), w.d, orderfixture.Order{
		StoreID: seller.store, BuyerID: buyer.buyer, Payable: 460, Status: status, CompletedAt: at,
	})
	if err != nil {
		t.Fatal(err)
	}
	receiver := "收件人" + nonce()
	w.exec(t, "UPDATE ordering.orders SET receiver_name = $2 WHERE id = $1", id, receiver)
	if status == "SHIPPED" {
		w.exec(t, "UPDATE ordering.orders SET shipped_at = $2, completion_due_at = $3 WHERE id = $1", id, at, time.Now().Add(20*24*time.Hour))
		w.exec(t, "INSERT INTO ordering.shipments (id, order_id, carrier_code, tracking_no, shipped_at) VALUES ($1, $2, 'BLACK_CAT', $3, $4)", newUUID(), id, "TRK-"+nonce(), at)
	}
	if err := orderfixture.Item(context.Background(), w.d, id, ids.From[ids.OrderItemID](uuid.NewV7()), ids.New[ids.ProductID](uuid.NewV7), "帆布袋"+nonce(), 460); err != nil {
		t.Fatal(err)
	}
	return placed{id: id.String(), orderNo: w.text(t, "SELECT order_no FROM ordering.orders WHERE id = $1", id), receiver: receiver}
}

func (w *world) ordersOf(buyerIDs ...ids.BuyerID) func(t *testing.T) string {
	var selections []selection
	for _, buyerID := range buyerIDs {
		mine := "(SELECT id FROM ordering.orders WHERE buyer_id = $1)"
		selections = append(selections,
			from("ordering.orders WHERE buyer_id = $1", buyerID),
			from("ordering.shipments WHERE order_id IN "+mine, buyerID),
			from("ordering.cancellations WHERE order_id IN "+mine, buyerID),
			from("ordering.return_requests WHERE order_id IN "+mine, buyerID),
			from("ordering.not_received_reports WHERE order_id IN "+mine, buyerID),
			from("ordering.seller_refunds WHERE order_id IN "+mine, buyerID),
			from("ordering.after_sale_evidence WHERE return_request_id IN (SELECT id FROM ordering.return_requests WHERE order_id IN "+mine+")", buyerID),
		)
	}
	return w.snapshot(selections...)
}

func succeeds(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("甲自己的呼叫要成功：%v", err)
	}
}

type orderCall func(who actor, orderNo string) (proto.Message, error)

func (w *world) orderProbe(t *testing.T, a, b, owner actor, o placed, call orderCall) probe {
	t.Helper()
	return probe{
		target: o.orderNo, absent: missingOrderNo(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return call(b, sent) },
		owner: func(t *testing.T) {
			_, err := call(owner, o.orderNo)
			succeeds(t, err)
		},
		snapshot: w.ordersOf(a.buyer),
		secrets:  []string{o.receiver},
	}
}

func (w *world) buyerOrderCase(t *testing.T, status string, call orderCall) probe {
	t.Helper()
	a, b, seller := w.customer(t), w.customer(t), w.merchant(t)
	return w.orderProbe(t, a, b, a, w.order(t, a, seller, status), call)
}

func (w *world) sellerOrderCase(t *testing.T, status string, call orderCall) probe {
	t.Helper()
	buyer, a, b := w.customer(t), w.merchant(t), w.merchant(t)
	return w.orderProbe(t, buyer, b, a, w.order(t, buyer, a, status), call)
}

func cancelOrderCase(t *testing.T, w *world) probe {
	return w.buyerOrderCase(t, "PENDING_PAYMENT", func(who actor, no string) (proto.Message, error) {
		return reply(w.ordering().CancelOrder(context.Background(), as(who, &pb.CancelOrderRequest{OrderNo: no})))
	})
}

func getOrderCase(t *testing.T, w *world) probe {
	return w.buyerOrderCase(t, "SHIPPED", func(who actor, no string) (proto.Message, error) {
		return reply(w.ordering().GetOrder(context.Background(), as(who, &pb.GetOrderRequest{OrderNo: no})))
	})
}

func confirmReceiptCase(t *testing.T, w *world) probe {
	return w.buyerOrderCase(t, "SHIPPED", func(who actor, no string) (proto.Message, error) {
		return reply(w.ordering().ConfirmReceipt(context.Background(), as(who, &pb.ConfirmReceiptRequest{OrderNo: no})))
	})
}

func reportNotReceivedCase(t *testing.T, w *world) probe {
	return w.buyerOrderCase(t, "SHIPPED", func(who actor, no string) (proto.Message, error) {
		return reply(w.ordering().ReportNotReceived(context.Background(), as(who, &pb.ReportNotReceivedRequest{OrderNo: no, Description: "沒收到", RequestId: newUUID()})))
	})
}

func (w *world) requestReturn(who actor, orderNo, description string, reason pb.ReturnReason, evidence ...string) (*connect.Response[pb.CreateReturnRequestResponse], error) {
	return w.ordering().CreateReturnRequest(context.Background(), as(who, &pb.CreateReturnRequestRequest{
		OrderNo: orderNo, Reason: reason, Description: description, EvidenceStagedTokens: evidence, RequestId: newUUID(),
	}))
}

func createReturnOrderCase(t *testing.T, w *world) probe {
	return w.buyerOrderCase(t, "SHIPPED", func(who actor, no string) (proto.Message, error) {
		return reply(w.requestReturn(who, no, "想退貨", pb.ReturnReason_RETURN_REASON_CHANGE_OF_MIND))
	})
}

func getSellerOrderCase(t *testing.T, w *world) probe {
	return w.sellerOrderCase(t, "SHIPPED", func(who actor, no string) (proto.Message, error) {
		return reply(w.ordering().GetSellerOrder(context.Background(), as(who, &pb.GetSellerOrderRequest{OrderNo: no})))
	})
}

func shipOrderCase(t *testing.T, w *world) probe {
	return w.sellerOrderCase(t, "PAID", func(who actor, no string) (proto.Message, error) {
		return reply(w.ordering().ShipOrder(context.Background(), as(who, &pb.ShipOrderRequest{
			OrderNo: no, Carrier: pb.Carrier_CARRIER_BLACK_CAT, TrackingNo: "TRK-1", RequestId: newUUID(),
		})))
	})
}

func cancelSellerOrderCase(t *testing.T, w *world) probe {
	return w.sellerOrderCase(t, "PAID", func(who actor, no string) (proto.Message, error) {
		return reply(w.ordering().CancelSellerOrder(context.Background(), as(who, &pb.CancelSellerOrderRequest{OrderNo: no, Remark: "缺貨", RequestId: newUUID()})))
	})
}

func refundSellerOrderCase(t *testing.T, w *world) probe {
	return w.sellerOrderCase(t, "SHIPPED", func(who actor, no string) (proto.Message, error) {
		return reply(w.ordering().RefundSellerOrder(context.Background(), as(who, &pb.RefundSellerOrderRequest{
			OrderNo: no, Amount: twd(100), Reason: "補償", RequestId: newUUID(),
		})))
	})
}

func twd(units int64) *moneypb.Money { return rpc.NewAmounts("TWD").Of(units) }

type afterSale struct {
	id, description string
	order           placed
}

func (w *world) returnRequest(t *testing.T, buyer, seller actor, reason pb.ReturnReason, evidence ...string) afterSale {
	t.Helper()
	o := w.order(t, buyer, seller, "SHIPPED")
	description := "退貨說明" + nonce()
	res, err := w.requestReturn(buyer, o.orderNo, description, reason, evidence...)
	return afterSale{id: ok(t, res, err).GetAfterSale().GetId(), description: description, order: o}
}

func (w *world) approveReturn(who actor, id string, payer pb.ReturnShippingPayer, label *pb.ReturnLabel) (*connect.Response[pb.ApproveReturnRequestResponse], error) {
	return w.ordering().ApproveReturnRequest(context.Background(), as(who, &pb.ApproveReturnRequestRequest{
		ReturnRequestId: id, ShippingPayer: payer, ReturnLabel: label,
		ReturnAddress: &pb.ReturnAddress{
			ReceiverName: "退貨窗口", ReceiverPhone: "0912345678",
			Address: &commonpb.PostalAddress{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000010", AddressLines: []string{"退貨路一號"}},
		},
	}))
}

func (w *world) shipReturn(who actor, id string) (*connect.Response[pb.ShipReturnResponse], error) {
	return w.ordering().ShipReturn(context.Background(), as(who, &pb.ShipReturnRequest{ReturnRequestId: id, Carrier: pb.Carrier_CARRIER_BLACK_CAT, TrackingNo: "BACK-1"}))
}

func (w *world) approvedReturn(t *testing.T, buyer, seller actor) afterSale {
	t.Helper()
	r := w.returnRequest(t, buyer, seller, pb.ReturnReason_RETURN_REASON_CHANGE_OF_MIND)
	res, err := w.approveReturn(seller, r.id, pb.ReturnShippingPayer_RETURN_SHIPPING_PAYER_BUYER, nil)
	ok(t, res, err)
	return r
}

func (w *world) shippedBackReturn(t *testing.T, buyer, seller actor) afterSale {
	t.Helper()
	r := w.approvedReturn(t, buyer, seller)
	res, err := w.shipReturn(buyer, r.id)
	ok(t, res, err)
	return r
}

func (w *world) notReceived(t *testing.T, buyer, seller actor) afterSale {
	t.Helper()
	o := w.order(t, buyer, seller, "SHIPPED")
	description := "未收到說明" + nonce()
	res, err := w.ordering().ReportNotReceived(context.Background(), as(buyer, &pb.ReportNotReceivedRequest{OrderNo: o.orderNo, Description: description, RequestId: newUUID()}))
	return afterSale{id: ok(t, res, err).GetAfterSale().GetId(), description: description, order: o}
}

type afterSaleCall func(who actor, id string) (proto.Message, error)

func (w *world) afterSaleProbe(a, b, owner actor, s afterSale, call afterSaleCall) probe {
	return probe{
		target: s.id, absent: newUUID(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return call(b, sent) },
		owner: func(t *testing.T) {
			_, err := call(owner, s.id)
			succeeds(t, err)
		},
		snapshot: w.ordersOf(a.buyer),
		secrets:  []string{s.description, s.order.receiver, s.order.orderNo},
	}
}

func (w *world) buyerAfterSaleCase(t *testing.T, prepare func(t *testing.T, buyer, seller actor) afterSale, call afterSaleCall) probe {
	t.Helper()
	a, b, seller := w.customer(t), w.customer(t), w.merchant(t)
	return w.afterSaleProbe(a, b, a, prepare(t, a, seller), call)
}

func (w *world) sellerAfterSaleCase(t *testing.T, prepare func(t *testing.T, buyer, seller actor) afterSale, call afterSaleCall) probe {
	t.Helper()
	buyer, a, b := w.customer(t), w.merchant(t), w.merchant(t)
	return w.afterSaleProbe(buyer, b, a, prepare(t, buyer, a), call)
}

func (w *world) openReturn(t *testing.T, buyer, seller actor) afterSale {
	t.Helper()
	return w.returnRequest(t, buyer, seller, pb.ReturnReason_RETURN_REASON_CHANGE_OF_MIND)
}

func getAfterSaleCase(t *testing.T, w *world) probe {
	return w.buyerAfterSaleCase(t, w.openReturn, func(who actor, id string) (proto.Message, error) {
		return reply(w.ordering().GetAfterSale(context.Background(), as(who, &pb.GetAfterSaleRequest{AfterSaleId: id})))
	})
}

func withdrawAfterSaleCase(t *testing.T, w *world) probe {
	return w.buyerAfterSaleCase(t, w.openReturn, func(who actor, id string) (proto.Message, error) {
		return reply(w.ordering().WithdrawAfterSale(context.Background(), as(who, &pb.WithdrawAfterSaleRequest{AfterSaleId: id})))
	})
}

func shipReturnCase(t *testing.T, w *world) probe {
	return w.buyerAfterSaleCase(t, w.approvedReturn, func(who actor, id string) (proto.Message, error) {
		return reply(w.shipReturn(who, id))
	})
}

func getSellerAfterSaleCase(t *testing.T, w *world) probe {
	return w.sellerAfterSaleCase(t, w.openReturn, func(who actor, id string) (proto.Message, error) {
		return reply(w.ordering().GetSellerAfterSale(context.Background(), as(who, &pb.GetSellerAfterSaleRequest{AfterSaleId: id})))
	})
}

func approveReturnCase(t *testing.T, w *world) probe {
	return w.sellerAfterSaleCase(t, w.openReturn, func(who actor, id string) (proto.Message, error) {
		return reply(w.approveReturn(who, id, pb.ReturnShippingPayer_RETURN_SHIPPING_PAYER_BUYER, nil))
	})
}

func rejectReturnCase(t *testing.T, w *world) probe {
	return w.sellerAfterSaleCase(t, w.openReturn, func(who actor, id string) (proto.Message, error) {
		return reply(w.ordering().RejectReturnRequest(context.Background(), as(who, &pb.RejectReturnRequestRequest{ReturnRequestId: id, Reason: "不符合"})))
	})
}

func refundWithoutShippingCase(t *testing.T, w *world) probe {
	return w.sellerAfterSaleCase(t, w.openReturn, func(who actor, id string) (proto.Message, error) {
		return reply(w.ordering().RefundReturnWithoutShipping(context.Background(), as(who, &pb.RefundReturnWithoutShippingRequest{ReturnRequestId: id})))
	})
}

func extendReturnCase(t *testing.T, w *world) probe {
	return w.sellerAfterSaleCase(t, w.shippedBackReturn, func(who actor, id string) (proto.Message, error) {
		return reply(w.ordering().ExtendReturnConfirmation(context.Background(), as(who, &pb.ExtendReturnConfirmationRequest{ReturnRequestId: id})))
	})
}

func (w *world) confirmReturn(who actor, id string, amount int64, reason string, evidence ...string) (*connect.Response[pb.ConfirmReturnReceiptResponse], error) {
	return w.ordering().ConfirmReturnReceipt(context.Background(), as(who, &pb.ConfirmReturnReceiptRequest{
		ReturnRequestId: id, RefundAmount: twd(amount), ShortRefundReason: reason, EvidenceStagedTokens: evidence,
	}))
}

func confirmReturnCase(t *testing.T, w *world) probe {
	return w.sellerAfterSaleCase(t, w.shippedBackReturn, func(who actor, id string) (proto.Message, error) {
		return reply(w.confirmReturn(who, id, 460, ""))
	})
}

func approveNotReceivedCase(t *testing.T, w *world) probe {
	return w.sellerAfterSaleCase(t, w.notReceived, func(who actor, id string) (proto.Message, error) {
		return reply(w.ordering().ApproveNotReceivedReport(context.Background(), as(who, &pb.ApproveNotReceivedReportRequest{ReportId: id})))
	})
}

func rejectNotReceivedCase(t *testing.T, w *world) probe {
	return w.sellerAfterSaleCase(t, w.notReceived, func(who actor, id string) (proto.Message, error) {
		return reply(w.ordering().RejectNotReceivedReport(context.Background(), as(who, &pb.RejectNotReceivedReportRequest{ReportId: id, Reason: "已簽收"})))
	})
}

func (w *world) secureToken(t *testing.T, a actor) string {
	t.Helper()
	name := "evidence-" + nonce()
	return w.uploads.Secure(t, media.Uploader{AccountID: a.account}, name, httpapitest.PNG(t, name)).Token
}

func createReturnEvidenceCase(t *testing.T, w *world) probe {
	a, b, seller := w.customer(t), w.customer(t), w.merchant(t)
	mine, theirs := w.order(t, a, seller, "SHIPPED"), w.order(t, b, seller, "SHIPPED")
	token := w.secureToken(t, a)
	create := func(who actor, orderNo, sent string) (proto.Message, error) {
		return reply(w.requestReturn(who, orderNo, "瑕疵", pb.ReturnReason_RETURN_REASON_DEFECTIVE, sent))
	}
	return probe{
		target: token, absent: unknownToken(token),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return create(b, theirs.orderNo, sent) },
		owner: func(t *testing.T) {
			_, err := create(a, mine.orderNo, token)
			succeeds(t, err)
		},
		snapshot: w.ordersOf(a.buyer, b.buyer),
		secrets:  []string{mine.receiver, mine.orderNo},
	}
}

func approveReturnLabelCase(t *testing.T, w *world) probe {
	buyerA, buyerB, a, b := w.customer(t), w.customer(t), w.merchant(t), w.merchant(t)
	mine := w.returnRequest(t, buyerA, a, pb.ReturnReason_RETURN_REASON_DEFECTIVE)
	theirs := w.returnRequest(t, buyerB, b, pb.ReturnReason_RETURN_REASON_DEFECTIVE)
	token := w.secureToken(t, a)
	approve := func(who actor, id, sent string) (proto.Message, error) {
		return reply(w.approveReturn(who, id, pb.ReturnShippingPayer_RETURN_SHIPPING_PAYER_SELLER, &pb.ReturnLabel{
			StagedToken: sent, Carrier: pb.Carrier_CARRIER_BLACK_CAT, TrackingNo: "LABEL-1",
		}))
	}
	return probe{
		target: token, absent: unknownToken(token),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return approve(b, theirs.id, sent) },
		owner: func(t *testing.T) {
			_, err := approve(a, mine.id, token)
			succeeds(t, err)
		},
		snapshot: w.ordersOf(buyerA.buyer, buyerB.buyer),
		secrets:  []string{mine.description, mine.order.orderNo},
	}
}

func confirmReturnEvidenceCase(t *testing.T, w *world) probe {
	buyerA, buyerB, a, b := w.customer(t), w.customer(t), w.merchant(t), w.merchant(t)
	mine, theirs := w.shippedBackReturn(t, buyerA, a), w.shippedBackReturn(t, buyerB, b)
	token := w.secureToken(t, a)
	confirm := func(who actor, id, sent string) (proto.Message, error) {
		return reply(w.confirmReturn(who, id, 300, "商品有使用痕跡", sent))
	}
	return probe{
		target: token, absent: unknownToken(token),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return confirm(b, theirs.id, sent) },
		owner: func(t *testing.T) {
			_, err := confirm(a, mine.id, token)
			succeeds(t, err)
		},
		snapshot: w.ordersOf(buyerA.buyer, buyerB.buyer),
		secrets:  []string{mine.description, mine.order.orderNo},
	}
}

func listSellerOrdersCase(t *testing.T, w *world) probe {
	buyer, a, b := w.customer(t), w.merchant(t), w.merchant(t)
	o := w.order(t, buyer, a, "SHIPPED")
	list := func(who actor, buyerID string) (*connect.Response[pb.ListSellerOrdersResponse], error) {
		return w.ordering().ListSellerOrders(context.Background(), as(who, &pb.ListSellerOrdersRequest{BuyerId: buyerID}))
	}
	id := w.text(t, "SELECT buyer_id::text FROM ordering.orders WHERE id = $1", o.id)
	return probe{
		target: id, absent: newUUID(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return reply(list(b, sent)) },
		owner: func(t *testing.T) {
			res, err := list(a, id)
			orders := ok(t, res, err).GetOrders()
			if len(orders) != 1 {
				t.Fatalf("甲自己要看得到那張訂單：%v", orders)
			}
		},
		snapshot: w.ordersOf(buyer.buyer),
		secrets:  []string{o.orderNo, o.receiver},
	}
}

func evidenceFileCase(t *testing.T, w *world) probe {
	a, b, seller := w.customer(t), w.customer(t), w.merchant(t)
	token := w.secureToken(t, a)
	o := w.order(t, a, seller, "SHIPPED")
	res, err := w.requestReturn(a, o.orderNo, "瑕疵", pb.ReturnReason_RETURN_REASON_DEFECTIVE, token)
	evidence := ok(t, res, err).GetAfterSale().GetReturnRequest().GetEvidence()
	if len(evidence) != 1 {
		t.Fatalf("要有一張憑證：%v", evidence)
	}
	id := evidence[0].GetId()
	return probe{
		target: id, absent: newUUID(),
		as: func(t *testing.T, sent string) (proto.Message, error) {
			return w.download(t, b, "/api/files/app/after_sale_evidence/"+sent)
		},
		owner: func(t *testing.T) {
			_, err := w.download(t, a, "/api/files/app/after_sale_evidence/"+id)
			succeeds(t, err)
		},
		snapshot: w.ordersOf(a.buyer),
		secrets:  []string{o.orderNo, o.receiver},
	}
}

func (w *world) download(t *testing.T, who actor, path string) (proto.Message, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, w.base+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+who.token)
	res, err := w.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	switch res.StatusCode {
	case http.StatusOK:
		return structpb.NewNumberValue(float64(len(body))), nil
	case http.StatusNotFound:
		return nil, connect.NewError(connect.CodeNotFound, errorString(body))
	}
	return nil, connect.NewError(connect.CodeUnknown, errorString(append([]byte(res.Status+" "), body...)))
}

type errorString []byte

func (e errorString) Error() string { return string(e) }

func (w *world) delegated(t *testing.T, store ids.StoreID) (token, session string) {
	t.Helper()
	ctx := context.Background()
	token, err := w.dev.AdminToken("dev_" + nonce())
	if err != nil {
		t.Fatal(err)
	}
	authenticated, err := w.stack.Identity.Authenticate(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	admin := authenticated.Principal.AdminID
	if _, err := w.stack.Identity.GrantAdminRole(ctx, identity.AdminRoleChangeInput{AdminID: admin, Role: adminperm.RoleOwner, Reason: "test", Source: identity.AdminRoleSourceCLI}); err != nil {
		t.Fatal(err)
	}
	capabilities := []delegation.Capability{delegation.CapabilityOrdersRead}
	if _, err := w.stack.Delegation.GrantDelegationAuthorization(ctx, delegation.DelegationAuthorizationChange{
		AdminID: admin, StoreID: store, Source: delegation.AuthorizationContract, SourceReference: "CT-2026-0927",
		Capabilities: capabilities, OperationReason: "合約簽署", RequestID: newUUID(),
	}); err != nil {
		t.Fatal(err)
	}
	started, err := w.stack.Delegation.StartDelegation(ctx, delegation.StartDelegationInput{
		AdminID: admin, StoreID: store, Reason: delegation.ReasonSellerRequest, CaseReference: "HK-2026-0927",
		Capabilities: capabilities, TTLSeconds: 1800, RequestID: newUUID(), CorrelationID: "corr", UserAgent: "refusal-test",
	})
	if err != nil {
		t.Fatal(err)
	}
	return token, started.Session.ID.String()
}

func revealRecipientContactCase(t *testing.T, w *world) probe {
	buyer, a, b := w.customer(t), w.merchant(t), w.merchant(t)
	o := w.order(t, buyer, a, "SHIPPED")
	mineToken, mineSession := w.delegated(t, a.store)
	theirToken, theirSession := w.delegated(t, b.store)
	reveal := func(token, session, orderNo string) (*connect.Response[pb.RevealRecipientContactResponse], error) {
		req := as(actor{token: token}, &pb.RevealRecipientContactRequest{OrderNo: orderNo})
		req.Header().Set(rpc.DelegationSessionHeader, session)
		return w.ordering().RevealRecipientContact(context.Background(), req)
	}
	return probe{
		target: o.orderNo, absent: missingOrderNo(),
		as: func(_ *testing.T, sent string) (proto.Message, error) {
			return reply(reveal(theirToken, theirSession, sent))
		},
		owner: func(t *testing.T) {
			res, err := reveal(mineToken, mineSession, o.orderNo)
			ok(t, res, err)
		},
		snapshot: w.ordersOf(buyer.buyer),
		secrets:  []string{o.receiver},
	}
}

type checkout struct {
	a, b    actor
	item    *pb.CheckoutItemInput
	store   string
	handle  string
	fee     *moneypb.Money
	voucher string
}

func (w *world) product(t *testing.T, seller actor) catalog.Product {
	t.Helper()
	ctx := context.Background()
	category := ids.From[ids.CategoryID](parsed(t, w.text(t, "SELECT id::text FROM catalog.categories WHERE parent_id IS NOT NULL ORDER BY id LIMIT 1")))
	token := w.uploads.Public(t, media.Uploader{AccountID: seller.account}, "product-"+nonce()).Token
	p, err := w.stack.Catalog.CreateProduct(ctx, seller.store, media.Uploader{AccountID: seller.account}, catalog.ProductInput{
		Title: "帆布袋" + nonce(), CategoryID: category, Skus: []catalog.SkuInput{{Price: 100, Currency: "TWD", StockQty: 10}}, Gallery: []catalog.Image{{Token: token}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (w *world) activate(t *testing.T, seller actor, id ids.ProductID) {
	t.Helper()
	ctx := context.Background()
	current, err := w.stack.Catalog.Product(ctx, seller.store, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.stack.Catalog.SetProductStatus(ctx, seller.store, id, current.Version, catalog.StatusActive, nil); err != nil {
		t.Fatal(err)
	}
}

func shipTo() *commonpb.PostalAddress {
	return &commonpb.PostalAddress{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000010", AddressLines: []string{"測試路一號"}}
}

func (w *world) preview(who actor, c checkout, voucher string) (*connect.Response[pb.PreviewCheckoutResponse], error) {
	req := &pb.PreviewCheckoutRequest{Items: []*pb.CheckoutItemInput{c.item}, Destination: shipTo(), VoucherId: voucher}
	if c.handle != "" {
		req.StoreSelections = []*pb.PreviewCheckoutStoreSelection{{StoreId: c.store, ShippingOptionHandle: c.handle}}
	}
	return w.ordering().PreviewCheckout(context.Background(), as(who, req))
}

func (w *world) checkout(t *testing.T) checkout {
	t.Helper()
	ctx := context.Background()
	a, b, seller := w.customer(t), w.customer(t), w.merchant(t)
	p := w.product(t, seller)
	w.activate(t, seller, p.ID)
	c := checkout{
		a: a, b: b, store: seller.store.String(),
		item: &pb.CheckoutItemInput{SkuId: p.Skus[0].ID.String(), Quantity: 1, ExpectedUnitPrice: twd(100)},
	}
	res, err := w.preview(a, c, "")
	stores := ok(t, res, err).GetStores()
	if len(stores) != 1 || len(stores[0].GetShippingOptions()) == 0 {
		t.Fatalf("要有一個運送選項：%v", stores)
	}
	option := stores[0].GetShippingOptions()[0]
	c.handle, c.fee = option.GetHandle(), option.GetAmount()
	campaign, err := w.stack.Coupon.CreateCampaign(ctx, coupon.CreateCampaignInput{
		Currency:     "TWD",
		CampaignSpec: coupon.CampaignSpec{Title: "折價券", DiscountType: coupon.DiscountCash, DiscountAmount: 50, StartAt: time.Now().Add(-time.Hour), EndAt: time.Now().Add(24 * time.Hour)},
		TargetType:   coupon.TargetAll, StoreID: seller.store, Issuer: coupon.Issuer{StoreID: seller.store},
	})
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := w.stack.Coupon.Claim(ctx, campaign.ID, a.buyer, coupon.NewMemberStores(a.buyer, nil))
	if err != nil {
		t.Fatal(err)
	}
	c.voucher = claimed.Voucher.ID.String()
	return c
}

func (w *world) checkoutProbe(c checkout, call func(who actor, voucher string) (proto.Message, error)) probe {
	return probe{
		target: c.voucher, absent: newUUID(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return call(c.b, sent) },
		owner: func(t *testing.T) {
			_, err := call(c.a, c.voucher)
			succeeds(t, err)
		},
		snapshot: w.snapshot(
			from("coupon.coupon_vouchers WHERE buyer_id = $1", c.a.buyer),
			from("ordering.orders WHERE buyer_id = $1", c.a.buyer),
		),
	}
}

func previewCheckoutCase(t *testing.T, w *world) probe {
	c := w.checkout(t)
	return w.checkoutProbe(c, func(who actor, voucher string) (proto.Message, error) {
		return reply(w.preview(who, c, voucher))
	})
}

func confirmCheckoutCase(t *testing.T, w *world) probe {
	c := w.checkout(t)
	return w.checkoutProbe(c, func(who actor, voucher string) (proto.Message, error) {
		return reply(w.ordering().ConfirmCheckout(context.Background(), as(who, &pb.ConfirmCheckoutRequest{
			IdempotencyKey: newUUID(), Items: []*pb.CheckoutItemInput{c.item}, ReceiverName: "王小明", ReceiverPhone: "0912345678", Destination: shipTo(),
			StoreSelections: []*pb.CheckoutStoreSelectionInput{{StoreId: c.store, ShippingOptionHandle: c.handle, ExpectedShippingFee: c.fee}},
			VoucherId:       voucher,
		})))
	})
}
