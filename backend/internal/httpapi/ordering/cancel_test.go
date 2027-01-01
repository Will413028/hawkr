package ordering

import (
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1alpha1/orderingv1alpha1connect"
	modordering "github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const cancelRequestID = "5b0b7a52-9d7c-4f6e-8b0e-2a4a3f1f6c42"

func cancelRequest() *pb.CancelSellerOrderRequest {
	return &pb.CancelSellerOrderRequest{OrderNo: "O1", Remark: "缺貨", RequestId: cancelRequestID}
}

func cancellingFixture(t *testing.T) *queryFixture {
	t.Helper()
	f := newQueryFixture(t)
	f.m.cancelRes = modordering.CancelOrderResult{OrderNo: "O1", Status: modordering.StatusCancelled, CancelledAt: time.Date(2026, 12, 23, 1, 0, 0, 0, time.UTC)}
	return f
}

func TestDelegatedCancellationCancelsOnceAsTheDelegateAndReplaysTheFirstResponse(t *testing.T) {
	f := cancellingFixture(t)
	client := f.client(t)
	first, err := client.CancelSellerOrder(t.Context(), delegatedRequest(cancelRequest()))
	if err != nil {
		t.Fatal(err)
	}
	if f.m.sellerCancel.StoreID != idfixture.Store(900) || f.m.sellerCancel.Actor == nil {
		t.Fatalf("cancel input = %+v", f.m.sellerCancel)
	}
	if len(f.acting.accounts) != 0 {
		t.Fatal("a delegate is not resolved through the owner's acting store")
	}
	again, err := client.CancelSellerOrder(t.Context(), delegatedRequest(cancelRequest()))
	if err != nil {
		t.Fatal(err)
	}
	if f.m.cancelCount != 1 || !proto.Equal(first.Msg, again.Msg) || len(f.delegated.replays) != 1 {
		t.Fatalf("cancelled %d times, replays %d, %v then %v", f.m.cancelCount, len(f.delegated.replays), first.Msg, again.Msg)
	}
	if w := f.delegated.writes; len(w) != 1 || w[0].ResourceID != "O1" || w[0].ResourceName != "O1" || w[0].RequestID.String() != cancelRequestID {
		t.Fatalf("audit writes = %+v", w)
	}
}

func TestOwnerCancellationReplaysAndLeavesNoDelegatedRecord(t *testing.T) {
	f := cancellingFixture(t)
	first, err := f.app.CancelSellerOrder(accessCtx("CancelSellerOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(cancelRequest()))
	if err != nil {
		t.Fatal(err)
	}
	again, err := f.app.CancelSellerOrder(accessCtx("CancelSellerOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(cancelRequest()))
	if err != nil {
		t.Fatal(err)
	}
	if f.m.cancelCount != 1 || f.m.sellerCancel.Actor != nil || !proto.Equal(first.Msg, again.Msg) {
		t.Fatalf("cancelled %d times, actor %v", f.m.cancelCount, f.m.sellerCancel.Actor)
	}
	key := f.app.idem.(*fakeIdem).keys[0]
	if key.StoreID != idfixture.Store(700) || key.Method != orderingv1alpha1connect.OrderingAppServiceCancelSellerOrderProcedure || key.RequestID.String() != cancelRequestID {
		t.Fatalf("key = %+v", key)
	}
	if len(f.delegated.writes)+len(f.delegated.replays)+len(f.delegated.failures) != 0 {
		t.Fatal("an owner cancellation must not reach the delegated audit")
	}
}

func TestCancellationNeedsARequestIDForOwnerAndDelegate(t *testing.T) {
	f := cancellingFixture(t)
	msg := cancelRequest()
	msg.RequestId = ""
	_, err := f.app.CancelSellerOrder(accessCtx("CancelSellerOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(msg))
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("owner = %v", err)
	}
	_, err = f.client(t).CancelSellerOrder(t.Context(), delegatedRequest(msg))
	if connect.CodeOf(err) != connect.CodeInvalidArgument || f.m.cancelCount != 0 {
		t.Fatalf("delegate = %v, cancelled %d", err, f.m.cancelCount)
	}
}

func TestDelegatedCancellationRefusedBeforeTheWriteRecordsAFailure(t *testing.T) {
	f := cancellingFixture(t)
	f.delegated.deny = apperr.DeveloperOnly(apperr.KindPermissionDenied, "no")
	_, err := f.client(t).CancelSellerOrder(t.Context(), delegatedRequest(cancelRequest()))
	if connect.CodeOf(err) != connect.CodePermissionDenied || f.m.cancelCount != 0 || len(f.delegated.failures) != 1 {
		t.Fatalf("err = %v, cancelled %d, failures %d", err, f.m.cancelCount, len(f.delegated.failures))
	}
}
