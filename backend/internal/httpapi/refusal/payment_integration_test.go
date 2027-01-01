//go:build integration

package refusal_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/payment/v1"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/orderfixture"
)

const paymentApp = "payment.v1.PaymentAppService"

func paymentCases() map[string]caseSetup {
	return map[string]caseSetup{
		key(paymentApp, "CreatePayment", "order_nos"): createPaymentCase,
		key(paymentApp, "GetPayment", "order_no"):     getPaymentCase,
	}
}

func (w *world) unpaidOrder(t *testing.T, buyer, seller actor) string {
	t.Helper()
	id, err := orderfixture.Insert(context.Background(), w.d, orderfixture.Order{
		StoreID: seller.store, BuyerID: buyer.buyer, Payable: 460, Status: "PENDING_PAYMENT", CompletedAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	orderNo := w.text(t, "SELECT order_no FROM ordering.orders WHERE id = $1", id)
	w.exec(t, `INSERT INTO ordering.order_items (id, order_id, product_title, sku_name, quantity, unit, line_total) VALUES ($1, $2, '帆布袋', '', 1, 'PIECE', 460)`, newUUID(), id)
	return orderNo
}

func (w *world) paymentsOf(buyerID ids.BuyerID) func(t *testing.T) string {
	return w.snapshot(
		from("ordering.orders WHERE buyer_id = $1", buyerID),
		from("payment.payments WHERE buyer_id = $1", buyerID),
	)
}

func createPaymentCase(t *testing.T, w *world) probe {
	a, b, seller := w.customer(t), w.merchant(t), w.merchant(t)
	orderNo := w.unpaidOrder(t, a, seller)
	create := func(who actor, no string) (proto.Message, error) {
		return reply(w.payment.CreatePayment(context.Background(), as(who, &pb.CreatePaymentRequest{OrderNos: []string{no}})))
	}
	return probe{
		target: orderNo, absent: missingOrderNo(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return create(b, sent) },
		owner: func(t *testing.T) {
			if _, err := create(a, orderNo); err != nil {
				t.Fatalf("甲自己的呼叫要成功：%v", err)
			}
		},
		snapshot: w.paymentsOf(a.buyer),
	}
}

func getPaymentCase(t *testing.T, w *world) probe {
	a, b, seller := w.customer(t), w.merchant(t), w.merchant(t)
	orderNo := w.unpaidOrder(t, a, seller)
	created, err := w.payment.CreatePayment(context.Background(), as(a, &pb.CreatePaymentRequest{OrderNos: []string{orderNo}}))
	ok(t, created, err)
	get := func(who actor, no string) (proto.Message, error) {
		return reply(w.payment.GetPayment(context.Background(), as(who, &pb.GetPaymentRequest{OrderNo: no})))
	}
	return probe{
		target: orderNo, absent: missingOrderNo(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return get(b, sent) },
		owner: func(t *testing.T) {
			if _, err := get(a, orderNo); err != nil {
				t.Fatalf("甲自己的呼叫要成功：%v", err)
			}
		},
		snapshot: w.paymentsOf(a.buyer),
	}
}
