package seller

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"
	moneypb "google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/proto"

	paymentpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/payment/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1/sellerv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/money"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type paymentModule struct {
	owed bool

	account       payment.Account
	configured    bool
	sessionFor    ids.StoreID
	runtimes      []payment.EmbeddedRuntime
	calls         int
	returnURL     string
	refreshURL    string
	err           error
	session       payment.OnboardingSession
	syncedFor     []ids.StoreID
	syncErr       error
	earningsStore ids.StoreID
	order         payment.OrderEarnings
	reads         []ids.StoreID
	balances      payment.StoreBalances
	month         payment.EarningsMonth
	summaries     []payment.CurrencySummary
	after         *payment.TimeCursor[ids.EarningsEntryID]
	entries       payment.EarningsEntryPage
	transfers     payment.PayoutTransferPage
}

func (m *paymentModule) OrderEarnings(_ context.Context, storeID ids.StoreID, _ string) (payment.OrderEarnings, error) {
	m.earningsStore = storeID
	return m.order, m.err
}

func (m *paymentModule) Account(_ context.Context, storeID ids.StoreID) (payment.Account, error) {
	return m.account, m.err
}

func (m *paymentModule) Configured() bool { return m.configured }

func (m *paymentModule) SyncAccountUnlessFresh(_ context.Context, storeID ids.StoreID) error {
	m.syncedFor = append(m.syncedFor, storeID)
	return m.syncErr
}

func (m *paymentModule) CreateOnboardingSession(_ context.Context, storeID ids.StoreID, returnURL, refreshURL string, runtimes []payment.EmbeddedRuntime) (payment.OnboardingSession, error) {
	m.calls++
	m.sessionFor, m.returnURL, m.refreshURL, m.runtimes = storeID, returnURL, refreshURL, runtimes
	if m.err != nil {
		return nil, m.err
	}
	if m.session != nil {
		return m.session, nil
	}
	return payment.HostedSession{URL: "https://onboarding.example.test/x"}, nil
}

func ownedApp(t *testing.T, payments Payments) *App {
	t.Helper()
	return &App{log: slog.New(slog.DiscardHandler), m: closedStores{stores: []model.Store{currentStore()}}, payments: payments, web: mustWebOrigin(t)}
}

func TestPaymentEnumsMatchTheModule(t *testing.T) {
	for name, got := range map[string][]string{
		"PaymentAccountStatus":  rpc.EnumMismatches[paymentpb.PaymentAccountStatus](payment.AccountStatusValues()),
		"RequirementCollection": rpc.EnumMismatches[paymentpb.RequirementCollection](payment.RequirementCollectionValues()),
		"EmbeddedRuntime":       rpc.EnumMismatches[paymentpb.EmbeddedRuntime](payment.EmbeddedRuntimeValues()),
		"EarningsHoldReason":    rpc.EnumMismatches[paymentpb.EarningsHoldReason](payment.EarningsHoldReasonValues()),
		"EarningsEntrySource":   rpc.EnumMismatches[paymentpb.EarningsEntrySource](payment.EarningsSourceValues()),
		"EarningsEntryKind":     rpc.EnumMismatches[paymentpb.EarningsEntryKind](payment.EarningsEntryKindValues()),
		"PayoutTransferKind":    rpc.EnumMismatches[paymentpb.PayoutTransferKind](payment.PayoutTransferKindValues()),
	} {
		if len(got) != 0 {
			t.Errorf("%s：%v", name, got)
		}
	}
}

func TestGetMyPaymentAccountReturnsTheNeutralStatus(t *testing.T) {
	fetched := time.Date(2026, 11, 2, 3, 0, 0, 0, time.UTC)
	m := &paymentModule{
		configured: true,
		account: payment.Account{
			StoreID: idfixture.Store(11), Status: payment.StatusActionRequired, RequirementCollection: payment.CollectionPlatform, TransfersActive: false, PayoutsActive: true,
			Requirements: json.RawMessage(`{"currently_due":["individual.id_number"]}`), FetchedAt: &fetched,
		},
	}
	app := ownedApp(t, m)
	got, err := app.GetMyPaymentAccount(declared(accountContext(idfixture.Account(7)), "GetMyPaymentAccount"), connect.NewRequest(&pb.GetMyPaymentAccountRequest{StoreId: idfixture.Store(11).String()}))
	if err != nil {
		t.Fatal(err)
	}
	a := got.Msg.GetAccount()
	if a.GetStatus() != paymentpb.PaymentAccountStatus_PAYMENT_ACCOUNT_STATUS_ACTION_REQUIRED || !a.GetPayoutsActive() || !a.GetFetchTime().AsTime().Equal(fetched) {
		t.Fatalf("account=%v", a)
	}
}

const (
	destCert     = pb.OnboardingReturnDestination_ONBOARDING_RETURN_DESTINATION_WEBSITE_CERTIFICATION
	destApp      = pb.OnboardingReturnDestination_ONBOARDING_RETURN_DESTINATION_SELLER_APP
	destEarnings = pb.OnboardingReturnDestination_ONBOARDING_RETURN_DESTINATION_WEBSITE_EARNINGS
)

func TestCreatePaymentOnboardingSessionRejectsAnUnknownDestinationWithoutCallingTheModule(t *testing.T) {
	m := &paymentModule{}
	app := ownedApp(t, m)
	for name, dest := range map[string]pb.OnboardingReturnDestination{"未指定": 0, "不認得": 99} {
		_, err := app.CreatePaymentOnboardingSession(declared(accountContext(idfixture.Account(7)), "CreatePaymentOnboardingSession"), connect.NewRequest(&pb.CreatePaymentOnboardingSessionRequest{StoreId: idfixture.Store(11).String(), Destination: dest}))
		if apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("destination %s：err=%v", name, err)
		}
	}
	if m.calls != 0 {
		t.Fatal("請求不合仍然呼叫了模組")
	}
}

func TestCreatePaymentOnboardingSessionBuildsTheReturnUrlsFromTheRequestLocale(t *testing.T) {
	m := &paymentModule{}
	app := ownedApp(t, m)
	origin := mustWebOrigin(t).Origin()
	for name, c := range map[string]struct {
		dest             pb.OnboardingReturnDestination
		locale           uitext.Locale
		wantRet, wantRef string
	}{
		"網站 zh-TW":  {destCert, uitext.ZhTW, origin + "/seller-center/me/certifications?payment=return&store=" + idfixture.Store(11).String(), origin + "/seller-center/me/certifications?payment=refresh&store=" + idfixture.Store(11).String()},
		"網站 en":     {destCert, uitext.EN, origin + "/en/seller-center/me/certifications?payment=return&store=" + idfixture.Store(11).String(), origin + "/en/seller-center/me/certifications?payment=refresh&store=" + idfixture.Store(11).String()},
		"收入頁 en":    {destEarnings, uitext.EN, origin + "/en/seller-center/earnings?payment=return&store=" + idfixture.Store(11).String(), origin + "/en/seller-center/earnings?payment=refresh&store=" + idfixture.Store(11).String()},
		"App zh-TW": {destApp, uitext.ZhTW, origin + "/seller-app/payment-return?state=done&store=" + idfixture.Store(11).String(), origin + "/seller-app/payment-return?state=expired&store=" + idfixture.Store(11).String()},
		"App en":    {destApp, uitext.EN, origin + "/seller-app/payment-return?state=done&store=" + idfixture.Store(11).String(), origin + "/seller-app/payment-return?state=expired&store=" + idfixture.Store(11).String()},
	} {
		m.sessionFor = ids.StoreID{}
		ctx := uitext.WithLocale(accountContext(idfixture.Account(7)), c.locale)
		if _, err := app.CreatePaymentOnboardingSession(declared(ctx, "CreatePaymentOnboardingSession"), connect.NewRequest(&pb.CreatePaymentOnboardingSessionRequest{StoreId: idfixture.Store(11).String(), Destination: c.dest})); err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		if m.sessionFor != idfixture.Store(11) || m.returnURL != c.wantRet || m.refreshURL != c.wantRef {
			t.Errorf("%s：模組收到 store=%s return=%q refresh=%q", name, m.sessionFor, m.returnURL, m.refreshURL)
		}
	}
}

func TestTheOwnerOpensAPaymentAccountForAnyOfTheirStoresAndReturnsToThatStore(t *testing.T) {
	t.Parallel()
	origin := mustWebOrigin(t).Origin()
	for name, storeID := range map[string]ids.StoreID{"關閉中": idfixture.Store(12), "已關閉": idfixture.Store(13), "停權": idfixture.Store(14)} {
		app, payments := ownershipFixture(t)
		id := storeID.String()
		if _, err := app.CreatePaymentOnboardingSession(declared(accountContext(idfixture.Account(7)), "CreatePaymentOnboardingSession"), connect.NewRequest(&pb.CreatePaymentOnboardingSessionRequest{StoreId: id, Destination: destEarnings})); err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		base := origin + "/seller-center/earnings?payment="
		if payments.sessionFor != storeID || payments.returnURL != base+"return&store="+id || payments.refreshURL != base+"refresh&store="+id {
			t.Errorf("%s：store=%s return=%q refresh=%q", name, payments.sessionFor, payments.returnURL, payments.refreshURL)
		}
	}
}

func TestCreatePaymentOnboardingSessionReturnUrlsFollowTheAcceptLanguageHeader(t *testing.T) {
	m := &paymentModule{}
	app := ownedApp(t, m)
	mux := http.NewServeMux()
	mux.Handle(sellerv1connect.NewSellerAppServiceHandler(app, connect.WithInterceptors(rpc.NewInterceptor(slog.New(slog.DiscardHandler)), rpc.NewAccessInterceptor(testAccess))))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := rpc.WithPrincipal(r.Context(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(7)})
		mux.ServeHTTP(w, r.WithContext(ctx))
	}))
	t.Cleanup(srv.Close)
	client := sellerv1connect.NewSellerAppServiceClient(srv.Client(), srv.URL)
	origin := mustWebOrigin(t).Origin()
	for name, c := range map[string]struct{ header, want string }{
		"en":        {"en", origin + "/en/seller-center/me/certifications?payment=return&store=" + idfixture.Store(11).String()},
		"沒有 header": {"", origin + "/seller-center/me/certifications?payment=return&store=" + idfixture.Store(11).String()},
		"zh-TW":     {"zh-TW", origin + "/seller-center/me/certifications?payment=return&store=" + idfixture.Store(11).String()},
	} {
		req := connect.NewRequest(&pb.CreatePaymentOnboardingSessionRequest{StoreId: idfixture.Store(11).String(), Destination: destCert})
		if c.header != "" {
			req.Header().Set("Accept-Language", c.header)
		}
		if _, err := client.CreatePaymentOnboardingSession(context.Background(), req); err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		if m.returnURL != c.want {
			t.Errorf("%s：return=%q，預期 %q", name, m.returnURL, c.want)
		}
	}
}

func TestCreatePaymentOnboardingSessionPassesOnlyKnownRuntimesToPayment(t *testing.T) {
	m := &paymentModule{}
	app := ownedApp(t, m)
	connectJS := paymentpb.EmbeddedRuntime_EMBEDDED_RUNTIME_STRIPE_CONNECT_JS
	for name, c := range map[string]struct {
		in   []paymentpb.EmbeddedRuntime
		want []payment.EmbeddedRuntime
	}{
		"空清單":                   {nil, nil},
		"宣告 Connect.js":         {[]paymentpb.EmbeddedRuntime{connectJS}, []payment.EmbeddedRuntime{payment.RuntimeStripeConnectJS}},
		"只有 UNSPECIFIED 與不認得的值": {[]paymentpb.EmbeddedRuntime{0, 99}, nil},
		"混合":                    {[]paymentpb.EmbeddedRuntime{99, connectJS, 0}, []payment.EmbeddedRuntime{payment.RuntimeStripeConnectJS}},
	} {
		req := &pb.CreatePaymentOnboardingSessionRequest{StoreId: idfixture.Store(11).String(), Destination: destCert, EmbeddedRuntimes: c.in}
		if _, err := app.CreatePaymentOnboardingSession(declared(accountContext(idfixture.Account(7)), "CreatePaymentOnboardingSession"), connect.NewRequest(req)); err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		if !slices.Equal(m.runtimes, c.want) {
			t.Errorf("%s：payment 收到 %v，預期 %v", name, m.runtimes, c.want)
		}
	}
}

func TestEmbeddedRuntimesMapsEveryProtoValue(t *testing.T) {
	vs := paymentpb.EmbeddedRuntime(0).Descriptor().Values()
	for i := range vs.Len() {
		e := paymentpb.EmbeddedRuntime(vs.Get(i).Number())
		got := embeddedRuntimes([]paymentpb.EmbeddedRuntime{e})
		if e == 0 {
			if len(got) != 0 {
				t.Errorf("UNSPECIFIED 不該傳下去：%v", got)
			}
			continue
		}
		if len(got) != 1 || !slices.Contains(payment.EmbeddedRuntimeValues(), got[0]) {
			t.Errorf("%s：轉成 %v", e, got)
		}
	}
	if got := embeddedRuntimes([]paymentpb.EmbeddedRuntime{99}); len(got) != 0 {
		t.Errorf("不認得的值傳下去了：%v", got)
	}
}

func TestCreatePaymentOnboardingSessionAnswersWithExactlyOneSessionShape(t *testing.T) {
	m := &paymentModule{}
	app := ownedApp(t, m)
	call := func() (*pb.CreatePaymentOnboardingSessionResponse, error) {
		got, err := app.CreatePaymentOnboardingSession(declared(accountContext(idfixture.Account(7)), "CreatePaymentOnboardingSession"), connect.NewRequest(&pb.CreatePaymentOnboardingSessionRequest{StoreId: idfixture.Store(11).String(), Destination: destCert}))
		if err != nil {
			return nil, err
		}
		return got.Msg, nil
	}
	got, err := call()
	if err != nil || got.GetHosted().GetUrl() != "https://onboarding.example.test/x" || got.GetEmbedded() != nil {
		t.Fatalf("託管：%v %v", got, err)
	}
	m.session = payment.StripeEmbeddedSession{ClientSecret: "cs_1", PublishableKey: "pk_test_x"}
	got, err = call()
	if err != nil || got.GetHosted() != nil || got.GetEmbedded().GetStripe().GetClientSecret() != "cs_1" || got.GetEmbedded().GetStripe().GetPublishableKey() != "pk_test_x" {
		t.Fatalf("內嵌：%v %v", got, err)
	}
	m.session = unknownSession{}
	if _, err := call(); err == nil {
		t.Fatal("不認得的 session 形狀被當成成功")
	}
	m.session, m.err = nil, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "payment account not created yet")
	if _, err := call(); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("前置條件失敗 err=%v", err)
	}
}

type unknownSession struct{ payment.HostedSession }

func TestGetMyOrderEarningsRequiresAStoreInTheContext(t *testing.T) {
	app := &App{log: slog.New(slog.DiscardHandler), payments: &paymentModule{}}
	if _, err := app.GetMyOrderEarnings(declared(context.Background(), "GetMyOrderEarnings"), connect.NewRequest(&pb.GetMyOrderEarningsRequest{StoreId: idfixture.Store(11).String(), OrderNo: "A1"})); err == nil {
		t.Fatal("沒有店家仍然讀了訂單的帳本")
	}
}

func TestGetMyOrderEarningsReturnsTheNetAndTheOutstandingAmount(t *testing.T) {
	owed, net := int64(40), int64(-300)
	m := &paymentModule{order: payment.OrderEarnings{NetAmount: &net, Currency: "USD", Outstanding: &owed}}
	app := ownedApp(t, m)
	got, err := app.GetMyOrderEarnings(declared(accountContext(idfixture.Account(7)), "GetMyOrderEarnings"), connect.NewRequest(&pb.GetMyOrderEarningsRequest{StoreId: idfixture.Store(11).String(), OrderNo: "A1"}))
	if err != nil {
		t.Fatal(err)
	}
	if m.earningsStore != currentStore().StoreID || !proto.Equal(got.Msg.GetNetAmount(), usd(-300)) || !proto.Equal(got.Msg.GetOutstandingAmount(), usd(40)) {
		t.Fatalf("store=%s got=%v", m.earningsStore, got.Msg)
	}
}

func TestGetMyOrderEarningsMapsTheDisputes(t *testing.T) {
	amount := int64(30)
	closed := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	m := &paymentModule{order: payment.OrderEarnings{Disputes: []payment.SellerDispute{
		{Outcome: payment.DisputeOutcomeLost, Amount: &amount, Currency: "USD", ClosedAt: &closed},
		{Outcome: payment.DisputeOutcomeOpen},
		{Outcome: payment.DisputeOutcomeOpen, PlatformAbsorbed: true},
		{Outcome: payment.DisputeOutcomeWon},
	}}}
	app := ownedApp(t, m)
	got, err := app.GetMyOrderEarnings(declared(accountContext(idfixture.Account(7)), "GetMyOrderEarnings"), connect.NewRequest(&pb.GetMyOrderEarningsRequest{StoreId: idfixture.Store(11).String(), OrderNo: "A1"}))
	if err != nil {
		t.Fatal(err)
	}
	d := got.Msg.GetDisputes()
	if len(d) != 4 || d[0].GetStatus() != paymentpb.PaymentDisputeStatus_PAYMENT_DISPUTE_STATUS_LOST || !proto.Equal(d[0].GetAmount(), usd(30)) || !d[0].GetCloseTime().AsTime().Equal(closed) ||
		d[1].GetStatus() != paymentpb.PaymentDisputeStatus_PAYMENT_DISPUTE_STATUS_OPEN || d[1].GetAmount() != nil || d[1].GetCloseTime() != nil || d[1].GetPlatformAbsorbed() ||
		!d[2].GetPlatformAbsorbed() || d[3].GetStatus() != paymentpb.PaymentDisputeStatus_PAYMENT_DISPUTE_STATUS_WON {
		t.Fatalf("disputes = %v", d)
	}
}

func TestGetMyOrderEarningsPassesNotFoundThrough(t *testing.T) {
	app := ownedApp(t, &paymentModule{err: apperr.DeveloperOnly(apperr.KindNotFound, "order earning not found")})
	_, err := app.GetMyOrderEarnings(declared(accountContext(idfixture.Account(7)), "GetMyOrderEarnings"), connect.NewRequest(&pb.GetMyOrderEarningsRequest{StoreId: idfixture.Store(11).String(), OrderNo: "X"}))
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("err=%v", err)
	}
}

func usd(minor int64) *moneypb.Money {
	m, err := money.ToProto("USD", minor)
	if err != nil {
		panic(err)
	}
	return m
}

func TestGetMyOrderEarningsOmitsTheNetAmountWhileTheSettlementCurrencyIsUnknown(t *testing.T) {
	m := &paymentModule{order: payment.OrderEarnings{HoldReason: "PROCESSING"}}
	app := ownedApp(t, m)
	got, err := app.GetMyOrderEarnings(declared(accountContext(idfixture.Account(7)), "GetMyOrderEarnings"), connect.NewRequest(&pb.GetMyOrderEarningsRequest{StoreId: idfixture.Store(11).String(), OrderNo: "A1"}))
	if err != nil {
		t.Fatal(err)
	}
	if got.Msg.GetNetAmount() != nil || got.Msg.GetOutstandingAmount() != nil || got.Msg.GetHoldReason() != paymentpb.EarningsHoldReason_EARNINGS_HOLD_REASON_PROCESSING {
		t.Fatalf("got=%v", got.Msg)
	}
}

func (p *paymentModule) HasUnsettledPayouts(context.Context, ids.StoreID) (bool, error) {
	return p.owed, nil
}

type closingOrders struct {
	count int32
	err   error
}

func (o *closingOrders) CountUnsettledOrders(context.Context, ids.BuyerID, ids.StoreID) (int32, error) {
	return o.count, o.err
}
