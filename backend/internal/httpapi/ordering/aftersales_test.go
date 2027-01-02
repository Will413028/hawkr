package ordering

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	moneypb "google.golang.org/genproto/googleapis/type/money"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1/orderingv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	modordering "github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type refundingModule struct {
	fakeModule
	sellerRefundIn *modordering.RefundSellerOrderInput
	rejected       []ids.StoreID
}

func (m *refundingModule) RefundSellerOrder(_ context.Context, in modordering.RefundSellerOrderInput) (modordering.SellerRefund, error) {
	m.sellerRefundIn = &in
	return modordering.SellerRefund{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "over").On("refund_amount").WithReason(apperr.ReasonRefundAmountExceeded)
}

func (m *refundingModule) RejectReturnRequest(_ context.Context, storeID ids.StoreID, _ ids.ReturnRequestID, _ string) error {
	m.rejected = append(m.rejected, storeID)
	return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "no").WithReason(apperr.ReasonReturnRejectionNotAllowed)
}

func TestAfterSaleWritesUseTheContractCapabilityAndParseTheirInput(t *testing.T) {
	f := newQueryFixture(t)
	m := &refundingModule{}
	f.app.m = m
	ctx := accountCtx(idfixture.Account(5))
	_, err := f.app.RejectReturnRequest(accessCtx("RejectReturnRequest", ctx), connect.NewRequest(&pb.RejectReturnRequestRequest{ReturnRequestId: uuid.NewV7().String(), Reason: "x"}))
	if apperr.KindOf(err) != apperr.KindFailedPrecondition || f.acting.asked != seller.CapOrderContract || len(m.rejected) != 1 || m.rejected[0] != idfixture.Store(700) {
		t.Fatalf("err = %v, capability = %s, calls = %v", err, f.acting.asked, m.rejected)
	}
	if _, err := f.app.RejectReturnRequest(accessCtx("RejectReturnRequest", ctx), connect.NewRequest(&pb.RejectReturnRequestRequest{ReturnRequestId: "nope", Reason: "x"})); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("bad id err = %v", err)
	}
	request := &pb.RefundSellerOrderRequest{OrderNo: "O1", Amount: &moneypb.Money{CurrencyCode: "TWD", Units: 30}, Reason: "少寄", RequestId: uuid.NewV4().String()}
	if _, err := f.app.RefundSellerOrder(accessCtx("RefundSellerOrder", ctx), connect.NewRequest(request)); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("over limit err = %v", err)
	}
	if in := m.sellerRefundIn; in == nil || in.StoreID != idfixture.Store(700) || in.Amount != 30 || in.Currency != "TWD" || in.Actor != nil {
		t.Fatalf("input = %+v", in)
	}
	m.sellerRefundIn = nil
	request.RequestId = ""
	if _, err := f.app.RefundSellerOrder(accessCtx("RefundSellerOrder", ctx), connect.NewRequest(request)); apperr.KindOf(err) != apperr.KindInvalidInput || m.sellerRefundIn != nil {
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
		orderingv1connect.OrderingAppServiceCreateReturnRequestProcedure,
		orderingv1connect.OrderingAppServiceReportNotReceivedProcedure,
		orderingv1connect.OrderingAppServiceWithdrawAfterSaleProcedure,
		orderingv1connect.OrderingAppServiceShipReturnProcedure,
		orderingv1connect.OrderingAppServiceListAfterSalesProcedure,
		orderingv1connect.OrderingAppServiceGetAfterSaleProcedure,
		orderingv1connect.OrderingAppServiceListSellerAfterSalesProcedure,
		orderingv1connect.OrderingAppServiceGetSellerAfterSaleProcedure,
		orderingv1connect.OrderingAppServiceApproveReturnRequestProcedure,
		orderingv1connect.OrderingAppServiceRejectReturnRequestProcedure,
		orderingv1connect.OrderingAppServiceRefundReturnWithoutShippingProcedure,
		orderingv1connect.OrderingAppServiceConfirmReturnReceiptProcedure,
		orderingv1connect.OrderingAppServiceExtendReturnConfirmationProcedure,
		orderingv1connect.OrderingAppServiceApproveNotReceivedReportProcedure,
		orderingv1connect.OrderingAppServiceRejectNotReceivedReportProcedure,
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
	f.m.afterSales = map[ids.OrderID]modordering.AfterSales{id: {ReturnRequests: []modordering.ReturnRequest{{
		ID: ids.New[ids.ReturnRequestID](uuid.NewV7), Status: "APPROVED", Reason: "OTHER", Description: "私人說明", RequestedAt: now, RespondDueAt: now, ShipBackDueAt: &now,
		ReturnAddress: address, ShippingPayer: modordering.ShippingPaidByBuyer,
		Evidence: []modordering.AfterSaleEvidence{{ID: ids.New[ids.AfterSaleEvidenceID](uuid.NewV7), Role: modordering.EvidenceBuyerClaim}},
	}}}}
	member, err := f.app.GetSellerOrder(accessCtx("GetSellerOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.GetSellerOrderRequest{OrderNo: "O1"}))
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

type approvingModule struct {
	fakeModule
	in  []modordering.ApproveReturnRequestInput
	err error
}

func (m *approvingModule) ApproveReturnRequest(_ context.Context, in modordering.ApproveReturnRequestInput) error {
	m.in = append(m.in, in)
	return m.err
}

func TestApproveReturnRequestPassesTheReturnLabelWithTheActingAccount(t *testing.T) {
	f := newQueryFixture(t)
	m := &approvingModule{err: apperr.DeveloperOnly(apperr.KindInvalidInput, "tracking number is required").On("return_label.tracking_no")}
	f.app.m = m
	request := &pb.ApproveReturnRequestRequest{
		ReturnRequestId: uuid.NewV7().String(),
		ReturnAddress:   &pb.ReturnAddress{ReceiverName: "倉管", Address: &commonpb.PostalAddress{RegionCode: "TW"}},
		ReturnLabel:     &pb.ReturnLabel{StagedToken: "label-1", Carrier: pb.Carrier_CARRIER_OTHER, CarrierName: "快遞", TrackingNo: "R-1"},
	}
	if _, err := f.app.ApproveReturnRequest(accessCtx("ApproveReturnRequest", accountCtx(idfixture.Account(5))), connect.NewRequest(request)); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("err = %v", err)
	}
	want := modordering.ReturnLabelInput{StagedToken: "label-1", Carrier: modordering.CarrierOther, CarrierName: "快遞", TrackingNo: "R-1"}
	if len(m.in) != 1 || m.in[0].AccountID != idfixture.Account(5) || m.in[0].StoreID != idfixture.Store(700) || m.in[0].Label == nil || *m.in[0].Label != want {
		t.Fatalf("input = %+v", m.in)
	}
	request.ReturnLabel = nil
	_, _ = f.app.ApproveReturnRequest(accessCtx("ApproveReturnRequest", accountCtx(idfixture.Account(5))), connect.NewRequest(request))
	if len(m.in) != 2 || m.in[1].Label != nil {
		t.Fatalf("input without a label = %+v", m.in)
	}
}

func TestReturnLabelLinkIsGivenToThePartiesButNotToADelegatedOperator(t *testing.T) {
	f := newQueryFixture(t)
	id := f.m.page.Orders[0].ID
	f.m.detail.ID = id
	now := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	label := ids.New[ids.AfterSaleEvidenceID](uuid.NewV7)
	f.m.afterSales = map[ids.OrderID]modordering.AfterSales{id: {ReturnRequests: []modordering.ReturnRequest{{
		ID: ids.New[ids.ReturnRequestID](uuid.NewV7), Status: "APPROVED", Reason: "DEFECTIVE", RequestedAt: now, RespondDueAt: now, ShipBackDueAt: &now,
		ShippingPayer: modordering.ShippingPaidBySeller, ReturnCarrier: modordering.CarrierBlackCat, ReturnTrackingNo: "R-1",
		Label: &modordering.AfterSaleEvidence{ID: label, Role: modordering.EvidenceReturnLabel},
	}}}}
	member, err := f.app.GetSellerOrder(accessCtx("GetSellerOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.GetSellerOrderRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	own := member.Msg.GetOrder().GetAfterSales()[0].GetReturnRequest()
	if own.GetReturnLabelUrl() != "/api/files/app/after_sale_evidence/"+label.String() || len(own.GetEvidence()) != 0 ||
		own.GetReturnCarrier() != pb.Carrier_CARRIER_BLACK_CAT || own.GetReturnTrackingNo() != "R-1" {
		t.Fatalf("member view = %v", own)
	}
	delegated, err := f.client(t).GetSellerOrder(context.Background(), delegatedRequest(&pb.GetSellerOrderRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	if masked := delegated.Msg.GetOrder().GetAfterSales()[0].GetReturnRequest(); masked.GetReturnLabelUrl() != "" {
		t.Fatalf("delegated view = %v", masked)
	}
}

type typedEvidence struct {
	fakeEvidence
	contentType string
}

func (e typedEvidence) ReadEvidence(context.Context, ids.AssetID) (io.ReadCloser, string, error) {
	return io.NopCloser(strings.NewReader("file")), e.contentType, nil
}

func TestEvidenceFilesOtherThanImagesAreDownloadedInsteadOfOpened(t *testing.T) {
	t.Parallel()
	for contentType, want := range map[string]string{
		"application/pdf": `attachment; filename="after-sale-document.pdf"`,
		"image/png":       "",
	} {
		for name, h := range map[string]struct {
			handler http.Handler
			ctx     context.Context
		}{
			"party": {NewEvidenceFiles(typedEvidence{contentType: contentType}, rpc.NewCaller(fakeBuyers{idfixture.Account(5): idfixture.Buyer(50)}, &fakeActing{}), slog.New(slog.DiscardHandler)), evidenceCtx(idfixture.Account(5))},
			"admin": {NewAdminEvidenceFiles(typedEvidence{contentType: contentType}, slog.New(slog.DiscardHandler)), adminCtx()},
		} {
			r := httptest.NewRequestWithContext(h.ctx, http.MethodGet, "/", nil)
			r.SetPathValue("evidence", uuid.NewV7().String())
			w := httptest.NewRecorder()
			h.handler.ServeHTTP(w, r)
			if w.Code != http.StatusOK || w.Header().Get("Content-Disposition") != want ||
				w.Header().Get("Content-Type") != contentType || w.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("%s %s: %d %v", name, contentType, w.Code, w.Header())
			}
		}
	}
}

type fakeEvidence struct{}

func (fakeEvidence) EvidenceAsset(context.Context, ids.AfterSaleEvidenceID) (ids.AssetID, ids.BuyerID, ids.StoreID, error) {
	return ids.New[ids.AssetID](uuid.NewV7), idfixture.Buyer(50), idfixture.Store(700), nil
}

func (fakeEvidence) ReadEvidence(context.Context, ids.AssetID) (io.ReadCloser, string, error) {
	return io.NopCloser(strings.NewReader("photo")), "image/jpeg", nil
}

func (fakeEvidence) StoreEvidenceHidden(context.Context, ids.AfterSaleEvidenceID) (bool, error) {
	return false, nil
}

type hiddenEvidence struct{ fakeEvidence }

func (hiddenEvidence) StoreEvidenceHidden(context.Context, ids.AfterSaleEvidenceID) (bool, error) {
	return true, nil
}

func TestEvidenceFileIsOnlyServedToTheOrderBuyerAndStore(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		account ids.AccountID
		store   ids.StoreID
		want    int
	}{
		"order buyer":            {account: idfixture.Account(5), store: idfixture.Store(1), want: http.StatusOK},
		"store member":           {account: idfixture.Account(6), store: idfixture.Store(700), want: http.StatusOK},
		"another buyer or store": {account: idfixture.Account(6), store: idfixture.Store(701), want: http.StatusNotFound},
	} {
		h := NewEvidenceFiles(fakeEvidence{}, rpc.NewCaller(fakeBuyers{idfixture.Account(5): idfixture.Buyer(50), idfixture.Account(6): idfixture.Buyer(60)}, &fakeActing{storeID: tc.store}), slog.New(slog.DiscardHandler))
		r := httptest.NewRequestWithContext(evidenceCtx(tc.account), http.MethodGet, "/", nil)
		r.SetPathValue("evidence", uuid.NewV7().String())
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want || (tc.want == http.StatusOK) != (w.Body.String() == "photo") {
			t.Errorf("%s: status %d body %q, want %d", name, w.Code, w.Body.String(), tc.want)
		}
	}
	w := httptest.NewRecorder()
	NewEvidenceFiles(fakeEvidence{}, rpc.NewCaller(fakeBuyers{}, &fakeActing{}), slog.New(slog.DiscardHandler)).ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))
	if w.Code != http.StatusUnauthorized {
		t.Errorf("anonymous status = %d", w.Code)
	}
}

func TestEvidenceIsNotServedToAStoreMemberWithoutTheFulfilCapability(t *testing.T) {
	t.Parallel()
	acting := &fakeActing{storeID: idfixture.Store(700), err: apperr.DeveloperOnly(apperr.KindPermissionDenied, "no capability")}
	h := NewEvidenceFiles(fakeEvidence{}, rpc.NewCaller(fakeBuyers{idfixture.Account(6): idfixture.Buyer(60)}, acting), slog.New(slog.DiscardHandler))
	r := httptest.NewRequestWithContext(evidenceCtx(idfixture.Account(6)), http.MethodGet, "/", nil)
	r.SetPathValue("evidence", uuid.NewV7().String())
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusNotFound || w.Body.String() == "photo" || acting.asked != seller.CapOrderFulfill {
		t.Fatalf("status %d body %q asked %q", w.Code, w.Body.String(), acting.asked)
	}
}

func TestEvidenceForAnAccountWithoutABuyerIsAnInvariantFailure(t *testing.T) {
	t.Parallel()
	acting := &fakeActing{storeID: idfixture.Store(700)}
	h := NewEvidenceFiles(fakeEvidence{}, rpc.NewCaller(missingBuyer{}, acting), slog.New(slog.DiscardHandler))
	r := httptest.NewRequestWithContext(evidenceCtx(idfixture.Account(6)), http.MethodGet, "/", nil)
	r.SetPathValue("evidence", uuid.NewV7().String())
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusInternalServerError || acting.asked != "" {
		t.Fatalf("status %d asked %q", w.Code, acting.asked)
	}
}

type missingBuyer struct{}

func (missingBuyer) CurrentBuyerID(context.Context, ids.AccountID) (ids.BuyerID, error) {
	return ids.BuyerID{}, apperr.DeveloperOnly(apperr.KindNotFound, "no buyer identity")
}

func TestHiddenEvidenceIsNotServedToTheStore(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		account ids.AccountID
		want    int
	}{
		"store member": {account: idfixture.Account(6), want: http.StatusNotFound},
		"order buyer":  {account: idfixture.Account(5), want: http.StatusOK},
	} {
		h := NewEvidenceFiles(hiddenEvidence{}, rpc.NewCaller(fakeBuyers{idfixture.Account(5): idfixture.Buyer(50), idfixture.Account(6): idfixture.Buyer(60)}, &fakeActing{storeID: idfixture.Store(700)}), slog.New(slog.DiscardHandler))
		r := httptest.NewRequestWithContext(evidenceCtx(tc.account), http.MethodGet, "/", nil)
		r.SetPathValue("evidence", uuid.NewV7().String())
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s: status %d, want %d", name, w.Code, tc.want)
		}
	}
}

func TestAfterSaleMessagesOfAnOrderWithoutPersonalDataOmitIt(t *testing.T) {
	at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	order := modordering.Order{ID: ids.New[ids.OrderID](uuid.NewV7), OrderNo: "O1", Currency: "TWD", PersonalDataClearedAt: &at}
	evidence := []modordering.AfterSaleEvidence{{ID: ids.New[ids.AfterSaleEvidenceID](uuid.NewV7), Role: modordering.EvidenceBuyerClaim}}
	for name, a := range map[string]modordering.AfterSale{
		"return": {ID: ids.New[ids.AfterSaleCaseID](uuid.NewV7), OrderNo: "O1", Type: modordering.AfterSaleReturn, Return: &modordering.ReturnRequest{
			Description: "壞了", ReturnAddress: &modordering.ShippingRecipient{ReceiverName: "店"}, Evidence: evidence, Label: &evidence[0],
		}},
		"not received": {ID: ids.New[ids.AfterSaleCaseID](uuid.NewV7), OrderNo: "O1", Type: modordering.AfterSaleNotReceived, NotReceived: &modordering.NotReceivedReport{Description: "沒收到"}},
	} {
		got, err := toAfterSale(order, a, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		r, n := got.GetReturnRequest(), got.GetNotReceivedReport()
		if r.GetDescription() != "" || r.GetReturnAddress() != nil || len(r.GetEvidence()) != 0 || r.GetReturnLabelUrl() != "" || n.GetDescription() != "" {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestAdminEvidenceFileIsOnlyServedToAnAdmin(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		ctx    context.Context
		status int
	}{
		"admin":     {adminCtx(), http.StatusOK},
		"account":   {accountCtx(idfixture.Account(5)), http.StatusForbidden},
		"anonymous": {context.Background(), http.StatusUnauthorized},
	} {
		r := httptest.NewRequestWithContext(tc.ctx, http.MethodGet, "/", nil)
		r.SetPathValue("evidence", uuid.NewV7().String())
		w := httptest.NewRecorder()
		NewAdminEvidenceFiles(fakeEvidence{}, slog.New(slog.DiscardHandler)).ServeHTTP(w, r)
		if w.Code != tc.status || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Errorf("%s: status = %d, headers = %v", name, w.Code, w.Header())
		}
	}
}

func TestAfterSaleMessagesSayTheRefundWasRevoked(t *testing.T) {
	order := modordering.Order{ID: ids.New[ids.OrderID](uuid.NewV7), OrderNo: "O1", Currency: "TWD"}
	for _, revoked := range []bool{true, false} {
		for name, a := range map[string]modordering.AfterSale{
			"return":       {ID: ids.New[ids.AfterSaleCaseID](uuid.NewV7), OrderNo: "O1", Type: modordering.AfterSaleReturn, Return: &modordering.ReturnRequest{Status: modordering.ReturnReceived, RefundRevoked: revoked}},
			"not received": {ID: ids.New[ids.AfterSaleCaseID](uuid.NewV7), OrderNo: "O1", Type: modordering.AfterSaleNotReceived, NotReceived: &modordering.NotReceivedReport{Status: modordering.NotReceivedApproved, RefundRevoked: revoked}},
		} {
			if got := toAfterSaleSummary(a).GetRefundRevoked(); got != revoked {
				t.Errorf("%s 摘要 refund_revoked = %v，要 %v", name, got, revoked)
			}
			full, err := toAfterSale(order, a, nil, false)
			if err != nil || full.GetRefundRevoked() != revoked {
				t.Errorf("%s 詳情 refund_revoked = %v，要 %v，err = %v", name, full.GetRefundRevoked(), revoked, err)
			}
		}
	}
}
