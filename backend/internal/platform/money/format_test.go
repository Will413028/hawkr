package money

import (
	"errors"
	"testing"
)

func TestFormatUsesEachCurrencysMinorUnits(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		currency string
		minor    int64
		want     string
	}{
		{"TWD", 0, "NT$0"},
		{"TWD", 1234567, "NT$1,234,567"},
		{"USD", 5, "USD 0.05"},
		{"USD", 123456, "USD 1,234.56"},
	} {
		if got, err := Format(tc.currency, tc.minor); err != nil || got != tc.want {
			t.Errorf("Format(%s, %d) = %q, %v, want %q", tc.currency, tc.minor, got, err, tc.want)
		}
	}
	if _, err := Format("XXX", 1); !errors.Is(err, ErrUnsupportedCurrency) {
		t.Errorf("unknown currency err = %v", err)
	}
	if _, err := Format("TWD", -1); !errors.Is(err, ErrOutOfRange) {
		t.Errorf("negative err = %v", err)
	}
}
