package rfq

import (
	"math"
	"testing"
)

func TestValidRange(t *testing.T) {
	for _, tc := range []struct {
		lower, upper int64
		want         bool
	}{
		{1, 1, true}, {100, 200, true}, {0, 10, false}, {10, 0, false}, {-1, 5, false}, {5, -1, false}, {201, 200, false},
	} {
		if got := ValidRange(tc.lower, tc.upper); got != tc.want {
			t.Errorf("ValidRange(%d, %d) = %v", tc.lower, tc.upper, got)
		}
	}
}

func TestTotalMultipliesTheUnitPriceByTheQuantity(t *testing.T) {
	lo, up, ok := Total(100, 200, 3)
	if !ok || lo != 300 || up != 600 {
		t.Errorf("Total = %d %d %v，要 300 600", lo, up, ok)
	}
}

func TestTotalReportsOverflow(t *testing.T) {
	if _, _, ok := Total(math.MaxInt64, math.MaxInt64, 2); ok {
		t.Error("乘法溢位要回 ok=false")
	}
	if _, _, ok := Total(1, math.MaxInt64, 2); ok {
		t.Error("只有上界溢位也要回 ok=false")
	}
	if _, _, ok := Total(math.MaxInt64/2, 5, 1); !ok {
		t.Error("沒溢位的上界不能被擋")
	}
}
