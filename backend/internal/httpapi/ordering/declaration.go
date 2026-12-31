package ordering

import (
	"slices"

	"google.golang.org/protobuf/reflect/protoreflect"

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

type declaration struct {
	capability   seller.Capability
	exemptReason string
}

func requires(c seller.Capability) declaration { return declaration{capability: c} }

func exempt(reason string) declaration { return declaration{exemptReason: reason} }

const (
	buyerOnlyReason     = "只有買家身分能做的動作（店家有對應的店家版方法或沒有對應的動作），沒有賣家能力可宣告"
	delegatedOnlyReason = "只接受代行 session，店主直接呼叫一律拒絕，沒有賣家能力可宣告"
)

var declarations = map[string]declaration{
	orderingv1alpha1connect.OrderingAppServiceShipOrderProcedure:                  requires(seller.CapOrderFulfill),
	orderingv1alpha1connect.OrderingAppServiceListSellerOrdersProcedure:           requires(seller.CapOrderFulfill),
	orderingv1alpha1connect.OrderingAppServiceGetSellerOrderProcedure:             requires(seller.CapOrderFulfill),
	orderingv1alpha1connect.OrderingAppServiceGetSellerOrderStatusCountsProcedure: requires(seller.CapOrderFulfill),
	orderingv1alpha1connect.OrderingAppServiceListSellerAfterSalesProcedure:       requires(seller.CapOrderFulfill),
	orderingv1alpha1connect.OrderingAppServiceGetSellerAfterSaleProcedure:         requires(seller.CapOrderFulfill),

	orderingv1alpha1connect.OrderingAppServiceCancelSellerOrderProcedure:           requires(seller.CapOrderContract),
	orderingv1alpha1connect.OrderingAppServiceRefundSellerOrderProcedure:           requires(seller.CapOrderContract),
	orderingv1alpha1connect.OrderingAppServiceApproveReturnRequestProcedure:        requires(seller.CapOrderContract),
	orderingv1alpha1connect.OrderingAppServiceRejectReturnRequestProcedure:         requires(seller.CapOrderContract),
	orderingv1alpha1connect.OrderingAppServiceRefundReturnWithoutShippingProcedure: requires(seller.CapOrderContract),
	orderingv1alpha1connect.OrderingAppServiceConfirmReturnReceiptProcedure:        requires(seller.CapOrderContract),
	orderingv1alpha1connect.OrderingAppServiceExtendReturnConfirmationProcedure:    requires(seller.CapOrderContract),
	orderingv1alpha1connect.OrderingAppServiceApproveNotReceivedReportProcedure:    requires(seller.CapOrderContract),
	orderingv1alpha1connect.OrderingAppServiceRejectNotReceivedReportProcedure:     requires(seller.CapOrderContract),

	orderingv1alpha1connect.OrderingAppServiceRevealRecipientContactProcedure: exempt(delegatedOnlyReason),

	orderingv1alpha1connect.OrderingAppServicePreviewCheckoutProcedure:      exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceConfirmCheckoutProcedure:      exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceConfirmReceiptProcedure:       exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceCancelOrderProcedure:          exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceListOrdersProcedure:           exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceGetOrderProcedure:             exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceGetOrderStatusCountsProcedure: exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceCreateReturnRequestProcedure:  exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceReportNotReceivedProcedure:    exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceWithdrawAfterSaleProcedure:    exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceShipReturnProcedure:           exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceListAfterSalesProcedure:       exempt(buyerOnlyReason),
	orderingv1alpha1connect.OrderingAppServiceGetAfterSaleProcedure:         exempt(buyerOnlyReason),
}

func Capabilities() map[string]seller.Capability {
	out := map[string]seller.Capability{}
	for p, d := range declarations {
		if d.capability != "" {
			out[p] = d.capability
		}
	}
	return out
}

func checkDeclarations(table map[string]declaration, svc protoreflect.ServiceDescriptor) error {
	return rpc.CheckDeclarations("httpapi/ordering", table, []protoreflect.ServiceDescriptor{svc}, func(d declaration) string {
		switch {
		case (d.capability == "") == (d.exemptReason == ""):
			return "的宣告必須是一個能力或一個有理由的豁免"
		case d.capability != "" && !slices.Contains(seller.Capabilities(), d.capability):
			return "宣告了不存在的能力 " + string(d.capability)
		}
		return ""
	})
}
