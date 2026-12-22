package sellerprocurement

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	moneypb "google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/types/known/timestamppb"
	"uuid"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

const (
	callerAccount = 1
	callerStore   = 11
)

const goodID = "11111111-1111-4111-8111-111111111111"

var at = time.Date(2026, 11, 24, 3, 4, 5, 0, time.UTC)

type fakeModule struct {
	submitIn  procurement.SubmitSellerResponseInput
	draftIn   procurement.SellerQuoteInput
	draftExp  string
	withdraw  [3]string
	declined  string
	calls     []string
	storeSeen int64
	result    procurement.SellerResponseVersion
	detail    *procurement.SellerPublicationDetail
}

func (f *fakeModule) ListSellerPublications(_ context.Context, storeID int64, _ int32, _ string) (procurement.SellerPublicationPage, error) {
	f.calls, f.storeSeen = append(f.calls, "List"), storeID
	return procurement.SellerPublicationPage{}, nil
}

func (f *fakeModule) GetSellerPublication(_ context.Context, storeID int64, _ uuid.UUID) (procurement.SellerPublicationDetail, error) {
	f.calls, f.storeSeen = append(f.calls, "Get"), storeID
	if f.detail != nil {
		return *f.detail, nil
	}
	return procurement.SellerPublicationDetail{}, apperr.NotFound("x")
}

func (f *fakeModule) UpsertSellerResponseDraft(_ context.Context, storeID int64, _ uuid.UUID, expected string, draft procurement.SellerQuoteInput) (procurement.SellerDraft, error) {
	f.calls, f.storeSeen, f.draftIn, f.draftExp = append(f.calls, "Draft"), storeID, draft, expected
	return procurement.SellerDraft{Version: 3, UpdatedAt: at, Quote: draft}, nil
}

func (f *fakeModule) SubmitSellerResponse(_ context.Context, in procurement.SubmitSellerResponseInput) (procurement.SellerResponseVersion, error) {
	f.calls, f.storeSeen, f.submitIn = append(f.calls, "Submit"), in.StoreID, in
	return f.result, nil
}

func (f *fakeModule) WithdrawSellerResponse(_ context.Context, storeID int64, _, _ uuid.UUID, expected, reason string) (procurement.SellerResponseClosure, error) {
	f.calls, f.storeSeen, f.withdraw = append(f.calls, "Withdraw"), storeID, [3]string{expected, reason}
	return procurement.SellerResponseClosure{WithdrawnVersion: 2, LatestVersion: 2}, nil
}

func (f *fakeModule) DeclineRfqPublication(_ context.Context, storeID int64, _ uuid.UUID, reason string) (procurement.SellerResponseClosure, error) {
	f.calls, f.storeSeen, f.declined = append(f.calls, "Decline"), storeID, reason
	closed := at
	return procurement.SellerResponseClosure{LatestVersion: 0, WriteClosedAt: &closed, WriteClosedReason: "DECLINED"}, nil
}

type fakeStores struct{ own bool }

func (f fakeStores) CurrentStore(_ context.Context, accountID int64) (seller.Store, error) {
	if accountID != callerAccount || !f.own {
		return seller.Store{}, apperr.NotFound("no store")
	}
	return seller.Store{StoreID: callerStore}, nil
}

func signedIn() context.Context {
	return rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, ID: callerAccount})
}

func newTestApp(t *testing.T, own bool) (*App, *fakeModule) {
	t.Helper()
	m := &fakeModule{}
	app, err := NewApp(m, fakeStores{own: own}, rpc.Images{}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return app, m
}

func TestDeclarationsMustMatchTheServiceExactly(t *testing.T) {
	if err := checkDeclarations(declarations, serviceDescriptor()); err != nil {
		t.Fatal(err)
	}
	if got, want := len(declarations), serviceDescriptor().Methods().Len(); got != want || want != 6 {
		t.Fatalf("宣告 %d 支、service %d 支，要都是 6", got, want)
	}
	for proc := range declarations {
		short := map[string]seller.Capability{}
		for k, v := range declarations {
			if k != proc {
				short[k] = v
			}
		}
		if _, err := newApp(short, &fakeModule{}, fakeStores{}, slog.New(slog.DiscardHandler)); err == nil {
			t.Errorf("少了 %s 的宣告仍能啟動", proc)
		}
	}
	extra := map[string]seller.Capability{"/hawkr.procurement.v1alpha1.SellerProcurementAppService/Nope": procurement.RequiredSellerCapability}
	for k, v := range declarations {
		extra[k] = v
	}
	if _, err := newApp(extra, &fakeModule{}, fakeStores{}, slog.New(slog.DiscardHandler)); err == nil {
		t.Error("多出的宣告仍能啟動")
	}
	bad := map[string]seller.Capability{}
	for k := range declarations {
		bad[k] = seller.Capability("CAP_NOPE")
	}
	if _, err := newApp(bad, &fakeModule{}, fakeStores{}, slog.New(slog.DiscardHandler)); err == nil {
		t.Error("不存在的能力仍能啟動")
	}
}

func TestEveryQuoteFieldHasAProtoPathForDraftAndSubmit(t *testing.T) {
	typ := reflect.TypeFor[procurement.SellerQuoteInput]()
	for i := range typ.NumField() {
		name := typ.Field(i).Name
		if draftPaths[name] == "" || submitPaths[name] == "" {
			t.Errorf("欄位 %s 沒有對應的請求路徑（draft %q、quote %q）", name, draftPaths[name], submitPaths[name])
		}
	}
	if draftPaths["SpecNote"] != "draft.spec_note" || submitPaths["OfferedQuantity"] != "quote.offered_quantity" || submitPaths["ValidUntil"] != "quote.valid_until_time" {
		t.Errorf("路徑 = %v / %v", draftPaths, submitPaths)
	}
}

func wireQuote() *pb.SellerQuote {
	days := int32(5)
	return &pb.SellerQuote{
		ResponseType: pb.SellerResponseType_SELLER_RESPONSE_TYPE_ACCEPT_NON_PRICE_TERMS_WITH_QUOTE, SpecNote: "規格",
		OfferedQuantity: 12,
		GoodsAmount:     twd(1000), ShippingAmount: twd(50), TaxAmount: twd(20), TaxInclusionBasis: pb.TaxInclusionBasis_TAX_INCLUSION_BASIS_TAX_EXCLUDED, TotalAmount: twd(1070),
		HandlingDays: &days, PromisedDeliveryTime: timestamppb.New(at.Add(time.Hour)), ValidUntilTime: timestamppb.New(at.Add(48 * time.Hour)), TermsNote: "月結", DeviationDisclosure: "無",
	}
}

func TestSubmitPassesTheDerivedStoreAndTheWholeQuote(t *testing.T) {
	app, m := newTestApp(t, true)
	cid := uuid.MustParse(goodID)
	req := &pb.SubmitSellerResponseRequest{
		PublicationId: uuid.NewV7().String(), ClientRequestId: "", ExpectedPublicationVersion: "1", ExpectedSellerFacingPayloadHash: "h", ExpectedSellerResponseVersion: "2", Quote: wireQuote(),
	}
	if _, err := app.SubmitSellerResponse(signedIn(), connect.NewRequest(req)); err == nil || len(m.calls) != 0 {
		t.Fatalf("沒有冪等鍵要在到模組之前被擋：%v、呼叫 %v", err, m.calls)
	}
	req.ClientRequestId = "not-a-uuid"
	if _, err := app.SubmitSellerResponse(signedIn(), connect.NewRequest(req)); err == nil || len(m.calls) != 0 {
		t.Fatalf("格式不對的冪等鍵要被擋：%v", err)
	}
	req.ClientRequestId = cid.String()
	m.result = procurement.SellerResponseVersion{ResponseID: uuid.NewV7(), Version: 3, Status: procurement.ResponseActive, Replayed: true, Quote: procurement.SellerQuote{
		ResponseType: "MANUAL_QUOTE", TaxInclusionBasis: "TAX_INCLUDED", Currency: "TWD", ValidUntil: at,
	}}
	resp, err := app.SubmitSellerResponse(signedIn(), connect.NewRequest(req))
	if err != nil {
		t.Fatal(err)
	}
	in := m.submitIn
	if m.storeSeen != callerStore || in.StoreID != callerStore || in.ClientRequestID != cid || in.ExpectedPublicationVersion != "1" || in.ExpectedSellerFacingHash != "h" || in.ExpectedResponseVersion != "2" {
		t.Fatalf("傳給模組的輸入 = %+v", in)
	}
	q := in.Quote
	if q.ResponseType != "ACCEPT_NON_PRICE_TERMS_WITH_QUOTE" || q.TaxInclusionBasis != "TAX_EXCLUDED" || q.OfferedQuantity != 12 ||
		q.HandlingDays == nil || *q.HandlingDays != 5 || q.PromisedDelivery == nil || !q.PromisedDelivery.Equal(at.Add(time.Hour)) || q.ValidUntil == nil || !q.ValidUntil.Equal(at.Add(48*time.Hour)) ||
		q.Currency != "TWD" || q.GoodsAmount != 1000 || q.TotalAmount != 1070 || q.TermsNote != "月結" || q.DeviationDisclosure != "無" || q.SpecNote != "規格" {
		t.Fatalf("報價內容 = %+v", q)
	}
	got := resp.Msg.GetSellerResponse()
	if got.GetSellerResponseVersion() != "3" || !got.GetReplayed() || got.GetSupersededByVersion() != "" || got.GetStatus() != pb.SellerResponseStatus_SELLER_RESPONSE_STATUS_ACTIVE {
		t.Fatalf("回應 = %v", got)
	}
}

func TestSubmitRequiresAQuote(t *testing.T) {
	app, m := newTestApp(t, true)
	_, err := app.SubmitSellerResponse(signedIn(), connect.NewRequest(&pb.SubmitSellerResponseRequest{PublicationId: uuid.NewV7().String(), ClientRequestId: goodID}))
	if err == nil || len(m.calls) != 0 {
		t.Fatalf("沒有 quote 要被擋：%v", err)
	}
}

func TestUnspecifiedEnumsAndMissingTimesStayEmptyInADraft(t *testing.T) {
	app, m := newTestApp(t, true)
	resp, err := app.UpsertSellerResponseDraft(signedIn(), connect.NewRequest(&pb.UpsertSellerResponseDraftRequest{
		PublicationId: uuid.NewV7().String(), ExpectedDraftVersion: "2", Draft: &pb.SellerQuote{SpecNote: "只填一點"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if m.draftExp != "2" || m.draftIn.ResponseType != "" || m.draftIn.TaxInclusionBasis != "" || m.draftIn.ValidUntil != nil || m.draftIn.PromisedDelivery != nil || m.draftIn.HandlingDays != nil {
		t.Fatalf("傳給模組的草稿 = %+v、expected %q", m.draftIn, m.draftExp)
	}
	d := resp.Msg.GetDraft()
	if d.GetDraftVersion() != "3" || d.GetDraft().GetSpecNote() != "只填一點" || d.GetDraft().GetValidUntilTime() != nil || d.GetDraft().HandlingDays != nil || d.GetDraft().GetOfferedQuantity() != 0 {
		t.Fatalf("回應 = %v", d)
	}
	if _, err := app.UpsertSellerResponseDraft(signedIn(), connect.NewRequest(&pb.UpsertSellerResponseDraftRequest{PublicationId: uuid.NewV7().String()})); err == nil {
		t.Fatal("沒有 draft 要被擋")
	}
}

func TestDraftKeepsHandlingDaysAndRoundTrips(t *testing.T) {
	in, err := quoteInputFromProto(wireQuote(), "draft")
	if err != nil {
		t.Fatal(err)
	}
	back, err := quoteInputToProto(in)
	if err != nil {
		t.Fatal(err)
	}
	if back.HandlingDays == nil || *back.HandlingDays != 5 || back.GetResponseType() != wireQuote().GetResponseType() || back.GetValidUntilTime().AsTime() != wireQuote().GetValidUntilTime().AsTime() {
		t.Fatalf("往返 = %v", back)
	}
	if in.Currency != "TWD" || in.GoodsAmount != 1000 || in.TotalAmount != 1070 {
		t.Fatalf("金額與幣別進模組 = %+v", in)
	}
	for name, got := range map[string]*moneypb.Money{"goods": back.GetGoodsAmount(), "shipping": back.GetShippingAmount(), "tax": back.GetTaxAmount(), "total": back.GetTotalAmount()} {
		if got.GetCurrencyCode() != "TWD" {
			t.Errorf("%s 往返後幣別 = %q", name, got.GetCurrencyCode())
		}
	}
	if back.GetTotalAmount().GetUnits() != 1070 || back.GetGoodsAmount().GetUnits() != 1000 {
		t.Fatalf("往返後金額 = %v", back)
	}
}

func TestQuoteAmountsCarryOneCurrencyOrNone(t *testing.T) {
	none, err := quoteInputFromProto(&pb.SellerQuote{SpecNote: "只有文字"}, "draft")
	if err != nil || none.Currency != "" || none.GoodsAmount != 0 || none.TotalAmount != 0 {
		t.Fatalf("沒有金額就沒有幣別：%+v、%v", none, err)
	}
	if back, err := quoteInputToProto(none); err != nil || back.GetGoodsAmount() != nil || back.GetTotalAmount() != nil {
		t.Fatalf("沒有幣別時不回 Money：%v、%v", back, err)
	}
	for _, bad := range []procurement.SellerQuoteInput{{GoodsAmount: 1}, {ShippingAmount: 1}, {TaxAmount: 1}, {TotalAmount: 1}} {
		if back, err := quoteInputToProto(bad); err == nil {
			t.Fatalf("有金額沒幣別是資料錯誤，不能靜默丟掉金額：%+v、%+v", bad, back)
		}
	}
	partial, err := quoteInputFromProto(&pb.SellerQuote{GoodsAmount: twd(300)}, "draft")
	if err != nil || partial.Currency != "TWD" || partial.GoodsAmount != 300 || partial.ShippingAmount != 0 {
		t.Fatalf("只填貨款：%+v、%v", partial, err)
	}
	q := wireQuote()
	q.TaxAmount = &moneypb.Money{CurrencyCode: "USD", Units: 20}
	_, err = quoteInputFromProto(q, "quote")
	var ae *apperr.Error
	if !errors.As(err, &ae) || !strings.Contains(err.Error(), "quote.tax_amount") {
		t.Fatalf("表外幣別要指向 quote.tax_amount：%v", err)
	}
	q = wireQuote()
	q.GoodsAmount = &moneypb.Money{CurrencyCode: "TWD", Units: 1, Nanos: 500_000_000}
	if _, err := quoteInputFromProto(q, "quote"); err == nil {
		t.Fatal("超出幣別小數位的金額要被擋")
	}
}

func TestInvalidTimestampIsAFieldError(t *testing.T) {
	q := wireQuote()
	q.ValidUntilTime = &timestamppb.Timestamp{Seconds: 1 << 60}
	if _, err := quoteInputFromProto(q, "quote"); err == nil {
		t.Fatal("超出範圍的時間戳要被擋")
	}
}

func TestWithdrawDeclineAndReadsUseTheDerivedStore(t *testing.T) {
	app, m := newTestApp(t, true)
	pub, resp := uuid.NewV7().String(), uuid.NewV7().String()
	w, err := app.WithdrawSellerResponse(signedIn(), connect.NewRequest(&pb.WithdrawSellerResponseRequest{
		PublicationId: pub, SellerResponseId: resp, ExpectedSellerResponseVersion: "2", ReasonCode: "PRICE",
	}))
	if err != nil || m.withdraw[0] != "2" || m.withdraw[1] != "PRICE" || w.Msg.GetClosure().GetWithdrawnVersion() != "2" || w.Msg.GetClosure().GetWriteClosedTime() != nil {
		t.Fatalf("撤回：%v、%v、%v", err, m.withdraw, w.Msg)
	}
	d, err := app.DeclineRfqPublication(signedIn(), connect.NewRequest(&pb.DeclineRfqPublicationRequest{PublicationId: pub, ReasonCode: "BUSY"}))
	if err != nil || m.declined != "BUSY" || d.Msg.GetClosure().GetLatestVersion() != "" || d.Msg.GetClosure().GetWithdrawnVersion() != "" ||
		d.Msg.GetClosure().GetWriteClosedReason() != pb.WriteClosedReason_WRITE_CLOSED_REASON_DECLINED || d.Msg.GetClosure().GetWriteClosedTime() == nil {
		t.Fatalf("婉拒：%v、%v", err, d)
	}
	if _, err := app.WithdrawSellerResponse(signedIn(), connect.NewRequest(&pb.WithdrawSellerResponseRequest{PublicationId: "x", SellerResponseId: resp})); err == nil {
		t.Error("壞的 publication_id 要被擋")
	}
	if _, err := app.ListSellerPublications(signedIn(), connect.NewRequest(&pb.ListSellerPublicationsRequest{PageSize: 5})); err != nil || m.storeSeen != callerStore {
		t.Fatalf("列表：%v、店 %d", err, m.storeSeen)
	}
}

func TestNoStoreOrAdminNeverReachesTheModule(t *testing.T) {
	app, m := newTestApp(t, false)
	pub := uuid.NewV7().String()
	if _, err := app.GetSellerPublication(signedIn(), connect.NewRequest(&pb.GetSellerPublicationRequest{PublicationId: pub})); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("沒有店要回 NOT_FOUND：%v", err)
	}
	if _, err := app.DeclineRfqPublication(signedIn(), connect.NewRequest(&pb.DeclineRfqPublicationRequest{PublicationId: pub})); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("沒有店要回 NOT_FOUND：%v", err)
	}
	admin := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAdmin, ID: 9})
	if _, err := app.ListSellerPublications(admin, connect.NewRequest(&pb.ListSellerPublicationsRequest{})); err == nil {
		t.Fatal("管理員不能呼叫")
	}
	if len(m.calls) != 0 {
		t.Fatalf("不該到模組：%v", m.calls)
	}
}

func TestReadModelsCarryTheWriteClosedReason(t *testing.T) {
	cases := map[string]pb.WriteClosedReason{
		"":                  pb.WriteClosedReason_WRITE_CLOSED_REASON_UNSPECIFIED,
		"DECLINED":          pb.WriteClosedReason_WRITE_CLOSED_REASON_DECLINED,
		"REQUESTER_DELETED": pb.WriteClosedReason_WRITE_CLOSED_REASON_REQUESTER_DELETED,
		"ACTIVE_ACCEPTANCE": pb.WriteClosedReason_WRITE_CLOSED_REASON_ACTIVE_ACCEPTANCE,
		"DEADLINE_PASSED":   pb.WriteClosedReason_WRITE_CLOSED_REASON_DEADLINE_PASSED,
		"REQUEST_CHANGED":   pb.WriteClosedReason_WRITE_CLOSED_REASON_REQUEST_CHANGED,
		"REQUEST_CLOSED":    pb.WriteClosedReason_WRITE_CLOSED_REASON_REQUEST_CLOSED,
	}
	for code, want := range cases {
		item, err := itemToProto(procurement.SellerPublicationItem{WriteClosedReason: code, Payload: procurement.SellerFacing{Currency: "TWD"}})
		if err != nil || item.GetWriteClosedReason() != want {
			t.Errorf("清單 %q：%v、%v", code, err, item.GetWriteClosedReason())
		}
		detail, err := detailToProto(procurement.SellerPublicationDetail{WriteClosedReason: code, Payload: procurement.SellerFacing{Currency: "TWD"}})
		if err != nil || detail.GetWriteClosedReason() != want {
			t.Errorf("詳情 %q：%v、%v", code, err, detail.GetWriteClosedReason())
		}
	}
	if _, err := itemToProto(procurement.SellerPublicationItem{WriteClosedReason: "BOGUS"}); err == nil {
		t.Error("沒有對應列舉的原因要回錯誤，不靜默變成 UNSPECIFIED")
	}
}

func TestGetSellerPublicationReturnsReferenceImageURLsAndKeepsRemovedOnes(t *testing.T) {
	images, err := rpc.NewImages("https://media.example.com")
	if err != nil {
		t.Fatal(err)
	}
	m := &fakeModule{detail: &procurement.SellerPublicationDetail{Payload: procurement.SellerFacing{
		Currency: "TWD", ReferenceImages: []procurement.ReferenceImage{{ID: uuid.NewV7(), ObjectKey: "public/a.jpg"}, {ID: uuid.NewV7()}},
	}}}
	app, err := NewApp(m, fakeStores{own: true}, images, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	res, err := app.GetSellerPublication(signedIn(), connect.NewRequest(&pb.GetSellerPublicationRequest{PublicationId: uuid.NewV7().String()}))
	if err != nil {
		t.Fatal(err)
	}
	got := res.Msg.GetSellerFacingPayload().GetReferenceImages()
	if len(got) != 2 || got[0].GetImage().GetUriTemplate() != "https://media.example.com/i/{preset}/public/a.jpg" || got[1].GetImage() != nil {
		t.Fatalf("參考圖 = %v", got)
	}
}
