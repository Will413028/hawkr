package ordering

import (
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1alpha1"
	modordering "github.com/Will413028/hawkr/backend/internal/modules/ordering"
)

func clearedOrder(at time.Time) modordering.Order {
	o := sampleOrder()
	o.PersonalDataClearedAt, o.BuyerNote = &at, ""
	o.Recipient.Name, o.Recipient.Phone = "", ""
	o.Recipient.Address.PostalCode, o.Recipient.Address.Lines = "", nil
	return o
}

func requireRetained(t *testing.T, name string, r *pb.OrderRecipient) {
	t.Helper()
	a := r.GetAddress()
	if r.GetName() != "" || r.GetPhone() != "" || a.GetPostalCode() != "" || len(a.GetAddressLines()) != 0 ||
		a.GetRegionCode() != "TW" || a.GetAdministrativeArea() != "63000" || a.GetLocality() != "63000010" {
		t.Errorf("%s recipient = %v", name, r)
	}
}

func TestClearedOrderReadsKeepOnlyTheRetainedAddressAndSayWhen(t *testing.T) {
	f := newQueryFixture(t)
	at := time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC)
	f.m.page.Orders[0] = clearedOrder(at)
	f.m.detail = modordering.OrderDetail{Order: clearedOrder(at)}
	client := f.client(t)

	buyer, err := client.GetOrder(t.Context(), connect.NewRequest(&pb.GetOrderRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	owner, err := client.GetSellerOrder(t.Context(), connect.NewRequest(&pb.GetSellerOrderRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	delegated, err := client.GetSellerOrder(t.Context(), delegatedRequest(&pb.GetSellerOrderRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	list, err := client.ListSellerOrders(t.Context(), delegatedRequest(&pb.ListSellerOrdersRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	requireRetained(t, "buyer", buyer.Msg.GetOrder().GetRecipient())
	requireRetained(t, "seller", owner.Msg.GetOrder().GetRecipient())
	requireRetained(t, "delegate", delegated.Msg.GetOrder().GetRecipient())
	requireRetained(t, "delegate list", list.Msg.GetOrders()[0].GetRecipient())
	for name, got := range map[string]time.Time{
		"buyer":         buyer.Msg.GetOrder().GetPersonalDataClearedAt().AsTime(),
		"seller":        owner.Msg.GetOrder().GetPersonalDataClearedAt().AsTime(),
		"delegate":      delegated.Msg.GetOrder().GetPersonalDataClearedAt().AsTime(),
		"delegate list": list.Msg.GetOrders()[0].GetPersonalDataClearedAt().AsTime(),
	} {
		if !got.Equal(at) {
			t.Errorf("%s cleared at = %v", name, got)
		}
	}
}

func TestDelegatedRevealOfAClearedOrderIsRefused(t *testing.T) {
	f := newQueryFixture(t)
	f.m.detail = modordering.OrderDetail{Order: clearedOrder(time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC))}
	res, err := f.client(t).RevealRecipientContact(t.Context(), delegatedRequest(&pb.RevealRecipientContactRequest{OrderNo: "O1"}))
	if res != nil {
		t.Fatalf("reveal = %v", res)
	}
	var failure *connect.Error
	if !errors.As(err, &failure) || failure.Code() != connect.CodeFailedPrecondition {
		t.Fatalf("reveal: %v", err)
	}
	var reason string
	for _, d := range failure.Details() {
		v, err := d.Value()
		if info, ok := v.(*errdetails.ErrorInfo); err == nil && ok {
			reason = info.GetReason()
		}
	}
	if reason != "ORDER_PERSONAL_DATA_CLEARED" {
		t.Fatalf("reveal reason = %q", reason)
	}
}
