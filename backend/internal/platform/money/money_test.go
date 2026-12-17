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

func TestToProtoRejectsCurrenciesOutsideTheTable(t *testing.T) {
	for _, c := range []string{"", "USD", "twd", "TWD "} {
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
		if !Supported(cur) {
			t.Fatalf("region %s maps to %s which is not in the table", region, cur)
		}
	}
	if c, ok := CurrencyForRegion("TW"); !ok || c != "TWD" {
		t.Fatalf("TW = %q %v", c, ok)
	}
	if _, ok := CurrencyForRegion("US"); ok {
		t.Fatal("US must not resolve")
	}
}

func TestTwoDecimalCurrencyConversion(t *testing.T) {
	saved := decimals
	decimals = map[string]int{"TWD": 0, "USD": 2}
	defer func() { decimals = saved }()
	m, err := ToProto("USD", 1250)
	if err != nil || m.GetUnits() != 12 || m.GetNanos() != 500_000_000 {
		t.Fatalf("ToProto = %v %v", m, err)
	}
	cur, minor, err := FromProto(m)
	if err != nil || cur != "USD" || minor != 1250 {
		t.Fatalf("FromProto = %q %d %v", cur, minor, err)
	}
	if _, _, err := FromProto(&moneypb.Money{CurrencyCode: "USD", Units: 1, Nanos: 5_000_000}); !errors.Is(err, ErrFractionTooFine) {
		t.Fatalf("fine nanos error = %v", err)
	}
	n, _ := ToProto("USD", -1250)
	if n.GetUnits() != -12 || n.GetNanos() != -500_000_000 {
		t.Fatalf("negative = %v", n)
	}
	if _, _, err := FromProto(&moneypb.Money{CurrencyCode: "USD", Units: math.MaxInt64}); !errors.Is(err, ErrOutOfRange) {
		t.Fatalf("overflow error = %v", err)
	}
}
