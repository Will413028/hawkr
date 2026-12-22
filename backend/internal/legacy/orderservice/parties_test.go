package orderservice

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"

	orderpb "github.com/Will413028/hawkr/backend/internal/legacy/gen/order"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/order/orderconnect"
)

type fakeParties struct {
	orderconnect.OrderServiceClient
	afterSales *orderpb.GetOrderForAfterSalesResponse
	err        error
}

func (f fakeParties) GetOrderForAfterSales(context.Context, *connect.Request[orderpb.GetOrderForAfterSalesRequest]) (*connect.Response[orderpb.GetOrderForAfterSalesResponse], error) {
	if f.err != nil {
		return nil, f.err
	}
	return connect.NewResponse(f.afterSales), nil
}

func afterSalesResponse(mut func(*orderpb.OrderAfterSalesView)) *orderpb.GetOrderForAfterSalesResponse {
	v := &orderpb.OrderAfterSalesView{OrderNo: "N1", BuyerId: "11", StoreId: "22", Status: "40", BuyerName: "王小明", BuyerPhone: "0912"}
	if mut != nil {
		mut(v)
	}
	return &orderpb.GetOrderForAfterSalesResponse{Data: v}
}

func TestOrderPartiesReturnsOnlyTheFourFields(t *testing.T) {
	got, err := (&Client{rpc: fakeParties{afterSales: afterSalesResponse(nil)}}).OrderParties(context.Background(), "N1")
	if err != nil {
		t.Fatal(err)
	}
	if want := (OrderParties{OrderNo: "N1", BuyerID: 11, StoreID: 22, Status: "40"}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestOrderPartiesSeparatesNotFoundFromEveryOtherFailure(t *testing.T) {
	cases := []struct {
		name         string
		fake         fakeParties
		wantNotFound bool
	}{
		{"code 404", fakeParties{afterSales: &orderpb.GetOrderForAfterSalesResponse{Code: 404}}, true},
		{"transport error", fakeParties{err: errors.New("connection refused")}, false},
		{"connect not found status", fakeParties{err: connect.NewError(connect.CodeNotFound, errors.New("no route"))}, false},
		{"other code", fakeParties{afterSales: &orderpb.GetOrderForAfterSalesResponse{Code: 500}}, false},
		{"missing data", fakeParties{afterSales: &orderpb.GetOrderForAfterSalesResponse{}}, false},
		{"bad buyer", fakeParties{afterSales: afterSalesResponse(func(v *orderpb.OrderAfterSalesView) { v.BuyerId = "x" })}, false},
		{"zero store", fakeParties{afterSales: afterSalesResponse(func(v *orderpb.OrderAfterSalesView) { v.StoreId = "0" })}, false},
		{"order number differs", fakeParties{afterSales: afterSalesResponse(func(v *orderpb.OrderAfterSalesView) { v.OrderNo = "N2" })}, false},
		{"blank status", fakeParties{afterSales: afterSalesResponse(func(v *orderpb.OrderAfterSalesView) { v.Status = "" })}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := (&Client{rpc: tc.fake}).OrderParties(context.Background(), "N1")
			if err == nil {
				t.Fatal("要回錯誤")
			}
			if got := errors.Is(err, ErrOrderNotFound); got != tc.wantNotFound {
				t.Fatalf("errors.Is(ErrOrderNotFound) = %v, want %v（err = %v）", got, tc.wantNotFound, err)
			}
		})
	}
}
