package ordering

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1alpha1/orderingv1alpha1connect"
	modordering "github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const shipRequestID = "8c1f5d0e-3b7a-4f2a-9a55-6d2f1b0c9e11"

type fakeIdem struct {
	keys    []idempotency.Key
	results map[idempotency.Key][]byte
}

func (f *fakeIdem) Run(ctx context.Context, key idempotency.Key, _ []byte, _ idempotency.ErrorCodec, do func(context.Context) ([]byte, error)) (idempotency.Result, error) {
	f.keys = append(f.keys, key)
	if out, ok := f.results[key]; ok {
		return idempotency.Result{Replayed: true, Response: out}, nil
	}
	out, err := do(ctx)
	if err != nil {
		return idempotency.Result{}, err
	}
	if f.results == nil {
		f.results = map[idempotency.Key][]byte{}
	}
	f.results[key] = out
	return idempotency.Result{Response: out}, nil
}

func shipRequest() *pb.ShipOrderRequest {
	return &pb.ShipOrderRequest{OrderNo: "O1", Carrier: pb.Carrier_CARRIER_BLACK_CAT, TrackingNo: "T1", RequestId: shipRequestID}
}

func shippingFixture(t *testing.T) *queryFixture {
	t.Helper()
	f := newQueryFixture(t)
	at := time.Date(2026, 12, 21, 1, 0, 0, 0, time.UTC)
	f.m.shipRes = modordering.ShipOrderResult{OrderNo: "O1", Status: modordering.StatusShipped, ShippedAt: at, CompletionDueAt: at.Add(14 * 24 * time.Hour)}
	return f
}

func TestDelegatedShippingShipsOnceAsTheDelegateAndReplaysTheFirstResponse(t *testing.T) {
	f := shippingFixture(t)
	client := f.client(t)
	first, err := client.ShipOrder(t.Context(), delegatedRequest(shipRequest()))
	if err != nil {
		t.Fatal(err)
	}
	if f.m.shipIn.StoreID != idfixture.Store(900) || f.m.shipIn.Actor == nil {
		t.Fatalf("ship input = %+v", f.m.shipIn)
	}
	if len(f.acting.accounts) != 0 {
		t.Fatal("a delegate is not resolved through the owner's acting store")
	}
	again, err := client.ShipOrder(t.Context(), delegatedRequest(shipRequest()))
	if err != nil {
		t.Fatal(err)
	}
	if f.m.shipCount != 1 || !proto.Equal(first.Msg, again.Msg) || len(f.delegated.replays) != 1 {
		t.Fatalf("shipped %d times, replays %d, %v then %v", f.m.shipCount, len(f.delegated.replays), first.Msg, again.Msg)
	}
	if w := f.delegated.writes; len(w) != 1 || w[0].ResourceID != "O1" || w[0].ResourceName != "O1" || w[0].RequestID.String() != shipRequestID {
		t.Fatalf("audit writes = %+v", w)
	}
}

func TestOwnerShippingReplaysAndLeavesNoDelegatedRecord(t *testing.T) {
	f := shippingFixture(t)
	first, err := f.app.ShipOrder(accessCtx("ShipOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(shipRequest()))
	if err != nil {
		t.Fatal(err)
	}
	again, err := f.app.ShipOrder(accessCtx("ShipOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(shipRequest()))
	if err != nil {
		t.Fatal(err)
	}
	if f.m.shipCount != 1 || f.m.shipIn.Actor != nil || !proto.Equal(first.Msg, again.Msg) {
		t.Fatalf("shipped %d times, actor %v", f.m.shipCount, f.m.shipIn.Actor)
	}
	key := f.app.idem.(*fakeIdem).keys[0]
	if key.StoreID != idfixture.Store(700) || key.Method != orderingv1alpha1connect.OrderingAppServiceShipOrderProcedure || key.RequestID.String() != shipRequestID {
		t.Fatalf("key = %+v", key)
	}
	if len(f.delegated.writes)+len(f.delegated.replays)+len(f.delegated.failures) != 0 {
		t.Fatal("an owner shipment must not reach the delegated audit")
	}
}

func TestShippingNeedsARequestIDForOwnerAndDelegate(t *testing.T) {
	f := shippingFixture(t)
	msg := shipRequest()
	msg.RequestId = ""
	_, err := f.app.ShipOrder(accessCtx("ShipOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(msg))
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("owner = %v", err)
	}
	_, err = f.client(t).ShipOrder(t.Context(), delegatedRequest(msg))
	if connect.CodeOf(err) != connect.CodeInvalidArgument || f.m.shipCount != 0 {
		t.Fatalf("delegate = %v, shipped %d", err, f.m.shipCount)
	}
}

func TestDelegatedShippingRefusedBeforeTheWriteRecordsAFailure(t *testing.T) {
	f := shippingFixture(t)
	f.delegated.deny = apperr.DeveloperOnly(apperr.KindPermissionDenied, "no")
	_, err := f.client(t).ShipOrder(t.Context(), delegatedRequest(shipRequest()))
	if connect.CodeOf(err) != connect.CodePermissionDenied || f.m.shipCount != 0 || len(f.delegated.failures) != 1 {
		t.Fatalf("err = %v, shipped %d, failures %d", err, f.m.shipCount, len(f.delegated.failures))
	}
}
