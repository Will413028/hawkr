package sellerprocurement

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"

	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/type/date"
	moneypb "google.golang.org/genproto/googleapis/type/money"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1/procurementv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

var callerAccount = idfixture.Account(1)

var (
	callerStore = idfixture.Store(11)
)

const goodID = "11111111-1111-4111-8111-111111111111"

var at = time.Date(2026, 11, 24, 3, 4, 5, 0, time.UTC)

type fakeModule struct {
	submitIn  procurement.SubmitSellerResponseInput
	withdraw  [3]string
	declined  string
	calls     []string
	storeSeen ids.StoreID
	result    procurement.SellerResponseVersion
	detail    *procurement.SellerPublicationDetail
}

func (f *fakeModule) ListSellerPublications(_ context.Context, storeID ids.StoreID, _ int32, _ string) (procurement.SellerPublicationPage, error) {
	f.calls, f.storeSeen = append(f.calls, "List"), storeID
	return procurement.SellerPublicationPage{}, nil
}

func (f *fakeModule) GetSellerPublication(_ context.Context, storeID ids.StoreID, _ ids.RfqPublicationID) (procurement.SellerPublicationDetail, error) {
	f.calls, f.storeSeen = append(f.calls, "Get"), storeID
	if f.detail != nil {
		return *f.detail, nil
	}
	return procurement.SellerPublicationDetail{}, apperr.DeveloperOnly(apperr.KindNotFound, "x")
}

func (f *fakeModule) SubmitSellerResponse(_ context.Context, in procurement.SubmitSellerResponseInput) (procurement.SellerResponseVersion, error) {
	f.calls, f.storeSeen, f.submitIn = append(f.calls, "Submit"), in.StoreID, in
	return f.result, nil
}

func (f *fakeModule) WithdrawSellerResponse(_ context.Context, storeID ids.StoreID, _ ids.RfqPublicationID, _ ids.SellerResponseID, expected, reason string) (procurement.SellerResponseClosure, error) {
	f.calls, f.storeSeen, f.withdraw = append(f.calls, "Withdraw"), storeID, [3]string{expected, reason}
	return procurement.SellerResponseClosure{WithdrawnVersion: 2, LatestVersion: 2}, nil
}

func (f *fakeModule) DeclineRfqPublication(_ context.Context, storeID ids.StoreID, _ ids.RfqPublicationID, reason string) (procurement.SellerResponseClosure, error) {
	f.calls, f.storeSeen, f.declined = append(f.calls, "Decline"), storeID, reason
	closed := at
	return procurement.SellerResponseClosure{LatestVersion: 0, WriteClosedAt: &closed, WriteClosedReason: "DECLINED"}, nil
}

type fakeStores struct{ own bool }

func (f fakeStores) CurrentStore(_ context.Context, accountID ids.AccountID) (seller.Store, error) {
	if accountID != callerAccount || !f.own {
		return seller.Store{}, apperr.DeveloperOnly(apperr.KindNotFound, "no store")
	}
	return seller.Store{StoreID: callerStore}, nil
}

func (f fakeStores) ActingStore(context.Context, ids.AccountID, seller.Capability) (seller.Store, error) {
	return seller.Store{}, errors.New("這組方法只要求呼叫者有店家，不能要求能力")
}

func callerFor(stores fakeStores) rpc.Caller { return rpc.NewCaller(nil, stores) }

var testAccess = map[string]rpc.Access{
	procurementv1connect.SellerProcurementAppServiceListSellerPublicationsProcedure: {Identities: rpc.CallerStore},
	procurementv1connect.SellerProcurementAppServiceGetSellerPublicationProcedure:   {Identities: rpc.CallerStore},
	procurementv1connect.SellerProcurementAppServiceSubmitSellerResponseProcedure:   {Identities: rpc.CallerStore},
	procurementv1connect.SellerProcurementAppServiceWithdrawSellerResponseProcedure: {Identities: rpc.CallerStore},
	procurementv1connect.SellerProcurementAppServiceDeclineRfqPublicationProcedure:  {Identities: rpc.CallerStore},
}

func init() {
	for procedure, declared := range SellerDeclarations() {
		if access, ok := testAccess[procedure]; ok {
			access.Seller = declared
			testAccess[procedure] = access
		}
	}
}

func declared(ctx context.Context, method string) context.Context {
	procedure := "/hawkr.procurement.v1.SellerProcurementAppService/" + method
	return rpc.WithAccess(ctx, procedure, testAccess[procedure])
}

func signedIn() context.Context {
	return rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: callerAccount})
}

func newTestApp(t *testing.T, own bool) (*App, *fakeModule) {
	t.Helper()
	m := &fakeModule{}
	app, err := NewApp(m, callerFor(fakeStores{own: own}), rpc.Images{}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return app, m
}

func TestDeclarationsMustMatchTheServiceExactly(t *testing.T) {
	if err := rpc.CheckSellerDeclarations("httpapi/sellerprocurement", declarations, serviceDescriptor()); err != nil {
		t.Fatal(err)
	}
	if got, want := len(declarations), serviceDescriptor().Methods().Len(); got != want || want != 5 {
		t.Fatalf("宣告 %d 支、service %d 支，要都是 5", got, want)
	}
	for proc := range declarations {
		short := map[string]rpc.SellerAccess{}
		for k, v := range declarations {
			if k != proc {
				short[k] = v
			}
		}
		if _, err := newApp(short, &fakeModule{}, callerFor(fakeStores{}), slog.New(slog.DiscardHandler)); err == nil {
			t.Errorf("少了 %s 的宣告仍能啟動", proc)
		}
	}
	extra := map[string]rpc.SellerAccess{"/hawkr.procurement.v1.SellerProcurementAppService/Nope": rpc.InModule(procurement.RequiredSellerCapability)}
	for k, v := range declarations {
		extra[k] = v
	}
	if _, err := newApp(extra, &fakeModule{}, callerFor(fakeStores{}), slog.New(slog.DiscardHandler)); err == nil {
		t.Error("多出的宣告仍能啟動")
	}
	bad := map[string]rpc.SellerAccess{}
	for k := range declarations {
		bad[k] = rpc.InModule("CAP_NOPE")
	}
	if _, err := newApp(bad, &fakeModule{}, callerFor(fakeStores{}), slog.New(slog.DiscardHandler)); err == nil {
		t.Error("不存在的能力仍能啟動")
	}
}

func TestEveryQuoteFieldHasAProtoPathForSubmit(t *testing.T) {
	typ := reflect.TypeFor[procurement.SellerQuoteInput]()
	for i := range typ.NumField() {
		name := typ.Field(i).Name
		if submitPaths[name] == "" {
			t.Errorf("欄位 %s 沒有對應的請求路徑", name)
		}
	}
	if submitPaths["OfferedQuantity"] != "quote.offered_quantity" || submitPaths["ValidDays"] != "quote.valid_days" || submitPaths["PromisedDeliveryDate"] != "quote.promised_delivery_date" {
		t.Errorf("路徑 = %v", submitPaths)
	}
}

func wireQuote() *pb.SellerQuote {
	days := int32(5)
	return &pb.SellerQuote{
		ResponseType: pb.SellerResponseType_SELLER_RESPONSE_TYPE_ACCEPT_NON_PRICE_TERMS_WITH_QUOTE, SpecNote: "規格",
		OfferedQuantity: 12,
		GoodsAmount:     twd(1000), ShippingAmount: twd(50), TotalAmount: twd(1050),
		HandlingDays: &days, PromisedDeliveryDate: &date.Date{Year: 2026, Month: 12, Day: 3}, ValidDays: 30, TermsNote: "月結", DeviationDisclosure: "無",
	}
}

func TestSubmitPassesTheDerivedStoreAndTheWholeQuote(t *testing.T) {
	app, m := newTestApp(t, true)
	cid := uuid.MustParse(goodID)
	req := &pb.SubmitSellerResponseRequest{
		PublicationId: uuid.NewV7().String(), ClientRequestId: "", ExpectedPublicationVersion: "1", ExpectedSellerFacingPayloadHash: "h", ExpectedSellerResponseVersion: "2", Quote: wireQuote(),
	}
	if _, err := app.SubmitSellerResponse(declared(signedIn(), "SubmitSellerResponse"), connect.NewRequest(req)); err == nil || len(m.calls) != 0 {
		t.Fatalf("沒有冪等鍵要在到模組之前被擋：%v、呼叫 %v", err, m.calls)
	}
	req.ClientRequestId = "not-a-uuid"
	if _, err := app.SubmitSellerResponse(declared(signedIn(), "SubmitSellerResponse"), connect.NewRequest(req)); err == nil || len(m.calls) != 0 {
		t.Fatalf("格式不對的冪等鍵要被擋：%v", err)
	}
	req.ClientRequestId = cid.String()
	m.result = procurement.SellerResponseVersion{ResponseID: ids.New[ids.SellerResponseID](uuid.NewV7), Version: 3, Status: procurement.ResponseActive, Replayed: true, Quote: procurement.SellerQuote{
		ResponseType: "MANUAL_QUOTE", Currency: "TWD", ValidUntil: at,
	}}
	resp, err := app.SubmitSellerResponse(declared(signedIn(), "SubmitSellerResponse"), connect.NewRequest(req))
	if err != nil {
		t.Fatal(err)
	}
	in := m.submitIn
	if m.storeSeen != callerStore || in.StoreID != callerStore || in.ClientRequestID != cid || in.ExpectedPublicationVersion != "1" || in.ExpectedSellerFacingHash != "h" || in.ExpectedResponseVersion != "2" {
		t.Fatalf("傳給模組的輸入 = %+v", in)
	}
	q := in.Quote
	if q.ResponseType != "ACCEPT_NON_PRICE_TERMS_WITH_QUOTE" || q.OfferedQuantity != 12 ||
		q.HandlingDays == nil || *q.HandlingDays != 5 || q.PromisedDeliveryDate == nil || !q.PromisedDeliveryDate.Equal(time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)) || q.ValidDays != 30 ||
		q.Currency != "TWD" || q.GoodsAmount != 1000 || q.TotalAmount != 1050 || q.TermsNote != "月結" || q.DeviationDisclosure != "無" || q.SpecNote != "規格" {
		t.Fatalf("報價內容 = %+v", q)
	}
	got := resp.Msg.GetSellerResponse()
	if got.GetSellerResponseVersion() != "3" || !got.GetReplayed() || got.GetSupersededByVersion() != "" || got.GetStatus() != pb.SellerResponseStatus_SELLER_RESPONSE_STATUS_ACTIVE {
		t.Fatalf("回應 = %v", got)
	}
}

func TestSubmitRequiresAQuote(t *testing.T) {
	app, m := newTestApp(t, true)
	_, err := app.SubmitSellerResponse(declared(signedIn(), "SubmitSellerResponse"), connect.NewRequest(&pb.SubmitSellerResponseRequest{PublicationId: uuid.NewV7().String(), ClientRequestId: goodID}))
	if err == nil || len(m.calls) != 0 {
		t.Fatalf("沒有 quote 要被擋：%v", err)
	}
}

func TestQuoteAmountsCarryOneCurrencyOrNone(t *testing.T) {
	none, err := quoteInputFromProto(context.Background(), &pb.SellerQuote{SpecNote: "只有文字"}, "quote")
	if err != nil || none.Currency != "" || none.GoodsAmount != 0 || none.TotalAmount != 0 || none.PromisedDeliveryDate != nil || none.ValidDays != 0 {
		t.Fatalf("沒有金額就沒有幣別：%+v、%v", none, err)
	}
	q := wireQuote()
	q.ShippingAmount = &moneypb.Money{CurrencyCode: "USD", Units: 20}
	_, err = quoteInputFromProto(context.Background(), q, "quote")
	var ae *apperr.Error
	if !errors.As(err, &ae) || !strings.Contains(err.Error(), "quote.shipping_amount") {
		t.Fatalf("表外幣別要指向 quote.shipping_amount：%v", err)
	}
	q = wireQuote()
	q.GoodsAmount = &moneypb.Money{CurrencyCode: "TWD", Units: 1, Nanos: 500_000_000}
	if _, err := quoteInputFromProto(context.Background(), q, "quote"); err == nil {
		t.Fatal("超出幣別小數位的金額要被擋")
	}
}

func TestInvalidPromisedDeliveryDateIsAFieldError(t *testing.T) {
	q := wireQuote()
	q.PromisedDeliveryDate = &date.Date{Year: 2027, Month: 2, Day: 30}
	_, err := quoteInputFromProto(context.Background(), q, "quote")
	if err == nil || !strings.Contains(err.Error(), "quote.promised_delivery_date") {
		t.Fatalf("不存在的日期要指向 quote.promised_delivery_date：%v", err)
	}
}

func TestReadModelsCarryTheOwnAcceptanceOnlyWhenPresent(t *testing.T) {
	accepted := &procurement.SellerAcceptance{OrderNo: "HK1", Version: 2}
	for _, a := range []*procurement.SellerAcceptance{nil, accepted} {
		item, err := itemToProto(procurement.SellerPublicationItem{Acceptance: a, Payload: procurement.SellerFacing{Currency: "TWD"}})
		if err != nil {
			t.Fatal(err)
		}
		detail, err := detailToProto(procurement.SellerPublicationDetail{Acceptance: a, Payload: procurement.SellerFacing{Currency: "TWD"}})
		if err != nil {
			t.Fatal(err)
		}
		for name, got := range map[string]*pb.SellerAcceptance{"清單": item.Acceptance, "詳情": detail.Acceptance} {
			if a == nil && got != nil {
				t.Errorf("%s 沒成交不能帶值：%v", name, got)
			}
			if a != nil && (got.GetOrderNo() != "HK1" || got.GetSellerResponseVersion() != "2") {
				t.Errorf("%s = %v", name, got)
			}
		}
	}
}

func TestWithdrawDeclineAndReadsUseTheDerivedStore(t *testing.T) {
	app, m := newTestApp(t, true)
	pub, resp := uuid.NewV7().String(), uuid.NewV7().String()
	w, err := app.WithdrawSellerResponse(declared(signedIn(), "WithdrawSellerResponse"), connect.NewRequest(&pb.WithdrawSellerResponseRequest{
		PublicationId: pub, SellerResponseId: resp, ExpectedSellerResponseVersion: "2", ReasonCode: "PRICE",
	}))
	if err != nil || m.withdraw[0] != "2" || m.withdraw[1] != "PRICE" || w.Msg.GetClosure().GetWithdrawnVersion() != "2" || w.Msg.GetClosure().GetWriteClosedTime() != nil {
		t.Fatalf("撤回：%v、%v、%v", err, m.withdraw, w.Msg)
	}
	d, err := app.DeclineRfqPublication(declared(signedIn(), "DeclineRfqPublication"), connect.NewRequest(&pb.DeclineRfqPublicationRequest{PublicationId: pub, ReasonCode: "BUSY"}))
	if err != nil || m.declined != "BUSY" || d.Msg.GetClosure().GetLatestVersion() != "" || d.Msg.GetClosure().GetWithdrawnVersion() != "" ||
		d.Msg.GetClosure().GetWriteClosedReason() != pb.WriteClosedReason_WRITE_CLOSED_REASON_DECLINED || d.Msg.GetClosure().GetWriteClosedTime() == nil {
		t.Fatalf("婉拒：%v、%v", err, d)
	}
	if _, err := app.WithdrawSellerResponse(declared(signedIn(), "WithdrawSellerResponse"), connect.NewRequest(&pb.WithdrawSellerResponseRequest{PublicationId: "x", SellerResponseId: resp})); err == nil {
		t.Error("壞的 publication_id 要被擋")
	}
	if _, err := app.ListSellerPublications(declared(signedIn(), "ListSellerPublications"), connect.NewRequest(&pb.ListSellerPublicationsRequest{PageSize: 5})); err != nil || m.storeSeen != callerStore {
		t.Fatalf("列表：%v、店 %s", err, m.storeSeen)
	}
}

func TestNoStoreOrAdminNeverReachesTheModule(t *testing.T) {
	app, m := newTestApp(t, false)
	pub := uuid.NewV7().String()
	if _, err := app.GetSellerPublication(declared(signedIn(), "GetSellerPublication"), connect.NewRequest(&pb.GetSellerPublicationRequest{PublicationId: pub})); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("沒有店要回 NOT_FOUND：%v", err)
	}
	if _, err := app.DeclineRfqPublication(declared(signedIn(), "DeclineRfqPublication"), connect.NewRequest(&pb.DeclineRfqPublicationRequest{PublicationId: pub})); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("沒有店要回 NOT_FOUND：%v", err)
	}
	admin := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(9)})
	if _, err := app.ListSellerPublications(declared(admin, "ListSellerPublications"), connect.NewRequest(&pb.ListSellerPublicationsRequest{})); err == nil {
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
		Currency: "TWD", ReferenceImages: []procurement.ReferenceImage{{ID: ids.New[ids.ReferenceImageID](uuid.NewV7), ObjectKey: "public/a.jpg"}, {ID: ids.New[ids.ReferenceImageID](uuid.NewV7)}},
	}}}
	app, err := NewApp(m, callerFor(fakeStores{own: true}), images, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	res, err := app.GetSellerPublication(declared(signedIn(), "GetSellerPublication"), connect.NewRequest(&pb.GetSellerPublicationRequest{PublicationId: uuid.NewV7().String()}))
	if err != nil {
		t.Fatal(err)
	}
	got := res.Msg.GetSellerFacingPayload().GetReferenceImages()
	if len(got) != 2 || got[0].GetImage().GetUriTemplate() != "https://media.example.com/i/{preset}/public/a.jpg" || got[1].GetImage() != nil {
		t.Fatalf("參考圖 = %v", got)
	}
}
