package ordering

import (
	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1alpha1/orderingv1alpha1connect"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
)

func orderMethod(action moddelegation.AuditAction) moddelegation.DelegatedMethod {
	return moddelegation.DelegatedMethod{Capability: moddelegation.CapabilityOrdersRead, Action: action, Resource: moddelegation.ResourceOrder}
}

const reasonBuyer = "buyer method: a delegated operator acts for a store, never for a buyer"

var DelegatedDeclaration = httpdelegation.Declaration{
	Service: pb.File_hawkr_ordering_v1alpha1_ordering_proto.Services().ByName("OrderingAppService"),
	Methods: map[string]moddelegation.DelegatedMethod{
		orderingv1alpha1connect.OrderingAppServiceListSellerOrdersProcedure:           orderMethod(moddelegation.AuditOrderRead),
		orderingv1alpha1connect.OrderingAppServiceGetSellerOrderProcedure:             orderMethod(moddelegation.AuditOrderRead),
		orderingv1alpha1connect.OrderingAppServiceGetSellerOrderStatusCountsProcedure: orderMethod(moddelegation.AuditOrderRead),
		orderingv1alpha1connect.OrderingAppServiceRevealRecipientContactProcedure:     orderMethod(moddelegation.AuditOrderPIIReveal),
		orderingv1alpha1connect.OrderingAppServiceShipOrderProcedure:                  {Capability: moddelegation.CapabilityOrdersFulfill, Action: moddelegation.AuditOrderShip, Resource: moddelegation.ResourceOrder},
		orderingv1alpha1connect.OrderingAppServiceCancelSellerOrderProcedure:          {Capability: moddelegation.CapabilityOrdersRefund, Action: moddelegation.AuditOrderCancel, Resource: moddelegation.ResourceOrder},
	},
	NotDelegable: map[string]string{
		orderingv1alpha1connect.OrderingAppServicePreviewCheckoutProcedure:      reasonBuyer,
		orderingv1alpha1connect.OrderingAppServiceConfirmCheckoutProcedure:      reasonBuyer,
		orderingv1alpha1connect.OrderingAppServiceConfirmReceiptProcedure:       reasonBuyer,
		orderingv1alpha1connect.OrderingAppServiceListOrdersProcedure:           reasonBuyer,
		orderingv1alpha1connect.OrderingAppServiceGetOrderProcedure:             reasonBuyer,
		orderingv1alpha1connect.OrderingAppServiceGetOrderStatusCountsProcedure: reasonBuyer,
		orderingv1alpha1connect.OrderingAppServiceCancelOrderProcedure:          reasonBuyer,
	},
}
