package ordering

import (
	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1/orderingv1connect"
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
	Service: pb.File_hawkr_ordering_v1_ordering_proto.Services().ByName("OrderingAppService"),
	Methods: map[string]moddelegation.DelegatedMethod{
		orderingv1connect.OrderingAppServiceListSellerOrdersProcedure:           orderMethod(moddelegation.AuditOrderRead),
		orderingv1connect.OrderingAppServiceGetSellerOrderProcedure:             orderMethod(moddelegation.AuditOrderRead),
		orderingv1connect.OrderingAppServiceGetSellerOrderStatusCountsProcedure: orderMethod(moddelegation.AuditOrderRead),
		orderingv1connect.OrderingAppServiceRevealRecipientContactProcedure:     orderMethod(moddelegation.AuditOrderPIIReveal),
		orderingv1connect.OrderingAppServiceShipOrderProcedure:                  {Capability: moddelegation.CapabilityOrdersFulfill, Action: moddelegation.AuditOrderShip, Resource: moddelegation.ResourceOrder},
		orderingv1connect.OrderingAppServiceCancelSellerOrderProcedure:          {Capability: moddelegation.CapabilityOrdersRefund, Action: moddelegation.AuditOrderCancel, Resource: moddelegation.ResourceOrder},
		orderingv1connect.OrderingAppServiceRefundSellerOrderProcedure:          {Capability: moddelegation.CapabilityOrdersRefund, Action: moddelegation.AuditOrderRefund, Resource: moddelegation.ResourceOrder},
	},
	NotDelegable: map[string]string{
		orderingv1connect.OrderingAppServicePreviewCheckoutProcedure:             reasonBuyer,
		orderingv1connect.OrderingAppServiceConfirmCheckoutProcedure:             reasonBuyer,
		orderingv1connect.OrderingAppServiceConfirmReceiptProcedure:              reasonBuyer,
		orderingv1connect.OrderingAppServiceListOrdersProcedure:                  reasonBuyer,
		orderingv1connect.OrderingAppServiceGetOrderProcedure:                    reasonBuyer,
		orderingv1connect.OrderingAppServiceGetOrderStatusCountsProcedure:        reasonBuyer,
		orderingv1connect.OrderingAppServiceCancelOrderProcedure:                 reasonBuyer,
		orderingv1connect.OrderingAppServiceCreateReturnRequestProcedure:         reasonBuyer,
		orderingv1connect.OrderingAppServiceReportNotReceivedProcedure:           reasonBuyer,
		orderingv1connect.OrderingAppServiceWithdrawAfterSaleProcedure:           reasonBuyer,
		orderingv1connect.OrderingAppServiceShipReturnProcedure:                  reasonBuyer,
		orderingv1connect.OrderingAppServiceListAfterSalesProcedure:              reasonBuyer,
		orderingv1connect.OrderingAppServiceGetAfterSaleProcedure:                reasonBuyer,
		orderingv1connect.OrderingAppServiceListSellerAfterSalesProcedure:        reasonSale,
		orderingv1connect.OrderingAppServiceGetSellerAfterSaleProcedure:          reasonSale,
		orderingv1connect.OrderingAppServiceApproveReturnRequestProcedure:        reasonMoney,
		orderingv1connect.OrderingAppServiceRejectReturnRequestProcedure:         reasonMoney,
		orderingv1connect.OrderingAppServiceRefundReturnWithoutShippingProcedure: reasonMoney,
		orderingv1connect.OrderingAppServiceConfirmReturnReceiptProcedure:        reasonMoney,
		orderingv1connect.OrderingAppServiceExtendReturnConfirmationProcedure:    reasonMoney,
		orderingv1connect.OrderingAppServiceApproveNotReceivedReportProcedure:    reasonMoney,
		orderingv1connect.OrderingAppServiceRejectNotReceivedReportProcedure:     reasonMoney,
	},
}

const (
	buyerOnlyReason     = "只有買家身分能做的動作（店家有對應的店家版方法或沒有對應的動作），沒有賣家能力可宣告"
	delegatedOnlyReason = "只接受代行 session，店主直接呼叫一律拒絕，沒有賣家能力可宣告"
)

var declarations = map[string]rpc.SellerAccess{
	orderingv1connect.OrderingAppServiceShipOrderProcedure:                  rpc.AtResolver(seller.CapOrderFulfill),
	orderingv1connect.OrderingAppServiceListSellerOrdersProcedure:           rpc.AtResolver(seller.CapOrderFulfill),
	orderingv1connect.OrderingAppServiceGetSellerOrderProcedure:             rpc.AtResolver(seller.CapOrderFulfill),
	orderingv1connect.OrderingAppServiceGetSellerOrderStatusCountsProcedure: rpc.AtResolver(seller.CapOrderFulfill),
	orderingv1connect.OrderingAppServiceListSellerAfterSalesProcedure:       rpc.AtResolver(seller.CapOrderFulfill),
	orderingv1connect.OrderingAppServiceGetSellerAfterSaleProcedure:         rpc.AtResolver(seller.CapOrderFulfill),

	orderingv1connect.OrderingAppServiceCancelSellerOrderProcedure:           rpc.AtResolver(seller.CapOrderContract),
	orderingv1connect.OrderingAppServiceRefundSellerOrderProcedure:           rpc.AtResolver(seller.CapOrderContract),
	orderingv1connect.OrderingAppServiceApproveReturnRequestProcedure:        rpc.AtResolver(seller.CapOrderContract),
	orderingv1connect.OrderingAppServiceRejectReturnRequestProcedure:         rpc.AtResolver(seller.CapOrderContract),
	orderingv1connect.OrderingAppServiceRefundReturnWithoutShippingProcedure: rpc.AtResolver(seller.CapOrderContract),
	orderingv1connect.OrderingAppServiceConfirmReturnReceiptProcedure:        rpc.AtResolver(seller.CapOrderContract),
	orderingv1connect.OrderingAppServiceExtendReturnConfirmationProcedure:    rpc.AtResolver(seller.CapOrderContract),
	orderingv1connect.OrderingAppServiceApproveNotReceivedReportProcedure:    rpc.AtResolver(seller.CapOrderContract),
	orderingv1connect.OrderingAppServiceRejectNotReceivedReportProcedure:     rpc.AtResolver(seller.CapOrderContract),

	orderingv1connect.OrderingAppServiceRevealRecipientContactProcedure: rpc.Exempt(delegatedOnlyReason),

	orderingv1connect.OrderingAppServicePreviewCheckoutProcedure:      rpc.Exempt(buyerOnlyReason),
	orderingv1connect.OrderingAppServiceConfirmCheckoutProcedure:      rpc.Exempt(buyerOnlyReason),
	orderingv1connect.OrderingAppServiceConfirmReceiptProcedure:       rpc.Exempt(buyerOnlyReason),
	orderingv1connect.OrderingAppServiceCancelOrderProcedure:          rpc.Exempt(buyerOnlyReason),
	orderingv1connect.OrderingAppServiceListOrdersProcedure:           rpc.Exempt(buyerOnlyReason),
	orderingv1connect.OrderingAppServiceGetOrderProcedure:             rpc.Exempt(buyerOnlyReason),
	orderingv1connect.OrderingAppServiceGetOrderStatusCountsProcedure: rpc.Exempt(buyerOnlyReason),
	orderingv1connect.OrderingAppServiceCreateReturnRequestProcedure:  rpc.Exempt(buyerOnlyReason),
	orderingv1connect.OrderingAppServiceReportNotReceivedProcedure:    rpc.Exempt(buyerOnlyReason),
	orderingv1connect.OrderingAppServiceWithdrawAfterSaleProcedure:    rpc.Exempt(buyerOnlyReason),
	orderingv1connect.OrderingAppServiceShipReturnProcedure:           rpc.Exempt(buyerOnlyReason),
	orderingv1connect.OrderingAppServiceListAfterSalesProcedure:       rpc.Exempt(buyerOnlyReason),
	orderingv1connect.OrderingAppServiceGetAfterSaleProcedure:         rpc.Exempt(buyerOnlyReason),
}

func SellerDeclarations() map[string]rpc.SellerAccess {
	return rpc.SellerAccessTable(declarations)
}
