package buyerprocurement

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type quoteFake struct {
	lists    []procurement.ListSellerResponsesInput
	puts     []int32
	deletes  []int32
	accepts  []procurement.AcceptSellerQuoteInput
	err      error
	page     procurement.SellerResponsePage
	entry    procurement.ShortlistEntry
	accepted procurement.QuoteAcceptance
	previews []procurement.PreviewQuoteCheckoutInput
	checkout procurement.QuoteCheckout
}

func (f *fakeModule) PreviewQuoteCheckout(_ context.Context, in procurement.PreviewQuoteCheckoutInput) (procurement.QuoteCheckout, error) {
	f.quote.previews = append(f.quote.previews, in)
	return f.quote.checkout, f.quote.err
}

func (f *fakeModule) ListSellerResponses(_ context.Context, in procurement.ListSellerResponsesInput) (procurement.SellerResponsePage, error) {
	f.quote.lists = append(f.quote.lists, in)
	return f.quote.page, f.quote.err
}

func (f *fakeModule) PutShortlistEntry(_ context.Context, _ ids.BuyerID, _ ids.ProcurementRequestID, _ ids.SellerResponseID, version int32) (procurement.ShortlistEntry, error) {
	f.quote.puts = append(f.quote.puts, version)
	e := f.quote.entry
	e.Version = version
	return e, f.quote.err
}

func (f *fakeModule) DeleteShortlistEntry(_ context.Context, _ ids.BuyerID, _ ids.ProcurementRequestID, _ ids.SellerResponseID, version int32) (procurement.ShortlistEntry, error) {
	f.quote.deletes = append(f.quote.deletes, version)
	e := f.quote.entry
	e.Version, e.Present = version, false
	return e, f.quote.err
}

func (f *fakeModule) AcceptSellerQuote(_ context.Context, in procurement.AcceptSellerQuoteInput) (procurement.QuoteAcceptance, error) {
	f.quote.accepts = append(f.quote.accepts, in)
	return f.quote.accepted, f.quote.err
}

func testQuote() procurement.SellerQuote {
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	return procurement.SellerQuote{
		ResponseType: "MANUAL_QUOTE", SpecNote: "規格如圖", OfferedQuantity: 3,
		Currency: "TWD", GoodsAmount: 900, ShippingAmount: 100, TotalAmount: 1000,
		HandlingDays: 3, PromisedDeliveryDate: &day, ValidUntil: day.Add(96 * time.Hour), TermsNote: "月結", DeviationDisclosure: "無",
	}
}

func TestQuoteMethodsValidateAtTheEntryAndNameTheField(t *testing.T) {
	m := &fakeModule{}
	c := setup(t, m)
	call := func(name string, f func() error, field string) {
		t.Helper()
		err := f()
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s：%v，要 INVALID_ARGUMENT", name, err)
			return
		}
		if got := violationFields(t, err); len(got) != 1 || got[0] != field {
			t.Errorf("%s：欄位 = %v，要 [%s]", name, got, field)
		}
	}
	list := func(r *pb.ListSellerResponsesRequest) func() error {
		return func() error {
			_, err := c.ListSellerResponses(t.Context(), as(connect.NewRequest(r), accountID))
			return err
		}
	}
	call("list 沒有 request_id", list(&pb.ListSellerResponsesRequest{PublicationId: goodID}), "request_id")
	call("list 沒有 publication_id", list(&pb.ListSellerResponsesRequest{RequestId: goodID}), "publication_id")
	call("list publication_id 不合法", list(&pb.ListSellerResponsesRequest{RequestId: goodID, PublicationId: "x"}), "publication_id")

	put := func(r *pb.PutShortlistEntryRequest) func() error {
		return func() error {
			_, err := c.PutShortlistEntry(t.Context(), as(connect.NewRequest(r), accountID))
			return err
		}
	}
	del := func(r *pb.DeleteShortlistEntryRequest) func() error {
		return func() error {
			_, err := c.DeleteShortlistEntry(t.Context(), as(connect.NewRequest(r), accountID))
			return err
		}
	}
	for name, version := range map[string]string{"空": "", "不是數字": "x", "零": "0", "負數": "-1", "超過 int32": "4294967296"} {
		call("put 版本 "+name, put(&pb.PutShortlistEntryRequest{RequestId: goodID, SellerResponseId: goodID, SellerResponseVersion: version}), "seller_response_version")
		call("delete 版本 "+name, del(&pb.DeleteShortlistEntryRequest{RequestId: goodID, SellerResponseId: goodID, SellerResponseVersion: version}), "seller_response_version")
	}
	call("put 沒有回價", put(&pb.PutShortlistEntryRequest{RequestId: goodID, SellerResponseVersion: "1"}), "seller_response_id")
	call("delete 沒有需求", del(&pb.DeleteShortlistEntryRequest{SellerResponseId: goodID, SellerResponseVersion: "1"}), "request_id")

	accept := func(r *pb.AcceptSellerQuoteRequest) func() error {
		return func() error {
			_, err := c.AcceptSellerQuote(t.Context(), as(connect.NewRequest(r), accountID))
			return err
		}
	}
	good := func() *pb.AcceptSellerQuoteRequest {
		return acceptRequest()
	}
	a := good()
	a.ClientRequestId = ""
	call("accept 沒有冪等鍵", accept(a), "client_request_id")
	a = good()
	a.ClientRequestId = "x"
	call("accept 冪等鍵不是 UUIDv4", accept(a), "client_request_id")
	a = good()
	a.SellerResponseId = ""
	call("accept 沒有回價", accept(a), "seller_response_id")
	a = good()
	a.ExpectedSellerResponseVersion = "0"
	call("accept 版本是零", accept(a), "expected_seller_response_version")
	a = good()
	a.ExpectedSellerFacingHash = ""
	call("accept 沒有 hash", accept(a), "expected_seller_facing_hash")
	a = good()
	a.ReceiverName = ""
	call("accept 沒有收件人", accept(a), "receiver_name")
	a = good()
	a.ReceiverPhone = ""
	call("accept 沒有電話", accept(a), "receiver_phone")
	a = good()
	a.Destination = nil
	call("accept 沒有地址", accept(a), "destination")

	if len(m.quote.lists)+len(m.quote.puts)+len(m.quote.deletes)+len(m.quote.accepts) != 0 {
		t.Fatalf("驗證失敗的請求不該進到模組：%+v", m.quote)
	}
}

func acceptRequest() *pb.AcceptSellerQuoteRequest {
	return &pb.AcceptSellerQuoteRequest{
		RequestId: goodID, ClientRequestId: goodID, SellerResponseId: goodID, ExpectedSellerResponseVersion: "2", ExpectedSellerFacingHash: "h",
		ReceiverName: "收件人甲", ReceiverPhone: "0912345678",
		Destination: &commonpb.PostalAddress{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000020", AddressLines: []string{"秘密路一段99號"}},
	}
}

func TestQuoteMethodsRequireTheBuyerAccount(t *testing.T) {
	m := &fakeModule{}
	c := setup(t, m)
	if _, err := c.ListSellerResponses(t.Context(), connect.NewRequest(&pb.ListSellerResponsesRequest{RequestId: goodID, PublicationId: goodID})); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("沒有登入：%v", err)
	}
	if len(m.quote.lists) != 0 {
		t.Fatal("沒有登入不該進到模組")
	}
}

func TestListSellerResponsesMapsTheRowsAndStoreCards(t *testing.T) {
	m := &fakeModule{}
	id := ids.MustParse[ids.SellerResponseID]("44444444-4444-4444-8444-444444444444")
	m.quote.page = procurement.SellerResponsePage{
		NextPageToken: "next",
		Responses: []procurement.SellerResponse{
			{ID: id, Version: 2, Status: procurement.ResponseActive, PayloadHash: "p", SubmittedAt: rfqTime, StoreID: idfixture.Store(7), Quote: testQuote(), OutsideBuyerRequestedRange: true, Shortlisted: true, Acceptability: procurement.AcceptabilityAcceptable},
			{ID: id, Version: 1, Status: procurement.ResponseWithdrawn, StoreID: idfixture.Store(404), Quote: testQuote(), Acceptability: procurement.AcceptabilityWithdrawn},
		},
	}
	c := setup(t, m)
	res, err := c.ListSellerResponses(t.Context(), as(connect.NewRequest(&pb.ListSellerResponsesRequest{RequestId: goodID, PublicationId: goodID, PageSize: 5, PageToken: "t"}), accountID))
	if err != nil {
		t.Fatal(err)
	}
	if in := m.quote.lists[0]; in.BuyerID != buyerID || in.PageSize != 5 || in.PageToken != "t" || in.PublicationID.String() != goodID {
		t.Fatalf("輸入 = %+v", in)
	}
	got := res.Msg.GetSellerResponses()
	if len(got) != 2 || res.Msg.GetNextPageToken() != "next" {
		t.Fatalf("回應 = %+v", res.Msg)
	}
	first, second := got[0], got[1]
	if first.GetSellerResponseVersion() != "2" || first.GetStatus() != pb.SellerResponseStatus_SELLER_RESPONSE_STATUS_ACTIVE || !first.GetOutsideBuyerRequestedRange() || !first.GetShortlisted() ||
		first.GetAcceptability() != pb.QuoteAcceptability_QUOTE_ACCEPTABILITY_ACCEPTABLE || first.GetPayloadHash() != "p" || first.GetStore().GetName() != "店"+idfixture.Store(7).String() {
		t.Fatalf("第一筆 = %+v", first)
	}
	q := first.GetQuote()
	if q.GetResponseType() != pb.SellerResponseType_SELLER_RESPONSE_TYPE_MANUAL_QUOTE || q.GetOfferedQuantity() != 3 || q.GetSpecNote() != "規格如圖" || q.GetTotalAmount().GetUnits() != 1000 || q.GetTotalAmount().GetCurrencyCode() != "TWD" || q.GetGoodsAmount().GetUnits() != 900 || q.GetHandlingDays() != 3 ||
		q.GetPromisedDeliveryDate().GetDay() != 1 || q.GetPromisedDeliveryDate().GetMonth() != 12 || q.GetValidUntilTime() == nil || q.GetTermsNote() != "月結" || q.GetDeviationDisclosure() != "無" {
		t.Fatalf("報價 = %+v", q)
	}
	if second.GetStore() != nil || second.GetStatus() != pb.SellerResponseStatus_SELLER_RESPONSE_STATUS_WITHDRAWN || second.GetAcceptability() != pb.QuoteAcceptability_QUOTE_ACCEPTABILITY_WITHDRAWN {
		t.Fatalf("沒公開過的店不設 store；第二筆 = %+v", second)
	}
}

func TestListSellerResponsesMapsARequestThatChanged(t *testing.T) {
	m := &fakeModule{}
	m.quote.page = procurement.SellerResponsePage{Responses: []procurement.SellerResponse{{ID: ids.New[ids.SellerResponseID](uuid.NewV7), Version: 1, Status: procurement.ResponseActive, StoreID: idfixture.Store(7), Quote: testQuote(), Acceptability: procurement.AcceptabilityRequestChanged}}}
	c := setup(t, m)
	res, err := c.ListSellerResponses(t.Context(), as(connect.NewRequest(&pb.ListSellerResponsesRequest{RequestId: goodID, PublicationId: goodID}), accountID))
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Msg.GetSellerResponses()[0].GetAcceptability(); got != pb.QuoteAcceptability_QUOTE_ACCEPTABILITY_REQUEST_CHANGED {
		t.Fatalf("可否接受 = %v", got)
	}
}

func TestListSellerResponsesRejectsAnUnknownStatusCode(t *testing.T) {
	m := &fakeModule{}
	m.quote.page = procurement.SellerResponsePage{Responses: []procurement.SellerResponse{{ID: ids.New[ids.SellerResponseID](uuid.NewV7), Version: 1, Status: "UNKNOWN", Quote: testQuote(), Acceptability: procurement.AcceptabilityAcceptable}}}
	c := setup(t, m)
	_, err := c.ListSellerResponses(t.Context(), as(connect.NewRequest(&pb.ListSellerResponsesRequest{RequestId: goodID, PublicationId: goodID}), accountID))
	if connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("不認得的狀態代碼是不變量被破壞：%v", err)
	}
}

func TestShortlistMethodsEchoTheVersionAndReportPresence(t *testing.T) {
	m := &fakeModule{}
	m.quote.entry = procurement.ShortlistEntry{SellerResponseID: ids.MustParse[ids.SellerResponseID](goodID), Present: true}
	c := setup(t, m)
	put, err := c.PutShortlistEntry(t.Context(), as(connect.NewRequest(&pb.PutShortlistEntryRequest{RequestId: goodID, SellerResponseId: goodID, SellerResponseVersion: "3"}), accountID))
	if err != nil || put.Msg.GetSellerResponseVersion() != "3" || !put.Msg.GetPresent() || put.Msg.GetSellerResponseId() != goodID {
		t.Fatalf("put = %+v %v", put, err)
	}
	del, err := c.DeleteShortlistEntry(t.Context(), as(connect.NewRequest(&pb.DeleteShortlistEntryRequest{RequestId: goodID, SellerResponseId: goodID, SellerResponseVersion: "3"}), accountID))
	if err != nil || del.Msg.GetSellerResponseVersion() != "3" || del.Msg.GetPresent() {
		t.Fatalf("delete = %+v %v", del, err)
	}
}

func TestAcceptSellerQuoteMapsTheAcceptanceAndTheErrors(t *testing.T) {
	m := &fakeModule{}
	deadline := rfqTime.Add(24 * time.Hour)
	m.quote.accepted = procurement.QuoteAcceptance{
		ID: ids.From[ids.QuoteAcceptanceID](rfqID), SellerResponseID: ids.From[ids.SellerResponseID](rfqID), Version: 2, Currency: "TWD", AcceptedDealPrice: 1050, AcceptedAt: rfqTime, OrderNo: "HK1", PaymentDeadline: &deadline, Replayed: true,
	}
	c := setup(t, m)
	req := acceptRequest()
	res, err := c.AcceptSellerQuote(t.Context(), as(connect.NewRequest(req), accountID))
	if err != nil {
		t.Fatal(err)
	}
	in := m.quote.accepts[0]
	if in.BuyerID != buyerID || in.ExpectedVersion != 2 || in.ExpectedSellerFacingHash != "h" || in.ClientRequestID.String() != goodID || in.ResponseID.String() != goodID {
		t.Fatalf("輸入 = %+v", in)
	}
	if got := in.Recipient; got.ReceiverName != "收件人甲" || got.ReceiverPhone != "0912345678" || got.Destination.RegionCode != "TW" ||
		got.Destination.AdministrativeArea != "63000" || got.Destination.Locality != "63000020" || !slices.Equal(got.Destination.Lines, []string{"秘密路一段99號"}) {
		t.Fatalf("收件資料 = %+v", got)
	}
	r := res.Msg
	if r.GetBuyerAcceptanceId() != rfqID.String() || r.GetSellerResponseVersion() != "2" || r.GetAcceptedDealPrice().GetUnits() != 1050 || r.GetAcceptedDealPrice().GetCurrencyCode() != "TWD" || !r.GetReplayed() || r.GetOrderNo() != "HK1" ||
		r.GetPaymentDeadline() == nil || r.GetAcceptTime() == nil {
		t.Fatalf("回應 = %+v", r)
	}

	m.quote.accepted = procurement.QuoteAcceptance{ID: ids.From[ids.QuoteAcceptanceID](rfqID), SellerResponseID: ids.From[ids.SellerResponseID](rfqID), Version: 2, Currency: "TWD", OrderNo: "HK2", AcceptedAt: rfqTime}
	res, err = c.AcceptSellerQuote(t.Context(), as(connect.NewRequest(req), accountID))
	if err != nil || res.Msg.GetOrderNo() != "HK2" || res.Msg.GetPaymentDeadline() != nil || res.Msg.GetReplayed() {
		t.Fatalf("應付 0 元沒有 payment_deadline：%+v %v", res, err)
	}

	for name, c2 := range map[string]struct {
		err  error
		code connect.Code
	}{
		"改版":    {apperr.DeveloperOnly(apperr.KindVersionConflict, "x").WithMetadata("conflictTarget", "seller_response"), connect.CodeAborted},
		"過期":    {apperr.DeveloperOnly(apperr.KindFailedPrecondition, "x").WithReason(apperr.ReasonRfqResponseExpired), connect.CodeFailedPrecondition},
		"賣家已婉拒": {apperr.DeveloperOnly(apperr.KindFailedPrecondition, "x").WithReason(apperr.ReasonRfqDeclinedBySeller), connect.CodeFailedPrecondition},
		"進行中":   {apperr.DeveloperOnly(apperr.KindFailedPrecondition, "x").WithReason(apperr.ReasonRfqCheckoutAlreadyActive).WithMetadata("orderNo", "HK1"), connect.CodeFailedPrecondition},
		"不屬於本人": {apperr.DeveloperOnly(apperr.KindNotFound, "x"), connect.CodeNotFound},
		"買家受限":  {apperr.DeveloperOnly(apperr.KindPermissionDenied, "x").WithReason(apperr.ReasonBuyerRestricted), connect.CodePermissionDenied},
	} {
		m.quote.err = c2.err
		_, err := c.AcceptSellerQuote(t.Context(), as(connect.NewRequest(req), accountID))
		if connect.CodeOf(err) != c2.code {
			t.Errorf("%s：%v，要 %v", name, err, c2.code)
		}
	}
}

func TestPreviewQuoteCheckoutMapsTheQuoteAndThePublishableKey(t *testing.T) {
	m := &fakeModule{}
	c := setup(t, m)
	m.quote.checkout = procurement.QuoteCheckout{
		StoreID: idfixture.Store(7), Item: "帆布袋", Spec: "米白", Quantity: 50, Unit: "PIECE", Currency: "TWD", GoodsAmount: 9000, ShippingAmount: 100, TotalAmount: 9100,
		HandlingDays: 3, ValidUntil: time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC), Acceptability: procurement.AcceptabilityExpired,
		DeliveryArea: procurement.DeliveryArea{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000020"}, SellerFacingHash: "h", Version: 2,
	}
	req := &pb.PreviewQuoteCheckoutRequest{RequestId: goodID, SellerResponseId: goodID, ExpectedSellerResponseVersion: "2"}
	res, err := c.PreviewQuoteCheckout(t.Context(), as(connect.NewRequest(req), accountID))
	if err != nil {
		t.Fatal(err)
	}
	in, r := m.quote.previews[0], res.Msg
	if in.BuyerID != buyerID || in.RequestID.String() != goodID || in.ResponseID.String() != goodID || in.ExpectedVersion != 2 {
		t.Fatalf("模組收到 %+v", in)
	}
	if r.GetStore().GetName() != "店"+idfixture.Store(7).String() || r.GetItem() != "帆布袋" || r.GetSpec() != "米白" || r.GetQuantity() != 50 || r.GetUnit() != commonpb.Unit_UNIT_PIECE ||
		r.GetGoodsAmount().GetUnits() != 9000 || r.GetTotalAmount().GetUnits() != 9100 || r.GetAcceptability() != pb.QuoteAcceptability_QUOTE_ACCEPTABILITY_EXPIRED ||
		r.GetPaymentPublishableKey() != "pk_test_quote" || r.GetSellerFacingPayloadHash() != "h" || r.GetSellerResponseVersion() != "2" || r.GetDeliveryArea().GetLocality() != "63000020" {
		t.Fatalf("回應 = %v", r)
	}
	_, err = c.PreviewQuoteCheckout(t.Context(), as(connect.NewRequest(&pb.PreviewQuoteCheckoutRequest{RequestId: goodID, SellerResponseId: goodID}), accountID))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("沒有版本 = %v", err)
	}
	if got := violationFields(t, err); len(got) != 1 || got[0] != "expected_seller_response_version" {
		t.Fatalf("欄位 = %v", got)
	}
}

func TestARestrictedBuyerSeesTheReasonFromExecuteAndAccept(t *testing.T) {
	restricted := apperr.DeveloperOnly(apperr.KindPermissionDenied, "restricted").WithReason(apperr.ReasonBuyerRestricted)
	m := &fakeModule{rfq: rfqFake{err: restricted}}
	m.quote.err = restricted
	c := setup(t, m)
	_, executeErr := c.ExecuteRfqPublication(t.Context(), as(connect.NewRequest(&pb.ExecuteRfqPublicationRequest{
		RequestId: goodID, ClientRequestId: goodID, ApprovalId: goodID, ApprovalVersion: "1", ExpectedRevisionId: goodID, PayloadHash: "s",
	}), accountID))
	_, acceptErr := c.AcceptSellerQuote(t.Context(), as(connect.NewRequest(acceptRequest()), accountID))
	for name, err := range map[string]error{"發布": executeErr, "接受": acceptErr} {
		var ce *connect.Error
		if !errors.As(err, &ce) || ce.Code() != connect.CodePermissionDenied {
			t.Fatalf("%s：%v", name, err)
		}
		reason := ""
		for _, detail := range ce.Details() {
			value, e := detail.Value()
			if e != nil {
				t.Fatal(e)
			}
			if info, ok := value.(*errdetails.ErrorInfo); ok {
				reason = info.GetReason()
			}
		}
		if reason != "BUYER_RESTRICTED" {
			t.Fatalf("%s 的原因 = %q", name, reason)
		}
	}
}
