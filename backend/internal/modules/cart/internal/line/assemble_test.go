package line

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/model"
)

func opts(fees ...int64) []model.ShippingOption {
	out := make([]model.ShippingOption, len(fees))
	for i, f := range fees {
		out[i] = model.ShippingOption{Handle: string(rune('a' + i)), Fee: f}
	}
	return out
}

func TestChooseDefaultsToTheCheapestOption(t *testing.T) {
	if i, changed := choose(opts(500, 60, 90), "", false); i != 1 || changed {
		t.Fatalf("i=%d changed=%v", i, changed)
	}
}

func TestChooseKeepsAValidStoredSelection(t *testing.T) {
	if i, changed := choose(opts(500, 60, 90), "c", true); i != 2 || changed {
		t.Fatalf("i=%d changed=%v", i, changed)
	}
}

func TestChooseFallsBackToTheCheapestAndFlagsAnInvalidSelection(t *testing.T) {
	if i, changed := choose(opts(500, 60, 90), "gone", true); i != 1 || !changed {
		t.Fatalf("i=%d changed=%v", i, changed)
	}
}

func TestChooseBreaksTiesWithTheFirstOption(t *testing.T) {
	if i, _ := choose(opts(60, 60), "", false); i != 0 {
		t.Fatalf("i=%d", i)
	}
}
