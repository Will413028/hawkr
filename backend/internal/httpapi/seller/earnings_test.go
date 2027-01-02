package seller

import (
	"context"
	"log/slog"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1/sellerv1connect"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"uuid"

	paymentpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/payment/v1"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type closedStores struct {
	Module
	stores []model.Store
}

func (c closedStores) Store(_ context.Context, storeID ids.StoreID) (model.Store, error) {
	for _, s := range c.stores {
		if s.StoreID == storeID {
			return s, nil
		}
	}
	return model.Store{}, apperr.DeveloperOnly(apperr.KindNotFound, "store not found")
}

func (c closedStores) AccountStores(_ context.Context, accountID ids.AccountID) ([]model.Store, error) {
	var out []model.Store
	for _, s := range c.stores {
		if s.AccountID == accountID {
			out = append(out, s)
		}
	}
	return out, nil
}

func (m *paymentModule) read(storeID ids.StoreID) { m.reads = append(m.reads, storeID) }

func (m *paymentModule) StoreBalances(_ context.Context, storeID ids.StoreID) (payment.StoreBalances, error) {
	m.read(storeID)
	return m.balances, m.err
}

func (m *paymentModule) EarningsSummary(_ context.Context, storeID ids.StoreID, month payment.EarningsMonth) ([]payment.CurrencySummary, error) {
	m.read(storeID)
	m.month = month
	return m.summaries, m.err
}

func (m *paymentModule) EarningsEntries(_ context.Context, storeID ids.StoreID, _ int32, after *payment.TimeCursor[ids.EarningsEntryID]) (payment.EarningsEntryPage, error) {
	m.read(storeID)
	m.after = after
	return m.entries, m.err
}

func (m *paymentModule) PayoutTransfers(_ context.Context, storeID ids.StoreID, _ int32, _ *payment.TimeCursor[uuid.UUID]) (payment.PayoutTransferPage, error) {
	m.read(storeID)
	return m.transfers, m.err
}

func (m *paymentModule) CreatePayoutViewSession(_ context.Context, storeID ids.StoreID, runtimes []payment.EmbeddedRuntime) (payment.StripeEmbeddedSession, error) {
	m.read(storeID)
	m.runtimes = runtimes
	return payment.StripeEmbeddedSession{ClientSecret: "secret", PublishableKey: "pk"}, m.err
}

func ownedStoreCalls(app *App, storeID string) map[string]func(context.Context) error {
	return map[string]func(context.Context) error{
		"GetMyPaymentAccount": func(ctx context.Context) error {
			_, err := app.GetMyPaymentAccount(declared(ctx, "GetMyPaymentAccount"), connect.NewRequest(&pb.GetMyPaymentAccountRequest{StoreId: storeID}))
			return err
		},
		"RefreshMyPaymentAccount": func(ctx context.Context) error {
			_, err := app.RefreshMyPaymentAccount(declared(ctx, "RefreshMyPaymentAccount"), connect.NewRequest(&pb.RefreshMyPaymentAccountRequest{StoreId: storeID}))
			return err
		},
		"CreatePaymentOnboardingSession": func(ctx context.Context) error {
			_, err := app.CreatePaymentOnboardingSession(declared(ctx, "CreatePaymentOnboardingSession"), connect.NewRequest(&pb.CreatePaymentOnboardingSessionRequest{StoreId: storeID, Destination: destCert}))
			return err
		},
		"GetMyOrderEarnings": func(ctx context.Context) error {
			_, err := app.GetMyOrderEarnings(declared(ctx, "GetMyOrderEarnings"), connect.NewRequest(&pb.GetMyOrderEarningsRequest{StoreId: storeID, OrderNo: "A1"}))
			return err
		},
		"GetMyEarningsBalances": func(ctx context.Context) error {
			_, err := app.GetMyEarningsBalances(declared(ctx, "GetMyEarningsBalances"), connect.NewRequest(&pb.GetMyEarningsBalancesRequest{StoreId: storeID}))
			return err
		},
		"GetMyEarningsSummary": func(ctx context.Context) error {
			_, err := app.GetMyEarningsSummary(declared(ctx, "GetMyEarningsSummary"), connect.NewRequest(&pb.GetMyEarningsSummaryRequest{StoreId: storeID, Year: 2026, Month: 12}))
			return err
		},
		"ListMyEarningsEntries": func(ctx context.Context) error {
			_, err := app.ListMyEarningsEntries(declared(ctx, "ListMyEarningsEntries"), connect.NewRequest(&pb.ListMyEarningsEntriesRequest{StoreId: storeID}))
			return err
		},
		"ListMyPayoutTransfers": func(ctx context.Context) error {
			_, err := app.ListMyPayoutTransfers(declared(ctx, "ListMyPayoutTransfers"), connect.NewRequest(&pb.ListMyPayoutTransfersRequest{StoreId: storeID}))
			return err
		},
		"CreatePayoutViewSession": func(ctx context.Context) error {
			_, err := app.CreatePayoutViewSession(declared(ctx, "CreatePayoutViewSession"), connect.NewRequest(&pb.CreatePayoutViewSessionRequest{StoreId: storeID}))
			return err
		},
	}
}

func ownershipFixture(t *testing.T) (*App, *paymentModule) {
	t.Helper()
	store := func(id ids.StoreID, account ids.AccountID, status model.Status) model.Store {
		s := currentStore()
		s.StoreID, s.AccountID, s.Status = id, account, status
		s.StoreCode, s.CreatedAt = idfixture.Number(id.UUID())+100, time.Date(2026, 10, int(idfixture.Number(id.UUID())), 1, 2, 3, 0, time.UTC)
		return s
	}
	suspended := store(idfixture.Store(14), idfixture.Account(7), model.Active)
	suspended.Sanctions = sanctionsOf(true)
	payments := &paymentModule{}
	m := closedStores{stores: []model.Store{
		store(idfixture.Store(11), idfixture.Account(7), model.Active), store(idfixture.Store(12), idfixture.Account(7), model.Closing), store(idfixture.Store(13), idfixture.Account(7), model.Closed), suspended, store(idfixture.Store(20), idfixture.Account(8), model.Active),
	}}
	return &App{m: m, payments: payments, web: mustWebOrigin(t), log: slog.New(slog.DiscardHandler)}, payments
}

func TestAnotherAccountsStoreAndAMissingStoreAnswerTheSameNotFound(t *testing.T) {
	t.Parallel()
	for name, storeID := range map[string]string{"別人的店": idfixture.Store(20).String(), "不存在的店": idfixture.Store(99).String()} {
		app, payments := ownershipFixture(t)
		for method, call := range ownedStoreCalls(app, storeID) {
			err := call(accountContext(idfixture.Account(7)))
			if apperr.KindOf(err) != apperr.KindNotFound || err.Error() != errStoreNotFound(t.Context()).Error() || errsentence.Of(err) != errsentence.Of(errStoreNotFound(t.Context())) {
				t.Errorf("%s %s：err=%v", name, method, err)
			}
		}
		if len(payments.reads)+len(payments.syncedFor)+payments.calls != 0 || !payments.earningsStore.IsZero() {
			t.Errorf("%s：被拒的請求讀了 payment：%v", name, payments.reads)
		}
	}
}

func TestTheOwnerReadsEveryStoreWhateverItsStatus(t *testing.T) {
	t.Parallel()
	for name, storeID := range map[string]string{"營業中": idfixture.Store(11).String(), "關閉中": idfixture.Store(12).String(), "已關閉": idfixture.Store(13).String(), "停權": idfixture.Store(14).String()} {
		app, _ := ownershipFixture(t)
		for method, call := range ownedStoreCalls(app, storeID) {
			if err := call(accountContext(idfixture.Account(7))); err != nil {
				t.Errorf("%s %s：err=%v", name, method, err)
			}
		}
	}
}

func TestPayoutStoresListEveryStoreOfTheAccount(t *testing.T) {
	t.Parallel()
	app, payments := ownershipFixture(t)
	payments.err = apperr.DeveloperOnly(apperr.KindNotFound, "no payment account")
	got, err := app.GetMyPayoutStores(declared(accountContext(idfixture.Account(7)), "GetMyPayoutStores"), connect.NewRequest(&pb.GetMyPayoutStoresRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	var ids, codes []string
	var created []int
	var statuses []pb.StoreStatus
	for _, s := range got.Msg.GetStores() {
		codes, created = append(codes, s.GetStoreCode()), append(created, s.GetCreateTime().AsTime().Day())
		ids, statuses = append(ids, s.GetStoreId()), append(statuses, s.GetStatus())
		if s.GetPaymentAccount() != nil || s.GetPaymentTask().GetId() != pb.OnboardingTaskId_ONBOARDING_TASK_ID_PAYMENT_ACCOUNT {
			t.Errorf("store=%v", s)
		}
	}
	want := []pb.StoreStatus{pb.StoreStatus_STORE_STATUS_ACTIVE, pb.StoreStatus_STORE_STATUS_CLOSING, pb.StoreStatus_STORE_STATUS_CLOSED, pb.StoreStatus_STORE_STATUS_ACTIVE}
	if !slices.Equal(ids, []string{idfixture.Store(11).String(), idfixture.Store(12).String(), idfixture.Store(13).String(), idfixture.Store(14).String()}) || !slices.Equal(statuses, want) {
		t.Fatalf("ids=%v statuses=%v", ids, statuses)
	}
	if !slices.Equal(codes, []string{"111", "112", "113", "114"}) || !slices.Equal(created, []int{11, 12, 13, 14}) {
		t.Fatalf("codes=%v created=%v", codes, created)
	}
}

func TestOnlyAnOffPlatformTransferCarriesTheDateItWasSent(t *testing.T) {
	t.Parallel()
	app, payments := ownershipFixture(t)
	at := time.Date(2026, 12, 3, 4, 5, 6, 0, time.UTC)
	sent := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	payments.transfers = payment.PayoutTransferPage{Transfers: []payment.PayoutTransfer{
		{ID: uuid.NewV7(), Kind: "EXTERNAL", OrderNo: "A1", Amount: 50, Currency: "TWD", At: at, SentOn: &sent},
		{ID: uuid.NewV7(), Kind: "TRANSFER", OrderNo: "A2", Amount: 50, Currency: "TWD", At: at},
	}}
	got, err := app.ListMyPayoutTransfers(declared(accountContext(idfixture.Account(7)), "ListMyPayoutTransfers"), connect.NewRequest(&pb.ListMyPayoutTransfersRequest{StoreId: idfixture.Store(11).String()}))
	if err != nil {
		t.Fatal(err)
	}
	external, transfer := got.Msg.GetTransfers()[0], got.Msg.GetTransfers()[1]
	if d := external.GetSentDate(); d.GetYear() != 2026 || d.GetMonth() != 11 || d.GetDay() != 30 || !external.GetTransferTime().AsTime().Equal(at) || transfer.GetSentDate() != nil {
		t.Fatalf("transfers=%v", got.Msg.GetTransfers())
	}
}

func TestEarningsBalancesKeepEachCurrencyApart(t *testing.T) {
	t.Parallel()
	app, payments := ownershipFixture(t)
	payments.balances = payment.StoreBalances{UnknownOrders: 2, Currencies: []payment.CurrencyBalance{
		{Currency: "TWD", Processing: 1, Pending: 7, Held: 3, OwedBack: 4, PendingBy: []payment.HoldAmount{{Reason: "PAYOUT_ACCOUNT_INACTIVE", Amount: 5}, {Reason: "PROCESSING", Amount: 2}}},
		{Currency: "USD", Processing: 636},
	}}
	got, err := app.GetMyEarningsBalances(declared(accountContext(idfixture.Account(7)), "GetMyEarningsBalances"), connect.NewRequest(&pb.GetMyEarningsBalancesRequest{StoreId: idfixture.Store(11).String()}))
	if err != nil {
		t.Fatal(err)
	}
	b := got.Msg.GetBalances()
	if got.Msg.GetUnknownOrderCount() != 2 || len(b) != 2 || b[0].GetProcessingAmount().GetCurrencyCode() != "TWD" || b[0].GetProcessingAmount().GetUnits() != 1 ||
		b[0].GetPendingAmount().GetUnits() != 7 || b[0].GetHeldAmount().GetUnits() != 3 || b[0].GetOwedBackAmount().GetUnits() != 4 ||
		b[1].GetProcessingAmount().GetCurrencyCode() != "USD" || len(b[1].GetPendingAmounts()) != 0 {
		t.Fatalf("got=%v", got.Msg)
	}
	parts := b[0].GetPendingAmounts()
	if len(parts) != 2 || parts[0].GetHoldReason() != paymentpb.EarningsHoldReason_EARNINGS_HOLD_REASON_PAYOUT_ACCOUNT_INACTIVE || parts[0].GetAmount().GetUnits() != 5 ||
		parts[1].GetHoldReason() != paymentpb.EarningsHoldReason_EARNINGS_HOLD_REASON_PROCESSING || parts[1].GetAmount().GetUnits() != 2 {
		t.Fatalf("parts=%v", parts)
	}
}

func TestEarningsEntriesPageTokensBelongToTheirStoreAndList(t *testing.T) {
	t.Parallel()
	app, payments := ownershipFixture(t)
	at := time.Date(2026, 12, 1, 3, 4, 5, 6000, time.UTC)
	id := ids.New[ids.EarningsEntryID](uuid.NewV7)
	payments.entries = payment.EarningsEntryPage{
		Entries: []payment.EarningsEntry{
			{ID: id, Source: payment.EarningsSourceCapture, Kind: "ORIGINAL", OrderNo: "A1", Currency: "TWD", Gross: 100, Fee: 3, Net: 97, OrderAmount: 100, OrderCurrency: "TWD", RecordedAt: at},
			{ID: ids.New[ids.EarningsEntryID](uuid.NewV7), Source: "REFUND", Kind: "ADJUSTMENT", OrderNo: "A1", Currency: "TWD", Gross: -1, Net: -1, OrderAmount: 100, OrderCurrency: "TWD", RecordedAt: at},
		},
		Next: &payment.TimeCursor[ids.EarningsEntryID]{At: at, ID: id},
	}
	list := func(storeID, token string) (*pb.ListMyEarningsEntriesResponse, error) {
		got, err := app.ListMyEarningsEntries(declared(accountContext(idfixture.Account(7)), "ListMyEarningsEntries"), connect.NewRequest(&pb.ListMyEarningsEntriesRequest{StoreId: storeID, PageToken: token}))
		if err != nil {
			return nil, err
		}
		return got.Msg, nil
	}
	first, err := list(idfixture.Store(11).String(), "")
	if err != nil {
		t.Fatal(err)
	}
	capture, refund := first.GetEntries()[0], first.GetEntries()[1]
	if capture.GetOrderAmount().GetUnits() != 100 || refund.GetOrderAmount() != nil || refund.GetNetAmount().GetUnits() != -1 ||
		capture.GetSource() != paymentpb.EarningsEntrySource_EARNINGS_ENTRY_SOURCE_CAPTURE || refund.GetKind() != paymentpb.EarningsEntryKind_EARNINGS_ENTRY_KIND_ADJUSTMENT {
		t.Fatalf("entries=%v", first.GetEntries())
	}
	if _, err := list(idfixture.Store(11).String(), first.GetNextPageToken()); err != nil || payments.after == nil || !payments.after.At.Equal(at) || payments.after.ID != id {
		t.Fatalf("after=%v err=%v", payments.after, err)
	}
	if _, err := list(idfixture.Store(12).String(), first.GetNextPageToken()); err == nil {
		t.Error("別間店的 page_token 被接受")
	}
	if _, err := app.ListMyPayoutTransfers(declared(accountContext(idfixture.Account(7)), "ListMyPayoutTransfers"), connect.NewRequest(&pb.ListMyPayoutTransfersRequest{StoreId: idfixture.Store(11).String(), PageToken: first.GetNextPageToken()})); err == nil {
		t.Error("別的清單的 page_token 被接受")
	}
}

func TestADelegatedSessionCannotReadEarnings(t *testing.T) {
	t.Parallel()
	for _, procedure := range []string{
		sellerv1connect.SellerAppServiceGetMyPaymentAccountProcedure,
		sellerv1connect.SellerAppServiceRefreshMyPaymentAccountProcedure,
		sellerv1connect.SellerAppServiceCreatePaymentOnboardingSessionProcedure,
		sellerv1connect.SellerAppServiceGetMyOrderEarningsProcedure,
		sellerv1connect.SellerAppServiceGetMyPayoutStoresProcedure,
		sellerv1connect.SellerAppServiceGetMyEarningsBalancesProcedure,
		sellerv1connect.SellerAppServiceGetMyEarningsSummaryProcedure,
		sellerv1connect.SellerAppServiceListMyEarningsEntriesProcedure,
		sellerv1connect.SellerAppServiceListMyPayoutTransfersProcedure,
		sellerv1connect.SellerAppServiceCreatePayoutViewSessionProcedure,
	} {
		if _, ok := delegatedMethods[procedure]; ok || DelegatedDeclaration.NotDelegable[procedure] == "" {
			t.Errorf("%s 可以代行", procedure)
		}
	}
}
