package ordering

import (
	"context"
	"testing"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/proto"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1/orderingv1connect"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	modordering "github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const refundRequestID = "7d2b9c3e-1f4a-4c8b-9a6d-5e0f1b2c3d4e"

type countingRefunds struct {
	*fakeModule
	in    modordering.RefundSellerOrderInput
	count int
}

func (m *countingRefunds) RefundSellerOrder(_ context.Context, in modordering.RefundSellerOrderInput) (modordering.SellerRefund, error) {
	m.in, m.count = in, m.count+1
	return modordering.SellerRefund{ID: ids.New[ids.SellerRefundID](uuid.NewV7), Amount: in.Amount, Reason: in.Reason}, nil
}

func refundRequest() *pb.RefundSellerOrderRequest {
	return &pb.RefundSellerOrderRequest{OrderNo: "O1", Amount: &money.Money{CurrencyCode: "TWD", Units: 30}, Reason: "少寄", RequestId: refundRequestID}
}

func refundingFixture(t *testing.T) (*queryFixture, *countingRefunds) {
	t.Helper()
	f := newQueryFixture(t)
	f.m.detail.Order = modordering.Order{ID: ids.New[ids.OrderID](uuid.NewV7), Currency: "TWD"}
	m := &countingRefunds{fakeModule: f.m}
	f.app.m = m
	return f, m
}

func TestDelegatedRefundRefundsOnceAsTheDelegateAndReplaysTheFirstResponse(t *testing.T) {
	f, m := refundingFixture(t)
	client := f.client(t)
	first, err := client.RefundSellerOrder(t.Context(), delegatedRequest(refundRequest()))
	if err != nil {
		t.Fatal(err)
	}
	if m.in.StoreID != idfixture.Store(900) || m.in.Actor == nil || m.in.Amount != 30 {
		t.Fatalf("refund input = %+v", m.in)
	}
	if len(f.acting.accounts) != 0 {
		t.Fatal("a delegate is not resolved through the owner's acting store")
	}
	again, err := client.RefundSellerOrder(t.Context(), delegatedRequest(refundRequest()))
	if err != nil {
		t.Fatal(err)
	}
	if m.count != 1 || !proto.Equal(first.Msg, again.Msg) || len(f.delegated.replays) != 1 {
		t.Fatalf("refunded %d times, replays %d, %v then %v", m.count, len(f.delegated.replays), first.Msg, again.Msg)
	}
	if w := f.delegated.writes; len(w) != 1 || w[0].ResourceID != "O1" || w[0].ResourceName != "O1" || w[0].RequestID.String() != refundRequestID {
		t.Fatalf("audit writes = %+v", w)
	}
}

func TestOwnerRefundReplaysAndLeavesNoDelegatedRecord(t *testing.T) {
	f, m := refundingFixture(t)
	first, err := f.app.RefundSellerOrder(accessCtx("RefundSellerOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(refundRequest()))
	if err != nil {
		t.Fatal(err)
	}
	again, err := f.app.RefundSellerOrder(accessCtx("RefundSellerOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(refundRequest()))
	if err != nil {
		t.Fatal(err)
	}
	if m.count != 1 || m.in.Actor != nil || m.in.StoreID != idfixture.Store(700) || !proto.Equal(first.Msg, again.Msg) {
		t.Fatalf("refunded %d times, input %+v", m.count, m.in)
	}
	key := f.app.idem.(*fakeIdem).keys[0]
	if key.StoreID != idfixture.Store(700) || key.Method != orderingv1connect.OrderingAppServiceRefundSellerOrderProcedure || key.RequestID.String() != refundRequestID {
		t.Fatalf("key = %+v", key)
	}
	if len(f.delegated.writes)+len(f.delegated.replays)+len(f.delegated.failures) != 0 {
		t.Fatal("an owner refund must not reach the delegated audit")
	}
}

func TestRefundNeedsARequestIDForOwnerAndDelegate(t *testing.T) {
	f, m := refundingFixture(t)
	msg := refundRequest()
	msg.RequestId = ""
	_, err := f.app.RefundSellerOrder(accessCtx("RefundSellerOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(msg))
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("owner = %v", err)
	}
	_, err = f.client(t).RefundSellerOrder(t.Context(), delegatedRequest(msg))
	if connect.CodeOf(err) != connect.CodeInvalidArgument || m.count != 0 {
		t.Fatalf("delegate = %v, refunded %d", err, m.count)
	}
}

func TestDelegatedRefundRefusedBeforeTheWriteRecordsAFailure(t *testing.T) {
	f, m := refundingFixture(t)
	f.delegated.deny = apperr.DeveloperOnly(apperr.KindPermissionDenied, "no")
	_, err := f.client(t).RefundSellerOrder(t.Context(), delegatedRequest(refundRequest()))
	if connect.CodeOf(err) != connect.CodePermissionDenied || m.count != 0 || len(f.delegated.failures) != 1 {
		t.Fatalf("err = %v, refunded %d, failures %d", err, m.count, len(f.delegated.failures))
	}
}

func TestDelegatedRefundNeedsTheRefundCapabilityAndAuditsAsARefund(t *testing.T) {
	t.Parallel()
	got := DelegatedDeclaration.Methods[orderingv1connect.OrderingAppServiceRefundSellerOrderProcedure]
	want := moddelegation.DelegatedMethod{Capability: moddelegation.CapabilityOrdersRefund, Action: moddelegation.AuditOrderRefund, Resource: moddelegation.ResourceOrder}
	if got != want {
		t.Fatalf("RefundSellerOrder = %+v, want %+v", got, want)
	}
}
