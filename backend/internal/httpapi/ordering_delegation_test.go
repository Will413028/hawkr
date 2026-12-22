package httpapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1alpha1/orderingv1alpha1connect"
)

func TestOnlyTheSellerOrderReadsAreDelegable(t *testing.T) {
	t.Parallel()
	var got []string
	for _, p := range delegableProcedures() {
		if strings.HasPrefix(p, "/hawkr.ordering.") {
			got = append(got, p)
		}
	}
	want := []string{
		orderingv1alpha1connect.OrderingAppServiceListSellerOrdersProcedure,
		orderingv1alpha1connect.OrderingAppServiceGetSellerOrderProcedure,
		orderingv1alpha1connect.OrderingAppServiceGetSellerOrderStatusCountsProcedure,
		orderingv1alpha1connect.OrderingAppServiceRevealRecipientContactProcedure,
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("delegable ordering procedures = %v, want %v", got, want)
	}
}
