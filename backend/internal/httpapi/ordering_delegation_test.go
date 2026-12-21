package httpapi

import (
	"strings"
	"testing"
)

func TestOrderingProceduresAreNeverDelegable(t *testing.T) {
	t.Parallel()
	for _, p := range delegableProcedures() {
		if strings.HasPrefix(p, "/hawkr.ordering.") {
			t.Errorf("%s must not be delegable: delegation capabilities refuse fulfillment, refund and payment", p)
		}
	}
}
