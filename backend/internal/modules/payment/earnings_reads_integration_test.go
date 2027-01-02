//go:build integration

package payment_test

import (
	"context"
	"log/slog"
	"slices"
	"testing"
	"time"

	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *chargeFixture) entryPages(t *testing.T, storeID ids.StoreID, size int32) []model.EarningsEntry {
	t.Helper()
	var out []model.EarningsEntry
	var after *model.TimeCursor[ids.EarningsEntryID]
	for {
		page, err := f.module.EarningsEntries(context.Background(), storeID, size, after)
		must(t, err)
		out = append(out, page.Entries...)
		if page.Next == nil {
			return out
		}
		after = page.Next
	}
}

func (f *chargeFixture) transferPages(t *testing.T, storeID ids.StoreID, size int32) []model.PayoutTransfer {
	t.Helper()
	var out []model.PayoutTransfer
	var after *model.TimeCursor[uuid.UUID]
	for {
		page, err := f.module.PayoutTransfers(context.Background(), storeID, size, after)
		must(t, err)
		out = append(out, page.Transfers...)
		if page.Next == nil {
			return out
		}
		after = page.Next
	}
}

func (f *chargeFixture) summaryOf(t *testing.T, storeID ids.StoreID, year int, month time.Month) []model.CurrencySummary {
	t.Helper()
	got, err := f.module.EarningsSummary(context.Background(), storeID, model.EarningsMonth{Year: year, Month: month})
	must(t, err)
	return got
}

func TestTheMonthSummaryAddsUpTheEntriesOfThatTaipeiMonth(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.now = time.Date(2026, 11, 30, 15, 59, 59, 999999000, time.UTC)
	f.paidPayment(t, "M-1", 100)
	f.now = f.now.Add(time.Microsecond)
	f.paidPayment(t, "M-2", 100)
	f.acceptedRefund(t, "M-2", "a", 100)

	for _, c := range []struct {
		month time.Month
		want  model.CurrencySummary
	}{
		{time.November, model.CurrencySummary{Currency: "TWD", OrderPayments: 100, Fees: 3, Net: 97}},
		{time.December, model.CurrencySummary{Currency: "TWD", OrderPayments: 100, Fees: 3, Refunds: -100, PlatformCovered: 3, Net: 0}},
	} {
		got := f.summaryOf(t, idfixture.Store(7), 2026, c.month)
		if !slices.Equal(got, []model.CurrencySummary{c.want}) {
			t.Errorf("%v：摘要=%+v，預期 %+v", c.month, got, c.want)
		}
		var net int64
		for _, e := range f.entryPages(t, idfixture.Store(7), 2) {
			if at := e.RecordedAt.In(time.FixedZone("Taipei", 8*3600)); at.Month() == c.month {
				net += e.Net
			}
		}
		if net != c.want.Net {
			t.Errorf("%v：明細加總 %d，摘要淨收入 %d", c.month, net, c.want.Net)
		}
	}
	if got := f.summaryOf(t, idfixture.Store(7), 2026, time.October); len(got) != 0 {
		t.Fatalf("沒有資料的月份=%+v", got)
	}
}

func TestTransferredAmountsFallInTheMonthTheyMovedOrWereRecordedAsPaidOffPlatform(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setupCharge(t)
	f.paidPayment(t, "M-3", 100)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.now = time.Date(2026, 11, 30, 16, 0, 0, 0, time.UTC)
	f.release(t, "M-3")
	f.settle(t)
	f.paidPayment(t, "M-4", 50)
	f.release(t, "M-4")
	f.exec(t, "UPDATE payment.accounts SET transfers_active = false, status = 'DISABLED' WHERE store_id = '00000000-0000-7000-800c-000000000007'")
	f.settle(t)
	f.closeStore(t, idfixture.Store(7))
	november := f.summaryOf(t, idfixture.Store(7), 2026, time.November)
	sent := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	f.now = time.Date(2026, 12, 2, 3, 0, 0, 0, time.UTC)
	must(t, f.module.RecordExternalPayout(ctx, f.admin(), f.paymentOrderID(t, "M-4"), ExternalPayout{ExpectedAmount: 50, Currency: "TWD", TransferredOn: sent, Reference: "TX-1"}))

	nov, dec := f.summaryOf(t, idfixture.Store(7), 2026, time.November), f.summaryOf(t, idfixture.Store(7), 2026, time.December)
	if !slices.Equal(nov, november) || len(dec) != 1 || dec[0].Transferred != 150 {
		t.Fatalf("十一月=%+v（補登前 %+v） 十二月=%+v", nov, november, dec)
	}
	list := f.transferPages(t, idfixture.Store(7), 1)
	if len(list) != 2 || list[0].Kind != "EXTERNAL" || !list[0].At.Equal(f.now) || list[0].SentOn == nil || !list[0].SentOn.Equal(sent) || list[1].SentOn != nil {
		t.Fatalf("轉入紀錄=%+v", list)
	}
}

func TestListsPageThroughRowsThatShareOneInstantWithoutGapsOrRepeats(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	for _, no := range []string{"Q-1", "Q-2", "Q-3"} {
		f.paidPayment(t, no, 100)
		f.release(t, no)
	}
	f.settle(t)
	f.exec(t, `INSERT INTO payment.movements (id, payment_order_id, kind, amount, currency, destination_account_id, status, failure_reason, created_at, updated_at)
SELECT $1, id, 'TRANSFER', 5, 'TWD', 'acct_x', 'FAILED', 'PROVIDER_REFUSED', $2, $2 FROM payment.payment_orders WHERE order_no = 'Q-1'`, uuid.NewV7(), f.now)

	entries := f.entryPages(t, idfixture.Store(7), 1)
	var entryIDs []ids.EarningsEntryID
	for _, e := range entries {
		entryIDs = append(entryIDs, e.ID)
	}
	all := f.entryPages(t, idfixture.Store(7), 100)
	if len(all) != 3 || len(entryIDs) != 3 || !slices.Equal(entryIDs, []ids.EarningsEntryID{all[0].ID, all[1].ID, all[2].ID}) {
		t.Fatalf("逐筆翻頁=%v，一次讀=%+v", entryIDs, all)
	}

	transfers := f.transferPages(t, idfixture.Store(7), 1)
	seen := map[uuid.UUID]bool{}
	for _, m := range transfers {
		if m.Kind != model.PayoutTransferToSeller || m.Amount != 100 {
			t.Errorf("轉入紀錄=%+v", m)
		}
		seen[m.ID] = true
	}
	if len(transfers) != 3 || len(seen) != 3 {
		t.Fatalf("轉入紀錄=%+v", transfers)
	}
	if got := f.transferPages(t, idfixture.Store(8), 100); len(got) != 0 {
		t.Fatalf("別的店看到轉入紀錄：%+v", got)
	}
}

func TestPendingIsSplitByTheReasonItHasNotBeenTransferred(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "R-1", 100)
	f.release(t, "R-1")
	f.wantBalances(t, idfixture.Store(7), 0, model.CurrencyBalance{Currency: "TWD", Pending: 100, PendingBy: []model.HoldAmount{{Reason: model.HoldProcessing, Amount: 100}}})
	f.settle(t)
	f.wantBalances(t, idfixture.Store(7), 0, model.CurrencyBalance{Currency: "TWD", Pending: 100, PendingBy: []model.HoldAmount{{Reason: model.HoldPayoutAccountInactive, Amount: 100}}})
	f.paidPayment(t, "R-2", 40)
	f.release(t, "R-2")
	f.wantBalances(t, idfixture.Store(7), 0, model.CurrencyBalance{Currency: "TWD", Pending: 140, PendingBy: []model.HoldAmount{
		{Reason: model.HoldPayoutAccountInactive, Amount: 100}, {Reason: model.HoldProcessing, Amount: 40},
	}})
	f.balancesAddUp(t, idfixture.Store(7))
}

func TestTheBalancesStayConsistentThroughPartialRefundsAndDisputes(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.paidPayment(t, "E-1", 100)
	f.paidPayment(t, "E-2", 100)
	f.release(t, "E-1")
	f.settle(t)
	f.acceptedRefund(t, "E-1", "a", 40)
	f.balancesAddUp(t, idfixture.Store(7))
	id := f.disputeOf(t, "E-2", ChargeDisputeNeedsResponse, 30, 30)
	f.balancesAddUp(t, idfixture.Store(7))
	f.settle(t)
	f.balancesAddUp(t, idfixture.Store(7))
	f.ruled(t, id, ChargeDisputeLost)
	f.settle(t)
	f.balancesAddUp(t, idfixture.Store(7))
	f.ledgerAgrees(t)
}

func TestTheBalancesStayConsistentAcrossCurrencies(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.crossCurrency(feeOfExample)
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.twoOrderPayment(t, "E-3a", "E-3b")
	f.release(t, "E-3a")
	f.settle(t)
	f.fake.SetRefundRate(rateGross)
	f.acceptedRefund(t, "E-3a", "a", 111)
	f.balancesAddUp(t, idfixture.Store(7))
	f.settle(t)
	f.balancesAddUp(t, idfixture.Store(7))
	for _, c := range f.balances(t, idfixture.Store(7)).Currencies {
		if c.Currency != "USD" {
			t.Fatalf("入帳幣別以外的餘額：%+v", c)
		}
	}
	f.ledgerAgrees(t)
}

func TestARefundAfterAnOffPlatformPayoutShowsNothingLeftToCollect(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setupCharge(t)
	f.paidPayment(t, "E-4", 100)
	f.release(t, "E-4")
	f.settle(t)
	f.closeStore(t, idfixture.Store(7))
	must(t, f.module.RecordExternalPayout(ctx, f.admin(), f.paymentOrderID(t, "E-4"), ExternalPayout{ExpectedAmount: 100, Currency: "TWD", TransferredOn: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC), Reference: "TX-2"}))
	f.acceptedRefund(t, "E-4", "a", 40)

	f.wantBalances(t, idfixture.Store(7), 0, model.CurrencyBalance{Currency: "TWD"})
	f.ledgerAgrees(t)
}

func TestThePayoutViewSessionWorksForBothCollectionModesAndNeedsACapableClient(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	f.fake.WithCapabilities(Capabilities{RequirementCollection: CollectionPlatform})
	platformRow := f.newStore(t)
	f.ensure(t, platformRow)
	f.fake.WithCapabilities(Capabilities{RequirementCollection: CollectionProvider})
	providerRow := f.newStore(t)
	f.ensure(t, providerRow)
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE payment.accounts SET provider = 'stripe' WHERE store_id = ANY($1)", []ids.StoreID{platformRow, providerRow})
	must(t, err)

	client, paths := stripeSessionCalls(t)
	configured, err := NewStripe(client, CollectionPlatform, "pk_test_x")
	must(t, err)
	f.module = NewForTest(Ports{Preservation: preservation.New(preservation.Deps{DB: f.db, Now: func() time.Time { return f.now }}), DB: f.db, Audit: f.audit, Events: f.bus, Jobs: f.jobs, Inbox: inbox.New(inbox.Deps{DB: f.db, Jobs: f.jobs, Now: func() time.Time { return f.now }, Logger: slog.Default()}), Provider: PortsOf(Deps{Logger: slog.New(slog.DiscardHandler), Provider: configured}).Provider, Identity: f.owners, Now: func() time.Time { return f.now }, Logger: slog.New(slog.NewTextHandler(&f.logs, nil))})
	embedded := []EmbeddedRuntime{RuntimeStripeConnectJS}

	for _, id := range []ids.StoreID{platformRow, providerRow} {
		if _, err := f.module.CreatePayoutViewSession(ctx, id, nil); apperr.KindOf(err) != apperr.KindFailedPrecondition {
			t.Errorf("不能內嵌的 client，店家 %s：err=%v", id, err)
		}
	}
	if len(paths()) != 0 {
		t.Fatalf("被拒的請求呼叫了金流商：%v", paths())
	}
	for _, id := range []ids.StoreID{platformRow, providerRow} {
		got, err := f.module.CreatePayoutViewSession(ctx, id, embedded)
		must(t, err)
		if got.ClientSecret == "" || got.PublishableKey != "pk_test_x" {
			t.Fatalf("店家 %s 的 session=%+v", id, got)
		}
	}
	if !slices.Equal(paths(), []string{"/v1/account_sessions", "/v1/account_sessions"}) {
		t.Fatalf("呼叫=%v", paths())
	}
}
