package money

import (
	"errors"
	"math"
	"testing"

	moneypb "google.golang.org/genproto/googleapis/type/money"
)

func TestRoundTripKeepsCurrencyAndMinorUnits(t *testing.T) {
	for _, minor := range []int64{0, 1, 59, 1000, 123456789, math.MaxInt64, -5, math.MinInt64} {
		m, err := ToProto("TWD", minor)
		if err != nil {
			t.Fatalf("ToProto(%d): %v", minor, err)
		}
		if m.GetCurrencyCode() != "TWD" || m.GetUnits() != minor || m.GetNanos() != 0 {
			t.Fatalf("ToProto(%d) = %v", minor, m)
		}
		cur, got, err := FromProto(m)
		if err != nil || cur != "TWD" || got != minor {
			t.Fatalf("FromProto(%v) = %q %d %v, want TWD %d", m, cur, got, err, minor)
		}
	}
}

func TestToProtoRejectsCurrenciesOutsideTheBookingTable(t *testing.T) {
	for _, c := range []string{"", "JPY", "twd", "TWD "} {
		if _, err := ToProto(c, 1); !errors.Is(err, ErrUnsupportedCurrency) {
			t.Fatalf("ToProto(%q) error = %v", c, err)
		}
	}
}

func TestFromProtoRejects(t *testing.T) {
	cases := []struct {
		name string
		in   *moneypb.Money
		want error
	}{
		{"nil", nil, ErrNil},
		{"empty currency", &moneypb.Money{Units: 1}, ErrUnsupportedCurrency},
		{"unknown currency", &moneypb.Money{CurrencyCode: "USD", Units: 1}, ErrUnsupportedCurrency},
		{"lowercase currency", &moneypb.Money{CurrencyCode: "twd", Units: 1}, ErrUnsupportedCurrency},
		{"nanos beyond decimals", &moneypb.Money{CurrencyCode: "TWD", Units: 1, Nanos: 1}, ErrFractionTooFine},
		{"half unit", &moneypb.Money{CurrencyCode: "TWD", Units: 1, Nanos: 500_000_000}, ErrFractionTooFine},
		{"negative nanos only", &moneypb.Money{CurrencyCode: "TWD", Nanos: -1}, ErrFractionTooFine},
		{"nanos of a whole unit", &moneypb.Money{CurrencyCode: "TWD", Units: 1, Nanos: 1_000_000_000}, ErrNanosOutOfRange},
		{"nanos of several units", &moneypb.Money{CurrencyCode: "TWD", Units: 0, Nanos: 2_000_000_000}, ErrNanosOutOfRange},
		{"negative nanos of a whole unit", &moneypb.Money{CurrencyCode: "TWD", Units: -1, Nanos: -1_000_000_000}, ErrNanosOutOfRange},
		{"positive units negative nanos", &moneypb.Money{CurrencyCode: "TWD", Units: 1, Nanos: -500_000_000}, ErrSignMismatch},
		{"negative units positive nanos", &moneypb.Money{CurrencyCode: "TWD", Units: -1, Nanos: 500_000_000}, ErrSignMismatch},
	}
	for _, c := range cases {
		if _, _, err := FromProto(c.in); !errors.Is(err, c.want) {
			t.Errorf("%s: error = %v, want %v", c.name, err, c.want)
		}
	}
}

func TestFromProtoAcceptsZeroAndNegativeUnits(t *testing.T) {
	for _, units := range []int64{0, -7} {
		_, got, err := FromProto(&moneypb.Money{CurrencyCode: "TWD", Units: units})
		if err != nil || got != units {
			t.Fatalf("units %d: got %d %v", units, got, err)
		}
	}
}

func TestEveryRegionCurrencyIsInTheTable(t *testing.T) {
	for region, cur := range regionCurrency {
		if !Accepted(cur) {
			t.Fatalf("region %s maps to %s which is not accepted", region, cur)
		}
	}
	if c, ok := CurrencyForRegion("TW"); !ok || c != "TWD" {
		t.Fatalf("TW = %q %v", c, ok)
	}
	if _, ok := CurrencyForRegion("US"); ok {
		t.Fatal("US must not resolve")
	}
}

func TestDefaultBuyerRegionResolvesToAnAcceptedCurrency(t *testing.T) {
	c, ok := CurrencyForRegion(DefaultBuyerRegion)
	if !ok || !Accepted(c) {
		t.Fatalf("DefaultBuyerRegion %q = %q %v", DefaultBuyerRegion, c, ok)
	}
}

func TestBookingExponentIsThePlatformChoiceNotTheIsoOne(t *testing.T) {
	for currency, want := range map[string]int{"TWD": 0, "USD": 2} {
		if got, err := BookingExponent(currency); err != nil || got != want {
			t.Fatalf("BookingExponent(%s) = %d, %v, want %d", currency, got, err, want)
		}
	}
	if _, err := BookingExponent("JPY"); !errors.Is(err, ErrUnsupportedCurrency) {
		t.Fatalf("JPY error = %v", err)
	}
}

func TestAcceptedIsTheInboundListAndSmallerThanTheBookingTable(t *testing.T) {
	if !Accepted("TWD") || Accepted("USD") || Accepted("twd") || Accepted("") {
		t.Fatal("only TWD is accepted today")
	}
	for _, c := range Codes() {
		if _, err := BookingExponent(c); err != nil {
			t.Fatalf("accepted %s has no booking exponent", c)
		}
	}
	if _, _, err := FromProto(&moneypb.Money{CurrencyCode: "USD", Units: 1}); !errors.Is(err, ErrUnsupportedCurrency) {
		t.Fatalf("inbound USD error = %v", err)
	}
}

func TestTwoDecimalCurrencyConversionOutbound(t *testing.T) {
	m, err := ToProto("USD", 1250)
	if err != nil || m.GetUnits() != 12 || m.GetNanos() != 500_000_000 {
		t.Fatalf("ToProto = %v %v", m, err)
	}
	n, _ := ToProto("USD", -1250)
	if n.GetUnits() != -12 || n.GetNanos() != -500_000_000 {
		t.Fatalf("negative = %v", n)
	}
}

func TestTwoDecimalCurrencyConversionInbound(t *testing.T) {
	saved := accepted
	accepted = map[string]struct{}{"TWD": {}, "USD": {}}
	defer func() { accepted = saved }()
	m, err := ToProto("USD", 1250)
	if err != nil {
		t.Fatal(err)
	}
	cur, minor, err := FromProto(m)
	if err != nil || cur != "USD" || minor != 1250 {
		t.Fatalf("FromProto = %q %d %v", cur, minor, err)
	}
	if _, _, err := FromProto(&moneypb.Money{CurrencyCode: "USD", Units: 1, Nanos: 5_000_000}); !errors.Is(err, ErrFractionTooFine) {
		t.Fatalf("fine nanos error = %v", err)
	}
	if _, _, err := FromProto(&moneypb.Money{CurrencyCode: "USD", Units: math.MaxInt64}); !errors.Is(err, ErrOutOfRange) {
		t.Fatalf("overflow error = %v", err)
	}
}

func TestISOExponentIsKeptApartFromTheBookingExponent(t *testing.T) {
	iso, err := ISOExponent("TWD")
	if err != nil || iso != 2 {
		t.Fatalf("ISOExponent(TWD) = %d, %v, want 2", iso, err)
	}
	if booking, _ := BookingExponent("TWD"); booking == iso {
		t.Fatal("TWD is booked in whole dollars while ISO 4217 has two decimals")
	}
	if _, err := ISOExponent("JPY"); !errors.Is(err, ErrUnsupportedCurrency) {
		t.Fatalf("JPY error = %v", err)
	}
	if got := BookingCodes(); len(got) != 2 {
		t.Fatalf("BookingCodes = %v", got)
	}
}
