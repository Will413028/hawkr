package httpapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1alpha1/orderingv1alpha1connect"
)

func TestOnlyTheSellerOrderReadsShippingCancellationAndRefundAreDelegable(t *testing.T) {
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
		orderingv1alpha1connect.OrderingAppServiceShipOrderProcedure,
		orderingv1alpha1connect.OrderingAppServiceCancelSellerOrderProcedure,
		orderingv1alpha1connect.OrderingAppServiceRefundSellerOrderProcedure,
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("delegable ordering procedures = %v, want %v", got, want)
	}
}

func TestBuyerAndAfterSaleOrderingMethodsStayNotDelegable(t *testing.T) {
	t.Parallel()
	delegable := delegableProcedures()
	for _, p := range []string{
		orderingv1alpha1connect.OrderingAppServicePreviewCheckoutProcedure,
		orderingv1alpha1connect.OrderingAppServiceConfirmCheckoutProcedure,
		orderingv1alpha1connect.OrderingAppServiceConfirmReceiptProcedure,
		orderingv1alpha1connect.OrderingAppServiceCancelOrderProcedure,
		orderingv1alpha1connect.OrderingAppServiceListOrdersProcedure,
		orderingv1alpha1connect.OrderingAppServiceGetOrderProcedure,
		orderingv1alpha1connect.OrderingAppServiceGetOrderStatusCountsProcedure,
	} {
		if slices.Contains(delegable, p) {
			t.Errorf("%s must not be delegable", p)
		}
	}
}
