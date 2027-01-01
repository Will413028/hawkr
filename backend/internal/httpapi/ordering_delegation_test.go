package httpapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1/orderingv1connect"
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
		orderingv1connect.OrderingAppServiceListSellerOrdersProcedure,
		orderingv1connect.OrderingAppServiceGetSellerOrderProcedure,
		orderingv1connect.OrderingAppServiceGetSellerOrderStatusCountsProcedure,
		orderingv1connect.OrderingAppServiceRevealRecipientContactProcedure,
		orderingv1connect.OrderingAppServiceShipOrderProcedure,
		orderingv1connect.OrderingAppServiceCancelSellerOrderProcedure,
		orderingv1connect.OrderingAppServiceRefundSellerOrderProcedure,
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
		orderingv1connect.OrderingAppServicePreviewCheckoutProcedure,
		orderingv1connect.OrderingAppServiceConfirmCheckoutProcedure,
		orderingv1connect.OrderingAppServiceConfirmReceiptProcedure,
		orderingv1connect.OrderingAppServiceCancelOrderProcedure,
		orderingv1connect.OrderingAppServiceListOrdersProcedure,
		orderingv1connect.OrderingAppServiceGetOrderProcedure,
		orderingv1connect.OrderingAppServiceGetOrderStatusCountsProcedure,
	} {
		if slices.Contains(delegable, p) {
			t.Errorf("%s must not be delegable", p)
		}
	}
}
