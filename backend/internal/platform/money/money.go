package money

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"

	moneypb "google.golang.org/genproto/googleapis/type/money"
)

var (
	ErrNil                 = errors.New("money: nil amount")
	ErrUnsupportedCurrency = errors.New("money: currency is not in the platform currency table")
	ErrFractionTooFine     = errors.New("money: nanos finer than the currency's minor unit")
	ErrSignMismatch        = errors.New("money: units and nanos have different signs")
	ErrNanosOutOfRange     = errors.New("money: nanos must be within (-1e9, 1e9)")
	ErrOutOfRange          = errors.New("money: amount does not fit in int64 minor units")
)

const nanosPerUnit = 1_000_000_000

const DefaultBuyerRegion = "TW"

type currencyExponents struct {
	iso     int
	booking int
}

var currencies = map[string]currencyExponents{
	"TWD": {iso: 2, booking: 0},
	"USD": {iso: 2, booking: 2},
}

var accepted = map[string]struct{}{
	"TWD": {},
}

var regionCurrency = map[string]string{
	"TW": "TWD",
}

func Codes() []string {
	out := make([]string, 0, len(accepted))
	for code := range accepted {
		out = append(out, code)
	}
	slices.Sort(out)
	return out
}

func Accepted(currency string) bool {
	_, ok := accepted[currency]
	return ok
}

func CurrencyForRegion(region string) (string, bool) {
	c, ok := regionCurrency[region]
	return c, ok
}

func BookingExponent(currency string) (int, error) {
	c, ok := currencies[currency]
	if !ok {
		return 0, fmt.Errorf("%w: %q", ErrUnsupportedCurrency, currency)
	}
	return c.booking, nil
}

func ISOExponent(currency string) (int, error) {
	c, ok := currencies[currency]
	if !ok {
		return 0, fmt.Errorf("%w: %q", ErrUnsupportedCurrency, currency)
	}
	return c.iso, nil
}

func BookingCodes() []string {
	out := make([]string, 0, len(currencies))
	for code := range currencies {
		out = append(out, code)
	}
	slices.Sort(out)
	return out
}

func pow10(n int) int64 {
	v := int64(1)
	for range n {
		v *= 10
	}
	return v
}

func ToProto(currency string, minor int64) (*moneypb.Money, error) {
	d, err := BookingExponent(currency)
	if err != nil {
		return nil, err
	}
	scale := pow10(d)
	return &moneypb.Money{
		CurrencyCode: currency,
		Units:        minor / scale,
		Nanos:        int32(minor % scale * (nanosPerUnit / scale)), //nolint:gosec
	}, nil
}

func FromProto(m *moneypb.Money) (string, int64, error) {
	if m == nil {
		return "", 0, ErrNil
	}
	if !Accepted(m.GetCurrencyCode()) {
		return "", 0, fmt.Errorf("%w: %q", ErrUnsupportedCurrency, m.GetCurrencyCode())
	}
	d, err := BookingExponent(m.GetCurrencyCode())
	if err != nil {
		return "", 0, err
	}
	units, nanos := m.GetUnits(), int64(m.GetNanos())
	if nanos >= nanosPerUnit || nanos <= -nanosPerUnit {
		return "", 0, ErrNanosOutOfRange
	}
	if (units < 0 && nanos > 0) || (units > 0 && nanos < 0) {
		return "", 0, ErrSignMismatch
	}
	scale := pow10(d)
	step := nanosPerUnit / scale
	if nanos%step != 0 {
		return "", 0, ErrFractionTooFine
	}
	if units > math.MaxInt64/scale || units < math.MinInt64/scale {
		return "", 0, ErrOutOfRange
	}
	base := units * scale
	frac := nanos / step
	if (frac > 0 && base > math.MaxInt64-frac) || (frac < 0 && base < math.MinInt64-frac) {
		return "", 0, ErrOutOfRange
	}
	return m.GetCurrencyCode(), base + frac, nil
}

func Format(currency string, minor int64) (string, error) {
	d, err := BookingExponent(currency)
	if err != nil {
		return "", err
	}
	if minor < 0 {
		return "", ErrOutOfRange
	}
	scale := pow10(d)
	out := strconv.FormatInt(minor/scale, 10)
	for i := len(out) - 3; i > 0; i -= 3 {
		out = out[:i] + "," + out[i:]
	}
	if d > 0 {
		out += "." + strconv.FormatInt(scale+minor%scale, 10)[1:]
	}
	if currency == "TWD" {
		return "NT$" + out, nil
	}
	return currency + " " + out, nil
}
