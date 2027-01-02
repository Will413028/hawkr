package payment

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	paymentpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/payment/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeAppModule struct {
	payment payment.Payment
	err     error
	buyers  []ids.BuyerID
	orders  []string
}

func (m *fakeAppModule) CreatePayment(_ context.Context, buyerID ids.BuyerID, orderNos []string) (payment.Payment, error) {
	m.buyers, m.orders = append(m.buyers, buyerID), append(m.orders, orderNos...)
	return m.payment, m.err
}

func (m *fakeAppModule) GetPayment(_ context.Context, buyerID ids.BuyerID, orderNo string) (payment.Payment, error) {
	m.buyers, m.orders = append(m.buyers, buyerID), append(m.orders, orderNo)
	return m.payment, m.err
}

var testAccess = map[string]rpc.Access{
	"/hawkr.payment.v1.PaymentAppService/CreatePayment": {Identities: rpc.CallerBuyer},
	"/hawkr.payment.v1.PaymentAppService/GetPayment":    {Identities: rpc.CallerBuyer},
}

func declared(ctx context.Context, method string) context.Context {
	procedure := "/hawkr.payment.v1.PaymentAppService/" + method
	return rpc.WithAccess(ctx, procedure, testAccess[procedure])
}

func newApp(m *fakeAppModule, buyers fakeBuyers, publishableKey string) *App {
	return NewApp(m, m, rpc.NewCaller(buyers, nil), publishableKey)
}

type fakeBuyers struct{ byAccount map[ids.AccountID]ids.BuyerID }

func (b fakeBuyers) CurrentBuyerID(_ context.Context, accountID ids.AccountID) (ids.BuyerID, error) {
	id, ok := b.byAccount[accountID]
	if !ok {
		return ids.BuyerID{}, errors.New("沒有買家")
	}
	return id, nil
}

func accountCtx(id ids.AccountID) context.Context {
	return rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: id})
}

func awaiting(provider, secret string) payment.Payment {
	return payment.Payment{Orders: []payment.PaymentOrderReceivable{{OrderNo: "O1", Amount: 120, Currency: "USD"}}, Amount: 120, Currency: "USD", Provider: provider, Status: payment.PaymentAwaitingPayment, ClientSecret: secret}
}

func TestPaymentAppUsesTheCallersBuyerIDNotAnythingFromTheRequest(t *testing.T) {
	m := &fakeAppModule{payment: awaiting(payment.ChargeStripeName, "pi_1_secret_x")}
	h := newApp(m, fakeBuyers{map[ids.AccountID]ids.BuyerID{idfixture.Account(5): idfixture.Buyer(50)}}, "pk_test_1")
	if _, err := h.CreatePayment(declared(accountCtx(idfixture.Account(5)), "CreatePayment"), connect.NewRequest(&paymentpb.CreatePaymentRequest{OrderNos: []string{"O1"}})); err != nil {
		t.Fatal(err)
	}
	if _, err := h.GetPayment(declared(accountCtx(idfixture.Account(5)), "GetPayment"), connect.NewRequest(&paymentpb.GetPaymentRequest{OrderNo: "O1"})); err != nil {
		t.Fatal(err)
	}
	if len(m.buyers) != 2 || m.buyers[0] != idfixture.Buyer(50) || m.buyers[1] != idfixture.Buyer(50) || m.orders[0] != "O1" {
		t.Fatalf("模組收到的買家 %v 訂單 %v：應該是呼叫者的買家 ID 50", m.buyers, m.orders)
	}
}

func TestPaymentAppRejectsACallerThatIsNotACustomerAccount(t *testing.T) {
	m := &fakeAppModule{payment: awaiting(payment.ChargeStripeName, "s")}
	h := newApp(m, fakeBuyers{map[ids.AccountID]ids.BuyerID{idfixture.Account(5): idfixture.Buyer(50)}}, "pk")
	adminCtx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(9)})
	_, err := h.CreatePayment(declared(adminCtx, "CreatePayment"), connect.NewRequest(&paymentpb.CreatePaymentRequest{OrderNos: []string{"O1"}}))
	if codeOf(err) != connect.CodePermissionDenied || len(m.orders) != 0 {
		t.Fatalf("err=%v 模組呼叫=%v", err, m.orders)
	}
}

func TestPaymentAppReturnsTheStripeSessionOnlyWhenTheModuleReturnedASecret(t *testing.T) {
	paid := time.Date(2026, 11, 20, 3, 0, 0, 0, time.UTC)
	cases := []struct {
		name       string
		p          payment.Payment
		wantStatus paymentpb.PaymentStatus
		wantKey    string
	}{
		{"待付款帶 session", awaiting(payment.ChargeStripeName, "pi_1_secret_x"), paymentpb.PaymentStatus_PAYMENT_STATUS_AWAITING_PAYMENT, "pk_test_1"},
		{"待付款但 provider 已往前，沒有 secret", payment.Payment{Orders: []payment.PaymentOrderReceivable{{OrderNo: "O1", Amount: 120, Currency: "USD"}}, Amount: 120, Currency: "USD", Provider: payment.ChargeStripeName, Status: payment.PaymentAwaitingPayment}, paymentpb.PaymentStatus_PAYMENT_STATUS_AWAITING_PAYMENT, ""},
		{"已入帳", payment.Payment{Orders: []payment.PaymentOrderReceivable{{OrderNo: "O1", Amount: 120, Currency: "USD"}}, Amount: 120, Currency: "USD", Provider: payment.ChargeStripeName, Status: payment.PaymentSucceeded, PaidAt: &paid}, paymentpb.PaymentStatus_PAYMENT_STATUS_SUCCEEDED, ""},
		{"建立中", payment.Payment{Orders: []payment.PaymentOrderReceivable{{OrderNo: "O1", Amount: 120, Currency: "USD"}}, Amount: 120, Currency: "USD", Provider: payment.ChargeStripeName, Status: payment.PaymentCreating}, paymentpb.PaymentStatus_PAYMENT_STATUS_CREATING, ""},
		{"建立失敗", payment.Payment{Orders: []payment.PaymentOrderReceivable{{OrderNo: "O1", Amount: 120, Currency: "USD"}}, Amount: 120, Currency: "USD", Provider: payment.ChargeStripeName, Status: payment.PaymentCreateFailed}, paymentpb.PaymentStatus_PAYMENT_STATUS_CREATE_FAILED, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newApp(&fakeAppModule{payment: c.p}, fakeBuyers{map[ids.AccountID]ids.BuyerID{idfixture.Account(5): idfixture.Buyer(50)}}, "pk_test_1")
			got, err := h.GetPayment(declared(accountCtx(idfixture.Account(5)), "GetPayment"), connect.NewRequest(&paymentpb.GetPaymentRequest{OrderNo: "O1"}))
			if err != nil {
				t.Fatal(err)
			}
			p := got.Msg.GetPayment()
			if p.GetStatus() != c.wantStatus || !proto.Equal(p.GetAmount(), moneyOf("USD", 120)) || !slices.Equal(p.GetOrderNos(), []string{"O1"}) {
				t.Fatalf("payment=%v", p)
			}
			if (p.GetPaidTime() != nil) != (c.p.PaidAt != nil) {
				t.Fatalf("paid_time=%v", p.GetPaidTime())
			}
			s := p.GetSession().GetStripe()
			if s.GetPublishableKey() != c.wantKey || (c.wantKey != "") != (s.GetClientSecret() != "") {
				t.Fatalf("session=%v", p.GetSession())
			}
		})
	}
}

func TestPaymentAppFailsInsteadOfReturningASessionTheClientCannotUse(t *testing.T) {
	buyers := fakeBuyers{map[ids.AccountID]ids.BuyerID{idfixture.Account(5): idfixture.Buyer(50)}}
	_, err := newApp(&fakeAppModule{payment: awaiting(payment.ChargeStripeName, "s")}, buyers, "").GetPayment(declared(accountCtx(idfixture.Account(5)), "GetPayment"), connect.NewRequest(&paymentpb.GetPaymentRequest{OrderNo: "O1"}))
	if !errors.Is(err, errNoPublishableKey) {
		t.Fatalf("沒有公開金鑰時 err=%v", err)
	}
	_, err = newApp(&fakeAppModule{payment: awaiting("fake", "s")}, buyers, "pk").GetPayment(declared(accountCtx(idfixture.Account(5)), "GetPayment"), connect.NewRequest(&paymentpb.GetPaymentRequest{OrderNo: "O1"}))
	if !errors.Is(err, errUnknownProvider) {
		t.Fatalf("不認得的 provider err=%v", err)
	}
}

func TestPaymentAppPassesModuleErrorsThrough(t *testing.T) {
	h := newApp(&fakeAppModule{err: apperr.DeveloperOnly(apperr.KindNotFound, "order not found")}, fakeBuyers{map[ids.AccountID]ids.BuyerID{idfixture.Account(5): idfixture.Buyer(50)}}, "pk")
	if _, err := h.CreatePayment(declared(accountCtx(idfixture.Account(5)), "CreatePayment"), connect.NewRequest(&paymentpb.CreatePaymentRequest{OrderNos: []string{"O9"}})); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("err=%v", err)
	}
}

func TestPaymentAppReturnsMultipleOrderNosFromPayment(t *testing.T) {
	p := payment.Payment{
		Orders: []payment.PaymentOrderReceivable{
			{OrderNo: "O1", Amount: 100, Currency: "TWD"},
			{OrderNo: "O2", Amount: 200, Currency: "TWD"},
		},
		Amount:   300,
		Currency: "TWD",
		Provider: payment.ChargeStripeName,
		Status:   payment.PaymentAwaitingPayment,
	}
	m := &fakeAppModule{payment: p}
	h := newApp(m, fakeBuyers{map[ids.AccountID]ids.BuyerID{idfixture.Account(5): idfixture.Buyer(50)}}, "pk_test_1")
	got, err := h.CreatePayment(declared(accountCtx(idfixture.Account(5)), "CreatePayment"), connect.NewRequest(&paymentpb.CreatePaymentRequest{OrderNos: []string{"O1", "O2"}}))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Msg.GetPayment().GetOrderNos(), []string{"O1", "O2"}) || !slices.Equal(m.orders, []string{"O1", "O2"}) {
		t.Fatalf("orderNos=%v, m.orders=%v", got.Msg.GetPayment().GetOrderNos(), m.orders)
	}
}

func TestPaymentEnumsMatchTheModuleValues(t *testing.T) {
	check := func(name string, got []string) {
		if len(got) > 0 {
			t.Errorf("%s：%v", name, got)
		}
	}
	check("PaymentStatus", rpc.EnumMismatches[paymentpb.PaymentStatus](payment.PaymentStatusValues()))
	check("PaymentRefundStatus", rpc.EnumMismatches[paymentpb.PaymentRefundStatus](payment.PaymentRefundStatusValues()))
	check("PaymentDisputeStatus", rpc.EnumMismatches[paymentpb.PaymentDisputeStatus](payment.DisputeOutcomeValues()))
	check("PaymentMovementStatus", rpc.EnumMismatches[paymentpb.PaymentMovementStatus](payment.PaymentMovementStatusValues()))
	check("PaymentMovementKind", rpc.EnumMismatches[paymentpb.PaymentMovementKind](payment.PaymentMovementKindValues()))
	check("SettlementBlockedReason", rpc.EnumMismatches[paymentpb.SettlementBlockedReason](payment.SettleBlockedReasonValues()))
	check("PaymentAnomalyOutcome", rpc.EnumMismatches[paymentpb.PaymentAnomalyOutcome]([]payment.AnomalyOutcome{payment.AnomalySucceeded, payment.AnomalyFailed}))
	seen := map[payment.AnomalyKind]bool{}
	vs := paymentpb.PaymentAnomalyKind(0).Descriptor().Values()
	for i := range vs.Len() {
		n := vs.Get(i).Number()
		if n == 0 {
			continue
		}
		k, ok := anomalyKinds[paymentpb.PaymentAnomalyKind(n)]
		if !ok || seen[k] {
			t.Errorf("PaymentAnomalyKind %v 沒有對應或重複", vs.Get(i).Name())
		}
		seen[k] = true
	}
}

func codeOf(err error) connect.Code {
	return connect.CodeOf(rpc.ConnectError(context.Background(), err))
}

func TestPaymentAppRefusesAnAmountWhoseCurrencyIsNotInThePlatformTable(t *testing.T) {
	p := awaiting(payment.ChargeStripeName, "pi_1_secret_x")
	p.Currency = "JPY"
	h := newApp(&fakeAppModule{payment: p}, fakeBuyers{map[ids.AccountID]ids.BuyerID{idfixture.Account(5): idfixture.Buyer(50)}}, "pk_test_1")
	if _, err := h.GetPayment(declared(accountCtx(idfixture.Account(5)), "GetPayment"), connect.NewRequest(&paymentpb.GetPaymentRequest{OrderNo: "O1"})); err == nil {
		t.Fatal("a payment without a known currency must not be returned as a bare number")
	}
}
