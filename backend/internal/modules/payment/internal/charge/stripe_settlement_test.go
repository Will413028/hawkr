package charge

import (
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/stripe"
)

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func rawBody(body string) fixture { return fixture{Status: http.StatusOK, Body: json.RawMessage(body)} }

const twdPaymentIntent = `{"id":"pi_twd","object":"payment_intent","status":"succeeded","amount":33300,"currency":"twd","client_secret":"cs",
"latest_charge":{"id":"ch_twd","object":"charge","created":1797525923,"balance_transaction":{"id":"txn_1","object":"balance_transaction","amount":1005,"currency":"usd","fee":69,"net":936,"exchange_rate":0.0301815,"type":"charge"}}}`

func TestStripeAmountConversionBetweenPlatformAndStripeMinorUnits(t *testing.T) {
	cases := []struct {
		currency string
		platform int64
		stripe   int64
	}{
		{"TWD", 333, 33300},
		{"TWD", 1, 100},
		{"USD", 1005, 1005},
		{"USD", 1, 1},
	}
	for _, c := range cases {
		got, err := toStripeMinor(c.currency, c.platform)
		if err != nil || got != c.stripe {
			t.Errorf("toStripeMinor(%s, %d) = %d, %v, want %d", c.currency, c.platform, got, err, c.stripe)
		}
		back, err := fromStripeEcho(c.currency, c.stripe)
		if err != nil || back != c.platform {
			t.Errorf("fromStripeEcho(%s, %d) = %d, %v, want %d", c.currency, c.stripe, back, err, c.platform)
		}
	}
}

func TestStripeAmountConversionRejectsWhatItCannotRepresent(t *testing.T) {
	if _, err := toStripeMinor("JPY", 100); !errors.Is(err, ErrPermanent) {
		t.Errorf("a currency outside the adapter table = %v, want a permanent error", err)
	}
	if _, err := toStripeMinor("", 100); !errors.Is(err, ErrPermanent) {
		t.Errorf("an empty currency = %v, want a permanent error", err)
	}
	if _, err := toStripeMinor("TWD", math.MaxInt64/50); !errors.Is(err, ErrPermanent) {
		t.Errorf("an overflowing amount = %v, want a permanent error", err)
	}
	if got, err := fromStripeEcho("TWD", 33350); err == nil {
		t.Errorf("33350 twd minor units is NT$333.50, which the platform cannot hold, got %d", got)
	}
	if _, err := fromStripeEcho("JPY", 100); err == nil {
		t.Error("a currency outside the adapter table must be a provider data error")
	}
}

func TestStripeUnsupportedCurrencyIsRefusedBeforeAnyRequest(t *testing.T) {
	rig := newStripeRig(t, fixed(loadFixture(t, "payment_intent_confirmed_expanded")))
	_, err := rig.adapter.CreatePayment(t.Context(), CreateInput{PaymentID: ids.New[ids.PaymentID](uuid.NewV4), OrderNos: []string{"o"}, Amount: 100, Currency: "JPY", TransferGroup: "g", IdempotencyKey: stripeTestAttemptID})
	if !errors.Is(err, ErrPermanent) || rig.count() != 0 {
		t.Fatalf("err %v after %d requests", err, rig.count())
	}
}

func TestStripeReadsTheSettlementFactsFromTheExpandedBalanceTransaction(t *testing.T) {
	rig := newStripeRig(t, fixed(rawBody(twdPaymentIntent)))
	snap, err := rig.adapter.GetPayment(t.Context(), "pi_twd")
	if err != nil {
		t.Fatal(err)
	}
	if snap.Amount != 333 || snap.Currency != "TWD" {
		t.Errorf("order side = %d %s, want 333 TWD", snap.Amount, snap.Currency)
	}
	want := Settlement{Currency: "USD", Amount: 1005, Fee: 69, ExchangeRate: "0.0301815"}
	if snap.Settlement == nil || *snap.Settlement != want {
		t.Errorf("settlement = %+v, want %+v", snap.Settlement, want)
	}
}

func TestStripeKeepsTheExchangeRateAsTheLiteralDigitsOfTheResponse(t *testing.T) {
	body := twdPaymentIntentWithRate("0.03019180")
	rig := newStripeRig(t, fixed(rawBody(body)))
	snap, err := rig.adapter.GetPayment(t.Context(), "pi_twd")
	if err != nil || snap.Settlement == nil || snap.Settlement.ExchangeRate != "0.03019180" {
		t.Fatalf("snapshot %+v err %v", snap, err)
	}
}

func twdPaymentIntentWithRate(rate string) string {
	return `{"id":"pi_twd","object":"payment_intent","status":"succeeded","amount":33300,"currency":"twd","client_secret":"cs",
"latest_charge":{"id":"ch_twd","object":"charge","created":1797525923,"balance_transaction":{"id":"txn_1","object":"balance_transaction","amount":1005,"currency":"usd","fee":69,"net":936,"exchange_rate":` + rate + `,"type":"charge"}}}`
}

func TestStripeAcceptsAnExchangeRateInExponentForm(t *testing.T) {
	for rate, plain := range map[string]string{"3.1e-05": "0.000031", "3.1E-5": "0.000031", "1e-3": "0.001", "1.5e2": "150", "12.5e1": "125", "2.5e0": "2.5"} {
		rig := newStripeRig(t, fixed(rawBody(twdPaymentIntentWithRate(rate))))
		snap, err := rig.adapter.GetPayment(t.Context(), "pi_twd")
		if err != nil || snap.State != StateSucceeded || snap.Settlement == nil || snap.SettlementErr != nil || snap.Settlement.ExchangeRate != plain {
			t.Errorf("rate %s: snapshot %+v err %v", rate, snap, err)
		}
		refunds := newStripeRig(t, fixed(rawBody(refundBody("succeeded", -335, rate))))
		rs, err := refunds.adapter.CreateRefund(t.Context(), RefundInput{Currency: "TWD", ExternalPaymentID: "pi_twd", Amount: 111, IdempotencyKey: stripeTestAttemptID})
		if err != nil || rs.State != RefundSucceeded || rs.Settlement == nil || rs.SettlementErr != nil || rs.Settlement.ExchangeRate != plain {
			t.Errorf("rate %s: refund %+v err %v", rate, rs, err)
		}
	}
}

func TestStripeHandsAnUnparseableExchangeRateToTheSettlementErrorPath(t *testing.T) {
	for _, rate := range []string{"-0.5", "0", "-1e-3", "0e5"} {
		rig := newStripeRig(t, fixed(rawBody(twdPaymentIntentWithRate(rate))))
		snap, err := rig.adapter.GetPayment(t.Context(), "pi_twd")
		if err != nil || snap.State != StateSucceeded || snap.Settlement != nil || snap.SettlementErr == nil {
			t.Errorf("rate %s: snapshot %+v err %v", rate, snap, err)
		}
		refunds := newStripeRig(t, fixed(rawBody(refundBody("succeeded", -335, rate))))
		rs, err := refunds.adapter.CreateRefund(t.Context(), RefundInput{Currency: "TWD", ExternalPaymentID: "pi_twd", Amount: 111, IdempotencyKey: stripeTestAttemptID})
		if err != nil || rs.State != RefundSucceeded || rs.Settlement != nil || rs.SettlementErr == nil {
			t.Errorf("rate %s: refund %+v err %v", rate, rs, err)
		}
	}
}

func TestAnExchangeRateThatIsNotAJSONNumberIsASettlementErrorNotAPanicOrAReadFailure(t *testing.T) {
	for _, rate := range []string{"abc", "1.2.3", ".5", "NaN", "1e999", "+1", "0x10", " 1"} {
		bt := &stripe.BalanceTransaction{ID: "txn", Currency: "USD", Amount: 100, Fee: 1, ExchangeRate: rate}
		if _, err := settlementOf(bt); err == nil {
			t.Errorf("settlement rate %q must be a settlement error", rate)
		}
		refund := &stripe.BalanceTransaction{ID: "txn", Currency: "USD", Amount: -100, ExchangeRate: rate}
		if _, err := refundSettlementOf(refund); err == nil {
			t.Errorf("refund rate %q must be a settlement error", rate)
		}
	}
}

func TestStripeSettlementFactsAreAbsentUntilTheBalanceTransactionIsExpandedAndFilled(t *testing.T) {
	unfilled := `{"id":"pi_twd","object":"payment_intent","status":"succeeded","amount":33300,"currency":"twd","client_secret":"cs",
"latest_charge":{"id":"ch_twd","object":"charge","created":1797525923,"balance_transaction":null}}`
	rig := newStripeRig(t, fixed(rawBody(unfilled)))
	snap, err := rig.adapter.GetPayment(t.Context(), "pi_twd")
	if err != nil || snap.Settlement != nil || snap.State != StateSucceeded {
		t.Fatalf("snapshot %+v err %v", snap, err)
	}
	idOnly := `{"id":"pi_twd","object":"payment_intent","status":"succeeded","amount":33300,"currency":"twd","client_secret":"cs",
"latest_charge":{"id":"ch_twd","object":"charge","created":1797525923,"balance_transaction":"txn_1"}}`
	rig = newStripeRig(t, fixed(rawBody(idOnly)))
	if snap, err = rig.adapter.GetPayment(t.Context(), "pi_twd"); err != nil || snap.Settlement != nil {
		t.Fatalf("snapshot %+v err %v", snap, err)
	}
}

func refundBody(status string, btAmount int64, rate string) string {
	return `{"id":"re_x","object":"refund","status":"` + status + `","amount":11100,"currency":"twd","balance_transaction":{"id":"txn_r","object":"balance_transaction","amount":` +
		jsonInt(btAmount) + `,"currency":"usd","fee":0,"exchange_rate":` + rate + `,"type":"refund"}}`
}

func jsonInt(v int64) string { return strconv.FormatInt(v, 10) }

func TestStripeRefundSnapshotCarriesTheSettlementAmountAsAPositiveDeduction(t *testing.T) {
	for _, status := range []string{"succeeded", "pending"} {
		rig := newStripeRig(t, fixed(rawBody(refundBody(status, -335, "0.0301815"))))
		snap, err := rig.adapter.CreateRefund(t.Context(), RefundInput{Currency: "TWD", ExternalPaymentID: "pi_twd", Amount: 111, IdempotencyKey: stripeTestAttemptID})
		if err != nil {
			t.Fatal(err)
		}
		req := rig.last(t)
		if req.Form.Get("amount") != "11100" || req.Form.Get("expand[0]") != "balance_transaction" {
			t.Errorf("refund form = %v", req.Form)
		}
		want := RefundSettlement{Currency: "USD", Amount: 335, ExchangeRate: "0.0301815"}
		if snap.Amount != 111 || snap.Currency != "TWD" || snap.Settlement == nil || *snap.Settlement != want {
			t.Errorf("%s refund = %+v settlement %+v, want %+v", status, snap, snap.Settlement, want)
		}
	}
}

func TestStripeRefundWithAPositiveBalanceTransactionIsAProviderDataError(t *testing.T) {
	rig := newStripeRig(t, fixed(rawBody(refundBody("succeeded", 335, "0.0301815"))))
	snap, err := rig.adapter.GetRefund(t.Context(), "re_x")
	if err != nil || snap.Settlement != nil || snap.SettlementErr == nil || snap.State != RefundSucceeded {
		t.Fatalf("a refund that adds to the balance must keep the snapshot without settlement facts: %+v, %v", snap, err)
	}
}

func TestStripeUnusableSettlementFactsKeepTheSnapshotAndCarryTheError(t *testing.T) {
	body := strings.Replace(twdPaymentIntentWithRate("0.0301815"), `"currency":"usd"`, `"currency":"jpy"`, 1)
	rig := newStripeRig(t, fixed(rawBody(body)))
	snap, err := rig.adapter.GetPayment(t.Context(), "pi_twd")
	if err != nil || snap.State != StateSucceeded || snap.Amount != 333 || snap.Settlement != nil || snap.SettlementErr == nil {
		t.Fatalf("snapshot %+v err %v", snap, err)
	}
}

func TestStripeFailedRefundKeepsThePendingDeductionFacts(t *testing.T) {
	rig := newStripeRig(t, fixed(rawBody(refundBody("failed", -335, "0.0301815"))))
	snap, err := rig.adapter.GetRefund(t.Context(), "re_x")
	if err != nil || snap.State != RefundFailed || snap.Settlement == nil || snap.Settlement.Amount != 335 {
		t.Fatalf("snapshot %+v err %v", snap, err)
	}
}

func TestStripeTransferAndReversalAreSentAndReadInTheSettlementCurrency(t *testing.T) {
	transfer := `{"id":"tr_x","object":"transfer","amount":670,"amount_reversed":335,"currency":"usd"}`
	rig := newStripeRig(t, fixed(rawBody(transfer)))
	ts, err := rig.adapter.CreateTransfer(t.Context(), TransferInput{Currency: "USD", Amount: 670, SourceChargeID: "ch", DestinationAccountID: "acct", TransferGroup: "g", IdempotencyKey: stripeTestAttemptID})
	if err != nil {
		t.Fatal(err)
	}
	req := rig.last(t)
	if req.Form.Get("amount") != "670" || req.Form.Get("currency") != "usd" {
		t.Errorf("transfer form = %v", req.Form)
	}
	if ts.Amount != 670 || ts.ReversedAmount != 335 || ts.Currency != "USD" {
		t.Errorf("transfer snapshot = %+v", ts)
	}
	reversal := `{"id":"trr_x","object":"transfer_reversal","amount":335,"currency":"usd"}`
	rig = newStripeRig(t, fixed(rawBody(reversal)))
	rs, err := rig.adapter.ReverseTransfer(t.Context(), ReversalInput{Currency: "USD", ExternalTransferID: "tr_x", Amount: 335, IdempotencyKey: stripeTestAttemptID})
	if err != nil || rs.Amount != 335 || rs.Currency != "USD" || rig.last(t).Form.Get("amount") != "335" {
		t.Fatalf("reversal %+v err %v form %v", rs, err, rig.last(t).Form)
	}
}

func TestStripeAmountTooSmallIsAPermanentErrorWithItsOwnIdentity(t *testing.T) {
	body := `{"error":{"type":"invalid_request_error","code":"amount_too_small","message":"Amount must convert to at least 50 cents. $10.00 TWD converts to approximately $0.30 USD."}}`
	rig := newStripeRig(t, fixed(fixture{Status: http.StatusBadRequest, Body: json.RawMessage(body)}))
	_, err := rig.adapter.CreatePayment(t.Context(), CreateInput{PaymentID: ids.New[ids.PaymentID](uuid.NewV4), OrderNos: []string{"o"}, Amount: 10, Currency: "TWD", TransferGroup: "g", IdempotencyKey: stripeTestAttemptID})
	if !errors.Is(err, ErrAmountTooSmall) || !errors.Is(err, ErrPermanent) {
		t.Fatalf("err = %v, want amount-too-small and permanent", err)
	}
	other := `{"error":{"type":"invalid_request_error","code":"parameter_invalid_integer","message":"bad"}}`
	rig = newStripeRig(t, fixed(fixture{Status: http.StatusBadRequest, Body: json.RawMessage(other)}))
	_, err = rig.adapter.CreatePayment(t.Context(), CreateInput{PaymentID: ids.New[ids.PaymentID](uuid.NewV4), OrderNos: []string{"o"}, Amount: 10, Currency: "TWD", TransferGroup: "g", IdempotencyKey: stripeTestAttemptID})
	if errors.Is(err, ErrAmountTooSmall) || !errors.Is(err, ErrPermanent) {
		t.Fatalf("another 4xx = %v, want permanent but not amount-too-small", err)
	}
}

func TestStripeChargeEventsRouteToTheirPaymentIntent(t *testing.T) {
	payload := map[string]any{
		"id": "evt_charge", "type": "charge.updated",
		"data": map[string]any{"object": map[string]any{"id": "ch_twd", "object": "charge", "payment_intent": "pi_twd", "balance_transaction": "txn_1"}},
	}
	rig := newStripeRig(t, func(http.ResponseWriter, recordedRequest) {})
	header, body := signedPaymentEvent(t, stripeTestWebhook, payload)
	ev, err := rig.adapter.ParseEvent(header, body)
	if err != nil || ev.Kind != EventPayment || ev.ObjectID != "pi_twd" || ev.ID != "evt_charge" {
		t.Fatalf("event %+v err %v", ev, err)
	}
	delete(payload["data"].(map[string]any)["object"].(map[string]any), "payment_intent")
	header, body = signedPaymentEvent(t, stripeTestWebhook, payload)
	if _, err := rig.adapter.ParseEvent(header, body); !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("a charge event without a payment intent = %v, want an invalid event", err)
	}
}

func TestStripeFindPaymentReadsTheExchangeRateFromTheListItemsOwnResponse(t *testing.T) {
	var item map[string]any
	if err := json.Unmarshal([]byte(twdPaymentIntent), &item); err != nil {
		t.Fatal(err)
	}
	rig := newStripeRig(t, func(w http.ResponseWriter, req recordedRequest) {
		w.Header().Set("Content-Type", "application/json")
		if req.Path != "/v1/payment_intents" {
			t.Errorf("列表之外不該再讀 %s", req.Path)
		}
		_, _ = w.Write(listBody(t, false, withMeta(item, stripeTestAttemptID)))
	})
	snap, found, err := rig.adapter.FindPayment(t.Context(), stripeTestAttemptID, stripeTestCreatedAfter)
	if err != nil || !found || snap.Settlement == nil || snap.Settlement.ExchangeRate != "0.0301815" {
		t.Fatalf("snapshot %+v found %v err %v", snap, found, err)
	}
}

func TestSettlementAmountsAreConvertedToBookingUnitsWithoutRejectingWhatIsRepresentable(t *testing.T) {
	cases := []struct {
		name   string
		amount int64
		e      exponents
		want   int64
	}{
		{"usd keeps cents", 1005, exponents{stripe: 2, booking: 2}, 1005},
		{"isk is represented with two decimals", 150000, exponents{stripe: 2, booking: 0}, 1500},
		{"a finer booking unit multiplies", 1005, exponents{stripe: 2, booking: 3}, 10050},
		{"negative stays negative", -1005, exponents{stripe: 2, booking: 3}, -10050},
	}
	for _, c := range cases {
		got, err := convertSettlement(c.amount, c.e)
		if err != nil || got != c.want {
			t.Errorf("%s: convertSettlement(%d, %+v) = %d, %v, want %d", c.name, c.amount, c.e, got, err, c.want)
		}
	}
	if _, err := convertSettlement(150050, exponents{stripe: 2, booking: 0}); err == nil {
		t.Error("a remainder means the currency table is wrong and must surface as an error, never be rounded away")
	}
	if _, err := convertSettlement(math.MaxInt64/5, exponents{stripe: 2, booking: 3}); err == nil {
		t.Error("an overflowing conversion must be an error")
	}
}

func TestSettlementAmountInAnotherCurrencyIsConvertedByThePlatformTables(t *testing.T) {
	got, err := settlementMinor("TWD", 33300)
	if err != nil || got != 333 {
		t.Fatalf("settlementMinor(TWD) = %d, %v", got, err)
	}
	if _, err := settlementMinor("ISK", 150000); err == nil {
		t.Fatal("ISK has no booking need and is not in the booking table")
	}
	if _, err := settlementMinor("EUR", 100); err == nil {
		t.Fatal("a currency outside the booking table is not bookable")
	}
}

func TestTheStartupCheckFailsWhenAStripeAmountDoesNotConvertToBookingUnitsByWholeFactors(t *testing.T) {
	if err := checkExponents(); err != nil {
		t.Fatalf("the shipped tables must pass: %v", err)
	}
	saved := exponentsOf
	defer func() { exponentsOf = saved }()
	exponentsOf = func(currency string) (exponents, error) {
		if currency == "USD" {
			return exponents{stripe: 2, booking: 3}, nil
		}
		return saved(currency)
	}
	if err := checkExponents(); err == nil {
		t.Fatal("a booking exponent finer than Stripe's must stop the start")
	}
	client, err := stripe.New(stripe.Config{Logger: slog.New(slog.DiscardHandler), BaseURL: "http://127.0.0.1:1", SecretKey: stripeTestKey, WebhookSecret: stripeTestWebhook, AccountNamespace: "unit"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewStripe(client); err == nil {
		t.Fatal("NewStripe must refuse to start with a bad table")
	}
}

func TestTheStartupChecksBothDirectionsOfTheConversion(t *testing.T) {
	savedExponents, savedSettlement, savedBooking := exponentsOf, settlementCurrencies, bookingCurrencies
	defer func() {
		exponentsOf, settlementCurrencies, bookingCurrencies = savedExponents, savedSettlement, savedBooking
	}()
	table := map[string]exponents{"AAA": {stripe: 2, booking: 0}, "BBB": {stripe: 2, booking: 2}, "CCC": {stripe: 0, booking: 2}}
	exponentsOf = func(currency string) (exponents, error) {
		e, ok := table[currency]
		if !ok {
			return exponents{}, errors.New("unknown")
		}
		return e, nil
	}
	cases := []struct {
		name       string
		booking    []string
		settlement []string
		ok         bool
	}{
		{"order currency with stripe finer than booking is fine outbound", []string{"AAA"}, []string{"BBB"}, true},
		{"settlement currency with equal decimals is fine", []string{"BBB"}, []string{"BBB"}, true},
		{"settlement currency with stripe finer than booking leaves remainders inbound", []string{"AAA"}, []string{"AAA"}, false},
		{"booking finer than stripe fails outbound", []string{"CCC"}, []string{"BBB"}, false},
		{"settlement currency missing from the tables", []string{"BBB"}, []string{"ZZZ"}, false},
	}
	for _, c := range cases {
		bookingCurrencies = func() []string { return c.booking }
		settlementCurrencies = c.settlement
		if err := checkExponents(); (err == nil) != c.ok {
			t.Errorf("%s: err = %v", c.name, err)
		}
	}
	exponentsOf, settlementCurrencies, bookingCurrencies = savedExponents, savedSettlement, savedBooking
	if err := checkExponents(); err != nil {
		t.Fatalf("the shipped tables must pass: %v", err)
	}
}

func TestTheShippedTablesConvertEveryBookingCurrencyByAWholeFactor(t *testing.T) {
	for _, currency := range bookingCurrencies() {
		e, err := exponentsOf(currency)
		if err != nil {
			t.Fatalf("%s: %v", currency, err)
		}
		if e.stripe < e.booking {
			t.Errorf("%s: stripe %d < booking %d", currency, e.stripe, e.booking)
		}
	}
}

func TestOnlyIskAndUgxDifferFromIsoInStripeRepresentation(t *testing.T) {
	for currency, iso := range map[string]int{"ISK": 0, "UGX": 0, "TWD": 2, "USD": 2, "JPY": 0} {
		_, special := stripeExponentExceptions[currency]
		if got := stripeExponent(currency, iso); (got != iso) != special {
			t.Errorf("%s: stripe %d iso %d special=%v", currency, got, iso, special)
		}
	}
	if stripeExponent("ISK", 0) != 2 || stripeExponent("UGX", 0) != 2 {
		t.Fatal("ISK and UGX are two-decimal on Stripe")
	}
	if len(stripeExponentExceptions) != 2 {
		t.Fatalf("exceptions = %v, want exactly ISK and UGX", stripeExponentExceptions)
	}
}
