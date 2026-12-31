package ordering

import (
	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1alpha1/orderingv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

func orderMethod(action moddelegation.AuditAction) moddelegation.DelegatedMethod {
	return moddelegation.DelegatedMethod{Capability: moddelegation.CapabilityOrdersRead, Action: action, Resource: moddelegation.ResourceOrder}
}

const (
	reasonBuyer = "buyer method: a delegated operator acts for a store, never for a buyer"
	reasonMoney = "after-sale decisions move money and stay with the store's own members"
	reasonSale  = "after-sale handling stays with the store's own members"
)

var DelegatedDeclaration = httpdelegation.Declaration{
	Service: pb.File_hawkr_ordering_v1alpha1_ordering_proto.Services().ByName("OrderingAppService"),
	Methods: map[string]moddelegation.DelegatedMethod{
		orderingv1alpha1connect.OrderingAppServiceListSellerOrdersProcedure:           orderMethod(moddelegation.AuditOrderRead),
		orderingv1alpha1connect.OrderingAppServiceGetSellerOrderProcedure:             orderMethod(moddelegation.AuditOrderRead),
		orderingv1alpha1connect.OrderingAppServiceGetSellerOrderStatusCountsProcedure: orderMethod(moddelegation.AuditOrderRead),
		orderingv1alpha1connect.OrderingAppServiceRevealRecipientContactProcedure:     orderMethod(moddelegation.AuditOrderPIIReveal),
		orderingv1alpha1connect.OrderingAppServiceShipOrderProcedure:                  {Capability: moddelegation.CapabilityOrdersFulfill, Action: moddelegation.AuditOrderShip, Resource: moddelegation.ResourceOrder},
		orderingv1alpha1connect.OrderingAppServiceCancelSellerOrderProcedure:          {Capability: moddelegation.CapabilityOrdersRefund, Action: moddelegation.AuditOrderCancel, Resource: moddelegation.ResourceOrder},
		orderingv1alpha1connect.OrderingAppServiceRefundSellerOrderProcedure:          {Capability: moddelegation.CapabilityOrdersRefund, Action: moddelegation.AuditOrderRefund, Resource: moddelegation.ResourceOrder},
	},
	NotDelegable: map[string]string{
		orderingv1alpha1connect.OrderingAppServicePreviewCheckoutProcedure:             reasonBuyer,
		orderingv1alpha1connect.OrderingAppServiceConfirmCheckoutProcedure:             reasonBuyer,
		orderingv1alpha1connect.OrderingAppServiceConfirmReceiptProcedure:              reasonBuyer,
		orderingv1alpha1connect.OrderingAppServiceListOrdersProcedure:                  reasonBuyer,
		orderingv1alpha1connect.OrderingAppServiceGetOrderProcedure:                    reasonBuyer,
		orderingv1alpha1connect.OrderingAppServiceGetOrderStatusCountsProcedure:        reasonBuyer,
		orderingv1alpha1connect.OrderingAppServiceCancelOrderProcedure:                 reasonBuyer,
		orderingv1alpha1connect.OrderingAppServiceCreateReturnRequestProcedure:         reasonBuyer,
		orderingv1alpha1connect.OrderingAppServiceReportNotReceivedProcedure:           reasonBuyer,
		orderingv1alpha1connect.OrderingAppServiceWithdrawAfterSaleProcedure:           reasonBuyer,
		orderingv1alpha1connect.OrderingAppServiceShipReturnProcedure:                  reasonBuyer,
		orderingv1alpha1connect.OrderingAppServiceListAfterSalesProcedure:              reasonBuyer,
		orderingv1alpha1connect.OrderingAppServiceGetAfterSaleProcedure:                reasonBuyer,
		orderingv1alpha1connect.OrderingAppServiceListSellerAfterSalesProcedure:        reasonSale,
		orderingv1alpha1connect.OrderingAppServiceGetSellerAfterSaleProcedure:          reasonSale,
		orderingv1alpha1connect.OrderingAppServiceApproveReturnRequestProcedure:        reasonMoney,
		orderingv1alpha1connect.OrderingAppServiceRejectReturnRequestProcedure:         reasonMoney,
		orderingv1alpha1connect.OrderingAppServiceRefundReturnWithoutShippingProcedure: reasonMoney,
		orderingv1alpha1connect.OrderingAppServiceConfirmReturnReceiptProcedure:        reasonMoney,
		orderingv1alpha1connect.OrderingAppServiceExtendReturnConfirmationProcedure:    reasonMoney,
		orderingv1alpha1connect.OrderingAppServiceApproveNotReceivedReportProcedure:    reasonMoney,
		orderingv1alpha1connect.OrderingAppServiceRejectNotReceivedReportProcedure:     reasonMoney,
	},
}

const (
	buyerOnlyReason     = "只有買家身分能做的動作（店家有對應的店家版方法或沒有對應的動作），沒有賣家能力可宣告"
	delegatedOnlyReason = "只接受代行 session，店主直接呼叫一律拒絕，沒有賣家能力可宣告"
)

var declarations = map[string]rpc.SellerAccess{
	orderingv1alpha1connect.OrderingAppServiceShipOrderProcedure:                  rpc.AtResolver(seller.CapOrderFulfill),
	orderingv1alpha1connect.OrderingAppServiceListSellerOrdersProcedure:           rpc.AtResolver(seller.CapOrderFulfill),
	orderingv1alpha1connect.OrderingAppServiceGetSellerOrderProcedure:             rpc.AtResolver(seller.CapOrderFulfill),
	orderingv1alpha1connect.OrderingAppServiceGetSellerOrderStatusCountsProcedure: rpc.AtResolver(seller.CapOrderFulfill),
	orderingv1alpha1connect.OrderingAppServiceListSellerAfterSalesProcedure:       rpc.AtResolver(seller.CapOrderFulfill),
	orderingv1alpha1connect.OrderingAppServiceGetSellerAfterSaleProcedure:         rpc.AtResolver(seller.CapOrderFulfill),

	orderingv1alpha1connect.OrderingAppServiceCancelSellerOrderProcedure:           rpc.AtResolver(seller.CapOrderContract),
	orderingv1alpha1connect.OrderingAppServiceRefundSellerOrderProcedure:           rpc.AtResolver(seller.CapOrderContract),
	orderingv1alpha1connect.OrderingAppServiceApproveReturnRequestProcedure:        rpc.AtResolver(seller.CapOrderContract),
	orderingv1alpha1connect.OrderingAppServiceRejectReturnRequestProcedure:         rpc.AtResolver(seller.CapOrderContract),
	orderingv1alpha1connect.OrderingAppServiceRefundReturnWithoutShippingProcedure: rpc.AtResolver(seller.CapOrderContract),
	orderingv1alpha1connect.OrderingAppServiceConfirmReturnReceiptProcedure:        rpc.AtResolver(seller.CapOrderContract),
	orderingv1alpha1connect.OrderingAppServiceExtendReturnConfirmationProcedure:    rpc.AtResolver(seller.CapOrderContract),
	orderingv1alpha1connect.OrderingAppServiceApproveNotReceivedReportProcedure:    rpc.AtResolver(seller.CapOrderContract),
	orderingv1alpha1connect.OrderingAppServiceRejectNotReceivedReportProcedure:     rpc.AtResolver(seller.CapOrderContract),

	orderingv1alpha1connect.OrderingAppServiceRevealRecipientContactProcedure: rpc.Exempt(delegatedOnlyReason),

	orderingv1alpha1connect.OrderingAppServicePreviewCheckoutProcedure:      rpc.Exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceConfirmCheckoutProcedure:      rpc.Exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceConfirmReceiptProcedure:       rpc.Exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceCancelOrderProcedure:          rpc.Exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceListOrdersProcedure:           rpc.Exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceGetOrderProcedure:             rpc.Exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceGetOrderStatusCountsProcedure: rpc.Exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceCreateReturnRequestProcedure:  rpc.Exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceReportNotReceivedProcedure:    rpc.Exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceWithdrawAfterSaleProcedure:    rpc.Exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceShipReturnProcedure:           rpc.Exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceListAfterSalesProcedure:       rpc.Exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceGetAfterSaleProcedure:         rpc.Exempt(buyerOnlyReason),
}

func SellerDeclarations() map[string]rpc.SellerAccess {
	return rpc.SellerAccessTable(declarations)
}
