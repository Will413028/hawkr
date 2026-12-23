package ordering

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	moneypb "google.golang.org/genproto/googleapis/type/money"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1alpha1/orderingv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	modordering "github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

type refundingModule struct {
	fakeModule
	sellerRefundIn *modordering.RefundSellerOrderInput
	rejected       []int64
}

func (m *refundingModule) RefundSellerOrder(_ context.Context, in modordering.RefundSellerOrderInput) (modordering.SellerRefund, error) {
	m.sellerRefundIn = &in
	return modordering.SellerRefund{}, apperr.InvalidInputOn([]string{"refund_amount"}, "over").WithReason(apperr.ReasonRefundAmountExceeded)
}

func (m *refundingModule) RejectReturnRequest(_ context.Context, storeID int64, _ uuid.UUID, _ string) error {
	m.rejected = append(m.rejected, storeID)
	return apperr.FailedPrecondition("no").WithReason(apperr.ReasonReturnRejectionNotAllowed)
}

func TestAfterSaleWritesUseTheContractCapabilityAndParseTheirInput(t *testing.T) {
	f := newQueryFixture(t)
	m := &refundingModule{}
	f.app.m = m
	ctx := accountCtx(5)
	_, err := f.app.RejectReturnRequest(ctx, connect.NewRequest(&pb.RejectReturnRequestRequest{ReturnRequestId: uuid.NewV7().String(), Reason: "x"}))
	if apperr.KindOf(err) != apperr.KindFailedPrecondition || f.acting.asked != seller.CapOrderContract || len(m.rejected) != 1 || m.rejected[0] != 700 {
		t.Fatalf("err = %v, capability = %s, calls = %v", err, f.acting.asked, m.rejected)
	}
	if _, err := f.app.RejectReturnRequest(ctx, connect.NewRequest(&pb.RejectReturnRequestRequest{ReturnRequestId: "nope", Reason: "x"})); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("bad id err = %v", err)
	}
	request := &pb.RefundSellerOrderRequest{OrderNo: "O1", Amount: &moneypb.Money{CurrencyCode: "TWD", Units: 30}, Reason: "少寄", RequestId: uuid.NewV4().String()}
	if _, err := f.app.RefundSellerOrder(ctx, connect.NewRequest(request)); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("over limit err = %v", err)
	}
	if in := m.sellerRefundIn; in == nil || in.StoreID != 700 || in.Amount != 30 || in.Currency != "TWD" || in.RequestID.String() != request.RequestId {
		t.Fatalf("input = %+v", in)
	}
	m.sellerRefundIn = nil
	request.RequestId = ""
	if _, err := f.app.RefundSellerOrder(ctx, connect.NewRequest(request)); apperr.KindOf(err) != apperr.KindInvalidInput || m.sellerRefundIn != nil {
		t.Fatalf("missing request_id err = %v", err)
	}
}

func TestAfterSaleFieldPathsNameRequestFields(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		missing []string
	}{
		"create return": {rpc.CheckFieldPaths((&pb.CreateReturnRequestRequest{}).ProtoReflect().Descriptor(), createReturnPaths)},
		"report":        {rpc.CheckFieldPaths((&pb.ReportNotReceivedRequest{}).ProtoReflect().Descriptor(), reportPaths)},
		"ship":          {rpc.CheckFieldPaths((&pb.ShipReturnRequest{}).ProtoReflect().Descriptor(), shipReturnPaths)},
		"approve":       {rpc.CheckFieldPaths((&pb.ApproveReturnRequestRequest{}).ProtoReflect().Descriptor(), approveReturnPaths)},
		"confirm":       {rpc.CheckFieldPaths((&pb.ConfirmReturnReceiptRequest{}).ProtoReflect().Descriptor(), confirmReturnPaths)},
		"seller refund": {rpc.CheckFieldPaths((&pb.RefundSellerOrderRequest{}).ProtoReflect().Descriptor(), sellerRefundPaths)},
	} {
		if len(tc.missing) > 0 {
			t.Errorf("%s: %v", name, tc.missing)
		}
	}
}

func TestEveryAfterSaleMethodIsNotDelegable(t *testing.T) {
	t.Parallel()
	for _, procedure := range []string{
		orderingv1alpha1connect.OrderingAppServiceCreateReturnRequestProcedure,
		orderingv1alpha1connect.OrderingAppServiceReportNotReceivedProcedure,
		orderingv1alpha1connect.OrderingAppServiceWithdrawAfterSaleProcedure,
		orderingv1alpha1connect.OrderingAppServiceShipReturnProcedure,
		orderingv1alpha1connect.OrderingAppServiceListAfterSalesProcedure,
		orderingv1alpha1connect.OrderingAppServiceGetAfterSaleProcedure,
		orderingv1alpha1connect.OrderingAppServiceListSellerAfterSalesProcedure,
		orderingv1alpha1connect.OrderingAppServiceGetSellerAfterSaleProcedure,
		orderingv1alpha1connect.OrderingAppServiceApproveReturnRequestProcedure,
		orderingv1alpha1connect.OrderingAppServiceRejectReturnRequestProcedure,
		orderingv1alpha1connect.OrderingAppServiceRefundReturnWithoutShippingProcedure,
		orderingv1alpha1connect.OrderingAppServiceConfirmReturnReceiptProcedure,
		orderingv1alpha1connect.OrderingAppServiceExtendReturnConfirmationProcedure,
		orderingv1alpha1connect.OrderingAppServiceApproveNotReceivedReportProcedure,
		orderingv1alpha1connect.OrderingAppServiceRejectNotReceivedReportProcedure,
		orderingv1alpha1connect.OrderingAppServiceRefundSellerOrderProcedure,
	} {
		if DelegatedDeclaration.NotDelegable[procedure] == "" {
			t.Errorf("%s must be declared not delegable", procedure)
		}
		if _, ok := DelegatedDeclaration.Methods[procedure]; ok {
			t.Errorf("%s must not be a delegated method", procedure)
		}
	}
}

func TestSellerOrderDetailMasksTheReturnAddressForADelegatedOperator(t *testing.T) {
	f := newQueryFixture(t)
	id := f.m.page.Orders[0].ID
	f.m.detail.ID = id
	now := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	address := &modordering.ShippingRecipient{ReceiverName: "王小明", ReceiverPhone: "0912345678", Destination: postaladdr.Address{RegionCode: "TW", PostalCode: "106", Lines: []string{"信義路 1 號"}}}
	f.m.afterSales = map[uuid.UUID]modordering.AfterSales{id: {ReturnRequests: []modordering.ReturnRequest{{
		ID: uuid.NewV7(), Status: "APPROVED", Reason: "OTHER", Description: "私人說明", RequestedAt: now, RespondDueAt: now, ShipBackDueAt: &now,
		ReturnAddress: address, ShippingPayer: modordering.ShippingPaidByBuyer,
		Evidence: []modordering.AfterSaleEvidence{{ID: uuid.NewV7(), Role: modordering.EvidenceBuyerClaim}},
	}}}}
	member, err := f.app.GetSellerOrder(accountCtx(5), connect.NewRequest(&pb.GetSellerOrderRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	own := member.Msg.GetOrder().GetAfterSales()[0].GetReturnRequest()
	if own.GetReturnAddress().GetReceiverPhone() != "0912345678" || len(own.GetEvidence()) != 1 || own.GetDescription() != "私人說明" {
		t.Fatalf("member view = %v", own)
	}
	delegated, err := f.client(t).GetSellerOrder(context.Background(), delegatedRequest(&pb.GetSellerOrderRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	masked := delegated.Msg.GetOrder().GetAfterSales()[0].GetReturnRequest()
	if masked.GetReturnAddress().GetReceiverPhone() == "0912345678" || masked.GetReturnAddress().GetReceiverName() == "王小明" ||
		masked.GetReturnAddress().GetAddress().GetPostalCode() != "" || len(masked.GetReturnAddress().GetAddress().GetAddressLines()) != 0 ||
		len(masked.GetEvidence()) != 0 || masked.GetDescription() != "" {
		t.Fatalf("delegated view = %v", masked)
	}
}

type fakeEvidence struct{}

func (fakeEvidence) EvidenceAsset(context.Context, uuid.UUID) (uuid.UUID, int64, int64, error) {
	return uuid.NewV7(), 50, 700, nil
}

func (fakeEvidence) ReadEvidence(context.Context, uuid.UUID) (io.ReadCloser, string, error) {
	return io.NopCloser(strings.NewReader("photo")), "image/jpeg", nil
}

func TestEvidenceFileIsOnlyServedToTheOrderBuyerAndStore(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		account int64
		store   int64
		want    int
	}{
		"order buyer":            {account: 5, store: 1, want: http.StatusOK},
		"store member":           {account: 6, store: 700, want: http.StatusOK},
		"another buyer or store": {account: 6, store: 701, want: http.StatusNotFound},
	} {
		h := NewEvidenceFiles(fakeEvidence{}, fakeBuyers{5: 50, 6: 60}, &fakeActing{storeID: tc.store}, nil)
		r := httptest.NewRequestWithContext(accountCtx(tc.account), http.MethodGet, "/", nil)
		r.SetPathValue("evidence", uuid.NewV7().String())
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want || (tc.want == http.StatusOK) != (w.Body.String() == "photo") {
			t.Errorf("%s: status %d body %q, want %d", name, w.Code, w.Body.String(), tc.want)
		}
	}
	w := httptest.NewRecorder()
	NewEvidenceFiles(fakeEvidence{}, fakeBuyers{}, &fakeActing{}, nil).ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))
	if w.Code != http.StatusUnauthorized {
		t.Errorf("anonymous status = %d", w.Code)
	}
}

func TestAdminEvidenceFileIsOnlyServedToAnAdmin(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		ctx    context.Context
		status int
	}{
		"admin":     {adminCtx(), http.StatusOK},
		"account":   {accountCtx(5), http.StatusForbidden},
		"anonymous": {context.Background(), http.StatusUnauthorized},
	} {
		r := httptest.NewRequestWithContext(tc.ctx, http.MethodGet, "/", nil)
		r.SetPathValue("evidence", uuid.NewV7().String())
		w := httptest.NewRecorder()
		NewAdminEvidenceFiles(fakeEvidence{}, nil).ServeHTTP(w, r)
		if w.Code != tc.status || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Errorf("%s: status = %d, headers = %v", name, w.Code, w.Header())
		}
	}
}
