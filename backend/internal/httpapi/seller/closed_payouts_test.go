package seller

import (
	"context"
	"log/slog"
	"slices"
	"testing"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

type closedStores struct {
	Module
	stores []model.Store
}

func (c closedStores) Store(_ context.Context, storeID int64) (model.Store, error) {
	for _, s := range c.stores {
		if s.StoreID == storeID {
			return s, nil
		}
	}
	return model.Store{}, apperr.NotFound("找不到店家")
}

func (c closedStores) ClosedStores(_ context.Context, accountID int64) ([]model.Store, error) {
	var out []model.Store
	for _, s := range c.stores {
		if s.AccountID == accountID && s.Status == model.Closed {
			out = append(out, s)
		}
	}
	return out, nil
}

type owedPayments struct {
	Payments
	owed  map[int64]bool
	calls []int64
	urls  []string
}

func (p *owedPayments) HasUnsettledPayouts(_ context.Context, storeID int64) (bool, error) {
	return p.owed[storeID], nil
}

func (p *owedPayments) Account(context.Context, int64) (payment.Account, error) {
	return payment.Account{}, apperr.NotFound("沒有收款帳戶")
}

func (p *owedPayments) Configured() bool { return true }

func (p *owedPayments) SyncAccountUnlessFresh(_ context.Context, storeID int64) error {
	p.calls = append(p.calls, storeID)
	return nil
}

func (p *owedPayments) CreateOnboardingSession(_ context.Context, storeID int64, returnURL, refreshURL string, _ []payment.EmbeddedRuntime) (payment.OnboardingSession, error) {
	p.calls, p.urls = append(p.calls, storeID), []string{returnURL, refreshURL}
	return payment.HostedSession{URL: "https://pay.example.test"}, nil
}

func TestAClosedStoreOnboardingReturnsToThePayoutsPageOfThatStore(t *testing.T) {
	t.Parallel()
	app, payments := closedPayoutFixture()
	app.web = mustWebOrigin(t)
	if _, err := app.CreateClosedStorePaymentOnboardingSession(accountContext(7), connect.NewRequest(&pb.CreateClosedStorePaymentOnboardingSessionRequest{StoreId: "12"})); err != nil {
		t.Fatal(err)
	}
	origin := mustWebOrigin(t).Origin()
	want := []string{origin + "/seller/payouts?payment=return&store=12", origin + "/seller/payouts?payment=refresh&store=12"}
	if !slices.Equal(payments.urls, want) {
		t.Fatalf("urls=%v", payments.urls)
	}
}

func closedPayoutFixture() (*App, *owedPayments) {
	store := func(id, account int64, status model.Status, name string) model.Store {
		s := model.Store{StoreID: id, AccountID: account, Status: status}
		s.StoreName = name
		return s
	}
	m := closedStores{stores: []model.Store{
		store(11, 7, model.Closed, "舊店一"), store(12, 7, model.Closed, "舊店二"), store(13, 7, model.Active, "新店"),
		store(14, 8, model.Closed, "別人的店"), store(15, 7, model.Closed, "已了結"),
	}}
	p := &owedPayments{owed: map[int64]bool{11: true, 12: true, 13: true, 14: true}}
	return &App{m: m, payments: p, log: slog.New(slog.DiscardHandler)}, p
}

func TestClosedStorePayoutsListEveryOwedClosedStoreOfTheAccount(t *testing.T) {
	t.Parallel()
	app, _ := closedPayoutFixture()
	got, err := app.GetMyClosedStorePayouts(accountContext(7), connect.NewRequest(&pb.GetMyClosedStorePayoutsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range got.Msg.GetStores() {
		names = append(names, s.GetStoreName())
	}
	if !slices.Equal(names, []string{"舊店一", "舊店二"}) {
		t.Fatalf("names=%v", names)
	}
	buyer, err := app.GetMyClosedStorePayouts(accountContext(99), connect.NewRequest(&pb.GetMyClosedStorePayoutsRequest{}))
	if err != nil || len(buyer.Msg.GetStores()) != 0 {
		t.Fatalf("一般買家清單為空：%v %v", buyer, err)
	}
}

func TestClosedStorePayoutMethodsRefuseStoresThatAreNotTheCallersOwedClosedStore(t *testing.T) {
	t.Parallel()
	app, payments := closedPayoutFixture()
	refresh := func(storeID string) error {
		_, err := app.RefreshClosedStorePaymentAccount(accountContext(7), connect.NewRequest(&pb.RefreshClosedStorePaymentAccountRequest{StoreId: storeID}))
		return err
	}
	for name, storeID := range map[string]string{"別人的店": "14", "營業中的店": "13", "已了結的店": "15"} {
		if err := refresh(storeID); apperr.KindOf(err) != apperr.KindNotFound {
			t.Errorf("%s：err=%v", name, err)
		}
	}
	if len(payments.calls) != 0 {
		t.Fatalf("被拒的請求不呼叫 payment：%v", payments.calls)
	}
	if err := refresh("12"); err != nil || !slices.Equal(payments.calls, []int64{12}) {
		t.Fatalf("err=%v calls=%v", err, payments.calls)
	}
}
